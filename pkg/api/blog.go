package api

// GET /api/blog (public): the posts in the overlay, newest first, for the
// page's #!/blog view, and the slugs of its unlisted (draft) posts, which the page
// leaves out even if a deployed copy is listed. GET /api/blog/drafts (signed): the
// unlisted posts in full, for the admin. See pkg/blog for the format.

import (
	"io"
	"net/http"
	"strings"
	"time"

	"cobin.io/pkg/blog"
)

func (s *server) listPosts(w http.ResponseWriter, r *http.Request) {
	s.writePosts(w, false)
}

func (s *server) listDrafts(w http.ResponseWriter, r *http.Request) {
	s.writePosts(w, true)
}

// writePosts lists the overlay's listed posts, or only its drafts.
func (s *server) writePosts(w http.ResponseWriter, drafts bool) {
	out, hidden := []blog.Post{}, []string{}
	for _, m := range s.cfg.Overlay.List(blog.Prefix) {
		slug, ok := blog.Slug(strings.TrimPrefix(m.Path, blog.Prefix))
		if !ok {
			continue
		}
		_, rd, err := s.cfg.Overlay.Get(m.Path)
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(rd, 1<<20))
		rd.Close()
		p, draft := blog.Parse(string(b))
		if draft && !drafts {
			hidden = append(hidden, slug)
		}
		if draft != drafts {
			continue
		}
		p.Draft = draft
		p.Uploaded = m.Uploaded.UTC().Format(time.RFC3339)
		p.Finish(slug, m.Uploaded)
		out = append(out, p)
	}
	blog.Sort(out)
	w.Header().Set("Cache-Control", "no-cache")
	if drafts {
		writeJSON(w, http.StatusOK, map[string]any{"posts": out})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"posts": out, "hidden": hidden})
}
