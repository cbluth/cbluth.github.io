package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"cobin.io/pkg/api"
	"cobin.io/pkg/config"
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

func TestRequestKind(t *testing.T) {
	req := func(method, target string, page bool) *http.Request {
		r := httptest.NewRequest(method, target, nil)
		if page {
			r.Header.Set("X-Site-Browser", "1")
		}
		return r
	}
	for _, c := range []struct {
		r      *http.Request
		status int
		want   string
	}{
		{req("GET", "/wp-admin/", false), 404, "probe"},
		{req("GET", "/.env", true), 404, "probe"},            // a probe, whatever it claims
		{req("GET", "/api/whoami", true), 401, ""},           // a visitor's page asking: expected
		{req("GET", "/api/whoami", false), 401, "auth"},      // someone else
		{req("GET", "/api/blog/p/comments", false), 404, ""}, // comments are off
		{req("GET", "/blog/gone/", false), 404, "not_found"},
		{req("GET", "/blog/", false), 200, ""},
	} {
		if got := requestKind(c.r, c.status); got != c.want {
			t.Errorf("%s %s %d: %q, want %q", c.r.Method, c.r.URL, c.status, got, c.want)
		}
	}
}

func TestFromProxy(t *testing.T) {
	var ip, country string
	h := func(p config.Proxy) http.Handler {
		return fromProxy(p, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip, country = clientIP(r), r.Header.Get(api.CountryHeader)
		}))
	}
	req := func() *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "10.0.0.2:5555" // the tunnel
		r.Header.Set("CF-Connecting-IP", "203.0.113.7")
		r.Header.Set("CF-IPCountry", "NL")
		r.Header.Set(api.CountryHeader, "XX") // a visitor's own: never trusted
		return r
	}
	h(config.Proxy{}).ServeHTTP(nil, req())
	if ip != "10.0.0.2" || country != "" {
		t.Fatalf("no proxy configured: %q %q", ip, country)
	}
	h(config.Proxy{IPHeader: "CF-Connecting-IP", CountryHeader: "CF-IPCountry"}).ServeHTTP(nil, req())
	if ip != "203.0.113.7" || country != "NL" {
		t.Fatalf("behind the proxy: %q %q", ip, country)
	}
}
