package longshot

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
)

// What makes something solid in the running game. The game bakes the bodies of its fixed objects into each map's own
// collision file; which of its objects make a body of their own when placed anew is found out in the game
// (--terrain-test), one Way beside another, and the one that held is kept for the terrains.

// Way is one way to give a mesh of ours a body: a copy of an object of the game's, its shapes changed.
type Way struct {
	Name   string   `json:"name"`
	From   string   `json:"from"`
	Shapes []int    `json:"shapes"` // which of its shapes are given ours
	Kind   string   `json:"kind"`   // mesh, polytope or box
	Specks []int    `json:"specks"` // shapes whose own box is shrunk away
	Clear  []string `json:"clear"`  // lists of a shape's emptied, by path
	Auto   []int    `json:"auto"`   // shapes whose bounds are set to the mesh's
	Remove []string `json:"remove"`
	Blank  bool     `json:"blank"` // the hurdle's model, made too small to see
	Layer  string   `json:"layer"`
}

// firstWay is how a terrain is made solid: seen to hold Link in the game on 31 December 2026, within 4 mm of what is
// drawn. The object's own box must go: the game makes no object whose shape is both a box and a mesh.
var firstWay = Way{Name: "hurdle, mesh alone", From: solidBase, Shapes: []int{1}, Kind: "mesh", Specks: []int{0}, Clear: []string{"ControllerSetPath/ShapeNamePathAry/1/FilePath/Box"},
	Auto: []int{0, 1}, Blank: true, Layer: "dynamic"}

const shapeAt = "ControllerSetPath/ShapeNamePathAry/%d/FilePath/"

// set is the changes of the object's physics that make a mesh file (or convex solids, or a box) its shape.
func (w Way) set(mesh string, poly []polytope, material string, lo, hi core.Vec3) map[string]any {
	set := map[string]any{}
	mid := core.Vec3{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}
	v3 := func(p string, v core.Vec3) {
		for k, n := range []string{"X", "Y", "Z"} {
			set[p+"/"+n] = real(v[k])
		}
	}
	h := core.Vec3{(hi[0] - lo[0]) / 2, (hi[1] - lo[1]) / 2, (hi[2] - lo[2]) / 2}
	auto := func(i int, least float64) {
		at := fmt.Sprintf(shapeAt, i) + "AutoCalc/"
		v3(at+"Center", mid)
		v3(at+"Min", core.Vec3{lo[0], lo[1] - least, lo[2]})
		v3(at+"Max", hi)
	}
	for _, i := range w.Specks {
		at := fmt.Sprintf(shapeAt, i)
		v3(at+"Box/0/Center", core.Vec3{mid[0], lo[1] - 0.5, mid[2]})
		v3(at+"Box/0/HalfExtents", core.Vec3{0.05, 0.05, 0.05})
		auto(i, 0.6)
	}
	for _, i := range w.Auto {
		auto(i, 0)
		at := fmt.Sprintf(shapeAt, i) + "AutoCalc/"
		v3(at+"Tensor", core.Vec3{(h[1]*h[1] + h[2]*h[2]) / 3, (h[0]*h[0] + h[2]*h[2]) / 3, (h[0]*h[0] + h[1]*h[1]) / 3})
		set[at+"Volume"] = real(8 * h[0] * max(h[1], 0.05) * h[2])
	}
	for _, p := range w.Clear {
		set[p] = []any{}
	}
	for _, i := range w.Shapes {
		at := fmt.Sprintf(shapeAt, i)
		switch w.Kind {
		case "mesh":
			set[at+"PhshMesh"] = []any{map[string]any{"PhshMeshPath": mesh}}
		case "polytope":
			set[at+"Polytope"] = poly
		case "box":
			v3(at+"Box/0/Center", mid)
			v3(at+"Box/0/HalfExtents", h)
			set[at+"Box/0/MaterialPresets"] = []string{"Material_" + material}
		}
	}
	return set
}

// Body is what one of the game's objects is made of, as far as standing on it goes.
type Body struct {
	Actor      string
	Components []string
	Shapes     []BodyShape
	Entities   []map[string]any
	Controlled int
}
type BodyShape struct {
	Name  string
	Kinds []string
	Mesh  []string
	Auto  bool
}

func (b *Body) String() string {
	var s []string
	for i, x := range b.Shapes {
		s = append(s, fmt.Sprintf("%d %s=%s", i, x.Name, strings.Join(x.Kinds, "+")))
	}
	e, _ := json.Marshal(b.Entities)
	return fmt.Sprintf("%s: shapes [%s]; bodies %s; driven %d; components %s", b.Actor, strings.Join(s, ", "), e, b.Controlled, strings.Join(b.Components, " "))
}

// MeshShape is the first of its shapes that is a mesh, or -1.
func (b *Body) MeshShape() int {
	for i, s := range b.Shapes {
		if len(s.Mesh) > 0 {
			return i
		}
	}
	return -1
}

// Bodies reads how some of the game's objects are made solid, out of the player's game. Nothing of it is kept.
func (a *Adapter) Bodies(ctx context.Context, actors []string) (map[string]*Body, error) {
	dir := filepath.Join(a.cacheDir(), "body-mod")
	if err := emptyMod(dir, "oot-studio/bodies"); err != nil {
		return nil, err
	}
	defer os.RemoveAll(filepath.Join(dir, "extracted-assets"))
	out := map[string]*Body{}
	var last error
	for _, n := range actors {
		if _, err := a.mod(ctx, a.profile, "asset", "extract", "Pack/Actor/"+n+".pack.zs", "--mod", arg(dir)); err != nil {
			last = err
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, "extracted-assets", "Pack", "Actor", n+".pack"))
		if err != nil {
			last = err
			continue
		}
		if x, err := readBody(n, b); err != nil {
			last = fmt.Errorf("%s: %w", n, err)
		} else {
			out[n] = x
		}
	}
	if len(out) == 0 {
		return nil, last
	}
	return out, nil
}

func readBody(name string, pack []byte) (*Body, error) {
	member := func(ref string) string {
		ref = strings.TrimPrefix(strings.TrimPrefix(ref, "?"), "Work/")
		return strings.TrimSuffix(strings.TrimSuffix(ref, ".bgyml"), ".gyml") + ".bgyml"
	}
	var read func(file string, deep int) map[string]any
	read = func(file string, deep int) map[string]any { // (merged over the files it builds on, those that are in the pack)
		b, err := phive.Member(pack, file)
		if err != nil || deep > 8 {
			return nil
		}
		v, _ := phive.Table(b)
		m, _ := v.(map[string]any)
		if up, _ := m["$parent"].(string); up != "" {
			for k, x := range read(member(up), deep+1) {
				if _, ok := m[k]; !ok {
					m[k] = x
				} else if d, ok := m[k].(map[string]any); ok {
					if e, ok := x.(map[string]any); ok {
						for k2, x2 := range e {
							if _, ok := d[k2]; !ok {
								d[k2] = x2
							}
						}
					}
				}
			}
		}
		return m
	}
	root := read("Actor/"+name+".engine__actor__ActorParam.bgyml", 0)
	if root == nil {
		return nil, fmt.Errorf("its pack is not read (%d files)", len(phive.Members(pack)))
	}
	b := &Body{Actor: name}
	comps, _ := root["Components"].(map[string]any)
	for k := range comps {
		b.Components = append(b.Components, strings.TrimSuffix(k, "Ref"))
	}
	sort.Strings(b.Components)
	at, _ := comps["PhysicsRef"].(string)
	set, _ := read(member(at), 0)["ControllerSetPath"].(string)
	c := read(member(set), 0)
	list := func(k string) []any { l, _ := c[k].([]any); return l }
	b.Controlled = len(list("ControllerEntityNamePathAry"))
	named := func(v any) (string, map[string]any, string) {
		m, _ := v.(map[string]any)
		n, _ := m["Name"].(string)
		f, _ := m["FilePath"].(string)
		return n, read(member(f), 0), f
	}
	for _, v := range list("ShapeNamePathAry") {
		n, m, _ := named(v)
		s := BodyShape{Name: n}
		for k, x := range m {
			if l, ok := x.([]any); ok && len(l) > 0 {
				s.Kinds = append(s.Kinds, fmt.Sprintf("%s*%d", k, len(l)))
			}
		}
		sort.Strings(s.Kinds)
		_, s.Auto = m["AutoCalc"]
		ms, _ := m["PhshMesh"].([]any)
		for _, x := range ms {
			d, _ := x.(map[string]any)
			if p, _ := d["PhshMeshPath"].(string); p != "" {
				s.Mesh = append(s.Mesh, p)
			}
		}
		b.Shapes = append(b.Shapes, s)
	}
	for _, v := range list("RigidBodyEntityNamePathAry") {
		n, m, f := named(v)
		e := map[string]any{"Name": n}
		if m == nil {
			e["shared"] = strings.TrimSuffix(filepath.Base(f), ".phive__RigidBodyEntityParam.gyml")
		}
		for _, k := range []string{"MotionType", "LayerEntity", "ShapeName", "EnableLayerHitMask", "$parent"} {
			if x, ok := m[k]; ok {
				e[k] = x
			}
		}
		b.Entities = append(b.Entities, e)
	}
	return b, nil
}

// Pad is a small square in the air made solid in one way, for the running game to say whether it is.
type Pad struct {
	ID    string    `json:"id"`
	Way   Way       `json:"way"`
	At    core.Vec3 `json:"at"`
	Live  bool      `json:"live"` // made in the running game, not placed as it starts
	Other string    `json:"other,omitempty"`
}

// PadHalf is half a pad's side, in metres.
const PadHalf = 2.0

// Probe has the next builds carry the pads beside the project's own things, and leave Link where the map has him.
func (a *Adapter) Probe(pads []Pad) {
	if pads == nil {
		a.extra = nil
		return
	}
	a.extra = func(files map[string][]byte) error {
		var d struct {
			Props  []json.RawMessage `json:"props"`
			Solids []json.RawMessage `json:"solids"`
			Places []json.RawMessage `json:"places"`
		}
		if err := json.Unmarshal(files["data/content.json"], &d); err != nil {
			return err
		}
		add := func(l *[]json.RawMessage, v any) { b, _ := json.Marshal(v); *l = append(*l, b) }
		stone, err := a.surface(context.Background(), "Stone")
		if err != nil {
			return err
		}
		var quads []phive.Quad
		for x := -PadHalf; x < PadHalf; x++ {
			for z := -PadHalf; z < PadHalf; z++ {
				quads = append(quads, phive.Quad{P: [4][3]float64{{x, 0, z}, {x, 0, z + 1}, {x + 1, 0, z + 1}, {x + 1, 0, z}}})
			}
		}
		b, err := phive.File(quads, []phive.Surface{stone})
		if err != nil {
			return err
		}
		own := "OotStudio_" + short(b)
		files["romfs/Phive/Shape/Dcc/"+own+".Nin_Ounce_NVN2.bphsh.zs"] = phive.Frame(b)
		speck := geom.Bounds(geom.V3{0.1, 0.1, 0.1}).Encode()
		blank := "meshes/" + short(speck) + ".lsmesh"
		files[blank] = speck
		slab := geom.Bounds(geom.V3{2 * PadHalf, 0.4, 2 * PadHalf}).Encode()
		slabFile := "meshes/" + short(slab) + ".lsmesh"
		files[slabFile] = slab
		png := geom.Flat(0.7)
		files["surfaces/pad.png"] = png
		var hull polytope
		hull.MaterialPresets = []string{"Material_Stone"}
		for _, y := range []real{-0.4, 0} {
			for _, x := range []real{-PadHalf, PadHalf} {
				for _, z := range []real{-PadHalf, PadHalf} {
					hull.Vertices = append(hull.Vertices, xyz{x, y, z})
				}
			}
		}
		add(&d.Props, prop{ID: "PadSeen", Mesh: slabFile, Textures: map[string]string{"basecolor": "surfaces/pad.png"}, Collision: "none"})
		for _, p := range pads {
			w := p.Way
			if w.Name == "Longshot's own box" {
				add(&d.Props, prop{ID: p.ID, Mesh: slabFile, Textures: map[string]string{"basecolor": "surfaces/pad.png"}, Collision: "box", Material: "Stone"})
			} else {
				mesh := "Work/Phive/Shape/Dcc/" + own + ".phsh"
				if p.Other != "" {
					mesh = p.Other
				}
				s := solids{ID: p.ID, From: w.From, Remove: w.Remove, Components: map[string]any{"PhysicsRef": w.set(mesh, []polytope{hull}, "Stone", core.Vec3{-PadHalf, -0.05, -PadHalf}, core.Vec3{PadHalf, 0, PadHalf})}}
				if w.Blank {
					s.Mesh = map[string]any{"file": blank, "shape": solidShape}
				}
				add(&d.Solids, s)
			}
			if p.Live {
				continue
			}
			at := p.At
			if w.Name == "Longshot's own box" {
				at[1] -= 0.2
			}
			for i, x := range []place{{Prop: p.ID, Layer: w.Layer, Position: at}, {Prop: "PadSeen", Layer: "dynamic", Position: core.Vec3{p.At[0], p.At[1] - 0.2, p.At[2]}}} {
				if i == 1 && w.Name == "Longshot's own box" {
					continue
				}
				x.ID, x.Map, x.Age, x.CreateRange = fmt.Sprintf("Pad%s%d", p.ID, i), ProbeMap, "child", groundRange
				add(&d.Places, x)
			}
		}
		files["data/content.json"] = []byte(js(d) + "\n")
		var rt map[string]any
		if json.Unmarshal(files["data/studio.json"], &rt) == nil {
			l, _ := rt["scenes"].([]any)
			for _, s := range l {
				if m, ok := s.(map[string]any); ok {
					m["spawn"] = nil
				}
			}
			files["data/studio.json"] = []byte(js(rt) + "\n")
		}
		return nil
	}
}

// ProbeMap is the map the pads hang in.
const ProbeMap = "KokiriForest"

// KeepWay has every terrain's mesh made solid this way from now on.
func (a *Adapter) KeepWay(w Way) error {
	b, err := json.MarshalIndent(w, "", " ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(a.cacheDir(), "ground-way.json"), b, 0o644)
}
func (a *Adapter) groundWay() Way {
	var w Way
	if b, err := os.ReadFile(filepath.Join(a.cacheDir(), "ground-way.json")); err == nil && json.Unmarshal(b, &w) == nil && w.From != "" && w.Kind == "mesh" {
		return w
	}
	return firstWay
}
