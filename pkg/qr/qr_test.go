package qr

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// fingerprint of the modules: each code here was decoded with zbar when it was written
func fingerprint(c *Code) string {
	var b strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			b.WriteByte("01"[b2i(c.Dark(x, y))])
		}
	}
	h := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(h[:8])
}

var golden = []struct {
	text    string
	version int
	sum     string
}{
	{"h", 1, "9d1dde5ac05151b2"},
	{"https://cobin.io/#!/", 2, "13a94ba2999f9513"},
	{"https://cobin.io/#!/admin/pair/Ab3_-x9https://cobin.i", 4, "3fb1153234f08500"},
	{strings.Repeat("https://cobin.io/#!/admin/pair/Ab3_-x9", 3)[:114], 7, "3e04f2a62b7053c0"},
	{strings.Repeat("https://cobin.io/#!/admin/pair/Ab3_-x9", 6)[:213], 10, "4602e350d603fedb"},
}

func TestGolden(t *testing.T) {
	for _, g := range golden {
		c, err := Encode(g.text)
		if err != nil {
			t.Fatal(err)
		}
		if c.Version != g.version || c.Size != 17+4*g.version || fingerprint(c) != g.sum {
			t.Errorf("%q: version %d, sum %s; want %d, %s", g.text, c.Version, fingerprint(c), g.version, g.sum)
		}
	}
}

func TestTooLong(t *testing.T) {
	if _, err := Encode(strings.Repeat("x", 214)); err != ErrTooLong {
		t.Fatal(err)
	}
}

func TestRender(t *testing.T) {
	c, _ := Encode("https://cobin.io/")
	if svg := c.SVG(); !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "M4 4h1v1h-1z") {
		t.Fatal(svg[:80]) // the top-left finder's corner is dark
	}
	lines := strings.Split(strings.TrimRight(c.Terminal(), "\n"), "\n")
	if len(lines) != (c.Size+4+1)/2 {
		t.Fatal(len(lines))
	}
}
