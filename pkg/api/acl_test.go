package api

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/acl"
	"cobin.io/pkg/auth"
	"cobin.io/pkg/session"
)

func TestACL(t *testing.T) {
	adminPub, adminKey, _ := ed25519.GenerateKey(rand.Reader)
	readerPub, readerKey, _ := ed25519.GenerateKey(rand.Reader)
	_, strangerKey, _ := ed25519.GenerateKey(rand.Reader)
	roles, _ := acl.ParseRoles(map[string][]string{"reader": {"GET /api/whoami"}})
	adminRules, _ := roles.Rules([]string{acl.Admin}, nil)
	readerRules, _ := roles.Rules([]string{"reader"}, nil)
	policy := acl.NewPolicy([]*acl.Principal{
		{Key: adminPub, Label: "me", Roles: []string{acl.Admin}, Rules: adminRules},
		{Key: readerPub, Label: "ro", Roles: []string{"reader"}, Rules: readerRules},
	})
	h := New(Config{
		Verifier: auth.NewVerifierFunc(policy.Keys, time.Minute), Policy: policy,
		Sessions: session.NewStore(time.Minute, 100, 10), PurgeCache: func() int { return 0 },
	})
	do := func(key ed25519.PrivateKey, method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://cobin.io"+path, nil)
		auth.Sign(r, nil, key, time.Now())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	for _, c := range []struct {
		key          ed25519.PrivateKey
		method, path string
		want         int
	}{
		{adminKey, "POST", "/api/cache/purge", 200},
		{readerKey, "GET", "/api/whoami", 200},
		{readerKey, "POST", "/api/cache/purge", 403},
		{readerKey, "GET", "/api/files", 403},
		{strangerKey, "GET", "/api/whoami", 401}, // not a known key: the signature doesn't verify
	} {
		if rec := do(c.key, c.method, c.path); rec.Code != c.want {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
	if rec := do(adminKey, "GET", "/api/whoami"); !strings.Contains(rec.Body.String(), `"name":"me"`) {
		t.Errorf("whoami: %s", rec.Body)
	}

	// a reader's session: the handshake is allowed, each sealed request is checked on its own
	cpriv, _ := session.NewKey()
	body, _ := json.Marshal(map[string]string{"client_pub": base64.StdEncoding.EncodeToString(cpriv.PublicKey().Bytes())})
	hs := httptest.NewRequest("POST", "https://cobin.io/api/session", bytes.NewReader(body))
	hs.Header.Set("Content-Type", "application/json")
	auth.Sign(hs, body, readerKey, time.Now())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, hs)
	if rec.Code != 200 {
		t.Fatalf("handshake: %d %s", rec.Code, rec.Body)
	}
	var reply struct {
		Session   string `json:"session"`
		ServerPub []byte `json:"server_pub"`
	}
	json.Unmarshal(rec.Body.Bytes(), &reply)
	c, err := session.Finish(cpriv, session.Transcript{Origin: "https://cobin.io", Nonce: hs.Header.Get(auth.HeaderNonce),
		ClientID: readerPub, ClientPub: cpriv.PublicKey().Bytes(), ServerPub: reply.ServerPub, ID: reply.Session})
	if err != nil {
		t.Fatal(err)
	}
	sealed := func(method, uri string) int {
		pt, _ := json.Marshal(session.Request{Method: method, URI: uri})
		ctr, msg := c.Seal(pt)
		r := httptest.NewRequest("POST", "https://cobin.io/api/sealed", bytes.NewReader(msg))
		r.Header.Set(session.HeaderID, reply.Session)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		out, err := c.Open(ctr, rec.Body.Bytes())
		if err != nil {
			t.Fatalf("open: %v (%d)", err, rec.Code)
		}
		var resp session.Response
		json.Unmarshal(out, &resp)
		return resp.Status
	}
	if got := sealed("GET", "/api/whoami"); got != 200 {
		t.Errorf("sealed whoami: %d", got)
	}
	if got := sealed("POST", "/api/cache/purge"); got != 403 {
		t.Errorf("sealed purge: %d", got)
	}
}
