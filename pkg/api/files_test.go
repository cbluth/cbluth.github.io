package api

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/overlay"
)

func TestFiles(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	store, _ := overlay.Open("")
	h := New(Config{Verifier: auth.NewVerifier([]ed25519.PublicKey{pub}, time.Minute), Overlay: store, MaxUpload: 2 << 20})

	do := func(method, path, ctype string, body []byte, signed bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		if ctype != "" {
			r.Header.Set("Content-Type", ctype)
		}
		if signed {
			auth.Sign(r, body, priv, time.Now())
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}

	big := bytes.Repeat([]byte("x"), 1500<<10) // over the 1 MiB default, under MaxUpload
	if rec := do("PUT", "/api/files/cv.pdf", "", big, true); rec.Code != 201 {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	if rec := do("PUT", "/api/files/x", "", big, false); rec.Code != 401 {
		t.Fatalf("unsigned put: %d", rec.Code)
	}
	if rec := do("PUT", "/api/files/huge", "", bytes.Repeat([]byte("x"), 3<<20), true); rec.Code != 413 {
		t.Fatalf("too large: %d", rec.Code)
	}
	if rec := do("PUT", "/api/files/api/x", "", []byte("x"), true); rec.Code != 400 {
		t.Fatalf("bad path: %d", rec.Code)
	}
	if rec := do("POST", "/api/whoami", "application/json", big, true); rec.Code != 413 {
		t.Fatalf("other routes keep the 1 MiB limit: %d", rec.Code)
	}

	rec := do("GET", "/api/files", "", nil, true)
	var list struct{ Files []overlay.Meta }
	json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Files) != 1 || list.Files[0].Path != "/cv.pdf" || list.Files[0].Type != "application/pdf" || list.Files[0].Size != int64(len(big)) {
		t.Fatalf("list: %s", rec.Body)
	}

	sha := list.Files[0].SHA256

	// read
	if rec := do("GET", "/api/files/cv.pdf", "", nil, true); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), big) || rec.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("get: %d %v", rec.Code, rec.Header())
	}
	if rec := do("GET", "/api/files/cv.pdf?meta", "", nil, true); rec.Code != 200 || !strings.Contains(rec.Body.String(), sha) {
		t.Fatalf("meta: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/files/nope", "", nil, true); rec.Code != 404 {
		t.Fatalf("get missing: %d", rec.Code)
	}

	// conditions
	for _, c := range []struct {
		method, path string
		body         []byte
		want         int
	}{
		{"PUT", "/api/files/cv.pdf?new", []byte("x"), 409},
		{"PUT", "/api/files/cv.pdf?if=000000000000", []byte("x"), 412},
		{"PUT", "/api/files/cv.pdf?if=" + sha[:8], []byte("x"), 412}, // too short
		{"PUT", "/api/files/other?if=" + sha[:12], []byte("x"), 404},
		{"PUT", "/api/files/cv.pdf?if=" + sha[:12], big, 200},
		{"PUT", "/api/files/new.txt?new", []byte("x"), 201},
		{"DELETE", "/api/files/new.txt?if=000000000000", nil, 412},
	} {
		if rec := do(c.method, c.path, "", c.body, true); rec.Code != c.want {
			t.Fatalf("%s %s: %d, want %d (%s)", c.method, c.path, rec.Code, c.want, rec.Body)
		}
	}

	// rename and retype
	if rec := do("PATCH", "/api/files/cv.pdf", "application/json", []byte(`{"path":"/new.txt"}`), true); rec.Code != 409 {
		t.Fatalf("mv onto existing: %d", rec.Code)
	}
	if rec := do("PATCH", "/api/files/cv.pdf?if="+sha[:12], "application/json", []byte(`{"path":"/docs/cv.pdf","type":"application/x-pdf"}`), true); rec.Code != 200 {
		t.Fatalf("mv: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/files/docs/cv.pdf", "", nil, true); rec.Code != 200 || rec.Header().Get("Content-Type") != "application/x-pdf" || !bytes.Equal(rec.Body.Bytes(), big) {
		t.Fatalf("after mv: %d %v", rec.Code, rec.Header())
	}
	if rec := do("GET", "/api/files?prefix=/docs/", "", nil, true); strings.Count(rec.Body.String(), `"path"`) != 1 {
		t.Fatalf("prefix list: %s", rec.Body)
	}
	if rec := do("PATCH", "/api/files/docs/cv.pdf", "application/json", []byte(`{}`), true); rec.Code != 400 {
		t.Fatalf("empty patch: %d", rec.Code)
	}
	if rec := do("PATCH", "/api/files/docs/cv.pdf", "application/json", []byte(`{"path":"/cv.pdf","pinned":true}`), true); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"pinned":true`) {
		t.Fatalf("move and pin: %d %s", rec.Code, rec.Body)
	}
	if rec := do("PATCH", "/api/files?folder=/docs/", "application/json", []byte(`{"pinned":true}`), true); rec.Code != 200 || !strings.Contains(rec.Body.String(), `["/docs/"]`) {
		t.Fatalf("pin folder: %d %s", rec.Code, rec.Body)
	}
	if rec := do("GET", "/api/files", "", nil, true); !strings.Contains(rec.Body.String(), `"pinned_folders":["/docs/"]`) {
		t.Fatalf("list with pinned folders: %s", rec.Body)
	}
	if rec := do("PATCH", "/api/files?folder=/", "application/json", []byte(`{"pinned":true}`), true); rec.Code != 400 {
		t.Fatalf("pin root: %d", rec.Code)
	}
	if rec := do("PATCH", "/api/files/cv.pdf", "application/json", []byte(`{"pinned":false}`), true); rec.Code != 200 || strings.Contains(rec.Body.String(), `"pinned"`) {
		t.Fatalf("unpin: %d %s", rec.Code, rec.Body)
	}

	if rec := do("DELETE", "/api/files/cv.pdf", "", nil, true); rec.Code != 200 {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec := do("DELETE", "/api/files/cv.pdf", "", nil, true); rec.Code != 404 || !strings.Contains(rec.Body.String(), "no such") {
		t.Fatalf("delete again: %d", rec.Code)
	}
}
