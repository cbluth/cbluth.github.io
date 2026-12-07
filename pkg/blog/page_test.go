package blog

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const shell = `<html><head><title>Blog · Cobin.io</title>
<meta name="description" content="All posts">
<meta property="og:title" content="Blog · Cobin.io">
<meta property="og:description" content="All posts">
<meta property="og:type" content="website">
<link rel="canonical" href="https://cobin.io/blog/">
<meta property="og:url" content="https://cobin.io/blog/">
<meta property="og:image" content="https://cobin.io/me.png">
</head><body><div id="app"></div></body></html>`

func TestPostPage(t *testing.T) {
	p := Post{Slug: "hi", Title: `Tom & "Jerry"`, Summary: "A <b>short</b> one", Image: "cover.jpg"}
	page := string(PostPage([]byte(shell), p, "https://cobin.io"))
	for _, want := range []string{
		`<title>Tom &amp; &#34;Jerry&#34; · Cobin.io</title>`,
		`<meta name="description" content="A &lt;b&gt;short&lt;/b&gt; one">`,
		`<meta property="og:title" content="Tom &amp; &#34;Jerry&#34;">`,
		`<meta property="og:type" content="article">`,
		`<link rel="canonical" href="https://cobin.io/blog/hi/">`,
		`<meta property="og:url" content="https://cobin.io/blog/hi/">`,
		`<meta property="og:image" content="https://cobin.io/blog/cover.jpg">`,
		`<div id="app"></div>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %s in\n%s", want, page)
		}
	}
	p.Draft = true
	if string(PostPage([]byte(shell), p, "https://cobin.io")) != shell {
		t.Error("a draft's title went into its page")
	}
}

func TestWritePages(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("---\ntitle: A post\n---\nText.\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.md"), []byte("---\ntitle: Secret\ndraft: true\n---\nx\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "Readme.md"), []byte("# not a post\n"), 0o644)
	n, err := WritePages(dir, []byte(shell), "https://cobin.io", out)
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	a, _ := os.ReadFile(filepath.Join(out, "a", "index.html"))
	b, _ := os.ReadFile(filepath.Join(out, "b", "index.html"))
	if !strings.Contains(string(a), "<title>A post · Cobin.io</title>") || strings.Contains(string(b), "Secret") {
		t.Fatalf("%s\n%s", a, b)
	}
}

func TestPageHandler(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blog/":
			w.Write([]byte(shell))
		case "/blog/repo/":
			w.Write([]byte("repo page"))
		default:
			http.NotFound(w, r)
		}
	})
	h := PageHandler(next, "https://cobin.io", func(slug string) (Post, bool) {
		return Post{Slug: slug, Title: "Uploaded"}, slug == "up"
	})
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec.Code, rec.Body.String()
	}
	if code, body := get("/blog/repo/"); code != 200 || body != "repo page" {
		t.Fatal("a page next has", code, body)
	}
	if code, body := get("/blog/up/"); code != 200 || !strings.Contains(body, "<title>Uploaded · Cobin.io</title>") {
		t.Fatal("an uploaded post", code, body)
	}
	if code, body := get("/blog/unknown/"); code != 200 || !strings.Contains(body, "<title>Blog · Cobin.io</title>") {
		t.Fatal("unknown: the plain blog page", code, body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/blog/up", nil))
	if rec.Code != 301 || rec.Header().Get("Location") != "/blog/up/" {
		t.Fatal("no slash", rec.Code, rec.Header())
	}
	if code, _ := get("/blog/x.md"); code != 404 {
		t.Fatal("a file", code)
	}
}
