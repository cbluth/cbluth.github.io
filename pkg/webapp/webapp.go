// Package webapp is the built web app, inside the binary: make build copies dist/ (less
// the copied music) into dist/ here before compiling. porch run serves it; a binary built
// without it (go build, go install) has none, and FS is nil.
package webapp

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// FS is the app's files (index.html at its root), or nil if this binary has none.
func FS() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		return nil
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
