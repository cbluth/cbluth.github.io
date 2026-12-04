package music

// Pull mirrors a site's converted tracks (public files only, never the originals) into a
// folder, for the GitHub Pages copy: DIR/<id>/… as served under /music/, and DIR/index.json,
// the /api/music answer, which the player reads where there's no API.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var idRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// pulled is the part of a /api/music track Pull needs; index.json keeps the whole answer.
type pulled struct {
	ID    string `json:"id"`
	Cover string `json:"cover"`
}

// trackFiles never change for an id (it's the original's sha); cover.jpg and meta.json can.
var trackFiles = []string{"master.m3u8", "a64.m3u8", "a64.mp4", "a128.m3u8", "a128.mp4"}

// Pull brings dir up to date with base (e.g. https://cobin.io); report hears of each change.
func Pull(ctx context.Context, c *http.Client, base, dir string, report func(string)) error {
	base = strings.TrimRight(base, "/")
	index, err := get(ctx, c, base+"/api/music")
	if err != nil {
		return err
	}
	var list struct{ Tracks []pulled }
	if err := json.Unmarshal(index, &list); err != nil {
		return fmt.Errorf("/api/music: %w", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, t := range list.Tracks {
		if !idRe.MatchString(t.ID) {
			return fmt.Errorf("/api/music: bad id %q", t.ID)
		}
		keep[t.ID] = true
		td := filepath.Join(dir, t.ID)
		if err := os.MkdirAll(td, 0o755); err != nil {
			return err
		}
		files := []string{"meta.json"}
		for _, f := range trackFiles {
			if _, err := os.Stat(filepath.Join(td, f)); err != nil {
				files = append(files, f)
			}
		}
		if t.Cover != "" {
			files = append(files, "cover.jpg")
		} else {
			os.Remove(filepath.Join(td, "cover.jpg"))
		}
		for _, f := range files {
			b, err := get(ctx, c, base+Out+t.ID+"/"+f)
			if err != nil {
				return err
			}
			if changed, err := write(filepath.Join(td, f), b); err != nil {
				return err
			} else if changed {
				report(t.ID + "/" + f)
			}
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() && idRe.MatchString(e.Name()) && !keep[e.Name()] {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
			report("removed " + e.Name())
		}
	}
	if changed, err := write(filepath.Join(dir, "index.json"), index); err != nil {
		return err
	} else if changed {
		report("index.json")
	}
	return nil
}

func get(ctx context.Context, c *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 200<<20))
}

// write puts b in name unless it's there already; changed reports whether it wrote.
func write(name string, b []byte) (changed bool, err error) {
	if old, err := os.ReadFile(name); err == nil && string(old) == string(b) {
		return false, nil
	}
	return true, os.WriteFile(name, b, 0o644)
}
