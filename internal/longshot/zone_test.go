package longshot

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
)

func TestPlaceHashIsLongshots(t *testing.T) {
	if h := placeHash("studio/ground", "Banc/A/A_Child_Dynamic.bcett.byml.zs", "S1"); h != 904449141125430429 {
		t.Fatal(h)
	}
}

// zoneSample is a project with a valley in a map of its own, and a room in another, a door each way.
func zoneSample(t *testing.T, dir string) (*core.Project, []*core.Scene, map[string]core.MapInfo) {
	p, sc, maps := sample()
	f, err := terrain.New(40, 40, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	b := f.Encode()
	if err := os.MkdirAll(filepath.Join(dir, "terrain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "terrain", "a.terrain"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	one := core.Vec3{1, 1, 1}
	layer := func(n, ph string) core.TerrainLayer {
		return core.TerrainLayer{Name: n, Material: p.Materials[0].ID, Tile: 4, Physics: ph}
	}
	valley := &core.Scene{ID: "valley", Name: "Valley", Map: "Zn012345_Valley_Child", Zone: &core.Zone{Like: "Field_Child", Reach: 300}, Enabled: true, Spawn: core.Spawn{Set: true, Position: core.Vec3{0, 0, 0}, Yaw: 90},
		Objects: []*core.Object{
			{ID: "g1", Name: "Ground", Kind: "terrain", Scale: one, Terrain: &core.Terrain{File: "terrain/a.terrain", Cells: [2]int{40, 40}, Cell: 1, Detail: 256, Solid: "mesh", Layers: []core.TerrainLayer{layer("Grass", "Grass"), layer("Rock", "Stone")}}},
			{ID: "a1", Name: "North gate", Kind: "arrival", Scale: one, Position: core.Vec3{5, 1, 5}, Rotation: core.Vec3{0, 180, 0}},
			{ID: "s1", Name: "Ramp", Kind: "shape", Shape: "wedge", Size: core.Vec3{4, 2, 6}, Scale: one, Position: core.Vec3{8, 0, 0}, Rotation: core.Vec3{0, 45, 0}, Material: p.Materials[1].ID, Collision: "auto", Physics: "Wood"},
			{ID: "c1", Name: "Wall", Kind: "collision", Size: core.Vec3{4, 3, 0.2}, Scale: one, Position: core.Vec3{0, 0, 9}, Physics: "Wood"},
			{ID: "e1", Name: "Octorok", Kind: "actor", Actor: "Enemy_Octorok", Layer: "static", Scale: one, Position: core.Vec3{3, 0, 3}},
			{ID: "w1", Name: "To the field", Kind: "warp", Size: one, Scale: one, Warp: &core.Warp{Map: "Field_Child", Arrival: "Bridge"}},
		}}
	empty := &core.Scene{ID: "void", Name: "Void", Map: "Zn012345_Void_Child", Zone: &core.Zone{Like: "Field_Child", Reach: 300}, Enabled: true, Spawn: core.Spawn{Set: true, Position: core.Vec3{0, 50, 0}}}
	sc[0].Objects = append(sc[0].Objects,
		&core.Object{ID: "w2", Name: "To the valley", Kind: "warp", Size: one, Scale: one, Warp: &core.Warp{Scene: "valley", Arrival: "a1"}},
		&core.Object{ID: "w3", Name: "To the valley's start", Kind: "warp", Size: one, Scale: one, Warp: &core.Warp{Scene: "valley"}})
	return p, append(sc, valley, empty), maps
}

func unframed(t *testing.T, b []byte) []byte {
	if len(b) < 12 || binary.LittleEndian.Uint32(b) != 0xFD2FB528 {
		t.Fatal("not a frame")
	}
	out, at := []byte{}, 9
	for {
		h := int(b[at]) | int(b[at+1])<<8 | int(b[at+2])<<16
		out, at = append(out, b[at+3:at+3+h>>3]...), at+3+h>>3
		if h&1 == 1 {
			return out
		}
	}
}

func TestZoneCompiles(t *testing.T) {
	dir := t.TempDir()
	p, sc, maps := zoneSample(t, dir)
	files, rep := compile(p, sc, dir, maps, "valley", false, nothing)
	if !rep.OK {
		t.Fatalf("%+v", rep.Problems)
	}
	for _, n := range []string{"Banc/GameBancParam/Zn012345_Valley_Child.game__banc__GameBancParam.bgyml", "Banc/Zn012345_Valley/Zn012345_Valley_Child_Dynamic.bcett.byml.zs",
		"Banc/Zn012345_Valley/Zn012345_Valley_Child_Static.bcett.byml.zs", "Phive/StaticCompoundBody/Zn012345_Valley/Zn012345_Valley_Child.Nin_Ounce_NVN2.bphsc.zs", "Phive/StaticCompoundBody/Zn012345_Void/Zn012345_Void_Child.Nin_Ounce_NVN2.bphsc.zs"} {
		if files["romfs/"+n] == nil {
			t.Errorf("no %s", n)
		}
	}
	d, err := phive.Table(files["romfs/Banc/GameBancParam/Zn012345_Valley_Child.game__banc__GameBancParam.bgyml"])
	if err != nil {
		t.Fatal(err)
	}
	param := d.(map[string]any)
	if param["RenderingMode"] != uint64(1713552710) || param["SceneBakeType"] != uint64(4224291234) || param["TerrainSceneName"] != nil || param["BakeUSD"] != nil || param["EnvSetName"] != "Field" {
		t.Errorf("%v", param)
	}
	d, err = phive.Table(unframed(t, files["romfs/Banc/Zn012345_Valley/Zn012345_Valley_Child_Dynamic.bcett.byml.zs"]))
	if err != nil || len(d.(map[string]any)["Actors"].([]any)) != 2 {
		t.Fatalf("%v %v", d, err)
	}
	// every solid belongs to a placement the mod makes in that file
	var data struct{ Places []place }
	if err := json.Unmarshal(files["data/content.json"], &data); err != nil {
		t.Fatal(err)
	}
	made := map[uint64]bool{}
	for _, l := range data.Places {
		if l.Map == "Zn012345_Valley" && l.Layer == "dynamic" {
			made[placeHash(p.ID, "Banc/Zn012345_Valley/Zn012345_Valley_Child_Dynamic.bcett.byml.zs", l.ID)] = true
		}
	}
	solid := unframed(t, files["romfs/Phive/StaticCompoundBody/Zn012345_Valley/Zn012345_Valley_Child.Nin_Ounce_NVN2.bphsc.zs"])
	le := binary.LittleEndian
	at, n := int(le.Uint32(solid[16:])), int(le.Uint32(solid[16+640:]))/32
	if n != 3 { // (the arrival, the ground, and together the ramp and the wall)
		t.Errorf("%d solids", n)
	}
	for i := 1; i < n; i++ {
		if h := le.Uint64(solid[at+32*i+8:]); !made[h] {
			t.Errorf("solid %d is of %x, which nothing places", i, h)
		}
	}
	var rt struct{ Scenes []rtScene }
	if err := json.Unmarshal(files["data/studio.json"], &rt); err != nil {
		t.Fatal(err)
	}
	gos := map[string]bool{}
	for _, s := range rt.Scenes {
		if s.ID == "valley" && (s.Go == "" || s.Low == nil || s.Age != nil || s.Warps[0].Go == "") {
			t.Errorf("%+v", s)
		}
		gos[s.Go] = true
		for _, w := range s.Warps {
			gos[w.Go] = true
		}
	}
	for g := range gos {
		if g != "" && files["patches/go-"+g+".json"] == nil {
			t.Errorf("no event %s", g)
		}
	}
	if len(gos) != 5 { // ("", the two zones, the gate, the bridge)
		t.Errorf("%v", gos)
	}
	if out := os.Getenv("STUDIO_OUT"); out != "" {
		if _, err := writeMod(filepath.Join(out, "zone"), files); err != nil {
			t.Fatal(err)
		}
	}
	applied(t, files)
}

// applied has Longshot's own merge code put the project's patches on files laid out as the game's are: PATCH_ORACLE
// names a build of it (docs/ARCHITECTURE.md).
func applied(t *testing.T, files map[string][]byte) {
	tool := os.Getenv("PATCH_ORACLE")
	if tool == "" {
		return
	}
	dir := t.TempDir()
	row := func(id string) map[string]any {
		return map[string]any{"__RowId": id, "FlowchartFileName": "x", "IsEnabledTimeSound": true}
	}
	pos := map[string]any{"Field_Child": map[string]any{"Bridge": map[string]any{"Rot": []any{0.0, 0.0, 0.0}, "Trans": []any{1.5, 2.0, 3.0}}},
		"DinolfosStage": map[string]any{"Zone": []any{1.5}, "DinolfosStage": map[string]any{"Rot": []any{0.0, 0.0, 0.0}, "Trans": []any{1.5, 2.0, 3.0}}}}
	for name, b := range files {
		if !strings.HasPrefix(name, "patches/") || strings.Contains(name, "placements") {
			continue
		}
		var head struct{ Target, From string }
		if err := json.Unmarshal(b, &head); err != nil {
			t.Fatal(name, err)
		}
		var base []byte
		var err error
		flow := ""
		switch {
		case strings.Contains(head.Target, "StartPos"), strings.Contains(head.Target, "LocationArea"):
			base, err = phive.WriteTable(pos)
		case strings.Contains(head.Target, "RSDB"):
			base, err = phive.WriteTable([]any{row("DinolfosStage"), row(goEvent), row("Field_Child")})
		case head.From != "":
			flow = strings.TrimSuffix(filepath.Base(head.Target), ".bfevfl.zs")
			base, err = os.ReadFile("testdata/made.bfevfl")
			b = []byte(strings.ReplaceAll(string(b), `"entry":"EntryPoint0","id":"Begin"`, `"entry":"Talk","id":"Begin"`))
		}
		if err != nil || base == nil {
			t.Fatal(name, head, err)
		}
		in, pt, out := filepath.Join(dir, "in"), filepath.Join(dir, "p"), filepath.Join(dir, "out")
		_ = os.WriteFile(in, base, 0o644)
		_ = os.WriteFile(pt, b, 0o644)
		said, err := exec.Command(tool, in, pt, out, flow).CombinedOutput()
		if err != nil {
			t.Errorf("%s: %s\n%s", name, said, b)
			continue
		}
		got, _ := os.ReadFile(out)
		if flow != "" {
			l, err := FlowText(got)
			s := strings.Join(l, "\n")
			if err != nil || !strings.Contains(s, "flow "+flow+":") || !strings.Contains(s, `subflow Dm_SY_BancChangeGo<EntryPoint0> {BootEventName="", IsCheckAir=false, NextBanc="`) || !strings.Contains(s, "entry Talk -> 9") {
				t.Errorf("%v\n%s", err, s)
			}
			continue
		}
		v, err := phive.Table(got)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(head.Target, "StartPos") && !strings.Contains(string(b), "DinolfosStage") {
			g := v.(map[string]any)["Zn012345_Valley_Child"].(map[string]any)["Start"].(map[string]any)["Rot"].([]any)
			if f, ok := g[1].(float64); !ok || math.Abs(f-math.Pi/2) > 1e-4 {
				t.Errorf("a start's turn: %v", g)
			}
			if f, ok := g[0].(float64); !ok || f != 0 {
				t.Errorf("a whole number is kept a fraction: %T", g[0])
			}
		}
		t.Logf("%s: %s", name, strings.TrimSpace(string(said)))
	}
}

// Each part of a zone can be left out, and what is left is still a mod Longshot takes (STUDIO_OUT, for the judge).
func TestZoneParts(t *testing.T) {
	a := &Adapter{}
	for name, n := range map[string][2]int{ // (patches of the lists and flows, map files)
		"": {0, 0}, "map list": {1, 0}, "map list rewritten": {1, 0}, "map list copy": {1, 0}, "starts": {2, 0}, "starts base": {1, 0}, "starts add-on": {1, 0},
		"starts rewritten": {2, 0}, "areas rewritten": {2, 0}, "areas": {2, 0}, "map files": {0, 8}, "map settings": {0, 2}, "map scene": {0, 4}, "map solids": {0, 2}, "map files+placements": {0, 8}, "events": {7, 0},
	} {
		dir := t.TempDir()
		p, sc, maps := zoneSample(t, dir)
		files, rep := compile(p, sc, dir, maps, "valley", false, nothing)
		if !rep.OK {
			t.Fatalf("%+v", rep.Problems)
		}
		a.OnlyZoneParts(append([]string{}, strings.Split(name, "+")...))
		if err := a.extra(files); err != nil {
			t.Fatal(name, err)
		}
		var got [2]int
		for f := range files {
			if strings.HasPrefix(f, "patches/") && !strings.Contains(f, "placements") {
				got[0]++
			} else if strings.HasPrefix(f, "romfs/Banc/") || strings.HasPrefix(f, "romfs/Phive/Static") {
				got[1]++
			}
		}
		if got != n {
			t.Errorf("%q: %v, not %v", name, got, n)
		}
		if in := strings.Contains(string(files["data/content.json"]), `"map":"Zn`); in != strings.Contains(name, "placements") {
			t.Errorf("%q: placements in the map: %v", name, in)
		}
		applied(t, files)
		if out := os.Getenv("STUDIO_OUT"); out != "" {
			if _, err := writeMod(filepath.Join(out, "part-"+strings.ReplaceAll(name, " ", "-")), files); err != nil {
				t.Fatal(err)
			}
		}
	}
}
