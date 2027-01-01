package longshot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/phive"
)

// The pads' build is one Longshot's own code takes: STUDIO_OUT gets it, for the judge.
func TestPadsBuild(t *testing.T) {
	a := New(t.TempDir())
	b, _ := json.Marshal(map[string]phive.Surface{"Stone": phive.Ground})
	if err := os.MkdirAll(a.cacheDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(a.cacheDir(), "surfaces.json"), b, 0o644)
	at := "ControllerSetPath/ShapeNamePathAry/1/FilePath/Box"
	h := func(n, kind string, w Way) Way {
		w.Name, w.Kind, w.From, w.Blank, w.Layer = n, kind, solidBase, true, "dynamic"
		return w
	}
	var pads []Pad
	for i, w := range []Way{h("box", "box", Way{Shapes: []int{0, 1}, Auto: []int{0, 1}}), firstWay,
		h("mesh bounds", "mesh", Way{Shapes: []int{1}, Specks: []int{0, 1}, Auto: []int{0, 1}}),
		h("mesh alone", "mesh", Way{Shapes: []int{1}, Specks: []int{0}, Clear: []string{at}, Auto: []int{0, 1}}),
		h("solids alone", "polytope", Way{Shapes: []int{1}, Specks: []int{0}, Clear: []string{at}, Auto: []int{0, 1}})} {
		pads = append(pads, Pad{ID: "Pad" + string(rune('A'+i)), Way: w, At: core.Vec3{float64(6 * i), 300, 0}})
	}
	pads = append(pads, Pad{ID: "PadZ", Way: Way{Name: "Longshot's own box", Layer: "dynamic"}, At: core.Vec3{40, 300, 0}})
	a.Probe(pads)
	files := map[string][]byte{"data/content.json": []byte(`{"props":[],"solids":[],"places":[]}`), "data/studio.json": []byte(`{"scenes":[{"id":"s","spawn":{"yaw":1}}],"start":"s"}`),
		"mod.toml": []byte("id = \"studio/pads\"\nname = \"Pads\"\nversion = \"1.0.0\"\napi = \"0.1\"\ncontent = \"src/content.ts\"\nruntime = \"js\"\nmultiplayer = \"all\"\npermissions = [\"content.add\"]\n\n[game]\nbuilds = [\"*\"]\n")}
	src, _ := os.ReadFile("runtime/content.ts")
	files["src/content.ts"] = src
	if err := a.extra(files); err != nil {
		t.Fatal(err)
	}
	if s := string(files["data/studio.json"]); s != `{"scenes":[{"id":"s","spawn":null}],"start":"s"}`+"\n" {
		t.Error(s)
	}
	if out := os.Getenv("STUDIO_OUT"); out != "" {
		if _, err := writeMod(filepath.Join(out, "pads"), files); err != nil {
			t.Fatal(err)
		}
	}
}

// How an object is made solid is read out of a pack made as the game's are (STUDIO_JUDGE base <file> makes one).
func TestReadBody(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("STUDIO_PACK"))
	if err != nil {
		t.Skip("STUDIO_PACK is not set")
	}
	x, err := readBody(solidBase, b)
	if err != nil {
		t.Fatal(err)
	}
	if len(x.Shapes) != 2 || x.Shapes[1].Name != "Physical" || !x.Shapes[1].Auto || x.MeshShape() != -1 {
		t.Errorf("%s", x)
	}
	t.Log(x)
}
