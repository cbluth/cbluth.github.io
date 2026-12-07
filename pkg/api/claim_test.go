package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
)

func TestClaim(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	roles, _ := acl.ParseRoles(nil)
	all, _ := roles.Rules([]string{acl.Admin}, nil)
	policy := acl.NewPolicy([]*acl.Principal{{Key: pub, Label: "admin", Roles: []string{acl.Admin}, Rules: all}})
	secret := ClaimSecret(priv)
	h := New(Config{Verifier: auth.NewVerifierFunc(policy.Keys, time.Minute), Policy: policy, LoginTTL: time.Hour,
		Claim: &Claim{Key: pub, Secret: secret}})
	claim := func(token string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("POST", "https://cobin.io/api/login/claim", strings.NewReader(`{"token":"`+token+`"}`)))
		return rec
	}

	token := NewClaimToken(secret, time.Now(), ClaimTTL)
	rec := claim(token)
	var cookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == CookieName {
			cookie = c
		}
	}
	if rec.Code != 200 || cookie == nil {
		t.Fatal("claim", rec.Code, rec.Body)
	}
	r := httptest.NewRequest("GET", "https://cobin.io/api/whoami", nil)
	r.AddCookie(cookie)
	r.Header.Set(BrowserHeader, "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"admin"`) {
		t.Fatal("whoami", w.Code, w.Body)
	}

	if claim(token).Code != 404 {
		t.Fatal("a used link worked again")
	}
	if claim(NewClaimToken(secret, time.Now().Add(-time.Hour), ClaimTTL)).Code != 404 {
		t.Fatal("an expired link worked")
	}
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	if claim(NewClaimToken(ClaimSecret(other), time.Now(), ClaimTTL)).Code != 404 {
		t.Fatal("another key's link worked")
	}
	if claim(token[:len(token)-2]+"AA").Code != 404 || claim("junk").Code != 404 {
		t.Fatal("a forged link worked")
	}
}
