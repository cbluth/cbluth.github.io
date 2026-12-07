package analytics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecordAndSummarize(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	es := []Event{
		{T: "view", P: "/blog/", VW: "phone", R: "news.example", S: "a1"},
		{T: "click", P: "/blog/", K: "/blog/x/", X: 0.5, Y: 300, VW: "phone", S: "a1"},
		{T: "time", P: "/blog/", V: 20, D: 80, S: "a1"},
		{T: "play", P: "/music/", K: "abc"},
		{T: "View", P: "/"},              // bad name
		{T: "view", P: "nope"},           // bad path
		{T: "click", P: "/", X: 2},       // off the page
		{T: "view", P: "/", VW: "watch"}, // unknown layout
	}
	if n, err := s.Record(es, Client{Site: "cobin.io", IP: "1.2.3.4", Agent: "ua"}, now); err != nil || n != 4 {
		t.Fatalf("kept %d, %v", n, err)
	}
	// the same visitor again, after a restart (the salt is kept for the day), and another one
	s.Close()
	if s, err = Open(dir, 0); err != nil {
		t.Fatal(err)
	}
	s.Record([]Event{{T: "view", P: "/blog/", S: "a2"}}, Client{Site: "cobin.io", IP: "1.2.3.4", Agent: "ua"}, now.Add(time.Hour))
	s.Record([]Event{{T: "view", P: "/", S: "b1"}, {T: "time", P: "/", V: 10, D: 40, S: "b1"}},
		Client{Site: "cbluth.github.io", IP: "5.6.7.8", Agent: "ua", Country: "DE"}, now.Add(time.Hour))

	sum, err := s.Summarize("2026-12-01", "2026-12-03", nil)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Views != 3 || sum.Visitors != 2 || len(sum.Days) != 1 || sum.Days[0].Visitors != 2 {
		t.Fatalf("views %d visitors %d days %+v", sum.Views, sum.Visitors, sum.Days)
	}
	if sum.Pages[0] != (Count{"/blog/", 2}) || sum.Referrers[0].Key != "news.example" ||
		sum.Clicks[0].Key != "/blog/x/" || sum.Plays[0].Key != "abc" || len(sum.Sites) != 2 {
		t.Fatalf("%+v", sum)
	}
	if sum.Visits != 3 || sum.Bounces != 3 || sum.VisitTime != 10 { // a1 20s, a2 0, b1 10
		t.Fatalf("visits %d bounces %d time %v", sum.Visits, sum.Bounces, sum.VisitTime)
	}
	if len(sum.Countries) != 2 || sum.Countries[0] != (Count{"?", 1}) || sum.Countries[1] != (Count{"DE", 1}) {
		t.Fatalf("countries %+v", sum.Countries)
	}
	if len(sum.Reading) != 2 || sum.Reading[0].Page != "/" || sum.Reading[1].Depth != 80 {
		t.Fatalf("reading %+v", sum.Reading)
	}

	// a new day: a new salt, so the same address is a new visitor; old files expire
	old := filepath.Join(dir, "2026-08-01.ndjson")
	os.WriteFile(old, []byte("{}\n"), 0o600)
	s.Record([]Event{{T: "view", P: "/"}}, Client{Site: "cobin.io", IP: "1.2.3.4", Agent: "ua"}, now.AddDate(0, 0, 1))
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old file kept")
	}
	sum, _ = s.Summarize("2026-12-03", "2026-12-04", nil)
	if sum.Visitors != 3 {
		t.Fatalf("visitors %d", sum.Visitors)
	}
	s.Close()
}

func TestHeat(t *testing.T) {
	s, _ := Open(t.TempDir(), 0)
	defer s.Close()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	s.Record([]Event{
		{T: "click", P: "/", K: "a", X: 0.501, Y: 104, VW: "phone"},
		{T: "click", P: "/", K: "a", X: 0.509, Y: 101, VW: "phone"},
		{T: "click", P: "/", K: "b", X: 1, Y: 5, VW: "phone"},
		{T: "click", P: "/", K: "c", X: 0.1, Y: 5, VW: "desktop"},
		{T: "click", P: "/x/", K: "d", X: 0.1, Y: 5, VW: "phone"},
		{T: "click", P: "/", VW: "phone"}, // no place (0, 0): left out
	}, Client{Site: "cobin.io", IP: "1.2.3.4", Agent: "ua"}, now)
	h, err := s.Heat("2026-12-03", "2026-12-03", "/", "phone", nil)
	if err != nil || h.Clicks != 3 || len(h.Points) != 2 || h.Targets[0] != (Count{"a", 2}) {
		t.Fatalf("%+v %v", h, err)
	}
	if p := h.Points[0]; p.X != 0.995 || p.Y != 5 || p.N != 1 {
		t.Fatalf("edge bin %+v", p)
	}
	if p := h.Points[1]; p.X != 0.505 || p.Y != 105 || p.N != 2 {
		t.Fatalf("bin %+v", p)
	}
	if h, _ = s.Heat("2026-12-03", "2026-12-03", "/", "", nil); h.Clicks != 4 {
		t.Fatalf("any layout: %d", h.Clicks)
	}
}

func TestAgentAndLanguage(t *testing.T) {
	for ua, want := range map[string][2]string{
		"Mozilla/5.0 (Android 14; Mobile; rv:133.0) Gecko/133.0 Firefox/133.0":                                                                    {"Firefox", "Android"},
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1": {"Safari", "iOS"},
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0":           {"Edge", "Windows"},
		"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36":                                   {"Chrome", "Linux"},
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15":                   {"Safari", "macOS"},
		"something": {"", ""},
	} {
		if b, o := Agent(ua); b != want[0] || o != want[1] {
			t.Errorf("%s: %s %s", ua, b, o)
		}
	}
	for h, want := range map[string]string{"nl-NL,nl;q=0.9,en;q=0.8": "nl", "en": "en", "*": "", "": "", "EN-us": "en"} {
		if got := Language(h); got != want {
			t.Errorf("%q: %q", h, got)
		}
	}
}
