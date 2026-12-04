package blog

// A post's own page, /blog/<slug>/: the blog page (the build's dist/blog/index.html, the
// same app), with the post's title, summary and image in its <title>, description, Open
// Graph and canonical tags, for link previews. WritePages makes them for the repo's posts
// (make dist); PageHandler, on the server, for posts that are only uploaded.

import (
	"bytes"
	"html"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	slugPath    = regexp.MustCompile(`^/blog/([\w.-]+)/$`)
	slugNoSlash = regexp.MustCompile(`^/blog/([\w-]+)$`) // no slash, no dot (a dot: a file)
)

// a tag's content (or href), by what identifies the tag
func setAttr(page []byte, tag, attr, value string) []byte {
	re := regexp.MustCompile(`(<` + tag + `[^>]*\s` + attr + `=")[^"]*(")`)
	v := html.EscapeString(value)
	return re.ReplaceAllFunc(page, func(m []byte) []byte {
		sub := re.FindSubmatch(m)
		return append(append(append([]byte{}, sub[1]...), v...), sub[2]...)
	})
}

// PostPage is shell (the blog page) for p, at origin (https://cobin.io). A draft gets the
// shell as it is: an unlisted post's title doesn't go into previews.
func PostPage(shell []byte, p Post, origin string) []byte {
	if p.Draft {
		return shell
	}
	url := strings.TrimRight(origin, "/") + Prefix + p.Slug + "/"
	title := p.Title + " · Cobin.io"
	page := regexp.MustCompile(`<title>[^<]*</title>`).ReplaceAll(shell, []byte("<title>"+html.EscapeString(title)+"</title>"))
	page = setAttr(page, `meta property="og:title"`, "content", p.Title)
	page = setAttr(page, `meta property="og:type"`, "content", "article")
	page = setAttr(page, `meta property="og:url"`, "content", url)
	page = setAttr(page, `link rel="canonical"`, "href", url)
	if p.Summary != "" {
		page = setAttr(page, `meta name="description"`, "content", p.Summary)
		page = setAttr(page, `meta property="og:description"`, "content", p.Summary)
	}
	if img := ImageURL(p.Image); img != "" {
		if strings.HasPrefix(img, "/") {
			img = strings.TrimRight(origin, "/") + img
		}
		page = setAttr(page, `meta property="og:image"`, "content", img)
	}
	return page
}

// WritePages writes dir's posts' pages into out (out/<slug>/index.html), from shell; drafts
// get the plain shell. It returns how many it wrote.
func WritePages(dir string, shell []byte, origin string, out string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		slug, ok := Slug(e.Name())
		if !ok || e.IsDir() {
			continue
		}
		src, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return n, err
		}
		info, _ := e.Info()
		p, draft := Parse(string(src))
		p.Finish(slug, info.ModTime())
		p.Draft = draft
		d := filepath.Join(out, slug)
		if err := os.MkdirAll(d, 0o755); err != nil {
			return n, err
		}
		if err := os.WriteFile(filepath.Join(d, "index.html"), PostPage(shell, p, origin), 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// PageHandler serves /blog/<slug>/ for posts next doesn't have a page for (uploaded ones):
// next's /blog/ page, made the post's page with what lookup says about it (lookup false:
// the plain blog page; the app then says if there's no such post). Everything else is
// next's.
func PageHandler(next http.Handler, origin string, lookup func(slug string) (Post, bool)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		if slugNoSlash.MatchString(r.URL.Path) { // /blog/x: its page is /blog/x/
			rec := newRecorder()
			next.ServeHTTP(rec, r)
			if rec.code == http.StatusNotFound {
				http.Redirect(w, r, r.URL.Path+"/", http.StatusMovedPermanently)
			} else {
				copyResponse(w, rec)
			}
			return
		}
		m := slugPath.FindStringSubmatch(r.URL.Path)
		if m == nil {
			next.ServeHTTP(w, r)
			return
		}
		rec := newRecorder()
		next.ServeHTTP(rec, r)
		if rec.code != http.StatusNotFound {
			copyResponse(w, rec)
			return
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path, r2.URL.RawPath = Prefix, ""
		r2.Header.Del("If-None-Match")
		r2.Header.Del("If-Modified-Since")
		r2.Header.Del("Range")
		r2.Header.Set("Accept-Encoding", "identity") // to edit it: not gzipped
		shell := newRecorder()
		next.ServeHTTP(shell, r2)
		if shell.code != http.StatusOK || shell.header.Get("Content-Encoding") != "" {
			copyResponse(w, rec) // no blog page either: the 404
			return
		}
		page := shell.body.Bytes()
		if p, ok := lookup(m[1]); ok {
			page = PostPage(page, p, origin)
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			io.Copy(w, bytes.NewReader(page))
		}
	})
}

// recorder keeps a response, to look at before sending it on
type recorder struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func newRecorder() *recorder { return &recorder{header: http.Header{}, code: http.StatusOK} }

func (r *recorder) Header() http.Header         { return r.header }
func (r *recorder) WriteHeader(code int)        { r.code = code }
func (r *recorder) Write(b []byte) (int, error) { return r.body.Write(b) }

func copyResponse(w http.ResponseWriter, rec *recorder) {
	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.code)
	w.Write(rec.body.Bytes())
}
