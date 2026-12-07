package api

// Remembered browsers ("devices"): a browser that has just signed in makes a key pair it can't
// export (WebCrypto, kept in IndexedDB) and registers its public key here. When its session has
// run out, it signs a fresh challenge with that key and gets a new session, with no code:
//
//	POST   /api/devices            (browser, signed in in the last DeviceWindow) {key, name} -> {id}
//	GET    /api/devices            (signed)  -> the remembered browsers
//	DELETE /api/devices/{id}       (signed)  -> forget one
//	POST   /api/devices/challenge  (public)  -> {nonce}: good once, for a minute
//	POST   /api/devices/signin     (public)  {id, nonce, sig} -> a session cookie
//
// sig is the device key's Ed25519 signature of DeviceLabel + "\n" + host + "\n" + nonce. A
// device signs in as the key that signed its browser in, while that key is still known; it's
// forgotten after DeviceIdle unused.

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"cobin.io/pkg/auth"
)

const (
	DeviceLabel  = "porch-device-v1"
	DeviceWindow = 10 * time.Minute    // after signing in, a browser may ask to be remembered
	DeviceIdle   = 90 * 24 * time.Hour // unused this long: forgotten
	maxDevices   = 64
	maxNonces    = 256
	nonceTTL     = time.Minute
)

type device struct {
	ID      string `json:"id"`
	Key     string `json:"key"` // the browser's public key
	As      string `json:"as"`  // the key it signs in as
	Name    string `json:"name,omitempty"`
	Agent   string `json:"agent,omitempty"`
	IP      string `json:"ip,omitempty"` // where it last signed in from
	Created int64  `json:"created"`
	Used    int64  `json:"used"`
}

// devices are the remembered browsers, kept in dir/devices.json (if dir is set). Callers of the
// lowercase methods hold l.mu.
func (l *logins) devicesFile() string {
	if l.dir == "" {
		return ""
	}
	return filepath.Join(l.dir, "devices.json")
}

func (l *logins) loadDevices() {
	l.devices = map[string]*device{}
	l.nonces = map[string]time.Time{}
	f := l.devicesFile()
	if f == "" {
		return
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return
	}
	var ds []*device
	if json.Unmarshal(b, &ds) == nil {
		for _, d := range ds {
			l.devices[d.ID] = d
		}
	}
}

func (l *logins) saveDevices() {
	f := l.devicesFile()
	if f == "" {
		return
	}
	ds := make([]*device, 0, len(l.devices))
	for _, d := range l.devices {
		ds = append(ds, d)
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].Created < ds[j].Created })
	data, _ := json.MarshalIndent(ds, "", "  ")
	tmp, err := os.CreateTemp(l.dir, ".tmp-*")
	if err != nil {
		return
	}
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil || os.Rename(tmp.Name(), f) != nil {
		os.Remove(tmp.Name())
	}
}

// gcDevices forgets idle devices and expired nonces.
func (l *logins) gcDevices(now time.Time) {
	changed := false
	for id, d := range l.devices {
		if now.Sub(time.Unix(d.Used, 0)) > DeviceIdle {
			delete(l.devices, id)
			changed = true
		}
	}
	if changed {
		l.saveDevices()
	}
	for n, exp := range l.nonces {
		if now.After(exp) {
			delete(l.nonces, n)
		}
	}
}

// remember adds a device that signs in as as; its id.
func (l *logins) remember(key, as ed25519.PublicKey, name, agent, ip string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.gcDevices(now)
	for id, d := range l.devices { // the same browser again: replace it
		if d.Key == auth.FormatPublicKey(key) {
			delete(l.devices, id)
		}
	}
	if len(l.devices) >= maxDevices {
		var oldest *device
		for _, d := range l.devices {
			if oldest == nil || d.Used < oldest.Used {
				oldest = d
			}
		}
		delete(l.devices, oldest.ID)
	}
	d := &device{ID: randomString(12), Key: auth.FormatPublicKey(key), As: auth.FormatPublicKey(as),
		Name: name, Agent: agent, IP: ip, Created: now.Unix(), Used: now.Unix()}
	l.devices[d.ID] = d
	l.saveDevices()
	return d.ID
}

func (l *logins) deviceList() []device {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.gcDevices(time.Now())
	out := make([]device, 0, len(l.devices))
	for _, d := range l.devices {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Used > out[j].Used })
	return out
}

func (l *logins) forget(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.devices[id] == nil {
		return false
	}
	delete(l.devices, id)
	l.saveDevices()
	return true
}

func (l *logins) nonce() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.gcDevices(now)
	if len(l.nonces) >= maxNonces {
		for n := range l.nonces { // under a flood: drop any
			delete(l.nonces, n)
			break
		}
	}
	n := randomString(24)
	l.nonces[n] = now.Add(nonceTTL)
	return n
}

// deviceSignIn checks sig (by device id, over host and nonce; the nonce is then used up) and
// returns the key the device signs in as, or nil.
func (l *logins) deviceSignIn(id, host, nonce string, sig []byte, ip, agent string) ed25519.PublicKey {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	l.gcDevices(now)
	exp, ok := l.nonces[nonce]
	delete(l.nonces, nonce)
	d := l.devices[id]
	if !ok || now.After(exp) || d == nil {
		return nil
	}
	key, err1 := auth.ParsePublicKey(d.Key)
	as, err2 := auth.ParsePublicKey(d.As)
	if err1 != nil || err2 != nil || !ed25519.Verify(key, []byte(DeviceLabel+"\n"+host+"\n"+nonce), sig) {
		return nil
	}
	d.Used, d.IP, d.Agent = now.Unix(), ip, agent
	l.saveDevices()
	return as
}

func (s *server) deviceAdd(w http.ResponseWriter, r *http.Request) {
	if !fromBrowser(r) {
		writeError(w, http.StatusBadRequest, "only a signed-in browser can be remembered")
		return
	}
	if time.Since(s.logins.sessionStart(r)) > DeviceWindow {
		writeError(w, http.StatusForbidden, "sign in again to remember this browser (allowed for 10 minutes after signing in)")
		return
	}
	var in struct{ Key, Name string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, `want {"key": base64 Ed25519 public key, "name": ...}`)
		return
	}
	key, err := auth.ParsePublicKey(in.Key)
	if err != nil {
		writeError(w, http.StatusBadRequest, "key: "+err.Error())
		return
	}
	id := s.logins.remember(key, signerFrom(r), clip(in.Name, 60), clip(r.UserAgent(), 200), clientIP(r))
	writeJSON(w, http.StatusCreated, map[string]string{"id": id})
}

func (s *server) deviceList(w http.ResponseWriter, r *http.Request) {
	out := []map[string]any{}
	for _, d := range s.logins.deviceList() {
		who := d.As
		if k, err := auth.ParsePublicKey(d.As); err == nil {
			if p := s.principal(k); p != nil {
				who = p.Name()
			}
		}
		out = append(out, map[string]any{"id": d.ID, "who": who, "name": d.Name, "agent": d.Agent,
			"ip": d.IP, "created": d.Created, "used": d.Used})
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

func (s *server) deviceForget(w http.ResponseWriter, r *http.Request) {
	if !s.logins.forget(r.PathValue("id")) {
		writeError(w, http.StatusNotFound, "no such device")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "forgotten"})
}

func (s *server) deviceChallenge(w http.ResponseWriter, r *http.Request) {
	if !s.deviceLimit.allow(clientIP(r), time.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many sign-ins: wait a minute")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"nonce": s.logins.nonce()})
}

func (s *server) deviceSignIn(w http.ResponseWriter, r *http.Request) {
	var in struct{ ID, Nonce, Sig string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, `want {"id": ..., "nonce": ..., "sig": ...}`)
		return
	}
	sig, err := base64.StdEncoding.DecodeString(in.Sig)
	if err != nil {
		writeError(w, http.StatusBadRequest, "sig: base64")
		return
	}
	ip, agent := clientIP(r), clip(r.UserAgent(), 200)
	as := s.logins.deviceSignIn(in.ID, r.Host, in.Nonce, sig, ip, agent)
	if as == nil || (s.cfg.Policy != nil && s.principal(as) == nil) {
		// unknown device, used-up nonce, bad signature, or its key is no longer allowed
		writeError(w, http.StatusUnauthorized, "this browser isn't remembered: sign in with a code")
		return
	}
	token, expires := s.logins.newSession(as, time.Time{}, ip, agent)
	s.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// clip is s cut to at most n bytes.
func clip(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
