package analytics

import (
	"sort"
	"time"
)

// Summary is the stored events added up, for the admin page.
type Summary struct {
	From      string  `json:"from"`
	To        string  `json:"to"`
	Views     int     `json:"views"`
	Visitors  int     `json:"visitors"`   // per day, added up: one person on two days is two
	Visits    int     `json:"visits"`     // one tab's views on one day
	Bots      int     `json:"bots"`       // visitors (per day) left out as likely bots
	Bounces   int     `json:"bounces"`    // visits of one view
	VisitTime float64 `json:"visit_time"` // seconds a visit is seen, on average
	Days      []Day   `json:"days"`
	Pages     []Count `json:"pages"`     // views per page
	Sites     []Count `json:"sites"`     // views per site (cobin.io, the Pages copy)
	Referrers []Count `json:"referrers"` // views per referring host
	Layouts   []Count `json:"layouts"`   // views per phone/tablet/desktop
	Countries []Count `json:"countries"` // visitors per country (NL)
	Browsers  []Count `json:"browsers"`  // visitors per browser
	Systems   []Count `json:"systems"`   // visitors per operating system
	Languages []Count `json:"languages"` // visitors per language (en)
	Clicks    []Count `json:"clicks"`    // per target (links, buttons, data-m)
	Plays     []Count `json:"plays"`     // per track
	Skips     []Count `json:"skips"`     // per track
	Events    []Count `json:"events"`    // custom events per name
	Reading   []Read  `json:"reading"`   // time and scroll per page
}

// Day is one day's views and visitors.
type Day struct {
	Date     string `json:"date"`
	Views    int    `json:"views"`
	Visitors int    `json:"visitors"`
}

// Count is a key and how often.
type Count struct {
	Key string `json:"key"`
	N   int    `json:"n"`
}

// Read is how long a page was read, and how far down, on average.
type Read struct {
	Page    string  `json:"page"`
	Seconds float64 `json:"seconds"`
	Depth   float64 `json:"depth"` // percent
	Visits  int     `json:"visits"`
}

// Top is how many entries each list keeps.
const Top = 50

// Summarize adds up the days from through to, leaving out skip's visitors.
func (s *Store) Summarize(from, to string, skip Bots) (Summary, error) {
	out := Summary{From: from, To: to, Bots: len(skip)}
	days := map[string]*Day{}
	seen := map[string]bool{} // day + visitor
	pages, sites, refs, layouts := counter{}, counter{}, counter{}, counter{}
	clicks, plays, skips, events := counter{}, counter{}, counter{}, counter{}
	countries, browsers, systems, langs := counter{}, counter{}, counter{}, counter{}
	type tally struct {
		views int
		secs  float64
	}
	tallies := map[string]*tally{} // a visit: day + visitor + tab
	visitOf := func(l Line, date string) *tally {
		k := date + l.Visitor + l.S
		v := tallies[k]
		if v == nil {
			v = &tally{}
			tallies[k] = v
		}
		return v
	}
	type visit struct{ secs, depth float64 }
	visits := map[[2]string]*visit{} // page, tab+visitor+day: one reading of a page
	err := s.Each(from, to, func(l Line) {
		if skip.has(l) {
			return
		}
		date := time.Unix(l.At, 0).UTC().Format(time.DateOnly)
		d := days[date]
		if d == nil {
			d = &Day{Date: date}
			days[date] = d
		}
		switch l.T {
		case "view":
			d.Views++
			out.Views++
			if k := date + l.Visitor; !seen[k] {
				seen[k] = true
				d.Visitors++
				out.Visitors++
				countries[or(l.Country)]++
				browsers[or(l.Browser)]++
				systems[or(l.OS)]++
				langs[or(l.Lang)]++
			}
			visitOf(l, date).views++
			pages[l.P]++
			sites[l.Site]++
			layouts[l.VW]++
			if l.R != "" {
				refs[l.R]++
			}
		case "click":
			if l.K != "" { // a tap on nothing: heat map only
				clicks[l.K]++
			}
		case "time":
			k := [2]string{l.P, l.S + l.Visitor + date}
			v := visits[k]
			if v == nil {
				v = &visit{}
				visits[k] = v
			}
			v.secs += l.V
			v.depth = max(v.depth, l.D)
			visitOf(l, date).secs += l.V
		case "play":
			plays[l.K]++
		case "skip":
			skips[l.K]++
		default:
			events[l.T]++
		}
	})
	if err != nil {
		return out, err
	}
	for _, d := range days {
		out.Days = append(out.Days, *d)
	}
	sort.Slice(out.Days, func(i, j int) bool { return out.Days[i].Date < out.Days[j].Date })
	out.Pages, out.Sites, out.Referrers, out.Layouts = pages.top(), sites.top(), refs.top(), layouts.top()
	out.Clicks, out.Plays, out.Skips, out.Events = clicks.top(), plays.top(), skips.top(), events.top()
	out.Countries, out.Browsers, out.Systems, out.Languages = countries.top(), browsers.top(), systems.top(), langs.top()
	for _, v := range tallies {
		if v.views == 0 {
			continue // time from a view on an earlier day
		}
		out.Visits++
		if v.views == 1 {
			out.Bounces++
		}
		out.VisitTime += v.secs
	}
	if out.Visits > 0 {
		out.VisitTime /= float64(out.Visits)
	}
	reads := map[string]*Read{}
	for k, v := range visits {
		r := reads[k[0]]
		if r == nil {
			r = &Read{Page: k[0]}
			reads[k[0]] = r
		}
		r.Seconds += v.secs
		r.Depth += v.depth
		r.Visits++
	}
	for _, r := range reads {
		r.Seconds /= float64(r.Visits)
		r.Depth /= float64(r.Visits)
		out.Reading = append(out.Reading, *r)
	}
	sort.Slice(out.Reading, func(i, j int) bool {
		a, b := out.Reading[i], out.Reading[j]
		return a.Visits > b.Visits || a.Visits == b.Visits && a.Page < b.Page
	})
	if len(out.Reading) > Top {
		out.Reading = out.Reading[:Top]
	}
	return out, nil
}

type counter map[string]int

// or is s, or "?" when it isn't known.
func or(s string) string {
	if s == "" {
		return "?"
	}
	return s
}

// top is the Top most frequent keys, most first.
func (c counter) top() []Count {
	out := make([]Count, 0, len(c))
	for k, n := range c {
		out = append(out, Count{k, n})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].N > out[j].N || out[i].N == out[j].N && out[i].Key < out[j].Key
	})
	if len(out) > Top {
		out = out[:Top]
	}
	return out
}

// Heat is where a page was clicked in one layout: points binned to 1% of the width and
// HeatRow pixels of height, and the click targets on that page.
type Heat struct {
	Page    string  `json:"page"`
	Layout  string  `json:"layout"`
	Clicks  int     `json:"clicks"`
	Points  []Point `json:"points"`
	Targets []Count `json:"targets"`
}

// Point is a bin: X a fraction of the page width, Y pixels from the top, N clicks.
type Point struct {
	X float64 `json:"x"`
	Y int     `json:"y"`
	N int     `json:"n"`
}

// HeatRow is a bin's height in pixels.
const HeatRow = 10

// Heat gathers page's clicks in layout ("" any) over the days from through to, leaving out
// skip's visitors.
func (s *Store) Heat(from, to, page, layout string, skip Bots) (Heat, error) {
	out := Heat{Page: page, Layout: layout, Points: []Point{}}
	bins := map[[2]int]int{}
	targets := counter{}
	err := s.Each(from, to, func(l Line) {
		// no layout: from the keyboard; at 0,0 exactly: a click with no place (stored before the
		// page left those out), not a tap in the corner
		if l.T != "click" || skip.has(l) || l.P != page || l.VW == "" || layout != "" && l.VW != layout || l.X == 0 && l.Y == 0 {
			return
		}
		out.Clicks++
		targets[l.K]++
		bins[[2]int{min(int(l.X*100), 99), int(l.Y) / HeatRow}]++
	})
	for b, n := range bins {
		out.Points = append(out.Points, Point{X: (float64(b[0]) + 0.5) / 100, Y: b[1]*HeatRow + HeatRow/2, N: n})
	}
	sort.Slice(out.Points, func(i, j int) bool {
		a, b := out.Points[i], out.Points[j]
		return a.Y < b.Y || a.Y == b.Y && a.X < b.X
	})
	out.Targets = targets.top()
	return out, err
}
