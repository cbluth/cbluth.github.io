// Package comments keeps visitors' comments on blog posts: one JSON file per post,
// <dir>/<slug>.json, oldest first. Only what the commenter typed and when is kept.
package comments

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Limits on what one comment may hold, and how many one post keeps.
const (
	MaxName    = 40
	MaxLink    = 200
	MaxBody    = 2000
	MaxPerPost = 500
)

// Comment is one comment on a post.
type Comment struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
	Link string `json:"link,omitempty"` // http(s) only
	Body string `json:"body"`
	At   int64  `json:"at"` // unix seconds
}

var (
	slugRE = regexp.MustCompile(`^[\w.-]{1,100}$`)
	idRE   = regexp.MustCompile(`^[0-9a-f]{16}$`)

	ErrInvalid  = errors.New("invalid comment")
	ErrFull     = errors.New("this post has too many comments")
	ErrNotFound = errors.New("no such comment")
)

// invalid is a message for the visitor that is also ErrInvalid.
type invalid string

func (e invalid) Error() string        { return string(e) }
func (e invalid) Is(target error) bool { return target == ErrInvalid }

// ValidSlug says whether s may name a post (a blog file name without .md).
func ValidSlug(s string) bool { return slugRE.MatchString(s) && !strings.HasPrefix(s, ".") }

// Store keeps comments under a folder, or in memory when dir is "".
type Store struct {
	dir string
	mu  sync.Mutex
	mem map[string][]Comment // dir == ""
}

// Open returns a store in dir, making it if need be.
func Open(dir string) (*Store, error) {
	if dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	return &Store{dir: dir, mem: map[string][]Comment{}}, nil
}

// Clean checks and tidies what a visitor typed: trimmed, the name on one line, the link an
// http(s) URL. An empty name is "Anonymous".
func Clean(name, link, body string) (string, string, string, error) {
	name = strings.Join(strings.Fields(name), " ")
	link = strings.TrimSpace(link)
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if name == "" {
		name = "Anonymous"
	}
	switch {
	case body == "":
		return "", "", "", invalid("say something")
	case !utf8.ValidString(name + link + body):
		return "", "", "", ErrInvalid
	case utf8.RuneCountInString(name) > MaxName:
		return "", "", "", invalid("name: at most 40 characters")
	case utf8.RuneCountInString(body) > MaxBody:
		return "", "", "", invalid("comment: at most 2000 characters")
	case len(link) > MaxLink:
		return "", "", "", invalid("link: at most 200 characters")
	}
	if link != "" {
		if !strings.Contains(link, "://") {
			link = "https://" + link
		}
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", "", "", invalid("link: want a web address")
		}
		link = u.String()
	}
	return name, link, body, nil
}

// Add stores a comment on slug from what a visitor typed, and returns it.
func (s *Store) Add(slug, name, link, body string, now time.Time) (Comment, error) {
	if !ValidSlug(slug) {
		return Comment{}, ErrInvalid
	}
	name, link, body, err := Clean(name, link, body)
	if err != nil {
		return Comment{}, err
	}
	var id [8]byte
	rand.Read(id[:])
	c := Comment{ID: hex.EncodeToString(id[:]), Slug: slug, Name: name, Link: link, Body: body, At: now.Unix()}
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, err := s.load(slug)
	if err != nil {
		return Comment{}, err
	}
	if len(cs) >= MaxPerPost {
		return Comment{}, ErrFull
	}
	return c, s.save(slug, append(cs, c))
}

// List is slug's comments, oldest first.
func (s *Store) List(slug string) ([]Comment, error) {
	if !ValidSlug(slug) {
		return nil, ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load(slug)
}

// Recent is up to n comments on any post, newest first.
func (s *Store) Recent(n int) ([]Comment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var all []Comment
	for _, slug := range s.slugs() {
		cs, err := s.load(slug)
		if err != nil {
			return nil, err
		}
		all = append(all, cs...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].At > all[j].At })
	if len(all) > n {
		all = all[:n]
	}
	return all, nil
}

// Delete removes one comment.
func (s *Store) Delete(slug, id string) error {
	if !ValidSlug(slug) || !idRE.MatchString(id) {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cs, err := s.load(slug)
	if err != nil {
		return err
	}
	for i, c := range cs {
		if c.ID == id {
			return s.save(slug, append(cs[:i:i], cs[i+1:]...))
		}
	}
	return ErrNotFound
}

func (s *Store) slugs() []string {
	if s.dir == "" {
		var out []string
		for k := range s.mem {
			out = append(out, k)
		}
		return out
	}
	names, _ := filepath.Glob(filepath.Join(s.dir, "*.json"))
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, strings.TrimSuffix(filepath.Base(n), ".json"))
	}
	return out
}

func (s *Store) load(slug string) ([]Comment, error) {
	if s.dir == "" {
		return append([]Comment{}, s.mem[slug]...), nil
	}
	b, err := os.ReadFile(filepath.Join(s.dir, slug+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return []Comment{}, nil
	}
	if err != nil {
		return nil, err
	}
	cs := []Comment{}
	return cs, json.Unmarshal(b, &cs)
}

// save writes slug's comments whole (to a temp file, then renamed); none removes the file.
func (s *Store) save(slug string, cs []Comment) error {
	if s.dir == "" {
		if len(cs) == 0 {
			delete(s.mem, slug)
		} else {
			s.mem[slug] = cs
		}
		return nil
	}
	path := filepath.Join(s.dir, slug+".json")
	if len(cs) == 0 {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return err
	}
	b, err := json.Marshal(cs)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, ".tmp-*")
	if err != nil {
		return err
	}
	if _, err = tmp.Write(b); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
