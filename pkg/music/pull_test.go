package music

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"cobin.io/pkg/overlay"
)

func TestPull(t *testing.T) {
	store, _ := overlay.Open("")
	id := "0123456789abcdef"
	for _, f := range append(trackFiles, "meta.json", "cover.jpg") {
		store.Put(Out+id+"/"+f, "", []byte(f))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/music", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"tracks":[{"id":"` + id + `","name":"a.ogg","cover":"/music/` + id + `/cover.jpg?v=1"}]}`))
	})
	srv := httptest.NewServer(store.Handler(mux))
	defer srv.Close()

	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "fedcba9876543210"), 0o755) // gone from the site
	var got []string
	if err := Pull(context.Background(), srv.Client(), srv.URL, dir, func(s string) { got = append(got, s) }); err != nil {
		t.Fatal(err)
	}
	if len(got) != 9 || got[7] != "removed fedcba9876543210" || got[8] != "index.json" {
		t.Fatal(got)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, id, "a64.mp4")); string(b) != "a64.mp4" {
		t.Fatal(string(b))
	}
	got = nil
	Pull(context.Background(), srv.Client(), srv.URL, dir, func(s string) { got = append(got, s) })
	if len(got) != 0 {
		t.Fatal("second pull changed", got)
	}
}
