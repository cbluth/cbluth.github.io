package api

// Sign in a phone with a QR code, from a signed-in browser or the CLI (porch login, no code):
//
//	POST   /api/login/pair          (signed)  -> {token, url, expires, svg}: show url as a QR code
//	POST   /api/login  {"pair": T}  (public)  the phone, having opened url: a normal sign-in, tied to T
//	GET    /api/login/pair/{T}      (signed)  -> {status: waiting|asking|approved, code, ip, agent, age}
//	POST   /api/login/pair/{T}      (signed)  approve: the phone gets the approver's key
//	DELETE /api/login/pair/{T}      (signed)  decline (the phone's sign-in ends)
//
// Only the key that made the QR code sees or approves its pairing; a QR code takes one
// phone. The phone shows its code and so does the approver, to compare. A session a
// browser approves (this way, or a code: login.go) ends no later than its own.

import (
	"crypto/ed25519"
	"crypto/subtle"
	"net/http"
	"time"

	"cobin.io/pkg/qr"
)

const pairTTL = 90 * time.Second // to scan a QR code; then the sign-in's own 5 minutes

type pair struct {
	token   string
	by      ed25519.PublicKey
	until   time.Time // the approver's session's end (zero: a key, no limit)
	created time.Time
	login   *login // the phone's sign-in, once it has opened the link
}

func (l *logins) gcPairs(now time.Time) {
	for t, p := range l.pairs {
		if now.Sub(p.created) > loginTTL || (p.login == nil && now.Sub(p.created) > pairTTL) {
			delete(l.pairs, t)
		}
	}
}

func (l *logins) newPair(by ed25519.PublicKey, until time.Time) *pair {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.gcPairs(now)
	if len(l.pairs) >= maxLogins {
		for t := range l.pairs { // any; they're short-lived
			delete(l.pairs, t)
			break
		}
	}
	p := &pair{token: randomString(16), by: by, until: until, created: now}
	l.pairs[p.token] = p
	return p
}

// mine returns token's pairing if key made it (expired or someone else's: nil).
func (l *logins) mine(token string, key ed25519.PublicKey) *pair {
	l.gcPairs(time.Now())
	p := l.pairs[token]
	if p == nil || subtle.ConstantTimeCompare(p.by, key) != 1 {
		return nil
	}
	return p
}

// attach ties a new sign-in to an unused pairing; false if there's none.
func (l *logins) attach(token string, p *login) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gcPairs(time.Now())
	pr := l.pairs[token]
	if pr == nil || pr.login != nil {
		return false
	}
	pr.login = p
	return true
}

// sessionEnd is when r's browser session ends (zero if r has none).
func (l *logins) sessionEnd(r *http.Request) time.Time {
	id := sessionID(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.browsers[id]; b != nil {
		return b.expires
	}
	return time.Time{}
}

// sessionStart is when r's browser session began (zero if none).
func (l *logins) sessionStart(r *http.Request) time.Time {
	id := sessionID(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	if b := l.browsers[id]; b != nil {
		return b.created
	}
	return time.Time{}
}

func (s *server) pairStart(w http.ResponseWriter, r *http.Request) {
	var until time.Time
	if fromBrowser(r) {
		until = s.logins.sessionEnd(r)
	}
	p := s.logins.newPair(signerFrom(r), until)
	link := "https://" + r.Host + "/#!/admin/pair/" + p.token
	code, err := qr.Encode(link)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token": p.token, "url": link, "expires": p.created.Add(pairTTL).Unix(), "svg": code.SVG(),
	})
}

func (s *server) pairStatus(w http.ResponseWriter, r *http.Request) {
	l := s.logins
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.mine(r.PathValue("token"), signerFrom(r))
	if p == nil {
		writeError(w, http.StatusNotFound, "no such QR code (they last 90 seconds)")
		return
	}
	if p.login == nil {
		writeJSON(w, http.StatusOK, map[string]any{"status": "waiting"})
		return
	}
	status := "asking"
	if p.login.approvedBy != nil {
		status = "approved"
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "code": p.login.code, "ip": p.login.ip,
		"agent": p.login.agent, "age": time.Since(p.login.created).Round(time.Second).String()})
}

func (s *server) pairApprove(w http.ResponseWriter, r *http.Request) {
	l := s.logins
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.mine(r.PathValue("token"), signerFrom(r))
	switch {
	case p == nil:
		writeError(w, http.StatusNotFound, "no such QR code (they last 90 seconds)")
	case p.login == nil:
		writeError(w, http.StatusConflict, "no phone has opened it yet")
	case l.pending[p.login.id] == nil:
		writeError(w, http.StatusNotFound, "that sign-in expired")
	default:
		p.login.approvedBy, p.login.until = p.by, p.until
		writeJSON(w, http.StatusOK, map[string]any{"approved": true})
	}
}

func (s *server) pairDecline(w http.ResponseWriter, r *http.Request) {
	l := s.logins
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.mine(r.PathValue("token"), signerFrom(r))
	if p == nil {
		writeError(w, http.StatusNotFound, "no such QR code (they last 90 seconds)")
		return
	}
	if p.login != nil {
		delete(l.pending, p.login.id)
		delete(l.byCode, p.login.code)
	}
	delete(l.pairs, p.token)
	writeJSON(w, http.StatusOK, map[string]any{"declined": true})
}
