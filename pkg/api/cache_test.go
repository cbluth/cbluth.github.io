package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/proxy"
)

func TestCacheAPI(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	cache := proxy.NewCache(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=600")
		w.Write([]byte("page"))
	}), time.Minute, 1<<20)
	for _, p := range []string{"/a", "/b"} {
		cache.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", p, nil))
	}
	h := New(Config{Verifier: auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute),
		Cache: cache, PurgeCache: cache.Purge})
	do := func(method, target string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cobin.io"+target, nil)
		auth.Sign(r, nil, key, time.Now())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	var st struct {
		Enabled bool
		Entries []proxy.CacheEntry
	}
	rec := do("GET", "/api/cache")
	json.Unmarshal(rec.Body.Bytes(), &st)
	if rec.Code != 200 || !st.Enabled || len(st.Entries) != 2 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if rec := do("POST", "/api/cache/purge?path=a"); rec.Code != 400 {
		t.Fatalf("relative path: %d", rec.Code)
	}
	if rec := do("POST", "/api/cache/purge?path=/a"); rec.Code != 200 || rec.Body.String() != "{\"purged\":1}\n" {
		t.Fatalf("purge /a: %d %s", rec.Code, rec.Body)
	}
	if n := len(cache.Stats().Entries); n != 1 {
		t.Fatalf("%d entries left", n)
	}
}
