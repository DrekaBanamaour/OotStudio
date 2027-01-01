package geom

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
)

const texSize = 256

func hash(x, y int, s uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + s*2246822519
	h = (h ^ h>>13) * 1274126177
	return float64(h^h>>16) / float64(math.MaxUint32)
}

// noise is value noise that repeats after per cells.
func noise(x, y float64, per int, s uint32) float64 {
	xi, yi := math.Floor(x), math.Floor(y)
	fx, fy := x-xi, y-yi
	w := func(i float64) int { return ((int(i) % per) + per) % per }
	e := func(t float64) float64 { return t * t * (3 - 2*t) }
	a, b := hash(w(xi), w(yi), s), hash(w(xi+1), w(yi), s)
	c, d := hash(w(xi), w(yi+1), s), hash(w(xi+1), w(yi+1), s)
	top, bot := a+(b-a)*e(fx), c+(d-c)*e(fx)
	return top + (bot-top)*e(fy)
}
func fbm(u, v float64, per int, s uint32) float64 {
	t, a, sum := 0.0, 0.5, 0.0
	for o := 0; o < 5; o++ {
		t += a * noise(u*float64(per), v*float64(per), per, s+uint32(o))
		sum += a
		a /= 2
		per *= 2
	}
	return t / sum
}

// pattern gives a colour (0 to 1) and a height at a point of the repeat. All of them are the studio's own.
func pattern(name string, u, v float64) (c [3]float64, h float64) {
	n := fbm(u, v, 8, 7)
	grey := func(k float64) [3]float64 { return [3]float64{k, k, k} }
	edge := func(d, w float64) float64 { return math.Max(0, math.Min(1, d/w)) }
	switch name {
	case "brick":
		rows := 8.0
		r := math.Floor(v * rows)
		x := u*4 + 0.5*math.Mod(r, 2)
		b := math.Mod(math.Floor(x), 4)
		fx, fy := x-math.Floor(x), v*rows-r
		m := edge(math.Min(math.Min(fx, 1-fx)*2, math.Min(fy, 1-fy)), 0.09)
		k := (0.72 + 0.28*hash(int(b), int(r), 3)) * (0.8 + 0.4*n)
		return grey(0.42 + (k-0.42)*m), m*0.8 + 0.2*n
	case "cobble":
		const g = 6
		d1, d2, id := 9.0, 9.0, 0.0
		px, py := u*g, v*g
		for i := -1; i <= 1; i++ {
			for j := -1; j <= 1; j++ {
				cx, cy := int(math.Floor(px))+i, int(math.Floor(py))+j
				wx, wy := (cx+g)%g, (cy+g)%g
				d := math.Hypot(float64(cx)+0.2+0.6*hash(wx, wy, 1)-px, float64(cy)+0.2+0.6*hash(wx, wy, 2)-py)
				if d < d1 {
					d1, d2, id = d, d1, hash(wx, wy, 5)
				} else if d < d2 {
					d2 = d
				}
			}
		}
		m := edge(d2-d1, 0.22)
		return grey((0.35 + (0.35+0.35*id)*m) * (0.8 + 0.4*n)), m * (0.8 + 0.2*n)
	case "planks":
		x := u * 4
		p := math.Floor(x)
		f := x - p
		m := edge(math.Min(f, 1-f), 0.04)
		g := fbm(u*1, v*0.25, 16, uint32(10+p))
		ring := 0.5 + 0.5*math.Sin((g*6+f*2)*math.Pi*2)
		k := (0.7 + 0.2*hash(int(p), 0, 4)) * (0.82 + 0.18*ring) * (0.3 + 0.7*m)
		return grey(k * 1.05), m*0.7 + 0.3*ring
	case "grass":
		f := fbm(u, v, 32, 21)
		k := 0.55 + 0.35*n + 0.35*(f-0.5)
		return [3]float64{k * 0.95, k * 1.08, k * 0.85}, f
	case "dirt":
		s := 0.0
		if q := noise(u*32, v*32, 32, 9); q > 0.82 {
			s = (q - 0.82) * 2.5
		}
		return grey(0.5 + 0.45*n + s*0.5), n + s
	case "sand":
		w := 0.5 + 0.5*math.Sin((v*10+fbm(u, v, 4, 31)*2)*math.Pi*2)
		return grey(0.82 + 0.1*w + 0.1*(n-0.5)), 0.6*w + 0.4*n
	case "plaster":
		return grey(0.85 + 0.25*(n-0.5)), n * 0.4
	case "tiles":
		x, y := u*4, v*4
		fx, fy := x-math.Floor(x), y-math.Floor(y)
		m := edge(math.Min(math.Min(fx, 1-fx), math.Min(fy, 1-fy)), 0.04)
		chk := math.Mod(math.Floor(x)+math.Floor(y), 2)
		return grey((0.4 + (0.45-0.1*chk)*m) * (0.92 + 0.16*n)), m
	case "metal":
		b := noise(u*4, v*128, 128, 14)
		return grey(0.78 + 0.18*(b-0.5) + 0.08*(n-0.5)), b * 0.2
	}
	return grey(1), 0
}

// Color reads #rrggbb.
func Color(s string) ([3]float64, error) {
	var r, g, b int
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("a colour is #rrggbb, not %q", s)
	}
	if _, err := fmt.Sscanf(s[1:], "%02x%02x%02x", &r, &g, &b); err != nil {
		return [3]float64{}, fmt.Errorf("a colour is #rrggbb, not %q", s)
	}
	return [3]float64{float64(r) / 255, float64(g) / 255, float64(b) / 255}, nil
}

func b8(v float64) uint8 { return uint8(math.Max(0, math.Min(255, math.Round(v*255)))) }

func enc(m image.Image) []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return b.Bytes()
}

// Textures makes a pattern's base colour, normal (OpenGL) and roughness images. A flat one is small.
func Textures(name string, tint [3]float64, rough float64) (base, normal, roughness []byte) {
	n := texSize
	if name == "flat" || name == "" {
		n = 4
	}
	hs := make([]float64, n*n)
	a, r, nm := image.NewNRGBA(image.Rect(0, 0, n, n)), image.NewNRGBA(image.Rect(0, 0, n, n)), image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			c, h := pattern(name, (float64(x)+0.5)/float64(n), (float64(y)+0.5)/float64(n))
			hs[y*n+x] = h
			a.SetNRGBA(x, y, color.NRGBA{b8(c[0] * tint[0]), b8(c[1] * tint[1]), b8(c[2] * tint[2]), 255})
			q := b8(rough + (0.5-h)*0.15*boolf(n > 4))
			r.SetNRGBA(x, y, color.NRGBA{q, q, q, 255})
		}
	}
	at := func(x, y int) float64 { return hs[((y+n)%n)*n+(x+n)%n] }
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			v := unit(V3{-(at(x+1, y) - at(x-1, y)) * 2, (at(x, y+1) - at(x, y-1)) * 2, 1})
			nm.SetNRGBA(x, y, color.NRGBA{b8(v[0]*0.5 + 0.5), b8(v[1]*0.5 + 0.5), b8(v[2]*0.5 + 0.5), 255})
		}
	}
	return enc(a), enc(nm), enc(r)
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// Flat is a small image of one grey.
func Flat(v float64) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for i := range m.Pix {
		m.Pix[i] = b8(v)
		if i%4 == 3 {
			m.Pix[i] = 255
		}
	}
	return enc(m)
}

func nrgba(b []byte) (*image.NRGBA, error) {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if m, ok := src.(*image.NRGBA); ok && m.Rect.Min == (image.Point{}) {
		return m, nil
	}
	r := src.Bounds()
	m := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			m.Set(x, y, src.At(r.Min.X+x, r.Min.Y+y))
		}
	}
	return m, nil
}

// Paint lays a picture over a texture that repeats so many times across it: the texture's grain, stains and cracks show
// through the paint.
func Paint(picture, under []byte, times float64) ([]byte, error) {
	p, err := nrgba(picture)
	if err != nil {
		return nil, err
	}
	u, err := nrgba(under)
	if err != nil {
		return nil, err
	}
	w, h := u.Rect.Dx(), u.Rect.Dy()
	var mean [3]float64
	for i := 0; i < len(u.Pix); i += 4 {
		for k := range mean {
			mean[k] += float64(u.Pix[i+k])
		}
	}
	for k := range mean {
		mean[k] = math.Max(1, mean[k]/float64(w*h))
	}
	o := image.NewNRGBA(p.Rect)
	W, H := p.Rect.Dx(), p.Rect.Dy()
	for y := 0; y < H; y++ {
		v := int(float64(y)/float64(H)*times*float64(h)) % h
		for x := 0; x < W; x++ {
			a, i, j := 0.0, p.PixOffset(x, y), u.PixOffset(int(float64(x)/float64(W)*times*float64(w))%w, v)
			a = float64(p.Pix[i+3]) / 255
			for k := 0; k < 3; k++ {
				t := float64(u.Pix[j+k])
				o.Pix[i+k] = uint8(math.Max(0, math.Min(255, t*(1-a)+float64(p.Pix[i+k])*(0.25+0.75*t/mean[k])*a)))
			}
			o.Pix[i+3] = 255
		}
	}
	return enc(o), nil
}

// Repeat is a picture that many times over, at no more than 1024 a side.
func Repeat(b []byte, times float64) []byte {
	m, err := nrgba(b)
	if b == nil || err != nil || times == 1 {
		return b
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	n := min(1024, int(float64(w)*times))
	o := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			copy(o.Pix[o.PixOffset(x, y):][:4], m.Pix[m.PixOffset(int(float64(x)/float64(n)*times*float64(w))%w, int(float64(y)/float64(n)*times*float64(h))%h):][:4])
		}
	}
	return enc(o)
}

// Half is a picture at half its size.
func Half(b []byte) []byte {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return b
	}
	r := src.Bounds()
	m := image.NewNRGBA(image.Rect(0, 0, r.Dx()/2, r.Dy()/2))
	for y := 0; y < r.Dy()/2; y++ {
		for x := 0; x < r.Dx()/2; x++ {
			s := [4]int{}
			for k := 0; k < 4; k++ {
				c := color.NRGBAModel.Convert(src.At(r.Min.X+2*x+k&1, r.Min.Y+2*y+k>>1)).(color.NRGBA)
				s[0], s[1], s[2], s[3] = s[0]+int(c.R), s[1]+int(c.G), s[2]+int(c.B), s[3]+int(c.A)
			}
			m.SetNRGBA(x, y, color.NRGBA{uint8((s[0] + 2) / 4), uint8((s[1] + 2) / 4), uint8((s[2] + 2) / 4), uint8((s[3] + 2) / 4)})
		}
	}
	return enc(m)
}

// Relief fills in the third part of a normal map that holds x and y alone.
func Relief(b []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := src.Bounds()
	m := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			c := color.NRGBAModel.Convert(src.At(r.Min.X+x, r.Min.Y+y)).(color.NRGBA)
			u, v := float64(c.R)/127.5-1, float64(c.G)/127.5-1
			m.SetNRGBA(x, y, color.NRGBA{c.R, c.G, uint8((math.Sqrt(math.Max(0, 1-u*u-v*v)) + 1) * 127.5), 255})
		}
	}
	return enc(m), nil
}

// Tint multiplies a PNG by a colour.
func Tint(b []byte, tint [3]float64) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := src.Bounds()
	m := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			c := color.NRGBAModel.Convert(src.At(r.Min.X+x, r.Min.Y+y)).(color.NRGBA)
			m.SetNRGBA(x, y, color.NRGBA{uint8(float64(c.R) * tint[0]), uint8(float64(c.G) * tint[1]), uint8(float64(c.B) * tint[2]), 255})
		}
	}
	return enc(m), nil
}
