package client

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cobin.io/pkg/overlay"
)

// SyncPlan is what a sync of a local dir to the overlay will do.
type SyncPlan struct {
	Upload  []SyncFile // new or changed
	Delete  []overlay.Meta
	Same    int
	Skipped []string // local files whose name can't be a site path
}

// SyncFile is a local file and the site path it goes to.
type SyncFile struct {
	Local, Path, SHA string
	Size             int64
	Remote           *overlay.Meta // nil: new
}

// LocalFiles maps site paths under prefix to files in dir (dotfiles only with all).
func LocalFiles(dir, prefix string, all bool, exclude ...string) (map[string]SyncFile, []string, error) {
	files := map[string]SyncFile{}
	var skipped []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if !all && p != dir && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		for _, x := range exclude {
			if ok, _ := filepath.Match(x, name); ok && p != dir {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		sitePath := prefix + filepath.ToSlash(rel)
		if clean, err := overlay.CleanPath(sitePath); err != nil || clean != sitePath {
			skipped = append(skipped, p)
			return nil
		}
		b, err := os.ReadFile(p) // follows symlinked files
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		files[sitePath] = SyncFile{Local: p, Path: sitePath, SHA: hex.EncodeToString(sum[:]), Size: int64(len(b))}
		return nil
	})
	return files, skipped, err
}

// PlanSync compares local files with the remote list.
func PlanSync(local map[string]SyncFile, remote []overlay.Meta, withDelete bool) SyncPlan {
	var plan SyncPlan
	byPath := map[string]overlay.Meta{}
	for _, m := range remote {
		byPath[m.Path] = m
	}
	for _, f := range local {
		m, ok := byPath[f.Path]
		switch {
		case !ok:
			plan.Upload = append(plan.Upload, f)
		case m.SHA256 != f.SHA:
			m := m
			f.Remote = &m
			plan.Upload = append(plan.Upload, f)
		default:
			plan.Same++
		}
	}
	if withDelete {
		for _, m := range remote {
			if _, ok := local[m.Path]; !ok {
				plan.Delete = append(plan.Delete, m)
			}
		}
	}
	sort.Slice(plan.Upload, func(i, j int) bool { return plan.Upload[i].Path < plan.Upload[j].Path })
	sort.Slice(plan.Delete, func(i, j int) bool { return plan.Delete[i].Path < plan.Delete[j].Path })
	return plan
}
