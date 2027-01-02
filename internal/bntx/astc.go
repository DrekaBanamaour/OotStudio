package bntx

import (
	"math"
	"runtime"
	"sync"
)

// ASTC in blocks of five by five pixels: what the game keeps its larger pictures in, a quarter of the size of plain
// ones. One kind of block is written: a weight of four steps for each pixel between two colours with alpha (direct RGBA,
// mode 12), whose parts are then kept in 192 steps, which is what the format makes of the 61 bits that are left.

// ASTC5SRGB is the format's number: blocks of 5 by 5, sRGB.
const ASTC5SRGB = 0x2F06

var trits = func() (t [243]byte) { // five digits of three, the first least, to the byte that holds them
	have := map[int]bool{}
	for b := 0; b < 256; b++ {
		bit := func(n int) int { return b >> n & 1 }
		var c int
		var d [5]int
		if b>>2&7 == 7 {
			c = b>>5&7<<2 | b&3
			d[4], d[3] = 2, 2
		} else {
			c = b & 31
			if b>>5&3 == 3 {
				d[4], d[3] = 2, bit(7)
			} else {
				d[4], d[3] = bit(7), b>>5&3
			}
		}
		k := func(n int) int { return c >> n & 1 }
		switch {
		case c&3 == 3:
			d[2], d[1], d[0] = 2, k(4), k(3)<<1|k(2)&^k(3)
		case c>>2&3 == 3:
			d[2], d[1], d[0] = 2, 2, c&3
		default:
			d[2], d[1], d[0] = k(4), c>>2&3, k(1)<<1|k(0)&^k(1)
		}
		n := d[0] + 3*(d[1]+3*(d[2]+3*(d[3]+3*d[4])))
		if !have[n] {
			have[n], t[n] = true, byte(b)
		}
	}
	return
}()

var steps, nearest = func() (v [192]byte, near [256]byte) { // each of the 192 steps' value, and the step nearest a value
	for q := range v {
		m, t := q&63, q>>6
		a, f, hi := m&1, m>>1&1, m>>1
		x := t*5 + (hi<<4 | f) // (fedcb000f)
		if a == 1 {
			x ^= 0x1FF
		}
		v[q] = byte(a<<7 | x>>2)
	}
	for c := range near {
		best := 999
		for q, x := range v {
			if d := max(int(x)-c, c-int(x)); d < best {
				best, near[c] = d, byte(q)
			}
		}
	}
	return
}()

// astc packs 25 pixels.
func astc(px *[25][4]float64, out []byte) {
	var mean [4]float64
	n := 0.0
	for _, p := range px { // (a clear pixel's colour is no one's)
		for i := 0; i < 3; i++ {
			mean[i] += p[i] * p[3]
		}
		n += p[3]
	}
	if n > 0 {
		for i := 0; i < 3; i++ {
			mean[i] /= n
		}
		for k := range px {
			if px[k][3] == 0 {
				copy(px[k][:3], mean[:3])
			}
		}
	}
	mean = [4]float64{}
	for _, p := range px {
		for i := range mean {
			mean[i] += p[i] / 25
		}
	}
	var cov [4][4]float64
	for _, p := range px {
		for i := range mean {
			for j := range mean {
				cov[i][j] += (p[i] - mean[i]) * (p[j] - mean[j])
			}
		}
	}
	axis := [4]float64{}
	for i := 1; i < 4; i++ {
		if cov[i][i] > cov[int(axis[0])][int(axis[0])] {
			axis[0] = float64(i)
		}
	}
	axis = cov[int(axis[0])]
	for range 8 {
		var v [4]float64
		l := 0.0
		for i := range v {
			for j := range v {
				v[i] += cov[i][j] * axis[j]
			}
			l += v[i] * v[i]
		}
		if l = math.Sqrt(l); l < 1e-9 {
			break
		}
		for i := range v {
			axis[i] = v[i] / l
		}
	}
	lo, hi := 0.0, 0.0
	for _, p := range px {
		d := 0.0
		for i := range mean {
			d += (p[i] - mean[i]) * axis[i]
		}
		lo, hi = min(lo, d), max(hi, d)
	}
	var q [2][4]byte
	var e [2][4]float64
	for s, d := range [2]float64{lo, hi} {
		for i := range mean {
			q[s][i] = nearest[int(min(255, max(0, mean[i]+d*axis[i]))+0.5)]
			e[s][i] = float64(steps[q[s][i]])
		}
	}
	if e[0][0]+e[0][1]+e[0][2] > e[1][0]+e[1][1]+e[1][2] { // (the brighter first says something else)
		q[0], q[1], e[0], e[1] = q[1], q[0], e[1], e[0]
	}
	put := func(at, bits int, v int) {
		for i := 0; i < bits; i++ {
			out[(at+i)>>3] |= byte(v>>i&1) << ((at + i) & 7)
		}
	}
	put(0, 11, 1<<1|1<<5|1<<6|1<<7) // (weights five by five, two bits each)
	put(13, 4, 12)
	at := 17
	for g := 0; g < 8; g += 5 {
		var m, d [5]int
		for i := 0; i < 5 && g+i < 8; i++ {
			c := int(q[(g+i)&1][(g+i)>>1])
			m[i], d[i] = c&63, c>>6
		}
		t := int(trits[d[0]+3*(d[1]+3*(d[2]+3*(d[3]+3*d[4])))])
		for i, part := range [5][2]int{{0, 2}, {2, 2}, {4, 1}, {5, 2}, {7, 1}} {
			if g+i >= 8 {
				break
			}
			put(at, 6, m[i])
			put(at+6, part[1], t>>part[0])
			at += 6 + part[1]
		}
	}
	for k, p := range px {
		best, w := math.Inf(1), 0
		for s, f := range [4]float64{0, 21. / 64, 43. / 64, 1} {
			d := 0.0
			for i := range p {
				x := e[0][i] + (e[1][i]-e[0][i])*f - p[i]
				d += x * x
			}
			if d < best {
				best, w = d, s
			}
		}
		put(127-2*k, 1, w&1)
		put(126-2*k, 1, w>>1)
	}
}

// ASTC4SRGB is the format's number: blocks of 4 by 4, sRGB. The game keeps its largest pictures in it.
const ASTC4SRGB = 0x2D06

// astc4 packs 16 pixels without alpha: eight steps for each pixel between two colours of 256 steps a part (direct RGB,
// mode 8).
func astc4(px *[16][3]float64, out []byte) {
	var mean [3]float64
	for _, p := range px {
		for i := range mean {
			mean[i] += p[i] / 16
		}
	}
	var cov [3][3]float64
	for _, p := range px {
		for i := range mean {
			for j := range mean {
				cov[i][j] += (p[i] - mean[i]) * (p[j] - mean[j])
			}
		}
	}
	m := 0
	for i := range cov {
		if cov[i][i] > cov[m][m] {
			m = i
		}
	}
	axis := cov[m]
	for range 6 {
		var v [3]float64
		l := 0.0
		for i := range v {
			for j := range v {
				v[i] += cov[i][j] * axis[j]
			}
			l += v[i] * v[i]
		}
		if l = math.Sqrt(l); l < 1e-9 {
			break
		}
		for i := range v {
			axis[i] = v[i] / l
		}
	}
	lo, hi := 0.0, 0.0
	for _, p := range px {
		d := 0.0
		for i := range mean {
			d += (p[i] - mean[i]) * axis[i]
		}
		lo, hi = min(lo, d), max(hi, d)
	}
	var q [2][3]int
	for s, d := range [2]float64{lo, hi} {
		for i := range mean {
			q[s][i] = int(min(255, max(0, mean[i]+d*axis[i])) + .5)
		}
	}
	if q[0][0]+q[0][1]+q[0][2] > q[1][0]+q[1][1]+q[1][2] { // (the brighter first says something else)
		q[0], q[1] = q[1], q[0]
	}
	clear(out[:16])
	put := func(at, bits int, v int) {
		for i := 0; i < bits; i++ {
			out[(at+i)>>3] |= byte(v>>i&1) << ((at + i) & 7)
		}
	}
	put(0, 11, 0x53) // (weights four by four, three bits each)
	put(13, 4, 8)
	for i := 0; i < 6; i++ {
		put(17+8*i, 8, q[i&1][i>>1])
	}
	for k, p := range px {
		best, w := math.Inf(1), 0
		for s, f := range [8]float64{0, 9. / 64, 18. / 64, 27. / 64, 37. / 64, 46. / 64, 55. / 64, 1} {
			d := 0.0
			for i := range p {
				x := float64(q[0][i]) + float64(q[1][i]-q[0][i])*f - p[i]
				d += x * x
			}
			if d < best {
				best, w = d, s
			}
		}
		for b := range 3 {
			put(127-3*k-b, 1, w>>b&1)
		}
	}
}

// ASTC4 is a picture's blocks of 4 by 4 pixels as the game's file has them in place: one level, without alpha.
func ASTC4(w, h, bh int, rgba []byte) ([]byte, error) {
	if w < 1 || h < 1 || w > 8192 || h > 8192 || len(rgba) != w*h*4 {
		return nil, errSize(w, h, len(rgba))
	}
	lay, total := layout(ASTC4SRGB, w, h, 1, bh)
	data := make([]byte, total)
	cols, rows := up(w, 4), up(h, 4)
	pitch := up(cols*16, 64)
	var wg sync.WaitGroup
	for n := range runtime.NumCPU() {
		wg.Go(func() {
			for r := n; r < rows; r += runtime.NumCPU() {
				for c := 0; c < cols; c++ {
					var px [16][3]float64
					for k := range px {
						x, y := min(c*4+k%4, w-1), min(r*4+k/4, h-1)
						for i := range px[k] {
							px[k][i] = float64(rgba[4*(y*w+x)+i])
						}
					}
					astc4(&px, data[place(c*16, r, 1<<lay[0].bh, pitch):][:16])
				}
			}
		})
	}
	wg.Wait()
	return data, nil
}

// WriteASTC makes a file of a picture as the game keeps its own: one level, in blocks.
func WriteASTC(name string, w, h int, rgba []byte) ([]byte, error) {
	if _, err := Write(name, RGBA8SRGB, 1, 1, make([]byte, 4), false); err != nil {
		return nil, err
	}
	if w < 1 || h < 1 || w > 8192 || h > 8192 || len(rgba) != w*h*4 {
		return nil, errSize(w, h, len(rgba))
	}
	bh := height(ASTC5SRGB, h)
	lay, total := layout(ASTC5SRGB, w, h, 1, bh)
	data := make([]byte, total)
	cols, rows := up(w, 5), up(h, 5)
	pitch := up(cols*16, 64)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			var px [25][4]float64
			for k := range px {
				x, y := min(c*5+k%5, w-1), min(r*5+k/5, h-1)
				for i := range px[k] {
					px[k][i] = float64(rgba[4*(y*w+x)+i])
				}
			}
			astc(&px, data[place(c*16, r, 1<<lay[0].bh, pitch):][:16])
		}
	}
	return file(name, ASTC5SRGB, w, h, lay, bh, data), nil
}
