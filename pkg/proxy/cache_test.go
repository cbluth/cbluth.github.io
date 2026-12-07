package proxy

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCache(t *testing.T) {
	var hits atomic.Int32
	var gotAE atomic.Value
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotAE.Store(r.Header.Get("Accept-Encoding"))
		switch r.URL.Path {
		case "/nostore":
			w.Header().Set("Cache-Control", "no-store")
		case "/short":
			w.Header().Set("Cache-Control", "max-age=10")
		case "/cookie":
			w.Header().Set("Set-Cookie", "a=b")
		case "/big":
			w.Write([]byte(strings.Repeat("x", 200)))
			return
		case "/err":
			w.WriteHeader(500)
		default:
			w.Header().Set("Cache-Control", "max-age=600")
			w.Header().Set("ETag", `"v1"`)
		}
		w.Write([]byte("page " + r.URL.RequestURI()))
	})

	now := time.Unix(1_800_000_000, 0)
	c := NewCache(upstream, time.Minute, 1000) // entries up to 125 bytes
	c.now = func() time.Time { return now }

	do := func(method, target string, hdr ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, nil)
		for i := 0; i+1 < len(hdr); i += 2 {
			r.Header.Set(hdr[i], hdr[i+1])
		}
		rec := httptest.NewRecorder()
		c.ServeHTTP(rec, r)
		return rec
	}
	expect := func(t *testing.T, rec *httptest.ResponseRecorder, status int, cache string, upstreamHits int32) {
		t.Helper()
		if rec.Code != status || rec.Header().Get(CacheHeader) != cache || hits.Load() != upstreamHits {
			t.Fatalf("got %d %s=%q upstream hits %d; want %d %q %d",
				rec.Code, CacheHeader, rec.Header().Get(CacheHeader), hits.Load(), status, cache, upstreamHits)
		}
	}

	t.Run("miss then hit", func(t *testing.T) {
		expect(t, do("GET", "/a"), 200, "MISS", 1)
		rec := do("GET", "/a")
		expect(t, rec, 200, "HIT", 1)
		if rec.Body.String() != "page /a" || rec.Header().Get("ETag") != `"v1"` {
			t.Fatalf("hit = %q %v", rec.Body, rec.Header())
		}
		expect(t, do("GET", "/a?x=1"), 200, "MISS", 2) // query is part of the key
	})

	t.Run("head served from cache, without body", func(t *testing.T) {
		rec := do("HEAD", "/a")
		expect(t, rec, 200, "HIT", 2)
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD body = %q", rec.Body)
		}
	})

	t.Run("if-none-match on hit", func(t *testing.T) {
		expect(t, do("GET", "/a", "If-None-Match", `"v1"`), 304, "HIT", 2)
	})

	t.Run("gzip and identity are separate", func(t *testing.T) {
		expect(t, do("GET", "/a", "Accept-Encoding", "br, gzip;q=0.5"), 200, "MISS", 3)
		if gotAE.Load() != "gzip" {
			t.Fatalf("upstream Accept-Encoding = %q, want gzip", gotAE.Load())
		}
		expect(t, do("GET", "/a", "Accept-Encoding", "gzip"), 200, "HIT", 3)
		expect(t, do("GET", "/a", "Accept-Encoding", "gzip;q=0"), 200, "HIT", 3) // identity variant
	})

	t.Run("ttl capped by max-age and config", func(t *testing.T) {
		expect(t, do("GET", "/short"), 200, "MISS", 4)
		now = now.Add(11 * time.Second)
		expect(t, do("GET", "/short"), 200, "MISS", 5)
		now = now.Add(time.Minute) // past the 1m cap even though max-age=600
		expect(t, do("GET", "/a"), 200, "MISS", 6)
	})

	t.Run("not cached", func(t *testing.T) {
		for _, p := range []string{"/nostore", "/cookie", "/big", "/err"} {
			before := hits.Load()
			do("GET", p)
			if rec := do("GET", p); rec.Header().Get(CacheHeader) != "MISS" || hits.Load() != before+2 {
				t.Fatalf("%s was cached", p)
			}
		}
		if rec := do("POST", "/a"); rec.Header().Get(CacheHeader) != "" {
			t.Fatal("POST went through the cache")
		}
	})

	t.Run("purge", func(t *testing.T) {
		do("GET", "/p")
		if n := c.Purge(); n == 0 {
			t.Fatal("purged nothing")
		}
		before := hits.Load()
		expect(t, do("GET", "/p"), 200, "MISS", before+1)
	})

	t.Run("lru eviction", func(t *testing.T) {
		c.Purge()
		for i := range 200 { // ~10 bytes each, 1000 total
			do("GET", "/e"+strings.Repeat("x", i%10)+string(rune('a'+i/10)))
		}
		c.mu.Lock()
		size := c.size
		c.mu.Unlock()
		if size > 1000 {
			t.Fatalf("size %d over limit", size)
		}
	})
}

func TestCacheStatsAndPurgePath(t *testing.T) {
	upstream := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("page"))
	})
	c := NewCache(upstream, time.Minute, 1<<20)
	get := func(target, ae string) {
		r := httptest.NewRequest("GET", target, nil)
		if ae != "" {
			r.Header.Set("Accept-Encoding", ae)
		}
		c.ServeHTTP(httptest.NewRecorder(), r)
	}
	get("/a", "")
	get("/a", "gzip")
	get("/a", "gzip")
	get("/a?x=1", "")
	get("/b", "")

	st := c.Stats()
	if len(st.Entries) != 3 || st.Hits != 1 || st.Misses != 4 || st.Bytes != 16 {
		t.Fatalf("stats: %+v", st)
	}
	a := st.Entries[0]
	if a.Path != "/a" || a.Size != 8 || a.Hits != 1 || strings.Join(a.Encodings, ",") != "gzip,identity" ||
		a.Type != "text/html" || a.Status != 200 {
		t.Fatalf("entry: %+v", a)
	}
	if n := c.PurgePath("/a"); n != 3 {
		t.Fatalf("purged %d, want 3 (/a twice, /a?x=1)", n)
	}
	if st := c.Stats(); len(st.Entries) != 1 || st.Entries[0].Path != "/b" || st.Bytes != 4 {
		t.Fatalf("after purge: %+v", st)
	}
}

func TestCacheSetLimits(t *testing.T) {
	var hits atomic.Int32
	c := NewCache(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=600")
		w.Write([]byte("page"))
	}), 0, 0)
	get := func() string {
		rec := httptest.NewRecorder()
		c.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		return rec.Header().Get(CacheHeader)
	}
	if get(); get() != "" || hits.Load() != 2 {
		t.Fatalf("off: %d upstream hits", hits.Load())
	}
	c.SetLimits(time.Minute, 1000)
	if get(); get() != "HIT" {
		t.Fatal("on: no hit")
	}
	c.SetLimits(0, 1000)
	if get() != "" || c.Stats().Bytes != 0 {
		t.Fatal("off again: still cached")
	}
}
