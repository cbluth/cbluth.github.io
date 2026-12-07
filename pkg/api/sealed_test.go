package api

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/session"
)

func TestSealed(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	_, serverKey, _ := ed25519.GenerateKey(rand.Reader)
	purged := 0
	h := New(Config{
		Verifier:   auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute),
		ServerKey:  serverKey,
		Sessions:   session.NewStore(time.Minute, 100, 10),
		PurgeCache: func() int { purged++; return 0 },
	})

	// handshake
	cpriv, _ := session.NewKey()
	body, _ := json.Marshal(map[string]string{"client_pub": base64.StdEncoding.EncodeToString(cpriv.PublicKey().Bytes())})
	hs := httptest.NewRequest("POST", "https://cobin.io/api/session", bytes.NewReader(body))
	hs.Header.Set("Content-Type", "application/json")
	auth.Sign(hs, body, priv, time.Now())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, hs)
	if rec.Code != 200 {
		t.Fatalf("handshake: %d %s", rec.Code, rec.Body)
	}
	if _, err := auth.VerifyResponse(rec.Result(), rec.Body.Bytes(), "https://cobin.io", hs.Header.Get(auth.HeaderNonce)); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Session   string `json:"session"`
		ServerPub []byte `json:"server_pub"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	spub := reply.ServerPub
	c, err := session.Finish(cpriv, session.Transcript{Origin: "https://cobin.io", Nonce: hs.Header.Get(auth.HeaderNonce),
		ClientID: pub, ClientPub: cpriv.PublicKey().Bytes(), ServerPub: spub, ID: reply.Session})
	if err != nil {
		t.Fatal(err)
	}

	send := func(id string, in session.Request) (*httptest.ResponseRecorder, uint64, []byte) {
		pt, _ := json.Marshal(in)
		ctr, msg := c.Seal(pt)
		r := httptest.NewRequest("POST", "https://cobin.io/api/sealed", bytes.NewReader(msg))
		r.Header.Set(session.HeaderID, id)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec, ctr, msg
	}
	open := func(rec *httptest.ResponseRecorder, ctr uint64) session.Response {
		t.Helper()
		if rec.Code != 200 {
			t.Fatalf("sealed: %d %s", rec.Code, rec.Body)
		}
		pt, err := c.Open(ctr, rec.Body.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		var out session.Response
		json.Unmarshal(pt, &out)
		return out
	}

	t.Run("whoami acts as the session's client", func(t *testing.T) {
		rec, ctr, _ := send(reply.Session, session.Request{Method: "POST", URI: "/api/whoami?x=1", Body: []byte("secret")})
		if bytes.Contains(rec.Body.Bytes(), []byte("whoami")) {
			t.Fatal("plaintext visible")
		}
		out := open(rec, ctr)
		var who map[string]any
		json.Unmarshal(out.Body, &who)
		if out.Status != 200 || who["key"] != auth.FormatPublicKey(pub) || who["path"] != "/api/whoami?x=1" || who["bytes"] != float64(6) {
			t.Fatalf("got %d %s", out.Status, out.Body)
		}
	})

	t.Run("purge through a session", func(t *testing.T) {
		rec, ctr, _ := send(reply.Session, session.Request{Method: "POST", URI: "/api/cache/purge"})
		if out := open(rec, ctr); out.Status != 200 || purged != 1 {
			t.Fatalf("got %d, purged %d", out.Status, purged)
		}
	})

	t.Run("inner errors are sealed too", func(t *testing.T) {
		rec, ctr, _ := send(reply.Session, session.Request{Method: "GET", URI: "/api/nope"})
		if out := open(rec, ctr); out.Status != 404 {
			t.Fatalf("got %d", out.Status)
		}
	})

	t.Run("replay rejected", func(t *testing.T) {
		_, _, msg := send(reply.Session, session.Request{Method: "GET", URI: "/api/health"})
		r := httptest.NewRequest("POST", "https://cobin.io/api/sealed", bytes.NewReader(msg))
		r.Header.Set(session.HeaderID, reply.Session)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != 400 {
			t.Fatalf("got %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("unknown session", func(t *testing.T) {
		rec, _, _ := send("nope", session.Request{Method: "GET", URI: "/api/health"})
		if rec.Code != 401 {
			t.Fatalf("got %d", rec.Code)
		}
	})

	t.Run("no nesting, and the session ends", func(t *testing.T) {
		rec, _, _ := send(reply.Session, session.Request{Method: "POST", URI: "/api/session"})
		if rec.Code != 400 {
			t.Fatalf("got %d", rec.Code)
		}
		rec, _, _ = send(reply.Session, session.Request{Method: "GET", URI: "/api/health"})
		if rec.Code != 401 {
			t.Fatalf("session still alive: %d", rec.Code)
		}
	})

	t.Run("handshake needs a signed request", func(t *testing.T) {
		r := httptest.NewRequest("POST", "https://cobin.io/api/session", bytes.NewReader(body))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != 401 {
			t.Fatalf("got %d", rec.Code)
		}
	})
}
