package analytics

import (
	"testing"
	"time"
)

func TestBots(t *testing.T) {
	s, _ := Open(t.TempDir(), 0)
	defer s.Close()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	view := []Event{{T: "view", P: "/"}}
	person := func(ip string, at time.Time, es ...Event) {
		s.Record(es, Client{Site: "cobin.io", IP: ip, Agent: "ua", Lang: "en"}, at)
	}
	person("1.1.1.1", now, view...)                                                            // a reader
	s.Record(view, Client{Site: "cobin.io", IP: "2.2.2.2", Agent: "ua"}, now)                  // no language
	person("3.3.3.3", now.Add(time.Hour), Event{T: "view", P: "/"}, Event{T: "click", P: "/"}) // clicks nowhere
	for i, ip := range []string{"4.0.0.1", "4.0.0.2", "4.0.0.3", "4.0.0.4"} {                  // a burst
		person(ip, now.Add(2*time.Hour+time.Duration(i)*5*time.Second), view...)
	}
	person("5.5.5.5", now.Add(2*time.Hour), Event{T: "view", P: "/", R: "news.example"}) // in it, but sent by a link

	b, err := s.Bots("2026-12-07", "2026-12-07")
	if err != nil || len(b) != 6 {
		t.Fatalf("%v %v", b, err)
	}
	sum, _ := s.Summarize("2026-12-07", "2026-12-07", b)
	if sum.Visitors != 2 || sum.Bots != 6 {
		t.Fatalf("visitors %d bots %d", sum.Visitors, sum.Bots)
	}
	f, _ := s.Find("2026-12-07", "2026-12-07", "page", "/", b, false)
	n := 0
	for _, p := range f.Profiles {
		if p.Bot != "" {
			n++
		}
	}
	if f.Visitors != 8 || n != 6 {
		t.Fatalf("find: %d visitors, %d marked", f.Visitors, n)
	}
}
