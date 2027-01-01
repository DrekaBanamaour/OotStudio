// Package geom makes the studio's own solids, their textures and their collision boxes, and reads and writes the
// static mesh file Longshot takes (LSMESH1: position, normal, tangent and handedness, UV; metres, Y up).
package geom

import (
	"encoding/binary"
	"errors"
	"math"
)

type V3 = [3]float64

// Vertex is one corner.
type Vertex struct {
	P, N V3
	T    [4]float64
	UV   [2]float64
}

// Mesh is triangles, counter-clockwise from the front.
type Mesh struct {
	V []Vertex
	I []uint32
}

const (
	MaxVertices = 200000
	MaxIndices  = 600000
	maxCells    = 48 // repeats of a texture along one side of a face
)

func sub(a, b V3) V3         { return V3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add(a, b V3) V3         { return V3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mul(a V3, k float64) V3 { return V3{a[0] * k, a[1] * k, a[2] * k} }
func cross(a, b V3) V3 {
	return V3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a V3) float64 { return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2]) }
func unit(a V3) V3 {
	if l := length(a); l > 1e-12 {
		return mul(a, 1/l)
	}
	return V3{0, 1, 0}
}

// quad adds a flat rectangle at o spanned by u (the texture's right) and v (the texture's up), facing u x v. It is cut
// at every repeat of the texture, so each piece's coordinates stay within 0 to 1 whatever the material's sampler does.
func (m *Mesh) quad(o, u, v V3, tile float64) {
	n, t := unit(cross(u, v)), unit(u)
	cuts := func(l float64) []float64 {
		if tile <= 0 {
			return []float64{0, 1}
		}
		k := l / tile
		if k > maxCells {
			k = maxCells
		}
		out := []float64{0}
		for i := 1.0; i < k-1e-6; i++ {
			out = append(out, i/k)
		}
		return append(out, 1)
	}
	cu, cv := cuts(length(u)), cuts(length(v))
	step := func(c []float64) float64 {
		if len(c) > 2 {
			return c[1]
		}
		if tile > 0 {
			return 0 // one cell: its share worked out below
		}
		return 1
	}
	su, sv := step(cu), step(cv)
	if su == 0 {
		su = math.Max(1, tile/math.Max(length(u), 1e-9))
	}
	if sv == 0 {
		sv = math.Max(1, tile/math.Max(length(v), 1e-9))
	}
	for i := 0; i+1 < len(cu); i++ {
		for j := 0; j+1 < len(cv); j++ {
			uw, vh := (cu[i+1]-cu[i])/su, (cv[j+1]-cv[j])/sv
			at := func(a, b float64) V3 { return add(o, add(mul(u, a), mul(v, b))) }
			b := uint32(len(m.V))
			for _, c := range [4][4]float64{{cu[i], cv[j], 0, 1}, {cu[i+1], cv[j], uw, 1}, {cu[i+1], cv[j+1], uw, 1 - vh}, {cu[i], cv[j+1], 0, 1 - vh}} {
				m.V = append(m.V, Vertex{P: at(c[0], c[1]), N: n, T: [4]float64{t[0], t[1], t[2], 1}, UV: [2]float64{c[2], c[3]}})
			}
			m.I = append(m.I, b, b+1, b+2, b, b+2, b+3)
		}
	}
}

func (m *Mesh) tri(a, b, c V3, ua, ub, uc [2]float64) {
	n, t := unit(cross(sub(b, a), sub(c, a))), unit(sub(b, a))
	k := uint32(len(m.V))
	for i, p := range []V3{a, b, c} {
		m.V = append(m.V, Vertex{P: p, N: n, T: [4]float64{t[0], t[1], t[2], 1}, UV: [][2]float64{ua, ub, uc}[i]})
	}
	m.I = append(m.I, k, k+1, k+2)
}

func (m *Mesh) box(c, s V3, tile float64) {
	x, y, z := s[0]/2, s[1]/2, s[2]/2
	p := func(a, b, d float64) V3 { return V3{c[0] + a*x, c[1] + b*y, c[2] + d*z} }
	X, Y, Z := V3{s[0], 0, 0}, V3{0, s[1], 0}, V3{0, 0, s[2]}
	m.quad(p(-1, -1, 1), X, Y, tile)          // +z
	m.quad(p(1, -1, -1), mul(X, -1), Y, tile) // -z
	m.quad(p(1, -1, 1), mul(Z, -1), Y, tile)  // +x
	m.quad(p(-1, -1, -1), Z, Y, tile)         // -x
	m.quad(p(-1, 1, 1), X, mul(Z, -1), tile)  // +y
	m.quad(p(-1, -1, -1), X, Z, tile)         // -y
}

// Shape makes a built-in solid of a size, its origin the centre of its base.
func Shape(kind string, s V3, tile float64) (*Mesh, error) {
	m := &Mesh{}
	x, z, h := s[0]/2, s[2]/2, s[1]
	switch kind {
	case "box", "plane":
		m.box(V3{0, h / 2, 0}, s, tile)
	case "stairs":
		n := Steps(s)
		for i := 0; i < n; i++ {
			sh, d := h*float64(i+1)/float64(n), s[2]/float64(n)
			m.box(V3{0, sh / 2, z - d*(float64(i)+0.5)}, V3{s[0], sh, d}, tile)
		}
	case "wedge": // rises towards -z
		sl := V3{0, h, -s[2]}
		m.quad(V3{-x, 0, z}, V3{s[0], 0, 0}, sl, tile)
		m.quad(V3{x, 0, -z}, V3{-s[0], 0, 0}, V3{0, h, 0}, tile)
		m.quad(V3{-x, 0, -z}, V3{s[0], 0, 0}, V3{0, 0, s[2]}, tile)
		m.tri(V3{x, 0, z}, V3{x, 0, -z}, V3{x, h, -z}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{1, 0})
		m.tri(V3{-x, 0, -z}, V3{-x, 0, z}, V3{-x, h, -z}, [2]float64{0, 1}, [2]float64{1, 1}, [2]float64{0, 0})
	case "cylinder", "cone":
		const seg = 32
		top := 1.0
		if kind == "cone" {
			top = 0
		}
		ring := func(i int, r, y float64) V3 {
			a := 2 * math.Pi * float64(i) / seg
			return V3{math.Sin(a) * x * r, y, math.Cos(a) * z * r}
		}
		around := math.Pi * (s[0] + s[2]) / 2
		per := 1.0
		if tile > 0 {
			per = math.Max(1, math.Round(around/tile))
		}
		vr := 1
		if tile > 0 {
			vr = int(math.Min(maxCells, math.Max(1, math.Round(h/tile))))
		}
		for i := 0; i < seg; i++ {
			// (each segment's share of a repeat, never crossing its edge)
			frac := func(k int) float64 { return float64(k) * per / seg }
			u0 := frac(i) - math.Floor(frac(i)+1e-9)
			u1 := math.Min(1, u0+per/seg)
			for j := 0; j < vr; j++ {
				a, b := float64(j)/float64(vr), float64(j+1)/float64(vr)
				ra, rb := 1+(top-1)*a, 1+(top-1)*b
				p := []V3{ring(i, ra, h*a), ring(i+1, ra, h*a), ring(i+1, rb, h*b), ring(i, rb, h*b)}
				uv := [][2]float64{{u0, 1}, {u1, 1}, {u1, 0}, {u0, 0}}
				k := uint32(len(m.V))
				slope := (1 - top) * (x + z) / 2 / h
				for q := range p {
					an := 2 * math.Pi * float64(i+[]int{0, 1, 1, 0}[q]) / seg
					n := unit(V3{math.Sin(an) / x, slope / ((x + z) / 2), math.Cos(an) / z})
					m.V = append(m.V, Vertex{P: p[q], N: n, T: [4]float64{math.Cos(an), 0, -math.Sin(an), 1}, UV: uv[q]})
				}
				m.I = append(m.I, k, k+1, k+2)
				if rb > 1e-6 {
					m.I = append(m.I, k, k+2, k+3)
				}
			}
			cap := func(y float64, up bool) {
				c := func(p V3) [2]float64 { return [2]float64{0.5 + p[0]/(2*x)*0.5, 0.5 + p[2]/(2*z)*0.5} }
				a, b, o := ring(i, 1, y), ring(i+1, 1, y), V3{0, y, 0}
				if up {
					m.tri(o, a, b, c(o), c(a), c(b))
				} else {
					m.tri(o, b, a, c(o), c(b), c(a))
				}
			}
			cap(0, false)
			if top > 0 {
				cap(h, true)
			}
		}
	case "sphere":
		const lat, lon = 16, 24
		for i := 0; i < lat; i++ {
			for j := 0; j < lon; j++ {
				pt := func(a, b int) Vertex {
					th, ph := math.Pi*float64(a)/lat, 2*math.Pi*float64(b)/lon
					d := V3{math.Sin(th) * math.Sin(ph), math.Cos(th), math.Sin(th) * math.Cos(ph)}
					return Vertex{P: V3{d[0] * x, h/2 + d[1]*h/2, d[2] * z}, N: unit(V3{d[0] / x, d[1] / (h / 2), d[2] / z}),
						T: [4]float64{math.Cos(ph), 0, -math.Sin(ph), 1}, UV: [2]float64{float64(b%lon) / lon, float64(a) / lat}}
				}
				q := []Vertex{pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1)}
				q[2].UV[0], q[3].UV[0] = float64(j+1)/lon, float64(j+1)/lon
				k := uint32(len(m.V))
				m.V = append(m.V, q...)
				if i < lat-1 {
					m.I = append(m.I, k, k+1, k+2)
				}
				if i > 0 {
					m.I = append(m.I, k, k+2, k+3)
				}
			}
		}
	default:
		return nil, errors.New("no shape " + kind)
	}
	if len(m.V) > MaxVertices || len(m.I) > MaxIndices {
		return nil, errors.New("too detailed: raise the material's tile size, or split the object")
	}
	return m, nil
}

// Steps is how many steps stairs of a size have: about 0.18 m each.
func Steps(s V3) int {
	n := int(math.Round(s[1] / 0.18))
	if n < 1 {
		n = 1
	}
	if n > 40 {
		n = 40
	}
	return n
}

// Bounds is a mesh with no face to see whose bounds are a box: the engine fits a prop's collision to its mesh's bounds,
// so this makes an invisible solid. Its centre is the origin.
func Bounds(s V3) *Mesh {
	m := &Mesh{}
	for _, k := range []float64{-0.5, 0.5} {
		p := mul(s, k)
		b := uint32(len(m.V))
		for i := 0; i < 3; i++ {
			m.V = append(m.V, Vertex{P: p, N: V3{0, 1, 0}, T: [4]float64{1, 0, 0, 1}})
		}
		m.I = append(m.I, b, b+1, b+2)
	}
	return m
}

// Encode writes LSMESH1.
func (m *Mesh) Encode() []byte {
	out := make([]byte, 0, 16+48*len(m.V)+4*len(m.I))
	out = append(out, "LSMESH1\x00"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(m.V)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(m.I)))
	f := func(v float64) { out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v))) }
	for _, v := range m.V {
		for _, x := range []float64{v.P[0], v.P[1], v.P[2], v.N[0], v.N[1], v.N[2], v.T[0], v.T[1], v.T[2], v.T[3], v.UV[0], v.UV[1]} {
			f(x)
		}
	}
	for _, i := range m.I {
		out = binary.LittleEndian.AppendUint32(out, i)
	}
	return out
}

// Decode reads LSMESH1.
func Decode(b []byte) (*Mesh, error) {
	bad := errors.New("not an LSMESH1 file")
	if len(b) < 16 || string(b[:8]) != "LSMESH1\x00" {
		return nil, bad
	}
	nv, ni := int(binary.LittleEndian.Uint32(b[8:])), int(binary.LittleEndian.Uint32(b[12:]))
	if nv > MaxVertices || ni > MaxIndices || len(b) != 16+48*nv+4*ni {
		return nil, bad
	}
	m := &Mesh{V: make([]Vertex, nv), I: make([]uint32, ni)}
	f := func(at int) float64 { return float64(math.Float32frombits(binary.LittleEndian.Uint32(b[at:]))) }
	for i := range m.V {
		a := 16 + 48*i
		v := &m.V[i]
		for k := 0; k < 3; k++ {
			v.P[k], v.N[k] = f(a+4*k), f(a+12+4*k)
		}
		for k := 0; k < 4; k++ {
			v.T[k] = f(a + 24 + 4*k)
		}
		v.UV = [2]float64{f(a + 40), f(a + 44)}
	}
	for i := range m.I {
		m.I[i] = binary.LittleEndian.Uint32(b[16+48*nv+4*i:])
		if int(m.I[i]) >= nv {
			return nil, bad
		}
	}
	return m, nil
}

// Scaled is the mesh sized along its axes.
func (m *Mesh) Scaled(s V3) *Mesh {
	o := &Mesh{V: append([]Vertex(nil), m.V...), I: m.I}
	for i := range o.V {
		v := &o.V[i]
		for k := 0; k < 3; k++ {
			v.P[k] *= s[k]
			v.N[k] /= s[k]
			v.T[k] *= s[k]
		}
		v.N = unit(v.N)
		t := unit(V3{v.T[0], v.T[1], v.T[2]})
		v.T = [4]float64{t[0], t[1], t[2], v.T[3]}
	}
	return o
}

// Box is the mesh's bounds.
func (m *Mesh) Box() (lo, hi V3) {
	lo, hi = V3{math.Inf(1), math.Inf(1), math.Inf(1)}, V3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range m.V {
		for k := 0; k < 3; k++ {
			lo[k], hi[k] = math.Min(lo[k], v.P[k]), math.Max(hi[k], v.P[k])
		}
	}
	return
}

// Add adds a corner (its tangent t along the texture's right) and gives its number.
func (m *Mesh) Add(p, n, t V3, uv [2]float64) uint32 {
	m.V = append(m.V, Vertex{P: p, N: n, T: [4]float64{t[0], t[1], t[2], 1}, UV: uv})
	return uint32(len(m.V) - 1)
}

// Tri adds a triangle of corners, counter-clockwise from its front.
func (m *Mesh) Tri(a, b, c uint32) { m.I = append(m.I, a, b, c) }

// Tangents works out every corner's tangent from its triangles' texture coordinates: along growing U, its handedness
// that of growing V (down the image), as glTF has it.
func (m *Mesh) Tangents() {
	t, b := make([]V3, len(m.V)), make([]V3, len(m.V))
	for i := 0; i+2 < len(m.I); i += 3 {
		p, q, r := m.I[i], m.I[i+1], m.I[i+2]
		a, c, d := m.V[p], m.V[q], m.V[r]
		e, f := sub(c.P, a.P), sub(d.P, a.P)
		x1, y1, x2, y2 := c.UV[0]-a.UV[0], c.UV[1]-a.UV[1], d.UV[0]-a.UV[0], d.UV[1]-a.UV[1]
		k := x1*y2 - x2*y1
		if math.Abs(k) < 1e-14 {
			continue
		}
		u, v := mul(sub(mul(e, y2), mul(f, y1)), 1/k), mul(sub(mul(f, x1), mul(e, x2)), 1/k)
		for _, j := range []uint32{p, q, r} {
			t[j], b[j] = add(t[j], u), add(b[j], v)
		}
	}
	for i := range m.V {
		v := &m.V[i]
		n := v.N
		d := t[i][0]*n[0] + t[i][1]*n[1] + t[i][2]*n[2]
		u := sub(t[i], mul(n, d))
		w := 1.0
		if length(u) < 1e-9 {
			u = cross(n, V3{0, 0, 1})
			if length(u) < 1e-3 {
				u = cross(n, V3{1, 0, 0})
			}
		} else if c := cross(n, u); c[0]*b[i][0]+c[1]*b[i][1]+c[2]*b[i][2] < 0 {
			w = -1
		}
		u = unit(u)
		v.T = [4]float64{u[0], u[1], u[2], w}
	}
}

// Split cuts a mesh into ones small enough for the game.
func (m *Mesh) Split() []*Mesh {
	if len(m.V) <= MaxVertices && len(m.I) <= MaxIndices {
		return []*Mesh{m}
	}
	var out []*Mesh
	var c *Mesh
	var at map[uint32]uint32
	for i := 0; i+2 < len(m.I); i += 3 {
		if c == nil || len(c.V)+3 > MaxVertices || len(c.I)+3 > MaxIndices {
			c, at = &Mesh{}, map[uint32]uint32{}
			out = append(out, c)
		}
		for _, j := range m.I[i : i+3] {
			k, ok := at[j]
			if !ok {
				k = uint32(len(c.V))
				at[j] = k
				c.V = append(c.V, m.V[j])
			}
			c.I = append(c.I, k)
		}
	}
	return out
}
