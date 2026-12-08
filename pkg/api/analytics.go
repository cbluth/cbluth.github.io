package api

// Analytics (pkg/analytics):
//
//	POST /api/analytics          [events]  (public: from this site's pages, or AnalyticsOrigins)
//	GET  /api/analytics/summary  ?from=YYYY-MM-DD&to=YYYY-MM-DD  (signed; default: 30 days)
//
// summary, heat and find leave out likely bots (analytics.Bots) unless ?bots=1.
//	GET  /api/analytics/heat     ?page=/blog/&layout=phone&from=&to=  (signed): clicks to draw
//	GET  /api/analytics/requests ?from=&to=  (signed): the request log, errors and probes
//	GET  /api/analytics/page     ?page=/blog/x/&from=&to=  (signed): one page, for the footer
//	GET  /api/analytics/find     ?by=click&key=theme&from=&to=  (signed): the visitors behind a count
//	GET  /api/analytics/requests/find ?by=trap&key=/old/&from=&to=  (signed): the clients behind a count
//
// Pages send with navigator.sendBeacon as text/plain, so the Pages copy can send here with
// no preflight. Dropped: other origins, bots, the admin's own visits, over 30 requests a
// minute from one address, and everything while analytics is off in the settings.

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"cobin.io/pkg/analytics"
)

var bots = regexp.MustCompile(`(?i)bot|crawl|spider|slurp|headless|lighthouse|curl|wget|python|go-http|java/|preview`)

// rateLimit allows n hits a minute per key.
type rateLimit struct {
	n      int
	mu     sync.Mutex
	window int64
	hits   map[string]int
}

func (l *rateLimit) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if w := now.Unix() / 60; w != l.window || l.hits == nil {
		l.window, l.hits = w, map[string]int{}
	}
	l.hits[key]++
	return l.hits[key] <= l.n
}

// analyticsSite is the host the request's page is on, if it may send analytics here.
func (s *server) analyticsSite(r *http.Request) (string, bool) {
	o := r.Header.Get("Origin")
	u, err := url.Parse(o)
	if o == "" || err != nil || u.Host == "" {
		return "", false
	}
	return u.Host, u.Host == r.Host || slices.Contains(s.analyticsOrigins(), o)
}

func (s *server) recordAnalytics(w http.ResponseWriter, r *http.Request) {
	site, ok := s.analyticsSite(r)
	if !ok {
		writeError(w, http.StatusForbidden, "not from this site")
		return
	}
	if site != r.Host {
		w.Header().Set("Access-Control-Allow-Origin", r.Header.Get("Origin"))
		w.Header().Set("Vary", "Origin")
	}
	ip, agent := clientIP(r), r.UserAgent()
	if !s.analyticsOn() || bots.MatchString(agent) || agent == "" || (s.logins != nil && s.logins.session(r) != nil) ||
		!s.analyticsLimit.allow(ip, time.Now()) {
		w.WriteHeader(http.StatusNoContent) // quietly: nothing for the page to do about it
		return
	}
	var es []analytics.Event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&es); err != nil {
		writeError(w, http.StatusBadRequest, "want a JSON list of events")
		return
	}
	if len(agent) > 200 {
		agent = agent[:200]
	}
	c := analytics.Client{Site: site, IP: ip, Agent: agent, Country: r.Header.Get(CountryHeader), Lang: r.Header.Get("Accept-Language")}
	if _, err := s.cfg.Analytics.Record(es, c, time.Now()); err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't store events")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// analyticsRange is the request's from and to (default: the 30 days to today); false: an
// error was written.
func analyticsRange(w http.ResponseWriter, r *http.Request) (from, to string, ok bool) {
	q := r.URL.Query()
	to, from = q.Get("to"), q.Get("from")
	if to == "" {
		to = time.Now().UTC().Format(time.DateOnly)
	}
	end, err := time.Parse(time.DateOnly, to)
	if err != nil {
		writeError(w, http.StatusBadRequest, "to: want YYYY-MM-DD")
		return "", "", false
	}
	if from == "" {
		from = end.AddDate(0, 0, -29).Format(time.DateOnly)
	} else if _, err := time.Parse(time.DateOnly, from); err != nil {
		writeError(w, http.StatusBadRequest, "from: want YYYY-MM-DD")
		return "", "", false
	}
	return from, to, true
}

func (s *server) analyticsSummary(w http.ResponseWriter, r *http.Request) {
	from, to, ok := analyticsRange(w, r)
	if !ok {
		return
	}
	skip, err := s.skipBots(r, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	sum, err := s.cfg.Analytics.Summarize(from, to, skip)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *server) analyticsRequests(w http.ResponseWriter, r *http.Request) {
	from, to, ok := analyticsRange(w, r)
	if !ok {
		return
	}
	out, err := s.cfg.Analytics.SummarizeRequests(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) analyticsHeat(w http.ResponseWriter, r *http.Request) {
	from, to, ok := analyticsRange(w, r)
	if !ok {
		return
	}
	page, layout := r.URL.Query().Get("page"), r.URL.Query().Get("layout")
	if page == "" {
		writeError(w, http.StatusBadRequest, "page: which page")
		return
	}
	skip, err := s.skipBots(r, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	heat, err := s.cfg.Analytics.Heat(from, to, page, layout, skip)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, heat)
}

func (s *server) analyticsFind(w http.ResponseWriter, r *http.Request) {
	from, to, ok := analyticsRange(w, r)
	if !ok {
		return
	}
	by, key := r.URL.Query().Get("by"), r.URL.Query().Get("key")
	if !slices.Contains(analytics.By, by) {
		writeError(w, http.StatusBadRequest, "by: one of "+strings.Join(analytics.By, ", "))
		return
	}
	bots, err := s.cfg.Analytics.Bots(from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := s.cfg.Analytics.Find(from, to, by, key, bots, r.URL.Query().Get("bots") != "1")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) analyticsFindRequests(w http.ResponseWriter, r *http.Request) {
	from, to, ok := analyticsRange(w, r)
	if !ok {
		return
	}
	by, key := r.URL.Query().Get("by"), r.URL.Query().Get("key")
	if !slices.Contains(analytics.RequestBy, by) {
		writeError(w, http.StatusBadRequest, "by: one of "+strings.Join(analytics.RequestBy, ", "))
		return
	}
	out, err := s.cfg.Analytics.FindRequests(from, to, by, key)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// skipBots is the likely bots to leave out: none with ?bots=1.
func (s *server) skipBots(r *http.Request, from, to string) (analytics.Bots, error) {
	if r.URL.Query().Get("bots") == "1" {
		return nil, nil
	}
	return s.cfg.Analytics.Bots(from, to)
}

func (s *server) analyticsPage(w http.ResponseWriter, r *http.Request) {
	from, to, ok := analyticsRange(w, r)
	if !ok {
		return
	}
	page := r.URL.Query().Get("page")
	if page == "" {
		writeError(w, http.StatusBadRequest, "page: which page")
		return
	}
	skip, err := s.skipBots(r, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out, err := s.cfg.Analytics.Page(from, to, page, skip)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}
