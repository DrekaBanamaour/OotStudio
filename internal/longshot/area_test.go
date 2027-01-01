package longshot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ootstudio/internal/chart"
	"ootstudio/internal/core"
)

// TestAreaNameAndMap builds a small area with its name and map, and writes the files for Longshot's patcher (AREA_OUT).
func TestAreaNameAndMap(t *testing.T) {
	dir := t.TempDir()
	p, _, maps := sample()
	s := &core.Scene{ID: "testmap", Name: "TestMap {1}", Map: "Zn4dbe41_TestMap_Child", Zone: &core.Zone{Like: "Graveyard_Child", Reach: 500}, Enabled: true, Spawn: core.Spawn{Set: true},
		Objects: []*core.Object{{ID: "f", Name: "Floor", Kind: "shape", Shape: "plane", Size: core.Vec3{16, 0.4, 16}, Scale: core.Vec3{1, 1, 1}, Position: core.Vec3{0, -0.4, 0}, Material: p.Materials[0].ID, Collision: "auto", Physics: "Stone"}}}
	ask := nothing
	ask.like = func(m string) (map[string]any, error) {
		if m == "HountedWasteland_Child" {
			return map[string]any{"WorldMapLocationType": 1496174486.0, "AreaIndex": 14.0}, nil
		}
		return map[string]any{"EnvSetName": "Field", "WorldMapLocationType": 700532349.0}, nil
	}
	ask.flags = func() (string, error) { return "GameData/GameDataList.Product.110.byml.zs", nil }
	ask.visits = func() (int, error) { return 705, nil }
	ask.mapLists = func() (int, int, error) { return 31, 36, nil }
	ask.chart = func(s *core.Scene) (*chart.Area, core.ChartView, error) {
		a, err := core.ChartArea(dir, p, s, nil)
		if err != nil {
			return nil, core.ChartView{}, err
		}
		v, _ := s.ChartFrame(a)
		return a, v, nil
	}
	files, rep := compile(p, []*core.Scene{s}, dir, maps, "testmap", false, ask)
	if !rep.OK {
		t.Fatalf("%+v", rep.Problems)
	}
	for _, n := range []string{"romfs/UI/CustomTex/Map/Field/Zn4dbe41_TestMap_Child_00.bntx.zs", "romfs/UI/CustomTex/Map/Field/Mini_Zn4dbe41_TestMap_Child_00.bntx.zs", "patches/map-menu.json", "patches/map-capture.json", "patches/map-pages-0.json", "patches/map-pages-1.json", "patches/visited.json", "patches/visited-places.json"} {
		if files[n] == nil {
			t.Errorf("no %s", n)
		}
	}
	// (the game has one entry for each type of place and looks at no other: none is added, and none loses its type)
	if m := string(files["patches/map-menu.json"]); strings.Contains(m, `"add"`) || strings.Contains(m, "WorldMapLocationType") || !strings.Contains(m, `MapMenuParamArray/18/BancName/0","value":"Zn4dbe41_TestMap_Child"`) {
		t.Errorf("%s", m)
	}
	var d struct{ Notes []note }
	if err := json.Unmarshal(files["data/content.json"], &d); err != nil || len(d.Notes) != 1 || d.Notes[0] != (note{placeNames, "Zn4dbe41_TestMap", "TestMap {{1}}"}) {
		t.Errorf("%v %+v", err, d)
	}
	if l := locationOf("Zn4dbe41_AVeryLongNameOfAnAreaIndeed_Child"); len(l) > 31 || !strings.HasPrefix(l, "Zn4dbe41_") {
		t.Error(l)
	}
	if out := os.Getenv("AREA_OUT"); out != "" {
		for n, b := range files {
			f := filepath.Join(out, filepath.FromSlash(n))
			_ = os.MkdirAll(filepath.Dir(f), 0o755)
			_ = os.WriteFile(f, b, 0o644)
		}
	}
}
