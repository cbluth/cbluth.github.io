package client

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"cobin.io/pkg/overlay"
)

func TestAPIURL(t *testing.T) {
	for in, want := range map[string]string{
		"/whoami":      "https://cobin.io/api/whoami",
		"whoami":       "https://cobin.io/api/whoami",
		"/api/whoami":  "https://cobin.io/api/whoami",
		"/whoami?x=1":  "https://cobin.io/api/whoami?x=1",
		"/cache/purge": "https://cobin.io/api/cache/purge",
		"/apiary":      "https://cobin.io/api/apiary",
		"/api":         "https://cobin.io/api",
	} {
		if got := APIURL("https://cobin.io/", in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestSyncPlan(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, data string) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(data), 0o644)
	}
	write("index.html", "home")
	write("img/me.png", "png v2")
	write("same.txt", "same")
	write(".git/config", "x")
	write(".hidden", "x")
	write("bad?name.txt", "x")

	local, skipped, err := LocalFiles(dir, "/", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(local) != 3 || len(skipped) != 1 {
		t.Fatalf("local %v skipped %v", local, skipped)
	}
	if all, _, _ := LocalFiles(dir, "/", true); len(all) != 5 {
		t.Fatalf("-all: %d files", len(all))
	}
	if under, _, _ := LocalFiles(dir, "/site/", false); under["/site/img/me.png"].Path == "" {
		t.Fatalf("prefix: %v", under)
	}

	sha := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	remote := []overlay.Meta{
		{Path: "/img/me.png", SHA256: sha("png v1")},
		{Path: "/same.txt", SHA256: sha("same")},
		{Path: "/old.txt", SHA256: sha("old")},
	}
	plan := PlanSync(local, remote, true)
	var up []string
	for _, f := range plan.Upload {
		up = append(up, f.Path)
	}
	if !reflect.DeepEqual(up, []string{"/img/me.png", "/index.html"}) || plan.Upload[0].Remote == nil || plan.Upload[1].Remote != nil {
		t.Fatalf("upload %v", up)
	}
	if plan.Same != 1 || len(plan.Delete) != 1 || plan.Delete[0].Path != "/old.txt" {
		t.Fatalf("same %d delete %v", plan.Same, plan.Delete)
	}
	if plan := PlanSync(local, remote, false); len(plan.Delete) != 0 {
		t.Fatal("deleted without -delete")
	}
}
