package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
)

func TestDevices(t *testing.T) {
	adminPub, adminKey, _ := ed25519.GenerateKey(rand.Reader)
	roles, _ := acl.ParseRoles(map[string][]string{})
	all, _ := roles.Rules([]string{acl.Admin}, nil)
	policy := acl.NewPolicy([]*acl.Principal{{Key: adminPub, Label: "admin", Roles: []string{acl.Admin}, Rules: all}})
	dir := t.TempDir()
	cfg := Config{Verifier: auth.NewVerifierFunc(policy.Keys, time.Minute), Policy: policy,
		LoginTTL: time.Hour, LoginDir: dir, PurgeCache: func() int { return 0 }}
	h := New(cfg)

	do := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cobin.io"+path, strings.NewReader(body))
		if cookie != nil {
			r.AddCookie(cookie)
			r.Header.Set(BrowserHeader, "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	cookieOf := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == CookieName {
				return c
			}
		}
		t.Fatalf("no cookie: %d %s", rec.Code, rec.Body)
		return nil
	}

	// a browser signs in with a code
	rec := do("POST", "/api/login", "", nil)
	var lg struct{ ID, Code, Poll string }
	json.Unmarshal(rec.Body.Bytes(), &lg)
	r := httptest.NewRequest("POST", "https://cobin.io/api/login/"+lg.Code, strings.NewReader(""))
	auth.Sign(r, nil, adminKey, time.Now())
	rec = httptest.NewRecorder()
	if h.ServeHTTP(rec, r); rec.Code != 200 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	browser := cookieOf(do("POST", "/api/login/poll", `{"id":"`+lg.ID+`","poll":"`+lg.Poll+`"}`, nil))

	// and asks to be remembered
	devPub, devKey, _ := ed25519.GenerateKey(rand.Reader)
	if rec := do("POST", "/api/devices", `{"key":"`+auth.FormatPublicKey(devPub)+`"}`, nil); rec.Code != 401 {
		t.Fatalf("signed out: %d", rec.Code)
	}
	rec = do("POST", "/api/devices", `{"key":"`+auth.FormatPublicKey(devPub)+`","name":"phone"}`, browser)
	var dev struct{ ID string }
	if rec.Code != 201 || json.Unmarshal(rec.Body.Bytes(), &dev) != nil || dev.ID == "" {
		t.Fatalf("remember: %d %s", rec.Code, rec.Body)
	}

	signIn := func(key ed25519.PrivateKey, id string) *httptest.ResponseRecorder {
		var ch struct{ Nonce string }
		json.Unmarshal(do("POST", "/api/devices/challenge", "", nil).Body.Bytes(), &ch)
		sig := ed25519.Sign(key, []byte(DeviceLabel+"\ncobin.io\n"+ch.Nonce))
		b, _ := json.Marshal(map[string]string{"id": id, "nonce": ch.Nonce, "sig": base64.StdEncoding.EncodeToString(sig)})
		return do("POST", "/api/devices/signin", string(b), nil)
	}
	_, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	if rec := signIn(otherKey, dev.ID); rec.Code != 401 {
		t.Fatalf("wrong key: %d", rec.Code)
	}
	// after a restart (devices on disk), the device signs in on its own
	h = New(cfg)
	c := cookieOf(signIn(devKey, dev.ID))
	if rec := do("GET", "/api/whoami", "", c); rec.Code != 200 || !strings.Contains(rec.Body.String(), "admin") {
		t.Fatalf("whoami: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/devices", "", c); !strings.Contains(rec.Body.String(), `"name":"phone"`) {
		t.Fatalf("list: %s", rec.Body)
	}
	if rec := do("DELETE", "/api/devices/"+dev.ID, "", c); rec.Code != 200 {
		t.Fatalf("forget: %d", rec.Code)
	}
	if rec := signIn(devKey, dev.ID); rec.Code != 401 {
		t.Fatalf("forgotten: %d", rec.Code)
	}
}
