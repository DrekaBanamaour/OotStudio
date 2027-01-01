package longshot

import (
	"encoding/json"
	"errors"
	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ootstudio/internal/core"
)

func sample() (*core.Project, []*core.Scene, map[string]core.MapInfo) {
	p := &core.Project{ID: "oot-studio/demo", Name: "Demo", Version: "0.1.0", Materials: core.DefaultMaterials()}
	one := core.Vec3{1, 1, 1}
	s := &core.Scene{ID: "attic", Name: "Attic", Map: "Field_Child", Enabled: true, Spawn: core.Spawn{Set: true, Position: core.Vec3{0, 200, 0}},
		Overrides: map[string]*core.Override{
			"0x00000000000000ab": {Actor: "Obj_Pot", Layer: "dynamic", Position: &core.Vec3{1, 2, 3}, Rotation: &core.Vec3{0, 90, 0}, Params: map[string]any{"Drop__DropActor": "Obj_Rupee_Blue"}},
			"0x00000000000000ac": {Actor: "Obj_Rock", Layer: "static", Removed: true}}}
	for i, k := range core.ShapeNames {
		s.Objects = append(s.Objects, &core.Object{ID: "s" + k, Name: k, Kind: "shape", Shape: k, Size: core.Vec3{4, 2, 6}, Scale: one, Position: core.Vec3{float64(i) * 8, 200, 0},
			Rotation: core.Vec3{0, 30, 0}, Material: p.Materials[i].ID, Collision: "auto", Physics: "Stone"})
	}
	s.Objects = append(s.Objects,
		&core.Object{ID: "a1", Name: "Octorok", Kind: "actor", Actor: "Enemy_Octorok", Layer: "dynamic", Scale: one, Position: core.Vec3{3, 200, 3}},
		&core.Object{ID: "c1", Name: "Wall", Kind: "collision", Size: core.Vec3{4, 3, 0.2}, Scale: one, Position: core.Vec3{0, 200, 9}, Physics: "Wood"},
		&core.Object{ID: "w1", Name: "Way out", Kind: "warp", Size: core.Vec3{2, 2, 2}, Scale: one, Position: core.Vec3{0, 200, -9}, Warp: &core.Warp{Scene: "cellar"}})
	t := &core.Scene{ID: "cellar", Name: "Cellar", Map: "Field_Child", Enabled: true, Spawn: core.Spawn{Set: true, Position: core.Vec3{0, 300, 0}}}
	maps := map[string]core.MapInfo{"Field_Child": {Name: "Field_Child", Folder: "Field", Files: []string{"Banc/Field/Field_Child_Dynamic.bcett.byml.zs", "Banc/Field/Field_Child_Static.bcett.byml.zs"}}}
	return p, []*core.Scene{s, t}, maps
}

func TestCompile(t *testing.T) {
	p, sc, maps := sample()
	for _, release := range []bool{false, true} {
		files, rep := compile(p, sc, t.TempDir(), maps, "attic", release, nothing)
		if !rep.OK {
			t.Fatalf("%+v", rep.Problems)
		}
		if release != (files["src/live.ts"] == nil) {
			t.Error("the live link is in a playtest build alone")
		}
		if !strings.Contains(string(files["patches/placements-0-0.json"]), `"path": "Translate", "value": [1.0, 2.0, 3.0]`) {
			t.Error("a moved placement is written in floats", string(files["patches/placements-0-0.json"]))
		}
		out := os.Getenv("STUDIO_OUT")
		if out == "" {
			out = t.TempDir()
		}
		dir := filepath.Join(out, map[bool]string{false: "play", true: "release"}[release])
		if ch, err := writeMod(dir, files); err != nil || !ch && os.Getenv("STUDIO_OUT") == "" {
			t.Fatal(ch, err)
		}
		if ch, err := writeMod(dir, files); err != nil || ch {
			t.Error("the same build again changes nothing", ch, err)
		}
		t.Logf("%+v", *rep)
	}
}

func TestWriteModLeavesOthersFoldersAlone(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "mine.txt"), []byte("x"), 0o644)
	if _, err := writeMod(d, map[string][]byte{"mod.toml": []byte("x")}); err == nil {
		t.Error("written over a folder that is not a build's")
	}
}

// nothing is a game that is not there: no textures, and every surface plain ground with its name's length for a sub material.
var nothing = look{texture: func(n string) (string, error) { return "", errors.New("no " + n) },
	surface: func(n string) (phive.Surface, error) { g := phive.Ground; g.Sub = uint32(len(n)); return g, nil }, way: firstWay,
	table: func(n string) (string, error) { return "RSDB/" + n + ".Product.111.rstbl.byml.zs", nil },
	like: func(m string) (map[string]any, error) {
		return map[string]any{"EnvSetName": "Field", "WorldMgrName": "Work/WorldMgr/WorldParam/Field.game__wm__WorldParam.gyml", "RenderingMode": 1713552710.0, "SceneBakeType": 4224291234.0, "SoundSceneryName": "野原", "IsPlayerCameraWideMode": true, "TerrainSceneName": "Field_02", "BakeUSD": "x"}, nil
	}}

// A sculpted, painted terrain becomes models, textures and solids within the engine's limits.
func TestTerrainCompiles(t *testing.T) {
	dir := t.TempDir()
	f, err := terrain.New(64, 64, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Shape(terrain.Form{Kind: "hills", Height: 6, Radius: 25, Roughness: 0.4, Seed: 2})
	_ = f.Paint(1, [][2]float64{{0, 0}, {10, 10}}, 12, 1, 0.2, terrain.Open())
	b := f.Encode()
	if err := os.MkdirAll(filepath.Join(dir, "terrain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "terrain", "a.terrain"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("STUDIO_OUT"); out != "" {
		_ = os.WriteFile(filepath.Join(out, "ground.terrain"), b, 0o644)
	}
	p := &core.Project{ID: "studio/ground", Name: "Ground", Version: "1.0.0", Materials: core.DefaultMaterials()}
	for _, solid := range []string{"mesh", "solids", "boxes", "none"} {
		o := &core.Object{ID: "o1", Name: "Ground", Kind: core.KindTerrain, Position: core.Vec3{0, 300, 0}, Scale: core.Vec3{1, 1, 1},
			Terrain: &core.Terrain{File: "terrain/a.terrain", Cells: [2]int{64, 64}, Cell: 1, Detail: 512, Solid: solid,
				Layers: []core.TerrainLayer{{Name: "Grass", Material: "grass", Tile: 4, Physics: "Grass"}, {Name: "Dirt", Material: "dirt", Tile: 4, Physics: "Soil"}}}}
		s := &core.Scene{ID: "s", Name: "S", Map: "KokiriForest_Child", Enabled: true, Objects: []*core.Object{o}}
		maps := map[string]core.MapInfo{"KokiriForest_Child": {Name: "KokiriForest_Child", Files: []string{"Banc/KokiriForest/KokiriForest_Child_Dynamic.bcett.byml.zs"}}}
		files, rep := compile(p, []*core.Scene{s}, dir, maps, "s", true, nothing)
		if !rep.OK {
			t.Fatal(solid, rep.Problems)
		}
		if out := os.Getenv("STUDIO_OUT"); out != "" {
			if _, err := writeMod(filepath.Join(out, "terrain-"+solid), files); err != nil {
				t.Fatal(err)
			}
		}
		var d struct {
			Props  []prop           `json:"props"`
			Solids []map[string]any `json:"solids"`
			Places []place          `json:"places"`
		}
		if err := json.Unmarshal(files["data/content.json"], &d); err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %d props, %d solid actors, %d placements, %d colliders, %d files, %d KB of declarations", solid, len(d.Props), len(d.Solids), len(d.Places), rep.Colliders, len(files), len(files["data/content.json"])>>10)
		n := 0
		for _, a := range d.Solids {
			j, _ := json.Marshal(a)
			if len(j) > 65536 {
				t.Errorf("a declaration of %d bytes", len(j))
			}
			n += strings.Count(string(j), "OffsetTranslation")
			if regexp.MustCompile(`"[XYZ]":-?\d+[,}]`).Match(j) {
				t.Error("a whole number, which the game would read as an integer")
			}
		}
		if solid == "solids" && (n != rep.Colliders || n == 0) {
			t.Errorf("%d solids declared of %d", n, rep.Colliders)
		}
	}
}
