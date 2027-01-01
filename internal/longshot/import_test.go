package longshot

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
)

// TestImports: what comes out of another game wears its relief, its solid faces are solid and not seen, and no release
// holds any of it.
func TestImports(t *testing.T) {
	dir := t.TempDir()
	p, sc, maps := zoneSample(t, dir)
	_ = os.MkdirAll(filepath.Join(dir, "meshes"), 0o755)
	m, _ := geom.Shape("box", geom.V3{2, 2, 2}, 1)
	_ = os.WriteFile(filepath.Join(dir, "meshes", "m.lsmesh"), m.Encode(), 0o644)
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 8, 8)))
	_ = os.WriteFile(filepath.Join(dir, "meshes", "m.png"), b.Bytes(), 0o644)
	p.Meshes = append(p.Meshes, &core.MeshAsset{ID: "seen", File: "meshes/m.lsmesh", Texture: "meshes/m.png", Normal: "meshes/m.png", Rough: "meshes/m.png", Source: "Another game", Origin: &core.Origin{Import: "i"}},
		&core.MeshAsset{ID: "walls", File: "meshes/m.lsmesh", Source: "Another game", Origin: &core.Origin{Import: "i", Solid: "walls", Ground: "Stone"}})
	var z *core.Scene
	for _, s := range sc {
		if s.ID == "valley" {
			z = s
		}
	}
	one := core.Vec3{1, 1, 1}
	z.Objects = append(z.Objects, &core.Object{ID: "i1", Name: "House", Kind: core.KindMesh, Mesh: "seen", Scale: one, Collision: "none", Physics: "Stone"},
		&core.Object{ID: "i2", Name: "Solid", Kind: core.KindMesh, Mesh: "walls", Scale: one, Collision: "auto", Physics: "Stone"})
	before, _ := compile(p, sc[:1], dir, maps, "valley", false, nothing)
	files, rep := compile(p, sc, dir, maps, "valley", false, nothing)
	if !rep.OK || len(files) <= len(before) {
		t.Fatalf("%+v", rep.Problems)
	}
	var c struct {
		Props []struct {
			Textures map[string]string
			Worn     *worn
		}
	}
	if err := json.Unmarshal(files["data/content.json"], &c); err != nil {
		t.Fatal(err)
	}
	worn := false
	for _, x := range c.Props {
		worn = worn || x.Worn != nil || x.Textures["normal"] != "" && x.Textures["normal"] == x.Textures["basecolor"]
	}
	if !worn {
		t.Errorf("no relief: %s", files["data/content.json"])
	}
	_, rep = compile(p, sc, dir, maps, "valley", true, nothing)
	n := 0
	for _, q := range rep.Problems {
		if strings.Contains(q.Message, "Another game") && q.Severity == "error" {
			n++
		}
	}
	if rep.OK || n != 1 {
		t.Errorf("a release with an import: %+v", rep.Problems)
	}
}

// TestRealProject has Longshot check a project on this machine: STUDIO_PROJECT names its folder.
func TestRealProject(t *testing.T) {
	dir := os.Getenv("STUDIO_PROJECT")
	if dir == "" {
		t.Skip("no STUDIO_PROJECT")
	}
	a := theReal(t)
	_, _, maps := sample()
	p := &core.Project{}
	read := func(f string, v any) {
		b, err := os.ReadFile(f)
		if err == nil {
			err = json.Unmarshal(b, v)
		}
		if err != nil {
			t.Fatal(f, err)
		}
	}
	fs, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	read(fs[0], p)
	var sc []*core.Scene
	fs, _ = filepath.Glob(filepath.Join(dir, "scenes", "*.json"))
	for _, f := range fs {
		s := &core.Scene{}
		if read(f, s); s.Zone != nil {
			s.Zone.Like = "Field_Child"
			sc = append(sc, s)
			var keep []*core.Object
			for _, o := range s.Objects {
				if o.Kind != core.KindTerrain {
					keep = append(keep, o)
				}
			}
			s.Objects = keep
		}
	}
	p.DataPatches, p.Songs, p.Scripts, p.Items, p.Title, p.Events, p.Cutscenes = nil, nil, nil, nil, nil, nil, nil
	p.Inventory = core.Inventory{}
	files, rep := compile(p, sc, dir, maps, sc[0].ID, false, nothing)
	rep, err := a.checked(context.Background(), files, rep, filepath.Join(t.TempDir(), "mod"))
	t.Logf("%v %+v", err, rep)
	size := 0
	for _, b := range files {
		size += len(b)
	}
	t.Logf("%d files, %d MB", len(files), size>>20)
	if err != nil || !rep.OK {
		t.Fail()
	}
}
