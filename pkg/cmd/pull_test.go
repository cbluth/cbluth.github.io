package cmd

import "testing"

func TestSkipPath(t *testing.T) {
	x := []string{"music", "cv.pdf"}
	for p, want := range map[string]bool{
		"/private/a.ogg":    true,
		"/music/1/a.mp4":    true,
		"/cv.pdf":           true,
		"/blog/post.md":     false,
		"/docs/cv.pdf.html": false,
	} {
		if got := skipPath(p, x); got != want {
			t.Errorf("skipPath(%q) = %v", p, got)
		}
	}
}

func TestDirPrefix(t *testing.T) {
	for in, want := range map[string]string{"": "/", "/": "/", "blog": "/blog/", "/a/b/": "/a/b/"} {
		if got := dirPrefix(in); got != want {
			t.Errorf("dirPrefix(%q) = %q", in, got)
		}
	}
}

func TestDraftPost(t *testing.T) {
	draft := []byte("---\ntitle: x\ndraft: true\n---\nhi\n")
	if !draftPost("/blog/x.md", draft) {
		t.Error("draft post not seen")
	}
	if draftPost("/blog/x.md", []byte("---\ntitle: x\n---\nhi\n")) {
		t.Error("listed post seen as a draft")
	}
	if draftPost("/notes/x.md", draft) || draftPost("/blog/x.jpg", draft) {
		t.Error("only /blog/<slug>.md is a post")
	}
}
