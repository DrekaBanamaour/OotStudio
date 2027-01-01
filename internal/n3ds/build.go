package n3ds

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"ootstudio/internal/geom"
)

// Skin is what a texture of a model wears: a picture, and the surface that goes with it where there is one.
type Skin struct {
	Base, Normal, Rough *image.NRGBA
	Repeat              float64 // how often it repeats where the old one did once; 0 is 1
	Plain               bool    // it repeats as it is, where the old one was mirrored to
}

// Solid is a mesh whose texture coordinates stay within 0 to 1, with its pictures.
type Solid struct {
	Name                string
	Tex                 int
	Key                 int // which of a model's it is: the same whatever it wears, but for textures worn mirrored and not
	Mesh                *geom.Mesh
	Base, Normal, Rough *image.NRGBA
	Cut                 bool // it has holes: leaves, bars, nets
}

// Options are how a model is made.
type Options struct {
	Scale  float64 // metres a unit
	Glass  bool    // keep what is only faintly there: light, haze, glows
	OneTex bool    // everything in one picture; else a mesh for each texture
}

// Tiles says whether a texture repeats somewhere on the model, or lies mirrored: then any picture that repeats suits it.
func (m *Model) Tiles(tex int) bool {
	for _, p := range m.Parts {
		if p.Tex != tex {
			continue
		}
		for _, v := range p.Mesh.V {
			if v.UV[0] < -0.06 || v.UV[0] > 1.06 || v.UV[1] < -0.06 || v.UV[1] > 1.06 {
				return true
			}
		}
	}
	return false
}

func mirror(m *image.NRGBA, u, v bool) *image.NRGBA {
	if m == nil || !u && !v {
		return m
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	W, H := w, h
	if u {
		W *= 2
	}
	if v {
		H *= 2
	}
	o := image.NewNRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			sx, sy := x, y
			if x >= w {
				sx = W - 1 - x
			}
			if y >= h {
				sy = H - 1 - y
			}
			o.SetNRGBA(x, y, m.NRGBAAt(sx, sy))
		}
	}
	return o
}

func tiled(m *image.NRGBA, ku, kv int) *image.NRGBA {
	if m == nil || ku == 1 && kv == 1 {
		return m
	}
	w, h := m.Rect.Dx(), m.Rect.Dy()
	o := image.NewNRGBA(image.Rect(0, 0, w*ku, h*kv))
	for y := 0; y < h*kv; y++ {
		for x := 0; x < ku; x++ {
			copy(o.Pix[o.PixOffset(x*w, y):], m.Pix[m.PixOffset(0, y%h):][:4*w])
		}
	}
	return o
}

type corner struct {
	p, n geom.V3
	uv   [2]float64
}

func between(a, b corner, k float64) (o corner) {
	for i := 0; i < 3; i++ {
		o.p[i], o.n[i] = a.p[i]+(b.p[i]-a.p[i])*k, a.n[i]+(b.n[i]-a.n[i])*k
	}
	o.uv[0], o.uv[1] = a.uv[0]+(b.uv[0]-a.uv[0])*k, a.uv[1]+(b.uv[1]-a.uv[1])*k
	return
}

// slice keeps the side of a face where its texture coordinate is under (or over) a line.
func slice(l []corner, axis int, at float64, under bool) []corner {
	out := make([]corner, 0, len(l)+1)
	in := func(c corner) bool {
		if under {
			return c.uv[axis] <= at+1e-9
		}
		return c.uv[axis] >= at-1e-9
	}
	for i, a := range l {
		b := l[(i+1)%len(l)]
		x, y := in(a), in(b)
		if x {
			out = append(out, a)
		}
		if x != y {
			c := between(a, b, (at-a.uv[axis])/(b.uv[axis]-a.uv[axis]))
			c.uv[axis] = at
			out = append(out, c)
		}
	}
	return out
}

func bounds(l []corner, axis int) (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, c := range l {
		lo, hi = min(lo, c.uv[axis]), max(hi, c.uv[axis])
	}
	return
}

// cells cuts a face along every line of a grid of the texture's coordinates.
func cells(l []corner, su, sv float64, f func(i, j int, l []corner)) {
	a, b := bounds(l, 0)
	for i := int(math.Floor(a/su + 1e-6)); float64(i)*su < b-1e-6 || i == int(math.Floor(a/su+1e-6)); i++ {
		col := l
		if float64(i)*su > a+1e-9 {
			col = slice(col, 0, float64(i)*su, false)
		}
		if float64(i+1)*su < b-1e-9 {
			col = slice(col, 0, float64(i+1)*su, true)
		}
		if len(col) < 3 {
			continue
		}
		c, d := bounds(col, 1)
		for j := int(math.Floor(c/sv + 1e-6)); float64(j)*sv < d-1e-6 || j == int(math.Floor(c/sv+1e-6)); j++ {
			q := col
			if float64(j)*sv > c+1e-9 {
				q = slice(q, 1, float64(j)*sv, false)
			}
			if float64(j+1)*sv < d-1e-9 {
				q = slice(q, 1, float64(j+1)*sv, true)
			}
			if len(q) >= 3 {
				f(i, j, q)
			}
		}
	}
}

// holes says what of a picture is there, in squares; nil when all of it is.
func holes(m *image.NRGBA, n int, least uint8) ([]bool, int, int) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	nx, ny := min(n, max(1, w/2)), min(n, max(1, h/2))
	any := false
	out := make([]bool, nx*ny)
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			s, c := 0, 0
			for y := j * h / ny; y < (j+1)*h/ny; y++ {
				for x := i * w / nx; x < (i+1)*w/nx; x++ {
					s += int(m.Pix[m.PixOffset(x, y)+3])
					c++
				}
			}
			out[j*nx+i] = s >= int(least)*c
			any = any || !out[j*nx+i]
		}
	}
	if !any {
		return nil, 1, 1
	}
	return out, nx, ny
}

// opaque fills a picture's holes with the colour beside them, so that no black rims show.
func opaque(m *image.NRGBA) *image.NRGBA {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	o := image.NewNRGBA(image.Rect(0, 0, w, h))
	copy(o.Pix, m.Pix)
	todo := []int{}
	for i := 0; i < w*h; i++ {
		if o.Pix[4*i+3] < 100 {
			todo = append(todo, i)
		} else {
			o.Pix[4*i+3] = 255
		}
	}
	if len(todo) == w*h {
		for _, i := range todo {
			o.Pix[4*i+3] = 255
		}
		return o
	}
	for len(todo) > 0 {
		left, set := []int{}, []int{}
		val := []color.NRGBA{}
		for _, i := range todo {
			x, y := i%w, i/w
			var r, g, b, n int
			for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}} {
				X, Y := x+d[0], y+d[1]
				if X < 0 || Y < 0 || X >= w || Y >= h {
					continue
				}
				if p := o.Pix[4*(Y*w+X):]; p[3] == 255 {
					r, g, b, n = r+int(p[0]), g+int(p[1]), b+int(p[2]), n+1
				}
			}
			if n == 0 {
				left = append(left, i)
				continue
			}
			set, val = append(set, i), append(val, color.NRGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255})
		}
		for k, i := range set {
			c := val[k]
			copy(o.Pix[4*i:], []uint8{c.R, c.G, c.B, 255})
		}
		todo = left
	}
	return o
}

// Build makes meshes of a model that need nothing of the engine but a plain picture each: faces are cut where a texture
// repeats, what is not there of a texture is cut out of them, and those seen from both sides are there twice.
func (m *Model) Build(skins []*Skin, o Options) ([]*Solid, error) {
	by, order := map[int]*Solid{}, []int{}
	type weld struct {
		p, n [3]int32
		uv   [2]int32
	}
	known, baked := map[int]map[weld]uint32{}, map[int]int{}
	// pieces is how many a part is cut in where its picture repeats
	pieces := func(p *Part, rep float64) (n, faces float64) {
		for i := 0; i+2 < len(p.Mesh.I); i += 3 {
			a, b, c := p.Mesh.V[p.Mesh.I[i]].UV, p.Mesh.V[p.Mesh.I[i+1]].UV, p.Mesh.V[p.Mesh.I[i+2]].UV
			area := math.Abs((b[0]-a[0])*(c[1]-a[1])-(c[0]-a[0])*(b[1]-a[1])) / 2 * rep * rep
			n += 1 + min(area, 96*96/2)
		}
		return n, float64(len(p.Mesh.I) / 3)
	}
	for _, p := range m.Parts {
		var sk *Skin
		if p.Tex >= 0 && p.Tex < len(skins) {
			sk = skins[p.Tex]
		}
		if sk == nil || sk.Base == nil {
			g := image.NewNRGBA(image.Rect(0, 0, 8, 8))
			for i := range g.Pix {
				g.Pix[i] = 200 | uint8(i&3/3*55)
			}
			sk = &Skin{Base: g}
		}
		old, least := sk.Base, uint8(110)
		if p.Tex >= 0 {
			if im, err := m.Tex[p.Tex].Image(); err == nil && (p.Cut || p.Glass) {
				old = im // (the holes are the old texture's, whatever it wears now)
			}
		}
		if p.Glass {
			sum := 0
			for i := 3; i < len(old.Pix); i += 4 {
				sum += int(old.Pix[i])
			}
			if !o.Glass && sum < 70*len(old.Pix)/4 {
				continue
			}
			least = 70
		}
		rep := sk.Repeat
		if rep <= 0 {
			rep = 1
		}
		var gone []bool
		nx, ny := 1, 1
		if p.Cut || p.Glass {
			n, _ := pieces(p, 1)
			fine := 24
			for fine > 8 && n*float64(fine*fine) > 120000 {
				fine -= 4
			}
			gone, nx, ny = holes(old, fine, least)
		}
		key := p.Tex
		mu, mv := p.MirrorU && !sk.Plain, p.MirrorV && !sk.Plain
		fu, fv := 1.0, 1.0
		if mu {
			fu = 2
		}
		if mv {
			fv = 2
		}
		if p.MirrorU {
			key |= 1 << 20
		}
		if p.MirrorV {
			key |= 1 << 21
		}
		if p.Tex < 0 {
			key = 1 << 22
		}
		s := by[key]
		if s == nil {
			// (a picture that repeats often is put side by side with itself, which cuts the faces less)
			n, faces := 0.0, 0.0
			for _, q := range m.Parts {
				if q.Tex == p.Tex && q.MirrorU == p.MirrorU && q.MirrorV == p.MirrorV {
					a, b := pieces(q, rep)
					n, faces = n+a/fu/fv, faces+b
				}
			}
			k, most := 1, 1024
			if n > 20000 {
				most = 2048
			}
			for k < 16 && n/float64(k*k) > 2.5*faces+200 && (max(sk.Base.Rect.Dx(), sk.Base.Rect.Dy())*k*2*int(max(fu, fv)) <= most || n/float64(k*k) > 20000) {
				k *= 2
			}
			baked[key], known[key] = k, map[weld]uint32{}
			s = &Solid{Tex: p.Tex, Mesh: &geom.Mesh{}, Key: key, Base: mirror(opaque(sk.Base), mu, mv), Normal: mirror(sk.Normal, mu, mv), Rough: mirror(sk.Rough, mu, mv), Name: "plain"}
			if p.Tex >= 0 {
				s.Name = m.Tex[p.Tex].Name
			}
			small := func(m *image.NRGBA) *image.NRGBA {
				if m == nil {
					return nil
				}
				w, h := m.Rect.Dx(), m.Rect.Dy()
				for max(w, h)*k > 2048 && min(w, h) > 8 {
					w, h = w/2, h/2
				}
				return tiled(Resize(m, w, h), k, k)
			}
			s.Base, s.Normal, s.Rough = small(s.Base), small(s.Normal), small(s.Rough)
			by[key], order = s, append(order, key)
		}
		s.Cut = s.Cut || gone != nil
		fu, fv = fu*float64(baked[key]), fv*float64(baked[key])
		add := func(P, N geom.V3, uv [2]float64) uint32 {
			w := weld{}
			for i := 0; i < 3; i++ {
				w.p[i], w.n[i] = int32(math.Round(P[i]*5000)), int32(math.Round(N[i]*500))
			}
			w.uv[0], w.uv[1] = int32(math.Round(uv[0]*20000)), int32(math.Round(uv[1]*20000))
			if i, ok := known[key][w]; ok {
				return i
			}
			i := s.Mesh.Add(P, N, geom.V3{1, 0, 0}, uv)
			known[key][w] = i
			return i
		}
		emit := func(l []corner) {
			ids := make([]uint32, len(l))
			for i, c := range l {
				n := c.n
				if k := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); k > 1e-9 {
					n = geom.V3{n[0] / k, n[1] / k, n[2] / k}
				}
				ids[i] = add(geom.V3{c.p[0] * o.Scale, c.p[1] * o.Scale, c.p[2] * o.Scale}, n, c.uv)
			}
			for i := 2; i < len(l); i++ {
				if a, b, c := ids[0], ids[i-1], ids[i]; a != b && b != c && a != c {
					s.Mesh.Tri(a, b, c)
				}
			}
			if p.Both {
				back := make([]uint32, len(l))
				for i := range l {
					v := s.Mesh.V[ids[i]]
					back[i] = add(v.P, geom.V3{-v.N[0], -v.N[1], -v.N[2]}, v.UV)
				}
				for i := 2; i < len(l); i++ {
					s.Mesh.Tri(back[0], back[i], back[i-1])
				}
			}
		}
		// (a picture is cut off at every repeat; one that would be cut in very many pieces repeats less often)
		paint := func(l []corner) {
			for i := range l {
				l[i].uv[0], l[i].uv[1] = l[i].uv[0]*rep/fu, l[i].uv[1]*rep/fv
			}
			for ax := 0; ax < 2; ax++ {
				if a, b := bounds(l, ax); b-a > 96 {
					for i := range l {
						l[i].uv[ax] = (l[i].uv[ax] - a) * 96 / (b - a)
					}
				}
			}
			cells(l, 1, 1, func(i, j int, q []corner) {
				w := make([]corner, len(q))
				for k, c := range q {
					c.uv[0], c.uv[1] = min(1, max(0, c.uv[0]-float64(i))), min(1, max(0, c.uv[1]-float64(j)))
					w[k] = c
				}
				emit(w)
			})
		}
		for i := 0; i+2 < len(p.Mesh.I); i += 3 {
			l := make([]corner, 3)
			for k := range l {
				v := p.Mesh.V[p.Mesh.I[i+k]]
				l[k] = corner{v.P, v.N, v.UV}
				if p.ClampU {
					l[k].uv[0] = min(1, max(0, v.UV[0]))
				}
				if p.ClampV {
					l[k].uv[1] = min(1, max(0, v.UV[1]))
				}
			}
			if gone == nil {
				paint(l)
				continue
			}
			cells(l, 1/float64(nx), 1/float64(ny), func(i, j int, q []corner) {
				x, y := flipped(i, nx, p.MirrorU), flipped(j, ny, p.MirrorV)
				if gone[y*nx+x] {
					paint(append([]corner(nil), q...))
				}
			})
			if len(s.Mesh.V) > 4000000 {
				return nil, fmt.Errorf("%s makes too many pieces: let its texture repeat less often", s.Name)
			}
		}
	}
	out := []*Solid{}
	for _, k := range order {
		if s := by[k]; len(s.Mesh.I) > 0 {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%s has nothing to see but light and haze", m.Name)
	}
	if o.OneTex && len(out) > 1 {
		out = []*Solid{pack(m.Name, out)}
	}
	for _, s := range out {
		s.Mesh.Tangents()
	}
	return out, nil
}

// flipped is a square of a texture that repeats, every other time turned round when it is mirrored.
func flipped(i, n int, mirrored bool) int {
	k := ((i % n) + n) % n
	if mirrored && int(math.Floor(float64(i)/float64(n)))&1 != 0 {
		k = n - 1 - k
	}
	return k
}

const rim = 8

// pack puts several pictures in one, each with a rim of its own edge.
func pack(name string, l []*Solid) *Solid {
	type box struct{ x, y, w, h int }
	k, size := 1.0, 0
	var at []box
	big := append([]int(nil), make([]int, len(l))...)
	for i := range big {
		big[i] = i
	}
	sort.SliceStable(big, func(a, b int) bool { return l[big[a]].Base.Rect.Dy() > l[big[b]].Base.Rect.Dy() })
	for ; ; k *= 0.8 {
		at, size = make([]box, len(l)), 0
		for _, side := range []int{256, 512, 1024, 2048, 4096} {
			x, y, row, ok := 0, 0, 0, true
			for _, i := range big {
				w, h := max(4, int(float64(l[i].Base.Rect.Dx())*k)), max(4, int(float64(l[i].Base.Rect.Dy())*k))
				if x+w+2*rim > side {
					x, y, row = 0, y+row, 0
				}
				if w+2*rim > side || y+h+2*rim > side {
					ok = false
					break
				}
				at[i] = box{x + rim, y + rim, w, h}
				x, row = x+w+2*rim, max(row, h+2*rim)
			}
			if ok {
				size = side
				break
			}
		}
		if size > 0 {
			break
		}
	}
	o := &Solid{Name: name, Tex: -1, Mesh: &geom.Mesh{}, Base: image.NewNRGBA(image.Rect(0, 0, size, size))}
	for _, s := range l {
		if s.Normal != nil && o.Normal == nil {
			o.Normal = filled(size, color.NRGBA{128, 128, 255, 255})
		}
		if s.Rough != nil && o.Rough == nil {
			o.Rough = filled(size, color.NRGBA{200, 200, 200, 255})
		}
		o.Cut = o.Cut || s.Cut
	}
	for i, s := range l {
		b := at[i]
		stamp := func(to, from *image.NRGBA) {
			if to == nil || from == nil {
				return
			}
			from = Resize(from, b.w, b.h)
			for y := -rim; y < b.h+rim; y++ {
				for x := -rim; x < b.w+rim; x++ {
					to.SetNRGBA(b.x+x, b.y+y, from.NRGBAAt(min(b.w-1, max(0, x)), min(b.h-1, max(0, y))))
				}
			}
		}
		stamp(o.Base, s.Base)
		stamp(o.Normal, s.Normal)
		stamp(o.Rough, s.Rough)
		first := uint32(len(o.Mesh.V))
		for _, v := range s.Mesh.V {
			v.UV = [2]float64{(float64(b.x) + 0.5 + v.UV[0]*float64(b.w-1)) / float64(size), (float64(b.y) + 0.5 + v.UV[1]*float64(b.h-1)) / float64(size)}
			o.Mesh.V = append(o.Mesh.V, v)
		}
		for _, j := range s.Mesh.I {
			o.Mesh.I = append(o.Mesh.I, first+j)
		}
	}
	return o
}

func filled(size int, c color.NRGBA) *image.NRGBA {
	m := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < len(m.Pix); i += 4 {
		m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return m
}

// Resize makes a picture larger with smooth curves, or smaller by its mean; it takes it as one that repeats.
func Resize(m *image.NRGBA, w, h int) *image.NRGBA {
	W, H := m.Rect.Dx(), m.Rect.Dy()
	if W == w && H == h {
		return m
	}
	pass := func(src []float64, sw, sh, dw int) []float64 { // (along the rows, the picture turned as it goes)
		out := make([]float64, dw*sh*4)
		k := float64(sw) / float64(dw)
		for x := 0; x < dw; x++ {
			type tap struct {
				i int
				w float64
			}
			taps, sum := []tap{}, 0.0
			c, r := (float64(x)+0.5)*k-0.5, 2.0
			if k > 1 {
				r = 2 * k
			}
			for i := int(math.Ceil(c - r)); i <= int(math.Floor(c+r)); i++ {
				t := math.Abs(float64(i)-c) / max(1, k)
				v := 0.0
				if t < 1 {
					v = 1.5*t*t*t - 2.5*t*t + 1
				} else if t < 2 {
					v = -0.5*t*t*t + 2.5*t*t - 4*t + 2
				}
				taps, sum = append(taps, tap{((i % sw) + sw) % sw, v}), sum+v
			}
			for y := 0; y < sh; y++ {
				o := out[(x*sh+y)*4:]
				for _, t := range taps {
					s := src[(y*sw+t.i)*4:]
					for q := 0; q < 4; q++ {
						o[q] += s[q] * t.w / sum
					}
				}
			}
		}
		return out
	}
	a := make([]float64, W*H*4)
	for i := range a {
		a[i] = float64(m.Pix[i])
	}
	a = pass(pass(a, W, H, w), H, w, h)
	o := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i, v := range a {
		o.Pix[i] = uint8(max(0, min(255, math.Round(v))))
	}
	return o
}

// Better is an old small texture made larger and crisper, with relief worked out of its light and dark.
func Better(m *image.NRGBA) *Skin {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	k := 4
	for k > 1 && max(w, h)*k > 1024 {
		k /= 2
	}
	b := Resize(m, w*k, h*k)
	W, H := w*k, h*k
	light := make([]float64, W*H)
	for i := range light {
		p := b.Pix[4*i:]
		light[i] = (0.3*float64(p[0]) + 0.59*float64(p[1]) + 0.11*float64(p[2])) / 255
	}
	at := func(x, y int) float64 { return light[((y+H)%H)*W+(x+W)%W] }
	o, n := image.NewNRGBA(b.Rect), image.NewNRGBA(b.Rect)
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			i := 4 * (y*W + x)
			mean := (at(x-k, y) + at(x+k, y) + at(x, y-k) + at(x, y+k)) / 4
			d := (at(x, y) - mean) * 255 * 0.6
			for q := 0; q < 3; q++ {
				o.Pix[i+q] = uint8(max(0, min(255, float64(b.Pix[i+q])+d)))
			}
			o.Pix[i+3] = b.Pix[i+3]
			dx, dy := (at(x-k/2-1, y)-at(x+k/2+1, y))*1.6, (at(x, y+k/2+1)-at(x, y-k/2-1))*1.6
			l := math.Sqrt(dx*dx + dy*dy + 1)
			n.Pix[i], n.Pix[i+1], n.Pix[i+2], n.Pix[i+3] = uint8(127.5+127.5*dx/l), uint8(127.5+127.5*dy/l), uint8(127.5+127.5/l), 255
		}
	}
	return &Skin{Base: o, Normal: n}
}
