package analytics

// Requests that went wrong, and anything that looks like an attack, for the admin to look at:
// one file of JSON lines per day under dir/requests/, kept as long as the events. Each has the
// same daily client hash as the events (so a day's requests and visits can be matched up), and
// only probes (paths no visitor asks for: .php, wp-admin, .env, .git ...) keep the IP address.

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Request is one logged request.
type Request struct {
	At      int64  `json:"at"`
	Kind    string `json:"kind"` // probe, trap, robots, error (5xx), not_found, auth (401/403), limited (429), bad (other 4xx)
	Status  int    `json:"status"`
	Method  string `json:"method"`
	Path    string `json:"path"` // with the query, at most 300 characters
	Site    string `json:"site"` // the host asked for
	Client  string `json:"client"`
	IP      string `json:"ip,omitempty"` // probes and traps only
	Country string `json:"c,omitempty"`
	Agent   string `json:"agent,omitempty"`
}

// MaxRequests is how many requests a day keeps; a flood past it is counted, not kept.
const MaxRequests = 20000

var probe = regexp.MustCompile(`(?i)\.(php\d?|aspx?|jsp|cgi|env|ini|bak|old|sql|sqlite|log|swp|conf|yml|yaml|pem|key)(\?|$)|` +
	`/\.(git|svn|hg|env|aws|ssh|docker|vscode|idea|ht)|wp-(admin|login|content|includes|json)|xmlrpc|phpmyadmin|` +
	`/cgi-bin|/vendor/|/etc/passwd|\.\./|%2e%2e|/actuator|/boaform|/hnap1|/owa/|/autodiscover|/console|/solr|` +
	`/telescope|/debug|/server-status|/_profiler|/admin\.|/shell|/setup\.|/install\.php|/config\.|/backup`)

// Probe says whether a path looks like an attack, not a visit.
func Probe(path string) bool { return probe.MatchString(path) }

// Trapped says whether path is under one of traps: paths no one has reason to ask for, such as
// ones robots.txt tells crawlers to stay out of.
func Trapped(path string, traps []string) bool {
	for _, t := range traps {
		if strings.HasPrefix(path, t) {
			return true
		}
	}
	return false
}

// Kind is what a request was, for the log, or "" if it isn't one to keep: robots, a read of
// /robots.txt, is kept to see who reads it.
func Kind(path string, status int) string {
	switch {
	case Probe(path):
		return "probe"
	case path == "/robots.txt":
		return "robots"
	case status >= 500:
		return "error"
	case status == 404:
		return "not_found"
	case status == 401 || status == 403:
		return "auth"
	case status == 429:
		return "limited"
	case status >= 400:
		return "bad"
	}
	return ""
}

// RecordRequest keeps r (its At, Client and IP filled in here) from ip with agent.
func (s *Store) RecordRequest(r Request, ip string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.rotate(now); err != nil {
		return err
	}
	day := now.UTC().Format(time.DateOnly)
	if s.reqDay != day {
		if s.reqFile != nil {
			s.reqFile.Close()
			s.reqFile = nil
		}
		dir := filepath.Join(s.dir, "requests")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(filepath.Join(dir, day+".ndjson"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		s.reqDay, s.reqFile, s.reqN, s.reqDropped = day, f, lineCount(f.Name()), 0
		s.expireRequests(now)
	}
	if s.reqN >= MaxRequests {
		s.reqDropped++
		return nil
	}
	h := sha256.New()
	h.Write(s.salt)
	h.Write([]byte(ip + "\x00" + r.Agent))
	r.At, r.Client = now.Unix(), hex.EncodeToString(h.Sum(nil)[:8])
	if r.Kind == "probe" || r.Kind == "trap" {
		r.IP = ip
	}
	if !country.MatchString(r.Country) || r.Country == "XX" {
		r.Country = ""
	}
	r.Path, r.Agent, r.Method, r.Site = clip(r.Path, 300), clip(r.Agent, 200), clip(r.Method, 10), clip(r.Site, 100)
	b, _ := json.Marshal(r)
	if _, err := s.reqFile.Write(append(b, '\n')); err != nil {
		return err
	}
	s.reqN++
	return nil
}

func lineCount(p string) int {
	b, _ := os.ReadFile(p)
	return strings.Count(string(b), "\n")
}

func (s *Store) expireRequests(now time.Time) {
	cut := now.UTC().AddDate(0, 0, -s.keep).Format(time.DateOnly)
	names, _ := filepath.Glob(filepath.Join(s.dir, "requests", "*.ndjson"))
	for _, n := range names {
		if strings.TrimSuffix(filepath.Base(n), ".ndjson") < cut {
			os.Remove(n)
		}
	}
}

// Requests is what the log says about the days from through to.
type Requests struct {
	From      string       `json:"from"`
	To        string       `json:"to"`
	Total     int          `json:"total"`
	Clients   int          `json:"clients"` // per day, added up
	Dropped   int          `json:"dropped"` // past MaxRequests today, not kept
	Days      []RequestDay `json:"days"`
	Kinds     []Count      `json:"kinds"`
	Statuses  []Count      `json:"statuses"`
	Paths     []Count      `json:"paths"`    // not found, and errors: without the query
	Probes    []Count      `json:"probes"`   // probe paths, without the query
	IPs       []Count      `json:"ips"`      // probes and traps per address
	Traps     []Count      `json:"traps"`    // trap paths, without the query
	Trappers  []Count      `json:"trappers"` // traps per user agent
	Robots    []Count      `json:"robots"`   // robots.txt reads per user agent
	Countries []Count      `json:"countries"`
	Agents    []Count      `json:"agents"`
	Recent    []Request    `json:"recent"` // the newest 200, newest first
}

// RequestDay is one day's logged requests, and how many were probes.
type RequestDay struct {
	Date   string `json:"date"`
	Total  int    `json:"total"`
	Probes int    `json:"probes"`
}

// SummarizeRequests reads the log for the days from through to (YYYY-MM-DD).
func (s *Store) SummarizeRequests(from, to string) (Requests, error) {
	out := Requests{From: from, To: to}
	days := map[string]*RequestDay{}
	seen := map[string]bool{}
	kinds, statuses, paths, probes, ips, countries, agents := counter{}, counter{}, counter{}, counter{}, counter{}, counter{}, counter{}
	traps, trappers, robots := counter{}, counter{}, counter{}
	var all []Request
	s.mu.Lock()
	if s.reqDay == time.Now().UTC().Format(time.DateOnly) && s.reqDay >= from && s.reqDay <= to {
		out.Dropped = s.reqDropped
	}
	s.mu.Unlock()
	err := s.eachRequest(from, to, func(date string, r Request) {
		d := days[date]
		if d == nil {
			d = &RequestDay{Date: date}
			days[date] = d
		}
		d.Total++
		out.Total++
		if !seen[date+r.Client] {
			seen[date+r.Client] = true
			out.Clients++
		}
		kinds[r.Kind]++
		statuses[itoa(r.Status)]++
		path, _, _ := strings.Cut(r.Path, "?")
		switch r.Kind {
		case "probe":
			d.Probes++
			probes[path]++
			ips[or(r.IP)]++
		case "trap":
			traps[path]++
			trappers[or(r.Agent)]++
			ips[or(r.IP)]++
		case "robots":
			robots[or(r.Agent)]++
		}
		if r.Kind == "not_found" || r.Kind == "error" {
			paths[path]++
		}
		countries[or(r.Country)]++
		agents[or(r.Agent)]++
		all = append(all, r)
	})
	if err != nil {
		return out, err
	}
	for _, d := range days {
		out.Days = append(out.Days, *d)
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Date < out.Days[j].Date })
	out.Kinds, out.Statuses, out.Paths, out.Probes = kinds.top(), statuses.top(), paths.top(), probes.top()
	out.IPs, out.Countries, out.Agents = ips.top(), countries.top(), agents.top()
	out.Traps, out.Trappers, out.Robots = traps.top(), trappers.top(), robots.top()
	sort.SliceStable(all, func(i, j int) bool { return all[i].At > all[j].At })
	out.Recent = all[:min(len(all), 200)]
	if out.Recent == nil {
		out.Recent = []Request{}
	}
	return out, nil
}

// eachRequest calls fn with each logged request of the days from through to, oldest first.
func (s *Store) eachRequest(from, to string, fn func(date string, r Request)) error {
	names, _ := filepath.Glob(filepath.Join(s.dir, "requests", "*.ndjson"))
	sort.Strings(names)
	for _, n := range names {
		date := strings.TrimSuffix(filepath.Base(n), ".ndjson")
		if date < from || date > to {
			continue
		}
		f, err := os.Open(n)
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var r Request
			if json.Unmarshal(sc.Bytes(), &r) == nil {
				fn(date, r)
			}
		}
		f.Close()
	}
	return nil
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
