package longshot

import (
	"bytes"
	"os"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
)

// A zone's ground as the game's own, with water to swim in. TERA_FILES: the folder of the player's own TerrainArc files.
func TestGameGround(t *testing.T) {
	like, err := os.ReadFile(os.Getenv("TERA_FILES") + "/DeathMountainTrail_01.tscb")
	if err != nil {
		t.Skip("no files of the game's")
	}
	dir := t.TempDir()
	p, sc, maps := zoneSample(t, dir)
	var v *core.Scene
	for _, s := range sc {
		if s.ID == "valley" {
			v = s
		}
	}
	var land *core.Object
	for _, o := range v.Objects {
		if o.Terrain != nil {
			land = o
		}
	}
	if land == nil {
		f, _ := terrain.New(64, 64, 1, 2)
		if err := os.MkdirAll(dir+"/terrain", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/terrain/a.terrain", f.Encode(), 0o644); err != nil {
			t.Fatal(err)
		}
		land = &core.Object{ID: "land", Name: "Land", Kind: core.KindTerrain, Scale: core.Vec3{1, 1, 1}, Terrain: &core.Terrain{File: "terrain/a.terrain", Cells: [2]int{64, 64}, Cell: 1, Detail: 512, Solid: "mesh"}}
		v.Objects = append(v.Objects, land)
	}
	land.Position[1] = 150
	land.Terrain.Layers = []core.TerrainLayer{{Name: "Grass", Texture: "CmnTex_Map_HrlFieldGrassA", Tile: 5, Physics: "Grass"}, {Name: "Sand", Texture: "Land_GerudoValley_Landscape_SandTiling_A_01", Tile: 5, Physics: "Sand"}}
	v.Objects = append(v.Objects, &core.Object{ID: "lake", Name: "Lake", Kind: core.KindActor, Actor: "Obj_WaterPlane_Field_A_01", Layer: "dynamic", Position: core.Vec3{3, 152, 4}, Scale: core.Vec3{2, 1, 3}})
	ask := nothing
	ask.raw = func(string) ([]byte, error) { return like, nil }
	files, rep := compile(p, sc, dir, maps, "valley", false, ask)
	if !rep.OK {
		t.Fatalf("%+v", rep.Problems)
	}
	if files["romfs/TerrainArc/Zn012345_Valley.tscb"] == nil || files["romfs/TerrainArc/Zn012345_Valley/1000000000.hght"] == nil || files["romfs/TerrainArc/Zn012345_Valley/1000000000.mate"] == nil {
		t.Fatalf("no ground: %+v", rep.Problems)
	}
	g, err := phive.Table(files["romfs/Banc/GameBancParam/Zn012345_Valley_Child.game__banc__GameBancParam.bgyml"])
	if err != nil || g.(map[string]any)["TerrainSceneName"] != "Zn012345_Valley" {
		t.Errorf("the map does not name it: %v %v", g, err)
	}
	if !bytes.Contains(files["data/content.json"], []byte("3600000C0B.child.bake_gi.extm")) {
		t.Error("its light is not lent")
	}
	dry := v.Objects[:len(v.Objects)-1]
	with := len(files["romfs/Phive/StaticCompoundBody/Zn012345_Valley/Zn012345_Valley_Child.Nin_Ounce_NVN2.bphsc.zs"])
	v.Objects = dry
	files, _ = compile(p, sc, dir, maps, "valley", false, ask)
	if n := len(files["romfs/Phive/StaticCompoundBody/Zn012345_Valley/Zn012345_Valley_Child.Nin_Ounce_NVN2.bphsc.zs"]); n >= with {
		t.Error("nothing to swim in")
	}
}
