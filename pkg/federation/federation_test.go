package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
)

func TestSignVerify(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	admin, _, _ := ed25519.GenerateKey(rand.Reader)
	now := time.Now()
	doc := Doc{Origin: "https://a.example", ServerKey: auth.FormatPublicKey(pub),
		Admins: []string{auth.FormatPublicKey(admin)}, Issued: now.Unix(), Expires: now.Add(time.Hour).Unix()}
	b, err := Sign(doc, key)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Verify(b, "https://a.example", pub, now); err != nil || got.Admins[0] != doc.Admins[0] {
		t.Fatalf("good doc: %v", err)
	}
	for name, c := range map[string]struct {
		b      []byte
		origin string
		pin    ed25519.PublicKey
		now    time.Time
	}{
		"tampered":     {[]byte(strings.Replace(string(b), "a.example", "b.example", 1)), "", nil, now},
		"wrong pin":    {b, "", other, now},
		"wrong origin": {b, "https://b.example", nil, now},
		"expired":      {b, "", nil, now.Add(2 * time.Hour)},
		"future":       {b, "", nil, now.Add(-time.Hour)},
	} {
		if _, err := Verify(c.b, c.origin, c.pin, c.now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestServeFetchRefresh(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	admin, _, _ := ed25519.GenerateKey(rand.Reader)
	srv := httptest.NewTLSServer(Handler(key, "", func() []ed25519.PublicKey { return []ed25519.PublicKey{admin} }))
	defer srv.Close()
	origin := srv.URL

	doc, err := Fetch(context.Background(), srv.Client(), origin, pub)
	if err != nil || len(doc.Admins) != 1 || doc.Origin != origin {
		t.Fatalf("fetch: %+v %v", doc, err)
	}

	rules := []acl.Rule{{Method: "GET", Path: "/api/whoami"}}
	policy := acl.NewPolicy(nil)
	f := &Refresher{Sites: []Site{{Origin: origin, ServerKey: pub, Roles: []string{"guest"}, Rules: rules}},
		Policy: policy, Client: srv.Client(), Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	f.expires = map[string]time.Time{}
	f.refresh(context.Background(), f.Sites[0])
	p := policy.Lookup(admin)
	if p == nil || p.Site != origin || !p.Allows("GET", "/api/whoami") || p.Allows("POST", "/api/cache/purge") {
		t.Fatalf("principal %+v", p)
	}

	// a pinned key the site doesn't have: nothing is trusted
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := Fetch(context.Background(), srv.Client(), origin, other); err == nil {
		t.Fatal("wrong pin fetched")
	}
	// redirects are not followed
	redir := httptest.NewTLSServer(http.RedirectHandler(srv.URL+Path, http.StatusFound))
	defer redir.Close()
	if _, err := Fetch(context.Background(), redir.Client(), redir.URL, pub); err == nil {
		t.Fatal("followed a redirect")
	}
}
