package longshot

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
)

func TestSceneryIsLitAndSolid(t *testing.T) {
	dir := t.TempDir()
	p, sc, maps := zoneSample(t, dir)
	v := sc[0]
	for _, s := range sc {
		if s.ID == "valley" {
			v = s
		}
	}
	v.Objects = append(v.Objects, &core.Object{ID: "rock", Name: "Rock", Kind: core.KindActor, Actor: "Land_Rock", Layer: "dynamic", Position: core.Vec3{130, 0, -10}, Scale: core.Vec3{2, 2, 2}},
		&core.Object{ID: "fern", Name: "Fern", Kind: core.KindActor, Actor: "Land_Fern", Layer: "dynamic", Position: core.Vec3{1, 0, 1}, Scale: core.Vec3{1, 1, 1}})
	m, _ := geom.Shape("sphere", geom.V3{2, 2, 2}, 1)
	ask := nothing
	ask.scenery = func(n string) (*scenery, error) {
		if n == "Land_Fern" {
			return &scenery{Mats: []sceneryMat{{Name: "Mt_Leaf"}}}, nil
		}
		return &scenery{Mats: []sceneryMat{{Name: "Mt_Moss"}, {Name: "Mt_Rock", Baked: true}}, Solid: m}, nil
	}
	files, rep := compile(p, sc, dir, maps, "valley", false, ask)
	if !rep.OK {
		t.Fatalf("%+v", rep.Problems)
	}
	plain, _ := compile(p, sc, dir, maps, "valley", false, nothing)
	const solid = "romfs/Phive/StaticCompoundBody/Zn012345_Valley/Zn012345_Valley_Child.Nin_Ounce_NVN2.bphsc.zs"
	if len(files[solid]) <= len(plain[solid]) {
		t.Error("the rock is not solid")
	}
	if n := bytes.Count(files["data/content.json"], []byte(`"bakeable":true`)); n != 1 || !bytes.Contains(files["mod.toml"], []byte("content.place.bakeable")) {
		t.Errorf("%d bakeable", n)
	}
	g, err := phive.Table(files["romfs/Game/BakeSceneLayerConfig/Zn012345_Valley_Child.game__bake__SceneLayerConfig.bgyml"])
	if err != nil || len(g.(map[string]any)["Grid"].([]any)) != 64 {
		t.Errorf("the game is not told of the cells: %v %v", g, err)
	}
	// reach 300: 500 each way, 8 by 8 cells; x 130 is in the sixth, z -10 in the fourth
	n := 0
	for f := range files {
		if ok, _ := filepath.Match("romfs/Bake/Scene/Zn012345_Valley_Child_G_*.bkres.zs", f); ok {
			n++
		}
	}
	if n != 64 {
		t.Errorf("%d cells", n)
	}
	b := files["romfs/Bake/Scene/Zn012345_Valley_Child_G_5_3.bkres.zs"]
	if !bytes.Contains(b, []byte("Mt_Rock")) || bytes.Contains(b, []byte("Mt_Moss")) || !bytes.Contains(b, []byte("Land_Rock")) {
		t.Error("the rock is not in its cell")
	}
	if d := os.Getenv("STUDIO_OUT"); d != "" {
		for f, b := range files {
			if bytes.Contains([]byte(f), []byte("Bake")) {
				w := filepath.Join(d, "scenery", f)
				_ = os.MkdirAll(filepath.Dir(w), 0o755)
				_ = os.WriteFile(w, b, 0o644)
			}
		}
	}
}

func TestBigTable(t *testing.T) {
	v := map[string]any{"A": []any{1, 2.5, true, "x"}, "B": map[string]any{"C": -1}}
	a, _ := phive.WriteTable(v)
	b, err := phive.WriteTableBig(v)
	if err != nil || len(a) != len(b) || string(b[:4]) != "BY\x00\x07" {
		t.Fatal(err)
	}
}
