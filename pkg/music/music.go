// Package music turns the audio uploaded under /private/music/ (never served) into HLS
// under /music/<id>/, at 64 and 128 kbps AAC, with ffmpeg:
//
//	/music/<id>/master.m3u8         both bitrates; players switch with the connection
//	/music/<id>/a64.m3u8, a64.mp4   each bitrate is one file, fetched in 6s byte ranges
//	/music/<id>/a128.m3u8, a128.mp4
//	/music/<id>/cover.jpg           the file's own cover art, if it has one
//	/music/<id>/meta.json           Track; written last, so it marks a finished track
//
// Edit changes a track's names, credit and cover in meta.json (the files stay as they are).
//
// <id> is the start of the original's sha256. A deleted (or replaced) original takes its
// /music/<id>/ with it.
package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"cobin.io/pkg/overlay"
)

const (
	Sources = "/private/music/" // the originals
	Out     = "/music/"         // what's served
)

// Track is a converted track, as meta.json and GET /api/music have it.
type Track struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"` // the original's path under Sources, for a title without tags
	SHA256   string    `json:"sha256"`
	Title    string    `json:"title,omitempty"`
	Artist   string    `json:"artist,omitempty"`
	Album    string    `json:"album,omitempty"`
	Credit   string    `json:"credit,omitempty"`   // e.g. "Artist, CC BY 4.0, freemusicarchive.org/…"
	Duration float64   `json:"duration,omitempty"` // seconds
	Cover    bool      `json:"cover,omitempty"`
	Encoded  time.Time `json:"encoded"`
}

// URL of the track's master playlist; CoverURL of its cover.jpg.
func (t Track) URL() string      { return Out + t.ID + "/master.m3u8" }
func (t Track) CoverURL() string { return Out + t.ID + "/cover.jpg" }

var audioExt = map[string]bool{
	".mp3": true, ".m4a": true, ".aac": true, ".ogg": true, ".oga": true, ".opus": true,
	".flac": true, ".wav": true, ".weba": true, ".webm": true, ".aif": true, ".aiff": true,
	".alac": true, ".wma": true,
}

// IsSource reports whether m is an original to convert.
func IsSource(m overlay.Meta) bool {
	return strings.HasPrefix(m.Path, Sources) &&
		(strings.HasPrefix(m.Type, "audio/") || audioExt[strings.ToLower(path.Ext(m.Path))])
}

func idOf(sha string) string { return sha[:16] }

var outDir = regexp.MustCompile(`^/music/([0-9a-f]{16})/`)

// Record says whether p is a track's meta.json or cover.jpg, which stay in the overlay: the
// track list and Edit read them, and a meta.json marks the track done, so the encoder leaves
// it be once its audio files are pruned (GitHub Pages serves those, from the repo's music/).
func Record(p string) bool {
	g := outDir.FindStringSubmatch(p)
	return g != nil && (p == Out+g[1]+"/meta.json" || p == Out+g[1]+"/cover.jpg")
}

// Tracks lists the converted tracks, by name.
func Tracks(store *overlay.Store) []Track {
	var out []Track
	for _, m := range store.List(Out) {
		if g := outDir.FindStringSubmatch(m.Path); g == nil || m.Path != Out+g[1]+"/meta.json" {
			continue
		}
		if t, err := readTrack(store, m.Path); err == nil {
			out = append(out, t)
		}
	}
	slices.SortFunc(out, func(a, b Track) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// Changes is an edit: each field given replaces the track's ("" clears it).
type Changes struct {
	Title  *string `json:"title"`
	Artist *string `json:"artist"`
	Album  *string `json:"album"`
	Credit *string `json:"credit"`
	Cover  *bool   `json:"cover"` // false deletes cover.jpg; true needs one uploaded
}

var ErrNotFound = errors.New("no such track")

// Edit applies c to track id's meta.json.
func Edit(store *overlay.Store, id string, c Changes) (Track, error) {
	p := Out + id + "/meta.json"
	if !outDir.MatchString(Out + id + "/") {
		return Track{}, ErrNotFound
	}
	t, err := readTrack(store, p)
	if err != nil {
		return Track{}, ErrNotFound
	}
	for _, f := range []struct {
		from *string
		to   *string
	}{{c.Title, &t.Title}, {c.Artist, &t.Artist}, {c.Album, &t.Album}, {c.Credit, &t.Credit}} {
		if f.from != nil {
			*f.to = strings.TrimSpace(*f.from)
		}
	}
	if c.Cover != nil {
		cover := Out + id + "/cover.jpg"
		if *c.Cover {
			_, rd, err := store.Get(cover)
			if err != nil {
				return Track{}, errors.New("upload " + cover + " first")
			}
			rd.Close()
		} else {
			store.Delete(cover)
		}
		t.Cover = *c.Cover
	}
	mb, _ := json.MarshalIndent(t, "", "  ")
	_, err = store.Put(p, "application/json", mb)
	return t, err
}

func readTrack(store *overlay.Store, p string) (Track, error) {
	_, rd, err := store.Get(p)
	if err != nil {
		return Track{}, err
	}
	defer rd.Close()
	var t Track
	err = json.NewDecoder(io.LimitReader(rd, 1<<20)).Decode(&t)
	return t, err
}

// New returns an encoder for store; Run starts it.
func New(store *overlay.Store, log *slog.Logger) *Encoder {
	return &Encoder{Store: store, Log: log, kick: make(chan struct{}, 1), failed: map[string]bool{},
		Timeout: 15 * time.Minute}
}

// Encoder converts new originals in the background, one at a time, at low priority.
type Encoder struct {
	Store   *overlay.Store
	Log     *slog.Logger
	FFmpeg  string // path; "" finds it in $PATH
	FFprobe string
	Timeout time.Duration // per track (default 15m)

	kick   chan struct{}
	mu     sync.Mutex
	failed map[string]bool // sha256s that didn't convert; not retried until a restart
}

// Available reports whether ffmpeg and ffprobe are installed, filling in their paths.
func (e *Encoder) Available() bool {
	var err1, err2 error
	if e.FFmpeg == "" {
		e.FFmpeg, err1 = exec.LookPath("ffmpeg")
	}
	if e.FFprobe == "" {
		e.FFprobe, err2 = exec.LookPath("ffprobe")
	}
	return err1 == nil && err2 == nil
}

// Changed tells the encoder a file under p changed; it catches up shortly.
func (e *Encoder) Changed(p string) {
	if e == nil || (!strings.HasPrefix(p, Sources) && !strings.HasPrefix(p, Out)) {
		return
	}
	select {
	case e.kick <- struct{}{}:
	default:
	}
}

// Run converts what's missing and prunes what's orphaned, then again after each Changed,
// until ctx ends.
func (e *Encoder) Run(ctx context.Context) {
	for {
		e.Sync(ctx)
		select {
		case <-ctx.Done():
			return
		case <-e.kick:
		}
		select { // let a batch of uploads land
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// Sync converts the originals without a track and deletes tracks without an original.
func (e *Encoder) Sync(ctx context.Context) {
	want := map[string]overlay.Meta{} // id -> original
	for _, m := range e.Store.List(Sources) {
		if IsSource(m) {
			want[idOf(m.SHA256)] = m
		}
	}
	have := map[string][]string{} // id -> files
	done := map[string]bool{}
	for _, m := range e.Store.List(Out) {
		if g := outDir.FindStringSubmatch(m.Path); g != nil {
			have[g[1]] = append(have[g[1]], m.Path)
			done[g[1]] = done[g[1]] || m.Path == Out+g[1]+"/meta.json"
		}
	}
	for id, files := range have {
		if _, ok := want[id]; !ok {
			for _, p := range files {
				e.Store.Delete(p)
			}
			e.Log.Info("music: removed", "id", id)
		}
	}
	for id, m := range want {
		if done[id] || ctx.Err() != nil {
			continue
		}
		e.mu.Lock()
		skip := e.failed[m.SHA256]
		e.mu.Unlock()
		if skip {
			continue
		}
		start := time.Now()
		if err := e.encode(ctx, id, m); err != nil {
			e.mu.Lock()
			e.failed[m.SHA256] = true
			e.mu.Unlock()
			e.Log.Warn("music: convert failed", "path", m.Path, "err", err)
			continue
		}
		e.Log.Info("music: converted", "path", m.Path, "id", id, "took", time.Since(start).Round(time.Second))
	}
}

var outTypes = map[string]string{
	".m3u8": "application/vnd.apple.mpegurl",
	".mp4":  "audio/mp4",
	".jpg":  "image/jpeg",
}

func (e *Encoder) encode(ctx context.Context, id string, src overlay.Meta) error {
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "music-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "in"+strings.ToLower(path.Ext(src.Path)))
	if err := e.copyOut(src.Path, in); err != nil {
		return err
	}
	info, err := e.probe(ctx, in)
	if err != nil {
		return err
	}
	out := filepath.Join(dir, "out")
	if err := os.Mkdir(out, 0o755); err != nil {
		return err
	}
	if err := e.run(ctx, e.FFmpeg, HLSArgs(in, out)...); err != nil {
		return err
	}
	t := Track{ID: id, Name: strings.TrimPrefix(src.Path, Sources), SHA256: src.SHA256,
		Title: info.tag("title"), Artist: info.tag("artist"), Album: info.tag("album"),
		Duration: info.duration(), Encoded: time.Now().UTC()}
	if info.hasPicture() && e.run(ctx, e.FFmpeg, CoverArgs(in, filepath.Join(out, "cover.jpg"))...) == nil {
		t.Cover = true
	}
	files, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(out, f.Name()))
		if err != nil {
			return err
		}
		if _, err := e.Store.Put(Out+id+"/"+f.Name(), outTypes[path.Ext(f.Name())], b); err != nil {
			return err
		}
	}
	mb, _ := json.MarshalIndent(t, "", "  ")
	_, err = e.Store.Put(Out+id+"/meta.json", "application/json", mb)
	return err
}

func (e *Encoder) copyOut(p, name string) error {
	_, rd, err := e.Store.Get(p)
	if err != nil {
		return err
	}
	defer rd.Close()
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, rd); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// HLSArgs: both bitrates in one pass, each one fMP4 file in 6s byte ranges, stereo 44.1kHz.
func HLSArgs(in, out string) []string {
	return []string{"-nostdin", "-v", "error", "-y", "-threads", "2", "-i", in,
		"-map", "0:a:0", "-map", "0:a:0", "-c:a", "aac", "-b:a:0", "64k", "-b:a:1", "128k",
		"-ac", "2", "-ar", "44100",
		"-f", "hls", "-hls_time", "6", "-hls_playlist_type", "vod", "-hls_segment_type", "fmp4",
		"-hls_flags", "single_file", "-hls_segment_filename", filepath.Join(out, "a%v.mp4"),
		"-master_pl_name", "master.m3u8", "-var_stream_map", "a:0,name:64 a:1,name:128",
		filepath.Join(out, "a%v.m3u8")}
}

// CoverArgs: the embedded picture, at most 512px.
func CoverArgs(in, out string) []string {
	return []string{"-nostdin", "-v", "error", "-y", "-i", in, "-map", "0:v:0", "-frames:v", "1",
		"-vf", "scale=512:512:force_original_aspect_ratio=decrease", "-q:v", "3", out}
}

// run runs a converter at the lowest CPU priority (with nice, if there is one).
func (e *Encoder) run(ctx context.Context, name string, args ...string) error {
	what := filepath.Base(name)
	if nice, err := exec.LookPath("nice"); err == nil {
		args = append([]string{"-n", "19", name}, args...)
		name = nice
	}
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr strings.Builder
	cmd.Stderr = &limited{&stderr, 4096}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", what, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

type probeInfo struct {
	Format struct {
		Duration string            `json:"duration"`
		Tags     map[string]string `json:"tags"`
	} `json:"format"`
	Streams []struct {
		CodecType   string            `json:"codec_type"`
		Tags        map[string]string `json:"tags"`
		Disposition map[string]int    `json:"disposition"`
	} `json:"streams"`
}

func (e *Encoder) probe(ctx context.Context, in string) (probeInfo, error) {
	var p probeInfo
	out, err := exec.CommandContext(ctx, e.FFprobe, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", in).Output()
	if err != nil {
		var x *exec.ExitError
		if errors.As(err, &x) {
			return p, fmt.Errorf("ffprobe: %s", strings.TrimSpace(string(x.Stderr)))
		}
		return p, err
	}
	if err := json.Unmarshal(out, &p); err != nil {
		return p, err
	}
	for _, s := range p.Streams {
		if s.CodecType == "audio" {
			return p, nil
		}
	}
	return p, errors.New("no audio in it")
}

// tag is a tag from the file (any case), else from its audio stream (Ogg, Opus).
func (p probeInfo) tag(name string) string {
	find := func(tags map[string]string) string {
		for k, v := range tags {
			if strings.EqualFold(k, name) {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	if v := find(p.Format.Tags); v != "" {
		return v
	}
	for _, s := range p.Streams {
		if s.CodecType == "audio" {
			return find(s.Tags)
		}
	}
	return ""
}

func (p probeInfo) duration() float64 {
	d, _ := strconv.ParseFloat(p.Format.Duration, 64)
	return d
}

func (p probeInfo) hasPicture() bool {
	for _, s := range p.Streams {
		if s.CodecType == "video" && s.Disposition["attached_pic"] == 1 {
			return true
		}
	}
	return false
}

// limited keeps the first n bytes written.
type limited struct {
	w *strings.Builder
	n int
}

func (l *limited) Write(b []byte) (int, error) {
	if room := l.n - l.w.Len(); room > 0 {
		l.w.Write(b[:min(len(b), room)])
	}
	return len(b), nil
}
