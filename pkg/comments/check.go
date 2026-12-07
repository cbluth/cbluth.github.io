package comments

// The optional check on posting a comment: proof of work. The server hands out a challenge,
// signed, for one post, good for ChallengeTTL; the browser finds a nonce such that
// sha256(challenge + ":" + nonce) starts with Bits zero bits, and sends both with the comment.
// Nothing is kept per visitor except the challenges already used, until they'd expire anyway.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"math/bits"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ChallengeTTL is how long a challenge can be used.
const ChallengeTTL = 10 * time.Minute

// Work bounds: 8 bits is instant, 24 takes a phone a minute or more.
const (
	MinBits = 8
	MaxBits = 24
)

var (
	ErrCheck   = errors.New("the check failed: try again")
	ErrExpired = errors.New("the check expired: try again")
)

// Checker hands out and checks challenges, with a secret of its own (a restart makes the
// open challenges fail, and their visitors get new ones).
type Checker struct {
	secret []byte
	mu     sync.Mutex
	used   map[string]time.Time // challenge -> when it expires
}

func NewChecker() *Checker {
	s := make([]byte, 32)
	rand.Read(s)
	return &Checker{secret: s, used: map[string]time.Time{}}
}

var b64 = base64.RawURLEncoding

// Challenge is a new challenge for slug at difficulty bits: "PAYLOAD.MAC", URL-safe.
func (c *Checker) Challenge(slug string, bits int, now time.Time) string {
	p := make([]byte, 8+12+1, 8+12+1+len(slug))
	binary.BigEndian.PutUint64(p, uint64(now.Add(ChallengeTTL).Unix()))
	rand.Read(p[8:20])
	p[20] = byte(bits)
	p = append(p, slug...)
	payload := b64.EncodeToString(p)
	return payload + "." + b64.EncodeToString(c.mac(payload))
}

func (c *Checker) mac(payload string) []byte {
	m := hmac.New(sha256.New, c.secret)
	m.Write([]byte(payload))
	return m.Sum(nil)[:16]
}

// Verify checks a solved challenge for slug, and uses it up.
func (c *Checker) Verify(challenge, nonce, slug string, now time.Time) error {
	payload, sum, ok := strings.Cut(challenge, ".")
	mac, err := b64.DecodeString(sum)
	if !ok || err != nil || !hmac.Equal(mac, c.mac(payload)) {
		return ErrCheck
	}
	p, err := b64.DecodeString(payload)
	if err != nil || len(p) < 21 || string(p[21:]) != slug {
		return ErrCheck
	}
	expires := time.Unix(int64(binary.BigEndian.Uint64(p)), 0)
	if !now.Before(expires) {
		return ErrExpired
	}
	if len(nonce) == 0 || len(nonce) > 20 {
		return ErrCheck
	}
	if _, err := strconv.ParseUint(nonce, 10, 64); err != nil {
		return ErrCheck
	}
	if ZeroBits(sha256.Sum256([]byte(challenge+":"+nonce))) < int(p[20]) {
		return ErrCheck
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, exp := range c.used {
		if !now.Before(exp) {
			delete(c.used, k)
		}
	}
	if _, dup := c.used[challenge]; dup {
		return ErrCheck
	}
	c.used[challenge] = expires
	return nil
}

// ZeroBits is how many zero bits h starts with.
func ZeroBits(h [32]byte) int {
	n := 0
	for _, b := range h {
		if b != 0 {
			return n + bits.LeadingZeros8(b)
		}
		n += 8
	}
	return n
}

// Answer reports whether a visitor's answer matches the admin's, ignoring case and spacing.
func Answer(given, want string) bool {
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	return want != "" && norm(given) == norm(want)
}
