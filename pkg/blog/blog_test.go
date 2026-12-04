package blog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestImageURL(t *testing.T) {
	for in, want := range map[string]string{
		"cover.jpg": "/blog/cover.jpg", "./img/a.png": "/blog/img/a.png",
		"/me.png": "/me.png", "https://x.y/a.png": "https://x.y/a.png",
		"javascript:alert(1)": "", "//evil/a.png": "", `a"b.png`: "", "": "",
	} {
		if got := ImageURL(in); got != want {
			t.Errorf("ImageURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestIndex(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Readme.md", "# Blog\n")
	write("old.md", "---\ndate: 2020-01-02\n---\n# Old\n")
	write("new.md", "# New\n\nText.\n")
	write("draft.md", "---\ndraft: true\n---\n")
	write("pic.png", "x")
	os.Mkdir(filepath.Join(dir, "sub.md"), 0o755)
	day := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	os.Chtimes(filepath.Join(dir, "new.md"), day, day)

	posts, err := Index(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 2 || posts[0].Slug != "new" || posts[0].Date != "2026-12-01" ||
		posts[0].Summary != "Text." || posts[1].Title != "Old" {
		t.Fatalf("%+v", posts)
	}
}

func TestValue(t *testing.T) {
	for in, want := range map[string]string{
		` plain`:                 "plain",
		` plain # comment`:       "plain",
		` "My #1 tip"`:           "My #1 tip",
		` "My #1 tip" # comment`: "My #1 tip",
		` 'say "hi"'`:            `say "hi"`,
		` C# tips`:               "C# tips",
		` "unclosed # x`:         `"unclosed`,
		`  `:                     "",
	} {
		if got := value(in); got != want {
			t.Errorf("value(%q) = %q, want %q", in, got, want)
		}
	}
}

// A post as the editor (#!/blog/new) composes it (web/src/lib/compose.ts).
func TestParseComposed(t *testing.T) {
	p, draft := Parse("---\ntitle: \"My #1 tip\"\ndate: 2026-12-02\n" +
		"summary: 'say \"hi\" # not a comment'\ntags: go, linux\n" +
		"image: cover.png\n---\n# My #1 tip\n\nHello.\n")
	if draft || p.Title != "My #1 tip" || p.Date != "2026-12-02" ||
		p.Summary != `say "hi" # not a comment` ||
		len(p.Tags) != 2 || p.Tags[1] != "linux" || p.Image != "/blog/cover.png" {
		t.Fatalf("%+v", p)
	}
}

func TestDateAndSort(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-01": "2026-12-01", "2026-12-01 18:30": "2026-12-01 18:30",
		"2026-12-01T18:30": "2026-12-01 18:30", "Dec 1": "", "2026-13-01": "",
		"2026-12-01 18:30:05": "2026-12-01 18:30:05", "2026-12-01T18:30:61": "",
	} {
		if got := date(in); got != want {
			t.Errorf("date(%q) = %q, want %q", in, got, want)
		}
	}
	posts := []Post{
		{Slug: "repo", Date: "2026-12-01"},
		{Slug: "early", Date: "2026-12-01", Uploaded: "2026-12-01T09:00:00Z"},
		{Slug: "timed", Date: "2026-12-01 20:00"},
		{Slug: "late", Date: "2026-12-01", Uploaded: "2026-12-01T18:00:00Z"},
		{Slug: "old", Date: "2026-11-30", Uploaded: "2026-12-02T00:00:00Z"},
	}
	Sort(posts)
	var got []string
	for _, p := range posts {
		got = append(got, p.Slug)
	}
	if s := strings.Join(got, ","); s != "timed,late,early,repo,old" {
		t.Fatal(s)
	}
}
