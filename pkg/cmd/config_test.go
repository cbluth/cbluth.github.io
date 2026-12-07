package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	porch, old := filepath.Join(home, "porch"), filepath.Join(home, "site")
	if got := configDir(); got != porch {
		t.Fatalf("neither: %s", got)
	}
	os.Mkdir(old, 0o700)
	if got := configDir(); got != old {
		t.Fatalf("only the old one: %s", got)
	}
	os.Mkdir(porch, 0o700)
	if got := configDir(); got != porch {
		t.Fatalf("both: %s", got)
	}
	t.Setenv("PORCH_URL", "")
	t.Setenv("SITE_URL", "https://old.example")
	if siteURL() != "https://old.example" {
		t.Fatal("SITE_URL fallback")
	}
	t.Setenv("PORCH_URL", "https://new.example")
	if siteURL() != "https://new.example" {
		t.Fatal("PORCH_URL first")
	}
}
