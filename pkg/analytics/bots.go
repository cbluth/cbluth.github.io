package analytics

import (
	"sort"
	"time"
)

// Bots are the visitors (per day: dayVisitor) that look automated, and why. Crawlers that run a
// real browser pass the user agent check when the events come in; these are the signs they leave.
type Bots map[string]string

// Burst: at least BurstVisitors new visitors, none sent by another site, within BurstWindow is a
// crawler going through the site from many addresses.
const (
	BurstVisitors = 4
	BurstWindow   = 30 * time.Second
)

// dayVisitor is l's visitor on l's day: a visitor's hash changes daily.
func dayVisitor(l Line) string {
	return time.Unix(l.At, 0).UTC().Format(time.DateOnly) + l.Visitor
}

// Bots finds the visitors in the days from through to that look automated:
//   - no language: browsers send Accept-Language, scripted clients often don't;
//   - a click on nothing at exactly 0,0: a scripted click, not a tap;
//   - a burst: BurstVisitors new visitors, none with a referrer, within BurstWindow.
func (s *Store) Bots(from, to string) (Bots, error) {
	out := Bots{}
	type first struct {
		key string
		at  int64
		ref bool
	}
	firsts := map[string]*first{}
	err := s.Each(from, to, func(l Line) {
		k := dayVisitor(l)
		switch {
		case l.T == "view" && l.Lang == "":
			out[k] = "no language"
		case l.T == "click" && l.K == "" && l.X == 0 && l.Y == 0 && out[k] == "":
			out[k] = "clicks nowhere"
		}
		if l.T == "view" && firsts[k] == nil {
			firsts[k] = &first{key: k, at: l.At, ref: l.R != ""}
		}
	})
	fs := make([]*first, 0, len(firsts))
	for _, f := range firsts {
		if !f.ref {
			fs = append(fs, f)
		}
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].at < fs[j].at })
	win := int64(BurstWindow / time.Second)
	for i, j := 0, 0; i < len(fs); i++ {
		for j < len(fs) && fs[j].at-fs[i].at <= win {
			j++
		}
		if j-i >= BurstVisitors {
			for _, f := range fs[i:j] {
				if out[f.key] == "" {
					out[f.key] = "one of a burst"
				}
			}
		}
	}
	return out, err
}

// has says whether l is from one of b (false for a nil b).
func (b Bots) has(l Line) bool {
	_, ok := b[dayVisitor(l)]
	return ok
}
