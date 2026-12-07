package api

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"cobin.io/pkg/music"
	"cobin.io/pkg/overlay"
)

func TestMusic(t *testing.T) {
	store, _ := overlay.Open("")
	store.Put("/music/0123456789abcdef/meta.json", "", []byte(`{"id":"0123456789abcdef","name":"b.flac","title":"B","cover":true}`))
	store.Put("/music/fedcba9876543210/meta.json", "", []byte(`{"id":"fedcba9876543210","name":"Album/a.mp3"}`))
	store.Put("/music/old.mp3", "audio/mpeg", []byte("x"))
	store.Put("/private/music/b.flac", "", []byte("x"))

	rec := httptest.NewRecorder()
	New(Config{Overlay: store}).ServeHTTP(rec, httptest.NewRequest("GET", "/api/music", nil))
	var out struct{ Tracks []track }
	json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 200 || len(out.Tracks) != 2 || out.Tracks[0].Name != "Album/a.mp3" || out.Tracks[0].Cover != "" ||
		out.Tracks[1].URL != "/music/0123456789abcdef/master.m3u8" || out.Tracks[1].Cover != "/music/0123456789abcdef/cover.jpg" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestMusicEdit(t *testing.T) {
	store, _ := overlay.Open("")
	id := "0123456789abcdef"
	store.Put("/music/"+id+"/meta.json", "", []byte(`{"id":"`+id+`","name":"b.flac","title":"B","artist":"X"}`))
	h := New(Config{Overlay: store})
	cover := true
	if _, err := music.Edit(store, id, music.Changes{Cover: &cover}); err == nil {
		t.Fatal("cover without cover.jpg")
	}
	store.Put("/music/"+id+"/cover.jpg", "image/jpeg", []byte("jpg"))
	title, artist := " New ", ""
	if _, err := music.Edit(store, id, music.Changes{Title: &title, Artist: &artist, Cover: &cover}); err != nil {
		t.Fatal(err)
	}
	if _, err := music.Edit(store, "nope", music.Changes{}); !errors.Is(err, music.ErrNotFound) {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/music", nil))
	var out struct{ Tracks []track }
	json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Tracks) != 1 || out.Tracks[0].Title != "New" || out.Tracks[0].Artist != "" ||
		!strings.HasPrefix(out.Tracks[0].Cover, "/music/"+id+"/cover.jpg?v=") {
		t.Fatalf("%s", rec.Body)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("PATCH", "/api/music/"+id, strings.NewReader(`{"title":"x"}`)))
	if rec.Code < 400 {
		t.Fatalf("unsigned edit: %d", rec.Code)
	}
	off := false
	music.Edit(store, id, music.Changes{Cover: &off})
	if _, _, err := store.Get("/music/" + id + "/cover.jpg"); err == nil {
		t.Fatal("cover kept")
	}
}
