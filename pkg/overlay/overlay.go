// Package overlay serves your own files in front of the proxied site: a path
// present here wins over GitHub Pages. Files are kept in a directory (persistent)
// or, with none configured, in memory. On disk each file is stored under the
// sha256 of its URL path (<hash>.data + <hash>.json), so a URL never names a real file.
package overlay

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Header marks responses served from the overlay (same header as the cache).
const Header = "X-Site-Cache"

// Private holds files that are never served: only /api/files reads them.
const Private = "/private/"

var (
	ErrPath     = errors.New("invalid path: want /something, not under /api/, without . or .. segments")
	ErrNotFound = errors.New("no such file")
	ErrExists   = errors.New("file already exists")
	ErrChanged  = errors.New("file has changed (sha does not match)")
)

// Cond makes a write conditional.
type Cond struct {
	New bool   // only if the path doesn't exist yet
	If  string // only if the file's sha256 starts with this (12+ hex chars, quotes allowed: an ETag works)
}

func (c Cond) check(m Meta, exists bool) error {
	if c.New && exists {
		return ErrExists
	}
	if c.If == "" {
		return nil
	}
	if !exists {
		return ErrNotFound
	}
	want := strings.ToLower(strings.Trim(c.If, `"`))
	if len(want) < 12 || !strings.HasPrefix(m.SHA256, want) {
		return ErrChanged
	}
	return nil
}

// Meta describes one overlaid file.
type Meta struct {
	Path     string    `json:"path"`
	Type     string    `json:"type"`
	Size     int64     `json:"size"`
	SHA256   string    `json:"sha256"`
	Uploaded time.Time `json:"uploaded"`
	Pinned   bool      `json:"pinned,omitempty"` // stays in the overlay: porch files pull and prune skip it
}

type Store struct {
	dir string // "" keeps files in memory

	mu    sync.RWMutex
	meta  map[string]Meta
	data  map[string][]byte // memory only
	pins  map[string]bool   // pinned folders ("/docs/"): their files stay in the overlay
	clock func() time.Time
}

// pinsFile keeps the pinned folders, beside the files (not *.json, which are their metadata).
const pinsFile = "folder-pins"

// Open loads the store in dir, creating it; dir "" keeps files in memory.
func Open(dir string) (*Store, error) {
	s := &Store{dir: dir, meta: map[string]Meta{}, data: map[string][]byte{}, pins: map[string]bool{}, clock: time.Now}
	if dir == "" {
		return s, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var m Meta
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		s.meta[m.Path] = m
	}
	if b, err := os.ReadFile(filepath.Join(dir, pinsFile)); err == nil {
		var pins []string
		if err := json.Unmarshal(b, &pins); err != nil {
			return nil, fmt.Errorf("%s: %w", pinsFile, err)
		}
		for _, f := range pins {
			s.pins[f] = true
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

// Dir is where files are kept ("" for memory).
func (s *Store) Dir() string { return s.dir }

// webTypes covers common site files; Go's built-in table is small and the
// container has no /etc/mime.types.
var webTypes = map[string]string{
	".txt": "text/plain; charset=utf-8", ".md": "text/markdown; charset=utf-8",
	".csv": "text/csv; charset=utf-8", ".ics": "text/calendar; charset=utf-8",
	".vcf": "text/vcard; charset=utf-8", ".ico": "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp4": "video/mp4", ".webm": "video/webm", ".mp3": "audio/mpeg", ".ogg": "audio/ogg",
	".zip": "application/zip", ".gz": "application/gzip", ".map": "application/json",
	".webmanifest": "application/manifest+json", ".asc": "text/plain; charset=utf-8",
	".pub": "text/plain; charset=utf-8", ".gpg": "application/pgp-keys",
	".m3u8": "application/vnd.apple.mpegurl", ".m4a": "audio/mp4", ".flac": "audio/flac",
	".opus": "audio/ogg", ".wav": "audio/wav",
}

// TypeByExtension is mime.TypeByExtension plus common web types; "" if unknown.
func TypeByExtension(ext string) string {
	if t, ok := webTypes[strings.ToLower(ext)]; ok {
		return t
	}
	return mime.TypeByExtension(ext)
}

// CleanPath validates a URL path for the overlay.
func CleanPath(p string) (string, error) {
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00?#") {
		return "", ErrPath
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "." || seg == ".." {
			return "", ErrPath
		}
	}
	c := path.Clean(p)
	if c == "/" || c == "/api" || strings.HasPrefix(c, "/api/") || strings.HasSuffix(p, "/") {
		return "", ErrPath // directories are served from their index.html
	}
	return c, nil
}

func (s *Store) base(p string) string {
	sum := sha256.Sum256([]byte(p))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:]))
}

// ETag is the entity tag the file is served with.
func (m Meta) ETag() string { return `"` + m.SHA256[:32] + `"` }

// Put stores data at path p. An empty contentType is guessed from the extension.
func (s *Store) Put(p, contentType string, data []byte) (Meta, error) {
	m, _, err := s.PutIf(p, contentType, data, Cond{})
	return m, err
}

// PutIf is Put when c holds; created reports whether p is new.
func (s *Store) PutIf(p, contentType string, data []byte, c Cond) (m Meta, created bool, err error) {
	p, err = CleanPath(p)
	if err != nil {
		return Meta{}, false, err
	}
	if contentType == "" {
		contentType = TypeByExtension(path.Ext(p))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	sum := sha256.Sum256(data)
	m = Meta{Path: p, Type: contentType, Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), Uploaded: s.clock().UTC()}

	s.mu.Lock()
	defer s.mu.Unlock()
	old, exists := s.meta[p]
	if err := c.check(old, exists); err != nil {
		return Meta{}, false, err
	}
	m.Pinned = old.Pinned // a new version keeps its pin
	if s.dir == "" {
		s.data[p] = bytes.Clone(data)
	} else {
		b := s.base(p)
		if err := writeAtomic(b+".data", data); err != nil {
			return Meta{}, false, err
		}
		if err := s.writeMeta(m); err != nil {
			return Meta{}, false, err
		}
	}
	s.meta[p] = m
	return m, !exists, nil
}

func (s *Store) writeMeta(m Meta) error {
	mb, _ := json.Marshal(m)
	return writeAtomic(s.base(m.Path)+".json", mb)
}

// Get returns the file at exactly path p.
func (s *Store) Get(p string) (Meta, io.ReadSeekCloser, error) {
	p, err := CleanPath(p)
	if err != nil {
		return Meta{}, nil, err
	}
	m, rd, ok := s.open(p)
	if !ok {
		return Meta{}, nil, ErrNotFound
	}
	return m, rd, nil
}

// Move renames old to newPath (if given) and/or changes its type (if given), when c holds.
func (s *Store) Move(old, newPath, contentType string, c Cond) (Meta, error) {
	old, err := CleanPath(old)
	if err != nil {
		return Meta{}, err
	}
	if newPath == "" {
		newPath = old
	}
	if newPath, err = CleanPath(newPath); err != nil {
		return Meta{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.meta[old]
	if !ok {
		return Meta{}, ErrNotFound
	}
	if err := c.check(m, true); err != nil {
		return Meta{}, err
	}
	if _, taken := s.meta[newPath]; taken && newPath != old {
		return Meta{}, ErrExists
	}
	m.Path = newPath
	if contentType != "" {
		m.Type = contentType
	}
	if s.dir == "" {
		s.data[newPath] = s.data[old]
	} else {
		if newPath != old {
			if err := os.Rename(s.base(old)+".data", s.base(newPath)+".data"); err != nil {
				return Meta{}, err
			}
		}
		if err := s.writeMeta(m); err != nil {
			return Meta{}, err
		}
		if newPath != old {
			os.Remove(s.base(old) + ".json")
		}
	}
	if newPath != old {
		delete(s.meta, old)
		delete(s.data, old)
	}
	s.meta[newPath] = m
	return m, nil
}

// Pin sets whether p stays in the overlay (Meta.Pinned), when c holds.
func (s *Store) Pin(p string, pinned bool, c Cond) (Meta, error) {
	p, err := CleanPath(p)
	if err != nil {
		return Meta{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.meta[p]
	if !ok {
		return Meta{}, ErrNotFound
	}
	if err := c.check(m, true); err != nil {
		return Meta{}, err
	}
	m.Pinned = pinned
	if s.dir != "" {
		if err := s.writeMeta(m); err != nil {
			return Meta{}, err
		}
	}
	s.meta[p] = m
	return m, nil
}

// CleanFolder validates a folder for PinFolder: "/docs/" (not the root).
func CleanFolder(f string) (string, error) {
	if !strings.HasSuffix(f, "/") {
		f += "/"
	}
	c, err := CleanPath(f + "x")
	if err != nil || c != f+"x" || f == "/" {
		return "", ErrPath
	}
	return f, nil
}

// PinFolder sets whether folder's files, now and later, stay in the overlay; it returns
// the pinned folders.
func (s *Store) PinFolder(folder string, pinned bool) ([]string, error) {
	folder, err := CleanFolder(folder)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.pins[folder]
	if pinned {
		s.pins[folder] = true
	} else {
		delete(s.pins, folder)
	}
	list := s.pinnedLocked()
	if s.dir != "" && was != pinned {
		b, _ := json.Marshal(list)
		if err := writeAtomic(filepath.Join(s.dir, pinsFile), b); err != nil {
			if was {
				s.pins[folder] = true
			} else {
				delete(s.pins, folder)
			}
			return nil, err
		}
	}
	return list, nil
}

// PinnedFolders lists the pinned folders, sorted.
func (s *Store) PinnedFolders() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.pinnedLocked()
}

func (s *Store) pinnedLocked() []string {
	list := make([]string, 0, len(s.pins))
	for f := range s.pins {
		list = append(list, f)
	}
	sort.Strings(list)
	return list
}

// PinnedBy is the pinned folder p is in ("" if none), of folders (PinnedFolders).
func PinnedBy(p string, folders []string) string {
	for _, f := range folders {
		if strings.HasPrefix(p, f) {
			return f
		}
	}
	return ""
}

// Delete removes path p; it reports whether it existed.
func (s *Store) Delete(p string) (bool, error) {
	err := s.DeleteIf(p, Cond{})
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// DeleteIf removes path p when c holds; ErrNotFound if there is none.
func (s *Store) DeleteIf(p string, c Cond) error {
	p, err := CleanPath(p)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.meta[p]
	if !ok {
		return ErrNotFound
	}
	if err := c.check(m, true); err != nil {
		return err
	}
	if s.dir != "" {
		b := s.base(p)
		if err := os.Remove(b + ".json"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		os.Remove(b + ".data")
	}
	delete(s.meta, p)
	delete(s.data, p)
	return nil
}

// List returns the overlaid files whose path starts with prefix, sorted by path.
func (s *Store) List(prefix ...string) []Meta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Meta, 0, len(s.meta))
	for _, m := range s.meta {
		if len(prefix) > 0 && !strings.HasPrefix(m.Path, prefix[0]) {
			continue
		}
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// lookup finds the file for a request path; "/dir/" means "/dir/index.html".
func (s *Store) lookup(p string) (Meta, io.ReadSeekCloser, bool) {
	if strings.HasSuffix(p, "/") {
		p += "index.html"
	}
	return s.open(p)
}

func (s *Store) open(p string) (Meta, io.ReadSeekCloser, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	m, ok := s.meta[p]
	if !ok {
		return Meta{}, nil, false
	}
	if s.dir == "" {
		return m, nopCloser{bytes.NewReader(s.data[p])}, true
	}
	f, err := os.Open(s.base(p) + ".data")
	if err != nil {
		return Meta{}, nil, false
	}
	return m, f, true
}

// Handler serves overlaid files for GET and HEAD, and passes everything else to next.
func (s *Store) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, Private) {
			http.NotFound(w, r)
			return
		}
		m, rd, ok := s.lookup(r.URL.Path)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		defer rd.Close()
		h := w.Header()
		h.Set("Content-Type", m.Type)
		h.Set("ETag", m.ETag())
		h.Set("Cache-Control", "max-age=600") // like GitHub Pages
		h.Set(Header, "OVERLAY")
		http.ServeContent(w, r, "", m.Uploaded, rd) // Range, If-None-Match, HEAD
	})
}

// NotFound answers 404, with the overlay's /404.html as the page if there is one
// (for a site with no upstream).
func (s *Store) NotFound() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m, rd, ok := s.open("/404.html")
		if !ok {
			http.NotFound(w, r)
			return
		}
		defer rd.Close()
		w.Header().Set("Content-Type", m.Type)
		w.Header().Set("Cache-Control", "max-age=60")
		w.WriteHeader(http.StatusNotFound)
		if r.Method != http.MethodHead {
			io.Copy(w, rd)
		}
	})
}

func writeAtomic(name string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(name), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), name)
}

type nopCloser struct{ *bytes.Reader }

func (nopCloser) Close() error { return nil }
