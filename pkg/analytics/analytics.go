// Package analytics keeps what visitors do on the site: page views, clicks, scroll depth,
// time on page, music plays, as one plain file of JSON lines per day. No cookies and no IP
// addresses: a visitor is a hash of IP and user agent with a salt that changes daily, so
// visits count within a day but can't be linked across days or reversed.
package analytics

import (
	"bufio"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Event is one thing a visitor did, as the page sends it.
type Event struct {
	T  string  `json:"t"`            // view, click, time, or a custom name (play, skip)
	P  string  `json:"p"`            // the page: /blog/x/, /#!/about
	K  string  `json:"k,omitempty"`  // what: a click's target, a track id
	X  float64 `json:"x,omitempty"`  // click: fraction of the page width
	Y  float64 `json:"y,omitempty"`  // click: pixels from the top
	VW string  `json:"vw,omitempty"` // layout: phone, tablet, desktop
	V  float64 `json:"v,omitempty"`  // time: seconds visible
	D  float64 `json:"d,omitempty"`  // time: deepest scroll, percent
	R  string  `json:"r,omitempty"`  // view: the referring site's host
	S  string  `json:"s,omitempty"`  // the tab, so one visit's events group
}

// Line is an Event as stored: with when, which site and which visitor; a view also with
// where the visitor is and what they use.
type Line struct {
	At      int64  `json:"at"`
	Site    string `json:"site"`
	Visitor string `json:"vis"`
	Country string `json:"c,omitempty"`  // ISO 3166 code: NL
	Browser string `json:"b,omitempty"`  // Firefox
	OS      string `json:"os,omitempty"` // Android
	Lang    string `json:"l,omitempty"`  // en
	Event
}

// Client is who sent events: the site they're on, their address and browser, and from the
// request, their country (from the proxy in front, if it says) and language (Accept-Language).
type Client struct {
	Site, IP, Agent, Country, Lang string
}

var (
	country = regexp.MustCompile(`^[A-Z]{2}$`)
	lang    = regexp.MustCompile(`^[a-z]{2,3}$`)
)

// Language is the first language in an Accept-Language header: "nl-NL,nl;q=0.9" is nl.
func Language(accept string) string {
	l, _, _ := strings.Cut(accept, ",")
	l, _, _ = strings.Cut(l, ";")
	l, _, _ = strings.Cut(strings.TrimSpace(l), "-")
	l = strings.ToLower(l)
	if !lang.MatchString(l) {
		return ""
	}
	return l
}

// Agent is a user agent's browser and operating system, roughly; "" when unknown.
func Agent(ua string) (browser, os string) {
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(ua, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("Edg/", "EdgA/", "EdgiOS/"):
		browser = "Edge"
	case has("OPR/", "Opera"):
		browser = "Opera"
	case has("SamsungBrowser/"):
		browser = "Samsung Internet"
	case has("Firefox/", "FxiOS/"):
		browser = "Firefox"
	case has("Chrome/", "CriOS/", "Chromium/"):
		browser = "Chrome"
	case has("Safari/"):
		browser = "Safari"
	}
	switch {
	case has("iPhone", "iPad", "iPod"):
		os = "iOS"
	case has("Android"):
		os = "Android"
	case has("Windows"):
		os = "Windows"
	case has("CrOS"):
		os = "ChromeOS"
	case has("Mac OS X", "Macintosh"):
		os = "macOS"
	case has("Linux", "X11"):
		os = "Linux"
	}
	return browser, os
}

// MaxEvents is the most events one request may carry.
const MaxEvents = 100

var (
	name   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,23}$`)
	tab    = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
	layout = map[string]bool{"": true, "phone": true, "tablet": true, "desktop": true}
)

// valid cleans e in place; false: drop it.
func valid(e *Event) bool {
	if !name.MatchString(e.T) || !strings.HasPrefix(e.P, "/") || len(e.P) > 200 || !layout[e.VW] {
		return false
	}
	if e.S != "" && !tab.MatchString(e.S) {
		return false
	}
	e.K, e.R = clip(e.K, 120), clip(e.R, 100)
	if e.X < 0 || e.X > 1 || e.Y < 0 || e.Y > 1e6 || e.V < 0 || e.V > 86400 || e.D < 0 || e.D > 100 {
		return false
	}
	return true
}

func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Store appends events to dir/YYYY-MM-DD.ndjson and drops files older than Keep days.
type Store struct {
	dir string

	mu   sync.Mutex
	keep int

	// the request log (requests.go): today's file, its lines, and those past MaxRequests
	reqDay           string
	reqFile          *os.File
	reqN, reqDropped int
	day              string // the open file's day
	f                *os.File
	salt             []byte // today's
}

// Open keeps events in dir, keepDays days (0: 90).
func Open(dir string, keepDays int) (*Store, error) {
	if keepDays <= 0 {
		keepDays = 90
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &Store{dir: dir, keep: keepDays}, nil
}

// SetKeep changes how many days are kept (from the next day's first event; 0: 90).
func (s *Store) SetKeep(days int) {
	if days <= 0 {
		days = 90
	}
	s.mu.Lock()
	s.keep = days
	s.mu.Unlock()
}

// Record stores the valid events among es, sent by c; it returns how many it kept.
func (s *Store) Record(es []Event, c Client, now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.rotate(now); err != nil {
		return 0, err
	}
	h := sha256.New()
	h.Write(s.salt)
	h.Write([]byte(c.IP + "\x00" + c.Agent))
	vis := hex.EncodeToString(h.Sum(nil)[:8])
	where := Line{At: now.Unix(), Site: c.Site, Visitor: vis, Lang: Language(c.Lang)}
	if country.MatchString(c.Country) && c.Country != "XX" { // XX: the proxy doesn't know
		where.Country = c.Country
	}
	where.Browser, where.OS = Agent(c.Agent)
	w := bufio.NewWriter(s.f)
	n := 0
	for i := range es {
		if n == MaxEvents || !valid(&es[i]) {
			continue
		}
		l := Line{At: where.At, Site: where.Site, Visitor: vis, Event: es[i]}
		if l.T == "view" {
			l = where
			l.Event = es[i]
		}
		b, _ := json.Marshal(l)
		w.Write(append(b, '\n'))
		n++
	}
	return n, w.Flush()
}

// rotate opens today's file and salt, and on a new day removes expired files.
func (s *Store) rotate(now time.Time) error {
	day := now.UTC().Format(time.DateOnly)
	if day == s.day {
		return nil
	}
	if s.f != nil {
		s.f.Close()
		s.f = nil
	}
	salt, err := s.daySalt(day)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, day+".ndjson"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	s.day, s.f, s.salt = day, f, salt
	s.expire(now)
	return nil
}

// daySalt is the day's salt, kept in dir/salt so restarts count the same visitors; a new
// day replaces it, and yesterday's is gone.
func (s *Store) daySalt(day string) ([]byte, error) {
	p := filepath.Join(s.dir, "salt")
	if b, err := os.ReadFile(p); err == nil {
		if d, v, ok := strings.Cut(strings.TrimSpace(string(b)), " "); ok && d == day {
			if salt, err := hex.DecodeString(v); err == nil && len(salt) == 32 {
				return salt, nil
			}
		}
	}
	salt := make([]byte, 32)
	rand.Read(salt)
	return salt, os.WriteFile(p, []byte(day+" "+hex.EncodeToString(salt)+"\n"), 0o600)
}

func (s *Store) expire(now time.Time) {
	cut := now.UTC().AddDate(0, 0, -s.keep).Format(time.DateOnly)
	for _, d := range s.days() {
		if d < cut {
			os.Remove(filepath.Join(s.dir, d+".ndjson"))
		}
	}
}

// days lists the stored days, oldest first.
func (s *Store) days() []string {
	entries, _ := os.ReadDir(s.dir)
	var out []string
	for _, e := range entries {
		if d, ok := strings.CutSuffix(e.Name(), ".ndjson"); ok {
			if _, err := time.Parse(time.DateOnly, d); err == nil {
				out = append(out, d)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Each calls fn for every stored line from the days from through to (YYYY-MM-DD).
func (s *Store) Each(from, to string, fn func(Line)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.days() {
		if d < from || d > to {
			continue
		}
		f, err := os.Open(filepath.Join(s.dir, d+".ndjson"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var l Line
			if json.Unmarshal(sc.Bytes(), &l) == nil {
				fn(l)
			}
		}
		f.Close()
	}
	return nil
}

// Close closes the open file.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reqFile != nil {
		s.reqFile.Close()
		s.reqFile, s.reqDay = nil, ""
	}
	if s.f == nil {
		return nil
	}
	err := s.f.Close()
	s.f, s.day = nil, ""
	return err
}
