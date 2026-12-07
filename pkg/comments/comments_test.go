package comments

import (
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	for _, dir := range []string{"", t.TempDir()} {
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		now := time.Unix(1000, 0)
		a, err := s.Add("hello-world", "  Ada   L ", "example.com/me", " hi\r\nthere ", now)
		if err != nil {
			t.Fatal(err)
		}
		if a.Name != "Ada L" || a.Link != "https://example.com/me" || a.Body != "hi\nthere" {
			t.Fatalf("cleaned: %+v", a)
		}
		b, _ := s.Add("hello-world", "", "", "second", now.Add(time.Second))
		if b.Name != "Anonymous" {
			t.Fatalf("name: %q", b.Name)
		}
		s.Add("other", "x", "", "third", now.Add(2*time.Second))

		cs, _ := s.List("hello-world")
		if len(cs) != 2 || cs[0].ID != a.ID {
			t.Fatalf("list: %+v", cs)
		}
		r, _ := s.Recent(2)
		if len(r) != 2 || r[0].Slug != "other" || r[1].ID != b.ID {
			t.Fatalf("recent: %+v", r)
		}
		if err := s.Delete("hello-world", a.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.Delete("hello-world", a.ID); err != ErrNotFound {
			t.Fatalf("second delete: %v", err)
		}
		s.Delete("other", r[0].ID)
		if cs, _ := s.List("other"); len(cs) != 0 {
			t.Fatalf("emptied: %+v", cs)
		}
	}
}

func TestReject(t *testing.T) {
	s, _ := Open("")
	for _, c := range []struct{ slug, name, link, body string }{
		{"../x", "a", "", "b"},
		{".hidden", "a", "", "b"},
		{"p", "a", "", "   "},
		{"p", "a", "javascript:alert(1)", "b"},
		{"p", "a", "ftp://x", "b"},
		{"p", string(make([]rune, 41)) + "x", "", "b"},
	} {
		if _, err := s.Add(c.slug, c.name, c.link, c.body, time.Now()); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
}
