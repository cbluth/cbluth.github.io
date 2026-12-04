package api

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/comments"
	"cobin.io/pkg/overlay"
	"cobin.io/pkg/settings"
)

func TestSettingsLive(t *testing.T) {
	live, _ := settings.Open("", settings.Settings{Comments: true, CommentCheck: "off", CommentWorkBits: 18, Analytics: true, AnalyticsKeepDays: 90,
		UploadMaxMB: 25, CacheSeconds: 60, CacheMaxMB: 64, LoginHours: 12})
	cs, _ := comments.Open("")
	files, _ := overlay.Open("")
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	h := New(Config{Settings: live, Comments: cs, Overlay: files,
		Verifier: auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute)})
	signed := func(method, path, body string) int {
		r := httptest.NewRequest(method, "https://cobin.io"+path, strings.NewReader(body))
		auth.Sign(r, []byte(body), key, time.Now())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec.Code
	}
	comments := func() int {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "https://cobin.io/api/blog/x/comments", nil))
		return rec.Code
	}

	if c := comments(); c != 200 {
		t.Fatalf("comments on: %d", c)
	}
	if c := signed("PATCH", "/api/settings", `{"comments": false, "upload_max_mb": 1}`); c != 200 {
		t.Fatalf("patch: %d", c)
	}
	if c := comments(); c != 404 {
		t.Fatalf("comments off: %d", c)
	}
	if c := signed("PATCH", "/api/settings", `{"login_hours": 0}`); c != 400 {
		t.Fatalf("bad value: %d", c)
	}
	big := string(bytes.Repeat([]byte("x"), 1<<20+1))
	if c := signed("PUT", "/api/files/big.txt", big); c != 413 {
		t.Fatalf("upload over 1 MB: %d", c)
	}
	if c := signed("PATCH", "/api/settings", `{"comments": null}`); c != 200 || comments() != 200 {
		t.Fatalf("reset: %d", c)
	}
}
