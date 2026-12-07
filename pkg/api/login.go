package api

// Browser sign-in, approved from a terminal with a signed request, or from a signed-in
// browser (a phone scanning the page's QR code; or the other way round: pair.go):
//
//	POST /api/login              (public)  -> {id, code, poll, expires, svg}: page shows "porch login CODE",
//	                                          and svg, a QR code of /#!/admin/approve/CODE
//	GET  /api/login/{code}       (signed)  -> who's asking (ip, country, user agent, age; here: from the
//	                                          asker's address), to confirm
//	POST /api/login/{code}       (signed)  -> approve: the browser gets the signer's key and rules (from
//	                                          a browser: until that browser's own session ends)
//	POST /api/login/poll         (public)  {id, poll} -> 202 pending | 200 + session cookie | 404
//	POST /api/logout             (cookie)
//	GET  /api/sessions           (signed)  -> browser sessions: who, ip, agent, created, expires
//	DELETE /api/sessions/{id}    (signed)  -> sign that browser out
//
// The poll secret is only ever known to the page that started the login, so an approved
// code can't be picked up by anyone else. Cookie requests must also send BrowserHeader
// (on top of SameSite=Strict), so no other site can make them.

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/qr"
)

const (
	// CookieName holds a browser session (the __Host- prefix pins it to this host, https, path /).
	CookieName = "__Host-site"
	// BrowserHeader must be on every cookie-authenticated request.
	BrowserHeader = "X-Site-Browser"

	loginTTL     = 5 * time.Minute
	maxLogins    = 64  // pending at once; the oldest is dropped
	maxBrowsers  = 256 // browser sessions at once; the oldest is dropped
	codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
)

type login struct {
	id, code   string
	poll       []byte // sha256 of the poll secret
	ip, agent  string
	country    string // from CountryHeader, if any
	created    time.Time
	approvedBy ed25519.PublicKey
	until      time.Time // the session ends by then (zero: no limit)
}

type browser struct {
	key              ed25519.PublicKey
	created, expires time.Time
	ip, agent        string
}

// logins holds pending sign-ins (in memory) and browser sessions (also in dir, if set).
type logins struct {
	dir string // browser sessions on disk, one file each; "" keeps them in memory only

	mu       sync.Mutex
	ttl      time.Duration        // browser session lifetime, for new sign-ins
	pending  map[string]*login    // by id
	byCode   map[string]*login    // by code
	browsers map[string]*browser  // by sha256(token)
	pairs    map[string]*pair     // QR codes (pair.go), by token
	claimed  map[string]time.Time // used claim links (claim.go): nonce -> expiry
	devices  map[string]*device   // remembered browsers (devices.go), by id
	nonces   map[string]time.Time // their sign-in challenges -> expiry
}

// setTTL changes how long new sign-ins last.
func (l *logins) setTTL(ttl time.Duration) {
	l.mu.Lock()
	l.ttl = ttl
	l.mu.Unlock()
}

func newLogins(ttl time.Duration, dir string) *logins {
	l := &logins{ttl: ttl, dir: dir, pending: map[string]*login{}, byCode: map[string]*login{}, browsers: map[string]*browser{}, pairs: map[string]*pair{}, claimed: map[string]time.Time{}}
	l.load()
	l.loadDevices()
	return l
}

// A browser session on disk: dir/<sha256 of the token> holds the key and expiry, never
// the token, so the files can't be used to sign in.
type sessionFile struct {
	Key     string `json:"key"`
	Created int64  `json:"created,omitempty"`
	Expires int64  `json:"expires"`
	IP      string `json:"ip,omitempty"`
	Agent   string `json:"agent,omitempty"`
}

// load reads dir's sessions (expired ones are removed); unreadable files are skipped.
func (l *logins) load() {
	if l.dir == "" {
		return
	}
	if err := os.MkdirAll(l.dir, 0o700); err != nil {
		return
	}
	entries, _ := os.ReadDir(l.dir)
	now := time.Now()
	for _, e := range entries {
		name := e.Name()
		if len(name) != 64 || strings.Trim(name, "0123456789abcdef") != "" {
			continue // not ours (e.g. a temp file)
		}
		var f sessionFile
		b, err := os.ReadFile(filepath.Join(l.dir, name))
		if err != nil || json.Unmarshal(b, &f) != nil {
			continue
		}
		key, err := auth.ParsePublicKey(f.Key)
		exp := time.Unix(f.Expires, 0)
		if err != nil || now.After(exp) {
			os.Remove(filepath.Join(l.dir, name))
			continue
		}
		sb := &browser{key: key, expires: exp, ip: f.IP, agent: f.Agent}
		if f.Created > 0 {
			sb.created = time.Unix(f.Created, 0)
		}
		l.browsers[name] = sb
	}
}

// save writes one session's file (atomically); remove deletes it. Callers hold mu.
func (l *logins) save(id string, b *browser) {
	if l.dir == "" {
		return
	}
	data, _ := json.Marshal(sessionFile{Key: auth.FormatPublicKey(b.key), Created: b.created.Unix(),
		Expires: b.expires.Unix(), IP: b.ip, Agent: b.agent})
	tmp, err := os.CreateTemp(l.dir, ".tmp-*")
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), filepath.Join(l.dir, id)) != nil {
		os.Remove(tmp.Name())
	}
}

func (l *logins) remove(id string) {
	delete(l.browsers, id)
	if l.dir != "" {
		os.Remove(filepath.Join(l.dir, id))
	}
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func newCode() string {
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b[:4]) + "-" + string(b[4:])
}

func hash(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// gc drops expired entries; callers hold mu.
func (l *logins) gc(now time.Time) {
	for id, p := range l.pending {
		if now.Sub(p.created) > loginTTL {
			delete(l.pending, id)
			delete(l.byCode, p.code)
		}
	}
	for t, b := range l.browsers {
		if now.After(b.expires) {
			l.remove(t)
		}
	}
}

func (l *logins) start(ip, agent string) (*login, string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.gc(now)
	if len(l.pending) >= maxLogins {
		var oldest *login
		for _, p := range l.pending {
			if oldest == nil || p.created.Before(oldest.created) {
				oldest = p
			}
		}
		delete(l.pending, oldest.id)
		delete(l.byCode, oldest.code)
	}
	secret := randomString(32)
	p := &login{id: randomString(16), code: newCode(), poll: hash(secret), ip: ip, agent: agent, created: now}
	for l.byCode[p.code] != nil {
		p.code = newCode()
	}
	l.pending[p.id], l.byCode[p.code] = p, p
	return p, secret
}

// drop forgets a pending sign-in.
func (l *logins) drop(p *login) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.pending, p.id)
	delete(l.byCode, p.code)
}

func (l *logins) lookup(code string) *login {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gc(time.Now())
	return l.byCode[strings.ToUpper(strings.TrimSpace(code))]
}

// approve lets code's browser in as key, until (if set) at the latest.
func (l *logins) approve(code string, key ed25519.PublicKey, until time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gc(time.Now())
	p := l.byCode[strings.ToUpper(strings.TrimSpace(code))]
	if p == nil || p.approvedBy != nil {
		return false
	}
	p.approvedBy, p.until = key, until
	return true
}

// poll returns a session token and its end once id is approved (once: the login is then
// gone), "" while pending, or ok=false if id is unknown or the secret is wrong.
func (l *logins) poll(id, secret string) (token string, expires time.Time, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.gc(now)
	p := l.pending[id]
	if p == nil || subtle.ConstantTimeCompare(p.poll, hash(secret)) != 1 {
		return "", time.Time{}, false
	}
	if p.approvedBy == nil {
		return "", time.Time{}, true
	}
	delete(l.pending, p.id)
	delete(l.byCode, p.code)
	token, expires = l.addSession(p.approvedBy, p.until, p.ip, p.agent, now)
	return token, expires, true
}

// newSession signs a browser in as key (until, if set, caps its end): its token and end.
func (l *logins) newSession(key ed25519.PublicKey, until time.Time, ip, agent string) (string, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.addSession(key, until, ip, agent, time.Now())
}

// addSession is newSession; callers hold mu.
func (l *logins) addSession(key ed25519.PublicKey, until time.Time, ip, agent string, now time.Time) (token string, expires time.Time) {
	if len(l.browsers) >= maxBrowsers {
		var oldest string
		for t, b := range l.browsers {
			if oldest == "" || b.expires.Before(l.browsers[oldest].expires) {
				oldest = t
			}
		}
		l.remove(oldest)
	}
	token = randomString(32)
	sid := hex.EncodeToString(hash(token))
	expires = now.Add(l.ttl)
	if !until.IsZero() && until.Before(expires) {
		expires = until // approved by a browser: no longer than its own session
	}
	b := &browser{key: key, created: now, expires: expires, ip: ip, agent: agent}
	l.browsers[sid] = b
	l.save(sid, b)
	return token, expires
}

// session returns the key of the browser session in r's cookie, or nil.
func (l *logins) session(r *http.Request) ed25519.PublicKey {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.browsers[hex.EncodeToString(hash(c.Value))]
	if b == nil || time.Now().After(b.expires) {
		return nil
	}
	return b.key
}

// sessionID is the id of r's browser session (sha256 of the cookie), or "".
func sessionID(r *http.Request) string {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return ""
	}
	return hex.EncodeToString(hash(c.Value))
}

// list returns the live browser sessions, newest first.
func (l *logins) list() []sessionInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gc(time.Now())
	out := make([]sessionInfo, 0, len(l.browsers))
	for id, b := range l.browsers {
		out = append(out, sessionInfo{id: id, b: *b})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].b.created.After(out[j].b.created) })
	return out
}

type sessionInfo struct {
	id string
	b  browser
}

// revoke ends the session id; false if there is none.
func (l *logins) revoke(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.browsers[id] == nil {
		return false
	}
	l.remove(id)
	return true
}

func (l *logins) end(r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		l.mu.Lock()
		l.remove(hex.EncodeToString(hash(c.Value)))
		l.mu.Unlock()
	}
}

// CountryHeader carries the visitor's country (ISO 3166: NL), set by the server from the
// proxy in front of it (config proxy.country_header) and dropped when a visitor sends it.
const CountryHeader = "X-Client-Country"

// clientIP is the visitor's address: the connection's, which the server has already set from
// the proxy in front of it (config proxy.ip_header), without the port.
func clientIP(r *http.Request) string {
	if i := strings.LastIndexByte(r.RemoteAddr, ':'); i > 0 {
		return strings.Trim(r.RemoteAddr[:i], "[]")
	}
	return r.RemoteAddr
}

func (s *server) loginStart(w http.ResponseWriter, r *http.Request) {
	var in struct{ Pair string } // optional: the QR code's token (pair.go)
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, `want no body, or {"pair": ...}`)
			return
		}
	}
	agent := r.UserAgent()
	if len(agent) > 200 {
		agent = agent[:200]
	}
	p, secret := s.logins.start(clientIP(r), agent)
	p.country = r.Header.Get(CountryHeader)
	if in.Pair != "" && !s.logins.attach(in.Pair, p) {
		s.logins.drop(p)
		writeError(w, http.StatusNotFound, "this QR code has expired or was used: show a new one")
		return
	}
	out := map[string]any{"id": p.id, "code": p.code, "poll": secret, "expires": p.created.Add(loginTTL).Unix()}
	if in.Pair == "" { // a QR code for a signed-in phone to open and approve
		if code, err := qr.Encode("https://" + r.Host + "/#!/admin/approve/" + p.code); err == nil {
			out["svg"] = code.SVG()
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) loginInfo(w http.ResponseWriter, r *http.Request) {
	p := s.logins.lookup(r.PathValue("code"))
	if p == nil {
		writeError(w, http.StatusNotFound, "no such login code (they expire after 5 minutes)")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"code": p.code, "ip": p.ip, "country": p.country, "agent": p.agent, "here": p.ip == clientIP(r),
		"age": time.Since(p.created).Round(time.Second).String(), "approved": p.approvedBy != nil,
	})
}

func (s *server) loginApprove(w http.ResponseWriter, r *http.Request) {
	var until time.Time
	if fromBrowser(r) {
		until = s.logins.sessionEnd(r) // a browser can't let one in for longer than itself
	}
	if !s.logins.approve(r.PathValue("code"), signerFrom(r), until) {
		writeError(w, http.StatusNotFound, "no such login code, or already approved")
		return
	}
	name := ""
	if p := s.principal(signerFrom(r)); p != nil {
		name = p.Name()
	}
	writeJSON(w, http.StatusOK, map[string]any{"approved": true, "as": name})
}

func (s *server) loginPoll(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Poll string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, `want {"id": ..., "poll": ...}`)
		return
	}
	token, expires, ok := s.logins.poll(in.ID, in.Poll)
	switch {
	case !ok:
		writeError(w, http.StatusNotFound, "login expired")
	case token == "":
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "pending"})
	default:
		s.setSessionCookie(w, token, expires)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func (s *server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: CookieName, Value: token, Path: "/", MaxAge: int(time.Until(expires).Seconds()),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	s.logins.end(r)
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]string{"status": "signed out"})
}

func (s *server) listSessions(w http.ResponseWriter, r *http.Request) {
	cur := sessionID(r)
	if !fromBrowser(r) {
		cur = ""
	}
	out := []map[string]any{}
	for _, x := range s.logins.list() {
		name := auth.FormatPublicKey(x.b.key)
		if p := s.principal(x.b.key); p != nil {
			name = p.Name()
		}
		m := map[string]any{"id": x.id, "who": name, "ip": x.b.ip, "agent": x.b.agent,
			"expires": x.b.expires.Unix(), "current": x.id == cur}
		if !x.b.created.IsZero() {
			m["created"] = x.b.created.Unix()
		}
		out = append(out, m)
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *server) revokeSession(w http.ResponseWriter, r *http.Request) {
	if !s.logins.revoke(r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "no such session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// browserKey is the key of r's browser session, if r is a cookie request (no signature)
// that sends BrowserHeader; nil otherwise.
func (s *server) browserKey(r *http.Request) ed25519.PublicKey {
	if s.logins == nil || r.Header.Get(auth.HeaderSignature) != "" || r.Header.Get(BrowserHeader) == "" {
		return nil
	}
	return s.logins.session(r)
}
