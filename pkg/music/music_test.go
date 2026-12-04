package music

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	"cobin.io/pkg/overlay"
)

func quiet() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}

func TestPrune(t *testing.T) {
	store, _ := overlay.Open("")
	src, _ := store.Put("/private/music/a.mp3", "", []byte("a"))
	keep := Out + idOf(src.SHA256) + "/"
	store.Put(keep+"meta.json", "", []byte(`{}`))
	store.Put("/music/0123456789abcdef/a64.mp4", "", []byte("x")) // its original is gone
	store.Put("/music/notes.txt", "", []byte("x"))                // not ours
	New(store, quiet()).Sync(context.Background())
	var left []string
	for _, m := range store.List(Out) {
		left = append(left, m.Path)
	}
	if strings.Join(left, " ") != keep+"meta.json /music/notes.txt" {
		t.Fatal(left)
	}
}

func TestPrivate(t *testing.T) {
	store, _ := overlay.Open("")
	store.Put("/private/music/a.mp3", "", []byte("a"))
	rec := httptest.NewRecorder()
	store.Handler(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/private/music/a.mp3", nil))
	if rec.Code != 404 {
		t.Fatal(rec.Code)
	}
}

// With ffmpeg installed: a tagged FLAC with a cover becomes a track.
func TestEncode(t *testing.T) {
	e := New(nil, quiet())
	if !e.Available() {
		t.Skip("no ffmpeg")
	}
	dir := t.TempDir()
	in := dir + "/in.flac"
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "sine=f=440:d=14", "-ac", "2", dir + "/tone.wav"},
		{"-f", "lavfi", "-i", "color=red:s=64x64", "-frames:v", "1", dir + "/c.png"},
		{"-i", dir + "/tone.wav", "-i", dir + "/c.png", "-map", "0:a", "-map", "1:v", "-c:a", "flac", "-c:v", "mjpeg",
			"-disposition:v", "attached_pic", "-metadata", "title=Song", "-metadata", "ARTIST=Me", in},
	} {
		if out, err := exec.Command(e.FFmpeg, append([]string{"-v", "error", "-y"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	b, _ := os.ReadFile(in)
	store, _ := overlay.Open("")
	e.Store = store
	src, _ := store.Put("/private/music/Best/song.flac", "", b)
	store.Put("/private/music/bad.mp3", "", []byte("not audio"))
	e.Sync(context.Background())

	ts := Tracks(store)
	if len(ts) != 1 {
		t.Fatal(ts)
	}
	tr := ts[0]
	if tr.ID != idOf(src.SHA256) || tr.Name != "Best/song.flac" || tr.Title != "Song" || tr.Artist != "Me" ||
		!tr.Cover || tr.Duration < 13 || tr.Duration > 15 {
		t.Fatalf("%+v", tr)
	}
	for _, f := range []string{"master.m3u8", "a64.m3u8", "a64.mp4", "a128.m3u8", "a128.mp4", "cover.jpg"} {
		m, rd, err := store.Get(Out + tr.ID + "/" + f)
		if err != nil {
			t.Fatal(f, err)
		}
		rd.Close()
		if m.Type != outTypes[f[strings.LastIndex(f, "."):]] || m.Size < 100 {
			t.Fatalf("%+v", m)
		}
	}
	if !e.failed[sha(store, "/private/music/bad.mp3")] {
		t.Fatal("bad.mp3 not marked failed")
	}
}

func sha(s *overlay.Store, p string) string {
	m, rd, _ := s.Get(p)
	rd.Close()
	return m.SHA256
}

func TestRecord(t *testing.T) {
	for p, want := range map[string]bool{
		"/music/0123456789abcdef/meta.json":   true,
		"/music/0123456789abcdef/cover.jpg":   true,
		"/music/0123456789abcdef/a64.mp4":     false,
		"/music/0123456789abcdef/master.m3u8": false,
		"/music/meta.json":                    false,
		"/blog/0123456789abcdef/meta.json":    false,
	} {
		if Record(p) != want {
			t.Errorf("Record(%q) = %v", p, !want)
		}
	}
}
