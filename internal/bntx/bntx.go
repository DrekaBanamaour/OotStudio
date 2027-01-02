// Package bntx writes the texture files the game reads, and reads what one of the game's is like: its size, its format
// and its levels. It holds one picture a file, laid out as the Switch 2's graphics chip wants it. A port of Longshot's
// writer (game/crates/content/src/assets/bntx.rs), which is under the GNU GPL, version 3 or later.
package bntx

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Formats this writes: eight bits a channel, plain or sRGB.
const (
	RGBA8     = 0x0B01
	RGBA8SRGB = 0x0B06
	BC7       = 0x2001 // packed: WritePacked
	BC7SRGB   = 0x2006
)

var le = binary.LittleEndian

// block is a format's block: pixels across and down, and bytes.
func block(format uint32) (w, h, n int) {
	switch ch := format >> 8; {
	case ch == 0x02:
		return 1, 1, 1
	case ch == 0x09:
		return 1, 1, 2
	case ch == 0x0B, ch == 0x0C:
		return 1, 1, 4
	case ch == 0x1A, ch == 0x1D:
		return 4, 4, 8
	case ch == 0x2D:
		return 4, 4, 16
	case ch == 0x2F:
		return 5, 5, 16
	case ch >= 0x1B && ch <= 0x20:
		return 4, 4, 16
	}
	return 0, 0, 0
}

type level struct{ at, size, bh, w, h int }

func up(a, b int) int { return (a + b - 1) / b }

func layout(format uint32, w, h, levels, bh int) (l []level, total int) {
	bw, bhp, n := block(format)
	for i := 0; i < levels; i++ {
		lw, lh := max(w>>i, 1), max(h>>i, 1)
		cols, rows, b := up(lw, bw), up(lh, bhp), bh
		for b > 0 && 8<<(b-1) >= rows {
			b--
		}
		size := up(cols*n, 64) * up(rows, 8<<b) * (512 << b)
		l = append(l, level{total, size, b, lw, lh})
		total += size
	}
	return
}

func height(format uint32, h int) int {
	_, b, _ := block(format)
	rows := up(h, b)
	switch g := (rows + rows/2) / 8; {
	case g >= 16:
		return 4
	case g >= 8:
		return 3
	case g >= 4:
		return 2
	case g >= 2:
		return 1
	}
	return 0
}

// place is where a byte of a level is kept.
func place(x, y, gobs, pitch int) int {
	a := y/(8*gobs)*512*gobs*pitch + x/64*512*gobs + y%(8*gobs)/8*512
	return a + (x&63>>5<<8 | y&7>>2<<7 | x&31>>4<<6 | y>>1&1<<5 | y&1<<4 | x&15)
}

func errSize(w, h, n int) error {
	return fmt.Errorf("a picture is 1 to 8192 pixels a side: %d by %d, %d bytes", w, h, n)
}

// Write makes a file of a picture: rows from the top, four bytes a pixel, its colour not multiplied by its alpha. Its
// smaller levels are made here, down to one pixel, when mips is set.
func Write(name string, format uint32, w, h int, rgba []byte, mips bool) ([]byte, error) {
	if format != RGBA8 && format != RGBA8SRGB {
		return nil, fmt.Errorf("format %#x is not one this writes", format)
	}
	if w < 1 || h < 1 || w > 8192 || h > 8192 || len(rgba) != w*h*4 {
		return nil, errSize(w, h, len(rgba))
	}
	if len(name) < 1 || len(name) > 127 {
		return nil, fmt.Errorf("a texture's name is 1 to 127 bytes")
	}
	levels := 1
	for mips && levels < 15 && (w>>levels != 0 || h>>levels != 0) {
		levels++
	}
	bh := height(format, h)
	lay, total := layout(format, w, h, levels, bh)
	data := make([]byte, total)
	img, iw, ih := rgba, w, h
	for i, l := range lay {
		if i > 0 {
			img = halve(img, iw, ih, format == RGBA8SRGB)
			iw, ih = l.w, l.h
		}
		pitch, out := up(l.w*4, 64), data[l.at:l.at+l.size]
		for y := 0; y < l.h; y++ {
			for x := 0; x < l.w; x++ {
				copy(out[place(x*4, y, 1<<l.bh, pitch):], img[4*(y*l.w+x):][:4])
			}
		}
	}
	return file(name, format, w, h, lay, bh, data), nil
}

// WritePacked makes a file of a picture in BC7 with its smaller levels, each packed by pack. channels says where each
// channel is read from, as Info has them.
func WritePacked(name string, srgb bool, channels [4]byte, w, h int, rgba []byte, pack func(px []byte, w, h int) []byte) ([]byte, error) {
	if w < 1 || h < 1 || w > 8192 || h > 8192 || len(rgba) != w*h*4 {
		return nil, errSize(w, h, len(rgba))
	}
	if len(name) < 1 || len(name) > 127 {
		return nil, fmt.Errorf("a texture's name is 1 to 127 bytes")
	}
	format := uint32(BC7)
	if srgb {
		format = BC7SRGB
	}
	levels := 1
	for levels < 15 && (w>>levels != 0 || h>>levels != 0) {
		levels++
	}
	bh := height(format, h)
	lay, total := layout(format, w, h, levels, bh)
	data := make([]byte, total)
	img, iw, ih := rgba, w, h
	for i, l := range lay {
		if i > 0 {
			img = halve(img, iw, ih, srgb)
			iw, ih = l.w, l.h
		}
		cols, rows := up(l.w, 4), up(l.h, 4)
		b, pitch, out := pack(img, l.w, l.h), up(cols*16, 64), data[l.at:l.at+l.size]
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				copy(out[place(x*16, y, 1<<l.bh, pitch):], b[16*(y*cols+x):][:16])
			}
		}
	}
	f := file(name, format, w, h, lay, bh, data)
	o, err := Read(f)
	if err != nil {
		return nil, err
	}
	copy(f[o.channelsAt:], channels[:])
	return f, nil
}

// Formats of the game's baked light: two channels, and light brighter than white.
const (
	BC5 = 0x1E01
	BC6 = 0x1F0A
)

// WriteLayers makes a file of pictures of one size in layers (one: a plain picture), with no smaller levels: layers holds
// each one's blocks, rows from the top, 16 bytes a block.
func WriteLayers(name string, format uint32, channels [4]byte, w, h int, layers [][]byte) ([]byte, error) {
	cols, rows := up(w, 4), up(h, 4)
	if _, _, n := block(format); n != 16 || w < 1 || h < 1 || len(layers) < 1 || len(name) < 1 || len(name) > 127 {
		return nil, fmt.Errorf("no such picture")
	}
	lay, one := layout(format, w, h, 1, height(format, h))
	l := lay[0]
	data := make([]byte, one*len(layers))
	for i, b := range layers {
		if len(b) != 16*cols*rows {
			return nil, errSize(w, h, len(b))
		}
		pitch, out := up(cols*16, 64), data[i*one:]
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				copy(out[place(x*16, y, 1<<l.bh, pitch):], b[16*(y*cols+x):][:16])
			}
		}
	}
	f := file(name, format, w, h, lay, l.bh, data)
	o, err := Read(f)
	if err != nil {
		return nil, err
	}
	copy(f[o.channelsAt:], channels[:])
	if len(layers) > 1 {
		t := o.channelsAt - 0x58
		le.PutUint32(f[t+0x30:], uint32(len(layers)))
		f[t+0x5C] = 5 // (seen as an array)
	}
	return f, nil
}

// halve makes the next smaller level: each pixel the mean of four, colour weighed by alpha so that nothing of a clear
// pixel's colour bleeds into an edge.
func halve(src []byte, w, h int, srgb bool) []byte {
	dw, dh := max(w/2, 1), max(h/2, 1)
	dst := make([]byte, dw*dh*4)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			x0, y0 := min(2*x, w-1), min(2*y, h-1)
			x1, y1 := min(x0+1, w-1), min(y0+1, h-1)
			var c [3]float64
			a, plain := 0.0, [3]float64{}
			for _, q := range [4]int{y0*w + x0, y0*w + x1, y1*w + x0, y1*w + x1} {
				p := src[4*q:]
				k := float64(p[3])
				a += k
				for i := range c {
					v := float64(p[i]) / 255
					if srgb {
						v = linear[p[i]]
					}
					c[i] += v * k
					plain[i] += v
				}
			}
			d := dst[4*(y*dw+x):]
			for i := range c {
				v := plain[i] / 4
				if a > 0 {
					v = c[i] / a
				}
				if srgb {
					v = gamma(v)
				}
				d[i] = uint8(v*255 + 0.5)
			}
			d[3] = uint8(a/4 + 0.5)
		}
	}
	return dst
}

var linear = func() (t [256]float64) {
	for i := range t {
		if c := float64(i) / 255; c <= 0.04045 {
			t[i] = c / 12.92
		} else {
			t[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return
}()

func gamma(v float64) float64 {
	if v <= 0.0031308 {
		return v * 12.92
	}
	return 1.055*math.Pow(v, 1/2.4) - 0.055
}

const (
	nx   = 0x20
	pool = 0x58
	info = 0x198
	str  = 0x1A0
	nam  = 0x1B8
	brtd = 0xFF0
	dat  = 0x1000
)

func file(name string, format uint32, w, h int, lay []level, bh int, data []byte) []byte {
	nl, total, levels := len(name), len(data), len(lay)
	dic := (nam + 2 + nl + 1 + 7) &^ 7
	brti := dic + 8 + 32
	mips := brti + 0xA0 + 0x200
	rlt := (dat + total + 0xFFF) &^ 0xFFF
	many := 1
	if levels > 1 {
		many = 2
	}
	b := make([]byte, rlt+0x10+2*0x18+(4+many)*8)
	p16 := func(at int, v int) { le.PutUint16(b[at:], uint16(v)) }
	p32 := func(at int, v int) { le.PutUint32(b[at:], uint32(v)) }
	p64 := func(at int, v int) { le.PutUint64(b[at:], uint64(v)) }
	copy(b, "BNTX")
	p32(8, 0x00040101)
	p16(0xC, 0xFEFF)
	b[0xE], b[0xF] = 0x0C, 0x40
	p32(0x10, nam+2)
	p16(0x16, str)
	p32(0x18, rlt)
	p32(0x1C, len(b))
	copy(b[nx:], "Ounc")
	p32(nx+4, 1)
	p64(nx+8, info)
	p64(nx+0x10, brtd)
	p64(nx+0x18, dic)
	p64(nx+0x20, pool)
	p64(info, brti)
	copy(b[str:], "_STR")
	p32(str+4, brti-str)
	p64(str+8, brti-str)
	p32(str+0x10, 1)
	p16(nam, nl)
	copy(b[nam+2:], name)
	copy(b[dic:], "_DIC")
	p32(dic+4, 1)
	p32(dic+8, 0xFFFFFFFF)
	p16(dic+12, 1)
	p64(dic+16, str+0x14)
	bit := 0
	for bit < nl*8 && name[nl-1-bit/8]>>(bit%8)&1 == 0 {
		bit++
	}
	p32(dic+24, bit)
	p16(dic+30, 1)
	p64(dic+32, nam)
	t := brti
	copy(b[t:], "BRTI")
	p32(t+4, brtd-brti)
	p64(t+8, brtd-brti)
	b[t+0x10], b[t+0x11] = 9, 2
	p16(t+0x16, levels)
	p32(t+0x18, 1)
	p32(t+0x1C, int(format))
	p32(t+0x20, 0x21)
	p32(t+0x24, w)
	p32(t+0x28, h)
	p32(t+0x2C, 1)
	p32(t+0x30, 1)
	p32(t+0x34, bh)
	p32(t+0x38, 0x000100C9)
	p32(t+0x50, total)
	p32(t+0x54, 0x200)
	copy(b[t+0x58:], []byte{2, 3, 4, 5, 1})
	p64(t+0x60, nam)
	p64(t+0x68, nx)
	p64(t+0x70, mips)
	p64(t+0x80, brti+0xA0)
	p64(t+0x88, brti+0x1A0)
	for i, l := range lay {
		p64(mips+8*i, dat+l.at)
	}
	copy(b[brtd:], "BRTD")
	p64(brtd+8, rlt-brtd)
	copy(b[dat:], data)
	r := rlt
	copy(b[r:], "_RLT")
	p32(r+4, rlt)
	p32(r+8, 2)
	p32(r+0x1C, mips+8*levels)
	p32(r+0x24, 4)
	p32(r+0x30, brtd)
	p32(r+0x34, rlt-brtd)
	p32(r+0x38, 4)
	p32(r+0x3C, many)
	e := r + 0x40
	entry := func(at, structs, offsets, pad int) {
		p32(e, at)
		p16(e+4, structs)
		b[e+6], b[e+7] = byte(offsets), byte(pad)
		e += 8
	}
	entry(nx+8, 2, 1, (info-nx-8)/8-1)
	entry(nx+0x18, 2, 2, (brti+0x80-nx-0x18)/8-2)
	entry(dic+16, 2, 1, 1)
	entry(brti+0x60, 1, 3, 0)
	if many == 1 {
		entry(nx+0x10, 2, 1, (mips-nx-0x10)/8-1)
	} else {
		entry(nx+0x10, 1, 1, 0)
		entry(mips, 1, levels, 0)
	}
	return b
}

// Info is what a texture file holds.
type Info struct {
	Name          string
	Format        uint32
	Width, Height int
	Levels        int
	BlockHeight   int
	Channels      [4]byte // where each channel is read from: 2 red, 3 green, 4 blue, 5 alpha, 0 none, 1 full
	data          int
	channelsAt    int
}

// Read says what a file's first picture is like.
func Read(b []byte) (Info, error) {
	var o Info
	bad := fmt.Errorf("not a texture file this reads")
	n := uint64(len(b))
	if n < 0x48 || string(b[:4]) != "BNTX" || le.Uint32(b[0x24:]) < 1 {
		return o, bad
	}
	at := le.Uint64(b[0x28:])
	if at > n-8 {
		return o, bad
	}
	p := le.Uint64(b[at:])
	if p > n || n-p < 0xA0 || string(b[p:p+4]) != "BRTI" {
		return o, bad
	}
	t := b[p:]
	no, mips := le.Uint64(t[0x60:]), le.Uint64(t[0x70:])
	if no > n-2 || mips > n-8 {
		return o, bad
	}
	l := uint64(le.Uint16(b[no:]))
	if l > n-no-2 {
		return o, bad
	}
	o = Info{string(b[no+2 : no+2+l]), le.Uint32(t[0x1C:]), int(le.Uint32(t[0x24:])), int(le.Uint32(t[0x28:])), int(le.Uint16(t[0x16:])), int(le.Uint32(t[0x34:])),
		[4]byte(t[0x58:0x5C]), int(le.Uint64(b[mips:])), int(p) + 0x58}
	return o, nil
}

// Pixels gives the first level of a file this package can write, four bytes a pixel.
func Pixels(b []byte) (w, h int, rgba []byte, err error) {
	o, err := Read(b)
	if err != nil {
		return 0, 0, nil, err
	}
	if o.Format != RGBA8 && o.Format != RGBA8SRGB {
		return 0, 0, nil, fmt.Errorf("format %#x is not one this unpacks", o.Format)
	}
	lay, _ := layout(o.Format, o.Width, o.Height, 1, o.BlockHeight)
	if o.data < 0 || o.data+lay[0].size > len(b) {
		return 0, 0, nil, fmt.Errorf("the file is cut")
	}
	rgba = make([]byte, o.Width*o.Height*4)
	d, pitch := b[o.data:], up(o.Width*4, 64)
	for y := 0; y < o.Height; y++ {
		for x := 0; x < o.Width; x++ {
			copy(rgba[4*(y*o.Width+x):][:4], d[place(x*4, y, 1<<lay[0].bh, pitch):])
		}
	}
	return o.Width, o.Height, rgba, nil
}
