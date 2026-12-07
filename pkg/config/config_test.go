package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, s string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoad(t *testing.T) {
	for _, k := range []string{"ADDR", "UPSTREAM", "LOG_LEVEL", "LOG_FORMAT", "TLS_CERT", "TLS_KEY", "API_SERVER_KEY", "API_PUBLIC_KEYS", "OVERLAY_DIR", "DATA_DIR", "ORIGIN"} {
		t.Setenv(k, "")
	}

	t.Run("missing optional file gives defaults", func(t *testing.T) {
		c, err := Load(filepath.Join(t.TempDir(), "nope.yaml"), false)
		if err != nil || !reflect.DeepEqual(c, Default()) {
			t.Fatalf("got %+v, %v", c, err)
		}
	})

	t.Run("missing required file errors", func(t *testing.T) {
		if _, err := Load(filepath.Join(t.TempDir(), "nope.yaml"), true); err == nil {
			t.Fatal("want error")
		}
	})

	t.Run("empty file gives defaults", func(t *testing.T) {
		c, err := Load(write(t, ""), true)
		if err != nil || !reflect.DeepEqual(c, Default()) {
			t.Fatalf("got %+v, %v", c, err)
		}
	})

	t.Run("file overrides defaults, keeps the rest", func(t *testing.T) {
		c, err := Load(write(t, "upstream: http://localhost:8000\nlog:\n  format: json\n"), true)
		if err != nil {
			t.Fatal(err)
		}
		if c.Upstream != "http://localhost:8000" || c.Log.Format != "json" || c.Log.Level != "info" || c.Addr != Default().Addr {
			t.Fatalf("got %+v", c)
		}
	})

	t.Run("API_PUBLIC_KEYS replaces the file's keys", func(t *testing.T) {
		t.Setenv("API_PUBLIC_KEYS", "cOPclLjhEax1McygHgQdJwR7SUtAvaF2JrUBuYnNIzk= dev, ")
		c, err := Load(write(t, "api:\n  public_keys: [x]\n"), true)
		want := Key{Key: "cOPclLjhEax1McygHgQdJwR7SUtAvaF2JrUBuYnNIzk=", Label: "dev", Roles: []string{"admin"}}
		if err != nil || len(c.API.PublicKeys) != 1 || !reflect.DeepEqual(c.API.PublicKeys[0], want) {
			t.Fatalf("got %v, %v", c.API.PublicKeys, err)
		}
	})

	t.Run("data_dir fills unset paths only", func(t *testing.T) {
		c, err := Load(write(t, "data_dir: /d\napi:\n  server_key: /k\n"), true)
		if err != nil || c.TLS.Cert != "/d/tls/site.crt" || c.TLS.Key != "/d/tls/site.key" ||
			c.API.ServerKey != "/k" || c.Overlay.Dir != "/d/overlay" {
			t.Fatalf("got %+v, %v", c, err)
		}
	})

	t.Run("ReadPEM takes inline PEM or a path", func(t *testing.T) {
		pem := "-----BEGIN PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----\n"
		if b, err := ReadPEM(pem); err != nil || string(b) != pem {
			t.Fatalf("inline: %q, %v", b, err)
		}
		if b, err := ReadPEM(write(t, pem)); err != nil || string(b) != pem {
			t.Fatalf("path: %q, %v", b, err)
		}
	})

	t.Run("scoped keys, roles, federation", func(t *testing.T) {
		k := "cOPclLjhEax1McygHgQdJwR7SUtAvaF2JrUBuYnNIzk="
		c, err := Load(write(t, `
origin: https://cobin.io
api:
  roles:
    reader: ["GET /api/files*"]
  public_keys:
    - `+k+` me
    - {key: `+k+`, label: ro, roles: [reader], allow: ["GET /api/whoami"]}
federation:
  sites:
    - {origin: https://friend.example, server_key: `+k+`, roles: [reader]}
`), true)
		if err != nil {
			t.Fatal(err)
		}
		if c.API.PublicKeys[0].Roles[0] != "admin" || c.API.PublicKeys[1].Label != "ro" || len(c.Federation.Sites) != 1 {
			t.Fatalf("got %+v", c)
		}
		policy, _ := c.API.Policy()
		if len(policy.Local("admin")) != 1 {
			t.Fatal("admins")
		}
		for name, bad := range map[string]string{
			"unknown role":    "api:\n  public_keys: [{key: " + k + ", roles: [nope]}]\n",
			"no permissions":  "api:\n  public_keys: [{key: " + k + "}]\n",
			"bad rule":        "api:\n  public_keys: [{key: " + k + ", allow: [GET]}]\n",
			"admin redefined": "api:\n  roles: {admin: [\"GET /\"]}\n",
			"http site":       "federation:\n  sites: [{origin: http://x.example, server_key: " + k + ", roles: [admin]}]\n",
			"unpinned site":   "federation:\n  sites: [{origin: https://x.example, roles: [admin]}]\n",
			"origin path":     "origin: https://cobin.io/x\n",
		} {
			if _, err := Load(write(t, bad), true); err == nil {
				t.Errorf("%s: accepted", name)
			}
		}
	})

	t.Run("env overrides file", func(t *testing.T) {
		t.Setenv("ADDR", "0.0.0.0:9000")
		t.Setenv("LOG_LEVEL", "debug")
		c, err := Load(write(t, "addr: 127.0.0.1:1\nlog:\n  level: warn\n"), true)
		if err != nil || c.Addr != "0.0.0.0:9000" || c.Log.Level != "debug" {
			t.Fatalf("got %+v, %v", c, err)
		}
	})

	t.Run("empty upstream means none", func(t *testing.T) {
		c, err := Load(write(t, "upstream: \"\"\n"), true)
		if err != nil || c.Upstream != "" {
			t.Fatalf("got %q, %v", c.Upstream, err)
		}
	})

	t.Run("api keys and skew", func(t *testing.T) {
		c, err := Load(write(t, "api:\n  public_keys:\n    - 4yqqeRXOubRJ0bpQ6ioouxpuAfkL2iRaLR2HaX0YomU= me\n  max_skew: 30s\n"), true)
		if err != nil || len(c.API.PublicKeys) != 1 || c.API.MaxSkew != 30*time.Second {
			t.Fatalf("got %+v, %v", c.API, err)
		}
	})

	for _, tt := range []struct{ name, yaml, want string }{
		{"unknown key", "upstrem: x\n", "upstrem"},
		{"bad addr", "addr: nope\n", "addr"},
		{"bad upstream", "upstream: cbluth.github.io\n", "upstream"},
		{"bad level", "log:\n  level: loud\n", "log.level"},
		{"bad format", "log:\n  format: xml\n", "log.format"},
		{"bad key", "api:\n  public_keys: [nope]\n", "api.public_keys[0]"},
		{"bad skew", "api:\n  max_skew: 0s\n", "api.max_skew"},
		{"bad cache", "cache:\n  max_mb: 0\n", "cache"},
		{"bad overlay", "overlay:\n  max_mb: 100\n", "overlay.max_mb"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(write(t, tt.yaml), true)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want mention of %q", err, tt.want)
			}
		})
	}
}
