package longshot

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
)

// Longshot's own code declares a studio terrain, makes its packs and reads their collision back; it must be the ground.
// STUDIO_JUDGE names a build of that code (docs/ARCHITECTURE.md), STUDIO_OUT the folder TestTerrainCompiles wrote to.
func TestLongshotReadsTheGroundBack(t *testing.T) {
	tool, out := os.Getenv("STUDIO_JUDGE"), os.Getenv("STUDIO_OUT")
	if tool == "" || out == "" {
		t.Skip("STUDIO_JUDGE and STUDIO_OUT are not set")
	}
	b, err := os.ReadFile(filepath.Join(out, "ground.terrain"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := terrain.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		name string
		near float64
	}{{"mesh", 0.003}, {"solids", 0.2}} {
		res := filepath.Join(t.TempDir(), "faces")
		said, err := exec.Command(tool, filepath.Join(out, "terrain-"+k.name), res).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %s", k.name, said)
		}
		b, _ := os.ReadFile(res)
		// the highest face over each point
		type tri [3][3]float64
		var tris []tri
		for ; len(b) >= 104; b = b[104:] {
			var q [4][3]float64
			for i := range q {
				for j := range q[i] {
					q[i][j] = math.Float64frombits(binary.LittleEndian.Uint64(b[8*(3*i+j):]))
				}
			}
			tris = append(tris, tri{q[0], q[1], q[2]}, tri{q[0], q[2], q[3]})
		}
		grid := map[[2]int][]tri{}
		for _, q := range tris {
			x0, x1 := math.Min(q[0][0], math.Min(q[1][0], q[2][0])), math.Max(q[0][0], math.Max(q[1][0], q[2][0]))
			z0, z1 := math.Min(q[0][2], math.Min(q[1][2], q[2][2])), math.Max(q[0][2], math.Max(q[1][2], q[2][2]))
			for i := int(math.Floor(x0)); i <= int(math.Floor(x1)); i++ {
				for j := int(math.Floor(z0)); j <= int(math.Floor(z1)); j++ {
					grid[[2]int{i, j}] = append(grid[[2]int{i, j}], q)
				}
			}
		}
		worst, holes, n := 0.0, 0, 0
		for x := -31.87; x < 32; x += 0.41 {
			for z := -31.83; z < 32; z += 0.43 {
				n++
				h, _ := f.Height(x, z)
				top := math.Inf(-1)
				for _, q := range grid[[2]int{int(math.Floor(x)), int(math.Floor(z))}] {
					a, b, c := q[0], q[1], q[2]
					w := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
					if math.Abs(w) < 1e-9 {
						continue
					}
					u := ((b[2]-c[2])*(x-c[0]) + (c[0]-b[0])*(z-c[2])) / w
					v := ((c[2]-a[2])*(x-c[0]) + (a[0]-c[0])*(z-c[2])) / w
					if u > -1e-6 && v > -1e-6 && u+v < 1+1e-6 {
						top = math.Max(top, a[1]*u+b[1]*v+c[1]*(1-u-v))
					}
				}
				if math.IsInf(top, 0) {
					holes++
				} else {
					worst = math.Max(worst, math.Abs(top-300-h))
				}
			}
		}
		t.Logf("%s: %s  %d points: %d holes, at most %.4f m from the ground drawn", k.name, said, n, holes, worst)
		if holes > 0 || worst > k.near {
			t.Errorf("%s: the collision is not the ground", k.name)
		}
	}
	// the game's settings, written by Longshot's writer, read here
	c := filepath.Join(t.TempDir(), "config")
	if said, err := exec.Command(tool, "config", c).CombinedOutput(); err != nil {
		t.Fatalf("%s", said)
	}
	b, _ = os.ReadFile(c)
	if b, err = phive.Member(b, phive.ConfigFile); err != nil {
		t.Fatal(err)
	}
	v, err := phive.Table(b)
	if err != nil {
		t.Fatal(err)
	}
	s, err := phive.Preset(v, "Material_Soil")
	if want := (phive.Surface{Material: 3, Sub: 1, Tags: 0x200, Layers: 0xff, SubLayer: phive.Ground.SubLayer}); err != nil || s != want {
		t.Errorf("soil is %+v (%v), not %+v", s, err, want)
	}
	if _, err := phive.Preset(v, "Material_Cheese"); err == nil {
		t.Error("a surface that is none was found")
	}
}
