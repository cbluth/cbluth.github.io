package auth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func key(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func signed(t *testing.T, priv ed25519.PrivateKey, method, target, body string, at time.Time) *http.Request {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if err := Sign(r, []byte(body), priv, at); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestVerify(t *testing.T) {
	pub, priv := key(t)
	_, other := key(t)
	now := time.Unix(1_800_000_000, 0)
	newV := func() *Verifier {
		v := NewVerifier([]ed25519.PublicKey{pub}, 5*time.Minute)
		v.now = func() time.Time { return now }
		return v
	}

	t.Run("valid, body still readable", func(t *testing.T) {
		r := signed(t, priv, "POST", "/api/x?a=1", `{"hi":1}`, now)
		got, err := newV().Verify(r)
		if err != nil || !got.Equal(pub) {
			t.Fatalf("got %v, %v", got, err)
		}
		if b, _ := io.ReadAll(r.Body); string(b) != `{"hi":1}` {
			t.Fatalf("body = %q", b)
		}
	})

	t.Run("replay rejected", func(t *testing.T) {
		v := newV()
		r := signed(t, priv, "GET", "/api/x", "", now)
		h := r.Header.Clone()
		if _, err := v.Verify(r); err != nil {
			t.Fatal(err)
		}
		again := httptest.NewRequest("GET", "/api/x", nil)
		again.Header = h
		if _, err := v.Verify(again); !errors.Is(err, ErrReplay) {
			t.Fatalf("err = %v, want ErrReplay", err)
		}
	})

	cases := []struct {
		name   string
		mutate func(r *http.Request)
		want   error
	}{
		{"missing headers", func(r *http.Request) { r.Header.Del(HeaderSignature) }, ErrMissing},
		{"tampered body", func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader("evil")) }, ErrSignature},
		{"tampered path", func(r *http.Request) { r.URL.Path = "/api/y" }, ErrSignature},
		{"tampered method", func(r *http.Request) { r.Method = "DELETE" }, ErrSignature},
		{"other host", func(r *http.Request) { r.Host = "evil.example" }, ErrSignature},
		{"tampered content type", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, ErrSignature},
		{"bad base64", func(r *http.Request) { r.Header.Set(HeaderSignature, "!!") }, ErrSignature},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := signed(t, priv, "POST", "/api/x", "body", now)
			c.mutate(r)
			if _, err := newV().Verify(r); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}

	t.Run("host case and default port ignored", func(t *testing.T) {
		r := signed(t, priv, "GET", "https://Cobin.io:443/api/x", "", now)
		r.Host = "cobin.io"
		if _, err := newV().Verify(r); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("signed https, arrived without TLS", func(t *testing.T) {
		r := signed(t, priv, "GET", "https://cobin.io/api/x", "", now)
		r.TLS = nil
		r.Header.Set("X-Forwarded-Proto", "https") // not trusted
		if _, err := newV().Verify(r); !errors.Is(err, ErrSignature) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("wrong key", func(t *testing.T) {
		r := signed(t, other, "GET", "/api/x", "", now)
		if _, err := newV().Verify(r); !errors.Is(err, ErrSignature) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("too old and too new", func(t *testing.T) {
		for _, at := range []time.Time{now.Add(-6 * time.Minute), now.Add(6 * time.Minute)} {
			r := signed(t, priv, "GET", "/api/x", "", at)
			if _, err := newV().Verify(r); !errors.Is(err, ErrTimestamp) {
				t.Fatalf("at %v: err = %v", at, err)
			}
		}
	})

	t.Run("body too large", func(t *testing.T) {
		big := strings.Repeat("x", MaxBody+1)
		r := signed(t, priv, "POST", "/api/x", big, now)
		if _, err := newV().Verify(r); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestParsePublicKey(t *testing.T) {
	pub, _ := key(t)
	line := FormatPublicKey(pub)
	if len(line) != 44 {
		t.Fatalf("FormatPublicKey = %q", line)
	}
	for _, s := range []string{line, line + " laptop", "  " + line + "\t"} {
		got, err := ParsePublicKey(s)
		if err != nil || !bytes.Equal(got, pub) {
			t.Fatalf("%q: got %v, %v", s, got, err)
		}
	}
	for _, bad := range []string{"", "nope", "c2hvcnQ=", "ssh-ed25519 " + line} {
		if _, err := ParsePublicKey(bad); err == nil {
			t.Fatalf("%q: want error", bad)
		}
	}
}
