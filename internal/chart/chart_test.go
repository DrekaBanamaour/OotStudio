package chart

import (
	"image/png"
	"math"
	"os"
	"testing"
)

// valley is a made-up area: a bowl between hills with a pond, a path, a hut, trees and a passage out to the north.
func valley() *Area {
	height := func(x, z float64) (float64, bool) {
		if math.Abs(x) > 60 || math.Abs(z) > 60 {
			return 0, false
		}
		r := math.Hypot(x/1.25, z)
		h := math.Max(0, (r-32-3*math.Sin(math.Atan2(z, x)*5))*1.6)
		if math.Abs(x+6*math.Sin(z/9)) < 4 && z < 0 { // the way out
			h = math.Min(h, 0.3)
		}
		if d := math.Hypot(x-14, (z-8)*1.4); d < 13 { // a pond
			h -= 2.2 * smooth(13, 8, d)
		}
		if d := math.Hypot(x+20, z-12); d < 8 { // a knoll with a sheer side
			h += 3
		}
		return h, true
	}
	a := &Area{Grounds: []Ground{{Low: P{-60, -60}, High: P{60, 60}, Height: height, Path: func(x, z float64) float64 {
		return 1 - smooth(1.2, 2.2, math.Abs(x+6*math.Sin(z/9)))*smooth(-60, -59, -z)
	}}}, Waters: []Water{{Middle: P{14, 8}, Size: P{30, 24}, Level: -0.4}}, Seeds: []P{{0, 0}},
		Trees: []Tree{{P{-22, -10}, 4}, {P{-10, 22}, 5}, {P{20, -16}, 3}, {P{25, -12}, 2.4}, {P{30, 14}, 4}, {P{-32, 2}, 2}}}
	box := func(x, z, w, d, h float64) (s Solid) {
		c := [4][3]float64{{x - w, h, z - d}, {x + w, h, z - d}, {x + w, h, z + d}, {x - w, h, z + d}}
		s.Triangles = [][3][3]float64{{c[0], c[1], c[2]}, {c[0], c[2], c[3]}}
		return
	}
	a.Solids = []Solid{box(-4, 12, 4, 3, 4), box(5, -8, 1, 1, 2)}
	return a
}

func TestExtentAndDraw(t *testing.T) {
	a := valley()
	x, z, d, ok := a.Extent(16.0/9, 0.06)
	if !ok || math.Abs(x) > 6 || d < 60 || d > 130 {
		t.Fatalf("%v %v %v %v", x, z, d, ok)
	}
	m := a.Draw(View{x, z, d, 1280, 720}, Parchment)
	at := func(wx, wz float64) [4]uint8 {
		p := d / 720
		i, j := int((wx-x)/p+640), int((wz-z)/p+360)
		return [4]uint8(m.Pix[4*(j*1280+i):][:4])
	}
	if c := at(-15, 0); c[3] != 255 || c[0] < 150 || c[2] > 140 {
		t.Errorf("land: %v", c)
	}
	if c := at(14, 8); c[3] != 255 || c[2] < c[0] {
		t.Errorf("water: %v", c)
	}
	if c := at(-22, -10); c[3] != 255 || c[1] < c[0] || c[2] > 80 {
		t.Errorf("a tree: %v", c)
	}
	if c := at(55, 40); c[3] != 0 {
		t.Errorf("the hills round it are not on the map: %v", c)
	}
	if out := os.Getenv("STUDIO_OUT"); out != "" {
		f, _ := os.Create(out + "/chart.png")
		_ = png.Encode(f, m)
		f.Close()
	}
	if _, _, _, ok := (&Area{}).Extent(1, 0); ok {
		t.Error("nothing has an extent")
	}
}

func TestDistance(t *testing.T) {
	const n = 64
	w := make([]float32, n*n)
	for k := range w {
		if math.Hypot(float64(k%n)-32, float64(k/n)-32) < 20 {
			w[k] = 1
		}
	}
	d := distance(w, n, n)
	for _, c := range [][3]float64{{32, 32, 19.5}, {32, 2, -10}, {60, 32, -8}} {
		if g := float64(d[int(c[1])*n+int(c[0])]); math.Abs(g-c[2]) > 1.2 {
			t.Errorf("%v: %v", c, g)
		}
	}
}
