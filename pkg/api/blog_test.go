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
	"cobin.io/pkg/blog"
	"cobin.io/pkg/overlay"
)

func TestBlog(t *testing.T) {
	store, _ := overlay.Open("")
	put := func(p, body string) { store.Put(p, "text/markdown", []byte(body)) }
	put("/blog/old.md", "---\ntitle: \"Old one\"  # note\ndate: 2020-01-02 # day\n---\n# Ignored\n")
	put("/blog/new.md", "# New post\n\ntext\n")
	put("/blog/wip.md", "---\ndraft: true\n---\n# WIP\n")
	put("/blog/plain.md", "---\nimage_alt: says \"hi\"\n---\nno heading\n")
	put("/blog/full.md", "---\ntags: [go, \"linux\"]\n---\n# Full\n\n![pic](/a.png)\n\nFirst **para** with a [link](https://x.y)\nand `code`.\n\nSecond.\n"+strings.Repeat("word ", 450))
	put("/blog/img.png", "x")
	put("/blog/Readme.md", "# Blog\n")
	put("/blog/sub/deep.md", "# Deep\n")

	rec := httptest.NewRecorder()
	New(Config{Overlay: store}).ServeHTTP(rec, httptest.NewRequest("GET", "/api/blog", nil))
	var out struct {
		Posts  []blog.Post
		Hidden []string
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || len(out.Posts) != 4 || strings.Join(out.Hidden, ",") != "wip" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	got := map[string]blog.Post{}
	for _, p := range out.Posts {
		got[p.Slug] = p
	}
	if got["old"].Title != "Old one" || got["old"].Date != "2020-01-02" ||
		got["new"].Title != "New post" || got["plain"].Title != "plain" ||
		out.Posts[len(out.Posts)-1].Slug != "old" ||
		got["full"].Summary != "First para with a link and code." ||
		strings.Join(got["full"].Tags, ",") != "go,linux" || got["full"].Minutes != 2 ||
		got["plain"].Summary != "no heading" || got["plain"].Minutes != 1 ||
		got["full"].Image != "/a.png" || got["full"].ImageAlt != "pic" || got["plain"].Image != "" {
		t.Fatalf("posts: %+v", out.Posts)
	}
}

func TestBlogDrafts(t *testing.T) {
	store, _ := overlay.Open("")
	store.Put("/blog/wip.md", "text/markdown", []byte("---\ndraft: true\n---\n# WIP\n"))
	store.Put("/blog/live.md", "text/markdown", []byte("# Live\n"))
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	h := New(Config{Overlay: store, Verifier: auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute)})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "https://cobin.io/api/blog/drafts", nil))
	if rec.Code != 401 {
		t.Fatalf("unsigned: %d", rec.Code)
	}
	r := httptest.NewRequest("GET", "https://cobin.io/api/blog/drafts", nil)
	auth.Sign(r, nil, key, time.Now())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	var out struct{ Posts []blog.Post }
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || len(out.Posts) != 1 || out.Posts[0].Slug != "wip" || !out.Posts[0].Draft {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
