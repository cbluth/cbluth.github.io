// Package auth signs and verifies /api/ requests with Ed25519.
//
// The signature covers:
//
//	cobin-api-v1 \n METHOD \n scheme://host \n /path?query \n content-type \n timestamp \n nonce \n hex(sha256(body))
//
// scheme://host is lowercased without the scheme's default port; content-type is the
// header as sent, or empty. The server takes the scheme from its own connection
// (https only with TLS); forwarded headers are not trusted. Sent as X-Api-Timestamp (unix seconds), X-Api-Nonce and
// X-Api-Signature (base64).
package auth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// Scheme names the signature format (also sent in WWW-Authenticate).
	Scheme = "cobin-api-v1"

	HeaderTimestamp = "X-Api-Timestamp"
	HeaderNonce     = "X-Api-Nonce"
	HeaderSignature = "X-Api-Signature"

	// MaxBody is the largest request body that will be read and verified.
	MaxBody = 1 << 20
)

var (
	ErrMissing   = errors.New("missing signature headers")
	ErrTimestamp = errors.New("timestamp outside allowed window")
	ErrSignature = errors.New("invalid signature")
	ErrReplay    = errors.New("nonce already used")
	ErrTooLarge  = errors.New("request body too large")
)

// Message is the exact byte string that gets signed.
func Message(method, origin, uri, contentType, timestamp, nonce string, body []byte) []byte {
	sum := sha256.Sum256(body)
	return []byte(strings.Join([]string{
		Scheme, method, origin, uri, contentType, timestamp, nonce, hex.EncodeToString(sum[:]),
	}, "\n"))
}

// Origin renders scheme://host lowercased without the default port,
// so "HTTPS", "Cobin.io:443" gives "https://cobin.io".
func Origin(scheme, host string) string {
	scheme, host = strings.ToLower(scheme), strings.ToLower(host)
	switch scheme {
	case "https":
		host = strings.TrimSuffix(host, ":443")
	case "http":
		host = strings.TrimSuffix(host, ":80")
	}
	return scheme + "://" + host
}

// clientOrigin is where req is being sent.
func clientOrigin(req *http.Request) string {
	scheme, host := req.URL.Scheme, req.Host
	if scheme == "" {
		scheme = "http"
		if req.TLS != nil {
			scheme = "https"
		}
	}
	if host == "" {
		host = req.URL.Host
	}
	return Origin(scheme, host)
}

// RequestOrigin is where the server received r; the scheme is https only over TLS.
func RequestOrigin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return Origin(scheme, r.Host)
}

// Sign adds signature headers to req for body (which must be req's body).
// Set Content-Type on req before signing.
func Sign(req *http.Request, body []byte, key ed25519.PrivateKey, now time.Time) error {
	n := make([]byte, 16)
	if _, err := rand.Read(n); err != nil {
		return err
	}
	ts := strconv.FormatInt(now.Unix(), 10)
	nonce := hex.EncodeToString(n)
	sig := ed25519.Sign(key, Message(req.Method, clientOrigin(req), req.URL.RequestURI(), req.Header.Get("Content-Type"), ts, nonce, body))
	req.Header.Set(HeaderTimestamp, ts)
	req.Header.Set(HeaderNonce, nonce)
	req.Header.Set(HeaderSignature, base64.StdEncoding.EncodeToString(sig))
	return nil
}

// Verifier checks signed requests against a fixed set of public keys.
type Verifier struct {
	keys    func() []ed25519.PublicKey
	maxSkew time.Duration
	now     func() time.Time

	mu   sync.Mutex
	seen map[string]time.Time // nonce → when it can be forgotten
}

func NewVerifier(keys []ed25519.PublicKey, maxSkew time.Duration) *Verifier {
	return NewVerifierFunc(func() []ed25519.PublicKey { return keys }, maxSkew)
}

// NewVerifierFunc checks against whatever keys returns at the time (keys that come and go).
func NewVerifierFunc(keys func() []ed25519.PublicKey, maxSkew time.Duration) *Verifier {
	return &Verifier{keys: keys, maxSkew: maxSkew, now: time.Now, seen: map[string]time.Time{}}
}

// Verify checks r's signature and returns the key that signed it.
// It reads the body (up to MaxBody) and replaces r.Body so handlers can read it again.
func (v *Verifier) Verify(r *http.Request) (ed25519.PublicKey, error) {
	return v.VerifyLimit(r, MaxBody)
}

// VerifyLimit is Verify with a body limit other than MaxBody (e.g. for uploads).
func (v *Verifier) VerifyLimit(r *http.Request, maxBody int64) (ed25519.PublicKey, error) {
	ts, nonce, sig64 := r.Header.Get(HeaderTimestamp), r.Header.Get(HeaderNonce), r.Header.Get(HeaderSignature)
	if ts == "" || nonce == "" || sig64 == "" {
		return nil, ErrMissing
	}
	if len(nonce) > 64 {
		return nil, ErrSignature
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return nil, ErrTimestamp
	}
	now := v.now()
	if d := now.Sub(time.Unix(unix, 0)); d > v.maxSkew || d < -v.maxSkew {
		return nil, ErrTimestamp
	}
	sig, err := base64.StdEncoding.DecodeString(sig64)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, ErrSignature
	}

	var body []byte
	if r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxBody+1))
		r.Body.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(body)) > maxBody {
			return nil, ErrTooLarge
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	msg := Message(r.Method, RequestOrigin(r), r.URL.RequestURI(), r.Header.Get("Content-Type"), ts, nonce, body)
	var signer ed25519.PublicKey
	for _, k := range v.keys() {
		if ed25519.Verify(k, msg, sig) {
			signer = k
			break
		}
	}
	if signer == nil {
		return nil, ErrSignature
	}

	// Only valid signatures reach the nonce cache, so it can't be flooded.
	v.mu.Lock()
	defer v.mu.Unlock()
	for n, exp := range v.seen {
		if now.After(exp) {
			delete(v.seen, n)
		}
	}
	if _, dup := v.seen[nonce]; dup {
		return nil, ErrReplay
	}
	v.seen[nonce] = time.Unix(unix, 0).Add(v.maxSkew)
	return signer, nil
}

// ParsePublicKey accepts a raw Ed25519 public key in base64 (44 chars),
// optionally followed by a label: "kq3v...Q= laptop".
func ParsePublicKey(s string) (ed25519.PublicKey, error) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return nil, errors.New("empty public key")
	}
	raw, err := base64.StdEncoding.DecodeString(f[0])
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("public key %q: want base64 of a 32-byte Ed25519 key", f[0])
	}
	return ed25519.PublicKey(raw), nil
}

// FormatPublicKey renders key as base64.
func FormatPublicKey(key ed25519.PublicKey) string {
	return base64.StdEncoding.EncodeToString(key)
}
