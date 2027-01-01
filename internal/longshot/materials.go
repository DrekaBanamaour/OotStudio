package longshot

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ootstudio/internal/core"
)

// noteMaterials writes data/diagnostics/<map>-materials.txt: each material of the map's models that names no colour
// texture, with the textures it does name. Names and counts alone.
func (a *Adapter) noteMaterials(m *core.MapData) {
	placed := map[string]int{}
	for _, p := range m.Placements {
		placed[p.Actor]++
	}
	var lines []string
	all, empty := 0, []string{}
	for actor, i := range m.Models {
		d, err := glbHead(filepath.Join(a.CatalogDir(), filepath.FromSlash(strings.TrimPrefix(i.URL, "/catalog/"))))
		if err != nil {
			lines = append(lines, actor+": "+err.Error())
			continue
		}
		tris := map[int]int{}
		for _, x := range d.Meshes {
			for _, p := range x.Primitives {
				if p.Material != nil && p.Indices < len(d.Accessors) {
					tris[*p.Material] += d.Accessors[p.Indices].Count / 3
				}
			}
		}
		if len(tris) == 0 {
			empty = append(empty, fmt.Sprintf("%s x%d", actor, placed[actor]))
		}
		for k, x := range d.Materials {
			if tris[k] == 0 {
				continue
			}
			all++
			if x.Extras.Game == "" {
				lines = append(lines, fmt.Sprintf("%-46s x%-4d %7d triangles  %s  [%s]", actor, placed[actor], tris[k], x.Name, strings.Join(x.Extras.Textures, " ")))
			}
		}
	}
	sort.Strings(lines)
	sort.Strings(empty)
	dir := filepath.Join(a.data, "diagnostics")
	_ = os.MkdirAll(dir, 0o755)
	s := fmt.Sprintf("%s: %d of %d drawn materials name no colour texture\r\n\r\n%s\r\n\r\nmodels with nothing to draw: %s\r\n\r\nleft out by Longshot's export:\r\n%s\r\n",
		m.Name, len(lines), all, strings.Join(lines, "\r\n"), strings.Join(empty, ", "), strings.Join(a.Missing(), "\r\n"))
	_ = os.WriteFile(filepath.Join(dir, m.Name+"-materials.txt"), []byte(s), 0o644)
}

type gltfHead struct {
	Materials []struct {
		Name   string `json:"name"`
		Extras struct {
			Textures []string `json:"textures"`
			Game     string   `json:"game_texture"`
		} `json:"extras"`
	} `json:"materials"`
	Meshes []struct {
		Primitives []struct {
			Material *int `json:"material"`
			Indices  int  `json:"indices"`
			Attr     struct {
				Position int `json:"POSITION"`
			} `json:"attributes"`
		} `json:"primitives"`
	} `json:"meshes"`
	Accessors []struct {
		Count int       `json:"count"`
		Min   []float64 `json:"min"`
		Max   []float64 `json:"max"`
	} `json:"accessors"`
}

// box is the model's bounds.
func (d *gltfHead) box() (lo, hi *core.Vec3) {
	for _, m := range d.Meshes {
		for _, p := range m.Primitives {
			if p.Attr.Position >= len(d.Accessors) {
				continue
			}
			a := d.Accessors[p.Attr.Position]
			if len(a.Min) != 3 || len(a.Max) != 3 {
				continue
			}
			if lo == nil {
				lo, hi = &core.Vec3{a.Min[0], a.Min[1], a.Min[2]}, &core.Vec3{a.Max[0], a.Max[1], a.Max[2]}
				continue
			}
			for k := range lo {
				lo[k], hi[k] = min(lo[k], a.Min[k]), max(hi[k], a.Max[k])
			}
		}
	}
	return
}

// glbHead reads a .glb's JSON, not its geometry.
func glbHead(file string) (*gltfHead, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var h [20]byte
	if _, err := io.ReadFull(f, h[:]); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint32(h[12:])
	if string(h[:4]) != "glTF" || string(h[16:]) != "JSON" || n > 64<<20 {
		return nil, fmt.Errorf("not a binary glTF")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(f, b); err != nil {
		return nil, err
	}
	d := &gltfHead{}
	return d, json.Unmarshal(b, d)
}
