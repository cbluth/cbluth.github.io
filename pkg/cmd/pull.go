package cmd

// porch files pull and prune: move the overlay into git, then out of the overlay.
//
//	porch files pull PREFIX DIR   # the overlay's files under PREFIX into DIR, to commit
//	porch files prune [PREFIX]    # delete those GitHub Pages now serves byte for byte
//	    -n: show the plan only; -x GLOB: skip files/folders with matching names
//
// Neither touches private files, pinned files or folders (the admin's Files tab pins them)
// or draft posts: those stay in the overlay. Prune also keeps each track's meta.json and
// cover.jpg (music.Record); its audio files go once GitHub Pages serves them.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"cobin.io/pkg/blog"
	"cobin.io/pkg/cli"
	"cobin.io/pkg/client"
	"cobin.io/pkg/config"
	"cobin.io/pkg/music"
	"cobin.io/pkg/overlay"
)

// FilesPull is "porch files pull PREFIX DIR": PREFIX/a/b goes to DIR/a/b; a local file
// that already matches is left alone.
func FilesPull(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	dryRun := fs.Bool("n", false, "show what would change, change nothing")
	var exclude globs
	fs.Var(&exclude, "x", "skip files and folders whose name matches this glob (repeatable)")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return cli.ErrUsage
	}
	prefix, dir := dirPrefix(pos[0]), pos[1]
	c, err := client.Open(*o)
	if err != nil {
		return err
	}
	files, pins, err := listFiles(c, o.URL, prefix)
	if err != nil {
		return err
	}
	var pulled, same, failed int
	for _, m := range files {
		if skipPath(m.Path, exclude) {
			continue
		}
		if m.Pinned || overlay.PinnedBy(m.Path, pins) != "" {
			fmt.Printf("  %s: pinned, left in the overlay\n", m.Path)
			continue
		}
		local := filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(m.Path, prefix)))
		mark := "+"
		if b, err := os.ReadFile(local); err == nil {
			if sum(b) == m.SHA256 {
				same++
				continue
			}
			mark = "~"
		}
		r, err := c.Call("GET", client.FileURL(o.URL, m.Path, nil), nil, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", m.Path, err)
			failed++
			continue
		}
		if draftPost(m.Path, r.Body) {
			fmt.Printf("  %s: a draft, left in the overlay\n", m.Path)
			continue
		}
		fmt.Printf("%s %s  (%s)\n", mark, local, humanSize(m.Size))
		pulled++
		if *dryRun {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(local), 0o755); err == nil {
			err = os.WriteFile(local, r.Body, 0o644)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", local, err)
			failed++
		}
	}
	verb := "pulled"
	if *dryRun {
		verb = "to pull (dry run)"
	}
	fmt.Printf("%d %s, %d unchanged\n", pulled, verb, same)
	if failed > 0 {
		return fmt.Errorf("%d failed", failed)
	}
	return nil
}

// FilesPrune is "porch files prune [PREFIX]": each overlay file under PREFIX (default /)
// that upstream serves with the same bytes is deleted, so the site serves upstream's.
func FilesPrune(fs *flag.FlagSet, args []string) error {
	o := connFlags(fs)
	upstream := fs.String("upstream", config.DefaultUpstream, "the deployed site to compare with")
	dryRun := fs.Bool("n", false, "show what would be deleted, delete nothing")
	var exclude globs
	fs.Var(&exclude, "x", "skip files and folders whose name matches this glob (repeatable)")
	pos, err := cli.Parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return cli.ErrUsage
	}
	prefix := "/"
	if len(pos) == 1 {
		prefix = dirPrefix(pos[0])
	}
	c, err := client.Open(*o)
	if err != nil {
		return err
	}
	files, pins, err := listFiles(c, o.URL, prefix)
	if err != nil {
		return err
	}
	hc := &http.Client{Timeout: 5 * time.Minute}
	base := strings.TrimRight(*upstream, "/")
	var deleted, kept, failed int
	for _, m := range files {
		if skipPath(m.Path, exclude) {
			continue
		}
		if music.Record(m.Path) {
			fmt.Printf("= %s  (the track's record)\n", m.Path)
			kept++
			continue
		}
		if m.Pinned || overlay.PinnedBy(m.Path, pins) != "" {
			fmt.Printf("= %s  (pinned)\n", m.Path)
			kept++
			continue
		}
		b, status, err := fetch(hc, base+(&url.URL{Path: m.Path}).EscapedPath())
		why := ""
		switch {
		case err != nil:
			fmt.Fprintf(os.Stderr, "  %s: %v\n", m.Path, err)
			failed++
			continue
		case status == http.StatusNotFound:
			why = "not deployed"
		case status != http.StatusOK:
			why = fmt.Sprintf("upstream: %d", status)
		case sum(b) != m.SHA256:
			why = "deployed copy differs"
		case draftPost(m.Path, b):
			why = "a draft"
		}
		if why != "" {
			fmt.Printf("= %s  (%s)\n", m.Path, why)
			kept++
			continue
		}
		fmt.Printf("- %s\n", m.Path)
		if *dryRun {
			deleted++
			continue
		}
		q := url.Values{"if": {m.SHA256}}
		if _, err := c.Call("DELETE", client.FileURL(o.URL, m.Path, q), nil, ""); err != nil {
			fmt.Fprintf(os.Stderr, "  %s: %v\n", m.Path, err)
			failed++
			continue
		}
		deleted++
	}
	verb := "deleted"
	if *dryRun {
		verb = "to delete (dry run)"
	}
	fmt.Printf("%d %s, %d kept\n", deleted, verb, kept)
	if failed > 0 {
		return fmt.Errorf("%d failed", failed)
	}
	return nil
}

// dirPrefix is p as a folder prefix: "blog" -> "/blog/", "" or "/" -> "/".
func dirPrefix(p string) string {
	if p = strings.Trim(p, "/"); p == "" {
		return "/"
	}
	return "/" + p + "/"
}

// listFiles is the overlay's files under prefix, and its pinned folders.
func listFiles(c *client.Conn, base, prefix string) ([]overlay.Meta, []string, error) {
	q := url.Values{"prefix": {prefix}}
	r, err := c.Call("GET", client.APIURL(base, "/files")+"?"+q.Encode(), nil, "")
	if err != nil {
		return nil, nil, err
	}
	var list struct {
		Files   []overlay.Meta
		Folders []string `json:"pinned_folders"`
	}
	err = json.Unmarshal(r.Body, &list)
	return list.Files, list.Folders, err
}

// skipPath: private files (never served), and paths with a part named like an -x glob.
func skipPath(p string, exclude []string) bool {
	if strings.HasPrefix(p, overlay.Private) {
		return true
	}
	for _, part := range strings.Split(strings.Trim(p, "/"), "/") {
		for _, x := range exclude {
			if ok, _ := path.Match(x, part); ok {
				return true
			}
		}
	}
	return false
}

// draftPost: b is a post (/blog/<slug>.md) marked draft: true.
func draftPost(p string, b []byte) bool {
	name, ok := strings.CutPrefix(p, blog.Prefix)
	if _, post := blog.Slug(name); !ok || !post {
		return false
	}
	_, draft := blog.Parse(string(b))
	return draft
}

func fetch(c *http.Client, u string) ([]byte, int, error) {
	resp, err := c.Get(u)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 200<<20))
	return b, resp.StatusCode, err
}

func sum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
