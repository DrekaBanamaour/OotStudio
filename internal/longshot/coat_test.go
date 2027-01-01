package longshot

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
)

// A rock of the game's stands in a zone as an object of the studio's, at the same place, and not in a mod to share.
func TestSceneryInTheStudiosMaterials(t *testing.T) {
	dir := t.TempDir()
	p, sc, maps := zoneSample(t, dir)
	pic := func(n string) (string, error) {
		m := image.NewNRGBA(image.Rect(0, 0, 64, 64))
		for i := range m.Pix {
			m.Pix[i] = byte(90 + len(n) + i%7)
		}
		var b bytes.Buffer
		_ = png.Encode(&b, m)
		f := filepath.Join(dir, n+".png")
		return f, os.WriteFile(f, b.Bytes(), 0o644)
	}
	rock := &geom.Mesh{}
	const n = 12
	for y := 0; y <= n; y++ {
		for x := 0; x <= n; x++ {
			u, v := float64(x)/n, float64(y)/n
			a := u * math.Pi
			d := geom.V3{math.Cos(a) * math.Sin(v*math.Pi), math.Sin(a) * math.Sin(v*math.Pi), math.Cos(v * math.Pi)}
			rock.V = append(rock.V, geom.Vertex{P: geom.V3{2 * d[0], 2 * d[1], 2 * d[2]}, N: d, UV: [2]float64{u, v}})
		}
	}
	for y := uint32(0); y < n; y++ {
		for x := uint32(0); x < n; x++ {
			a := y*(n+1) + x
			rock.I = append(rock.I, a, a+1, a+n+1, a+1, a+n+2, a+n+1)
		}
	}
	two := sceneryMat{Name: "Mt_Rock_X", Baked: true, Colour: "Near_Alb", Normal: "Near_Nrm", Mesh: rock, Textures: []string{"Near_Alb", "FieldGrass_Alb", "Near_Nrm", "Rock_X_Nrm", "Near_RAH", "Rock_X_AO"}}
	ask := nothing
	ask.texture = pic
	ask.scenery = func(string) (*scenery, error) { return &scenery{Mats: []sceneryMat{two}, Solid: rock}, nil }
	o := &core.Object{ID: "rock", Name: "Rock", Kind: core.KindActor, Actor: "Land_Rock", Layer: "static", Position: core.Vec3{30, 0, -10}, Scale: core.Vec3{1.5, 1.5, 1.5}}
	for _, s := range sc {
		if s.ID == "valley" {
			s.Objects = append(s.Objects, o)
		}
	}
	files, rep := compile(p, sc, dir, maps, "valley", false, ask)
	if !rep.OK {
		t.Fatalf("%+v", rep.Problems)
	}
	if c := files["data/content.json"]; bytes.Contains(c, []byte("Land_Rock")) || bytes.Contains(c, []byte("bakeable")) {
		t.Error("the game's own is still there")
	}
	kept, _ := filepath.Glob(filepath.Join(dir, "build", "cache", "coats", "*-a.png"))
	if len(kept) != 1 {
		t.Errorf("%d pictures", len(kept))
	}
	if files, _ = compile(p, sc, dir, maps, "valley", true, ask); !bytes.Contains(files["data/content.json"], []byte("Land_Rock")) {
		t.Error("a mod to share has a copy of the game's model")
	}
}
