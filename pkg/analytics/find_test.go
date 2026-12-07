package analytics

import (
	"testing"
	"time"
)

func TestFind(t *testing.T) {
	s, _ := Open(t.TempDir(), 0)
	defer s.Close()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	a := Client{Site: "cobin.io", IP: "1.2.3.4", Agent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0", Country: "NL", Lang: "en"}
	s.Record([]Event{
		{T: "view", P: "/", VW: "desktop", R: "news.example", S: "a"},
		{T: "click", P: "/", K: "theme", X: 0.9, Y: 10, VW: "desktop", S: "a"},
		{T: "time", P: "/", V: 12, S: "a"},
	}, a, now)
	s.Record([]Event{{T: "click", P: "/", K: "theme", X: 0.9, Y: 10, S: "a"}}, a, now.Add(time.Minute))
	s.Record([]Event{{T: "view", P: "/blog/", S: "b"}}, Client{Site: "cobin.io", IP: "5.6.7.8", Agent: "ua"}, now)

	f, err := s.Find("2026-12-03", "2026-12-03", "click", "theme", nil, false)
	if err != nil || f.Events != 2 || f.Visitors != 1 || len(f.Profiles) != 1 {
		t.Fatalf("%+v %v", f, err)
	}
	p := f.Profiles[0]
	if p.Matches != 2 || p.Country != "NL" || p.Browser != "Firefox" || p.Referrer != "news.example" || p.Layout != "desktop" {
		t.Fatalf("profile %+v", p)
	}
	if len(p.Trail) != 3 || p.Trail[0].V != 12 || !p.Trail[1].Match || p.Trail[0].Match {
		t.Fatalf("trail %+v", p.Trail)
	}
	if f, _ = s.Find("2026-12-03", "2026-12-03", "country", "?", nil, false); f.Visitors != 1 || f.Profiles[0].Trail[0].P != "/blog/" {
		t.Fatalf("unknown country %+v", f)
	}
	if f, _ = s.Find("2026-12-03", "2026-12-03", "nope", "x", nil, false); f.Events != 0 {
		t.Fatal("unknown list")
	}
}
