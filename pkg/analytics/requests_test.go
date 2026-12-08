package analytics

import (
	"testing"
	"time"
)

func TestKind(t *testing.T) {
	for _, c := range []struct {
		path   string
		status int
		want   string
	}{
		{"/wp-login.php", 404, "probe"},
		{"/.env", 404, "probe"},
		{"/x/.git/config", 403, "probe"},
		{"/index.php?x=1", 200, "probe"},
		{"/blog/missing/", 404, "not_found"},
		{"/api/files", 401, "auth"},
		{"/api/x", 500, "error"},
		{"/api/blog/p/comments", 429, "limited"},
		{"/api/blog/p/comments", 400, "bad"},
		{"/blog/", 200, ""},
		{"/robots.txt", 200, "robots"},
		{"/blog/php-tips/", 200, ""},
	} {
		if got := Kind(c.path, c.status); got != c.want {
			t.Errorf("Kind(%q, %d) = %q, want %q", c.path, c.status, got, c.want)
		}
	}
}

func TestRequests(t *testing.T) {
	s, _ := Open(t.TempDir(), 0)
	defer s.Close()
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	rec := func(path string, status int, ip string) {
		if err := s.RecordRequest(Request{Kind: Kind(path, status), Status: status, Method: "GET", Path: path,
			Site: "cobin.io", Country: "NL", Agent: "bot"}, ip, now); err != nil {
			t.Fatal(err)
		}
		now = now.Add(time.Second)
	}
	rec("/wp-login.php", 404, "1.2.3.4")
	rec("/.env?a=b", 404, "1.2.3.4")
	rec("/blog/old/", 404, "5.6.7.8")
	rec("/blog/old/", 404, "5.6.7.8")
	if !Trapped("/pumpkin/x", []string{"/old/", "/pumpkin/"}) || Trapped("/pumpkins", []string{"/pumpkin/"}) {
		t.Fatal("Trapped")
	}
	s.RecordRequest(Request{Kind: "trap", Status: 404, Method: "GET", Path: "/pumpkin/?a", Agent: "bot"}, "9.9.9.9", now.Add(-time.Hour))

	r, err := s.SummarizeRequests("2026-12-04", "2026-12-04")
	if err != nil {
		t.Fatal(err)
	}
	if r.Traps[0] != (Count{"/pumpkin/", 1}) || r.Trappers[0] != (Count{"bot", 1}) || r.Recent[4].IP != "9.9.9.9" {
		t.Fatalf("traps: %+v %+v %+v", r.Traps, r.Trappers, r.Recent[4])
	}
	if r.Total != 5 || r.Clients != 3 || len(r.Days) != 1 || r.Days[0].Probes != 2 {
		t.Fatalf("totals: %+v", r)
	}
	if r.IPs[0] != (Count{"1.2.3.4", 2}) || r.Paths[0] != (Count{"/blog/old/", 2}) || r.Probes[0].Key != "/.env" {
		t.Fatalf("lists: ips %v paths %v probes %v", r.IPs, r.Paths, r.Probes)
	}
	if r.Recent[0].Path != "/blog/old/" || r.Recent[0].IP != "" || r.Recent[3].IP != "1.2.3.4" {
		t.Fatalf("recent: %+v", r.Recent)
	}
}

func TestFindRequests(t *testing.T) {
	s, _ := Open(t.TempDir(), 0)
	defer s.Close()
	now := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	ua := "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0"
	s.RecordRequest(Request{Kind: "robots", Status: 200, Method: "GET", Path: "/robots.txt", Agent: ua}, "1.2.3.4", now)
	s.RecordRequest(Request{Kind: "trap", Status: 404, Method: "GET", Path: "/pumpkin/?x=1", Agent: ua}, "1.2.3.4", now.Add(time.Second))
	s.RecordRequest(Request{Kind: "trap", Status: 404, Method: "GET", Path: "/pumpkin/", Agent: "other"}, "5.6.7.8", now)
	s.Record([]Event{{T: "view", P: "/", S: "a"}}, Client{Site: "cobin.io", IP: "1.2.3.4", Agent: ua, Lang: "en"}, now)

	f, err := s.FindRequests("2026-12-03", "2026-12-03", "trap", "/pumpkin/")
	if err != nil || f.Requests != 2 || f.Clients != 2 || len(f.Found) != 2 {
		t.Fatalf("%+v %v", f, err)
	}
	f, _ = s.FindRequests("2026-12-03", "2026-12-03", "trapper", ua)
	if len(f.Found) != 1 {
		t.Fatalf("%+v", f)
	}
	p := f.Found[0]
	if p.IP != "1.2.3.4" || p.Views != 1 || len(p.Trail) != 2 || p.Match[0] || !p.Match[1] {
		t.Fatalf("requester %+v", p)
	}
	if f, _ = s.FindRequests("2026-12-03", "2026-12-03", "nope", "x"); f.Requests != 0 {
		t.Fatal("unknown list")
	}
}
