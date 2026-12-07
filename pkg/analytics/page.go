package analytics

import "time"

// PageStats is one page over some days: for the footer a signed-in browser shows.
type PageStats struct {
	Page      string  `json:"page"`
	From      string  `json:"from"`
	To        string  `json:"to"`
	Views     int     `json:"views"`
	Visitors  int     `json:"visitors"` // per day, added up
	Readings  int     `json:"readings"` // visits with time on the page
	Seconds   float64 `json:"seconds"`  // per reading, on average
	Depth     float64 `json:"depth"`    // deepest scroll per reading, percent, on average
	Referrers []Count `json:"referrers"`
	Clicks    []Count `json:"clicks"` // what was clicked on it
	Days      []Day   `json:"days"`   // views and visitors per day, from through to
}

// Page adds up page's views, reading and clicks over the days from through to, leaving out
// skip's visitors.
func (s *Store) Page(from, to, page string, skip Bots) (PageStats, error) {
	out := PageStats{Page: page, From: from, To: to}
	days := map[string]*Day{}
	seen := map[string]bool{}
	refs, clicks := counter{}, counter{}
	type reading struct{ secs, depth float64 }
	readings := map[string]*reading{}
	err := s.Each(from, to, func(l Line) {
		if l.P != page || skip.has(l) {
			return
		}
		date := time.Unix(l.At, 0).UTC().Format(time.DateOnly)
		switch l.T {
		case "view":
			d := days[date]
			if d == nil {
				d = &Day{Date: date}
				days[date] = d
			}
			d.Views++
			out.Views++
			if k := date + l.Visitor; !seen[k] {
				seen[k] = true
				d.Visitors++
				out.Visitors++
			}
			if l.R != "" {
				refs[l.R]++
			}
		case "click":
			if l.K != "" {
				clicks[l.K]++
			}
		case "time":
			k := date + l.Visitor + l.S
			r := readings[k]
			if r == nil {
				r = &reading{}
				readings[k] = r
			}
			r.secs += l.V
			r.depth = max(r.depth, l.D)
		}
	})
	for _, r := range readings {
		out.Seconds += r.secs
		out.Depth += r.depth
	}
	if out.Readings = len(readings); out.Readings > 0 {
		out.Seconds /= float64(out.Readings)
		out.Depth /= float64(out.Readings)
	}
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, to)
	for d := start; !d.After(end) && len(out.Days) < 3660; d = d.AddDate(0, 0, 1) {
		date := d.Format(time.DateOnly)
		if v := days[date]; v != nil {
			out.Days = append(out.Days, *v)
		} else {
			out.Days = append(out.Days, Day{Date: date})
		}
	}
	out.Referrers, out.Clicks = refs.top(), clicks.top()
	return out, err
}
