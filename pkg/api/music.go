package api

// GET /api/music (public): the converted tracks (pkg/music), for the page's #!/music
// player. The originals, under /private/music/, are never served.
// PATCH /api/music/{id} (signed): {"title", "artist", "album", "credit", "cover": bool},
// each optional, edits a track (music.Edit).

import (
	"encoding/json"
	"errors"
	"net/http"

	"cobin.io/pkg/music"
)

type track struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Title    string  `json:"title,omitempty"`
	Artist   string  `json:"artist,omitempty"`
	Album    string  `json:"album,omitempty"`
	Credit   string  `json:"credit,omitempty"`
	Duration float64 `json:"duration,omitempty"`
	URL      string  `json:"url"`
	Cover    string  `json:"cover,omitempty"`
}

func (s *server) listMusic(w http.ResponseWriter, r *http.Request) {
	out := []track{}
	for _, t := range music.Tracks(s.cfg.Overlay) {
		out = append(out, s.track(t))
	}
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, map[string]any{"tracks": out})
}

func (s *server) track(t music.Track) track {
	x := track{ID: t.ID, Name: t.Name, Title: t.Title, Artist: t.Artist, Album: t.Album,
		Credit: t.Credit, Duration: t.Duration, URL: t.URL()}
	if t.Cover {
		x.Cover = t.CoverURL()
		if m, rd, err := s.cfg.Overlay.Get(x.Cover); err == nil { // a new cover, a new URL (it's cached)
			rd.Close()
			x.Cover += "?v=" + m.SHA256[:8]
		}
	}
	return x
}

func (s *server) editMusic(w http.ResponseWriter, r *http.Request) {
	var c music.Changes
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeError(w, http.StatusBadRequest, `want {"title", "artist", "album", "credit": "...", "cover": bool} (any)`)
		return
	}
	t, err := music.Edit(s.cfg.Overlay, r.PathValue("id"), c)
	switch {
	case errors.Is(err, music.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
	default:
		writeJSON(w, http.StatusOK, s.track(t))
	}
}
