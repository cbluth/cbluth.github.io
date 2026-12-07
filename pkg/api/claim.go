package api

// Claim links: the first (or any) browser signs in as admin by opening a one-time link,
// with no terminal step. porch run prints one at start; porch admin-link makes another.
//
//	POST /api/login/claim  {"token": T}  (public)  -> session cookie, as the claim key
//
// A token is its expiry, a random nonce and an HMAC of both, keyed with a secret derived
// from the admin private key: whoever can read that key (on the server's machine) can make
// one, offline. Each works once, until it expires.

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"time"
)

// ClaimTTL is how long a claim link works.
const ClaimTTL = 10 * time.Minute

// Claim lets one-time links sign browsers in as Key.
type Claim struct {
	Key    ed25519.PublicKey // the identity a claimed browser gets
	Secret []byte            // ClaimSecret of Key's private key
}

// ClaimSecret is the key claim tokens are signed with, from the admin private key.
func ClaimSecret(priv ed25519.PrivateKey) []byte {
	h := sha256.Sum256(append([]byte("porch claim v1\x00"), priv.Seed()...))
	return h[:]
}

const nonceLen, macLen = 12, 16

func claimMAC(secret, body []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write(body)
	return m.Sum(nil)[:macLen]
}

// NewClaimToken makes a token that works once, until now+ttl.
func NewClaimToken(secret []byte, now time.Time, ttl time.Duration) string {
	body := make([]byte, 8+nonceLen)
	binary.BigEndian.PutUint64(body, uint64(now.Add(ttl).Unix()))
	rand.Read(body[8:])
	return base64.RawURLEncoding.EncodeToString(append(body, claimMAC(secret, body)...))
}

// checkClaim returns the token's nonce and expiry if it's genuine and current.
func checkClaim(secret []byte, token string, now time.Time) (nonce string, exp time.Time, ok bool) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(b) != 8+nonceLen+macLen {
		return "", time.Time{}, false
	}
	body, mac := b[:8+nonceLen], b[8+nonceLen:]
	if !hmac.Equal(mac, claimMAC(secret, body)) {
		return "", time.Time{}, false
	}
	exp = time.Unix(int64(binary.BigEndian.Uint64(body)), 0)
	if !now.Before(exp) || exp.Sub(now) > time.Hour { // expired, or longer than any link we make
		return "", time.Time{}, false
	}
	return string(body[8:]), exp, true
}

// useClaim marks a nonce used (true the first time); used ones are kept until they expire.
func (l *logins) useClaim(nonce string, exp time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for n, e := range l.claimed {
		if now.After(e) {
			delete(l.claimed, n)
		}
	}
	if _, used := l.claimed[nonce]; used {
		return false
	}
	l.claimed[nonce] = exp
	return true
}

func (s *server) loginClaim(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, `want {"token": ...}`)
		return
	}
	nonce, exp, ok := checkClaim(s.cfg.Claim.Secret, in.Token, time.Now())
	if !ok || !s.logins.useClaim(nonce, exp) {
		writeError(w, http.StatusNotFound, "this link has expired or was used: run porch admin-link for a new one")
		return
	}
	agent := r.UserAgent()
	if len(agent) > 200 {
		agent = agent[:200]
	}
	token, expires := s.logins.newSession(s.cfg.Claim.Key, time.Time{}, clientIP(r), agent)
	s.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
