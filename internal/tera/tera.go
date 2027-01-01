// Package tera writes the game's own kind of ground: a terrain scene, TerrainArc/<name>.tscb and its tiles.
//
// A scene is a square cut in four, each of them in four, and so on; each square of each size is a tile of 256 by 256
// steps, so what is far is drawn from a large one and what is near from a small one. A tile has its heights, which of the
// game's ninety grounds lie at each step (up to four of them, mixed), and the light baked for it. The grounds are the
// game's own, the same ninety for every map: soil, grass, sand, snow, rock, each with its picture, its relief, and how
// Link's feet sink into it.
package tera

import (
	"encoding/binary"
	"fmt"
	"math"
)

var le = binary.LittleEndian

const (
	// Side is how many points a tile has each way: 256 steps, the point after the last, and a border.
	Side = 260
	// Border is the first point that is the tile's own.
	Border = 2
	// Unit is what the scene's file counts squares in, Tall what it counts heights in: metres.
	Unit = 500.0
	Tall = 800.0
)

// gobs is how large a picture of four bytes a point is in the graphics card's order.
const gobs = 17 * 48 * 512

// card puts rows of four-byte points in the order the graphics card reads: blocks of 64 bytes by 128 rows, and in those
// pieces of 64 bytes by 8 rows, in which 16 bytes go together.
func card(rows []byte) []byte {
	const pitch, wide = Side * 4, 17
	out := make([]byte, gobs)
	for y := 0; y < Side; y++ {
		for x := 0; x < pitch; x += 16 {
			s := x / 16
			in := y&1 | (y>>1&1)<<1 | (s&1)<<2 | (y>>2&1)<<3 | (s>>1&1)<<4
			at := (y/128*wide*16+x/64*16)*512 + (y%128)/8*512 + in*16
			copy(out[at:at+16], rows[y*pitch+x:min(y*pitch+x+16, (y+1)*pitch)])
		}
	}
	return out
}

// tile is a tile's file: its head, and the body in a frame.
func tile(body []byte, frame func([]byte) []byte) []byte {
	z := frame(body)
	out := append([]byte("TARB"), 1, 0, 0, 0, 1, 0, 0x14, 0)
	out = le.AppendUint32(out, uint32(len(body)))
	out = le.AppendUint32(out, uint32(len(z)))
	return append(out, z...)
}

func words(l ...uint32) (b []byte) {
	for _, v := range l {
		b = le.AppendUint32(b, v)
	}
	return
}

// Heights is a tile's heights, of Side by Side points, in metres.
func Heights(h []float32, frame func([]byte) []byte) []byte {
	rows := make([]byte, 0, 4*len(h))
	for _, v := range h { // (in steps of 12 mm, as the game's are)
		rows = le.AppendUint32(rows, math.Float32bits(float32(math.Round(float64(v)/Tall*65535)/65535)))
	}
	// (once for the processor: each is how much it differs from the one before, its bytes sorted by their weight so that
	// they pack well, the lowest in two halves)
	const n = Side * Side
	plain := make([]byte, 4*n)
	was := uint32(0)
	for i := 0; i < n; i++ {
		if i%Side == 0 { // (each row by itself: the game reads a row that goes on from the last as garbage, and draws nothing there)
			was = 0
		}
		v := le.Uint32(rows[4*i:])
		d := v - was + 0x78
		was = v
		shift := uint(4 * (1 - i%2))
		plain[i/2] |= byte(d&15) << shift
		plain[n/2+i/2] |= byte(d>>4&15) << shift
		for k := 1; k < 4; k++ {
			plain[k*n+i] = byte(d >> (8 * k))
		}
	}
	b := words(0x01020401, 0x0b, 0x81, 0x101, 0, 0x0b, 0x7a4f0101, 0x18, uint32(len(plain)), 0, 0, uint32(len(plain))+8, gobs)
	return tile(append(append(b, plain...), card(rows)...), frame)
}

// Ground is what lies at a point: up to four of the game's grounds, and how much of each, 255 in all.
type Ground struct {
	Of, Much [4]uint8
}

// Grounds is a tile's grounds.
func Grounds(g []Ground, frame func([]byte) []byte) []byte {
	a, b := make([]byte, 0, 4*len(g)), make([]byte, 0, 4*len(g))
	for _, p := range g {
		for k := range p.Of {
			if p.Much[k] == 0 {
				p.Of[k] = 127
			}
		}
		a, b = append(a, p.Of[:]...), append(b, p.Much[:]...)
	}
	h := words(0x02020401, 0x06060606, 1, 0x100, 0, 0x06060606, 0x7a4f0101, 0, 0, 0, 0, 8, 2*gobs)
	return tile(append(append(h, card(a)...), card(b)...), frame)
}

// What a tile has.
const (
	HasHeights = 0
	HasNormals = 0x100 // (made of the heights by the game)
	HasGrounds = 0x2000
	HasShade   = 0x5100
	HasLight   = 0x5200
)

// Square is one of a scene's tiles: its middle and its side, in Units; what it has; between which heights, in Talls.
type Square struct {
	X, Z, Side float32
	Name       string
	Has        []uint32
	Low, High  float32
}

// Name is how a tile's files are called: by how large the scene is (as often as two goes into its Units; the whole's own
// name says 1 in all), by how often it was cut, and which of the pieces it is.
func Name(size, level, x, z int) string {
	if level == 0 {
		return "1000000000"
	}
	n := 0
	for i := 0; i < level; i++ {
		n |= (x>>i&1)<<(2*i) | (z>>i&1)<<(2*i+1)
	}
	return fmt.Sprintf("%d%d%08X", size, level, n)
}

// Scene writes a scene's file. like is one of the game's: what comes before the tiles, the ninety grounds among it, is
// the same in all of them, but for how large the scene is.
func Scene(like []byte, l []Square) ([]byte, error) {
	bad := fmt.Errorf("the game's terrain file is not as expected")
	if len(like) < 0x200 || string(like[:4]) != "TSCB" {
		return nil, bad
	}
	u := func(o int) int { return int(le.Uint32(like[o:])) }
	kinds, grounds, squares := u(0x30), u(0x34), u(0x38)
	table := 0x78 + u(0x78)
	words_ := 0x10 + u(0x0c)
	if kinds != 6 || grounds != 90 || squares < 1 || table+4*squares > len(like) || words_ > len(like) || table < 0x200 {
		return nil, bad
	}
	first := table // (the squares come last but for the names)
	old := table + u(table)
	if old+0x68 > len(like) {
		return nil, bad
	}
	names := old + 0x60 + u(old+0x60)
	if names <= words_ || names > len(like) {
		return nil, bad
	}
	out := append([]byte(nil), like[:first]...)
	size := func(s Square) int { return 0x68 + 4*len(s.Has) + 0x40*len(s.Has) }
	at := first + 4*len(l)
	for i, s := range l {
		out = le.AppendUint32(out, uint32(at-(first+4*i)))
		at += size(s)
	}
	text := append([]byte(nil), like[words_:names]...)
	named := make([]int, len(l))
	for i, s := range l {
		named[i] = at + len(text)
		text = append(text, s.Name...)
		text = append(text, 0)
		for len(text)%4 != 0 {
			text = append(text, 0)
		}
	}
	for i, s := range l {
		start, b := len(out), make([]byte, size(s))
		f := func(o int, v float32) { le.PutUint32(b[o:], math.Float32bits(v)) }
		f(0, s.X)
		f(4, s.Z)
		f(8, s.Side)
		le.PutUint32(b[0x20:], uint32(len(s.Has)))
		le.PutUint32(b[0x40:], 1)
		le.PutUint32(b[0x60:], uint32(named[i]-start-0x60))
		le.PutUint32(b[0x64:], 4)
		for k, h := range s.Has {
			o := 0x68 + 4*len(s.Has) + 0x40*k
			le.PutUint32(b[0x68+4*k:], uint32(o-(0x68+4*k)))
			le.PutUint32(b[o:], h)
			if h == HasHeights {
				f(o+0x20, s.Low)
				f(o+0x24, s.High)
			}
		}
		out = append(out, b...)
	}
	if len(out) != at {
		return nil, bad
	}
	// (what points at the words, from where it is)
	move := at - words_
	shift := func(o int) {
		if v := int(le.Uint32(out[o:])); v != 0 && o+v >= words_ && o+v < names {
			le.PutUint32(out[o:], uint32(v+move))
		}
	}
	le.PutUint32(out[0x0c:], uint32(at-0x10))
	for _, o := range []int{0x5c, 0x60} {
		shift(o)
	}
	for k := 0; k < kinds; k++ {
		p := 0x7c + 4*k
		p += u(p)
		if p+0x80 > table {
			return nil, bad
		}
		for o := 0x60; o < 0x70; o += 4 {
			shift(p + o)
		}
	}
	le.PutUint32(out[0x38:], uint32(len(l)))
	return append(out, text...), nil
}
