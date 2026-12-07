// Package server runs the site: HTTPS, /api/, overlay files and the upstream proxy.
package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/analytics"
	"cobin.io/pkg/api"
	"cobin.io/pkg/auth"
	"cobin.io/pkg/blog"
	"cobin.io/pkg/comments"
	"cobin.io/pkg/config"
	"cobin.io/pkg/federation"
	"cobin.io/pkg/keys"
	"cobin.io/pkg/music"
	"cobin.io/pkg/overlay"
	"cobin.io/pkg/proxy"
	"cobin.io/pkg/session"
	"cobin.io/pkg/settings"
)

// Run serves cfg until SIGINT/SIGTERM: /api/ (pkg/api), then overlay files, then the
// (cached) upstream. HTTPS (or plain_http); version is reported by /api/health.
func Run(log *slog.Logger, cfg config.Config, version string) error {
	return RunWith(log, cfg, version, Options{})
}

// Options are porch run's extras.
type Options struct {
	Web     fs.FS            // the app to serve with no upstream (pkg/webapp); nil: none
	Claim   *api.Claim       // one-time admin links; nil: off
	AnyPort bool             // Addr's port in use: take a free one instead
	Ready   func(url string) // called once listening, with the site's address
}

// RunWith is Run, with porch run's Options.
func RunWith(log *slog.Logger, cfg config.Config, version string, opts Options) error {
	addr, upstream := cfg.Addr, cfg.Upstream

	if err := initDataDir(log, cfg); err != nil {
		return err
	}
	var cert tls.Certificate
	if !cfg.PlainHTTP {
		c, err := loadCert(log, cfg.TLS)
		if err != nil {
			return err
		}
		cert = c
	}

	mux := http.NewServeMux()
	policy, roles := cfg.API.Policy()
	verifier := auth.NewVerifierFunc(policy.Keys, cfg.API.MaxSkew)
	for _, k := range cfg.API.PublicKeys {
		log.Info("api key", "label", k.Label, "roles", k.Roles, "allow", k.Allow)
	}
	if len(cfg.API.PublicKeys)+len(cfg.Federation.Sites) == 0 {
		log.Warn("no api.public_keys or federation.sites configured; signed routes refuse all requests")
	}
	serverKey, err := loadServerKey(log, cfg.API.ServerKey)
	if err != nil {
		return err
	}
	apiCfg := api.Config{Version: version, Verifier: verifier, Policy: policy, ServerKey: serverKey,
		LoginTTL: cfg.API.LoginTTL, Claim: opts.Claim}
	if cfg.DataDir != "" {
		apiCfg.LoginDir = filepath.Join(cfg.DataDir, "sessions") // browser sign-ins survive restarts
	}
	if cfg.API.SessionTTL > 0 {
		apiCfg.Sessions = session.NewStore(cfg.API.SessionTTL, 1000, 1024)
	}
	var pages []string // the Pages copy's origin, whose pages may send here
	if u, err := url.Parse(upstream); err == nil && u.Host != "" {
		pages = []string{u.Scheme + "://" + u.Host}
	}
	var record func(*http.Request, int) // a finished request, for the request log; nil: none
	// what the admin panel changes (Settings tab), over config.yaml's values
	settingsFile := ""
	if cfg.DataDir != "" {
		settingsFile = filepath.Join(cfg.DataDir, "settings.json")
	}
	live, err := settings.Open(settingsFile, settingsDefaults(cfg))
	if err != nil {
		return err
	}
	apiCfg.Settings = live
	// comments and analytics are kept whenever there's a data_dir; the settings turn them on and off
	if cfg.DataDir != "" {
		cs, err := comments.Open(filepath.Join(cfg.DataDir, "comments"))
		if err != nil {
			return fmt.Errorf("comments: %w", err)
		}
		apiCfg.Comments, apiCfg.CommentOrigins = cs, pages
		st, err := analytics.Open(filepath.Join(cfg.DataDir, "analytics"), cfg.Analytics.KeepDays)
		if err != nil {
			return fmt.Errorf("analytics: %w", err)
		}
		defer st.Close()
		apiCfg.Analytics, apiCfg.AnalyticsOrigins = st, pages
		live.OnChange(func(v settings.Settings) { st.SetKeep(v.AnalyticsKeepDays) })
		record = func(r *http.Request, status int) { // the request log (pkg/analytics/requests.go)
			if !live.Get().RequestLog {
				return
			}
			kind := requestKind(r, status)
			if analytics.Trapped(r.URL.Path, live.Get().Traps) {
				kind = "trap"
			}
			if kind != "" {
				err := st.RecordRequest(analytics.Request{Kind: kind, Status: status, Method: r.Method,
					Path: r.URL.RequestURI(), Site: r.Host, Country: r.Header.Get(api.CountryHeader),
					Agent: r.UserAgent()}, clientIP(r), time.Now())
				if err != nil {
					log.Warn("request log", "err", err)
				}
			}
		}
	}
	files, err := overlay.Open(cfg.Overlay.Dir)
	if err != nil {
		return fmt.Errorf("overlay: %w", err)
	}
	if files.Dir() == "" {
		log.Warn("no overlay.dir: uploaded files are kept in memory only")
	}
	log.Info("overlay", "files", len(files.List()), "dir", files.Dir())

	// your files first, then (cache, then) upstream; without upstream, the overlay is the site
	var site http.Handler = files.NotFound()
	if upstream == "" && opts.Web != nil {
		site = webApp(opts.Web) // the app built into this binary
	}
	if upstream != "" {
		if site, err = proxy.New(upstream); err != nil {
			return err
		}
		cache := proxy.NewCache(site, 0, 0) // limits from the settings (0 seconds: off)
		live.OnChange(func(v settings.Settings) {
			cache.SetLimits(time.Duration(v.CacheSeconds)*time.Second, v.CacheMaxMB<<20)
		})
		site, apiCfg.PurgeCache, apiCfg.Cache = cache, cache.Purge, cache
	} else {
		log.Info("no upstream: serving only overlay files (publish with porch files sync)")
	}
	site = files.Handler(site)
	// /blog/<slug>/ for uploaded posts (the build makes the repo's): the blog page, with the post's title
	site = blog.PageHandler(site, cfg.Origin, func(slug string) (blog.Post, bool) {
		m, rd, err := files.Get(blog.Prefix + slug + ".md")
		if err != nil {
			return blog.Post{}, false
		}
		defer rd.Close()
		src, err := io.ReadAll(io.LimitReader(rd, 1<<20))
		if err != nil {
			return blog.Post{}, false
		}
		p, draft := blog.Parse(string(src))
		p.Finish(slug, m.Uploaded)
		p.Draft = draft
		return p, true
	})
	apiCfg.Overlay, apiCfg.MaxUpload = files, cfg.Overlay.MaxMB<<20
	enc := music.New(files, log)
	if enc.Available() {
		apiCfg.Changed = enc.Changed
	} else {
		log.Warn("no ffmpeg/ffprobe: music uploads under " + music.Sources + " are not converted")
		enc = nil
	}
	mux.Handle("/api/", api.New(apiCfg))
	mux.Handle("GET "+federation.Path, federation.Handler(serverKey, cfg.Origin, func() []ed25519.PublicKey {
		var keys []ed25519.PublicKey
		for _, p := range policy.Local(acl.Admin) {
			keys = append(keys, p.Key)
		}
		return keys
	}))
	mux.Handle("/", site)

	srv := &http.Server{
		Addr:              addr,
		Handler:           fromProxy(cfg.Proxy, logRequests(log, mux, record)),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug), // TLS handshake noise
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(cfg.Federation.Sites) > 0 {
		f := &federation.Refresher{Policy: policy, Refresh: cfg.Federation.Refresh, Log: log,
			Client: &http.Client{Timeout: 15 * time.Second}}
		for _, st := range cfg.Federation.Sites {
			key, _ := auth.ParsePublicKey(st.ServerKey)
			rules, _ := roles.Rules(st.Roles, st.Allow) // checked by config.Load
			f.Sites = append(f.Sites, federation.Site{Origin: st.Origin, ServerKey: key, Roles: st.Roles, Rules: rules})
		}
		go f.Run(ctx)
	}

	if enc != nil {
		go enc.Run(ctx)
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil && opts.AnyPort && errors.Is(err, syscall.EADDRINUSE) {
		host, _, _ := net.SplitHostPort(addr)
		ln, err = net.Listen("tcp", net.JoinHostPort(host, "0")) // a free port
	}
	if err != nil {
		return err
	}
	url := siteURL(ln.Addr(), cfg.PlainHTTP)
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", url, "upstream", upstream, "version", version)
		if cfg.PlainHTTP {
			errc <- srv.Serve(ln)
		} else {
			errc <- srv.ServeTLS(ln, "", "")
		}
	}()
	if opts.Ready != nil {
		opts.Ready(url)
	}

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// fromProxy takes the visitor's address and country from the headers the proxy in front of
// the site adds (config proxy), if set: the address becomes the request's RemoteAddr, the
// country api.CountryHeader. A country header a visitor sends is dropped either way.
func fromProxy(p config.Proxy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		country := ""
		if p.CountryHeader != "" {
			country = r.Header.Get(p.CountryHeader)
		}
		r.Header.Del(api.CountryHeader)
		if country != "" {
			r.Header.Set(api.CountryHeader, country)
		}
		if p.IPHeader != "" {
			if ip := net.ParseIP(strings.TrimSpace(r.Header.Get(p.IPHeader))); ip != nil {
				r.RemoteAddr = net.JoinHostPort(ip.String(), "0")
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requestKind is how the request log files a finished request, or "" to leave it out: what
// the site's own pages ask and are expected to be refused (a visitor's whoami, the comments
// of a post while they're off) isn't kept, probes always are.
func requestKind(r *http.Request, status int) string {
	kind := analytics.Kind(r.URL.Path, status)
	if kind == "" || kind == "probe" {
		return kind
	}
	if r.Header.Get("X-Site-Browser") != "" ||
		(status == http.StatusNotFound && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/comments")) {
		return ""
	}
	return kind
}

func logRequests(log *slog.Logger, next http.Handler, record func(*http.Request, int)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if upload(r) { // big bodies on slow links: past ReadTimeout and WriteTimeout
			rc := http.NewResponseController(w)
			rc.SetReadDeadline(start.Add(uploadTimeout))
			rc.SetWriteDeadline(start.Add(uploadTimeout + time.Minute))
		}
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration", time.Since(start),
			"client", clientIP(r),
		)
		if record != nil {
			record(r, rec.status)
		}
	})
}

const uploadTimeout = 15 * time.Minute

// upload reports whether r may carry a large body: a file upload, or a sealed one.
func upload(r *http.Request) bool {
	return (r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, "/api/files/")) ||
		(r.Method == http.MethodPost && r.URL.Path == "/api/sealed")
}

// clientIP is the visitor's address (set from the proxy's header by fromProxy), without the port.
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host // without the port: one client, however many connections
	}
	return r.RemoteAddr
}

// loadCert reads the configured pair, or with none configured makes a
// self-signed one that lives only in memory for this run.
func loadCert(log *slog.Logger, c config.TLS) (tls.Certificate, error) {
	if c.Generate() {
		der, key, err := keys.SelfSigned(keys.CertHosts, 30*24*time.Hour)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("tls: %w", err)
		}
		log.Warn("no tls.cert/tls.key: using an in-memory self-signed cert (development only)",
			"hosts", keys.CertHosts, "sha256", fmt.Sprintf("%X", sha256.Sum256(der)))
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
	}
	crt, err := config.ReadPEM(c.Cert)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tls.cert: %w", err)
	}
	key, err := config.ReadPEM(c.Key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("tls.key: %w", err)
	}
	cert, err := tls.X509KeyPair(crt, key)
	if err != nil {
		return cert, fmt.Errorf("tls: %w", err)
	}
	return cert, nil
}

// initDataDir makes, on first start, the files cfg expects in data_dir that don't exist yet:
// the TLS pair and the server key (settings pointing elsewhere are left alone).
// settingsDefaults are config.yaml's values for what the admin panel can change, brought
// into the ranges it allows.
func settingsDefaults(cfg config.Config) settings.Settings {
	clamp := func(v, lo, hi int64) int64 { return max(lo, min(hi, v)) }
	keep := int64(cfg.Analytics.KeepDays)
	if keep <= 0 {
		keep = 90
	}
	origins := []string{}
	for _, o := range cfg.Analytics.Origins {
		if o = strings.TrimRight(o, "/"); settings.Origin(o) {
			origins = append(origins, o)
		}
	}
	return settings.Settings{
		Comments:          !cfg.Comments.Off,
		CommentCheck:      "off",
		CommentWorkBits:   18,
		RequestLog:        true,
		Analytics:         !cfg.Analytics.Off,
		AnalyticsKeepDays: int(clamp(keep, 1, 3650)),
		AnalyticsOrigins:  origins,
		Traps:             []string{},
		UploadMaxMB:       clamp(cfg.Overlay.MaxMB, 1, 90),
		CacheSeconds:      int(clamp(int64(cfg.Cache.TTL/time.Second), 0, 86400)),
		CacheMaxMB:        clamp(cfg.Cache.MaxMB, 1, 4096),
		LoginHours:        int(clamp(int64(cfg.API.LoginTTL/time.Hour), 1, 720)),
	}
}

func initDataDir(log *slog.Logger, cfg config.Config) error {
	d := cfg.DataDir
	if d == "" {
		return nil
	}
	missing := func(p string) bool { _, err := os.Stat(p); return errors.Is(err, fs.ErrNotExist) }
	if crt, kp := cfg.TLS.Cert, cfg.TLS.Key; crt == filepath.Join(d, "tls", "site.crt") && missing(crt) && missing(kp) {
		if err := keys.WriteCert(crt, kp, keys.CertHosts, 825*24*time.Hour); err != nil {
			return fmt.Errorf("data_dir: %w", err)
		}
		log.Info("generated tls cert", "cert", crt, "hosts", keys.CertHosts)
	}
	if p := cfg.API.ServerKey; p == filepath.Join(d, "server.key") && missing(p) {
		if _, err := keys.Write(p); err != nil {
			return fmt.Errorf("data_dir: %w", err)
		}
		log.Info("generated server key", "path", p)
	}
	return nil
}

// loadServerKey reads the response-signing key (a path or inline PEM), or makes one in memory for this run.
func loadServerKey(log *slog.Logger, v string) (ed25519.PrivateKey, error) {
	if v == "" {
		_, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		log.Warn("no api.server_key: using a new in-memory server key (development only)",
			"server_key", auth.FormatPublicKey(key.Public().(ed25519.PublicKey)))
		return key, nil
	}
	b, err := config.ReadPEM(v)
	if err != nil {
		return nil, fmt.Errorf("api.server_key: %w", err)
	}
	key, err := keys.Parse(b, "api.server_key")
	if err != nil {
		return nil, err
	}
	log.Info("server key loaded", "server_key", auth.FormatPublicKey(key.Public().(ed25519.PublicKey)))
	return key, nil
}

// Health checks /api/health on cfg's port and returns an exit code (0 healthy, 1 not).
// It trusts only the server's own certificate (which must cover 127.0.0.1); an
// in-memory cert can't be read, so then it skips verification (localhost only).
func Health(cfg config.Config) int {
	_, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return 1
	}
	tc := &tls.Config{InsecureSkipVerify: cfg.TLS.Generate()}
	if !cfg.TLS.Generate() {
		pem, err := config.ReadPEM(cfg.TLS.Cert)
		if err != nil {
			return 1
		}
		tc.RootCAs = x509.NewCertPool()
		tc.RootCAs.AppendCertsFromPEM(pem)
	}
	c := &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: tc},
	}
	resp, err := c.Get("https://127.0.0.1:" + port + "/api/health")
	if err != nil {
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

// siteURL is how to reach a listener: localhost for the loopback (browsers treat
// http://localhost as secure, so sign-in cookies work without https).
func siteURL(a net.Addr, plain bool) string {
	host, port, _ := net.SplitHostPort(a.String())
	if ip := net.ParseIP(host); ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		host = "localhost"
	}
	scheme := "https"
	if plain {
		scheme = "http"
	}
	return scheme + "://" + net.JoinHostPort(host, port)
}

// webApp serves the built app: its files, a folder's index.html, else its 404.html.
func webApp(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "."
		}
		st, err := fs.Stat(fsys, name)
		if err == nil && st.IsDir() {
			_, err = fs.Stat(fsys, path.Join(name, "index.html"))
		}
		if err != nil {
			page, rerr := fs.ReadFile(fsys, "404.html")
			if rerr != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusNotFound)
			w.Write(page)
			return
		}
		if strings.HasPrefix(name, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // names carry a hash
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}
