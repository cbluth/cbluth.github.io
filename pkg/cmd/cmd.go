// Package cmd has the site command's handlers, run by pkg/cli (the
// command tree is in cmd/porch): the server (Serve) and the client commands.
//
//	porch [-config FILE]        # serve (pkg/server)
//	porch -healthcheck          # check the server, exit 0 or 1
//	porch api /whoami           # GET $PORCH_URL/api/whoami
//	porch api -X POST /cache/purge
//	porch files ls|get|...      # overlay files (files.go)
//	porch request -key api.key URL
//	porch request -key api.key -X PUT -d @body.json URL
//	porch sign -key api.key [-X M] [-d BODY] [-type T] URL
//
//	curl -H @<(porch sign -key api.key URL) URL
//	curl -H @<(porch sign -key api.key -d @b.json URL) \
//	    --data-binary @b.json URL
//
//	porch keygen -out api.key   # new key (PKCS#8 PEM, 0600)
//	porch pubkey -key api.key   # its public key, for api.public_keys
//	porch certgen -out DIR      # self-signed server cert
//
// Requests are sealed in an encrypted session unless -plain (pkg/client).
// Responses must be signed by a trusted server key (pkg/trust):
// -server-key KEY pins it, -trust-new accepts a new origin without asking,
// -trust-file= keeps nothing (dev server, new key each start).
// URLs must be https: -cacert (default $PORCH_CACERT) trusts an extra cert,
// -insecure skips verification (like curl -k).
// -key defaults to $PORCH_API_KEY, else ~/.config/porch/admin.key.
package cmd

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/blog"
	"cobin.io/pkg/cli"
	"cobin.io/pkg/client"
	"cobin.io/pkg/config"
	"cobin.io/pkg/federation"
	"cobin.io/pkg/keys"
	"cobin.io/pkg/music"
	"cobin.io/pkg/qr"
	"cobin.io/pkg/server"
	"cobin.io/pkg/trust"
)

// DefaultURL is the -url default when $PORCH_URL is unset. The build sets
// it with -ldflags "-X <module>/pkg/cmd.DefaultURL=..." (see Makefile).
var DefaultURL = "https://cobin.io"

// Run is a pkg/cli command handler.
type Run = func(fs *flag.FlagSet, args []string) error

// Serve runs the server, or with -healthcheck checks it.
// version is reported by /api/health.
func Serve(version string) Run {
	return func(fs *flag.FlagSet, args []string) error {
		return serve(fs, args, version)
	}
}

func serve(fs *flag.FlagSet, args []string, version string) error {
	path := fs.String("config", "config.yaml",
		"config file (optional unless set explicitly)")
	healthcheck := fs.Bool("healthcheck", false,
		"check /api/health on the configured addr, exit 0 or 1")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return cli.Usagef("unknown command %q", pos[0])
	}
	required := false
	fs.Visit(func(f *flag.Flag) {
		required = required || f.Name == "config"
	})
	cfg, err := config.Load(*path, required)
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if *healthcheck {
		if server.Health(cfg) != 0 {
			os.Exit(1) // quiet, for container healthchecks
		}
		return nil
	}
	log := cfg.Log.Logger()
	if err := server.Run(log, cfg, version); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
	return nil
}

// keyFile is the -key fallback, in the user's config dir next to the
// trust file.
const keyFile = "~/.config/porch/admin.key"

// envAny is the first of keys that's set, else def: the new name first, then the one from
// before the rename (PORCH_URL, then SITE_URL).
func envAny(def string, keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return def
}

// configDir is porch's folder in the user's config dir (~/.config/porch), or the one from
// before the rename (~/.config/site) while only that exists; "" without a config dir.
func configDir() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	porch, old := filepath.Join(dir, "porch"), filepath.Join(dir, "site")
	if _, err := os.Stat(porch); err != nil {
		if _, err := os.Stat(old); err == nil {
			return old
		}
	}
	return porch
}

// defaultKey is $PORCH_API_KEY (or $PORCH_API_KEY), else keyFile if it exists, else "".
func defaultKey() string {
	if k := envAny("", "PORCH_API_KEY", "SITE_API_KEY"); k != "" {
		return k
	}
	dir := configDir()
	if dir == "" {
		return ""
	}
	p := filepath.Join(dir, "admin.key")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// defaultCACert is $PORCH_CACERT, else porch run's self-signed cert if there is one (it's
// only for localhost), so the client reaches porch run's site with nothing to set.
func defaultCACert() string {
	if c := envAny("", "PORCH_CACERT", "SITE_CACERT"); c != "" {
		return c
	}
	p := filepath.Join(dataDir(), "tls", "site.crt")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// siteURL is the -url default: $PORCH_URL, else $PORCH_URL, else DefaultURL.
func siteURL() string { return envAny(DefaultURL, "PORCH_URL", "SITE_URL") }

// connFlags registers the flags every API-calling command shares.
func connFlags(fs *flag.FlagSet) *client.Options {
	o := &client.Options{}
	fs.StringVar(&o.KeyPath, "key", defaultKey(),
		"private key (PKCS#8 PEM); default $PORCH_API_KEY, else "+keyFile)
	fs.StringVar(&o.URL, "url", siteURL(),
		"site URL; default $PORCH_URL, else "+DefaultURL)
	fs.BoolVar(&o.Verbose, "v", false,
		"print the session and response status to stderr")
	fs.StringVar(&o.CACert, "cacert", defaultCACert(),
		"extra trusted cert; default $PORCH_CACERT, else porch run's (its data folder's tls/site.crt)")
	fs.BoolVar(&o.Insecure, "insecure", false,
		"skip TLS verification, for a dev server's in-memory cert")
	fs.StringVar(&o.Trust.ServerKey, "server-key", envAny("", "PORCH_SERVER_KEY", "SITE_SERVER_KEY"),
		"expected server key (base64); skips the trust file")
	fs.BoolVar(&o.Trust.New, "trust-new", false,
		"trust a new server's key without asking")
	fs.StringVar(&o.Trust.File, "trust-file", trust.DefaultFile(configDir()),
		"trusted server keys; empty keeps nothing")
	fs.BoolVar(&o.Plain, "plain", false,
		"send signed requests as is, not in an encrypted session")
	return o
}

// federationHint is printed by Discover, ready to paste into config.yaml.
const federationHint = `
# to trust its admins here, in config.yaml:
federation:
  sites:
    - origin: %s
      server_key: %s
      roles: [guest]  # define in api.roles
`

// Discover verifies a site's signed document, checks its server key like
// any response (trust file, -server-key), and prints it with a
// federation.sites entry to paste.
func Discover(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return cli.ErrUsage
	}
	origin := o.URL
	if len(pos) == 1 {
		origin = pos[0]
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return cli.Usagef("want an https URL, not %q", origin)
	}
	origin = "https://" + strings.ToLower(u.Host)
	hc, err := client.HTTPClient(o.CACert, o.Insecure)
	if err != nil {
		return err
	}
	doc, err := federation.Fetch(context.Background(), hc, origin, nil)
	if err != nil {
		return err
	}
	key, _ := auth.ParsePublicKey(doc.ServerKey)
	if err := trust.Check(origin, key, o.Trust); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(doc, "", "  ")
	fmt.Printf("%s\n"+federationHint, b, doc.Origin, doc.ServerKey)
	return nil
}

// Keygen writes a new Ed25519 key and prints its public key.
func Keygen(fs *flag.FlagSet, args []string) error {
	out := fs.String("out", "",
		"write the private key here (required, must not exist)")
	if _, err := cli.Parse(fs, args); err != nil {
		return err
	}
	if *out == "" {
		return cli.Usagef("-out is required")
	}
	priv, err := keys.Write(*out)
	if err != nil {
		return err
	}
	fmt.Println(auth.FormatPublicKey(priv.Public().(ed25519.PublicKey)))
	return nil
}

// Pubkey prints a private key's public key.
func Pubkey(fs *flag.FlagSet, args []string) error {
	keyPath := fs.String("key", defaultKey(),
		"private key (PKCS#8 PEM); default $PORCH_API_KEY, else "+keyFile)
	if _, err := cli.Parse(fs, args); err != nil {
		return err
	}
	priv, err := keys.Load(*keyPath)
	if err != nil {
		return err
	}
	fmt.Println(auth.FormatPublicKey(priv.Public().(ed25519.PublicKey)))
	return nil
}

// BlogIndex is "porch blog-index DIR": the posts in DIR as GET /api/blog
// lists them, for a static copy of the blog (make dist writes it to
// dist/blog/index.json).
func BlogIndex(fs *flag.FlagSet, args []string) error {
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return cli.ErrUsage
	}
	b, err := blog.IndexJSON(pos[0])
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(b, '\n'))
	return err
}

// Certgen writes a self-signed server certificate: DIR/site.crt and
// DIR/site.key (0600). Trust site.crt in clients (-cacert, curl
// --cacert), or use mkcert for a browser-trusted pair.
func Certgen(fs *flag.FlagSet, args []string) error {
	dir := fs.String("out", ".site/data/tls",
		"directory for site.crt and site.key (files must not exist)")
	hosts := fs.String("hosts", keys.CertHosts,
		"comma-separated DNS names and IPs")
	days := fs.Int("days", 825, "validity in days")
	if _, err := cli.Parse(fs, args); err != nil {
		return err
	}
	crt := filepath.Join(*dir, "site.crt")
	kp := filepath.Join(*dir, "site.key")
	valid := time.Duration(*days) * 24 * time.Hour
	if err := keys.WriteCert(crt, kp, *hosts, valid); err != nil {
		return err
	}
	fmt.Printf("wrote %s and %s for %s, valid %d days\n",
		crt, kp, *hosts, *days)
	return nil
}

// API is "porch api PATH": a signed request to $PORCH_URL/api/PATH.
func API(fs *flag.FlagSet, args []string) error {
	return request(true)(fs, args)
}

// Request is "porch request URL": a signed request to any https URL.
func Request(fs *flag.FlagSet, args []string) error {
	return request(false)(fs, args)
}

func request(api bool) Run {
	return func(fs *flag.FlagSet, args []string) error {
		o := connFlags(fs)
		method, data, ctype := bodyFlags(fs)
		pos, err := cli.Parse(fs, args)
		if err != nil {
			return err
		}
		if len(pos) != 1 {
			return cli.ErrUsage
		}
		target := pos[0]
		if api {
			target = client.APIURL(o.URL, target)
		}
		return doRequest(o, target, *method, *data, *ctype)
	}
}

func doRequest(o *client.Options, target, method, data, ctype string) error {
	body, ct, err := client.ReadBody(data, ctype)
	if err != nil {
		return err
	}
	c, err := client.Open(*o)
	if err != nil {
		return err
	}
	r, err := c.Do(defaultMethod(method, body), target, body, ct)
	if err != nil {
		return err
	}
	os.Stdout.Write(r.Body)
	if r.Status >= 400 {
		return errors.New(r.String())
	}
	return nil
}

// Sign prints the signature headers, one "Name: value" per line
// (curl -H @file). The URL, method and body must match what curl sends.
func Sign(fs *flag.FlagSet, args []string) error {
	keyPath := fs.String("key", defaultKey(),
		"private key (PKCS#8 PEM); default $PORCH_API_KEY, else "+keyFile)
	method, data, ctype := bodyFlags(fs)
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return cli.ErrUsage
	}
	target := pos[0]
	if !strings.HasPrefix(strings.ToLower(target), "https://") {
		return errors.New("URL must be https://")
	}
	key, err := keys.Load(*keyPath)
	if err != nil {
		return err
	}
	body, ct, err := client.ReadBody(*data, *ctype)
	if err != nil {
		return err
	}
	m := defaultMethod(*method, body)
	req, err := http.NewRequest(m, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if len(body) > 0 && ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if err := auth.Sign(req, body, key, time.Now()); err != nil {
		return err
	}
	headers := []string{"Content-Type",
		auth.HeaderTimestamp, auth.HeaderNonce, auth.HeaderSignature}
	for _, h := range headers {
		if v := req.Header.Get(h); v != "" {
			fmt.Printf("%s: %s\n", h, v)
		}
	}
	return nil
}

func bodyFlags(fs *flag.FlagSet) (method, data, ctype *string) {
	method = fs.String("X", "", "HTTP method (default GET, or POST with -d)")
	data = fs.String("d", "", "request body, or @file")
	ctype = fs.String("type", "", "Content-Type of the body "+
		"(default: from the -d @file extension, or application/json)")
	return method, data, ctype
}

func defaultMethod(m string, body []byte) string {
	switch {
	case m != "":
		return m
	case len(body) > 0:
		return "POST"
	}
	return "GET"
}

// Login approves a browser sign-in: the /#!/admin page shows a code, and
// this signs the approval with your key, after showing who's asking.
func Login(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	yes := fs.Bool("yes", false, "approve without asking")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return cli.ErrUsage
	}
	c, err := client.Open(*o)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return pairPhone(c, o.URL, *yes)
	}
	target := client.APIURL(o.URL, "/login/"+url.PathEscape(pos[0]))
	r, err := c.Call("GET", target, nil, "")
	if err != nil {
		return err
	}
	var info struct{ Code, IP, Agent, Age string }
	if err := json.Unmarshal(r.Body, &info); err != nil {
		return err
	}
	fmt.Printf("sign-in %s at %s\n  from %s, %s ago\n  %s\n",
		info.Code, o.URL, info.IP, info.Age, info.Agent)
	if !*yes {
		ok, err := trust.Ask("approve it, as your key? [y/N] ")
		if err != nil {
			return errors.New("no terminal to confirm on (pass -yes)")
		}
		if !ok {
			return errors.New("not approved")
		}
	}
	r, err = c.Call("POST", target, nil, "")
	if err != nil {
		return err
	}
	var out struct{ As string }
	json.Unmarshal(r.Body, &out)
	fmt.Printf("approved: the browser is signed in as %s\n", out.As)
	return nil
}

// pairPhone is "porch login" without a code: a QR code to scan with a phone, which then asks
// to sign in; approve it here (pkg/api/pair.go). A new QR code replaces an unused one
// every 90 seconds, for up to 10 minutes.
func pairPhone(c *client.Conn, base string, yes bool) error {
	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		r, err := c.Call("POST", client.APIURL(base, "/login/pair"), nil, "")
		if err != nil {
			return err
		}
		var p struct{ Token, URL string }
		if err := json.Unmarshal(r.Body, &p); err != nil {
			return err
		}
		code, err := qr.Encode(p.URL)
		if err != nil {
			return err
		}
		fmt.Printf("\nScan with your phone's camera to sign it in:\n\n%s\n%s\n\nwaiting… (Ctrl-C to stop)\n",
			code.Terminal(), p.URL)
		target := client.APIURL(base, "/login/pair/"+url.PathEscape(p.Token))
		for {
			time.Sleep(2 * time.Second)
			r, err := c.Do("GET", target, nil, "")
			if err != nil {
				return err
			}
			if r.Status == http.StatusNotFound {
				break // expired unused: a new one
			}
			if err := r.Err(); err != nil {
				return err
			}
			var st struct{ Status, Code, IP, Agent, Age string }
			if err := json.Unmarshal(r.Body, &st); err != nil {
				return err
			}
			if st.Status != "asking" {
				continue
			}
			fmt.Printf("sign-in %s (the phone shows it too)\n  from %s, %s ago\n  %s\n", st.Code, st.IP, st.Age, st.Agent)
			ok := yes
			if !yes {
				if ok, err = trust.Ask("approve it, as your key? [y/N] "); err != nil {
					return errors.New("no terminal to confirm on (pass -yes)")
				}
			}
			if !ok {
				c.Call("DELETE", target, nil, "")
				return errors.New("declined")
			}
			if _, err := c.Call("POST", target, nil, ""); err != nil {
				return err
			}
			fmt.Println("approved: the phone is signed in")
			return nil
		}
	}
	return errors.New("no phone in 10 minutes")
}

// MusicPull is "porch music-pull DIR": the site's converted tracks (public files, never the
// originals) into DIR, for the GitHub Pages copy (make music-pull).
func MusicPull(fs *flag.FlagSet, args []string) error {
	base := fs.String("url", siteURL(), "site URL; default $PORCH_URL, else "+DefaultURL)
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return cli.ErrUsage
	}
	c := &http.Client{Timeout: 5 * time.Minute}
	return music.Pull(context.Background(), c, *base, pos[0], func(s string) { fmt.Println(s) })
}

// BlogPages is "porch blog-pages DIR OUT": a page for each post in DIR, OUT/<slug>/index.html,
// from the built blog page (-shell), with the post's title and summary for link previews.
func BlogPages(fs *flag.FlagSet, args []string) error {
	shellPath := fs.String("shell", "dist/blog/index.html", "the built blog page")
	origin := fs.String("url", siteURL(), "the site's URL, for the pages' links")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return cli.ErrUsage
	}
	shell, err := os.ReadFile(*shellPath)
	if err != nil {
		return err
	}
	n, err := blog.WritePages(pos[0], shell, *origin, pos[1])
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "%d post pages in %s\n", n, pos[1])
	return nil
}
