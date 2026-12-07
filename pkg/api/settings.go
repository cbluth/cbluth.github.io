package api

// Settings the admin changes from the browser (pkg/settings):
//
//	GET   /api/settings  (signed): {settings, defaults, changed}
//	PATCH /api/settings  (signed) {"name": value, ...}: change them; null goes back to the default

import (
	"encoding/json"
	"net/http"
	"slices"

	"cobin.io/pkg/settings"
)

func (s *server) getSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.cfg.Settings.View())
}

func (s *server) patchSettings(w http.ResponseWriter, r *http.Request) {
	var patch map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil || len(patch) == 0 {
		writeError(w, http.StatusBadRequest, `want {"setting": value, ...}`)
		return
	}
	if _, err := s.cfg.Settings.Update(patch); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Settings.View())
}

// live is the settings now, or nil without a settings store.
func (s *server) live() *settings.Settings {
	if s.cfg.Settings == nil {
		return nil
	}
	v := s.cfg.Settings.Get()
	return &v
}

// maxUpload is the largest file /api/files takes, in bytes.
func (s *server) maxUpload() int64 {
	if v := s.live(); v != nil {
		return v.UploadMaxMB << 20
	}
	return s.cfg.MaxUpload
}

func (s *server) commentsOn() bool {
	v := s.live()
	return s.cfg.Comments != nil && (v == nil || v.Comments)
}

func (s *server) analyticsOn() bool {
	v := s.live()
	return v == nil || v.Analytics
}

// analyticsOrigins are the other sites that may send analytics here.
func (s *server) analyticsOrigins() []string {
	if v := s.live(); v != nil {
		return append(slices.Clip(s.cfg.AnalyticsOrigins), v.AnalyticsOrigins...)
	}
	return s.cfg.AnalyticsOrigins
}
