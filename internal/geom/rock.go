package geom

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"sync"
)

// Picture reads a PNG.
func Picture(b []byte) (*image.NRGBA, error) { return nrgba(b) }

// Opaque is a PNG with nothing of it see-through.
func Opaque(b []byte) ([]byte, error) {
	m, err := nrgba(b)
	if err != nil {
		return nil, err
	}
	same := true
	for i := 3; i < len(m.Pix); i += 4 {
		if m.Pix[i] != 255 {
			same, m.Pix[i] = false, 255
		}
	}
	if same {
		return b, nil
	}
	return quickPNG(m), nil
}

func quickPNG(m image.Image) []byte {
	var b bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, m)
	return b.Bytes()
}

// Rock paints a model's layers into one picture, on the map the model has of itself: its stone from three sides, what
// lies on top of it where it faces up, and the shade its hollows are in.
type Rock struct {
	Mesh       *Mesh // its texture places within 0 to 1
	Size       int
	Stone, Top *image.NRGBA
	Grass      bool
	Relief     *image.NRGBA // its own, x and y, by the texture places it had: From and Ext
	Shade      *image.NRGBA
	From       [2]float64
	Ext        float64
}

const (
	stoneTile = 4.0 // metres
	topTile   = 3.0
)

// halves makes a picture smaller until a metre of it has not many more points than are wanted.
func halves(m *image.NRGBA, tile, want float64) *image.NRGBA {
	for m != nil && float64(m.Rect.Dx())/tile > 1.5*want && m.Rect.Dx() > 64 && m.Rect.Dx()%2 == 0 && m.Rect.Dy()%2 == 0 {
		w, h := m.Rect.Dx()/2, m.Rect.Dy()/2
		o := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				i, j := m.PixOffset(2*x, 2*y), o.PixOffset(x, y)
				for k := 0; k < 4; k++ {
					o.Pix[j+k] = uint8((int(m.Pix[i+k]) + int(m.Pix[i+4+k]) + int(m.Pix[i+m.Stride+k]) + int(m.Pix[i+m.Stride+4+k]) + 2) / 4)
				}
			}
		}
		m = o
	}
	return m
}

// at reads a picture that repeats, between its points.
func at(m *image.NRGBA, u, v float64) (c [3]float64) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	x, y := (u-math.Floor(u))*float64(w)-.5, (v-math.Floor(v))*float64(h)-.5
	fx, fy := math.Floor(x), math.Floor(y)
	tx, ty := x-fx, y-fy
	x0, y0 := (int(fx)+w)%w, (int(fy)+h)%h
	x1, y1 := (x0+1)%w, (y0+1)%h
	a, b, d, e := m.PixOffset(x0, y0), m.PixOffset(x1, y0), m.PixOffset(x0, y1), m.PixOffset(x1, y1)
	for k := range c {
		c[k] = (float64(m.Pix[a+k])*(1-tx)+float64(m.Pix[b+k])*tx)*(1-ty) + (float64(m.Pix[d+k])*(1-tx)+float64(m.Pix[e+k])*tx)*ty
	}
	return
}

func step(a, b, v float64) float64 { v = min(max((v-a)/(b-a), 0), 1); return v * v * (3 - 2*v) }

// Paint gives its colours and its relief as PNGs. False: much of the model's map lies over other parts of it.
func (r *Rock) Paint(hands int) (colours, relief []byte, ok bool) {
	n := r.Size
	world, flat := 0.0, 0.0
	for i := 0; i+2 < len(r.Mesh.I); i += 3 {
		a, b, c := r.Mesh.V[r.Mesh.I[i]], r.Mesh.V[r.Mesh.I[i+1]], r.Mesh.V[r.Mesh.I[i+2]]
		world += length(cross(sub(b.P, a.P), sub(c.P, a.P))) / 2
		flat += math.Abs((b.UV[0]-a.UV[0])*(c.UV[1]-a.UV[1])-(b.UV[1]-a.UV[1])*(c.UV[0]-a.UV[0])) / 2
	}
	want := float64(n) * math.Sqrt(flat/world)
	stone, top := halves(r.Stone, stoneTile, want), halves(r.Top, topTile, want)
	col := make([]float32, 3*n*n)
	rel := make([]float32, 2*n*n)
	hit := make([]uint8, n*n)
	var wg sync.WaitGroup
	for h := 0; h < hands; h++ {
		wg.Add(1)
		go func(y0, y1 int) {
			defer wg.Done()
			for i := 0; i+2 < len(r.Mesh.I); i += 3 {
				r.face(&r.Mesh.V[r.Mesh.I[i]], &r.Mesh.V[r.Mesh.I[i+1]], &r.Mesh.V[r.Mesh.I[i+2]], stone, top, y0, y1, col, rel, hit)
			}
		}(h*n/hands, (h+1)*n/hands)
	}
	wg.Wait()
	full, twice := 0, 0
	for _, v := range hit {
		if v > 0 {
			full++
		}
		if v > 1 {
			twice++
		}
	}
	if full == 0 || twice*5 > full {
		return nil, nil, false
	}
	// (round each piece its edge goes on, for the smaller sizes of the picture; the rest is as all of it together)
	var mean [3]float64
	for i, v := range hit {
		if v > 0 {
			for k := range mean {
				mean[k] += float64(col[3*i+k]) / float64(full)
			}
		}
	}
	for pass := 0; pass < 10; pass++ {
		add := []int{}
		for y := 0; y < n; y++ {
			for x := 0; x < n; x++ {
				i := y*n + x
				if hit[i] > 0 {
					continue
				}
				for _, d := range [4][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
					p, q := x+d[0], y+d[1]
					if p >= 0 && q >= 0 && p < n && q < n && hit[q*n+p] > 0 {
						j := q*n + p
						copy(col[3*i:3*i+3], col[3*j:3*j+3])
						copy(rel[2*i:2*i+2], rel[2*j:2*j+2])
						add = append(add, i)
						break
					}
				}
			}
		}
		for _, i := range add {
			hit[i] = 1
		}
	}
	a, b := image.NewNRGBA(image.Rect(0, 0, n, n)), image.NewNRGBA(image.Rect(0, 0, n, n))
	lum := func(x, y int) float64 {
		i := min(max(y, 0), n-1)*n + min(max(x, 0), n-1)
		if hit[i] == 0 {
			return -1
		}
		return float64(col[3*i]+col[3*i+1]+col[3*i+2]) / 765
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			i := y*n + x
			for k := 0; k < 3; k++ {
				v := mean[k]
				if hit[i] > 0 {
					v = float64(col[3*i+k])
				}
				a.Pix[4*i+k] = b8(v / 255)
			}
			a.Pix[4*i+3], b.Pix[4*i+3] = 255, 255
			u, v := float64(rel[2*i]), float64(rel[2*i+1])
			// (the fine relief of the stone itself, from how bright it is)
			if l, r, t, d := lum(x-1, y), lum(x+1, y), lum(x, y-1), lum(x, y+1); l >= 0 && r >= 0 && t >= 0 && d >= 0 {
				u, v = u+(l-r)*1.6, v+(d-t)*1.6
			}
			if q := math.Hypot(u, v); q > .9 {
				u, v = u*.9/q, v*.9/q
			}
			b.Pix[4*i], b.Pix[4*i+1], b.Pix[4*i+2] = b8(u/2+.5), b8(v/2+.5), b8(math.Sqrt(1-u*u-v*v)/2+.5)
		}
	}
	return quickPNG(a), quickPNG(b), true
}

func (r *Rock) face(a, b, c *Vertex, stone, top *image.NRGBA, y0, y1 int, col, rel []float32, hit []uint8) {
	n := float64(r.Size)
	ax, ay, bx, by, cx, cy := a.UV[0]*n, a.UV[1]*n, b.UV[0]*n, b.UV[1]*n, c.UV[0]*n, c.UV[1]*n
	d := (bx-ax)*(cy-ay) - (by-ay)*(cx-ax)
	if math.Abs(d) < 1e-9 {
		return
	}
	u0, u1 := max(0, int(math.Floor(min(ax, bx, cx)-.5))), min(r.Size-1, int(math.Ceil(max(ax, bx, cx)-.5)))
	v0, v1 := max(y0, int(math.Floor(min(ay, by, cy)-.5))), min(y1-1, int(math.Ceil(max(ay, by, cy)-.5)))
	for y := v0; y <= v1; y++ {
		for x := u0; x <= u1; x++ {
			px, py := float64(x)+.5, float64(y)+.5
			t := ((px-ax)*(cy-ay) - (py-ay)*(cx-ax)) / d
			s := ((bx-ax)*(py-ay) - (by-ay)*(px-ax)) / d
			q := 1 - t - s
			if t < 0 || s < 0 || q < 0 {
				continue
			}
			var p, m V3
			for k := range p {
				p[k] = a.P[k]*q + b.P[k]*t + c.P[k]*s
				m[k] = a.N[k]*q + b.N[k]*t + c.N[k]*s
			}
			m = unit(m)
			i := y*r.Size + x
			if hit[i] < 250 {
				hit[i]++
			}
			var w V3
			sum := 0.0
			for k := range w {
				w[k] = math.Pow(math.Abs(m[k]), 4)
				if w[k] < .03 {
					w[k] = 0
				}
				sum += w[k]
			}
			var o [3]float64
			for k, g := range w {
				if g == 0 {
					continue
				}
				e := at(stone, [3]float64{p[2], p[0], p[0]}[k]/stoneTile, [3]float64{-p[1], p[2], -p[1]}[k]/stoneTile)
				for j := range o {
					o[j] += e[j] * g / sum
				}
			}
			if top != nil {
				rough := fbm(p[0]/16+p[1]/23, p[2]/16-p[1]/19, 8, 7) - .5
				k := step(.58, .80, m[1]+.55*rough)
				if !r.Grass {
					k *= .6
				}
				if k > 0 {
					e := at(top, p[0]/topTile, p[2]/topTile)
					for j := range o {
						o[j] += (e[j] - o[j]) * k
					}
				}
			}
			was := [2]float64{(a.UV[0]*q+b.UV[0]*t+c.UV[0]*s-.005)*r.Ext + r.From[0], (a.UV[1]*q+b.UV[1]*t+c.UV[1]*s-.005)*r.Ext + r.From[1]}
			if r.Shade != nil {
				e := at(r.Shade, was[0], was[1])[0] / 255
				for j := range o {
					o[j] *= .35 + .65*e
				}
			}
			for j := range o {
				col[3*i+j] = float32(o[j])
			}
			if r.Relief != nil {
				e := at(r.Relief, was[0], was[1])
				rel[2*i], rel[2*i+1] = float32(e[0]/127.5-1), float32(e[1]/127.5-1)
			}
		}
	}
}
