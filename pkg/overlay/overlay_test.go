package overlay

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanPath(t *testing.T) {
	for in, want := range map[string]string{"/me.png": "/me.png", "/a//b.html": "/a/b.html", "/apiary.txt": "/apiary.txt"} {
		if got, err := CleanPath(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "me.png", "/", "/dir/", "/api", "/api/x", "/a/../b", "/./a", "/a?b", `/a\b`, "/..", "/x/.."} {
		if _, err := CleanPath(bad); !errors.Is(err, ErrPath) {
			t.Errorf("%q: want ErrPath, got %v", bad, err)
		}
	}
}

func TestTypes(t *testing.T) {
	s, _ := Open("")
	for p, want := range map[string]string{"/a.txt": "text/plain; charset=utf-8", "/f.WOFF2": "font/woff2",
		"/x.png": "image/png", "/blob": "application/octet-stream"} {
		m, err := s.Put(p, "", []byte("x"))
		if err != nil || m.Type != want {
			t.Errorf("%s: got %q, want %q", p, m.Type, want)
		}
	}
}

func TestNotFound(t *testing.T) {
	s, _ := Open("")
	h := s.Handler(s.NotFound())
	if rec := httptestGet(h, "/nope"); rec.Code != 404 || !strings.Contains(rec.Body.String(), "404 page not found") {
		t.Fatalf("plain 404: %d %q", rec.Code, rec.Body)
	}
	s.Put("/404.html", "", []byte("<h1>lost</h1>"))
	if rec := httptestGet(h, "/nope"); rec.Code != 404 || rec.Body.String() != "<h1>lost</h1>" || rec.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("custom 404: %d %q", rec.Code, rec.Body)
	}
	if rec := httptestGet(h, "/404.html"); rec.Code != 200 {
		t.Fatalf("direct: %d", rec.Code)
	}
}

func TestStore(t *testing.T) {
	for _, dir := range []string{"", t.TempDir()} {
		name := "memory"
		if dir != "" {
			name = "disk"
		}
		t.Run(name, func(t *testing.T) {
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("upstream")) })
			h := s.Handler(upstream)
			get := func(method, p string, hdr ...string) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, p, nil)
				for i := 0; i+1 < len(hdr); i += 2 {
					r.Header.Set(hdr[i], hdr[i+1])
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, r)
				return rec
			}

			if rec := get("GET", "/me.png"); rec.Body.String() != "upstream" {
				t.Fatalf("before put: %q", rec.Body)
			}
			if _, err := s.Put("/me.png", "", []byte("PNGDATA")); err != nil {
				t.Fatal(err)
			}
			rec := get("GET", "/me.png")
			if rec.Body.String() != "PNGDATA" || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get(Header) != "OVERLAY" {
				t.Fatalf("overlay: %d %q %v", rec.Code, rec.Body, rec.Header())
			}
			if rec := get("GET", "/me.png", "If-None-Match", rec.Header().Get("ETag")); rec.Code != 304 {
				t.Fatalf("conditional: %d", rec.Code)
			}
			if rec := get("GET", "/me.png", "Range", "bytes=0-2"); rec.Code != 206 || rec.Body.String() != "PNG" {
				t.Fatalf("range: %d %q", rec.Code, rec.Body)
			}
			if rec := get("HEAD", "/me.png"); rec.Body.Len() != 0 || rec.Header().Get(Header) != "OVERLAY" {
				t.Fatalf("head: %q", rec.Body)
			}
			if rec := get("POST", "/me.png"); rec.Body.String() != "upstream" {
				t.Fatal("POST served from overlay")
			}

			s.Put("/index.html", "text/html", []byte("<h1>mine</h1>"))
			if rec := get("GET", "/"); rec.Body.String() != "<h1>mine</h1>" {
				t.Fatalf("index: %q", rec.Body)
			}

			if dir != "" { // survives a restart
				s2, err := Open(dir)
				if err != nil || len(s2.List()) != 2 {
					t.Fatalf("reopen: %v %v", s2.List(), err)
				}
				if rec := httptestGet(s2.Handler(upstream), "/me.png"); rec.Body.String() != "PNGDATA" {
					t.Fatalf("reopened: %q", rec.Body)
				}
				ents, _ := os.ReadDir(dir)
				for _, e := range ents {
					if filepath.Ext(e.Name()) != ".data" && filepath.Ext(e.Name()) != ".json" {
						t.Fatalf("stray file %s", e.Name())
					}
				}
			}

			// rename keeps the content and survives a reopen
			if _, err := s.Move("/me.png", "/img/me.png", "", Cond{}); err != nil {
				t.Fatal(err)
			}
			if rec := get("GET", "/me.png"); rec.Body.String() != "upstream" {
				t.Fatalf("old path after mv: %q", rec.Body)
			}
			if rec := get("GET", "/img/me.png"); rec.Body.String() != "PNGDATA" {
				t.Fatalf("new path after mv: %q", rec.Body)
			}
			if dir != "" {
				s2, _ := Open(dir)
				if _, _, err := s2.Get("/img/me.png"); err != nil {
					t.Fatalf("reopen after mv: %v", err)
				}
				if _, _, err := s2.Get("/me.png"); !errors.Is(err, ErrNotFound) {
					t.Fatalf("old path after reopen: %v", err)
				}
			}
			s.Move("/img/me.png", "/me.png", "", Cond{})

			if m, err := s.Pin("/me.png", true, Cond{}); err != nil || !m.Pinned {
				t.Fatalf("pin: %+v %v", m, err)
			}
			if m, _ := s.Put("/me.png", "", []byte("PNG2")); !m.Pinned {
				t.Fatal("a new version lost its pin")
			}
			if m, _ := s.Move("/me.png", "/pin.png", "", Cond{}); !m.Pinned {
				t.Fatal("a move lost the pin")
			}
			if dir != "" {
				s2, _ := Open(dir)
				if m, _, _ := s2.Get("/pin.png"); !m.Pinned {
					t.Fatal("pin lost on reopen")
				}
			}
			if m, _ := s.Pin("/pin.png", false, Cond{}); m.Pinned {
				t.Fatal("unpin")
			}
			s.Move("/pin.png", "/me.png", "", Cond{})

			if _, err := s.PinFolder("/", true); !errors.Is(err, ErrPath) {
				t.Fatalf("pin the root: %v", err)
			}
			if l, err := s.PinFolder("/docs", true); err != nil || len(l) != 1 || l[0] != "/docs/" {
				t.Fatalf("pin folder: %v %v", l, err)
			}
			if PinnedBy("/docs/a/b.txt", s.PinnedFolders()) != "/docs/" || PinnedBy("/docsx", s.PinnedFolders()) != "" {
				t.Fatal("PinnedBy")
			}
			if dir != "" {
				if s2, err := Open(dir); err != nil || len(s2.PinnedFolders()) != 1 {
					t.Fatalf("folder pin lost on reopen: %v", err)
				}
			}
			if l, _ := s.PinFolder("/docs/", false); len(l) != 0 {
				t.Fatalf("unpin folder: %v", l)
			}

			if ok, err := s.Delete("/me.png"); !ok || err != nil {
				t.Fatalf("delete: %v %v", ok, err)
			}
			if rec := get("GET", "/me.png"); rec.Body.String() != "upstream" {
				t.Fatalf("after delete: %q", rec.Body)
			}
			if ok, _ := s.Delete("/me.png"); ok {
				t.Fatal("deleted twice")
			}
			if _, err := s.Put("/api/x", "", nil); !errors.Is(err, ErrPath) {
				t.Fatalf("put /api/x: %v", err)
			}
		})
	}
}

func httptestGet(h http.Handler, p string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
	return rec
}
