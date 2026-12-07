// Package settings holds what the admin can change from the browser, live: the values from
// config.yaml are the defaults, and each one changed in the admin panel is kept in
// <data_dir>/settings.json, over them. Keys, roles, TLS, addresses and folders stay in
// config.yaml, which the site can't write.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Settings are the site's live settings.
type Settings struct {
	Comments          bool     `json:"comments"`            // visitors may comment on posts
	CommentCheck      string   `json:"comment_check"`       // before posting: off, work (proof of work) or question
	CommentWorkBits   int      `json:"comment_work_bits"`   // work's difficulty: 8-24 (each one doubles it)
	CommentQuestion   string   `json:"comment_question"`    // question's question, shown to visitors
	CommentAnswer     string   `json:"comment_answer"`      // and its answer (case and spacing don't matter)
	Analytics         bool     `json:"analytics"`           // record what visitors do
	AnalyticsKeepDays int      `json:"analytics_keep_days"` // 1-3650
	RequestLog        bool     `json:"request_log"`         // keep errors and attacks (pkg/analytics/requests.go)
	AnalyticsOrigins  []string `json:"analytics_origins"`   // other sites that may send analytics
	Traps             []string `json:"traps"`               // paths whose requests the log keeps, with the address: /old/
	UploadMaxMB       int64    `json:"upload_max_mb"`       // 1-90
	CacheSeconds      int      `json:"cache_seconds"`       // 0 (off) to 86400
	CacheMaxMB        int64    `json:"cache_max_mb"`        // 1-4096
	LoginHours        int      `json:"login_hours"`         // 1-720
}

// Check says what's wrong with s, if anything.
func (s Settings) Check() error {
	var errs []string
	bad := func(ok bool, msg string) {
		if !ok {
			errs = append(errs, msg)
		}
	}
	bad(slices.Contains([]string{"off", "work", "question"}, s.CommentCheck), "comment_check: off, work or question")
	bad(s.CommentWorkBits >= 8 && s.CommentWorkBits <= 24, "comment_work_bits: 8 to 24")
	bad(len(s.CommentQuestion) <= 200 && len(s.CommentAnswer) <= 100, "comment_question: at most 200 characters, comment_answer 100")
	bad(s.CommentCheck != "question" || (strings.TrimSpace(s.CommentQuestion) != "" && strings.TrimSpace(s.CommentAnswer) != ""),
		"comment_check question: needs comment_question and comment_answer")
	bad(s.AnalyticsKeepDays >= 1 && s.AnalyticsKeepDays <= 3650, "analytics_keep_days: 1 to 3650")
	bad(s.UploadMaxMB >= 1 && s.UploadMaxMB <= 90, "upload_max_mb: 1 to 90")
	bad(s.CacheSeconds >= 0 && s.CacheSeconds <= 86400, "cache_seconds: 0 to 86400")
	bad(s.CacheMaxMB >= 1 && s.CacheMaxMB <= 4096, "cache_max_mb: 1 to 4096")
	bad(s.LoginHours >= 1 && s.LoginHours <= 720, "login_hours: 1 to 720")
	bad(len(s.Traps) <= 50, "traps: at most 50")
	for _, t := range s.Traps {
		bad(strings.HasPrefix(t, "/") && len(t) > 1 && len(t) <= 100 && !strings.ContainsAny(t, " ?#"), "traps: "+t+" is not like /old/")
	}
	for _, o := range s.AnalyticsOrigins {
		bad(Origin(o), "analytics_origins: "+o+" is not like https://example.com")
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

// Origin says whether o is a site origin: https://example.com, no path.
func Origin(o string) bool {
	rest, ok := strings.CutPrefix(o, "https://")
	if !ok {
		rest, ok = strings.CutPrefix(o, "http://")
	}
	return ok && rest != "" && !strings.ContainsAny(rest, "/?#@ ")
}

// Store keeps the settings, telling OnChange's functions of each change.
type Store struct {
	path     string // "": in memory
	defaults Settings

	mu        sync.Mutex
	overrides map[string]json.RawMessage // the changed ones, by JSON name
	cur       Settings
	hooks     []func(Settings)
}

// Open reads path's changes over defaults; path "" keeps changes in memory. A setting the
// file has that no longer exists is dropped; a bad value is an error.
func Open(path string, defaults Settings) (*Store, error) {
	if err := defaults.Check(); err != nil {
		return nil, fmt.Errorf("settings: defaults: %w", err)
	}
	s := &Store{path: path, defaults: defaults, overrides: map[string]json.RawMessage{}, cur: defaults}
	if path == "" {
		return s, nil
	}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	} else if err != nil {
		return nil, err
	}
	var o map[string]json.RawMessage
	if err := json.Unmarshal(b, &o); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for k := range o {
		if !slices.Contains(Names(), k) {
			delete(o, k)
		}
	}
	cur, err := apply(defaults, o)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.overrides, s.cur = o, cur
	return s, nil
}

// Names are the settings' JSON names.
func Names() []string {
	b, _ := json.Marshal(Settings{})
	var m map[string]any
	json.Unmarshal(b, &m)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// apply is base with overrides, checked.
func apply(base Settings, o map[string]json.RawMessage) (Settings, error) {
	b, _ := json.Marshal(o)
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&base); err != nil {
		return base, err
	}
	if base.AnalyticsOrigins == nil {
		base.AnalyticsOrigins = []string{}
	}
	if base.Traps == nil {
		base.Traps = []string{}
	}
	return base, base.Check()
}

// Get is the settings now.
func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cur
}

// View is the settings, their defaults, and which are changed from them.
type View struct {
	Settings Settings `json:"settings"`
	Defaults Settings `json:"defaults"`
	Changed  []string `json:"changed"`
}

func (s *Store) View() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := View{Settings: s.cur, Defaults: s.defaults, Changed: []string{}}
	for k := range s.overrides {
		v.Changed = append(v.Changed, k)
	}
	sort.Strings(v.Changed)
	return v
}

// Update changes settings by JSON name; a null value goes back to the default. Nothing
// changes unless all of it is valid.
func (s *Store) Update(patch map[string]json.RawMessage) (Settings, error) {
	s.mu.Lock()
	o := make(map[string]json.RawMessage, len(s.overrides)+len(patch))
	for k, v := range s.overrides {
		o[k] = v
	}
	for k, v := range patch {
		if !slices.Contains(Names(), k) {
			s.mu.Unlock()
			return Settings{}, fmt.Errorf("no setting %q", k)
		}
		if string(bytes.TrimSpace(v)) == "null" {
			delete(o, k)
		} else {
			o[k] = v
		}
	}
	cur, err := apply(s.defaults, o)
	if err == nil {
		err = s.save(o)
	}
	if err != nil {
		s.mu.Unlock()
		return Settings{}, err
	}
	s.overrides, s.cur = o, cur
	hooks := slices.Clone(s.hooks)
	s.mu.Unlock()
	for _, f := range hooks {
		f(cur)
	}
	return cur, nil
}

// OnChange calls f with the settings now, and after each change.
func (s *Store) OnChange(f func(Settings)) {
	s.mu.Lock()
	s.hooks = append(s.hooks, f)
	cur := s.cur
	s.mu.Unlock()
	f(cur)
}

func (s *Store) save(o map[string]json.RawMessage) error {
	if s.path == "" {
		return nil
	}
	b, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".settings-*")
	if err != nil {
		return err
	}
	if _, err = tmp.Write(append(b, '\n')); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), s.path)
}
