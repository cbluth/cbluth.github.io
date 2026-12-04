// Package client makes Ed25519-signed /api/ requests and verifies the signed responses.
//
// The signature covers the method, host, path+query, Content-Type and body (pkg/auth).
// Requests go through an end-to-end encrypted session by default (pkg/session):
// a signed handshake, then the request sealed; Options.Plain sends the signed request as is.
// Every response must be signed by the server's key, trusted for that origin (pkg/trust).
package client

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/keys"
	"cobin.io/pkg/overlay"
	"cobin.io/pkg/session"
	"cobin.io/pkg/trust"
)

// Options configure a Conn.
type Options struct {
	KeyPath  string // private key (PKCS#8 PEM)
	URL      string // site base URL, for API paths
	Verbose  bool   // session and response status to stderr
	CACert   string // extra trusted TLS cert
	Insecure bool   // skip TLS verification (dev server's in-memory cert)
	Plain    bool   // signed requests as is, not in a session
	Trust    trust.Options
}

// Conn sends signed (by default sealed) requests and verifies the responses.
// Sealed requests share one session for the life of the Conn.
type Conn struct {
	Options
	key    ed25519.PrivateKey
	client *http.Client
	sess   *session.Client
}

// Open loads the key and sets up HTTPS.
func Open(o Options) (*Conn, error) {
	key, err := keys.Load(o.KeyPath)
	if err != nil {
		return nil, err
	}
	client, err := HTTPClient(o.CACert, o.Insecure)
	if err != nil {
		return nil, err
	}
	return &Conn{Options: o, key: key, client: client}, nil
}

// Result is a verified (and, if sealed, decrypted) response.
type Result struct {
	Status int
	Header http.Header
	Body   []byte
	Sealed bool
}

func (r *Result) String() string {
	s := fmt.Sprintf("%d %s", r.Status, http.StatusText(r.Status))
	if r.Sealed {
		s += " (sealed)"
	}
	return s
}

// Err is an error for 4xx/5xx, with the API's {"error": ...} message if there is one.
func (r *Result) Err() error {
	if r.Status < 400 {
		return nil
	}
	var e struct{ Error string }
	if json.Unmarshal(r.Body, &e) == nil && e.Error != "" {
		return fmt.Errorf("%s: %s", r, e.Error)
	}
	return errors.New(r.String())
}

// Do sends method target (an https URL) with body, signed with c's key.
func (c *Conn) Do(method, target string, body []byte, contentType string) (*Result, error) {
	if !strings.HasPrefix(strings.ToLower(target), "https://") {
		return nil, errors.New("URL must be https://")
	}
	req, err := http.NewRequest(method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if len(body) > 0 && contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.Plain {
		if err := auth.Sign(req, body, c.key, time.Now()); err != nil {
			return nil, err
		}
		resp, rb, err := c.doVerified(req)
		if err != nil {
			return nil, err
		}
		return c.log(&Result{Status: resp.StatusCode, Header: resp.Header, Body: rb}), nil
	}
	return c.sealed(req, body)
}

// Call is Do, with 4xx/5xx as an error.
func (c *Conn) Call(method, target string, body []byte, contentType string) (*Result, error) {
	r, err := c.Do(method, target, body, contentType)
	if err != nil {
		return nil, err
	}
	return r, r.Err()
}

func (c *Conn) log(r *Result) *Result {
	if c.Verbose {
		fmt.Fprintln(os.Stderr, r)
	}
	return r
}

// sealed sends req's method, path, Content-Type and body encrypted in c's session
// (started on first use, restarted once if the server has dropped it).
func (c *Conn) sealed(req *http.Request, body []byte) (*Result, error) {
	origin := auth.ClientOrigin(req)
	inner := session.Request{Method: req.Method, URI: req.URL.RequestURI(), Body: body}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		inner.Header = http.Header{"Content-Type": {ct}}
	}
	pt, err := json.Marshal(inner)
	if err != nil {
		return nil, err
	}

	for attempt := 0; ; attempt++ {
		if c.sess == nil {
			sess, err := c.startSession(origin)
			if err != nil {
				return nil, err
			}
			if c.Verbose {
				fmt.Fprintln(os.Stderr, "session", sess.ID)
			}
			c.sess = sess
		}
		sess := c.sess
		ctr, msg := sess.Seal(pt)
		out, err := http.NewRequest("POST", origin+"/api/sealed", bytes.NewReader(msg))
		if err != nil {
			return nil, err
		}
		out.Header.Set("Content-Type", "application/octet-stream")
		out.Header.Set(session.HeaderID, sess.ID)
		out.Header.Set(auth.HeaderNonce, randomHex(16)) // binds the outer response signature
		resp, rb, err := c.doVerified(out)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			c.sess = nil // session gone (expired, used up, server restarted): start another, once
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("sealed request: %s: %s", resp.Status, bytes.TrimSpace(rb))
		}
		plain, err := sess.Open(ctr, rb)
		if err != nil {
			return nil, fmt.Errorf("sealed response: %w", err)
		}
		var r session.Response
		if err := json.Unmarshal(plain, &r); err != nil {
			return nil, fmt.Errorf("sealed response: %w", err)
		}
		return c.log(&Result{Status: r.Status, Header: r.Header, Body: r.Body, Sealed: true}), nil
	}
}

// startSession does the handshake: a signed POST /api/session with a one-time
// X25519 key, answered with the server's one-time key under its trusted signature.
func (c *Conn) startSession(origin string) (*session.Client, error) {
	priv, err := session.NewKey()
	if err != nil {
		return nil, err
	}
	body, _ := json.Marshal(map[string]string{"client_pub": base64.StdEncoding.EncodeToString(priv.PublicKey().Bytes())})
	req, err := http.NewRequest("POST", origin+"/api/session", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if err := auth.Sign(req, body, c.key, time.Now()); err != nil {
		return nil, err
	}
	resp, rb, err := c.doVerified(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("start session: %s: %s", resp.Status, bytes.TrimSpace(rb))
	}
	var reply struct {
		Session   string `json:"session"`
		ServerPub []byte `json:"server_pub"`
	}
	if err := json.Unmarshal(rb, &reply); err != nil {
		return nil, fmt.Errorf("start session: %w", err)
	}
	return session.Finish(priv, session.Transcript{
		Origin: origin, Nonce: req.Header.Get(auth.HeaderNonce), ClientID: c.key.Public().(ed25519.PublicKey),
		ClientPub: priv.PublicKey().Bytes(), ServerPub: reply.ServerPub, ID: reply.Session,
	})
}

// doVerified sends req and returns the response only if it is signed by the
// server key trusted for its origin.
func (c *Conn) doVerified(req *http.Request) (*http.Response, []byte, error) {
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, nil, err
	}
	origin := auth.ClientOrigin(req)
	key, err := auth.VerifyResponse(resp, body, origin, req.Header.Get(auth.HeaderNonce))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w (%s, body not shown)", origin, err, resp.Status)
	}
	if err := trust.Check(origin, key, c.Trust); err != nil {
		return nil, nil, err
	}
	return resp, body, nil
}

// HTTPClient trusts the system roots plus cacert (if set), or nothing with insecure.
func HTTPClient(cacert string, insecure bool) (*http.Client, error) {
	client := &http.Client{Timeout: 60 * time.Second}
	switch {
	case insecure:
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	case cacert != "":
		roots, err := x509.SystemCertPool()
		if err != nil {
			roots = x509.NewCertPool()
		}
		pem, err := os.ReadFile(cacert)
		if err != nil {
			return nil, err
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("%s: no PEM certificates", cacert)
		}
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	}
	return client, nil
}

// APIURL joins base and an API path: "/whoami", "whoami" and "/api/whoami" all
// become base/api/whoami (the query is kept).
func APIURL(base, path string) string {
	path = "/" + strings.TrimPrefix(path, "/")
	if path != "/api" && !strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/api?") {
		path = "/api" + path
	}
	return strings.TrimRight(base, "/") + path
}

// FileURL is base/api/files/p (each segment escaped), with query.
func FileURL(base, p string, query url.Values) string {
	p = "/" + strings.TrimPrefix(p, "/")
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	u := APIURL(base, "/files"+strings.Join(segs, "/"))
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	return u
}

// ReadBody reads data (inline, or @file) and picks its Content-Type.
func ReadBody(data, ctype string) ([]byte, string, error) {
	if file, ok := strings.CutPrefix(data, "@"); ok {
		body, err := os.ReadFile(file)
		if ctype == "" {
			ctype = overlay.TypeByExtension(filepath.Ext(file)) // "" if unknown: the server guesses
		}
		return body, ctype, err
	}
	if ctype == "" && data != "" {
		ctype = "application/json"
	}
	return []byte(data), ctype, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}
