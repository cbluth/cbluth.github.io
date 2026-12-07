package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"cobin.io/pkg/overlay"
)

// Files under /api/files/<path> are served at /<path> in front of the proxied site.
//
//	GET    /api/files?prefix=/img/   list
//	GET    /api/files/<path>         contents (?meta: metadata as JSON)
//	PUT    /api/files/<path>         create or replace; type from Content-Type, else the extension
//	PATCH  /api/files/<path>         {"path": new path, "type": new type, "pinned": bool}, any of them
//	PATCH  /api/files?folder=/docs/  {"pinned": bool}: the folder's files, now and later, stay
//	                                 in the overlay (porch files pull and prune skip them)
//
// The list has the pinned folders too: {"files": [...], "pinned_folders": ["/docs/"]}.
//	DELETE /api/files/<path>
//
// Conditions go in the query, which plain signed requests sign (headers like
// If-Match they don't): ?new = only if it doesn't exist, ?if=SHA = only if the
// file's sha256 starts with SHA (12+ hex chars; its ETag works too).
// A CDN in front of the site may still serve its cached copy of <path> until purged.

func (s *server) files(w http.ResponseWriter) bool {
	if s.cfg.Overlay == nil {
		writeError(w, http.StatusServiceUnavailable, "overlay not enabled")
		return false
	}
	return true
}

func cond(r *http.Request) overlay.Cond {
	q := r.URL.Query()
	return overlay.Cond{New: q.Has("new"), If: q.Get("if")}
}

// fileError maps overlay errors to statuses.
func fileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, overlay.ErrPath):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, overlay.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, overlay.ErrExists):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, overlay.ErrChanged):
		writeError(w, http.StatusPreconditionFailed, err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "storage failed")
	}
}

func (s *server) listFiles(w http.ResponseWriter, r *http.Request) {
	if !s.files(w) {
		return
	}
	o := s.cfg.Overlay
	writeJSON(w, http.StatusOK, map[string]any{
		"files":          o.List(r.URL.Query().Get("prefix")),
		"pinned_folders": o.PinnedFolders(),
	})
}

func (s *server) pinFolder(w http.ResponseWriter, r *http.Request) {
	if !s.files(w) {
		return
	}
	var in struct {
		Pinned *bool `json:"pinned"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Pinned == nil {
		writeError(w, http.StatusBadRequest, `want ?folder=/docs/ and {"pinned": true}`)
		return
	}
	list, err := s.cfg.Overlay.PinFolder(r.URL.Query().Get("folder"), *in.Pinned)
	if err != nil {
		fileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pinned_folders": list})
}

func (s *server) getFile(w http.ResponseWriter, r *http.Request) {
	if !s.files(w) {
		return
	}
	m, rd, err := s.cfg.Overlay.Get("/" + r.PathValue("path"))
	if err != nil {
		fileError(w, err)
		return
	}
	defer rd.Close()
	if r.URL.Query().Has("meta") {
		writeJSON(w, http.StatusOK, m)
		return
	}
	h := w.Header()
	h.Set("Content-Type", m.Type)
	h.Set("ETag", m.ETag())
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	io.Copy(w, rd)
}

func (s *server) putFile(w http.ResponseWriter, r *http.Request) {
	if !s.files(w) {
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, s.maxUpload()+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read failed")
		return
	}
	if int64(len(data)) > s.maxUpload() {
		writeError(w, http.StatusRequestEntityTooLarge, "file too large")
		return
	}
	m, created, err := s.cfg.Overlay.PutIf("/"+r.PathValue("path"), r.Header.Get("Content-Type"), data, cond(r))
	if err != nil {
		fileError(w, err)
		return
	}
	s.changed(m.Path)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, m)
}

func (s *server) patchFile(w http.ResponseWriter, r *http.Request) {
	if !s.files(w) {
		return
	}
	var in struct {
		Path   string `json:"path"`
		Type   string `json:"type"`
		Pinned *bool  `json:"pinned"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || (in.Path == "" && in.Type == "" && in.Pinned == nil) {
		writeError(w, http.StatusBadRequest, `want {"path": "/new", "type": "...", "pinned": true} (any of them)`)
		return
	}
	p, c := "/"+r.PathValue("path"), cond(r)
	var m overlay.Meta
	var err error
	if in.Path != "" || in.Type != "" {
		if m, err = s.cfg.Overlay.Move(p, in.Path, in.Type, c); err == nil {
			s.changed(p)
			s.changed(m.Path)
			c = overlay.Cond{If: m.SHA256}
		}
	}
	if err == nil && in.Pinned != nil {
		if m.Path != "" {
			p = m.Path
		}
		m, err = s.cfg.Overlay.Pin(p, *in.Pinned, c)
	}
	if err != nil {
		fileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *server) deleteFile(w http.ResponseWriter, r *http.Request) {
	if !s.files(w) {
		return
	}
	if err := s.cfg.Overlay.DeleteIf("/"+r.PathValue("path"), cond(r)); err != nil {
		fileError(w, err)
		return
	}
	s.changed("/" + r.PathValue("path"))
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func (s *server) changed(p string) {
	if s.cfg.Changed != nil {
		s.cfg.Changed(p)
	}
}
