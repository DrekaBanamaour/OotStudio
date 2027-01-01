package n3ds

import (
	"fmt"
	"image"
	"image/color"
)

// Decode makes a picture of a texture as the console's chip keeps it: 8 x 8 tiles, each in Z order.
func Decode(d []byte, w, h int, format uint32) (m *image.NRGBA, err error) {
	defer func() {
		if recover() != nil {
			m, err = nil, fmt.Errorf("a texture is cut short")
		}
	}()
	if w < 1 || h < 1 || w > 2048 || h > 2048 {
		return nil, fmt.Errorf("a texture of %d x %d", w, h)
	}
	m = image.NewNRGBA(image.Rect(0, 0, w, h))
	lo := format & 0xffff
	if lo == 0x675a || lo == 0x675b {
		etc(m, d, lo == 0x675b)
		return m, nil
	}
	x5 := func(v uint16) uint8 { return uint8(v<<3 | v>>2) }
	x4 := func(v uint8) uint8 { return v<<4 | v }
	g := func(v, a uint8) color.NRGBA { return color.NRGBA{v, v, v, a} }
	half := func(i int) uint8 { return d[i/2] >> (4 * (i & 1)) & 15 }
	var px func(i int) color.NRGBA
	switch format {
	case 0x14016752:
		px = func(i int) color.NRGBA { return color.NRGBA{d[4*i+3], d[4*i+2], d[4*i+1], d[4*i]} }
	case 0x14016754:
		px = func(i int) color.NRGBA { return color.NRGBA{d[3*i+2], d[3*i+1], d[3*i], 255} }
	case 0x83636754:
		px = func(i int) color.NRGBA {
			v := le.Uint16(d[2*i:])
			s := v >> 5 & 63
			return color.NRGBA{x5(v >> 11), uint8(s<<2 | s>>4), x5(v & 31), 255}
		}
	case 0x80346752:
		px = func(i int) color.NRGBA {
			v := le.Uint16(d[2*i:])
			return color.NRGBA{x5(v >> 11), x5(v >> 6 & 31), x5(v >> 1 & 31), uint8(v&1) * 255}
		}
	case 0x80336752:
		px = func(i int) color.NRGBA {
			v := le.Uint16(d[2*i:])
			return color.NRGBA{x4(uint8(v >> 12)), x4(uint8(v >> 8 & 15)), x4(uint8(v >> 4 & 15)), x4(uint8(v & 15))}
		}
	case 0x14016758:
		px = func(i int) color.NRGBA { return g(d[2*i+1], d[2*i]) }
	case 0x14016757:
		px = func(i int) color.NRGBA { return g(d[i], 255) }
	case 0x14016756:
		px = func(i int) color.NRGBA { return color.NRGBA{255, 255, 255, d[i]} }
	case 0x67606758:
		px = func(i int) color.NRGBA { return g(x4(d[i]>>4), x4(d[i]&15)) }
	case 0x67616757:
		px = func(i int) color.NRGBA { return g(x4(half(i)), 255) }
	case 0x67616756:
		px = func(i int) color.NRGBA { return color.NRGBA{255, 255, 255, x4(half(i))} }
	default:
		return nil, fmt.Errorf("a texture of a kind not known here (%08x)", format)
	}
	i := 0
	for ty := 0; ty < h; ty += 8 {
		for tx := 0; tx < w; tx += 8 {
			for k := 0; k < 64; k++ {
				x, y := k&1|k>>1&2|k>>2&4, k>>1&1|k>>2&2|k>>3&4
				if tx+x < w && ty+y < h {
					m.SetNRGBA(tx+x, ty+y, px(i))
				}
				i++
			}
		}
	}
	return m, nil
}

var etcStep = [8][2]int{{2, 8}, {5, 17}, {9, 29}, {13, 42}, {18, 60}, {24, 80}, {33, 106}, {47, 183}}

func etc(m *image.NRGBA, d []byte, alpha bool) {
	w, h, at := m.Rect.Dx(), m.Rect.Dy(), 0
	clip := func(v int) uint8 { return uint8(max(0, min(255, v))) }
	for ty := 0; ty < h; ty += 8 {
		for tx := 0; tx < w; tx += 8 {
			for k := 0; k < 4; k++ {
				a := ^uint64(0)
				if alpha {
					a = le.Uint64(d[at:])
					at += 8
				}
				b := le.Uint64(d[at:])
				at += 8
				flip, diff := b>>32&1 == 1, b>>33&1 == 1
				var c [2][3]int
				for j := 0; j < 3; j++ { // (red in the top byte)
					v := int(b >> (56 - 8*j) & 255)
					if diff {
						p, q := v>>3, v&7
						if q > 3 {
							q -= 8
						}
						q += p
						c[0][j], c[1][j] = p<<3|p>>2, q<<3|q>>2
					} else {
						c[0][j], c[1][j] = v>>4*17, v&15*17
					}
				}
				t := [2]int{int(b >> 37 & 7), int(b >> 34 & 7)}
				for x := 0; x < 4; x++ {
					for y := 0; y < 4; y++ {
						i, s := x*4+y, 0
						if flip && y > 1 || !flip && x > 1 {
							s = 1
						}
						v := etcStep[t[s]][b>>i&1]
						if b>>(16+i)&1 == 1 {
							v = -v
						}
						X, Y := tx+k&1*4+x, ty+k>>1*4+y
						if X < w && Y < h {
							m.SetNRGBA(X, Y, color.NRGBA{clip(c[s][0] + v), clip(c[s][1] + v), clip(c[s][2] + v), uint8(a>>(4*i)&15) * 17})
						}
					}
				}
			}
		}
	}
}
