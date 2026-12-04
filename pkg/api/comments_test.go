package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/comments"
)

func TestComments(t *testing.T) {
	st, _ := comments.Open(t.TempDir())
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	h := New(Config{Comments: st, CommentOrigins: []string{"https://cbluth.github.io"},
		Verifier: auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute)})
	do := func(method, path, origin, ip, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cobin.io"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		r.Header.Set("User-Agent", "Mozilla/5.0 Firefox/140")
		r.Header.Set("CF-Connecting-IP", ip)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	const p = "/api/blog/hello-world/comments"

	if rec := do("POST", p, "https://evil.example", "1", `{"body":"x"}`); rec.Code != 403 {
		t.Fatalf("other origin: %d", rec.Code)
	}
	if rec := do("POST", p, "", "1", `{"body":"x"}`); rec.Code != 403 {
		t.Fatalf("no origin: %d", rec.Code)
	}
	if rec := do("POST", p, "https://cobin.io", "1", `{"name":"Ada","link":"javascript:x","body":"x"}`); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), "link") {
		t.Fatalf("bad link: %d %s", rec.Code, rec.Body)
	}
	rec := do("POST", p, "https://cbluth.github.io", "1", `{"name":"Ada","link":"ada.dev","body":"Nice post"}`)
	if rec.Code != 201 || rec.Header().Get("Access-Control-Allow-Origin") != "https://cbluth.github.io" {
		t.Fatalf("from Pages: %d %v", rec.Code, rec.Header())
	}
	var c comments.Comment
	json.Unmarshal(rec.Body.Bytes(), &c)
	if rec := do("POST", p, "https://cobin.io", "2", `{"name":"Bot","email":"x@y","body":"spam"}`); rec.Code != 201 {
		t.Fatalf("honeypot: %d", rec.Code)
	}
	do("POST", p, "https://cobin.io", "4", `{"body":"Thanks"}`)
	do("POST", p, "https://cobin.io", "1", `{"body":"again"}`)
	if rec := do("POST", p, "https://cobin.io", "1", `{"body":"and again"}`); rec.Code != 429 {
		t.Fatalf("rate limit: %d", rec.Code)
	}

	rec = do("GET", p, "", "3", "")
	var list struct{ Comments []comments.Comment }
	json.Unmarshal(rec.Body.Bytes(), &list)
	if rec.Code != 200 || len(list.Comments) != 3 || list.Comments[0].Link != "https://ada.dev" {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/blog/..x/comments", "", "3", ""); rec.Code != 404 {
		t.Fatalf("bad slug: %d", rec.Code)
	}

	if rec := do("DELETE", p+"/"+c.ID, "", "3", ""); rec.Code != 401 {
		t.Fatalf("unsigned delete: %d", rec.Code)
	}
	for _, path := range []string{"/api/comments", p + "/" + c.ID} {
		method := map[bool]string{true: "GET", false: "DELETE"}[path == "/api/comments"]
		r := httptest.NewRequest(method, "https://cobin.io"+path, nil)
		auth.Sign(r, nil, key, time.Now())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code/100 != 2 {
			t.Fatalf("signed %s %s: %d %s", method, path, rec.Code, rec.Body)
		}
	}
	if cs, _ := st.List("hello-world"); len(cs) != 2 {
		t.Fatalf("not deleted: %+v", cs)
	}
}
