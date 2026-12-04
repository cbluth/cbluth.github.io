package api

// Comments on blog posts (pkg/comments):
//
//	GET    /api/blog/{slug}/comments       (public): the post's comments, oldest first, and the
//	                                       check to pass before posting, if the settings ask for one
//	POST   /api/blog/{slug}/comments       (public) {"name", "link", "body"} (+ the check's answer):
//	                                       add one, shown at once; a failed check comes with a new one
//	DELETE /api/blog/{slug}/comments/{id}  (signed)
//	GET    /api/comments                   (signed): the latest 200 on any post, newest first
//
// While comments are off in the settings, the public routes are 404s (the page hides them);
// the admin's still list and delete. Posting is only from this site's pages or CommentOrigins (the Pages copy), which may send
// the JSON as text/plain to skip a preflight. At most 3 a minute from one address; a filled-in
// "email" field (hidden on the page) is a bot, told it worked and dropped.
//
// The check (settings comment_check; a signed-in admin skips it) is one of:
//
//	{"kind": "work", "challenge": C, "bits": N}: send {"challenge": C, "nonce": X} where
//	    sha256(C + ":" + X) starts with N zero bits (pkg/comments, check.go)
//	{"kind": "question", "question": Q}: send {"answer": A}

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"cobin.io/pkg/comments"
)

// commentSite allows a page on this site or CommentOrigins, setting CORS for the latter;
// false: not one of them.
func (s *server) commentSite(w http.ResponseWriter, r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return r.Method == http.MethodGet // a GET from the address bar, curl
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return false
	}
	if u.Host == r.Host {
		return true
	}
	if !slices.Contains(s.cfg.CommentOrigins, o) {
		return false
	}
	w.Header().Set("Access-Control-Allow-Origin", o)
	w.Header().Add("Vary", "Origin")
	return true
}

// commentsOff writes 404 if comments are off in the settings.
func (s *server) commentsOff(w http.ResponseWriter) bool {
	if s.commentsOn() {
		return false
	}
	writeError(w, http.StatusNotFound, "comments are off")
	return true
}

// check is the check r must pass to comment on slug, or nil.
func (s *server) check(r *http.Request, slug string) map[string]any {
	v := s.live()
	if v == nil || (s.logins != nil && s.logins.session(r) != nil) {
		return nil
	}
	switch v.CommentCheck {
	case "work":
		return map[string]any{"kind": "work", "bits": v.CommentWorkBits,
			"challenge": s.checker.Challenge(slug, v.CommentWorkBits, time.Now())}
	case "question":
		return map[string]any{"kind": "question", "question": v.CommentQuestion}
	}
	return nil
}

// passed checks in's answer to the check r must pass, writing a 400 with a new check if not.
func (s *server) passed(w http.ResponseWriter, r *http.Request, slug string, in commentIn) bool {
	c := s.check(r, slug)
	if c == nil {
		return true
	}
	var err error
	switch c["kind"] {
	case "work":
		err = s.checker.Verify(in.Challenge, in.Nonce, slug, time.Now())
	case "question":
		if !comments.Answer(in.Answer, s.live().CommentAnswer) {
			err = errors.New("that's not the answer")
		}
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "check": c})
		return false
	}
	return true
}

type commentIn struct{ Name, Link, Body, Email, Challenge, Nonce, Answer string }

func (s *server) listComments(w http.ResponseWriter, r *http.Request) {
	if !s.commentSite(w, r) {
		writeError(w, http.StatusForbidden, "not from this site")
		return
	}
	if s.commentsOff(w) {
		return
	}
	cs, err := s.cfg.Comments.List(r.PathValue("slug"))
	if errors.Is(err, comments.ErrInvalid) {
		writeError(w, http.StatusNotFound, "no such post")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't read comments")
		return
	}
	out := map[string]any{"comments": cs}
	if c := s.check(r, r.PathValue("slug")); c != nil {
		out["check"] = c
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) addComment(w http.ResponseWriter, r *http.Request) {
	if !s.commentSite(w, r) || r.Header.Get("Origin") == "" {
		writeError(w, http.StatusForbidden, "not from this site")
		return
	}
	if s.commentsOff(w) {
		return
	}
	slug := r.PathValue("slug")
	if !comments.ValidSlug(slug) {
		writeError(w, http.StatusNotFound, "no such post")
		return
	}
	var in commentIn
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, `want {"name", "link", "body"}`)
		return
	}
	if !s.commentLimit.allow(clientIP(r), time.Now()) {
		writeError(w, http.StatusTooManyRequests, "too many comments: try again in a minute")
		return
	}
	if in.Email != "" || bots.MatchString(r.UserAgent()) { // a bot: let it think it worked
		writeJSON(w, http.StatusCreated, map[string]any{"name": in.Name, "body": in.Body})
		return
	}
	if _, _, _, err := comments.Clean(in.Name, in.Link, in.Body); err != nil { // before the check is used up
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.passed(w, r, slug, in) {
		return
	}
	c, err := s.cfg.Comments.Add(slug, in.Name, in.Link, in.Body, time.Now())
	switch {
	case errors.Is(err, comments.ErrFull):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, comments.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "couldn't store the comment")
	default:
		writeJSON(w, http.StatusCreated, c)
	}
}

func (s *server) deleteComment(w http.ResponseWriter, r *http.Request) {
	err := s.cfg.Comments.Delete(r.PathValue("slug"), r.PathValue("id"))
	switch {
	case errors.Is(err, comments.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case err != nil:
		writeError(w, http.StatusInternalServerError, "couldn't delete the comment")
	default:
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}

func (s *server) recentComments(w http.ResponseWriter, r *http.Request) {
	cs, err := s.cfg.Comments.Recent(200)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "couldn't read comments")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"comments": cs})
}
