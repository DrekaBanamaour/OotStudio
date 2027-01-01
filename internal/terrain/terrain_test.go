package terrain

import (
	"encoding/binary"
	"image"
	"math"
	"testing"

	"ootstudio/internal/geom"
)

func hilly(t *testing.T) *Field {
	f, err := New(64, 48, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []Form{{Kind: "hills", Height: 6, Radius: 20, Roughness: 0.5, Seed: 3}, {Kind: "mountain", At: [2]float64{15, 0}, Radius: 14, Height: 12, Roughness: 0.6, Seed: 4},
		{Kind: "river", Points: [][2]float64{{-30, -20}, {-10, 0}, {-15, 22}}, Radius: 3, Height: 1.5}, {Kind: "cliff", Points: [][2]float64{{-32, 15}, {32, 18}}, Radius: 2, Height: 4}} {
		if err := f.Shape(s); err != nil {
			t.Fatal(s.Kind, err)
		}
	}
	m := Open()
	m.MinSlope = 30
	if err := f.Fill(1, 1, m); err != nil {
		t.Fatal(err)
	}
	return f
}

func sums(t *testing.T, f *Field) {
	n := f.PW() * f.PD()
	for k := 0; k < n; k++ {
		s := 0
		for l := 0; l < f.Layers; l++ {
			s += int(f.P[l*n+k])
		}
		if s != 255 {
			t.Fatalf("paint at %d adds up to %d", k, s)
		}
	}
}

func TestEveryFormAndBrush(t *testing.T) {
	line := [][2]float64{{-20, -20}, {0, 5}, {20, 20}}
	for _, k := range []string{"hills", "mountain", "plateau", "crater", "valley", "ridge", "river", "lake", "cliff", "erode"} {
		f := hilly(t)
		b := f.Clone()
		if err := f.Shape(Form{Kind: k, Points: line, Radius: 8, Height: 5, Roughness: 0.5, Seed: 9}); err != nil {
			t.Fatal(k, err)
		}
		moved := 0
		for i := range f.H {
			if math.IsNaN(float64(f.H[i])) {
				t.Fatal(k, "made a height that is none")
			}
			if math.Abs(float64(f.H[i]-b.H[i])) > 0.01 {
				moved++
			}
		}
		if moved < 100 {
			t.Errorf("%s moved %d points", k, moved)
		}
	}
	for _, k := range []string{"raise", "lower", "smooth", "flatten", "set", "noise", "terrace"} {
		f := hilly(t)
		b := f.Clone()
		if err := f.Sculpt(Stroke{Tool: k, Points: line, Radius: 6, Strength: 0.7, Height: 2}); err != nil {
			t.Fatal(k, err)
		}
		in, out := 0, 0
		for j := 0; j <= f.D; j++ {
			for i := 0; i <= f.W; i++ {
				q := j*(f.W+1) + i
				if f.H[q] == b.H[q] {
					continue
				}
				near := false
				for _, p := range line {
					near = near || math.Hypot(f.X(i)-p[0], f.Z(j)-p[1]) < 6
				}
				if near {
					in++
				} else {
					out++
				}
			}
		}
		if in < 60 || out > 0 {
			t.Errorf("%s: %d points in the brush, %d outside it", k, in, out)
		}
	}
	if hilly(t).Sculpt(Stroke{Tool: "raze", Points: line, Radius: 3}) == nil {
		t.Error("a brush that is none was used")
	}
}

func TestPaintAlwaysAddsUp(t *testing.T) {
	f := hilly(t)
	sums(t, f)
	for i := 0; i < 40; i++ {
		x := float64(i%20) - 10
		if err := f.Paint(i%3, [][2]float64{{x, x / 2}, {x + 3, 1}}, 5, 0.13+float64(i%5)*0.2, 0.3, Open()); err != nil {
			t.Fatal(err)
		}
	}
	sums(t, f)
	if err := f.Paint(2, [][2]float64{{0, 0}}, 4, 1, 1, Open()); err != nil || f.Top(0, 0) != 2 {
		t.Error("a full dab did not cover", err)
	}
	if err := f.SetLayers(2, 1); err != nil || f.Layers != 2 {
		t.Fatal(err, f.Layers)
	}
	sums(t, f)
	if err := f.SetLayers(5, -1); err != nil {
		t.Fatal(err)
	}
	sums(t, f)
}

func TestFileAndGrid(t *testing.T) {
	f := hilly(t)
	b := f.Encode()
	g, err := Decode(b)
	if err != nil || string(g.Encode()) != string(b) {
		t.Fatal("not the same back", err)
	}
	if _, err := Decode(b[:len(b)-3]); err == nil {
		t.Error("a cut file was read")
	}
	r, err := f.Resample(128, 96, 0.5, false)
	if err != nil {
		t.Fatal(err)
	}
	sums(t, r)
	for _, p := range [][2]float64{{0, 0}, {10, 5}, {-20, -13}} {
		a, _ := f.Height(p[0], p[1])
		b, _ := r.Height(p[0], p[1])
		if math.Abs(a-b) > 0.05 {
			t.Errorf("at %v %.3f became %.3f", p, a, b)
		}
	}
}

// What is drawn, what is measured and what is stood on are one ground.
func TestSolidIsTheGround(t *testing.T) {
	f := hilly(t)
	const near = 0.1
	chunks := f.Chunks()
	for _, c := range chunks {
		m := f.Mesh(c, 256)
		for i := 0; i < len(m.I); i += 3 {
			a, b, d := m.V[m.I[i]], m.V[m.I[i+1]], m.V[m.I[i+2]]
			x, z := (a.P[0]+b.P[0]+d.P[0])/3+c.Mid[0], (a.P[2]+b.P[2]+d.P[2])/3+c.Mid[2]
			if a.N[1] < 0.05 && b.N[1] < 0.05 { // (an outer wall)
				continue
			}
			h, ok := f.Height(x, z)
			if y := (a.P[1]+b.P[1]+d.P[1])/3 + c.Mid[1]; !ok || math.Abs(h-y) > 1e-4 {
				t.Fatalf("drawn at %.4f, measured %.4f", y, h)
			}
			if u := cross(sub(b.P, a.P), sub(d.P, a.P)); u[1] <= 0 {
				t.Fatal("a triangle faces down")
			}
		}
		for _, v := range m.V {
			if v.UV[0] < 0 || v.UV[0] > 1 || v.UV[1] < 0 || v.UV[1] > 1 {
				t.Fatal("a corner off its texture")
			}
		}
	}
	area, n, worst, steep, walk, far := 0.0, 0, 0.0, 0.0, 0, 0
	for _, l := range f.Prisms(chunks, near) {
		for _, p := range l {
			n++
			// the hull's top at a point is the higher of the two ways to cut a four cornered one
			cuts := [][][3]int{{{0, 1, 2}}}
			if len(p.Top) == 4 {
				cuts = [][][3]int{{{0, 1, 2}, {0, 2, 3}}, {{0, 1, 3}, {1, 2, 3}}}
			}
			high := func(x, z float64) float64 {
				best := math.Inf(-1)
				for _, c := range cuts {
					for _, k := range c {
						a, b, e := p.Top[k[0]], p.Top[k[1]], p.Top[k[2]]
						w := (b[2]-e[2])*(a[0]-e[0]) + (e[0]-b[0])*(a[2]-e[2])
						u := ((b[2]-e[2])*(x-e[0]) + (e[0]-b[0])*(z-e[2])) / w
						v := ((e[2]-a[2])*(x-e[0]) + (a[0]-e[0])*(z-e[2])) / w
						if u > -1e-9 && v > -1e-9 && u+v < 1+1e-9 {
							best = math.Max(best, a[1]*u+b[1]*v+e[1]*(1-u-v))
						}
					}
				}
				return best
			}
			for _, k := range cuts[0] {
				u := cross(sub(p.Top[k[1]], p.Top[k[0]]), sub(p.Top[k[2]], p.Top[k[0]]))
				if u[1] <= 0 {
					t.Fatal("a solid's top faces down, or its outline is not convex")
				}
				area += u[1] / 2
				for a := 0.05; a <= 1; a += 0.1 {
					for b := 0.05; a+b <= 1; b += 0.1 {
						var q geom.V3
						for e := range q {
							q[e] = p.Top[k[0]][e] + (p.Top[k[1]][e]-p.Top[k[0]][e])*a + (p.Top[k[2]][e]-p.Top[k[0]][e])*b
						}
						h, _ := f.Height(q[0], q[2])
						off := math.Abs(high(q[0], q[2]) - h)
						if s := f.Slope(q[0], q[2]); s < 40 {
							worst = math.Max(worst, off)
							walk++
							if off > near*1.5 {
								far++
							}
						} else {
							steep = math.Max(steep, off*math.Cos(s*math.Pi/180))
						}
					}
				}
			}
		}
	}
	// (between grid points the drawn cell's own fold can add a little)
	// (the few further off are the foot of a cliff, within the cell that folds up to it)
	if worst > 0.4 || float64(far) > 0.004*float64(walk) || steep > near*2 {
		t.Errorf("a solid's top is %.3f m from ground Link walks on, %.3f m from a cliff's face", worst, steep)
	}
	if math.Abs(area-64*48) > 1e-6 {
		t.Errorf("the solids cover %.3f of %d square metres", area, 64*48)
	}
	t.Logf("%d solids for %d cells, at most %.3f m off where Link walks (%.2f%% over %.2f m), %.3f m on cliffs", n, 64*48, worst, 100*float64(far)/float64(walk), near*1.5, steep)
}

func sub(a, b geom.V3) geom.V3 { return geom.V3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func cross(a, b geom.V3) geom.V3 {
	return geom.V3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// Two chunks' textures meet: the gutter of one is the inside of the next.
func TestBakeMeets(t *testing.T) {
	f := hilly(t)
	flat := func(r, g, b uint8) *image.NRGBA {
		m := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for i := 0; i < len(m.Pix); i += 4 {
			k := uint8((i / 4 % 64) ^ (i / 256))
			m.Pix[i], m.Pix[i+1], m.Pix[i+2], m.Pix[i+3] = r+k%16, g+k%16, b, 255
		}
		return m
	}
	s := []Surface{{Base: flat(90, 120, 40), Tile: 4, Roughness: 0.9}, {Base: flat(120, 120, 120), Tile: 6, Roughness: 0.6}, {Base: flat(200, 180, 90), Tile: 3, Roughness: 1}}
	c := f.Chunks()
	const n = 256
	a, _ := Picture(f.Bake(c[0], s, n).Base)
	b, _ := Picture(f.Bake(c[1], s, n).Base)
	worst := 0
	for y := Gutter; y < n-Gutter; y++ {
		for k := 0; k < Gutter; k++ { // a's right gutter is b's first columns
			for e := 0; e < 3; e++ {
				d := int(a.Pix[y*a.Stride+(n-Gutter+k)*4+e]) - int(b.Pix[y*b.Stride+(Gutter+k)*4+e])
				worst = max(worst, max(d, -d))
			}
		}
	}
	if worst > 2 {
		t.Errorf("the seam is off by %d", worst)
	}
}

// TestTurf plants grass and reads the file back as the game lays it out.
func TestTurf(t *testing.T) {
	f, _ := New(64, 64, 1, 2)
	for j := 0; j < f.PD(); j++ { // (the right half is of the second layer, which grows none)
		for i := f.PW() / 2; i < f.PW(); i++ {
			f.P[j*f.PW()+i], f.P[f.PW()*f.PD()+j*f.PW()+i] = 0, 255
		}
	}
	b, n := f.Turf([3]float64{100, 40, -300}, []Grass{{Kind: 6, On: true, Length: 0.3, Dense: 1}, {}})
	u := func(o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }
	cells := u(4)
	if u(0) != 4 || n < 6000 || n > 9000 || len(b) != 32+4*cells+4*(cells+1)+12*n || u(32+4*cells) != 0 || u(32+8*cells) != n {
		t.Fatalf("%d cells, %d patches, %d bytes", cells, n, len(b))
	}
	last := 0
	for c := 0; c < cells; c++ {
		k, a, z := u(32+4*c), u(32+4*cells+4*c), u(32+4*cells+4*c+4)
		if k < last || z-a > 256 || z <= a {
			t.Fatalf("cell %d: %x after %x, %d to %d", c, k, last, a, z)
		}
		last = k
		for i := a; i < z; i++ {
			q := b[32+4*cells+4*(cells+1)+12*i:]
			x := (float64(k&255) - 127 + float64(q[0])/256) * 8
			y := (float64(k>>8&255) - 127 + float64(q[1])/256) * 8
			if x < 67.9 || x > 100.6 || y < 39.9 || y > 40.1 || q[5] != 6 {
				t.Fatalf("a patch at %g, %g of kind %d", x, y, q[5])
			}
		}
	}
}
