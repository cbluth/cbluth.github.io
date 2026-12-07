// Package trust decides whether a server's response-signing key may speak for an origin:
// pinned (-server-key), or recorded per origin in a trust file (default ~/.config/porch/trusted), one per line:
//
//	https://cobin.io  kq3v...Q=
//
// A new origin is trusted after a prompt (terminal) or with -trust-new; a changed
// key is always an error and the file is never rewritten. -trust-file= (empty) keeps
// nothing, for a dev server whose key changes every start.
package trust

import (
	"bufio"
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cobin.io/pkg/auth"
)

// Options say how a key is trusted.
type Options struct {
	ServerKey string // pinned key (base64); skips the file
	New       bool   // trust a new origin without asking
	File      string // trusted keys per origin; empty keeps nothing
}

// DefaultFile is the trust file in a config folder (~/.config/porch/trusted), or "" without one.
func DefaultFile(dir string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "trusted")
}

// Check decides whether key may speak for origin.
func Check(origin string, key ed25519.PublicKey, o Options) error {
	got := auth.FormatPublicKey(key)
	if o.ServerKey != "" {
		want, err := auth.ParsePublicKey(o.ServerKey)
		if err != nil {
			return fmt.Errorf("-server-key: %w", err)
		}
		if !want.Equal(key) {
			return fmt.Errorf("server key for %s is %s, not the pinned %s", origin, got, auth.FormatPublicKey(want))
		}
		return nil
	}

	if o.File != "" {
		known, err := lookupTrusted(o.File, origin)
		if err != nil {
			return err
		}
		if known != nil {
			if !known.Equal(key) {
				return fmt.Errorf("server key for %s changed: trusted %s, got %s; if expected, remove its line from %s",
					origin, auth.FormatPublicKey(known), got, o.File)
			}
			return nil
		}
	}

	if !o.New {
		ok, err := Ask(fmt.Sprintf("new server %s, key %s, trust it? [y/N] ", origin, got))
		if err != nil {
			return fmt.Errorf("new server %s, key %s: not trusted (pass -trust-new or -server-key)", origin, got)
		}
		if !ok {
			return errors.New("not trusted")
		}
	}
	if o.File == "" {
		return nil
	}
	if err := appendTrusted(o.File, origin, got); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "trusted %s %s (saved to %s)\n", origin, got, o.File)
	return nil
}

func lookupTrusted(path, origin string) (ed25519.PublicKey, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		o, k, _ := strings.Cut(line, " ")
		if o != origin {
			continue
		}
		key, err := auth.ParsePublicKey(k)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, n, err)
		}
		return key, nil
	}
	return nil, sc.Err()
}

func appendTrusted(path, origin, key string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(f, "%s %s\n", origin, key); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Ask prompts on the terminal; it errors when there is none (scripts, CI).
func Ask(prompt string) (bool, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, err
	}
	defer tty.Close()
	fmt.Fprint(tty, prompt)
	line, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil {
		return false, err
	}
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes", nil
}
