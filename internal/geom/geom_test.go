package geom

import (
	"math"
	"testing"
)

func TestShapesAreClosedAndFaceOut(t *testing.T) {
	for _, k := range []string{"box", "plane", "wedge", "stairs", "cylinder", "cone", "sphere"} {
		s := V3{4, 2, 6}
		m, err := Shape(k, s, 1)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := m.Box()
		if math.Abs(lo[1]) > 1e-9 || math.Abs(hi[1]-2) > 1e-6 || hi[0] > 2+1e-6 || hi[2] > 3+1e-6 {
			t.Errorf("%s: bounds %v %v", k, lo, hi)
		}
		vol := 0.0 // (the signed volume is positive only when faces wind outwards)
		for i := 0; i < len(m.I); i += 3 {
			a, b, c := m.V[m.I[i]], m.V[m.I[i+1]], m.V[m.I[i+2]]
			x := cross(b.P, c.P)
			vol += (a.P[0]*x[0] + a.P[1]*x[1] + a.P[2]*x[2]) / 6
			f := cross(sub(b.P, a.P), sub(c.P, a.P))
			if length(f) > 1e-9 && f[0]*a.N[0]+f[1]*a.N[1]+f[2]*a.N[2] < 0 {
				t.Fatalf("%s: a face looks the other way from its normal", k)
			}
		}
		want := map[string]float64{"box": 48, "plane": 48, "wedge": 24, "cylinder": math.Pi * 12 * 0.98, "cone": math.Pi * 4 * 0.98, "sphere": math.Pi * 8 * 0.97}[k]
		if want > 0 && math.Abs(vol-want)/want > 0.04 {
			t.Errorf("%s: volume %v, want %v", k, vol, want)
		}
		for _, v := range m.V {
			if v.UV[0] < -1e-6 || v.UV[0] > 1+1e-6 || v.UV[1] < -1e-6 || v.UV[1] > 1+1e-6 {
				t.Fatalf("%s: uv %v", k, v.UV)
			}
		}
		r, err := Decode(m.Encode())
		if err != nil || len(r.V) != len(m.V) || len(r.I) != len(m.I) {
			t.Errorf("%s: does not read back: %v", k, err)
		}
	}
}

func TestWedgeSolidLiesUnderItsSlope(t *testing.T) {
	s := ShapeSolids("wedge", V3{4, 2, 6})[0]
	// (the slab's top centre is the slope's middle, its top edges the slope's ends)
	for _, c := range []struct{ z, y float64 }{{3, 0}, {0, 1}, {-3, 2}} {
		l := math.Hypot(2, 6)
		p := add(s.Center, Rotate(s.Rotation, V3{0, s.Size[1] / 2, c.z / 6 * l}))
		if math.Abs(p[1]-c.y) > 1e-6 || math.Abs(p[2]-c.z) > 1e-6 {
			t.Errorf("at %v: %v", c, p)
		}
	}
}

func TestAnglesComeBack(t *testing.T) {
	for _, d := range []V3{{10, 20, 30}, {-80, 170, 5}, {0, 90, 0}, {45, 0, 0}} {
		a, b := rot(d), rot(rot(d).angles())
		for i := range a {
			if length(sub(a[i], b[i])) > 1e-6 {
				t.Errorf("%v: %v", d, rot(d).angles())
			}
		}
	}
}

func TestFitKeepsARoomHollow(t *testing.T) {
	m := &Mesh{}
	m.box(V3{0, 0.1, 0}, V3{10, 0.2, 10}, 0)
	m.box(V3{-4.9, 2, 0}, V3{0.2, 4, 10}, 0)
	m.box(V3{4.9, 2, 0}, V3{0.2, 4, 10}, 0)
	b, _, err := Fit(m, 0.5, 64)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range b {
		in := true
		for k, p := range (V3{0, 2, 0}) {
			in = in && math.Abs(p-s.Center[k]) < s.Size[k]/2
		}
		if in {
			t.Errorf("the room's middle is solid: %+v", s)
		}
	}
}

func TestBoundsAreTheBox(t *testing.T) {
	lo, hi := Bounds(V3{2, 4, 6}).Box()
	if lo != (V3{-1, -2, -3}) || hi != (V3{1, 2, 3}) {
		t.Error(lo, hi)
	}
}
