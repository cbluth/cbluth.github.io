package server

import (
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestWebApp(t *testing.T) {
	h := webApp(fstest.MapFS{
		"index.html":                  {Data: []byte("home")},
		"blog/index.html":             {Data: []byte("blog")},
		"blog/hello/index.html":       {Data: []byte("post")},
		"assets/main-x1.js":           {Data: []byte("js")},
		"404.html":                    {Data: []byte("not found page")},
		"music/0123456789abcdef/a.js": {Data: []byte("x")},
	})
	for _, c := range []struct {
		path string
		code int
		body string
	}{
		{"/", 200, "home"},
		{"/blog/", 200, "blog"},
		{"/blog/hello/", 200, "post"},
		{"/blog/hello", 301, ""}, // to /blog/hello/
		{"/assets/main-x1.js", 200, "js"},
		{"/nope", 404, "not found page"},
		{"/music/", 404, "not found page"}, // a folder without index.html
		{"/../etc/passwd", 404, "not found page"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.body) {
			t.Errorf("%s: %d %q", c.path, rec.Code, rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/assets/main-x1.js", nil))
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Error("assets not cached")
	}
}

func TestSiteURL(t *testing.T) {
	for addr, want := range map[string]string{
		"127.0.0.1:8080": "http://localhost:8080",
		"[::1]:9000":     "http://localhost:9000",
		"0.0.0.0:80":     "http://localhost:80",
		"192.168.1.5:81": "http://192.168.1.5:81",
	} {
		a, _ := net.ResolveTCPAddr("tcp", addr)
		if got := siteURL(a, true); got != want {
			t.Errorf("%s: %s", addr, got)
		}
	}
}
