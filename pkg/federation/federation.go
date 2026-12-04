// Package federation lets sites trust each other's admins.
//
// Each site serves GET /.well-known/site.json: who it is (origin, server key) and its admin
// keys, signed with its server key and valid for a day:
//
//	{"doc": {"origin": "https://cobin.io", "server_key": "...", "admins": ["..."],
//	         "issued": 1764583200, "expires": 1764669600},
//	 "sig": base64(Ed25519(server key, "cobin-site-v1\n" + doc bytes as sent))}
//
// A site that lists another (config federation.sites: origin + pinned server key + roles)
// fetches its document, verifies it, and lets those admin keys sign requests here with the
// roles given. Refreshed periodically; a site whose document can't be fetched keeps its
// admins until the last good document expires.
package federation

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
)

const (
	// Path is where each site serves its document.
	Path = "/.well-known/site.json"
	// Scheme prefixes the signed bytes, so the signature means nothing elsewhere.
	Scheme = "cobin-site-v1"
	// Validity is how long a served document is good for.
	Validity = 24 * time.Hour
)

// Doc is what a site says about itself.
type Doc struct {
	Origin    string   `json:"origin"`
	ServerKey string   `json:"server_key"`
	Admins    []string `json:"admins"`
	Issued    int64    `json:"issued"`
	Expires   int64    `json:"expires"`
}

type envelope struct {
	Doc json.RawMessage `json:"doc"`
	Sig string          `json:"sig"`
}

func message(doc []byte) []byte { return append([]byte(Scheme+"\n"), doc...) }

// Sign encodes doc signed with key.
func Sign(doc Doc, key ed25519.PrivateKey) ([]byte, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	sig := ed25519.Sign(key, message(raw))
	return json.Marshal(envelope{Doc: raw, Sig: base64.StdEncoding.EncodeToString(sig)})
}

// Verify decodes a signed document and checks it: signed by its own server_key, which
// must equal pinned (if not nil), for origin (if not ""), and current at now.
func Verify(b []byte, origin string, pinned ed25519.PublicKey, now time.Time) (Doc, error) {
	var env envelope
	var doc Doc
	if err := json.Unmarshal(b, &env); err != nil {
		return doc, fmt.Errorf("site.json: %w", err)
	}
	if err := json.Unmarshal(env.Doc, &doc); err != nil {
		return doc, fmt.Errorf("site.json doc: %w", err)
	}
	key, err := auth.ParsePublicKey(doc.ServerKey)
	if err != nil {
		return doc, fmt.Errorf("site.json server_key: %w", err)
	}
	sig, err := base64.StdEncoding.DecodeString(env.Sig)
	if err != nil || !ed25519.Verify(key, message(env.Doc), sig) {
		return doc, errors.New("site.json: bad signature")
	}
	switch {
	case pinned != nil && !key.Equal(pinned):
		return doc, fmt.Errorf("site.json: server key %s, not the pinned %s", doc.ServerKey, auth.FormatPublicKey(pinned))
	case origin != "" && doc.Origin != origin:
		return doc, fmt.Errorf("site.json: for %s, not %s", doc.Origin, origin)
	case now.Unix() >= doc.Expires:
		return doc, errors.New("site.json: expired")
	case doc.Issued > now.Add(5*time.Minute).Unix():
		return doc, errors.New("site.json: issued in the future")
	}
	for _, a := range doc.Admins {
		if _, err := auth.ParsePublicKey(a); err != nil {
			return doc, fmt.Errorf("site.json admins: %w", err)
		}
	}
	return doc, nil
}

// Handler serves this site's document, signed with key. origin "" uses each request's own
// origin; admins is called per request.
func Handler(key ed25519.PrivateKey, origin string, admins func() []ed25519.PublicKey) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		o := origin
		if o == "" {
			o = auth.RequestOrigin(r)
		}
		now := time.Now()
		doc := Doc{
			Origin: o, ServerKey: auth.FormatPublicKey(key.Public().(ed25519.PublicKey)),
			Admins: []string{}, Issued: now.Unix(), Expires: now.Add(Validity).Unix(),
		}
		for _, k := range admins() {
			doc.Admins = append(doc.Admins, auth.FormatPublicKey(k))
		}
		b, err := Sign(doc, key)
		if err != nil {
			http.Error(w, "sign failed", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=300")
		w.Write(b)
	})
}

// Fetch gets and verifies origin's document (no redirects: the origin must serve it itself).
func Fetch(ctx context.Context, client *http.Client, origin string, pinned ed25519.PublicKey) (Doc, error) {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	req, err := http.NewRequestWithContext(ctx, "GET", origin+Path, nil)
	if err != nil {
		return Doc{}, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return Doc{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Doc{}, fmt.Errorf("%s%s: %s", origin, Path, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return Doc{}, err
	}
	return Verify(b, origin, pinned, time.Now())
}

// Site is a trusted site and what its admins may do here.
type Site struct {
	Origin    string
	ServerKey ed25519.PublicKey
	Roles     []string
	Rules     []acl.Rule
}

// Principals turns doc's admins into principals with site's rules.
func (s Site) Principals(doc Doc) []*acl.Principal {
	out := []*acl.Principal{}
	for _, a := range doc.Admins {
		k, _ := auth.ParsePublicKey(a) // checked by Verify
		out = append(out, &acl.Principal{Key: k, Site: s.Origin, Roles: s.Roles, Rules: s.Rules})
	}
	return out
}

// Refresher keeps each site's admins in policy, fetching every refresh.
type Refresher struct {
	Sites   []Site
	Policy  *acl.Policy
	Client  *http.Client
	Refresh time.Duration
	Log     *slog.Logger

	expires map[string]time.Time
}

// Run refreshes until ctx is done.
func (f *Refresher) Run(ctx context.Context) {
	f.expires = map[string]time.Time{}
	if f.Refresh <= 0 {
		f.Refresh = 10 * time.Minute
	}
	for {
		for _, s := range f.Sites {
			f.refresh(ctx, s)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(f.Refresh):
		}
	}
}

func (f *Refresher) refresh(ctx context.Context, s Site) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	doc, err := Fetch(ctx, f.Client, s.Origin, s.ServerKey)
	if err != nil {
		if exp, ok := f.expires[s.Origin]; ok && time.Now().After(exp) {
			f.Policy.SetSite(s.Origin, nil)
			delete(f.expires, s.Origin)
			f.Log.Warn("federated site dropped: document expired", "site", s.Origin, "err", err)
			return
		}
		f.Log.Warn("federated site not refreshed", "site", s.Origin, "err", err)
		return
	}
	f.Policy.SetSite(s.Origin, s.Principals(doc))
	f.expires[s.Origin] = time.Unix(doc.Expires, 0)
	f.Log.Info("federated site refreshed", "site", s.Origin, "admins", len(doc.Admins), "roles", s.Roles)
}
