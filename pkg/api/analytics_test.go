package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"cobin.io/pkg/analytics"
)

func TestAnalytics(t *testing.T) {
	st, err := analytics.Open(t.TempDir(), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := New(Config{Analytics: st, AnalyticsOrigins: []string{"https://cbluth.github.io"}})
	send := func(origin, agent, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "https://cobin.io/api/analytics", strings.NewReader(body))
		r.Header.Set("Content-Type", "text/plain;charset=UTF-8")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("User-Agent", agent)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	view := `[{"t":"view","p":"/"}]`
	const firefox = "Mozilla/5.0 Firefox/140"
	if rec := send("https://cobin.io", firefox, view); rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("same site: %d %v", rec.Code, rec.Header())
	}
	if rec := send("https://cbluth.github.io", firefox, view); rec.Code != 204 ||
		rec.Header().Get("Access-Control-Allow-Origin") != "https://cbluth.github.io" {
		t.Fatalf("Pages copy: %d %v", rec.Code, rec.Header())
	}
	for _, o := range []string{"https://evil.example", ""} {
		if rec := send(o, firefox, view); rec.Code != 403 {
			t.Fatalf("origin %q: %d", o, rec.Code)
		}
	}
	send("https://cobin.io", "Googlebot/2.1", view) // dropped
	if rec := send("https://cobin.io", firefox, `nope`); rec.Code != 400 {
		t.Fatalf("bad body: %d", rec.Code)
	}
	sum, _ := st.Summarize("2000-01-01", "2100-01-01", nil)
	if sum.Views != 2 || len(sum.Sites) != 2 {
		t.Fatalf("%+v", sum)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/analytics/summary", nil))
	if rec.Code == 200 {
		t.Fatal("summary without signing in")
	}
}
