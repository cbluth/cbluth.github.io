package proxy

import (
	"bytes"
	"container/list"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CacheHeader reports HIT or MISS on GET/HEAD responses that went through the cache.
const CacheHeader = "X-Site-Cache"

// Cache keeps upstream GET responses in memory (LRU, bounded by MaxBytes).
// An entry lives for the upstream max-age, capped at TTL. Responses with
// Set-Cookie, no-store, private or no-cache are never kept. Purge empties it.
type Cache struct {
	next     http.Handler
	ttl      time.Duration
	maxBytes int64
	maxEntry int64
	now      func() time.Time

	mu           sync.Mutex
	lru          *list.List // front = most recent; values are *entry
	items        map[string]*list.Element
	size         int64
	gen          uint64 // bumped by Purge, so fetches started before it aren't stored
	hits, misses int64
}

type entry struct {
	key     string
	status  int
	header  http.Header
	body    []byte
	age     int // upstream Age when stored
	stored  time.Time
	expires time.Time
	hits    int64
}

// cacheable statuses: pages, redirects, and 404s (cheap answers for scanners).
var cacheable = map[int]bool{200: true, 301: true, 308: true, 404: true}

// NewCache wraps next. ttl caps how long any entry is kept; maxBytes bounds the total.
func NewCache(next http.Handler, ttl time.Duration, maxBytes int64) *Cache {
	return &Cache{
		next: next, ttl: ttl, maxBytes: maxBytes, maxEntry: maxBytes / 8,
		now: time.Now, lru: list.New(), items: map[string]*list.Element{},
	}
}

// SetLimits changes the TTL cap (0: pass everything through) and the total size, dropping
// what no longer fits.
func (c *Cache) SetLimits(ttl time.Duration, maxBytes int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ttl, c.maxBytes, c.maxEntry = ttl, maxBytes, maxBytes/8
	if ttl <= 0 {
		c.gen++
		c.lru.Init()
		c.items = map[string]*list.Element{}
		c.size = 0
	}
	for c.size > c.maxBytes && c.lru.Len() > 0 {
		c.remove(c.lru.Back())
	}
}

func (c *Cache) limits() (time.Duration, int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ttl, c.maxEntry
}

func (c *Cache) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ttl, maxEntry := c.limits()
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || r.Header.Get("Range") != "" || ttl <= 0 {
		c.next.ServeHTTP(w, r)
		return
	}

	// One variant per encoding: ask upstream for exactly gzip or (with no header) identity.
	enc := "identity"
	if acceptsGzip(r.Header.Get("Accept-Encoding")) {
		enc = "gzip"
	}
	key := enc + " " + r.URL.RequestURI()

	e, gen := c.get(key)
	if e != nil {
		c.serve(w, r, e)
		return
	}
	c.mu.Lock()
	c.misses++
	c.mu.Unlock()

	r = r.Clone(r.Context())
	if enc == "gzip" {
		r.Header.Set("Accept-Encoding", "gzip")
	} else {
		r.Header.Del("Accept-Encoding")
	}
	if r.Method == http.MethodHead { // fill the cache from HEADs too
		r.Method = http.MethodGet
		w = headWriter{w}
	}
	r.Header.Del("If-None-Match") // want a full body to store
	r.Header.Del("If-Modified-Since")

	rec := &recorder{ResponseWriter: w, status: http.StatusOK, limit: maxEntry}
	w.Header().Set(CacheHeader, "MISS")
	c.next.ServeHTTP(rec, r)

	if ttl := entryTTL(rec, ttl); ttl > 0 && !rec.overflow {
		now := c.now()
		h := w.Header().Clone()
		h.Del(CacheHeader)
		age, _ := strconv.Atoi(h.Get("Age"))
		c.put(gen, &entry{key: key, status: rec.status, header: h, body: rec.buf.Bytes(), age: age, stored: now, expires: now.Add(ttl)})
	}
}

func (c *Cache) serve(w http.ResponseWriter, r *http.Request, e *entry) {
	h := w.Header()
	for k, v := range e.header {
		h[k] = v
	}
	h.Set(CacheHeader, "HIT")
	h.Set("Age", strconv.Itoa(e.age+int(c.now().Sub(e.stored).Seconds())))
	if etag := e.header.Get("ETag"); etag != "" && e.status == 200 && r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(e.status)
	if r.Method != http.MethodHead {
		w.Write(e.body)
	}
}

// entryTTL is upstream max-age (s-maxage wins) capped at ttl, or 0 if not cacheable.
func entryTTL(rec *recorder, ttl time.Duration) time.Duration {
	h := rec.Header()
	if !cacheable[rec.status] || h.Get("Set-Cookie") != "" {
		return 0
	}
	maxAge, sMaxAge := -1, -1
	for _, d := range strings.Split(h.Get("Cache-Control"), ",") {
		name, val, _ := strings.Cut(strings.TrimSpace(strings.ToLower(d)), "=")
		switch name {
		case "no-store", "private", "no-cache":
			return 0
		case "max-age":
			maxAge, _ = strconv.Atoi(val)
		case "s-maxage":
			sMaxAge, _ = strconv.Atoi(val)
		}
	}
	if sMaxAge >= 0 {
		maxAge = sMaxAge
	}
	if maxAge >= 0 {
		age, _ := strconv.Atoi(h.Get("Age"))
		ttl = min(ttl, time.Duration(maxAge-age)*time.Second)
	}
	return ttl
}

// get returns a live entry for key, or nil and the generation to store a fetch under.
func (c *Cache) get(key string) (*entry, uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil, c.gen
	}
	e := el.Value.(*entry)
	if !c.now().Before(e.expires) {
		c.remove(el)
		return nil, c.gen
	}
	c.lru.MoveToFront(el)
	e.hits++
	c.hits++
	return e, c.gen
}

func (c *Cache) put(gen uint64, e *entry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return
	}
	if el, ok := c.items[e.key]; ok {
		c.remove(el)
	}
	c.items[e.key] = c.lru.PushFront(e)
	c.size += int64(len(e.body))
	for c.size > c.maxBytes && c.lru.Len() > 0 {
		c.remove(c.lru.Back())
	}
}

func (c *Cache) remove(el *list.Element) {
	e := c.lru.Remove(el).(*entry)
	delete(c.items, e.key)
	c.size -= int64(len(e.body))
}

// Purge drops every entry and returns how many there were.
func (c *Cache) Purge() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.lru.Len()
	c.gen++
	c.lru.Init()
	c.items = map[string]*list.Element{}
	c.size = 0
	return n
}

// PurgePath drops the entries for one path (any query, any encoding) and
// returns how many there were.
func (c *Cache) PurgePath(path string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for key, el := range c.items {
		_, uri, _ := strings.Cut(key, " ")
		if uri == path || strings.HasPrefix(uri, path+"?") {
			c.remove(el)
			n++
		}
	}
	if n > 0 {
		c.gen++ // a fetch of it in flight isn't stored either
	}
	return n
}

// CacheEntry is one cached URL (its gzip and identity copies together).
type CacheEntry struct {
	Path      string    `json:"path"`
	Status    int       `json:"status"`
	Type      string    `json:"type"`
	Size      int64     `json:"size"`
	Encodings []string  `json:"encodings"`
	Hits      int64     `json:"hits"`
	Stored    time.Time `json:"stored"`
	Expires   time.Time `json:"expires"`
}

// CacheStats describes the cache's contents.
type CacheStats struct {
	Entries  []CacheEntry `json:"entries"`
	Bytes    int64        `json:"bytes"`
	MaxBytes int64        `json:"max_bytes"`
	TTL      string       `json:"ttl"`
	Hits     int64        `json:"hits"`
	Misses   int64        `json:"misses"`
}

// Stats lists the live entries, by path.
func (c *Cache) Stats() CacheStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	byPath := map[string]*CacheEntry{}
	for _, el := range c.items {
		e := el.Value.(*entry)
		if !now.Before(e.expires) {
			continue
		}
		enc, uri, _ := strings.Cut(e.key, " ")
		ce := byPath[uri]
		if ce == nil {
			ce = &CacheEntry{Path: uri, Status: e.status, Stored: e.stored, Expires: e.expires,
				Type: e.header.Get("Content-Type")}
			byPath[uri] = ce
		}
		ce.Size += int64(len(e.body))
		ce.Hits += e.hits
		ce.Encodings = append(ce.Encodings, enc)
		if e.stored.Before(ce.Stored) {
			ce.Stored = e.stored
		}
		if e.expires.After(ce.Expires) {
			ce.Expires = e.expires
		}
	}
	st := CacheStats{Entries: []CacheEntry{}, Bytes: c.size, MaxBytes: c.maxBytes,
		TTL: c.ttl.String(), Hits: c.hits, Misses: c.misses}
	for _, ce := range byPath {
		sort.Strings(ce.Encodings)
		st.Entries = append(st.Entries, *ce)
	}
	sort.Slice(st.Entries, func(i, j int) bool { return st.Entries[i].Path < st.Entries[j].Path })
	return st
}

// acceptsGzip reports whether gzip is listed in Accept-Encoding with q > 0.
func acceptsGzip(ae string) bool {
	for _, part := range strings.Split(ae, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		for _, p := range strings.Split(params, ";") {
			if k, v, ok := strings.Cut(strings.TrimSpace(p), "="); ok && strings.EqualFold(k, "q") {
				q, err := strconv.ParseFloat(v, 64)
				return err == nil && q > 0
			}
		}
		return true
	}
	return false
}

// recorder passes the response through and keeps a copy of the body up to limit.
type recorder struct {
	http.ResponseWriter
	status   int
	wrote    bool
	buf      bytes.Buffer
	limit    int64
	overflow bool
}

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(p []byte) (int, error) {
	r.wrote = true
	if !r.overflow {
		if int64(r.buf.Len()+len(p)) > r.limit {
			r.overflow = true
			r.buf = bytes.Buffer{}
		} else {
			r.buf.Write(p)
		}
	}
	return r.ResponseWriter.Write(p)
}

// Flush keeps streaming working through the recorder.
func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// headWriter drops the body when a HEAD was upgraded to GET to fill the cache.
type headWriter struct{ http.ResponseWriter }

func (headWriter) Write(p []byte) (int, error) { return len(p), nil }
