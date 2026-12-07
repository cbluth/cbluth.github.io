package acl

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
)

func TestRules(t *testing.T) {
	roles, err := ParseRoles(map[string][]string{"reader": {"GET /api/files*", "GET /api/whoami"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseRoles(map[string][]string{Admin: {"* *"}}); err == nil {
		t.Fatal("redefined admin")
	}
	rules, err := roles.Rules([]string{"reader"}, []string{"PUT /api/files/pub/*"})
	if err != nil {
		t.Fatal(err)
	}
	p := &Principal{Rules: rules}
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/files", true},
		{"HEAD", "/api/files/x", true},
		{"GET", "/api/whoami", true},
		{"POST", "/api/whoami", false},
		{"GET", "/api/whoami/x", false},
		{"PUT", "/api/files/pub/a.txt", true},
		{"PUT", "/api/files/a.txt", false},
		{"POST", "/api/cache/purge", false},
	} {
		if got := p.Allows(c.method, c.path); got != c.want {
			t.Errorf("%s %s: got %v", c.method, c.path, got)
		}
	}
	admin, _ := roles.Rules([]string{Admin}, nil)
	if !(&Principal{Rules: admin}).Allows("DELETE", "/api/anything") {
		t.Error("admin denied")
	}
	if _, err := roles.Rules([]string{"nope"}, nil); err == nil {
		t.Error("unknown role accepted")
	}
	for _, bad := range []string{"GET", "GET files", "GET /a /b"} {
		if _, err := ParseRule(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestPolicy(t *testing.T) {
	k1, _, _ := ed25519.GenerateKey(rand.Reader)
	k2, _, _ := ed25519.GenerateKey(rand.Reader)
	p := NewPolicy([]*Principal{{Key: k1, Label: "me", Roles: []string{Admin}}})
	if p.Lookup(k2) != nil || len(p.Keys()) != 1 {
		t.Fatal("unknown key found")
	}
	p.SetSite("https://friend.example", []*Principal{{Key: k2, Site: "https://friend.example"}})
	if pr := p.Lookup(k2); pr == nil || pr.Name() == "" || len(p.Keys()) != 2 {
		t.Fatal("site key missing")
	}
	p.SetSite("https://friend.example", nil)
	if p.Lookup(k2) != nil {
		t.Fatal("site key kept")
	}
	if len(p.Local(Admin)) != 1 {
		t.Fatal("admins")
	}
}
