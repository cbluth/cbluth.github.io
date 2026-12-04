package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/comments"
	"cobin.io/pkg/settings"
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

func TestCommentCheck(t *testing.T) {
	live, _ := settings.Open("", settings.Settings{Comments: true, CommentCheck: "work", CommentWorkBits: 8,
		Analytics: true, AnalyticsKeepDays: 90, UploadMaxMB: 25, CacheSeconds: 60, CacheMaxMB: 64, LoginHours: 12})
	st, _ := comments.Open("")
	h := New(Config{Comments: st, Settings: live})
	ip := 0
	do := func(method, body string) (int, map[string]any) {
		ip++ // a new address each time: no rate limit
		r := httptest.NewRequest(method, "https://cobin.io/api/blog/p/comments", strings.NewReader(body))
		r.Header.Set("Origin", "https://cobin.io")
		r.Header.Set("User-Agent", "Mozilla/5.0")
		r.Header.Set("CF-Connecting-IP", fmt.Sprint(ip))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		var out map[string]any
		json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	check := func(out map[string]any) map[string]any { c, _ := out["check"].(map[string]any); return c }

	_, out := do("GET", "")
	c := check(out)
	if c["kind"] != "work" || c["bits"] != 8.0 {
		t.Fatalf("list's check: %v", out)
	}
	if code, out := do("POST", `{"body":"hi"}`); code != 400 || check(out)["challenge"] == nil {
		t.Fatalf("unchecked post: %d %v", code, out)
	}
	ch := c["challenge"].(string)
	nonce := ""
	for n := 0; ; n++ {
		if comments.ZeroBits(sha256.Sum256([]byte(ch+":"+strconv.Itoa(n)))) >= 8 {
			nonce = strconv.Itoa(n)
			break
		}
	}
	body := fmt.Sprintf(`{"body":"hi","challenge":%q,"nonce":%q}`, ch, nonce)
	if code, _ := do("POST", `{"body":"  ","challenge":"`+ch+`","nonce":"`+nonce+`"}`); code != 400 {
		t.Fatalf("empty comment: %d", code)
	}
	if code, out := do("POST", body); code != 201 {
		t.Fatalf("solved (and not used up by the empty one): %d %v", code, out)
	}
	if code, _ := do("POST", body); code != 400 {
		t.Fatalf("reused: %d", code)
	}

	live.Update(map[string]json.RawMessage{"comment_check": json.RawMessage(`"question"`),
		"comment_question": json.RawMessage(`"This site's name?"`), "comment_answer": json.RawMessage(`"Cobin.io"`)})
	if _, out := do("GET", ""); check(out)["question"] != "This site's name?" || check(out)["answer"] != nil {
		t.Fatalf("question: %v", out)
	}
	if code, _ := do("POST", `{"body":"hi","answer":"nope"}`); code != 400 {
		t.Fatalf("wrong answer: %d", code)
	}
	if code, _ := do("POST", `{"body":"hi","answer":" cobin.IO "}`); code != 201 {
		t.Fatalf("right answer: %d", code)
	}
}
