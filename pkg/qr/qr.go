// Package qr encodes text as a QR code (ISO/IEC 18004): byte mode, error correction
// level M (about 15% of the code can be damaged), versions 1-10 (up to 213 bytes, plenty
// for a URL). Self-contained: the standard library only.
//
//	c, err := qr.Encode("https://cobin.io/")
//	c.SVG()      // for a page
//	c.Terminal() // for a terminal: two rows of modules per line
package qr

import (
	"errors"
	"fmt"
	"strings"
)

// Code is an encoded QR code: Size x Size modules, Dark(x, y) for each.
type Code struct {
	Size    int
	Version int
	Mask    int
	dark    [][]bool // [y][x]
}

// Dark reports whether the module at column x, row y is dark (false outside the code).
func (c *Code) Dark(x, y int) bool {
	return x >= 0 && y >= 0 && x < c.Size && y < c.Size && c.dark[y][x]
}

// ErrTooLong: the text doesn't fit in version 10.
var ErrTooLong = errors.New("qr: text too long")

// Error correction level M, by version: EC codewords per block, then
// (blocks, data codewords per block) for each group.
var blocksM = [11]struct {
	ec       int
	groups   [2][2]int
	align    []int // alignment pattern centers
	capacity int   // data codewords
}{
	1:  {10, [2][2]int{{1, 16}}, nil, 16},
	2:  {16, [2][2]int{{1, 28}}, []int{6, 18}, 28},
	3:  {26, [2][2]int{{1, 44}}, []int{6, 22}, 44},
	4:  {18, [2][2]int{{2, 32}}, []int{6, 26}, 64},
	5:  {24, [2][2]int{{2, 43}}, []int{6, 30}, 86},
	6:  {16, [2][2]int{{4, 27}}, []int{6, 34}, 108},
	7:  {18, [2][2]int{{4, 31}}, []int{6, 22, 38}, 124},
	8:  {22, [2][2]int{{2, 38}, {2, 39}}, []int{6, 24, 42}, 154},
	9:  {22, [2][2]int{{3, 36}, {2, 37}}, []int{6, 26, 46}, 182},
	10: {26, [2][2]int{{4, 43}, {1, 44}}, []int{6, 28, 50}, 216},
}

// Encode makes the smallest QR code that holds text.
func Encode(text string) (*Code, error) { return encode(text, -1) }

// encode with mask 0-7, or -1 for the one easiest to scan.
func encode(text string, mask int) (*Code, error) {
	data := []byte(text)
	version := 0
	for v := 1; v <= 10; v++ {
		count := 8
		if v >= 10 {
			count = 16
		}
		if 4+count+8*len(data) <= 8*blocksM[v].capacity {
			version = v
			break
		}
	}
	if version == 0 {
		return nil, ErrTooLong
	}
	codewords := interleave(version, dataCodewords(version, data))

	c := newGrid(version)
	c.placeData(codewords)
	best, bestScore := 0, -1
	for m := 0; m < 8; m++ {
		c.applyMask(m)
		c.drawFormat(m)
		if s := c.penalty(); bestScore < 0 || s < bestScore {
			best, bestScore = m, s
		}
		c.applyMask(m) // undo (XOR)
	}
	if mask >= 0 {
		best = mask
	}
	c.applyMask(best)
	c.drawFormat(best)
	return &Code{Size: c.size, Version: version, Mask: best, dark: c.dark}, nil
}

// dataCodewords: mode, length, the bytes, terminator, padding.
func dataCodewords(version int, data []byte) []byte {
	var b bitBuffer
	b.add(0b0100, 4) // byte mode
	if version >= 10 {
		b.add(len(data), 16)
	} else {
		b.add(len(data), 8)
	}
	for _, x := range data {
		b.add(int(x), 8)
	}
	capBits := 8 * blocksM[version].capacity
	b.add(0, min(4, capBits-b.n))
	b.add(0, (8-b.n%8)%8)
	for pad := 0; b.n < capBits; pad ^= 1 {
		b.add([]int{0xEC, 0x11}[pad], 8)
	}
	return b.bytes
}

type bitBuffer struct {
	bytes []byte
	n     int
}

func (b *bitBuffer) add(v, bits int) {
	for i := bits - 1; i >= 0; i-- {
		if b.n%8 == 0 {
			b.bytes = append(b.bytes, 0)
		}
		if v>>i&1 == 1 {
			b.bytes[b.n/8] |= 0x80 >> (b.n % 8)
		}
		b.n++
	}
}

// interleave splits data into blocks, adds each block's error correction, and
// interleaves the blocks' data codewords, then their EC codewords.
func interleave(version int, data []byte) []byte {
	spec := blocksM[version]
	var blocks, ecs [][]byte
	for _, g := range spec.groups {
		for range g[0] {
			blocks = append(blocks, data[:g[1]])
			data = data[g[1]:]
		}
	}
	div := rsDivisor(spec.ec)
	for _, blk := range blocks {
		ecs = append(ecs, rsRemainder(blk, div))
	}
	var out []byte
	for i := 0; ; i++ {
		any := false
		for _, blk := range blocks {
			if i < len(blk) {
				out = append(out, blk[i])
				any = true
			}
		}
		if !any {
			break
		}
	}
	for i := range spec.ec {
		for _, ec := range ecs {
			out = append(out, ec[i])
		}
	}
	return out
}

// GF(256) with the QR polynomial x^8 + x^4 + x^3 + x^2 + 1.
func gfMul(x, y byte) byte {
	var z int
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ (z>>7)*0x11D
		z ^= int(y>>i&1) * int(x)
	}
	return byte(z)
}

// rsDivisor is the generator polynomial of degree n (leading 1 omitted).
func rsDivisor(n int) []byte {
	d := make([]byte, n)
	d[n-1] = 1
	root := byte(1)
	for range n {
		for j := range d {
			d[j] = gfMul(d[j], root)
			if j+1 < n {
				d[j] ^= d[j+1]
			}
		}
		root = gfMul(root, 2)
	}
	return d
}

func rsRemainder(data, div []byte) []byte {
	r := make([]byte, len(div))
	for _, b := range data {
		f := b ^ r[0]
		copy(r, r[1:])
		r[len(r)-1] = 0
		for i := range r {
			r[i] ^= gfMul(div[i], f)
		}
	}
	return r
}

type grid struct {
	size     int
	version  int
	dark     [][]bool
	function [][]bool // finder, timing, alignment, format and version modules
}

func newGrid(version int) *grid {
	size := 17 + 4*version
	g := &grid{size: size, version: version}
	g.dark, g.function = make([][]bool, size), make([][]bool, size)
	for y := range size {
		g.dark[y], g.function[y] = make([]bool, size), make([]bool, size)
	}
	for i := range size { // timing patterns
		g.set(6, i, i%2 == 0)
		g.set(i, 6, i%2 == 0)
	}
	for _, p := range [][2]int{{3, 3}, {size - 4, 3}, {3, size - 4}} { // finders, with separators
		for dy := -4; dy <= 4; dy++ {
			for dx := -4; dx <= 4; dx++ {
				x, y := p[0]+dx, p[1]+dy
				if x >= 0 && y >= 0 && x < size && y < size {
					d := max(abs(dx), abs(dy))
					g.set(x, y, d != 2 && d != 4)
				}
			}
		}
	}
	al := blocksM[version].align
	for i, ay := range al {
		for j, ax := range al {
			if (i == 0 && j == 0) || (i == 0 && j == len(al)-1) || (i == len(al)-1 && j == 0) {
				continue // a finder's corner
			}
			for dy := -2; dy <= 2; dy++ {
				for dx := -2; dx <= 2; dx++ {
					g.set(ax+dx, ay+dy, max(abs(dx), abs(dy)) != 1)
				}
			}
		}
	}
	g.drawFormat(0) // reserves the format modules
	if version >= 7 {
		rem := version
		for range 12 {
			rem = rem<<1 ^ (rem>>11)*0x1F25
		}
		bits := version<<12 | rem
		for i := range 18 {
			on := bits>>i&1 == 1
			a, b := size-11+i%3, i/3
			g.set(a, b, on)
			g.set(b, a, on)
		}
	}
	return g
}

func (g *grid) set(x, y int, dark bool) {
	g.dark[y][x] = dark
	g.function[y][x] = true
}

// drawFormat writes the level M and mask bits, in both copies, and the dark module.
func (g *grid) drawFormat(mask int) {
	data := 0b00<<3 | mask // level M is 00
	rem := data
	for range 10 {
		rem = rem<<1 ^ (rem>>9)*0x537
	}
	bits := (data<<10 | rem) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := range 6 {
		g.set(8, i, bit(i))
	}
	g.set(8, 7, bit(6))
	g.set(8, 8, bit(7))
	g.set(7, 8, bit(8))
	for i := 9; i < 15; i++ {
		g.set(14-i, 8, bit(i))
	}
	for i := range 8 {
		g.set(g.size-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		g.set(8, g.size-15+i, bit(i))
	}
	g.set(8, g.size-8, true)
}

// placeData fills the other modules in the zigzag order, two columns at a time from the
// right, skipping the vertical timing column.
func (g *grid) placeData(data []byte) {
	i := 0
	for right := g.size - 1; right >= 1; right -= 2 {
		if right == 6 {
			right = 5
		}
		up := (right+1)&2 == 0
		for v := range g.size {
			y := v
			if up {
				y = g.size - 1 - v
			}
			for j := range 2 {
				x := right - j
				if !g.function[y][x] && i < len(data)*8 {
					g.dark[y][x] = data[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (g *grid) applyMask(m int) {
	for y := range g.size {
		for x := range g.size {
			if g.function[y][x] {
				continue
			}
			var flip bool
			switch m {
			case 0:
				flip = (x+y)%2 == 0
			case 1:
				flip = y%2 == 0
			case 2:
				flip = x%3 == 0
			case 3:
				flip = (x+y)%3 == 0
			case 4:
				flip = (x/3+y/2)%2 == 0
			case 5:
				flip = x*y%2+x*y%3 == 0
			case 6:
				flip = (x*y%2+x*y%3)%2 == 0
			case 7:
				flip = ((x+y)%2+x*y%3)%2 == 0
			}
			if flip {
				g.dark[y][x] = !g.dark[y][x]
			}
		}
	}
}

// penalty scores a masked code: lower is easier to scan.
func (g *grid) penalty() int {
	n := g.size
	score := 0
	at := func(x, y int, vertical bool) bool {
		if vertical {
			return g.dark[x][y]
		}
		return g.dark[y][x]
	}
	for _, vert := range []bool{false, true} {
		for y := range n {
			run := 1
			for x := 1; x <= n; x++ {
				if x < n && at(x, y, vert) == at(x-1, y, vert) {
					run++
					continue
				}
				if run >= 5 {
					score += 3 + run - 5
				}
				run = 1
			}
			// 1:1:3:1:1 finder-like, with 4 light modules on a side
			for x := 0; x+11 <= n; x++ {
				var s strings.Builder
				for k := range 11 {
					s.WriteByte("01"[b2i(at(x+k, y, vert))])
				}
				if p := s.String(); p == "10111010000" || p == "00001011101" {
					score += 40
				}
			}
		}
	}
	dark := 0
	for y := range n {
		for x := range n {
			if g.dark[y][x] {
				dark++
			}
			if x+1 < n && y+1 < n {
				c := g.dark[y][x]
				if c == g.dark[y][x+1] && c == g.dark[y+1][x] && c == g.dark[y+1][x+1] {
					score += 3
				}
			}
		}
	}
	total := n * n
	k := abs(dark*20-total*10) / total // 5% steps away from half dark
	return score + 10*k
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// SVG draws the code with a 4-module quiet zone, dark on light, scaled to its container.
func (c *Code) SVG() string {
	n := c.Size + 8
	var p strings.Builder
	for y := range c.Size {
		for x := range c.Size {
			if c.Dark(x, y) {
				fmt.Fprintf(&p, "M%d %dh1v1h-1z", x+4, y+4)
			}
		}
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges">`+
		`<rect width="%d" height="%d" fill="#fff"/><path d="%s" fill="#000"/></svg>`, n, n, n, n, p.String())
}

// Terminal draws the code with half blocks, two rows per line, black on white (ANSI
// colors, so it scans on dark and light terminals alike), with a 2-module quiet zone.
func (c *Code) Terminal() string {
	const q = 2
	var b strings.Builder
	for y := -q; y < c.Size+q; y += 2 {
		b.WriteString("\x1b[30;47m")
		for x := -q; x < c.Size+q; x++ {
			top, bottom := c.Dark(x, y), c.Dark(x, y+1)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\x1b[0m\n")
	}
	return b.String()
}
