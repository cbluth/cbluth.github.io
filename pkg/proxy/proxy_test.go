package proxy

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestProxy(t *testing.T) {
	var gotHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHost = r.Host
		if r.URL.Path == "/dir" {
			http.Redirect(w, r, "http://"+r.Host+"/dir/?a=1", http.StatusMovedPermanently)
			return
		}
		io.WriteString(w, "page "+r.URL.Path)
	}))
	defer upstream.Close()
	up, _ := url.Parse(upstream.URL)

	h, err := New(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "https://cobin.io/cv.pdf", nil))
	if rec.Code != 200 || rec.Body.String() != "page /cv.pdf" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
	if gotHost != up.Host {
		t.Fatalf("upstream Host = %q, want %q", gotHost, up.Host)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "https://cobin.io/dir", nil))
	if loc := rec.Header().Get("Location"); loc != "/dir/?a=1" {
		t.Fatalf("Location = %q, want relative /dir/?a=1", loc)
	}
}
