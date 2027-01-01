package n3ds

import (
	"image"
	"image/color"
	"math"
	"testing"

	"ootstudio/internal/geom"
)

func area(m *geom.Mesh) (a float64) {
	for i := 0; i+2 < len(m.I); i += 3 {
		x, y, z := m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P
		u, v := geom.V3{y[0] - x[0], y[1] - x[1], y[2] - x[2]}, geom.V3{z[0] - x[0], z[1] - x[1], z[2] - x[2]}
		p, q, r := u[1]*v[2]-u[2]*v[1], u[2]*v[0]-u[0]*v[2], u[0]*v[1]-u[1]*v[0]
		a += math.Sqrt(p*p+q*q+r*r) / 2
	}
	return
}

// A floor whose picture repeats 3.5 by 2.25 times, with the left half of the picture missing: each way of wrapping keeps
// every coordinate in the picture, every face the size it was and every point the colour it had.
func TestBuild(t *testing.T) {
	pic := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := 0; i < 32*32; i++ {
		pic.SetNRGBA(i%32, i/32, color.NRGBA{uint8(i % 32 * 8), uint8(i / 32 * 8), 0, 255})
	}
	for _, c := range []struct{ mirror, cut, both bool }{{}, {mirror: true}, {cut: true}, {mirror: true, cut: true, both: true}} {
		p := &Part{Tex: 0, MirrorU: c.mirror, MirrorV: c.mirror, Cut: c.cut, Both: c.both}
		up := geom.V3{0, 1, 0}
		for _, q := range [4][2]float64{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			p.Mesh.Add(geom.V3{q[0] * 100, 0, q[1] * 100}, up, geom.V3{1, 0, 0}, [2]float64{q[0]*3.5 - 1, q[1] * 2.25})
		}
		p.Mesh.Tri(0, 2, 1)
		p.Mesh.Tri(0, 3, 2)
		im := pic
		if c.cut {
			im = image.NewNRGBA(pic.Rect)
			copy(im.Pix, pic.Pix)
			for i := 0; i < 32*32; i++ {
				if i%32 < 16 {
					im.Pix[4*i+3] = 0
				}
			}
		}
		data := make([]byte, 32*32*4)
		m := &Model{Name: "x", Tex: []*Tex{{Name: "x", W: 32, H: 32, format: 0x14016752, data: data}}, Parts: []*Part{p}}
		if c.cut {
			// (the holes are the old picture's own: written the way the games keep them)
			for i := 0; i < 32*32; i++ {
				x := i / 64 % 4 * 8
				for b := 0; b < 3; b++ {
					x |= i >> (2 * b) & 1 << b
				}
				if x >= 16 {
					data[i*4] = 255
				}
			}
			if got, err := m.Tex[0].Image(); err != nil || got.NRGBAAt(3, 3).A != 0 || got.NRGBAAt(28, 3).A != 255 {
				t.Fatalf("the picture: %v", err)
			}
		}
		l, err := m.Build([]*Skin{{Base: im}}, Options{Scale: 0.1})
		if err != nil || len(l) != 1 {
			t.Fatal(err, len(l))
		}
		s := l[0]
		want := 100.0
		if c.cut {
			want = 100 * 1.5 / 3.5 // (from -1 to 2.5: half of three repeats, and then a half that is a hole)
		}
		if c.both {
			want *= 2
		}
		if got := area(s.Mesh); math.Abs(got-want) > 0.5 {
			t.Errorf("%+v: %.2f square metres, not %.2f", c, got, want)
		}
		W, H := s.Base.Rect.Dx(), s.Base.Rect.Dy()
		for i := 0; i+2 < len(s.Mesh.I); i += 3 {
			var at geom.V3
			var uv [2]float64
			for k := 0; k < 3; k++ {
				v := s.Mesh.V[s.Mesh.I[i+k]]
				for q := range uv {
					if v.UV[q] < -1e-6 || v.UV[q] > 1+1e-6 {
						t.Fatalf("%+v: %v", c, v.UV)
					}
					uv[q] += v.UV[q] / 3
				}
				at[0], at[2] = at[0]+v.P[0]/3, at[2]+v.P[2]/3
			}
			fold := func(x float64) float64 {
				f := math.Floor(x)
				if x -= f; c.mirror && int(f)&1 != 0 {
					return 1 - x
				}
				return x
			}
			g := s.Base.NRGBAAt(min(W-1, int(uv[0]*float64(W))), min(H-1, int(uv[1]*float64(H))))
			wu, wv := fold(at[0]/10*3.5-1), fold(at[2]/10*2.25)
			if math.Abs(float64(g.R)/256-wu) > 0.07 || math.Abs(float64(g.G)/256-wv) > 0.07 {
				t.Fatalf("%+v: at %v the colour is of %.2f %.2f, not %.2f %.2f", c, at, float64(g.R)/256, float64(g.G)/256, wu, wv)
			}
		}
	}
}
