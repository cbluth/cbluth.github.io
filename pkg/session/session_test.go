package session

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"
)

// handshake runs both sides and returns the client and the server store.
func handshake(t *testing.T, st *Store) (*Client, Transcript) {
	t.Helper()
	clientID, _, _ := ed25519.GenerateKey(rand.Reader)
	priv, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	tr := Transcript{Origin: "https://cobin.io", Nonce: "n1", ClientID: clientID, ClientPub: priv.PublicKey().Bytes()}
	id, serverPub, _, err := st.Accept(tr.Origin, tr.Nonce, tr.ClientID, tr.ClientPub)
	if err != nil {
		t.Fatal(err)
	}
	tr.ID, tr.ServerPub = id, serverPub
	c, err := Finish(priv, tr)
	if err != nil {
		t.Fatal(err)
	}
	return c, tr
}

func TestSession(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	st := NewStore(10*time.Minute, 3, 2)
	st.now = func() time.Time { return now }

	c, tr := handshake(t, st)

	t.Run("round trip", func(t *testing.T) {
		ctr, msg := c.Seal([]byte("hello"))
		if bytes.Contains(msg, []byte("hello")) {
			t.Fatal("plaintext visible")
		}
		s, gotCtr, pt, err := st.Open(c.ID, msg)
		if err != nil || string(pt) != "hello" || gotCtr != ctr || !s.ClientKey.Equal(tr.ClientID) {
			t.Fatalf("open: %q %d %v", pt, gotCtr, err)
		}
		resp, err := c.Open(ctr, s.Seal(ctr, []byte("world")))
		if err != nil || string(resp) != "world" {
			t.Fatalf("response: %q %v", resp, err)
		}

		if _, _, _, err := st.Open(c.ID, msg); !errors.Is(err, ErrReplay) {
			t.Fatalf("replay: %v", err)
		}
		if _, err := c.Open(ctr+1, s.Seal(ctr, []byte("x"))); !errors.Is(err, ErrReplay) {
			t.Fatalf("response for another request: %v", err)
		}
	})

	t.Run("tampered", func(t *testing.T) {
		_, msg := c.Seal([]byte("hello"))
		msg[len(msg)-1] ^= 1
		if _, _, _, err := st.Open(c.ID, msg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("wrong direction key", func(t *testing.T) {
		// a request can't be reflected back to the client as a response
		ctr, msg := c.Seal([]byte("hello"))
		if _, err := c.Open(ctr, msg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("used up", func(t *testing.T) {
		// 1 use so far (round trip); MaxUses is 3
		for range 2 {
			_, msg := c.Seal([]byte("again"))
			if _, _, _, err := st.Open(c.ID, msg); err != nil {
				t.Fatal(err)
			}
		}
		_, msg := c.Seal([]byte("one too many"))
		if _, _, _, err := st.Open(c.ID, msg); !errors.Is(err, ErrUnknown) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("expired", func(t *testing.T) {
		c2, _ := handshake(t, st)
		now = now.Add(10 * time.Minute)
		_, msg := c2.Seal([]byte("late"))
		if _, _, _, err := st.Open(c2.ID, msg); !errors.Is(err, ErrUnknown) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("max sessions", func(t *testing.T) {
		a, _ := handshake(t, st)
		now = now.Add(time.Second)
		handshake(t, st)
		handshake(t, st) // evicts a
		_, msg := a.Seal([]byte("x"))
		if _, _, _, err := st.Open(a.ID, msg); !errors.Is(err, ErrUnknown) {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("transcript mismatch gives different keys", func(t *testing.T) {
		st := NewStore(time.Minute, 10, 10)
		clientID, _, _ := ed25519.GenerateKey(rand.Reader)
		priv, _ := NewKey()
		id, serverPub, _, _ := st.Accept("https://cobin.io", "n1", clientID, priv.PublicKey().Bytes())
		c, _ := Finish(priv, Transcript{Origin: "https://evil.example", Nonce: "n1", ClientID: clientID,
			ClientPub: priv.PublicKey().Bytes(), ServerPub: serverPub, ID: id})
		_, msg := c.Seal([]byte("x"))
		if _, _, _, err := st.Open(id, msg); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v", err)
		}
	})
}
