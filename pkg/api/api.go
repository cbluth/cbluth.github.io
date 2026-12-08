// Package api serves the /api/ endpoints.
//
// /api/health is public; every other route needs an Ed25519-signed request (see pkg/auth)
// from a key whose rules allow it (pkg/acl); any known key may start a session.
// Every response, errors included, is signed with the server's own key.
// POST /api/session + POST /api/sealed carry any request end-to-end encrypted (see pkg/session).
package api

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/analytics"
	"cobin.io/pkg/auth"
	"cobin.io/pkg/comments"
	"cobin.io/pkg/overlay"
	"cobin.io/pkg/proxy"
	"cobin.io/pkg/session"
	"cobin.io/pkg/settings"
)

// Config configures the API handler.
type Config struct {
	Version string
	// Verifier checks signed requests; nil refuses every signed route.
	Verifier *auth.Verifier
	// Policy says what each verified key may do; nil lets every verified key do everything.
	Policy *acl.Policy
	// ServerKey signs every response; nil leaves them unsigned.
	ServerKey ed25519.PrivateKey
	// Sessions holds encrypted sessions; nil disables /api/session and /api/sealed.
	Sessions *session.Store
	// Overlay holds files served in front of the proxied site; nil disables /api/files.
	Overlay *overlay.Store
	// MaxUpload is the largest file /api/files accepts (default 25 MiB).
	MaxUpload int64
	// LoginTTL is how long a browser sign-in lasts (see login.go); 0 disables browser sign-in.
	LoginTTL time.Duration
	// LoginDir keeps browser sessions on disk across restarts; "" keeps them in memory.
	LoginDir string
	// PurgeCache empties the site cache and returns how many entries it dropped; nil if no cache.
	PurgeCache func() int
	// Cache, if set, is listed by GET /api/cache and purged by path with ?path=.
	Cache *proxy.Cache
	// Changed, if set, hears of each overlay path written, moved or deleted.
	Changed func(path string)
	// Claim, if set, lets one-time links sign browsers in (claim.go; needs LoginTTL).
	Claim *Claim
	// Analytics, if set, keeps what visitors do (analytics.go).
	Analytics *analytics.Store
	// AnalyticsOrigins are other sites whose pages may send analytics here
	// (https://cbluth.github.io); this site's own pages always may.
	AnalyticsOrigins []string
	// Comments, if set, keeps visitors' comments on blog posts (comments.go).
	Comments *comments.Store
	// CommentOrigins are other sites whose pages may show and post comments (the Pages copy).
	CommentOrigins []string
	// Settings, if set, are changed from the admin panel (GET/PATCH /api/settings, settings.go)
	// and win over MaxUpload, LoginTTL, and whether comments and analytics are on.
	Settings *settings.Store
}

type server struct {
	cfg     Config
	logins  *logins // nil: browser sign-in disabled
	started time.Time
	mux     *http.ServeMux // routes, without response signing (sealed requests are dispatched here)

	analyticsLimit rateLimit
	commentLimit   rateLimit
	deviceLimit    rateLimit         // remembered browsers' sign-ins (devices.go)
	checker        *comments.Checker // the comment check's challenges
}

// New returns the handler for /api/ routes.
func New(cfg Config) http.Handler {
	if cfg.MaxUpload == 0 {
		cfg.MaxUpload = 25 << 20
	}
	mux := http.NewServeMux()
	s := &server{cfg: cfg, started: time.Now(), mux: mux, analyticsLimit: rateLimit{n: 30},
		commentLimit: rateLimit{n: 3}, deviceLimit: rateLimit{n: 10}, checker: comments.NewChecker()}

	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("/api/health", methodNotAllowed("GET, HEAD"))
	mux.Handle("/api/whoami", s.signed(s.whoami))
	mux.Handle("GET /api/cache", s.signed(s.cacheStats))
	mux.HandleFunc("/api/cache", methodNotAllowed("GET, HEAD"))
	mux.Handle("POST /api/cache/purge", s.signed(s.purgeCache))
	mux.HandleFunc("/api/cache/purge", methodNotAllowed("POST"))
	mux.Handle("POST /api/session", s.signedAny(s.newSession))
	mux.HandleFunc("/api/session", methodNotAllowed("POST"))
	mux.HandleFunc("POST /api/sealed", s.sealed)
	mux.HandleFunc("/api/sealed", methodNotAllowed("POST"))
	mux.Handle("GET /api/files", s.signed(s.listFiles))
	mux.Handle("PATCH /api/files", s.signed(s.pinFolder))
	mux.HandleFunc("/api/files", methodNotAllowed("GET, HEAD, PATCH"))
	mux.Handle("GET /api/files/{path...}", s.signed(s.getFile))
	mux.Handle("PUT /api/files/{path...}", s.guard(s.putFile, s.maxUpload, true))
	mux.Handle("PATCH /api/files/{path...}", s.signed(s.patchFile))
	mux.Handle("DELETE /api/files/{path...}", s.signed(s.deleteFile))
	mux.HandleFunc("/api/files/", methodNotAllowed("GET, HEAD, PUT, PATCH, DELETE"))
	if cfg.Overlay != nil {
		mux.HandleFunc("GET /api/blog", s.listPosts)
		mux.Handle("GET /api/blog/drafts", s.signed(s.listDrafts))
		mux.HandleFunc("GET /api/music", s.listMusic)
		mux.Handle("PATCH /api/music/{id}", s.signed(s.editMusic))
	}
	if cfg.Analytics != nil {
		mux.HandleFunc("POST /api/analytics", s.recordAnalytics)
		mux.HandleFunc("/api/analytics", methodNotAllowed("POST"))
		mux.Handle("GET /api/analytics/summary", s.signed(s.analyticsSummary))
		mux.Handle("GET /api/analytics/heat", s.signed(s.analyticsHeat))
		mux.Handle("GET /api/analytics/requests", s.signed(s.analyticsRequests))
		mux.Handle("GET /api/analytics/find", s.signed(s.analyticsFind))
		mux.Handle("GET /api/analytics/requests/find", s.signed(s.analyticsFindRequests))
		mux.Handle("GET /api/analytics/page", s.signed(s.analyticsPage))
	}
	if cfg.Comments != nil {
		mux.HandleFunc("GET /api/blog/{slug}/comments", s.listComments)
		mux.HandleFunc("POST /api/blog/{slug}/comments", s.addComment)
		mux.HandleFunc("/api/blog/{slug}/comments", methodNotAllowed("GET, HEAD, POST"))
		mux.Handle("DELETE /api/blog/{slug}/comments/{id}", s.signed(s.deleteComment))
		mux.HandleFunc("/api/blog/{slug}/comments/{id}", methodNotAllowed("DELETE"))
		mux.Handle("GET /api/comments", s.signed(s.recentComments))
		mux.HandleFunc("/api/comments", methodNotAllowed("GET, HEAD"))
	}
	if cfg.LoginTTL > 0 {
		s.logins = newLogins(cfg.LoginTTL, cfg.LoginDir)
		if cfg.Settings != nil {
			cfg.Settings.OnChange(func(v settings.Settings) { s.logins.setTTL(time.Duration(v.LoginHours) * time.Hour) })
		}
		mux.HandleFunc("POST /api/login", s.loginStart)
		mux.HandleFunc("POST /api/login/poll", s.loginPoll)
		mux.Handle("GET /api/login/{code}", s.signed(s.loginInfo))
		mux.Handle("POST /api/login/{code}", s.signed(s.loginApprove))
		if cfg.Claim != nil {
			mux.HandleFunc("POST /api/login/claim", s.loginClaim)
		}
		mux.Handle("POST /api/login/pair", s.signed(s.pairStart))
		mux.Handle("GET /api/login/pair/{token}", s.signed(s.pairStatus))
		mux.Handle("POST /api/login/pair/{token}", s.signed(s.pairApprove))
		mux.Handle("DELETE /api/login/pair/{token}", s.signed(s.pairDecline))
		mux.HandleFunc("POST /api/logout", s.logout)
		mux.Handle("GET /api/sessions", s.signed(s.listSessions))
		mux.Handle("POST /api/devices", s.signed(s.deviceAdd))
		mux.Handle("GET /api/devices", s.signed(s.deviceList))
		mux.Handle("DELETE /api/devices/{id}", s.signed(s.deviceForget))
		mux.HandleFunc("POST /api/devices/challenge", s.deviceChallenge)
		mux.HandleFunc("POST /api/devices/signin", s.deviceSignIn)
		mux.Handle("DELETE /api/sessions/{id}", s.signed(s.revokeSession))
	}
	if cfg.Settings != nil {
		mux.Handle("GET /api/settings", s.signed(s.getSettings))
		mux.Handle("PATCH /api/settings", s.signed(s.patchSettings))
		mux.HandleFunc("/api/settings", methodNotAllowed("GET, HEAD, PATCH"))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found")
	})
	if cfg.ServerKey == nil {
		return mux
	}
	return signResponses(cfg.ServerKey, mux)
}

// signResponses buffers each response and adds the server's signature headers.
func signResponses(key ed25519.PrivateKey, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := &bufferedWriter{header: http.Header{}, status: http.StatusOK}
		next.ServeHTTP(buf, r)
		h := w.Header()
		for k, v := range buf.header {
			h[k] = v
		}
		auth.SignResponse(h, key, r, buf.status, buf.body.Bytes())
		w.WriteHeader(buf.status)
		w.Write(buf.body.Bytes())
	})
}

type bufferedWriter struct {
	header http.Header
	status int
	wrote  bool
	body   bytes.Buffer
}

func (b *bufferedWriter) Header() http.Header { return b.header }

func (b *bufferedWriter) WriteHeader(code int) {
	if !b.wrote {
		b.status, b.wrote = code, true
	}
}

func (b *bufferedWriter) Write(p []byte) (int, error) {
	b.wrote = true
	return b.body.Write(p)
}

// health is public and readable cross-origin, so a page elsewhere (the
// GitHub Pages copy) can check that this site is up before sending visitors here.
func (s *server) health(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": s.cfg.Version,
		"uptime":  time.Since(s.started).Round(time.Second).String(),
	})
}

// whoami echoes the verified key, who it is, and the request, for testing signed calls.
func (s *server) whoami(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	out := map[string]any{
		"key":    auth.FormatPublicKey(signerFrom(r)),
		"origin": auth.RequestOrigin(r),
		"method": r.Method,
		"path":   r.URL.RequestURI(),
		"bytes":  len(body),
	}
	if fromBrowser(r) {
		out["via"] = "browser"
	}
	if p := s.principal(signerFrom(r)); p != nil {
		out["name"], out["roles"] = p.Name(), p.Roles
		if p.Site != "" {
			out["site"] = p.Site
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// purgeCache empties the in-memory site cache (CI calls it after a deploy),
// or with ?path=/x only that page.
func (s *server) purgeCache(w http.ResponseWriter, r *http.Request) {
	n := 0
	if p := r.URL.Query().Get("path"); p != "" {
		if !strings.HasPrefix(p, "/") {
			writeError(w, http.StatusBadRequest, "path must start with /")
			return
		}
		if s.cfg.Cache != nil {
			n = s.cfg.Cache.PurgePath(p)
		}
	} else if s.cfg.PurgeCache != nil {
		n = s.cfg.PurgeCache()
	}
	writeJSON(w, http.StatusOK, map[string]any{"purged": n})
}

// cacheStats lists the site cache; {"enabled": false} without one.
func (s *server) cacheStats(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Cache == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false})
		return
	}
	st := s.cfg.Cache.Stats()
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "entries": st.Entries,
		"bytes": st.Bytes, "max_bytes": st.MaxBytes, "ttl": st.TTL, "hits": st.Hits, "misses": st.Misses})
}

func defaultMaxBody() int64 { return auth.MaxBody }

// signed rejects requests without a valid signature from a known key whose rules allow them.
func (s *server) signed(next http.HandlerFunc) http.Handler {
	return s.guard(next, defaultMaxBody, true)
}

// signedAny needs a valid signature from any known key, whatever its rules (sessions:
// each sealed request is then checked on its own).
func (s *server) signedAny(next http.HandlerFunc) http.Handler {
	return s.guard(next, defaultMaxBody, false)
}

// guard checks the request as signed does, its body limited to maxBody() bytes.
func (s *server) guard(next http.HandlerFunc, limit func() int64, checkRules bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		maxBody := limit()
		if sealedRequest(r) { // decrypted from a session; signer is the session's client key
			if !checkRules || s.allowed(w, r, signerFrom(r)) {
				next(w, r)
			}
			return
		}
		if key := s.browserKey(r); key != nil { // signed in from a browser (login.go)
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			if checkRules && !s.allowed(w, r, key) {
				return
			}
			next(w, r.WithContext(withBrowser(withSigner(r.Context(), key))))
			return
		}
		if s.cfg.Verifier == nil {
			writeError(w, http.StatusServiceUnavailable, "signed requests not configured")
			return
		}
		key, err := s.cfg.Verifier.VerifyLimit(r, maxBody)
		switch {
		case errors.Is(err, auth.ErrTooLarge):
			writeError(w, http.StatusRequestEntityTooLarge, err.Error())
			return
		case err != nil:
			w.Header().Set("WWW-Authenticate", auth.Scheme)
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}
		if checkRules && !s.allowed(w, r, key) {
			return
		}
		next(w, r.WithContext(withSigner(r.Context(), key)))
	})
}

// principal is key's principal, or nil (also when there is no policy).
func (s *server) principal(key ed25519.PublicKey) *acl.Principal {
	if s.cfg.Policy == nil {
		return nil
	}
	return s.cfg.Policy.Lookup(key)
}

// allowed checks key's rules for r, writing 403 if they don't allow it. The key is
// looked up per request, so a federated site dropping it takes effect at once.
func (s *server) allowed(w http.ResponseWriter, r *http.Request, key ed25519.PublicKey) bool {
	if s.cfg.Policy == nil {
		return true
	}
	p := s.cfg.Policy.Lookup(key)
	if p == nil {
		writeError(w, http.StatusForbidden, "forbidden: unknown key")
		return false
	}
	if !p.Allows(r.Method, r.URL.Path) {
		writeError(w, http.StatusForbidden, "forbidden: "+p.Name()+" may not "+r.Method+" "+r.URL.Path)
		return false
	}
	return true
}

// methodNotAllowed is a JSON 405 (the mux's built-in one is plain text).
func methodNotAllowed(allow string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
