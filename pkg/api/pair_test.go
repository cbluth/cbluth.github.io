package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
)

func TestPair(t *testing.T) {
	adminPub, adminKey, _ := ed25519.GenerateKey(rand.Reader)
	otherPub, otherKey, _ := ed25519.GenerateKey(rand.Reader)
	roles, _ := acl.ParseRoles(nil)
	all, _ := roles.Rules([]string{acl.Admin}, nil)
	policy := acl.NewPolicy([]*acl.Principal{
		{Key: adminPub, Label: "admin", Roles: []string{acl.Admin}, Rules: all},
		{Key: otherPub, Label: "other", Roles: []string{acl.Admin}, Rules: all},
	})
	h := New(Config{Verifier: auth.NewVerifierFunc(policy.Keys, time.Minute), Policy: policy, LoginTTL: time.Hour})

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
	var desk *http.Cookie
	browser := func(r *http.Request) { r.AddCookie(desk); r.Header.Set(BrowserHeader, "1") }
	phone := func(r *http.Request) {
		r.Header.Set("User-Agent", "Phone/1")
		r.Header.Set("CF-Connecting-IP", "198.51.100.9")
	}
	type started struct{ ID, Code, Poll string }
	signIn := func(pairToken string) (started, int) {
		body := ""
		if pairToken != "" {
			body = `{"pair":"` + pairToken + `"}`
		}
		rec := do("POST", "/api/login", body, phone)
		var s started
		json.Unmarshal(rec.Body.Bytes(), &s)
		return s, rec.Code
	}
	poll := func(s started) *httptest.ResponseRecorder {
		return do("POST", "/api/login/poll", `{"id":"`+s.ID+`","poll":"`+s.Poll+`"}`, nil)
	}
	cookie := func(rec *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == CookieName {
				return c
			}
		}
		return nil
	}

	// the desktop browser signs in the usual way (the terminal approves its code)
	s, _ := signIn("")
	do("POST", "/api/login/"+s.Code, "", signed(adminKey))
	desk = cookie(poll(s))

	// it can approve a code too (the other way round: the new browser's QR code), and that
	// session ends no later than its own
	s2, _ := signIn("")
	if rec := do("POST", "/api/login/"+s2.Code, "", browser); rec.Code != 200 {
		t.Fatalf("browser approving a code: %d", rec.Code)
	}
	if c := cookie(poll(s2)); c == nil || c.Expires.After(desk.Expires) {
		t.Fatalf("approved by a browser: %+v, desk %v", c, desk.Expires)
	}

	// it makes a QR code
	rec := do("POST", "/api/login/pair", "", browser)
	var qr struct{ Token, URL, SVG string }
	if json.Unmarshal(rec.Body.Bytes(), &qr); rec.Code != 200 || qr.URL != "https://cobin.io/#!/admin/pair/"+qr.Token ||
		!strings.HasPrefix(qr.SVG, "<svg") {
		t.Fatalf("pair: %d %s", rec.Code, rec.Body)
	}
	status := func(edit func(*http.Request)) (int, string) {
		rec := do("GET", "/api/login/pair/"+qr.Token, "", edit)
		return rec.Code, rec.Body.String()
	}
	if code, body := status(browser); code != 200 || !strings.Contains(body, `"waiting"`) {
		t.Fatal(code, body)
	}

	// the phone opens it; a second phone can't
	ph, code := signIn(qr.Token)
	if code != 200 {
		t.Fatal("phone sign-in", code)
	}
	if _, code := signIn(qr.Token); code != 404 {
		t.Fatal("second phone", code)
	}
	if _, code := signIn("nope"); code != 404 {
		t.Fatal("unknown token", code)
	}
	if code, body := status(browser); code != 200 || !strings.Contains(body, `"asking"`) ||
		!strings.Contains(body, ph.Code) || !strings.Contains(body, "Phone/1") {
		t.Fatal(code, body)
	}

	// only its maker sees or approves it
	if code, _ := status(signed(otherKey)); code != 404 {
		t.Fatal("other key sees it", code)
	}
	if rec := do("POST", "/api/login/pair/"+qr.Token, "", signed(otherKey)); rec.Code != 404 {
		t.Fatal("other key approves", rec.Code)
	}
	if rec := poll(ph); rec.Code != 202 {
		t.Fatal("not approved yet", rec.Code)
	}
	if rec := do("POST", "/api/login/pair/"+qr.Token, "", browser); rec.Code != 200 {
		t.Fatal("approve", rec.Code, rec.Body)
	}
	rec = poll(ph)
	pc := cookie(rec)
	if rec.Code != 200 || pc == nil {
		t.Fatal("phone poll", rec.Code)
	}
	// the phone's session ends no later than the desktop's (which started first)
	if pc.MaxAge > desk.MaxAge {
		t.Fatalf("phone session %ds outlives the desktop's %ds", pc.MaxAge, desk.MaxAge)
	}
	r := httptest.NewRequest("GET", "https://cobin.io/api/whoami", nil)
	r.AddCookie(pc)
	r.Header.Set(BrowserHeader, "1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "admin") {
		t.Fatal("phone whoami", w.Code, w.Body)
	}

	// decline: the phone's sign-in ends
	rec = do("POST", "/api/login/pair", "", signed(adminKey)) // from a key (the CLI)
	json.Unmarshal(rec.Body.Bytes(), &qr)
	ph, _ = signIn(qr.Token)
	if rec := do("DELETE", "/api/login/pair/"+qr.Token, "", signed(adminKey)); rec.Code != 200 {
		t.Fatal("decline", rec.Code)
	}
	if rec := poll(ph); rec.Code != 404 {
		t.Fatal("declined phone poll", rec.Code)
	}
}

func TestPairCapsSession(t *testing.T) {
	l := newLogins(time.Hour, "")
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	until := time.Now().Add(10 * time.Minute)
	p := l.newPair(pub, until)
	in, secret := l.start("ip", "agent")
	if !l.attach(p.token, in) {
		t.Fatal("attach")
	}
	in.approvedBy, in.until = p.by, p.until
	_, end, ok := l.poll(in.id, secret)
	if !ok || !end.Equal(until) {
		t.Fatalf("session ends %v, want %v", end, until)
	}
}
