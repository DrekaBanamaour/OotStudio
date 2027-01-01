package n3ds

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"math"
	"strings"

	"ootstudio/internal/geom"
)

// Tex is a texture of a model.
type Tex struct {
	Name   string `json:"name"`
	W      int    `json:"width"`
	H      int    `json:"height"`
	format uint32
	data   []byte
	solid  bool // nothing that wears it is see-through: its alpha, if it has one, is for something else
}

// Image decodes it, its top row first.
func (t *Tex) Image() (*image.NRGBA, error) {
	m, err := Decode(t.data, t.W, t.H, t.format)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", t.Name, err)
	}
	if t.solid {
		for i := 3; i < len(m.Pix); i += 4 {
			m.Pix[i] = 255
		}
	}
	return m, nil
}

// Key is a texture's own: the same in every room that wears it.
func (t *Tex) Key() string {
	h := sha256.New()
	fmt.Fprint(h, t.Name, t.W, t.H, t.format)
	h.Write(t.data)
	return hex.EncodeToString(h.Sum(nil)[:5])
}

// Part is the faces of a model that wear one material.
type Part struct {
	Tex            int // of the model's; -1: none
	MirrorU        bool
	MirrorV        bool
	ClampU, ClampV bool
	Cut, Glass     bool // parts of its texture are not drawn; it is see-through
	Both           bool // seen from behind too
	Mesh           geom.Mesh
}

// Model is a model in the pose it was made in, in the game's units.
type Model struct {
	Name  string
	Tex   []*Tex
	Parts []*Part
	Bones int
}

type mat4 [12]float64 // rows of three and a place

func (a mat4) times(b mat4) (o mat4) {
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			o[r*4+c] = a[r*4]*b[c] + a[r*4+1]*b[4+c] + a[r*4+2]*b[8+c]
		}
		o[r*4+3] += a[r*4+3]
	}
	return
}
func (a mat4) point(v geom.V3, w float64) (o geom.V3) {
	for r := 0; r < 3; r++ {
		o[r] = a[r*4]*v[0] + a[r*4+1]*v[1] + a[r*4+2]*v[2] + a[r*4+3]*w
	}
	return
}

// ReadModel reads a CMB model (version 6 of Ocarina of Time 3D, 10 of Majora's Mask 3D).
func ReadModel(d []byte) (m *Model, err error) {
	defer func() {
		if x := recover(); x != nil {
			m, err = nil, fmt.Errorf("the model is not laid out as expected: %v", x)
		}
	}()
	if len(d) < 0x50 || string(d[:4]) != "cmb " {
		return nil, fmt.Errorf("not a model")
	}
	u := func(b []byte, o int) int { return int(le.Uint32(b[o:])) }
	h := func(b []byte, o int) int { return int(le.Uint16(b[o:])) }
	f := func(b []byte, o int) float64 { return float64(math.Float32frombits(le.Uint32(b[o:]))) }
	str := func(b []byte) string { s, _, _ := strings.Cut(string(b), "\x00"); return strings.TrimSpace(s) }
	mm := false
	switch u(d, 8) {
	case 6:
	case 10:
		mm = true
	default:
		return nil, fmt.Errorf("a model of version %d", u(d, 8))
	}
	at := map[string]int{}
	keys := []string{"skl", "mats", "tex", "sklm", "luts", "vatr", "idx", "img"}
	attrs, bone, matSize, primAt, dimAt, meshSize := 8, 40, 0x15c, 0x108, 0x104, 4
	iUV, iBone := 3, 6
	if mm {
		keys = []string{"skl", "qtrs", "mats", "tex", "sklm", "luts", "vatr", "idx", "img"}
		attrs, bone, matSize, primAt, dimAt, meshSize = 9, 44, 0x16c, 0x124, 0x120, 12
		iUV, iBone = 4, 7
	}
	for i, k := range keys {
		at[k] = u(d, 0x24+4*i)
	}
	m = &Model{Name: str(d[0x10:0x20])}
	// bones
	s := d[at["skl"]:]
	m.Bones = u(s, 8)
	if m.Bones > 1024 {
		return nil, fmt.Errorf("%d bones", m.Bones)
	}
	world := make([]mat4, m.Bones)
	for i := range world {
		o := 16 + i*bone
		v := func(k int) float64 { return f(s, o+4+4*k) }
		sx, cx, sy, cy, sz, cz := math.Sin(v(3)), math.Cos(v(3)), math.Sin(v(4)), math.Cos(v(4)), math.Sin(v(5)), math.Cos(v(5))
		w := mat4{cz * cy * v(0), (cz*sy*sx - sz*cx) * v(1), (cz*sy*cx + sz*sx) * v(2), v(6),
			sz * cy * v(0), (sz*sy*sx + cz*cx) * v(1), (sz*sy*cx - cz*sx) * v(2), v(7),
			-sy * v(0), cy * sx * v(1), cy * cx * v(2), v(8)}
		if p := int(int16(h(s, o+2))); p >= 0 {
			w = world[p].times(w)
		}
		world[i] = w
	}
	// textures
	t, img := d[at["tex"]:], d[at["img"]:]
	for i := 0; i < u(t, 8); i++ {
		o := 12 + 36*i
		x := &Tex{Name: str(t[o+20 : o+36]), W: h(t, o+8), H: h(t, o+10), format: uint32(u(t, o+12)), data: img[u(t, o+16) : u(t, o+16)+u(t, o)]}
		if x.Name == "" {
			x.Name = fmt.Sprintf("texture%d", i)
		}
		m.Tex = append(m.Tex, x)
	}
	// materials
	type material struct {
		tex              int
		wrapU, wrapV, uv int
		su, sv, tu, tv   float64
		rot              float64
		part             *Part
	}
	ms := d[at["mats"]:]
	mats := make([]*material, u(ms, 8))
	for i := range mats {
		b := ms[12+i*matSize:]
		x := &material{tex: int(int16(h(b, 0x10))), wrapU: h(b, 0x18), wrapV: h(b, 0x1a), uv: int(b[0x5b]), su: f(b, 0x5c), sv: f(b, 0x60), rot: f(b, 0x64), tu: f(b, 0x68), tv: f(b, 0x6c)}
		if x.tex >= len(m.Tex) {
			x.tex = -1
		}
		if x.su == 0 && x.sv == 0 {
			x.su, x.sv = 1, 1
		}
		x.part = &Part{Tex: x.tex, MirrorU: x.wrapU == 0x8370, MirrorV: x.wrapV == 0x8370, ClampU: x.wrapU == 0x812f || x.wrapU == 0x2900, ClampV: x.wrapV == 0x812f || x.wrapV == 0x2900,
			Cut: b[0x130] != 0, Glass: b[0x138] != 0, Both: b[4] == 0 || b[4] == 3}
		mats[i] = x
	}
	// corners and faces
	va, idx := d[at["vatr"]:], d[at["idx"]:at["img"]]
	buf := make([][]byte, attrs)
	for i := range buf {
		buf[i] = va[u(va, 16+8*i):][:u(va, 12+8*i)]
	}
	size := map[int]int{0x1400: 1, 0x1401: 1, 0x1402: 2, 0x1403: 2, 0x1404: 4, 0x1405: 4, 0x1406: 4}
	num := func(b []byte, typ, i int) float64 {
		switch typ {
		case 0x1400:
			return float64(int8(b[i]))
		case 0x1401:
			return float64(b[i])
		case 0x1402:
			return float64(int16(le.Uint16(b[2*i:])))
		case 0x1403:
			return float64(le.Uint16(b[2*i:]))
		case 0x1404:
			return float64(int32(le.Uint32(b[4*i:])))
		case 0x1405:
			return float64(le.Uint32(b[4*i:]))
		}
		return float64(math.Float32frombits(le.Uint32(b[4*i:])))
	}
	sk := d[at["sklm"]:]
	mo, so := u(sk, 8), u(sk, 12)
	total := 0
	for i := 0; i < u(sk, mo+8); i++ {
		me := sk[mo+16+i*meshSize:]
		if int(me[2]) >= len(mats) {
			continue
		}
		mt := mats[me[2]]
		sh := sk[so+h(sk, so+16+2*h(me, 0)):]
		flags, dim := h(sh, 10), h(sh, dimAt)
		get := func(attr, v, n int) (o [4]float64) {
			e := sh[0x24+28*attr:]
			if h(e, 10) == 1 {
				for k := 0; k < n; k++ {
					o[k] = f(e, 12+4*k)
				}
				return
			}
			typ, scale := h(e, 8), f(e, 4)
			b := buf[attr][u(e, 0):]
			for k := 0; k < n; k++ {
				if (v*n+k+1)*size[typ] <= len(b) {
					o[k] = num(b, typ, v*n+k) * scale
				}
			}
			return
		}
		uvBit := func(k int) bool { // (which corners' parts the shape has: a bit each, in the order they are kept)
			return flags>>(iUV+k)&1 == 1
		}
		uv := iUV
		if mt.uv < 3 && uvBit(mt.uv) {
			uv = iUV + mt.uv
		}
		for k := 0; k < h(sh, 8); k++ {
			p := sh[h(sh, primAt+2*k):]
			if string(p[:4]) != "prms" {
				return nil, fmt.Errorf("faces are missing")
			}
			mode, nb, bones, r := h(p, 12), h(p, 14), p[u(p, 16):], p[u(p, 20):]
			typ, n, first := h(r, 16), h(r, 20), h(r, 22)*2
			if total += n; total > 3000000 {
				return nil, fmt.Errorf("the model is too large")
			}
			known := map[int]uint32{}
			out := &mt.part.Mesh
			corner := func(v int) uint32 {
				if x, ok := known[v]; ok {
					return x
				}
				a, b := get(0, v, 3), get(1, v, 3)
				P, N := geom.V3{a[0], a[1], a[2]}, geom.V3{b[0], b[1], b[2]}
				if mode != 2 && nb > 0 {
					j := 0
					if mode == 1 {
						j = int(get(iBone, v, max(1, dim))[0])
					}
					if j < nb {
						if b := h(bones, 2*j); b < len(world) {
							P, N = world[b].point(P, 1), world[b].point(N, 0)
						}
					}
				}
				if l := math.Sqrt(N[0]*N[0] + N[1]*N[1] + N[2]*N[2]); l > 1e-9 {
					N = geom.V3{N[0] / l, N[1] / l, N[2] / l}
				} else {
					N = geom.V3{0, 1, 0}
				}
				q := get(uv, v, 2)
				U, V := q[0]*mt.su, q[1]*mt.sv
				if mt.rot != 0 {
					c, s := math.Cos(mt.rot), math.Sin(mt.rot)
					U, V = U*c-V*s, U*s+V*c
				}
				x := out.Add(P, N, geom.V3{1, 0, 0}, [2]float64{U - mt.tu, 1 - (V - mt.tv)})
				known[v] = x
				return x
			}
			for j := 0; j+2 < n; j += 3 {
				a, b, c := int(num(idx[first:], typ, j)), int(num(idx[first:], typ, j+1)), int(num(idx[first:], typ, j+2))
				if a != b && b != c && a != c {
					out.Tri(corner(a), corner(b), corner(c))
				}
			}
		}
	}
	for _, t := range m.Tex {
		t.solid = true
	}
	for _, x := range mats {
		if x.tex >= 0 && (x.part.Cut || x.part.Glass) {
			m.Tex[x.tex].solid = false
		}
		if len(x.part.Mesh.I) > 0 {
			m.Parts = append(m.Parts, x.part)
		}
	}
	return m, nil
}

// Box is the model's bounds.
func (m *Model) Box() (lo, hi geom.V3) {
	lo, hi = geom.V3{math.Inf(1), math.Inf(1), math.Inf(1)}, geom.V3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range m.Parts {
		a, b := p.Mesh.Box()
		for k := range a {
			lo[k], hi[k] = min(lo[k], a[k]), max(hi[k], b[k])
		}
	}
	return
}
