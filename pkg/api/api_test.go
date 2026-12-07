package api

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/auth"
)

func TestHealthCORS(t *testing.T) {
	h := New(Config{Version: "test"})
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/api/health", nil)
	r.Header.Set("Origin", "https://cbluth.github.io")
	h.ServeHTTP(rec, r)
	if rec.Code != 200 || rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/whoami", nil))
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS on a signed route")
	}
}

func TestAPI(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	serverPub, serverKey, _ := ed25519.GenerateKey(rand.Reader)
	purged := 0
	h := New(Config{Version: "test", Verifier: auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute),
		ServerKey: serverKey, PurgeCache: func() int { purged++; return 3 }})

	sign := func(method, path, body string) func(*testing.T) *http.Request {
		return func(t *testing.T) *http.Request {
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			if err := auth.Sign(r, []byte(body), priv, time.Now()); err != nil {
				t.Fatal(err)
			}
			return r
		}
	}
	plain := func(method, path string) func(*testing.T) *http.Request {
		return func(*testing.T) *http.Request { return httptest.NewRequest(method, path, nil) }
	}

	tests := []struct {
		name string
		req  func(*testing.T) *http.Request
		want int
	}{
		{"health is public", plain("GET", "/api/health"), 200},
		{"unknown route", plain("GET", "/api/nope"), 404},
		{"wrong method", plain("POST", "/api/health"), 405},
		{"whoami unsigned", plain("GET", "/api/whoami"), 401},
		{"whoami signed", sign("POST", "/api/whoami?x=1", `{"a":1}`), 200},
		{"purge unsigned", plain("POST", "/api/cache/purge"), 401},
		{"purge wrong method", plain("GET", "/api/cache/purge"), 405},
		{"purge signed", sign("POST", "/api/cache/purge", ""), 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := tt.req(t)
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.want, rec.Body)
			}
			// every response, errors included, is signed by the server key for this request
			resp := rec.Result()
			got, err := auth.VerifyResponse(resp, rec.Body.Bytes(), auth.RequestOrigin(req), req.Header.Get(auth.HeaderNonce))
			if err != nil || !got.Equal(serverPub) {
				t.Fatalf("response signature: %v", err)
			}
			if _, err := auth.VerifyResponse(resp, rec.Body.Bytes(), auth.RequestOrigin(req), "other-nonce"); err == nil {
				t.Fatal("response verified for another nonce")
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
			}
			if tt.name == "whoami signed" {
				if body["key"] != auth.FormatPublicKey(pub) || body["path"] != "/api/whoami?x=1" || body["bytes"] != float64(7) {
					t.Fatalf("body = %v", body)
				}
			}
		})
	}

	if purged != 1 {
		t.Fatalf("PurgeCache called %d times, want 1", purged)
	}

	t.Run("no verifier configured", func(t *testing.T) {
		rec := httptest.NewRecorder()
		New(Config{}).ServeHTTP(rec, httptest.NewRequest("GET", "/api/whoami", nil))
		if rec.Code != 503 {
			t.Fatalf("status = %d, want 503", rec.Code)
		}
	})
}
