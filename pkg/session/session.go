// Package session encrypts /api/ traffic end to end, past the TLS-terminating proxy,
// with keys that exist only for one session.
//
// Handshake (POST /api/session, an Ed25519-signed request):
//
//	client: random X25519 key c, sends C
//	server: random X25519 key s, replies S and a session id (the reply is signed by
//	        the server's Ed25519 key, which the client trusts)
//	both:   keys = HKDF-SHA256(X25519(c,S) = X25519(s,C), transcript), then drop c / s
//
// The transcript binds origin, request nonce, client Ed25519 key, C, S and the id.
// Each direction has its own ChaCha20-Poly1305 key. Messages are
// counter (8 bytes, big endian) || ciphertext; the counter is the AEAD nonce and must
// increase, so nothing can be replayed; a response reuses its request's counter
// under the other direction's key. Sessions end on expiry, after MaxUses requests,
// or when the server restarts, and their keys are then gone for good.
package session

import (
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
)

const (
	Label      = "cobin-api-v1-session"
	HeaderID   = "X-Api-Session"
	ctrSize    = 8
	MaxMessage = 48 << 20 // largest sealed message accepted (fits a 32 MiB upload, base64 in JSON)
)

var (
	ErrUnknown = errors.New("unknown session") // expired, used up, or the server restarted
	ErrInvalid = errors.New("invalid sealed message")
	ErrReplay  = errors.New("sealed message replayed")
)

// Request and Response are the plaintexts inside sealed messages.
type Request struct {
	Method string      `json:"method"`
	URI    string      `json:"uri"`
	Header http.Header `json:"header,omitempty"`
	Body   []byte      `json:"body,omitempty"`
}

type Response struct {
	Status int         `json:"status"`
	Header http.Header `json:"header,omitempty"`
	Body   []byte      `json:"body,omitempty"`
}

// Transcript is everything the session keys are bound to.
type Transcript struct {
	Origin    string            // scheme://host of the API
	Nonce     string            // X-Api-Nonce of the handshake request
	ClientID  ed25519.PublicKey // key that signed the handshake request
	ClientPub []byte            // client's one-time X25519 key
	ServerPub []byte            // server's one-time X25519 key
	ID        string
}

func (t Transcript) bytes() []byte {
	b64 := base64.StdEncoding.EncodeToString
	return []byte(strings.Join([]string{
		Label, t.Origin, t.Nonce, b64(t.ClientID), b64(t.ClientPub), b64(t.ServerPub), t.ID,
	}, "\n"))
}

// NewKey makes a one-time X25519 key.
func NewKey() (*ecdh.PrivateKey, error) { return ecdh.X25519().GenerateKey(rand.Reader) }

// derive returns the client→server and server→client AEADs.
func derive(priv *ecdh.PrivateKey, peer []byte, t Transcript) (c2s, s2c cipher.AEAD, err error) {
	peerKey, err := ecdh.X25519().NewPublicKey(peer)
	if err != nil {
		return nil, nil, ErrInvalid
	}
	shared, err := priv.ECDH(peerKey) // rejects low-order points
	if err != nil {
		return nil, nil, ErrInvalid
	}
	salt := sha256.Sum256(t.bytes())
	okm, err := hkdf.Key(sha256.New, shared, salt[:], Label+" keys", 2*chacha20poly1305.KeySize)
	if err != nil {
		return nil, nil, err
	}
	if c2s, err = chacha20poly1305.New(okm[:chacha20poly1305.KeySize]); err != nil {
		return nil, nil, err
	}
	s2c, err = chacha20poly1305.New(okm[chacha20poly1305.KeySize:])
	return c2s, s2c, err
}

func seal(aead cipher.AEAD, id string, ctr uint64, plaintext []byte) []byte {
	out := binary.BigEndian.AppendUint64(make([]byte, 0, ctrSize+len(plaintext)+aead.Overhead()), ctr)
	return aead.Seal(out, nonce(aead, ctr), plaintext, []byte(id))
}

func open(aead cipher.AEAD, id string, msg []byte) (uint64, []byte, error) {
	if len(msg) < ctrSize+aead.Overhead() || len(msg) > MaxMessage {
		return 0, nil, ErrInvalid
	}
	ctr := binary.BigEndian.Uint64(msg)
	pt, err := aead.Open(nil, nonce(aead, ctr), msg[ctrSize:], []byte(id))
	if err != nil {
		return 0, nil, ErrInvalid
	}
	return ctr, pt, nil
}

func nonce(aead cipher.AEAD, ctr uint64) []byte {
	n := make([]byte, aead.NonceSize())
	binary.BigEndian.PutUint64(n[len(n)-ctrSize:], ctr)
	return n
}

// Client is one session from the client side. Not safe for concurrent use.
type Client struct {
	ID       string
	c2s, s2c cipher.AEAD
	ctr      uint64
}

// Finish completes the handshake with the server's reply and drops priv's use.
func Finish(priv *ecdh.PrivateKey, t Transcript) (*Client, error) {
	c2s, s2c, err := derive(priv, t.ServerPub, t)
	if err != nil {
		return nil, err
	}
	return &Client{ID: t.ID, c2s: c2s, s2c: s2c}, nil
}

// Seal encrypts a request; Open must be given the counter it returns.
func (c *Client) Seal(plaintext []byte) (ctr uint64, msg []byte) {
	c.ctr++
	return c.ctr, seal(c.c2s, c.ID, c.ctr, plaintext)
}

// Open decrypts the response to the request sent with ctr.
func (c *Client) Open(ctr uint64, msg []byte) ([]byte, error) {
	got, pt, err := open(c.s2c, c.ID, msg)
	if err != nil {
		return nil, err
	}
	if got != ctr {
		return nil, ErrReplay
	}
	return pt, nil
}

// Session is one session on the server.
type Session struct {
	ID        string
	ClientKey ed25519.PublicKey // the signer of the handshake; requests act as this key
	c2s, s2c  cipher.AEAD
	expires   time.Time
	last      uint64
	uses      int
}

// Seal encrypts the response to the request that had counter ctr.
func (s *Session) Seal(ctr uint64, plaintext []byte) []byte { return seal(s.s2c, s.ID, ctr, plaintext) }

// Store holds live sessions in memory only.
type Store struct {
	TTL         time.Duration
	MaxUses     int
	MaxSessions int
	now         func() time.Time

	mu       sync.Mutex
	sessions map[string]*Session
}

func NewStore(ttl time.Duration, maxUses, maxSessions int) *Store {
	return &Store{TTL: ttl, MaxUses: maxUses, MaxSessions: maxSessions, now: time.Now, sessions: map[string]*Session{}}
}

// Accept answers a handshake: it makes the server's one-time key, derives the
// session keys, and returns what the client needs. The private key is not kept.
func (st *Store) Accept(origin, nonce string, clientID ed25519.PublicKey, clientPub []byte) (id string, serverPub []byte, expires time.Time, err error) {
	priv, err := NewKey()
	if err != nil {
		return "", nil, time.Time{}, err
	}
	idb := make([]byte, 16)
	if _, err := rand.Read(idb); err != nil {
		return "", nil, time.Time{}, err
	}
	t := Transcript{Origin: origin, Nonce: nonce, ClientID: clientID, ClientPub: clientPub,
		ServerPub: priv.PublicKey().Bytes(), ID: hex.EncodeToString(idb)}
	c2s, s2c, err := derive(priv, clientPub, t)
	if err != nil {
		return "", nil, time.Time{}, err
	}

	st.mu.Lock()
	defer st.mu.Unlock()
	now := st.now()
	st.sweep(now)
	if len(st.sessions) >= st.MaxSessions { // drop the one closest to expiry
		var oldest *Session
		for _, s := range st.sessions {
			if oldest == nil || s.expires.Before(oldest.expires) {
				oldest = s
			}
		}
		delete(st.sessions, oldest.ID)
	}
	s := &Session{ID: t.ID, ClientKey: clientID, c2s: c2s, s2c: s2c, expires: now.Add(st.TTL)}
	st.sessions[s.ID] = s
	return s.ID, t.ServerPub, s.expires, nil
}

// Open decrypts a sealed request for session id and checks its counter.
func (st *Store) Open(id string, msg []byte) (*Session, uint64, []byte, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.sessions[id]
	if !ok || !st.now().Before(s.expires) || s.uses >= st.MaxUses {
		delete(st.sessions, id)
		return nil, 0, nil, ErrUnknown
	}
	ctr, pt, err := open(s.c2s, s.ID, msg)
	if err != nil {
		return nil, 0, nil, err
	}
	if ctr <= s.last {
		return nil, 0, nil, ErrReplay
	}
	s.last = ctr
	s.uses++
	return s, ctr, pt, nil
}

// Has reports whether session id is live, so a big sealed body is only read for one.
func (st *Store) Has(id string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	s, ok := st.sessions[id]
	return ok && st.now().Before(s.expires)
}

// End forgets session id (its keys are then unrecoverable).
func (st *Store) End(id string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.sessions, id)
}

func (st *Store) sweep(now time.Time) {
	for id, s := range st.sessions {
		if !now.Before(s.expires) {
			delete(st.sessions, id)
		}
	}
}
