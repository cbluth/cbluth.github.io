package cmd

// porch run: your own site on this machine, with nothing to set up. Everything lives in
// the data folder (~/.local/share/porch): the admin key (made on first run), the server
// key, a self-signed TLS cert (tls/site.crt, which the porch client trusts), browser sessions
// and uploads, and an optional config.yaml over run's defaults (https://localhost:8080, or a
// free port; the app built into this binary; no upstream).
// It prints a one-time link that signs a browser in as admin; porch admin-link prints
// another.

import (
	"crypto/ed25519"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cobin.io/pkg/api"
	"cobin.io/pkg/auth"
	"cobin.io/pkg/cli"
	"cobin.io/pkg/config"
	"cobin.io/pkg/keys"
	"cobin.io/pkg/server"
	"cobin.io/pkg/webapp"
)

// dataDir is porch run's folder: $XDG_DATA_HOME/porch, else ~/.local/share/porch.
func dataDir() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "porch")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "porch-data"
	}
	return filepath.Join(home, ".local", "share", "porch")
}

// adminKey is the data folder's admin key, made the first time.
func adminKey(dir string) (ed25519.PrivateKey, error) {
	p := filepath.Join(dir, "admin.key")
	k, err := keys.Load(p)
	if errors.Is(err, fs.ErrNotExist) {
		return keys.Write(p)
	}
	return k, err
}

// claimLink is a one-time admin sign-in link for the site at url.
func claimLink(url string, k ed25519.PrivateKey) string {
	return url + "/#!/admin/claim/" + api.NewClaimToken(api.ClaimSecret(k), time.Now(), api.ClaimTTL)
}

// signedIn reports whether the data folder has any browser sessions.
func signedIn(dir string) bool {
	entries, _ := os.ReadDir(filepath.Join(dir, "sessions"))
	for _, e := range entries {
		if len(e.Name()) == 64 {
			return true
		}
	}
	return false
}

// RunSite is "porch run".
func RunSite(version string) Run {
	return func(fs *flag.FlagSet, args []string) error {
		dir := fs.String("data", dataDir(), "where the site keeps its keys, uploads and config.yaml")
		addr := fs.String("addr", "127.0.0.1:8080", "listen address (port in use: a free one)")
		pos, err := cli.Parse(fs, args)
		if err != nil {
			return err
		}
		if len(pos) > 0 {
			return cli.ErrUsage
		}
		if err := os.MkdirAll(*dir, 0o700); err != nil {
			return err
		}
		k, err := adminKey(*dir)
		if err != nil {
			return fmt.Errorf("admin key: %w", err)
		}
		base := config.Default()
		base.Addr, base.DataDir, base.Upstream = *addr, *dir, ""
		base.Log.Level = "warn" // a quiet terminal; config.yaml can say otherwise
		cfg, err := config.LoadOver(base, filepath.Join(*dir, "config.yaml"), false)
		if err != nil {
			return fmt.Errorf("config: %w", err)
		}
		pub := k.Public().(ed25519.PublicKey)
		cfg.API.PublicKeys = append(cfg.API.PublicKeys,
			config.Key{Key: auth.FormatPublicKey(pub), Label: "admin", Roles: []string{"admin"}})
		web := webapp.FS()
		if web == nil && cfg.Upstream == "" {
			fmt.Fprintln(os.Stderr, "note: this porch has no web app built in (make build); serving uploads only")
		}
		log := cfg.Log.Logger()
		ready := func(url string) {
			os.WriteFile(filepath.Join(*dir, "url"), []byte(url+"\n"), 0o600) // for porch admin-link
			fmt.Printf("porch is running: %s\n  data: %s\n", url, *dir)
			if signedIn(*dir) {
				fmt.Println("  a new admin sign-in link: porch admin-link")
			} else {
				fmt.Printf("\nsign in as admin (works once, within %d minutes):\n  %s\n\n", int(api.ClaimTTL.Minutes()), claimLink(url, k))
			}
		}
		err = server.RunWith(log, cfg, version, server.Options{Web: web, Claim: &api.Claim{Key: pub,
			Secret: api.ClaimSecret(k)}, AnyPort: true, Ready: ready})
		if err != nil {
			return err
		}
		return nil
	}
}

// AdminLink is "porch admin-link": a new one-time admin sign-in link for porch run's site.
func AdminLink(fs *flag.FlagSet, args []string) error {
	dir := fs.String("data", dataDir(), "porch run's data folder")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return cli.ErrUsage
	}
	k, err := keys.Load(filepath.Join(*dir, "admin.key"))
	if err != nil {
		return fmt.Errorf("no site here (run porch run first): %w", err)
	}
	b, err := os.ReadFile(filepath.Join(*dir, "url"))
	if err != nil {
		return fmt.Errorf("no address recorded (start it with porch run): %w", err)
	}
	fmt.Printf("sign in as admin (works once, within %d minutes):\n  %s\n", int(api.ClaimTTL.Minutes()), claimLink(strings.TrimSpace(string(b)), k))
	return nil
}
