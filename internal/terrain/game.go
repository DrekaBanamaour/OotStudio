package terrain

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"sort"

	"ootstudio/internal/geom"
)

// ChunkCells is the most cells of a chunk along a side: what the game draws and makes as one.
const ChunkCells = 32

// Chunk is a piece of the ground: cells I0 to I1 and J0 to J1, about Mid.
type Chunk struct {
	I0, J0, I1, J1 int
	Mid            [3]float64
}

// Chunks cuts the ground.
func (f *Field) Chunks() []Chunk {
	var out []Chunk
	for j := 0; j < f.D; j += ChunkCells {
		for i := 0; i < f.W; i += ChunkCells {
			c := Chunk{I0: i, J0: j, I1: min(f.W, i+ChunkCells), J1: min(f.D, j+ChunkCells)}
			lo, hi := math.Inf(1), math.Inf(-1)
			for b := c.J0; b <= c.J1; b++ {
				for a := c.I0; a <= c.I1; a++ {
					lo, hi = math.Min(lo, f.at(a, b)), math.Max(hi, f.at(a, b))
				}
			}
			c.Mid = [3]float64{(f.X(c.I0) + f.X(c.I1)) / 2, math.Round((lo+hi)/2*4) / 4, (f.Z(c.J0) + f.Z(c.J1)) / 2}
			out = append(out, c)
		}
	}
	return out
}

// Gutter is the texels of a chunk's texture past each edge, so that filtering never reaches the far side.
const Gutter = 4

// Mesh is a chunk's surface about its middle, with walls down the terrain's own outer edges.
func (f *Field) Mesh(c Chunk, texels int) *geom.Mesh {
	m := &geom.Mesh{}
	n, d := c.I1-c.I0, c.J1-c.J0
	in, span := float64(Gutter)/float64(texels), 1-2*float64(Gutter)/float64(texels)
	vert := func(i, j int, drop float64, nrm [3]float64) uint32 {
		p := geom.V3{f.X(i) - c.Mid[0], f.at(i, j) - c.Mid[1] - drop, f.Z(j) - c.Mid[2]}
		uv := [2]float64{in + span*float64(i-c.I0)/float64(n), in + span*float64(j-c.J0)/float64(d)}
		// (the tangent runs along x, as the texture does)
		t := geom.V3{nrm[1], -nrm[0], 0}
		l := math.Hypot(t[0], t[1])
		if l < 1e-6 {
			t, l = geom.V3{1, 0, 0}, 1
		}
		return m.Add(p, geom.V3(nrm), geom.V3{t[0] / l, t[1] / l, 0}, uv)
	}
	for j := c.J0; j <= c.J1; j++ {
		for i := c.I0; i <= c.I1; i++ {
			vert(i, j, 0, f.Normal(i, j))
		}
	}
	id := func(i, j int) uint32 { return uint32((j-c.J0)*(n+1) + i - c.I0) }
	for j := c.J0; j < c.J1; j++ {
		for i := c.I0; i < c.I1; i++ {
			a, b, e, g := id(i, j), id(i+1, j), id(i, j+1), id(i+1, j+1)
			if f.flip(i, j) {
				m.Tri(a, e, b)
				m.Tri(b, e, g)
			} else {
				m.Tri(a, g, b)
				m.Tri(a, e, g)
			}
		}
	}
	wall := func(i0, j0, i1, j1 int, nrm [3]float64) {
		a, b := vert(i0, j0, 0, nrm), vert(i1, j1, 0, nrm)
		e, g := vert(i0, j0, Skirt, nrm), vert(i1, j1, Skirt, nrm)
		m.Tri(a, b, e)
		m.Tri(b, g, e)
	}
	for i := c.I0; i < c.I1; i++ {
		if c.J0 == 0 {
			wall(i, 0, i+1, 0, [3]float64{0, 0, -1})
		}
		if c.J1 == f.D {
			wall(i+1, f.D, i, f.D, [3]float64{0, 0, 1})
		}
	}
	for j := c.J0; j < c.J1; j++ {
		if c.I0 == 0 {
			wall(0, j+1, 0, j, [3]float64{-1, 0, 0})
		}
		if c.I1 == f.W {
			wall(f.W, j, f.W, j+1, [3]float64{1, 0, 0})
		}
	}
	return m
}

// Face is a cell of the ground as a collision mesh has it: its corners about the chunk's middle, counter-clockwise from
// above, from one end of the fold it is drawn with.
type Face struct {
	P     [4][3]float64
	Layer int
}

// Faces are a chunk's cells.
func (f *Field) Faces(c Chunk) []Face {
	var out []Face
	p := func(i, j int) [3]float64 {
		return [3]float64{f.X(i) - c.Mid[0], f.at(i, j) - c.Mid[1], f.Z(j) - c.Mid[2]}
	}
	for j := c.J0; j < c.J1; j++ {
		for i := c.I0; i < c.I1; i++ {
			q := Face{Layer: f.Top(f.X(i)+f.Cell/2, f.Z(j)+f.Cell/2)}
			if f.flip(i, j) {
				q.P = [4][3]float64{p(i+1, j), p(i, j), p(i, j+1), p(i+1, j+1)}
			} else {
				q.P = [4][3]float64{p(i, j), p(i, j+1), p(i+1, j+1), p(i+1, j)}
			}
			out = append(out, q)
		}
	}
	return out
}

// Skirt is how far the outer walls go down, and Thick how deep a solid is under the ground.
const (
	Skirt = 3.0
	Thick = 1.5
)

// Prism is a convex solid under the ground: a triangle of it, or two that meet in a ridge. Top is its corners in the
// terrain's own space, in order seen from above; its floor is flat. Layer is the one under its middle.
type Prism struct {
	Top   [][3]float64
	Floor float64
	Layer int
}

// Prisms fits solids under the whole ground, their tops within near metres of it, each in the chunk its middle is in.
func (f *Field) Prisms(chunks []Chunk, near float64) [][]Prism {
	out := make([][]Prism, len(chunks))
	d := f.tin(near * 0.75)
	at := func(c int) [3]float64 { return [3]float64{f.X(d.x[c]), f.at(d.x[c], d.y[c]), f.Z(d.y[c])} }
	n := len(d.t) / 3
	mid := func(p [][3]float64) (x, z float64) {
		for _, q := range p {
			x, z = x+q[0]/float64(len(p)), z+q[2]/float64(len(p))
		}
		return
	}
	layer := make([]int, n)
	for t := range layer {
		layer[t] = f.Top(mid([][3]float64{at(d.t[t*3]), at(d.t[t*3+1]), at(d.t[t*3+2])}))
	}
	// Two triangles over one edge are one solid when their outline is convex and the edge between them is no hollow
	// (or one too slight to feel): the flattest pairs first.
	type pair struct {
		e   int
		dip float64
	}
	var pairs []pair
	turn := func(a, b, c int) int { return side(d.x[a], d.y[a], d.x[b], d.y[b], d.x[c], d.y[c]) }
	for e, o := range d.h {
		if o < e || layer[e/3] != layer[o/3] {
			continue
		}
		a, b := d.t[e], d.t[e-e%3+(e+1)%3]
		p, q := d.t[e-e%3+(e+2)%3], d.t[o-o%3+(o+2)%3]
		// the outline p a q b
		s := turn(p, a, q) > 0
		if turn(p, a, q) == 0 || turn(q, b, p) == 0 || s != (turn(q, b, p) > 0) {
			continue
		}
		// where the line from p to q crosses the edge, how far it passes over the edge
		k := float64(turn(p, a, q)) / float64(turn(p, a, q)+turn(q, b, p))
		A, B, P, Q := at(a), at(b), at(p), at(q)
		m := float64(turn(a, q, b)) / float64(turn(a, q, b)+turn(b, p, a))
		dip := (Q[1] + (P[1]-Q[1])*m) - (A[1] + (B[1]-A[1])*k)
		// (the two halves of one cell are always one: its solid bulges as the cell is drawn)
		if x, y := d.x[a]-d.x[b], d.y[a]-d.y[b]; x*x == 1 && y*y == 1 && math.Abs(float64(turn(p, a, q))) == 1 && math.Abs(float64(turn(q, b, p))) == 1 {
			dip = -1
		} else if dip > near*0.25 {
			continue
		} else {
			dip = math.Abs(dip)
		}
		pairs = append(pairs, pair{e, dip})
	}
	sort.SliceStable(pairs, func(i, j int) bool { return pairs[i].dip < pairs[j].dip })
	used := make([]bool, n)
	wide := (f.W + ChunkCells - 1) / ChunkCells
	put := func(l int, c ...int) {
		p := Prism{Layer: l, Floor: math.Inf(1)}
		if turn(c[0], c[1], c[2]) < 0 {
			for i, j := 0, len(c)-1; i < j; i, j = i+1, j-1 {
				c[i], c[j] = c[j], c[i]
			}
		}
		for _, k := range c {
			q := at(k)
			p.Top = append(p.Top, q)
			p.Floor = math.Min(p.Floor, q[1]-Thick)
		}
		x, z := mid(p.Top)
		i, j := int((x+f.SizeX()/2)/f.Cell)/ChunkCells, int((z+f.SizeZ()/2)/f.Cell)/ChunkCells
		k := min(j*wide+i, len(chunks)-1)
		out[k] = append(out[k], p)
	}
	for _, x := range pairs {
		e, o := x.e, d.h[x.e]
		if used[e/3] || used[o/3] {
			continue
		}
		used[e/3], used[o/3] = true, true
		put(layer[e/3], d.t[e-e%3+(e+2)%3], d.t[e], d.t[o-o%3+(o+2)%3], d.t[e-e%3+(e+1)%3])
	}
	for t := range used {
		if !used[t] && turn(d.t[t*3], d.t[t*3+1], d.t[t*3+2]) != 0 {
			put(layer[t], d.t[t*3], d.t[t*3+1], d.t[t*3+2])
		}
	}
	for _, l := range out {
		sort.SliceStable(l, func(a, b int) bool { return l[a].Layer < l[b].Layer })
	}
	return out
}

// Fit is Prisms within a number of solids: coarser, up to a quarter metre, when the ground is too rugged for near.
func (f *Field) Fit(chunks []Chunk, near float64, most int) (solids [][]Prism, off float64) {
	for off = near; ; off *= 1.35 {
		solids = f.Prisms(chunks, off)
		n := 0
		for _, l := range solids {
			n += len(l)
		}
		if n <= most || off > 0.25 {
			return
		}
	}
}

// Surface is a layer's textures for baking. Normal and Rough may be nil.
type Surface struct {
	Base, Normal, Rough *image.NRGBA
	TwoChannel          bool    // the normal map holds x and y alone
	Roughness           float64 // where Rough is nil
	Tile                float64 // metres a repeat
}

// Baked is a chunk's textures, as PNG files.
type Baked struct{ Base, Normal, Rough []byte }

// sides says how much of a point's picture comes from the side, whether that side faces x (1) or z (0), and its height.
func (f *Field) sides(x, z float64) (side, face, up float64) {
	const e = 0.6
	h := func(x, z float64) float64 {
		v, _ := f.Height(math.Max(-f.SizeX()/2, math.Min(f.SizeX()/2, x)), math.Max(-f.SizeZ()/2, math.Min(f.SizeZ()/2, z)))
		return v
	}
	a, b := math.Abs(h(x+e, z)-h(x-e, z))/(2*e), math.Abs(h(x, z+e)-h(x, z-e))/(2*e)
	s := math.Hypot(a, b)
	if s < 0.7 {
		return 0, 0, 0
	}
	// (the two sides' pictures meet over a narrow seam)
	return math.Min(1, (s-0.7)/0.6), math.Max(0, math.Min(1, (a-b)/(a+b)*4+0.5)), h(x, z)
}

// Bake paints a chunk's textures from its layers, texels a side.
func (f *Field) Bake(c Chunk, layers []Surface, texels int) Baked {
	base, nrm, rgh := image.NewNRGBA(image.Rect(0, 0, texels, texels)), image.NewNRGBA(image.Rect(0, 0, texels, texels)), image.NewNRGBA(image.Rect(0, 0, texels, texels))
	inner := float64(texels - 2*Gutter)
	wx, wz := float64(c.I1-c.I0)*f.Cell, float64(c.J1-c.J0)*f.Cell
	n := f.PW() * f.PD()
	x0, z0 := f.X(c.I0), f.Z(c.J0)
	for q := 0; q < texels; q++ {
		z := z0 + (float64(q)+0.5-Gutter)/inner*wz
		for p := 0; p < texels; p++ {
			x := x0 + (float64(p)+0.5-Gutter)/inner*wx
			u := math.Min(float64(f.PW())-1.001, math.Max(0, (x+f.SizeX()/2)/f.Cell*PaintScale))
			v := math.Min(float64(f.PD())-1.001, math.Max(0, (z+f.SizeZ()/2)/f.Cell*PaintScale))
			i, j := int(u), int(v)
			a, b := u-float64(i), v-float64(j)
			k := j*f.PW() + i
			var col, nn [3]float64
			var ro, sum float64
			// (ground seen from above only would smear down a cliff: what is steep takes its picture from the side too)
			side, face, up := f.sides(x, z)
			for l, s := range layers {
				pl := f.P[l*n:]
				w := (float64(pl[k])*(1-a)+float64(pl[k+1])*a)*(1-b) + (float64(pl[k+f.PW()])*(1-a)+float64(pl[k+f.PW()+1])*a)*b
				if w < 1 {
					continue
				}
				su, sv := x/s.Tile, z/s.Tile
				t := sample(s.Base, su, sv, texels, s.Tile/wx)
				if side > 0.02 {
					o := sample(s.Base, (x*(1-face)+z*face)/s.Tile, -up/s.Tile, texels, s.Tile/wx)
					for e := range t {
						t[e] = t[e]*(1-side) + o[e]*side
					}
				}
				// (the brighter of two grounds shows through first, so an edge is ragged and not a smear)
				w *= 0.55 + 0.9*(t[0]+t[1]+t[2])/765
				sum += w
				for e := range col {
					col[e] += t[e] * w
				}
				m := [3]float64{0, 0, 1}
				if s.Normal != nil {
					t := sample(s.Normal, su, sv, texels, s.Tile/wx)
					m = [3]float64{t[0]/127.5 - 1, t[1]/127.5 - 1, t[2]/127.5 - 1}
					if s.TwoChannel {
						m[2] = math.Sqrt(math.Max(0, 1-m[0]*m[0]-m[1]*m[1]))
					}
					m[0], m[1] = m[0]*(1-side*0.7), m[1]*(1-side*0.7)
				}
				for e := range nn {
					nn[e] += m[e] * w
				}
				if s.Rough != nil {
					ro += sample(s.Rough, su, sv, texels, s.Tile/wx)[0] * w
				} else {
					ro += s.Roughness * 255 * w
				}
			}
			if sum == 0 {
				sum = 1
			}
			o := q*base.Stride + p*4
			for e := range col {
				base.Pix[o+e] = b8(col[e] / sum)
			}
			l := math.Max(1e-6, math.Sqrt(nn[0]*nn[0]+nn[1]*nn[1]+nn[2]*nn[2]))
			for e := range nn {
				nrm.Pix[o+e] = b8((nn[e]/l + 1) * 127.5)
			}
			r := b8(ro / sum)
			rgh.Pix[o], rgh.Pix[o+1], rgh.Pix[o+2] = r, r, r
			base.Pix[o+3], nrm.Pix[o+3], rgh.Pix[o+3] = 255, 255, 255
		}
	}
	return Baked{enc(base), enc(nrm), enc(rgh)}
}

// sample reads a repeating image: the mean over what a texel covers when the image is finer.
func sample(m *image.NRGBA, u, v float64, texels int, share float64) [3]float64 {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	u, v = (u-math.Floor(u))*float64(w), (v-math.Floor(v))*float64(h)
	k := clamp(int(math.Round(float64(w)/(share*float64(texels)))), 1, 8)
	var o [3]float64
	if k == 1 {
		i, j := math.Floor(u-0.5), math.Floor(v-0.5)
		a, b := u-0.5-i, v-0.5-j
		for _, q := range [4][3]float64{{0, 0, (1 - a) * (1 - b)}, {1, 0, a * (1 - b)}, {0, 1, (1 - a) * b}, {1, 1, a * b}} {
			p := ((int(j)+int(q[1])+h)%h)*m.Stride + ((int(i)+int(q[0])+w)%w)*4
			for e := range o {
				o[e] += float64(m.Pix[p+e]) * q[2]
			}
		}
		return o
	}
	for b := 0; b < k; b++ {
		for a := 0; a < k; a++ {
			p := ((int(v)+b-k/2+h)%h)*m.Stride + ((int(u)+a-k/2+w)%w)*4
			for e := range o {
				o[e] += float64(m.Pix[p+e])
			}
		}
	}
	for e := range o {
		o[e] /= float64(k * k)
	}
	return o
}

// Picture reads a PNG for a surface.
func Picture(b []byte) (*image.NRGBA, error) {
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if n, ok := m.(*image.NRGBA); ok && n.Rect.Min == (image.Point{}) {
		return n, nil
	}
	r := m.Bounds()
	n := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := 0; y < r.Dy(); y++ {
		for x := 0; x < r.Dx(); x++ {
			n.Set(x, y, m.At(r.Min.X+x, r.Min.Y+y))
		}
	}
	return n, nil
}

func b8(v float64) uint8 { return uint8(math.Max(0, math.Min(255, math.Round(v)))) }
func enc(m image.Image) []byte {
	var b bytes.Buffer
	e := png.Encoder{CompressionLevel: png.BestSpeed}
	_ = e.Encode(&b, m)
	return b.Bytes()
}

// Block is a turned box under a piece of the ground, for an engine that takes no other solid.
type Block struct {
	geom.Solid
	Layer int
}

// Boxes covers the ground with boxes turned to lie under it, at most so many: coarser than Prisms, and with small lips
// where two meet.
func (f *Field) Boxes(near float64, most int) (out []Block, off float64) {
	for off = near; ; off *= 1.4 {
		out = nil
		var cut func(i, j, n int)
		cut = func(i, j, n int) {
			if i >= f.W || j >= f.D {
				return
			}
			a, b := i+n, j+n
			four := func() {
				h := n / 2
				cut(i, j, h)
				cut(i+h, j, h)
				cut(i, j+h, h)
				cut(i+h, j+h, h)
			}
			if a > f.W || b > f.D {
				four()
				return
			}
			// the plane nearest its points
			var s, sx, sz, m float64
			mid := float64(n) / 2
			var xx float64
			for q := 0; q <= n; q++ {
				for p := 0; p <= n; p++ {
					h, u, v := f.at(i+p, j+q), float64(p)-mid, float64(q)-mid
					s, sx, sz, m, xx = s+h, sx+h*u, sz+h*v, m+1, xx+u*u
				}
			}
			c, gx, gz := s/m, sx/xx, sz/xx
			worst := 0.0
			for q := 0; q <= n; q++ {
				for p := 0; p <= n; p++ {
					worst = math.Max(worst, math.Abs(c+gx*(float64(p)-mid)+gz*(float64(q)-mid)-f.at(i+p, j+q)))
				}
			}
			if n > 1 && worst > off {
				four()
				return
			}
			gx, gz = gx/f.Cell, gz/f.Cell
			lx, l := math.Hypot(1, gx), math.Sqrt(1+gx*gx+gz*gz)
			x := geom.V3{1 / lx, gx / lx, 0}
			y := geom.V3{-gx / l, 1 / l, -gz / l}
			z := geom.V3{x[1]*y[2] - x[2]*y[1], x[2]*y[0] - x[0]*y[2], x[0]*y[1] - x[1]*y[0]}
			w := float64(n) * f.Cell
			const deep = 0.8
			sol := geom.Solid{Rotation: geom.Angles(x, y, z), Size: geom.V3{math.Round((w*lx+0.06)*20) / 20, deep, math.Round((w/math.Max(0.2, z[2])+0.06)*20) / 20}}
			top := geom.V3{f.X(i) + w/2, c, f.Z(j) + w/2}
			for k := range top {
				sol.Center[k] = top[k] - y[k]*deep/2
			}
			out = append(out, Block{sol, f.Top(top[0], top[2])})
		}
		for j := 0; j < f.D; j += 16 {
			for i := 0; i < f.W; i += 16 {
				cut(i, j, 16)
			}
		}
		if len(out) <= most || off > 3 {
			return
		}
	}
}
