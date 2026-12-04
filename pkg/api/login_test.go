package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
)

func TestBrowserLogin(t *testing.T) {
	adminPub, adminKey, _ := ed25519.GenerateKey(rand.Reader)
	readerPub, readerKey, _ := ed25519.GenerateKey(rand.Reader)
	roles, _ := acl.ParseRoles(map[string][]string{"reader": {"GET /api/whoami", "* /api/login/*"}})
	all, _ := roles.Rules([]string{acl.Admin}, nil)
	read, _ := roles.Rules([]string{"reader"}, nil)
	policy := acl.NewPolicy([]*acl.Principal{
		{Key: adminPub, Label: "admin", Roles: []string{acl.Admin}, Rules: all},
		{Key: readerPub, Label: "ro", Roles: []string{"reader"}, Rules: read},
	})
	h := New(Config{Verifier: auth.NewVerifierFunc(policy.Keys, time.Minute), Policy: policy,
		LoginTTL: time.Hour, PurgeCache: func() int { return 0 }})

	do := func(method, path, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cobin.io"+path, strings.NewReader(body))
		if edit != nil {
			edit(r)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	signed := func(key ed25519.PrivateKey) func(*http.Request) {
		return func(r *http.Request) { auth.Sign(r, nil, key, time.Now()) }
	}
	start := func() (id, code, poll string) {
		rec := do("POST", "/api/login", "", func(r *http.Request) {
			r.Header.Set("User-Agent", "TestBrowser/1")
			r.Header.Set("CF-Connecting-IP", "203.0.113.7")
		})
		var out struct{ ID, Code, Poll string }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
			t.Fatalf("start: %d %s", rec.Code, rec.Body)
		}
		return out.ID, out.Code, out.Poll
	}
	pollBody := func(id, poll string) string { return `{"id":"` + id + `","poll":"` + poll + `"}` }
	cookieOf := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == CookieName {
				return c
			}
		}
		return nil
	}

	id, code, poll := start()
	if rec := do("POST", "/api/login/poll", pollBody(id, poll), nil); rec.Code != 202 {
		t.Fatalf("pending poll: %d", rec.Code)
	}
	if rec := do("POST", "/api/login/poll", pollBody(id, "wrong"), nil); rec.Code != 404 {
		t.Fatalf("wrong secret: %d", rec.Code)
	}
	if rec := do("GET", "/api/login/"+code, "", nil); rec.Code != 401 {
		t.Fatalf("unsigned info: %d", rec.Code)
	}
	rec := do("GET", "/api/login/"+strings.ToLower(code), "", signed(adminKey))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "203.0.113.7") || !strings.Contains(rec.Body.String(), "TestBrowser/1") {
		t.Fatalf("info: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/login/"+code, "", signed(adminKey)); rec.Code != 200 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/login/"+code, "", signed(adminKey)); rec.Code != 404 {
		t.Fatalf("approved twice: %d", rec.Code)
	}
	rec = do("POST", "/api/login/poll", pollBody(id, poll), nil)
	c := cookieOf(rec)
	if rec.Code != 200 || c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("poll after approve: %d %+v", rec.Code, c)
	}
	if rec := do("POST", "/api/login/poll", pollBody(id, poll), nil); rec.Code != 404 {
		t.Fatalf("token handed out twice: %d", rec.Code)
	}

	browser := func(r *http.Request) { r.AddCookie(c); r.Header.Set(BrowserHeader, "1") }
	if rec := do("GET", "/api/whoami", "", browser); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"via":"browser"`) {
		t.Fatalf("browser whoami: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/cache/purge", "", browser); rec.Code != 200 {
		t.Fatalf("admin browser purge: %d", rec.Code)
	}
	if rec := do("GET", "/api/whoami", "", func(r *http.Request) { r.AddCookie(c) }); rec.Code != 401 {
		t.Fatalf("cookie without header: %d", rec.Code)
	}
	rec = do("GET", "/api/sessions", "", browser)
	var list struct {
		Sessions []struct {
			ID, Who, IP, Agent string
			Created            int64
			Current            bool
		}
	}
	json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Sessions) != 1 || !list.Sessions[0].Current ||
		list.Sessions[0].Who != "admin" || list.Sessions[0].IP != "203.0.113.7" ||
		list.Sessions[0].Agent != "TestBrowser/1" || list.Sessions[0].Created == 0 {
		t.Fatalf("sessions: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/sessions", "", signed(readerKey)); rec.Code != 403 {
		t.Fatalf("reader lists sessions: %d", rec.Code)
	}
	if rec := do("DELETE", "/api/sessions/nope", "", signed(adminKey)); rec.Code != 404 {
		t.Fatalf("revoke unknown: %d", rec.Code)
	}
	_, code2, _ := start()
	if rec := do("GET", "/api/login/"+code2, "", browser); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"here":`) {
		t.Fatalf("browser looking at a login: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/login/"+code2, "", browser); rec.Code != 200 {
		t.Fatalf("browser approving a login: %d", rec.Code)
	}
	if rec := do("POST", "/api/logout", "", browser); rec.Code != 200 {
		t.Fatalf("logout: %d", rec.Code)
	}
	if rec := do("GET", "/api/whoami", "", browser); rec.Code != 401 {
		t.Fatalf("after logout: %d", rec.Code)
	}

	// a reader's approval gives a reader's browser
	id, code, poll = start()
	do("POST", "/api/login/"+code, "", signed(readerKey))
	rc := cookieOf(do("POST", "/api/login/poll", pollBody(id, poll), nil))
	rb := func(r *http.Request) { r.AddCookie(rc); r.Header.Set(BrowserHeader, "1") }
	if rec := do("GET", "/api/whoami", "", rb); rec.Code != 200 {
		t.Fatalf("reader browser whoami: %d", rec.Code)
	}
	if rec := do("POST", "/api/cache/purge", "", rb); rec.Code != 403 {
		t.Fatalf("reader browser purge: %d", rec.Code)
	}
	json.Unmarshal(do("GET", "/api/sessions", "", signed(adminKey)).Body.Bytes(), &list)
	if len(list.Sessions) != 1 || list.Sessions[0].Who != "ro" || list.Sessions[0].Current {
		t.Fatalf("sessions after reader login: %+v", list.Sessions)
	}
	if rec := do("DELETE", "/api/sessions/"+list.Sessions[0].ID, "", signed(adminKey)); rec.Code != 200 {
		t.Fatalf("revoke: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/whoami", "", rb); rec.Code != 401 {
		t.Fatalf("revoked browser: %d", rec.Code)
	}
}

func TestLoginDisabled(t *testing.T) {
	h := New(Config{})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/login", nil))
	if rec.Code != 404 {
		t.Fatalf("login with LoginTTL 0: %d", rec.Code)
	}
}

func TestBrowserSessionsOnDisk(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	all, _ := acl.Roles{acl.Admin: {{Method: "*", Path: "*"}}}.Rules([]string{acl.Admin}, nil)
	policy := acl.NewPolicy([]*acl.Principal{{Key: pub, Label: "me", Roles: []string{acl.Admin}, Rules: all}})
	dir := t.TempDir() + "/sessions"
	newH := func() http.Handler {
		return New(Config{Verifier: auth.NewVerifierFunc(policy.Keys, time.Minute), Policy: policy,
			LoginTTL: time.Hour, LoginDir: dir})
	}
	do := func(h http.Handler, method, path, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cobin.io"+path, strings.NewReader(body))
		if edit != nil {
			edit(r)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	h := newH()
	var st struct{ ID, Code, Poll string }
	json.Unmarshal(do(h, "POST", "/api/login", "", nil).Body.Bytes(), &st)
	do(h, "POST", "/api/login/"+st.Code, "", func(r *http.Request) { auth.Sign(r, nil, key, time.Now()) })
	rec := do(h, "POST", "/api/login/poll", `{"id":"`+st.ID+`","poll":"`+st.Poll+`"}`, nil)
	var c *http.Cookie
	for _, k := range rec.Result().Cookies() {
		if k.Name == CookieName {
			c = k
		}
	}
	if c == nil {
		t.Fatalf("no cookie: %d %s", rec.Code, rec.Body)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("%d session files", len(entries))
	}
	b, _ := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if strings.Contains(string(b), c.Value) || strings.Contains(entries[0].Name(), c.Value) {
		t.Fatal("token stored on disk")
	}
	if fi, _ := os.Stat(filepath.Join(dir, entries[0].Name())); fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", fi.Mode())
	}

	browser := func(r *http.Request) { r.AddCookie(c); r.Header.Set(BrowserHeader, "1") }
	h = newH() // restart
	if rec := do(h, "GET", "/api/whoami", "", browser); rec.Code != 200 {
		t.Fatalf("after restart: %d %s", rec.Code, rec.Body)
	}
	do(h, "POST", "/api/logout", "", browser)
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("logout left %d files", len(entries))
	}
	if rec := do(newH(), "GET", "/api/whoami", "", browser); rec.Code != 401 {
		t.Fatalf("after logout and restart: %d", rec.Code)
	}

	// an expired file is dropped at load
	old := filepath.Join(dir, strings.Repeat("a", 64))
	os.WriteFile(old, []byte(`{"key":"`+auth.FormatPublicKey(pub)+`","expires":1}`), 0o600)
	newH()
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("expired session file kept")
	}
}
