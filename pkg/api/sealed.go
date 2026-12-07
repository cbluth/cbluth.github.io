package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"cobin.io/pkg/auth"
	"cobin.io/pkg/session"
)

type sealedKey struct{}

// sealedRequest reports whether r was decrypted from a session (set only by s.sealed).
func sealedRequest(r *http.Request) bool {
	v, _ := r.Context().Value(sealedKey{}).(bool)
	return v
}

// newSession: body {"client_pub": base64 X25519}; reply {"session", "server_pub", "expires"}.
// The reply's server signature binds server_pub to the request's nonce.
func (s *server) newSession(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "sessions not enabled")
		return
	}
	if sealedRequest(r) {
		writeError(w, http.StatusBadRequest, "start sessions outside a session")
		return
	}
	var in struct {
		ClientPub string `json:"client_pub"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "want {\"client_pub\": base64 X25519 key}")
		return
	}
	pub, err := base64.StdEncoding.DecodeString(in.ClientPub)
	if err != nil || len(pub) != 32 {
		writeError(w, http.StatusBadRequest, "client_pub: want base64 of 32 bytes")
		return
	}
	id, serverPub, expires, err := s.cfg.Sessions.Accept(auth.RequestOrigin(r), r.Header.Get(auth.HeaderNonce), signerFrom(r), pub)
	if err != nil {
		writeError(w, http.StatusBadRequest, "handshake failed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"session":    id,
		"server_pub": base64.StdEncoding.EncodeToString(serverPub),
		"expires":    expires.Unix(),
	})
}

// sealed decrypts a request, runs it through the API as the session's client,
// and returns the response encrypted. The outer request needs no signature:
// only the session's client has its keys.
func (s *server) sealed(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Sessions == nil {
		writeError(w, http.StatusServiceUnavailable, "sessions not enabled")
		return
	}
	if !s.cfg.Sessions.Has(r.Header.Get(session.HeaderID)) {
		writeError(w, http.StatusUnauthorized, session.ErrUnknown.Error())
		return
	}
	msg, err := io.ReadAll(io.LimitReader(r.Body, session.MaxMessage+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read failed")
		return
	}
	sess, ctr, pt, err := s.cfg.Sessions.Open(r.Header.Get(session.HeaderID), msg)
	switch {
	case errors.Is(err, session.ErrUnknown):
		writeError(w, http.StatusUnauthorized, err.Error()) // client starts a new session
		return
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var in session.Request
	if err := json.Unmarshal(pt, &in); err != nil || !strings.HasPrefix(in.URI, "/api/") ||
		strings.HasPrefix(in.URI, "/api/sealed") || strings.HasPrefix(in.URI, "/api/session") {
		s.cfg.Sessions.End(sess.ID)
		writeError(w, http.StatusBadRequest, "invalid sealed request")
		return
	}
	ctx := context.WithValue(withSigner(r.Context(), sess.ClientKey), sealedKey{}, true)
	inner, err := http.NewRequestWithContext(ctx, in.Method, in.URI, bytes.NewReader(in.Body))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid sealed request")
		return
	}
	inner.Header = in.Header
	if inner.Header == nil {
		inner.Header = http.Header{}
	}
	inner.Host, inner.TLS, inner.RemoteAddr = r.Host, r.TLS, r.RemoteAddr
	inner.RequestURI = in.URI

	buf := &bufferedWriter{header: http.Header{}, status: http.StatusOK}
	s.mux.ServeHTTP(buf, inner)
	body := buf.body.Bytes()
	if inner.Method == http.MethodHead {
		body = nil
	}
	out, err := json.Marshal(session.Response{Status: buf.status, Header: buf.header, Body: body})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "encode failed")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	w.Write(sess.Seal(ctr, out))
}
