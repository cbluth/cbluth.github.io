package analytics

import (
	"slices"
	"sort"
)

// Profile is one visitor's day behind a count: who they were (from their views) and what they
// did, in order.
type Profile struct {
	At       int64  `json:"at"`      // the first matching event
	Matches  int    `json:"matches"` // matching events that day
	Site     string `json:"site,omitempty"`
	Country  string `json:"c,omitempty"`
	Browser  string `json:"b,omitempty"`
	OS       string `json:"os,omitempty"`
	Lang     string `json:"l,omitempty"`
	Layout   string `json:"vw,omitempty"`
	Referrer string `json:"r,omitempty"`
	Bot      string `json:"bot,omitempty"` // why it looks like a bot (Bots)
	Trail    []Step `json:"trail"`
}

// Step is one thing a visitor did: a view, a click, a play.
type Step struct {
	At    int64   `json:"at"`
	T     string  `json:"t"`
	P     string  `json:"p"`
	K     string  `json:"k,omitempty"`
	V     float64 `json:"v,omitempty"` // a view: seconds the page was seen
	Match bool    `json:"match,omitempty"`
}

// Found is the profiles behind one count of the summary.
type Found struct {
	By       string    `json:"by"`
	Key      string    `json:"key"`
	Events   int       `json:"events"`
	Visitors int       `json:"visitors"` // visitor-days
	Profiles []Profile `json:"profiles"` // newest first, at most MaxProfiles
}

// By are the summary's lists Find takes, as named in its query.
var By = []string{"page", "referrer", "click", "country", "browser", "os", "lang", "layout", "site", "event", "play", "skip"}

const (
	MaxProfiles = 100
	MaxTrail    = 200
)

// matches says whether l counts toward key in the summary's list by.
func matches(l Line, by, key string) bool {
	view := l.T == "view"
	switch by {
	case "page":
		return view && l.P == key
	case "referrer":
		return view && l.R == key
	case "click":
		return l.T == "click" && l.K == key
	case "country":
		return view && or(l.Country) == key
	case "browser":
		return view && or(l.Browser) == key
	case "os":
		return view && or(l.OS) == key
	case "lang":
		return view && or(l.Lang) == key
	case "layout":
		return view && l.VW == key
	case "site":
		return view && l.Site == key
	case "event":
		return l.T == key
	case "play", "skip":
		return l.T == by && l.K == key
	}
	return false
}

// Find gathers the visitors behind key in the summary's list by (one of By) over the days from
// through to: one profile per visitor and day, with that day's trail. bots marks profiles, and
// with hide leaves them out.
func (s *Store) Find(from, to, by, key string, bots Bots, hide bool) (Found, error) {
	out := Found{By: by, Key: key, Profiles: []Profile{}}
	if !slices.Contains(By, by) {
		return out, nil
	}
	day := dayVisitor
	found := map[string]*Profile{}
	err := s.Each(from, to, func(l Line) {
		if !matches(l, by, key) || hide && bots.has(l) {
			return
		}
		out.Events++
		p := found[day(l)]
		if p == nil {
			p = &Profile{At: l.At, Bot: bots[day(l)]}
			found[day(l)] = p
		}
		p.Matches++
	})
	if err != nil || len(found) == 0 {
		return out, err
	}
	out.Visitors = len(found)
	views := map[[2]string]int{} // tab + page: the trail's last view of it, for time
	err = s.Each(from, to, func(l Line) {
		p := found[day(l)]
		if p == nil {
			return
		}
		if l.T == "view" {
			if p.Site == "" { // the day's first view says who
				p.Site, p.Country, p.Browser, p.OS, p.Lang, p.Layout, p.Referrer =
					l.Site, l.Country, l.Browser, l.OS, l.Lang, l.VW, l.R
			}
		}
		if l.T == "time" {
			if i, ok := views[[2]string{day(l) + l.S, l.P}]; ok {
				p.Trail[i].V += l.V
			}
			return
		}
		if len(p.Trail) == MaxTrail {
			return
		}
		if l.T == "view" {
			views[[2]string{day(l) + l.S, l.P}] = len(p.Trail)
		}
		p.Trail = append(p.Trail, Step{At: l.At, T: l.T, P: l.P, K: l.K, Match: matches(l, by, key)})
	})
	for _, p := range found {
		out.Profiles = append(out.Profiles, *p)
	}
	sort.Slice(out.Profiles, func(i, j int) bool { return out.Profiles[i].At > out.Profiles[j].At })
	if len(out.Profiles) > MaxProfiles {
		out.Profiles = out.Profiles[:MaxProfiles]
	}
	return out, err
}
