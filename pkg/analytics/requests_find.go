package analytics

import (
	"slices"
	"sort"
	"strings"
)

// Requester is one client's day behind a count of the request log: who (address, agent,
// country) and every request it made that day, in order.
type Requester struct {
	At      int64     `json:"at"`      // the first matching request
	Matches int       `json:"matches"` // matching requests that day
	Client  string    `json:"client"`
	IP      string    `json:"ip,omitempty"`
	Country string    `json:"c,omitempty"`
	Agent   string    `json:"agent,omitempty"`
	Views   int       `json:"views"` // pages it viewed that day, by the analytics (same client hash)
	Trail   []Request `json:"trail"`
	Match   []bool    `json:"match"` // per trail entry
}

// FoundRequests is the clients behind one count of the request log.
type FoundRequests struct {
	By       string      `json:"by"`
	Key      string      `json:"key"`
	Requests int         `json:"requests"`
	Clients  int         `json:"clients"`    // client-days
	Found    []Requester `json:"requesters"` // newest first, at most MaxProfiles
}

// RequestBy are the request log's lists FindRequests takes, as named in its query.
var RequestBy = []string{"kind", "probe", "ip", "trap", "trapper", "robots", "path", "status", "country", "agent", "client"}

// matchesRequest says whether r counts toward key in the request summary's list by.
func matchesRequest(r Request, by, key string) bool {
	path, _, _ := strings.Cut(r.Path, "?")
	switch by {
	case "kind":
		return r.Kind == key
	case "probe":
		return r.Kind == "probe" && path == key
	case "ip":
		return (r.Kind == "probe" || r.Kind == "trap") && or(r.IP) == key
	case "trap":
		return r.Kind == "trap" && path == key
	case "trapper":
		return r.Kind == "trap" && or(r.Agent) == key
	case "robots":
		return r.Kind == "robots" && or(r.Agent) == key
	case "path":
		return (r.Kind == "not_found" || r.Kind == "error") && path == key
	case "status":
		return itoa(r.Status) == key
	case "country":
		return or(r.Country) == key
	case "agent":
		return or(r.Agent) == key
	case "client":
		return r.Client == key
	}
	return false
}

// FindRequests gathers the clients behind key in the request summary's list by (one of
// RequestBy) over the days from through to: one per client and day, with that day's requests.
func (s *Store) FindRequests(from, to, by, key string) (FoundRequests, error) {
	out := FoundRequests{By: by, Key: key, Found: []Requester{}}
	if !slices.Contains(RequestBy, by) {
		return out, nil
	}
	found := map[string]*Requester{}
	err := s.eachRequest(from, to, func(date string, r Request) {
		if !matchesRequest(r, by, key) {
			return
		}
		out.Requests++
		p := found[date+r.Client]
		if p == nil {
			p = &Requester{At: r.At, Client: r.Client}
			found[date+r.Client] = p
		}
		p.Matches++
	})
	if err != nil || len(found) == 0 {
		return out, err
	}
	out.Clients = len(found)
	err = s.eachRequest(from, to, func(date string, r Request) {
		p := found[date+r.Client]
		if p == nil {
			return
		}
		p.IP, p.Country, p.Agent = orElse(r.IP, p.IP), orElse(r.Country, p.Country), orElse(r.Agent, p.Agent)
		if len(p.Trail) < MaxTrail {
			p.Trail = append(p.Trail, r)
			p.Match = append(p.Match, matchesRequest(r, by, key))
		}
	})
	if err != nil {
		return out, err
	}
	err = s.Each(from, to, func(l Line) {
		if p := found[dayVisitor(l)]; p != nil && l.T == "view" {
			p.Views++
		}
	})
	for _, p := range found {
		out.Found = append(out.Found, *p)
	}
	sort.Slice(out.Found, func(i, j int) bool { return out.Found[i].At > out.Found[j].At })
	if len(out.Found) > MaxProfiles {
		out.Found = out.Found[:MaxProfiles]
	}
	return out, err
}

// orElse is a, or b when a is empty.
func orElse(a, b string) string {
	if a == "" {
		return b
	}
	return a
}
