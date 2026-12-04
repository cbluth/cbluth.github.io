// Package blog reads posts: Markdown files under /blog/ with optional front
// matter:
//
//	---
//	title: Hello
//	date: 2026-12-01
//	summary: One line for the list
//	tags: go, linux
//	image: cover.jpg   # the card's picture: /path, https://..., or relative to /blog/
//	image_alt: What the picture shows
//	draft: true        # left out of the list (the file itself is still public)
//	---
//
// The title defaults to the first "# " heading, then the slug; the date to the
// file's upload (or modification) day; the summary to the first paragraph; the
// image to the first image in the post. Readme.md is the blog's intro, not a post.
package blog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	// Prefix is where posts are served.
	Prefix      = "/blog/"
	maxSummary  = 220
	wordsPerMin = 200
)

// Post is a listed post, as GET /api/blog and blog/index.json give it.
type Post struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Date     string   `json:"date"`
	Summary  string   `json:"summary,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Image    string   `json:"image,omitempty"`
	ImageAlt string   `json:"image_alt,omitempty"`
	Minutes  int      `json:"minutes"`
	Draft    bool     `json:"draft,omitempty"` // only in /api/blog/drafts
	// Uploaded is when an uploaded post (not one in the repo) was last uploaded: it
	// orders posts with the same date.
	Uploaded string `json:"uploaded,omitempty"`
}

// date is a front matter date as "2006-01-02", or with a time to the minute or
// second ("2006-01-02 15:04:05"; "T" also separates them), or "" if it's none of those.
func date(v string) string {
	v = strings.Replace(v, "T", " ", 1)
	for _, layout := range []string{time.DateOnly, "2006-01-02 15:04", time.DateTime} {
		if _, err := time.Parse(layout, v); err == nil {
			return v
		}
	}
	return ""
}

// Slug is a post's slug from its file name ("hello.md"), or false if the
// file isn't a post (not .md, in a folder, or the Readme).
func Slug(name string) (string, bool) {
	slug, ok := strings.CutSuffix(name, ".md")
	if !ok || slug == "" || strings.Contains(slug, "/") || strings.EqualFold(slug, "readme") {
		return "", false
	}
	return slug, true
}

// Finish fills in what Parse leaves: the slug, and defaults for title and date.
func (p *Post) Finish(slug string, modified time.Time) {
	p.Slug = slug
	if p.Title == "" {
		p.Title = slug
	}
	if p.Date == "" {
		p.Date = modified.UTC().Format(time.DateOnly)
	}
}

// Sort orders posts newest first: by date, then the later upload (a repo post, with
// none, counts as older); other ties keep their order.
func Sort(posts []Post) {
	sort.SliceStable(posts, func(i, j int) bool {
		if posts[i].Date != posts[j].Date {
			return posts[i].Date > posts[j].Date
		}
		return posts[i].Uploaded > posts[j].Uploaded
	})
}

// Index lists the posts in a folder (drafts left out), newest first.
func Index(dir string) ([]Post, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []Post{}
	for _, e := range entries {
		slug, ok := Slug(e.Name())
		if !ok || e.IsDir() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		p, draft := Parse(string(b))
		if draft {
			continue
		}
		p.Finish(slug, info.ModTime())
		out = append(out, p)
	}
	Sort(out)
	return out, nil
}

// IndexJSON is Index as {"posts": [...]}, the shape of GET /api/blog.
func IndexJSON(dir string) ([]byte, error) {
	posts, err := Index(dir)
	if err != nil {
		return nil, err
	}
	return json.MarshalIndent(map[string]any{"posts": posts}, "", "  ")
}

// Parse reads a post's front matter, first heading, first paragraph and
// length. Slug, a missing title and a missing date are the caller's (Finish).
func Parse(src string) (p Post, draft bool) {
	lines := strings.Split(strings.ReplaceAll(src, "\r", ""), "\n")
	i := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i = 1; i < len(lines) && strings.TrimSpace(lines[i]) != "---"; i++ {
			k, v, _ := strings.Cut(lines[i], ":")
			v = value(v)
			switch strings.TrimSpace(k) {
			case "title":
				p.Title = v
			case "date":
				p.Date = date(v)
			case "summary":
				p.Summary = v
			case "image":
				p.Image = v
			case "image_alt":
				p.ImageAlt = v
			case "tags":
				for _, t := range strings.Split(strings.Trim(v, "[]"), ",") {
					if t = unquote(strings.TrimSpace(t)); t != "" {
						p.Tags = append(p.Tags, t)
					}
				}
			case "draft":
				draft = v == "true"
			}
		}
		i++
	}
	body := lines[min(i, len(lines)):]

	// words for the reading time; the first plain paragraph for the summary
	words, inCode, done := 0, false, p.Summary != ""
	var para []string
	for _, l := range body {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") {
			inCode = !inCode
			continue
		}
		words += len(strings.Fields(t))
		if inCode {
			continue
		}
		if p.Image == "" {
			if m := mdImage.FindStringSubmatch(t); m != nil {
				p.Image, p.ImageAlt = m[2], m[1]
			}
		}
		if p.Title == "" && strings.HasPrefix(t, "# ") {
			p.Title = strings.TrimSpace(t[2:])
			continue
		}
		switch {
		case done:
		case t == "":
			done = len(para) > 0
		case len(para) == 0 && (strings.ContainsAny(t[:1], "#>-*+|![<") ||
			t[0] >= '0' && t[0] <= '9'):
			// headings, quotes, lists, tables, images: not a summary
		default:
			para = append(para, t)
		}
	}
	if p.Summary == "" {
		p.Summary = plainText(strings.Join(para, " "))
	}
	if r := []rune(p.Summary); len(r) > maxSummary {
		s := string(r[:maxSummary])
		if j := strings.LastIndexByte(s, ' '); j > maxSummary/2 {
			s = s[:j]
		}
		p.Summary = strings.TrimRight(s, " ,.;:") + "…"
	}
	p.Image = ImageURL(p.Image)
	if p.Image == "" {
		p.ImageAlt = ""
	}
	p.Minutes = max(1, (words+wordsPerMin/2)/wordsPerMin)
	return p, draft
}

// unquote drops a matching pair of surrounding quotes.
func unquote(v string) string {
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

// value is a front matter value: a quoted string up to its closing quote
// (so it may hold " #"), or the text before a " #" comment.
func value(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') {
		if end := strings.IndexByte(v[1:], v[0]); end >= 0 {
			return v[1 : end+1]
		}
	}
	v, _, _ = strings.Cut(v, " #")
	return strings.TrimSpace(v)
}

// ImageURL resolves a post's image: https:// and /paths as they are, other
// relative paths under /blog/; anything else (other schemes) is dropped.
func ImageURL(u string) string {
	switch {
	case u == "" || strings.ContainsAny(u, "\"<> "):
		return ""
	case strings.HasPrefix(u, "https://"), strings.HasPrefix(u, "http://"),
		strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//"):
		return u
	case strings.Contains(u, ":") || strings.HasPrefix(u, "//"):
		return ""
	}
	return Prefix + strings.TrimPrefix(u, "./")
}

var (
	mdImage  = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)`)
	mdLink   = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdInline = regexp.MustCompile("[*`]+") // not _: snake_case stays
)

// plainText drops inline Markdown: links keep their text, * and ` marks go.
func plainText(s string) string {
	s = mdLink.ReplaceAllString(s, "$1")
	return strings.TrimSpace(mdInline.ReplaceAllString(s, ""))
}
