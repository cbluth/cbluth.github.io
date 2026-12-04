package webapp

import (
	"io/fs"
	"testing"
)

func TestFS(t *testing.T) {
	// a plain checkout has only dist/.gitkeep: no app; after make build, an app
	if f := FS(); f != nil {
		if _, err := fs.Stat(f, "index.html"); err != nil {
			t.Fatal(err)
		}
	}
}
