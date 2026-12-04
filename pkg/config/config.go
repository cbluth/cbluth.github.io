// Package config loads site settings: defaults, then a YAML file (-config), then env.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"

	"gopkg.in/yaml.v3"
)

// Analytics, Comments, Cache, Overlay.MaxMB and API.LoginTTL are only defaults: the admin
// panel's Settings tab changes them live, kept in data_dir/settings.json (pkg/settings).
type Config struct {
	// Addr is the listen address. Env: ADDR.
	Addr string `yaml:"addr"`
	// DataDir holds what the server makes for itself on first start, for anything
	// below left unset: tls/site.crt + tls/site.key, server.key, overlay/. Env: DATA_DIR.
	DataDir string `yaml:"data_dir"`
	// Upstream is the static site proxied for paths the overlay doesn't have.
	// Empty: no upstream, the overlay is the whole site. Env: UPSTREAM.
	Upstream string `yaml:"upstream"`
	// Origin is the site's public URL (https://cobin.io), named in /.well-known/site.json.
	// Empty: the origin each request was made to. Env: ORIGIN.
	Origin string `yaml:"origin"`
	// PlainHTTP serves http, not https: only behind a proxy that does TLS.
	PlainHTTP  bool       `yaml:"plain_http"`
	Log        Log        `yaml:"log"`
	API        API        `yaml:"api"`
	TLS        TLS        `yaml:"tls"`
	Cache      Cache      `yaml:"cache"`
	Overlay    Overlay    `yaml:"overlay"`
	Federation Federation `yaml:"federation"`
	Analytics  Analytics  `yaml:"analytics"`
	Comments   Comments   `yaml:"comments"`
	Proxy      Proxy      `yaml:"proxy"`
}

// Proxy is what the proxy or tunnel in front of the site tells it about each visitor, in
// request headers it sets. Unset, the connection's address is the visitor's: set these only
// when every request comes through that proxy, or visitors could claim any address.
type Proxy struct {
	IPHeader      string `yaml:"ip_header"`      // the visitor's address: CF-Connecting-IP, X-Real-IP
	CountryHeader string `yaml:"country_header"` // their country, ISO 3166 (NL): CF-IPCountry
}

// Analytics keeps what visitors do, under data_dir/analytics (pkg/analytics).
type Analytics struct {
	Off      bool     `yaml:"off"`
	KeepDays int      `yaml:"keep_days"` // default 90
	Origins  []string `yaml:"origins"`   // other sites that may send (the upstream always may)
}

// Comments keeps visitors' comments on blog posts, under data_dir/comments (pkg/comments).
type Comments struct {
	Off bool `yaml:"off"`
}

// Federation trusts other sites' admins, as listed in their signed /.well-known/site.json.
type Federation struct {
	// Refresh is how often each site's document is fetched again (default 10m).
	Refresh time.Duration `yaml:"refresh"`
	Sites   []Site        `yaml:"sites"`
}

// Site is another site whose admins may use this one, with the roles/rules given here.
type Site struct {
	Origin    string   `yaml:"origin"`     // https://friend.example
	ServerKey string   `yaml:"server_key"` // pinned: its site.json must be signed by this key
	Roles     []string `yaml:"roles"`
	Allow     []string `yaml:"allow"`
}

// Key is an api.public_keys entry. In YAML either "BASE64 [label]" (an admin), or
// {key, label, roles, allow}: roles from api.roles (or "admin"), allow extra "METHOD PATH" rules.
type Key struct {
	Key   string   `yaml:"key"`
	Label string   `yaml:"label"`
	Roles []string `yaml:"roles"`
	Allow []string `yaml:"allow"`
}

// AdminKey parses "BASE64 [label]" into an admin entry.
func AdminKey(s string) Key {
	f := strings.Fields(s)
	k := Key{Roles: []string{acl.Admin}}
	if len(f) > 0 {
		k.Key, k.Label = f[0], strings.Join(f[1:], " ")
	}
	return k
}

func (k *Key) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*k = AdminKey(n.Value)
		return nil
	}
	type plain Key
	return n.Decode((*plain)(k))
}

// Overlay holds your own files, served in front of the upstream site (/api/files).
type Overlay struct {
	// Dir keeps files on disk; empty keeps them in memory (lost on restart). Env: OVERLAY_DIR.
	Dir string `yaml:"dir"`
	// MaxMB is the largest single upload, in MiB (at most 90: CDNs such as Cloudflare take 100 MB bodies;
	// a sealed upload from the CLI still stops at 32).
	MaxMB int64 `yaml:"max_mb"`
}

// Cache is the in-memory cache in front of the upstream site.
type Cache struct {
	// TTL caps how long a page is kept (upstream max-age may be shorter); 0 disables.
	TTL time.Duration `yaml:"ttl"`
	// MaxMB bounds the cache's total body size, in MiB.
	MaxMB int64 `yaml:"max_mb"`
}

// TLS is the server certificate; the server only speaks HTTPS. Each value is a file path
// or inline PEM. Unset: generated in data_dir, or in memory without one (development).
type TLS struct {
	// Cert is the PEM certificate (chain). Env: TLS_CERT.
	Cert string `yaml:"cert"`
	// Key is the PEM private key. Env: TLS_KEY.
	Key string `yaml:"key"`
}

// Generate reports whether no pair is configured, so one is made in memory.
func (t TLS) Generate() bool { return t.Cert == "" && t.Key == "" }

type API struct {
	// PublicKeys may sign /api/ requests, each with what it may do (see Key).
	// Env: API_PUBLIC_KEYS (comma-separated "BASE64 [label]", all admins).
	// With none, every signed route is refused.
	PublicKeys []Key `yaml:"public_keys"`
	// Roles are named rule lists for PublicKeys and federation sites; "admin" is built in.
	Roles map[string][]string `yaml:"roles"`
	// MaxSkew is how far a request's timestamp may be from the server clock.
	MaxSkew time.Duration `yaml:"max_skew"`
	// ServerKey is the private key (PKCS#8 PEM; a path or inline) that signs every /api/ response.
	// Unset: generated in data_dir, or a new one in memory each start without one. Env: API_SERVER_KEY.
	ServerKey string `yaml:"server_key"`
	// SessionTTL is how long an encrypted session lives (0 disables sessions).
	SessionTTL time.Duration `yaml:"session_ttl"`
	// LoginTTL is how long a browser sign-in lasts (approved with: porch login CODE); 0 disables it.
	LoginTTL time.Duration `yaml:"login_ttl"`
}

// Policy builds the local principals from PublicKeys (already checked by Load).
func (a API) Policy() (*acl.Policy, acl.Roles) {
	roles, _ := acl.ParseRoles(a.Roles)
	var local []*acl.Principal
	for _, k := range a.PublicKeys {
		key, _ := auth.ParsePublicKey(k.Key)
		rules, _ := roles.Rules(k.Roles, k.Allow)
		local = append(local, &acl.Principal{Key: key, Label: k.Label, Roles: k.Roles, Rules: rules})
	}
	return acl.NewPolicy(local), roles
}

type Log struct {
	// Level is debug, info, warn or error. Env: LOG_LEVEL.
	Level string `yaml:"level"`
	// Format is text or json. Env: LOG_FORMAT.
	Format string `yaml:"format"`
}

// DefaultUpstream is upstream's default; the build sets it
// (-ldflags "-X cobin.io/pkg/config.DefaultUpstream=...", see Makefile).
var DefaultUpstream = "https://cbluth.github.io"

func Default() Config {
	return Config{
		Addr:     "127.0.0.1:8080",
		Upstream: DefaultUpstream,
		Log:      Log{Level: "info", Format: "text"},
		API:      API{MaxSkew: 5 * time.Minute, SessionTTL: 10 * time.Minute, LoginTTL: 12 * time.Hour},
		Cache:    Cache{TTL: time.Minute, MaxMB: 64},
		Overlay:  Overlay{MaxMB: 25},
	}
}

// Load reads path over the defaults, then applies env overrides.
// A missing file is fine unless required is set.
func Load(path string, required bool) (Config, error) { return LoadOver(Default(), path, required) }

// LoadOver is Load over other defaults (porch run's).
func LoadOver(c Config, path string, required bool) (Config, error) {
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true) // typos are errors, not silently ignored
		if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
			return c, fmt.Errorf("%s: %w", path, err)
		}
	case errors.Is(err, fs.ErrNotExist) && !required:
	default:
		return c, err
	}

	env(&c.Addr, "ADDR")
	env(&c.DataDir, "DATA_DIR")
	env(&c.Upstream, "UPSTREAM")
	env(&c.Origin, "ORIGIN")
	env(&c.Log.Level, "LOG_LEVEL")
	env(&c.Log.Format, "LOG_FORMAT")
	env(&c.TLS.Cert, "TLS_CERT")
	env(&c.TLS.Key, "TLS_KEY")
	env(&c.API.ServerKey, "API_SERVER_KEY")
	if v := os.Getenv("API_PUBLIC_KEYS"); v != "" { // comma-separated, replaces the file's list
		c.API.PublicKeys = nil
		for _, k := range strings.Split(v, ",") {
			if k = strings.TrimSpace(k); k != "" {
				c.API.PublicKeys = append(c.API.PublicKeys, AdminKey(k))
			}
		}
	}
	env(&c.Overlay.Dir, "OVERLAY_DIR")
	if d := c.DataDir; d != "" {
		if c.TLS.Generate() && !c.PlainHTTP {
			c.TLS.Cert, c.TLS.Key = filepath.Join(d, "tls", "site.crt"), filepath.Join(d, "tls", "site.key")
		}
		if c.API.ServerKey == "" {
			c.API.ServerKey = filepath.Join(d, "server.key")
		}
		if c.Overlay.Dir == "" {
			c.Overlay.Dir = filepath.Join(d, "overlay")
		}
	}
	return c, c.validate()
}

// IsPEM reports whether a setting holds PEM itself rather than a file path.
func IsPEM(v string) bool { return strings.HasPrefix(strings.TrimSpace(v), "-----BEGIN ") }

// ReadPEM returns a setting's PEM: inline, or read from the file it names.
func ReadPEM(v string) ([]byte, error) {
	if IsPEM(v) {
		return []byte(v), nil
	}
	return os.ReadFile(v)
}

func env(dst *string, key string) {
	if v := os.Getenv(key); v != "" {
		*dst = v
	}
}

func (c Config) validate() error {
	if _, _, err := net.SplitHostPort(c.Addr); err != nil {
		return fmt.Errorf("addr %q: %w", c.Addr, err)
	}
	if c.Upstream != "" {
		u, err := url.Parse(c.Upstream)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("upstream %q: want an http(s) URL, or empty for none", c.Upstream)
		}
	}
	if _, err := c.Log.level(); err != nil {
		return err
	}
	if c.Log.Format != "text" && c.Log.Format != "json" {
		return fmt.Errorf("log.format %q: want text or json", c.Log.Format)
	}
	roles, err := acl.ParseRoles(c.API.Roles)
	if err != nil {
		return fmt.Errorf("api.roles: %w", err)
	}
	for i, k := range c.API.PublicKeys {
		if _, err := auth.ParsePublicKey(k.Key); err != nil {
			return fmt.Errorf("api.public_keys[%d]: %w", i, err)
		}
		if len(k.Roles)+len(k.Allow) == 0 {
			return fmt.Errorf("api.public_keys[%d]: no roles or allow: it could do nothing", i)
		}
		if _, err := roles.Rules(k.Roles, k.Allow); err != nil {
			return fmt.Errorf("api.public_keys[%d]: %w", i, err)
		}
	}
	if c.Origin != "" {
		if u, err := url.Parse(c.Origin); err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" {
			return fmt.Errorf("origin %q: want https://host", c.Origin)
		}
	}
	if c.Federation.Refresh < 0 {
		return fmt.Errorf("federation.refresh %v: must be >= 0", c.Federation.Refresh)
	}
	for i, st := range c.Federation.Sites {
		if u, err := url.Parse(st.Origin); err != nil || u.Scheme != "https" || u.Host == "" || u.Path != "" {
			return fmt.Errorf("federation.sites[%d].origin %q: want https://host", i, st.Origin)
		}
		if _, err := auth.ParsePublicKey(st.ServerKey); err != nil {
			return fmt.Errorf("federation.sites[%d].server_key: %w", i, err)
		}
		if len(st.Roles)+len(st.Allow) == 0 {
			return fmt.Errorf("federation.sites[%d]: no roles or allow", i)
		}
		if _, err := roles.Rules(st.Roles, st.Allow); err != nil {
			return fmt.Errorf("federation.sites[%d]: %w", i, err)
		}
	}
	if (c.TLS.Cert == "") != (c.TLS.Key == "") {
		return errors.New("tls: set both tls.cert and tls.key, or neither for an in-memory dev cert")
	}
	if c.Cache.TTL < 0 || c.Cache.MaxMB <= 0 {
		return fmt.Errorf("cache: ttl must be >= 0 and max_mb > 0")
	}
	if c.Overlay.MaxMB <= 0 || c.Overlay.MaxMB > 90 {
		return fmt.Errorf("overlay.max_mb %d: want 1..90", c.Overlay.MaxMB)
	}
	if c.API.LoginTTL < 0 {
		return fmt.Errorf("api.login_ttl %v: must be >= 0", c.API.LoginTTL)
	}
	if c.API.SessionTTL < 0 {
		return fmt.Errorf("api.session_ttl %v: must be >= 0", c.API.SessionTTL)
	}
	if c.API.MaxSkew <= 0 {
		return fmt.Errorf("api.max_skew %v: must be positive", c.API.MaxSkew)
	}
	return nil
}

func (l Log) level() (slog.Level, error) {
	var lv slog.Level
	if err := lv.UnmarshalText([]byte(l.Level)); err != nil {
		return 0, fmt.Errorf("log.level %q: want debug, info, warn or error", l.Level)
	}
	return lv, nil
}

// Logger builds the slog logger described by l.
func (l Log) Logger() *slog.Logger {
	lv, _ := l.level()
	opts := &slog.HandlerOptions{Level: lv}
	if l.Format == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}
