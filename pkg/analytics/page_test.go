package analytics

import (
	"testing"
	"time"
)

func TestPage(t *testing.T) {
	s, _ := Open(t.TempDir(), 0)
	defer s.Close()
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	c := Client{Site: "cobin.io", IP: "1.1.1.1", Agent: "ua", Lang: "en"}
	s.Record([]Event{
		{T: "view", P: "/blog/x/", R: "news.example", S: "a"},
		{T: "time", P: "/blog/x/", V: 30, D: 50, S: "a"},
		{T: "time", P: "/blog/x/", V: 10, D: 90, S: "a"},
		{T: "click", P: "/blog/x/", K: "/", X: 0.5, Y: 10, S: "a"},
		{T: "view", P: "/", S: "a"},
	}, c, now)
	s.Record([]Event{{T: "view", P: "/blog/x/", S: "b"}}, c, now.Add(time.Hour))
	p, err := s.Page("2026-12-06", "2026-12-07", "/blog/x/", nil)
	if err != nil || p.Views != 2 || p.Visitors != 1 || p.Readings != 1 || p.Seconds != 40 || p.Depth != 90 {
		t.Fatalf("%+v %v", p, err)
	}
	if len(p.Days) != 2 || p.Days[0].Views != 0 || p.Days[1].Views != 2 || p.Referrers[0].Key != "news.example" || p.Clicks[0].Key != "/" {
		t.Fatalf("%+v", p)
	}
}
