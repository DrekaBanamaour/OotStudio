package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/terrain"
)

type terrainRef struct {
	Scene   string `json:"scene" doc:"The scene's id; left out, the one open in the editor."`
	Terrain string `json:"terrain" doc:"The terrain object's id; left out, the scene's only one."`
}

// P2 is a point of the ground, x and z in the world.
type P2 = [2]float64

func loadTerrain(dir string, t *Terrain) (*terrain.Field, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(t.File)))
	if err != nil {
		return nil, Errf("terrain_lost", "the terrain's file cannot be read: %v", err)
	}
	f, err := terrain.Decode(b)
	if err != nil {
		return nil, Errf("terrain_lost", "%s: %v", t.File, err)
	}
	return f, nil
}

// LoadTerrain reads a terrain's shape from a project's folder.
func LoadTerrain(dir string, t *Terrain) (*terrain.Field, error) { return loadTerrain(dir, t) }

func (t *Terrain) save(dir string, f *terrain.Field) error {
	b := f.Encode()
	h := sha256.Sum256(b)
	t.File = "terrain/" + hex.EncodeToString(h[:8]) + ".terrain"
	t.Cells, t.Cell = [2]int{f.W, f.D}, f.Cell
	lo, hi := f.Range()
	t.Low, t.High = math.Round(lo*1000)/1000, math.Round(hi*1000)/1000
	p := filepath.Join(dir, filepath.FromSlash(t.File))
	if _, err := os.Stat(p); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// sweepTerrain removes the shapes no scene, kept or in the trash, names: those of undo steps that ended with the
// session before.
func sweepTerrain(dir string) {
	es, _ := os.ReadDir(filepath.Join(dir, "terrain"))
	if len(es) == 0 {
		return
	}
	var all strings.Builder
	for _, d := range []string{"scenes", "trash"} {
		fs, _ := os.ReadDir(filepath.Join(dir, d))
		for _, f := range fs {
			if strings.HasSuffix(f.Name(), ".json") {
				b, err := os.ReadFile(filepath.Join(dir, d, f.Name()))
				if err != nil {
					return // (not sure what is in use: nothing goes)
				}
				all.Write(b)
			}
		}
	}
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".terrain") && !strings.Contains(all.String(), e.Name()) {
			_ = os.Remove(filepath.Join(dir, "terrain", e.Name()))
		}
	}
}

func findTerrain(c *Scene, id string) (*Object, error) {
	var all []string
	var one *Object
	for _, o := range c.Objects {
		if o.Kind == KindTerrain && o.Terrain != nil && (id == "" || o.ID == id) {
			one = o
			all = append(all, o.ID)
		}
	}
	switch {
	case len(all) == 1:
		return one, nil
	case len(all) == 0 && id == "":
		return nil, Errf("no_terrain", "scene %s has no terrain", c.ID).WithHint("terrain_create makes one")
	case len(all) == 0:
		return nil, Errf("not_found", "no terrain %s in scene %s", id, c.ID)
	}
	return nil, &Error{Code: "bad_argument", Message: "the scene has more than one terrain", Hint: "name one with terrain", Details: all}
}

func (c *Call) terrain(r terrainRef) (*Scene, *Object, *terrain.Field, string, error) {
	s, err := c.scene(r.Scene)
	if err != nil {
		return nil, nil, nil, "", err
	}
	o, err := findTerrain(s, r.Terrain)
	if err != nil {
		return nil, nil, nil, "", err
	}
	dir := c.S.Dir()
	f, err := loadTerrain(dir, o.Terrain)
	return s, o, f, dir, err
}

// reshape works on a terrain outside the studio's lock and puts the result in as one undoable change.
func (c *Call) reshape(r terrainRef, label string, do func(o *Object, f *terrain.Field) (*terrain.Field, error)) (any, error) {
	for try := 0; ; try++ {
		s, o, f, dir, err := c.terrain(r)
		if err != nil {
			return nil, err
		}
		was := o.Terrain.File
		g, err := do(o, f)
		if err != nil {
			if _, ok := err.(*Error); !ok {
				err = Errf("bad_argument", "%v", err)
			}
			return nil, err
		}
		if err := o.Terrain.save(dir, g); err != nil {
			return nil, Errf("save_failed", "the terrain could not be saved: %v", err)
		}
		again := false
		out, err := c.S.Edit(c.By, label, func(t *Tx) (any, error) {
			sc, err := t.Scene(s.ID)
			if err != nil {
				return nil, err
			}
			live, err := findTerrain(sc, o.ID)
			if err != nil {
				return nil, err
			}
			if live.Terrain.File != was {
				again = true
				return nil, Errf("changed", "the terrain changed meanwhile")
			}
			live.Terrain = o.Terrain
			live.Size = Vec3{g.SizeX(), math.Max(0.01, o.Terrain.High-o.Terrain.Low), g.SizeZ()}
			return terrainInfo(live, g), nil
		})
		if again && try < 4 {
			continue
		}
		return out, err
	}
}

func terrainInfo(o *Object, f *terrain.Field) map[string]any {
	t := o.Terrain
	share := f.Share()
	ls := []any{}
	for i, l := range t.Layers {
		p := 0.0
		if i < len(share) {
			p = math.Round(share[i]*1000) / 10
		}
		ls = append(ls, map[string]any{"index": i, "name": l.Name, "material": l.Material, "texture": l.Texture, "tile": l.Tile, "physics": l.Physics, "percent": p})
	}
	return map[string]any{"terrain": o.ID, "name": o.Name, "position": o.Position, "size": P2{f.SizeX(), f.SizeZ()}, "cell": f.Cell, "cells": t.Cells,
		"min":    Vec3{o.Position[0] - f.SizeX()/2, o.Position[1] + t.Low, o.Position[2] - f.SizeZ()/2},
		"max":    Vec3{o.Position[0] + f.SizeX()/2, o.Position[1] + t.High, o.Position[2] + f.SizeZ()/2},
		"layers": ls, "detail": t.Detail, "solid": t.Solid, "checkedInGame": t.Check, "checkIsCurrent": t.Check != nil && t.Check.File == t.File && t.Check.Solid == t.Solid,
		"chunks": len(f.Chunks())}
}

func local(o *Object, ps []P2) [][2]float64 {
	out := make([][2]float64, len(ps))
	for i, p := range ps {
		out[i] = [2]float64{p[0] - o.Position[0], p[1] - o.Position[2]}
	}
	return out
}

func finite2(ps ...P2) bool {
	for _, p := range ps {
		for _, v := range p {
			if math.IsNaN(v) || math.Abs(v) > 1e6 {
				return false
			}
		}
	}
	return true
}

// layerOK completes a layer and checks what it names.
// grasses names the kinds of the game's grass.
func keysOf[V any](m map[string]V) []string {
	l := []string{}
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

func grasses() []string { return keysOf(terrain.Grasses) }

func layerOK(t *Tx, l *TerrainLayer) error {
	if (l.Material == "") == (l.Texture == "") {
		return Errf("bad_argument", "a layer has a material of the project's or a texture of the game's, one of them")
	}
	l.Texture = strings.TrimSuffix(l.Texture, "_Alb")
	if l.Material != "" && t.P.Material(l.Material) == nil {
		return Errf("not_found", "no material %s", l.Material).WithHint("material_list")
	}
	if l.Tile == 0 {
		l.Tile = 4
	}
	if !(l.Tile >= 0.25 && l.Tile <= 200) {
		return Errf("bad_argument", "a layer's tile is 0.25 to 200 metres")
	}
	if l.Name == "" {
		l.Name = l.Texture + l.Material
	}
	if l.Physics == "" {
		l.Physics = "Soil"
	}
	if l.Grass == "none" {
		l.Grass = ""
	}
	if _, ok := terrain.Grasses[l.Grass]; !ok && l.Grass != "" {
		return Errf("bad_argument", "the game has no grass %s: %s", l.Grass, strings.Join(grasses(), ", "))
	}
	if l.Plants == "none" {
		l.Plants = ""
	}
	if l.Stones == "none" {
		l.Stones = ""
	}
	if _, ok := terrain.Plantings[l.Plants]; !ok && l.Plants != "" {
		return Errf("bad_argument", "no plants %s: %s", l.Plants, strings.Join(keysOf(terrain.Plantings), ", "))
	}
	if _, ok := terrain.Pebbles[l.Stones]; !ok && l.Stones != "" {
		return Errf("bad_argument", "no stones %s: %s", l.Stones, strings.Join(keysOf(terrain.Pebbles), ", "))
	}
	if !(l.Lush >= 0 && l.Lush <= 1) || !(l.Rocky >= 0 && l.Rocky <= 1) {
		return Errf("bad_argument", "plantsDense and stonesDense are 0 to 1")
	}
	if l.Length != 0 && !(l.Length >= 0.08 && l.Length <= 1.2) || !(l.Dense >= 0 && l.Dense <= 1) {
		return Errf("bad_argument", "grassLength is 0.08 to 1.2 metres, grassDense 0 to 1")
	}
	if caps := t.s.Engine.Capabilities(); !has(caps.PhysicsMaterials, l.Physics) {
		return &Error{Code: "bad_argument", Message: "physics: the game has no surface " + l.Physics, Details: caps.PhysicsMaterials}
	}
	return nil
}

type maskIn struct {
	MinSlope  *float64 `json:"minSlope" doc:"Only where the ground is at least this steep, degrees."`
	MaxSlope  *float64 `json:"maxSlope" doc:"Only where it is at most this steep, degrees."`
	MinHeight *float64 `json:"minHeight" doc:"Only above this world height."`
	MaxHeight *float64 `json:"maxHeight" doc:"Only below this world height."`
}

func (m maskIn) mask(o *Object) terrain.Mask {
	k := terrain.Open()
	if m.MinSlope != nil {
		k.MinSlope = *m.MinSlope
	}
	if m.MaxSlope != nil {
		k.MaxSlope = *m.MaxSlope
	}
	if m.MinHeight != nil {
		k.MinHeight = *m.MinHeight - o.Position[1]
	}
	if m.MaxHeight != nil {
		k.MaxHeight = *m.MaxHeight - o.Position[1]
	}
	return k
}

func or(v, d float64) float64 {
	if v == 0 {
		return d
	}
	return v
}

func init() {
	op("terrain_create", 0, "Makes sculptable ground in a scene: a flat grid, all of its first layer, that terrain_form, terrain_sculpt, terrain_paint and terrain_fill then shape. It is built as real models with their own textures and collision. Put it clear of the host map's own ground (map_info), such as 300 m above it.", func(_ context.Context, c *Call, in struct {
		Scene    string         `json:"scene" doc:"The scene's id; left out, the one open."`
		Name     string         `json:"name"`
		Position Vec3           `json:"position" req:"1" doc:"The world position of its middle, at height 0 of its own."`
		Size     P2             `json:"size" doc:"Metres along x and z, 128 by 128 when left out."`
		Cell     float64        `json:"cell" doc:"Metres between heights, 0.25 to 8; 1 when left out. At most 512 cells a side."`
		Layers   []TerrainLayer `json:"layers" doc:"1 to 8 grounds to paint, each {name, texture: a game texture's name (asset_search type textures, those ending _Alb) or material: a project material's id, tile: metres a repeat, physics}. Left out: grass, soil, rock and sand from the game's Kokiri Forest."`
		Detail   int            `json:"detail" enum:"512,1024,2048" doc:"Texels a side of each 32 cell chunk's texture; 1024 when left out."`
	}) (any, error) {
		if in.Size == (P2{}) {
			in.Size = P2{128, 128}
		}
		if !finite(in.Position) || !finite2(in.Size) {
			return nil, Errf("bad_argument", "position and size: finite numbers")
		}
		cell := or(in.Cell, 1)
		if len(in.Layers) == 0 {
			in.Layers = append([]TerrainLayer(nil), KokiriGround...)
		}
		f, err := terrain.New(int(math.Round(in.Size[0]/cell)), int(math.Round(in.Size[1]/cell)), cell, len(in.Layers))
		if err != nil {
			return nil, Errf("bad_argument", "%v", err)
		}
		if in.Detail == 0 {
			in.Detail = 1024
		}
		if in.Detail != 512 && in.Detail != 1024 && in.Detail != 2048 {
			return nil, Errf("bad_argument", "detail is 512, 1024 or 2048")
		}
		dir := c.S.Dir()
		if dir == "" {
			return nil, errNoProject
		}
		t := &Terrain{Layers: in.Layers, Detail: in.Detail, Solid: "mesh"}
		if err := t.save(dir, f); err != nil {
			return nil, err
		}
		return c.S.Edit(c.By, "Create terrain", func(tx *Tx) (any, error) {
			s, err := tx.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			for i := range t.Layers {
				if err := layerOK(tx, &t.Layers[i]); err != nil {
					return nil, err
				}
			}
			if in.Name == "" {
				in.Name = "Terrain"
			}
			o := &Object{ID: NewID("o"), Name: in.Name, Kind: KindTerrain, Position: in.Position, Scale: Vec3{1, 1, 1}, Size: Vec3{f.SizeX(), 0.01, f.SizeZ()}, Terrain: t}
			s.Objects = append(s.Objects, o)
			return terrainInfo(o, f), nil
		})
	})
	op("terrain_info", read, "A terrain's size, height range, layers with how much of it each covers, and whether the running game has confirmed its ground is solid (checkIsCurrent).", func(_ context.Context, c *Call, in terrainRef) (any, error) {
		_, o, f, _, err := c.terrain(in)
		if err != nil {
			return nil, err
		}
		return terrainInfo(o, f), nil
	})
	op("terrain_height", read, "The ground's world height, steepness and top layer at points.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Points []P2 `json:"points" req:"1" doc:"World [x, z], at most 1000."`
	}) (any, error) {
		_, o, f, _, err := c.terrain(in.terrainRef)
		if err != nil {
			return nil, err
		}
		if len(in.Points) > 1000 {
			return nil, Errf("bad_argument", "at most 1000 points")
		}
		out := []any{}
		for i, p := range local(o, in.Points) {
			h, ok := f.Height(p[0], p[1])
			if !ok {
				out = append(out, map[string]any{"point": in.Points[i], "outside": true})
				continue
			}
			out = append(out, map[string]any{"point": in.Points[i], "height": math.Round((h+o.Position[1])*1000) / 1000, "slope": math.Round(f.Slope(p[0], p[1])*10) / 10, "layer": o.Terrain.Layers[f.Top(p[0], p[1])].Name})
		}
		return map[string]any{"points": out}, nil
	})
	op("terrain_sculpt", 0, "Uses a brush on the ground along points: raise or lower it by strength metres a point, smooth it, flatten it to a height, set it to one, roughen it with noise, or terrace it into steps.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Tool     string   `json:"tool" req:"1" enum:"raise,lower,smooth,flatten,set,noise,terrace"`
		Points   []P2     `json:"points" req:"1" doc:"World [x, z] of each dab, a third of the radius apart for an even stroke."`
		Radius   float64  `json:"radius" req:"1" doc:"Metres."`
		Strength float64  `json:"strength" doc:"raise, lower, noise: metres a dab (0.5 when left out). The others: 0 to 1 (0.5)."`
		Hardness float64  `json:"hardness" doc:"0 a soft edge to 1 a hard one."`
		Height   *float64 `json:"height" doc:"set, flatten: the world height (flatten: the ground's at the first point when left out). terrace: metres a step."`
		Seed     int64    `json:"seed"`
	}) (any, error) {
		return c.reshape(in.terrainRef, "Sculpt: "+in.Tool, func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			if !finite2(in.Points...) {
				return nil, Errf("bad_argument", "points: finite numbers")
			}
			s := terrain.Stroke{Tool: in.Tool, Points: local(o, in.Points), Radius: in.Radius, Strength: or(in.Strength, 0.5), Hard: in.Hardness, Seed: in.Seed}
			if in.Height != nil {
				h := *in.Height - o.Position[1]
				if in.Tool == "terrace" {
					s.Height = *in.Height
				} else {
					s.Height, s.Target = h, &h
				}
			} else if in.Tool == "set" {
				return nil, Errf("bad_argument", "set needs height")
			} else if in.Tool == "terrace" {
				s.Height = 2
			}
			return f, f.Sculpt(s)
		})
	})
	op("terrain_form", 0, "Adds a natural formation: hills over the whole ground; a mountain, plateau, crater or lake bed at a place; a valley, ridge, river bed or cliff along a line; or erode, which lets rain cut gullies. Several calls build a landscape.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Kind      string  `json:"kind" req:"1" enum:"hills,mountain,plateau,crater,lake,valley,ridge,river,cliff,erode"`
		At        P2      `json:"at" doc:"World [x, z] of its middle: mountain, plateau, crater, lake."`
		Points    []P2    `json:"points" doc:"World [x, z] along valley, ridge, river or cliff, 2 or more; the line is rounded. A river runs from its first point down to its last. A cliff's high side is on the right of the way along it."`
		Radius    float64 `json:"radius" doc:"Metres: its reach; half a line's width; how far apart hills are."`
		Height    float64 `json:"height" doc:"Metres up; for crater, lake, valley and river, how deep."`
		Roughness float64 `json:"roughness" doc:"0 smooth to 1 rugged."`
		Seed      int64   `json:"seed" doc:"Another number, another landscape."`
	}) (any, error) {
		return c.reshape(in.terrainRef, "Terrain: "+in.Kind, func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			if !finite2(append(in.Points, in.At)...) || math.Abs(in.Height) > 1000 {
				return nil, Errf("bad_argument", "points: finite numbers; height: at most 1000 m")
			}
			if in.Height == 0 && in.Kind != "erode" {
				return nil, Errf("bad_argument", "a %s has a height", in.Kind)
			}
			return f, f.Shape(terrain.Form{Kind: in.Kind, At: local(o, []P2{in.At})[0], Points: local(o, in.Points), Radius: in.Radius, Height: in.Height, Roughness: in.Roughness, Seed: in.Seed})
		})
	})
	op("terrain_paint", 0, "Paints a layer on the ground with a brush along points, blending into what is there.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Layer    int     `json:"layer" req:"1" doc:"The layer's index, from terrain_info."`
		Points   []P2    `json:"points" req:"1" doc:"World [x, z] of each dab."`
		Radius   float64 `json:"radius" req:"1"`
		Strength float64 `json:"strength" doc:"0 to 1 a dab; 0.5 when left out."`
		Hardness float64 `json:"hardness"`
		maskIn
	}) (any, error) {
		return c.reshape(in.terrainRef, "Paint terrain", func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			if !finite2(in.Points...) {
				return nil, Errf("bad_argument", "points: finite numbers")
			}
			return f, f.Paint(in.Layer, local(o, in.Points), in.Radius, or(in.Strength, 0.5), in.Hardness, in.mask(o))
		})
	})
	op("terrain_fill", 0, "Covers all the ground that fits the limits with a layer: rock where it is steep, sand below the water's height, snow up high.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Layer    int     `json:"layer" req:"1"`
		Strength float64 `json:"strength" doc:"0 to 1; 1 when left out."`
		maskIn
	}) (any, error) {
		return c.reshape(in.terrainRef, "Fill terrain", func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			return f, f.Fill(in.Layer, or(in.Strength, 1), in.mask(o))
		})
	})
	op("terrain_layer", 0, "Adds a layer (index left out), changes one, or removes one (its paint goes to the first).", func(_ context.Context, c *Call, in struct {
		terrainRef
		Index    *int    `json:"index"`
		Name     string  `json:"name"`
		Texture  string  `json:"texture" doc:"A texture of the game's by name (asset_search type textures, ending _Alb). A mod made to share must use materials instead: the game's own pictures stay on this PC."`
		Material string  `json:"material" doc:"Or a material of the project's."`
		Tile     float64 `json:"tile" doc:"Metres a repeat."`
		Physics  string  `json:"physics" doc:"The surface it is to the game: Grass, Soil, Stone, Sand..."`
		Grass    string  `json:"grass" doc:"The game's own grass that grows on it, in an area of the project's own: green, fresh, half-fresh, half-withered, mostly-withered, withered, icy, desert, mountain; none takes it away."`
		Length   float64 `json:"grassLength" doc:"Its length, 0.08 to 1.2 metres; 0.28 is the field's."`
		Dense    float64 `json:"grassDense" doc:"0 to 1: how much of the ground it covers."`
		Plants   string  `json:"plants" doc:"The game's own small plants among it, in an area of the project's own: meadow, flowers, woods, canyon, desert, snow; none takes them away."`
		Lush     float64 `json:"plantsDense" doc:"0 to 1: how thickly; 0.5 when left out."`
		Stones   string  `json:"stones" doc:"The game's own small stones on it: field, path, canyon, sand, snow; none takes them away."`
		Rocky    float64 `json:"stonesDense" doc:"0 to 1; 0.3 when left out."`
		Remove   bool    `json:"remove"`
	}) (any, error) {
		return c.reshape(in.terrainRef, "Terrain layer", func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			t := o.Terrain
			var l *TerrainLayer
			if in.Index != nil {
				if *in.Index < 0 || *in.Index >= len(t.Layers) {
					return nil, Errf("not_found", "the terrain has layers 0 to %d", len(t.Layers)-1)
				}
				if in.Remove {
					if len(t.Layers) == 1 {
						return nil, Errf("bad_argument", "a terrain keeps one layer")
					}
					t.Layers = append(append([]TerrainLayer(nil), t.Layers[:*in.Index]...), t.Layers[*in.Index+1:]...)
					return f, f.SetLayers(len(t.Layers), *in.Index)
				}
				l = &t.Layers[*in.Index]
			} else {
				if len(t.Layers) >= terrain.MaxLayers {
					return nil, Errf("limit", "a terrain has at most %d layers", terrain.MaxLayers)
				}
				t.Layers = append(append([]TerrainLayer(nil), t.Layers...), TerrainLayer{})
				l = &t.Layers[len(t.Layers)-1]
				if err := f.SetLayers(len(t.Layers), -1); err != nil {
					return nil, err
				}
			}
			if in.Texture != "" {
				l.Texture, l.Material = in.Texture, ""
			}
			if in.Material != "" {
				l.Texture, l.Material = "", in.Material
			}
			if in.Name != "" {
				l.Name = in.Name
			}
			if in.Grass != "" {
				l.Grass = in.Grass
			}
			if in.Length != 0 {
				l.Length = in.Length
			}
			if in.Dense != 0 {
				l.Dense = in.Dense
			}
			if in.Plants != "" {
				l.Plants = in.Plants
			}
			if in.Lush != 0 {
				l.Lush = in.Lush
			}
			if in.Stones != "" {
				l.Stones = in.Stones
			}
			if in.Rocky != 0 {
				l.Rocky = in.Rocky
			}
			if in.Tile != 0 {
				l.Tile = in.Tile
			}
			if in.Physics != "" {
				l.Physics = in.Physics
			}
			_, err := c.S.View(func(tx *Tx) (any, error) { return nil, layerOK(tx, l) })
			return f, err
		})
	})
	op("terrain_resize", 0, "Changes the ground's size or how fine its grid is, and its textures' detail or kind of solid. The ground there is kept, cut or extended about its middle; stretch: true scales it instead.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Size    *P2     `json:"size" doc:"Metres along x and z."`
		Cell    float64 `json:"cell" doc:"Metres between heights."`
		Stretch bool    `json:"stretch"`
		Detail  int     `json:"detail" enum:"512,1024,2048"`
		Solid   string  `json:"solid" enum:"mesh,solids,boxes,none" doc:"mesh: the game's own kind of ground collision, exactly what is drawn. solids: sloped solids near it. boxes: turned boxes, coarser. none: nothing stands on it."`
	}) (any, error) {
		return c.reshape(in.terrainRef, "Resize terrain", func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			if in.Detail != 0 {
				if in.Detail != 512 && in.Detail != 1024 && in.Detail != 2048 {
					return nil, Errf("bad_argument", "detail is 512, 1024 or 2048")
				}
				o.Terrain.Detail = in.Detail
			}
			if in.Solid != "" {
				if !has([]string{"mesh", "solids", "boxes", "none"}, in.Solid) {
					return nil, Errf("bad_argument", "solid is mesh, solids, boxes or none")
				}
				o.Terrain.Solid = in.Solid
			}
			if in.Size == nil && in.Cell == 0 {
				return f, nil
			}
			sz := P2{f.SizeX(), f.SizeZ()}
			if in.Size != nil {
				sz = *in.Size
			}
			cell := or(in.Cell, f.Cell)
			if !finite2(sz) || !(cell > 0) {
				return nil, Errf("bad_argument", "size and cell: numbers above 0")
			}
			return f.Resample(int(math.Round(sz[0]/cell)), int(math.Round(sz[1]/cell)), cell, in.Stretch)
		})
	})
	op("terrain_import", 0, "Sets the ground's heights from a greyscale picture (.png, 8 or 16 bits; +z is down it), from another tool or a map of a real place.", func(_ context.Context, c *Call, in struct {
		terrainRef
		File  string   `json:"file" doc:"Its path on this PC."`
		Low   float64  `json:"low" doc:"Metres that black is, from the terrain's position."`
		High  float64  `json:"high" doc:"Metres that white is."`
		Paint []string `json:"paint" doc:"Paint too, or alone: a greyscale picture for each layer in turn, white where it lies; what they add up to at a point is shared out."`
	}) (any, error) {
		if in.File == "" && len(in.Paint) == 0 {
			return nil, Errf("bad_argument", "file, paint or both")
		}
		return c.reshape(in.terrainRef, "Import terrain", func(o *Object, f *terrain.Field) (*terrain.Field, error) {
			if err := paintFrom(f, in.Paint); err != nil || in.File == "" {
				return f, err
			}
			r, err := os.Open(in.File)
			if err != nil {
				return nil, Errf("not_found", "%v", err)
			}
			defer r.Close()
			m, err := png.Decode(r)
			if err != nil {
				return nil, Errf("bad_argument", "%s is no PNG picture: %v", in.File, err)
			}
			b := m.Bounds()
			grey := func(x, y int) float64 {
				g := color.Gray16Model.Convert(m.At(b.Min.X+min(x, b.Dx()-1), b.Min.Y+min(y, b.Dy()-1))).(color.Gray16)
				return float64(g.Y) / 65535
			}
			for j := 0; j <= f.D; j++ {
				for i := 0; i <= f.W; i++ {
					u, v := float64(i)/float64(f.W)*float64(b.Dx()-1), float64(j)/float64(f.D)*float64(b.Dy()-1)
					x, y := int(u), int(v)
					p, q := u-float64(x), v-float64(y)
					h := (grey(x, y)*(1-p)+grey(x+1, y)*p)*(1-q) + (grey(x, y+1)*(1-p)+grey(x+1, y+1)*p)*q
					f.H[j*(f.W+1)+i] = float32(in.Low + (in.High-in.Low)*h)
				}
			}
			return f, nil
		})
	})
	op("terrain_export", read, "Writes the ground's heights as a 16 bit greyscale picture into the project's exports folder, black its lowest and white its highest height.", func(_ context.Context, c *Call, in terrainRef) (any, error) {
		_, o, f, dir, err := c.terrain(in)
		if err != nil {
			return nil, err
		}
		lo, hi := f.Range()
		m := image.NewGray16(image.Rect(0, 0, f.W+1, f.D+1))
		for j := 0; j <= f.D; j++ {
			for i := 0; i <= f.W; i++ {
				m.SetGray16(i, j, color.Gray16{Y: uint16(math.Round((float64(f.H[j*(f.W+1)+i]) - lo) / math.Max(hi-lo, 1e-6) * 65535))})
			}
		}
		p := filepath.Join(dir, "exports", Slug(o.Name)+"-heights.png")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		w, err := os.Create(p)
		if err != nil {
			return nil, err
		}
		defer w.Close()
		return map[string]any{"file": p, "low": lo, "high": hi, "size": P2{f.SizeX(), f.SizeZ()}}, png.Encode(w, m)
	})
	op("terrain_scatter", 0, "Plants things over the ground: trees, ferns, rocks, any of the game's actors or your own models, at random, where the limits let them. They become ordinary objects in a group of their own. The game's own scenery (Land_ actors) is drawn but has no collision of its own when it is newly placed: trunk adds a solid to each.", func(ctx context.Context, c *Call, in struct {
		terrainRef
		Actors  []string `json:"actors" doc:"The game's actors to choose from, by name."`
		Meshes  []string `json:"meshes" doc:"Or imported models, by id."`
		Count   int      `json:"count" req:"1" doc:"How many, at most 1000. Fewer are planted when there is no room."`
		Spacing float64  `json:"spacing" doc:"Metres between two at least; 2 when left out."`
		At      *P2      `json:"at" doc:"World [x, z]: only around here."`
		Radius  float64  `json:"radius" doc:"And only this far from it."`
		Layers  []int    `json:"layers" doc:"Only on ground that is mostly one of these layers."`
		Scale   P2       `json:"scale" doc:"The least and most of their own size; 0.85 to 1.15 when left out."`
		Sink    float64  `json:"sink" doc:"Metres into the ground."`
		Trunk   float64  `json:"trunk" doc:"The width in metres of a solid post put in each, 3 m tall, so that Link does not walk through."`
		Seed    int64    `json:"seed"`
		Group   string   `json:"group" doc:"The group's name; Vegetation when left out."`
		maskIn
	}) (any, error) {
		if (len(in.Actors) == 0) == (len(in.Meshes) == 0) {
			return nil, Errf("bad_argument", "actors or meshes, one of them")
		}
		if in.Count < 1 || in.Count > 1000 {
			return nil, Errf("bad_argument", "count is 1 to 1000")
		}
		if in.Scale == (P2{}) {
			in.Scale = P2{0.85, 1.15}
		}
		if in.Scale[0] <= 0 || in.Scale[1] < in.Scale[0] || in.Scale[1] > 20 {
			return nil, Errf("bad_argument", "scale is the least and the most")
		}
		if len(in.Actors) > 0 {
			for _, a := range in.Actors {
				p, err := c.S.Engine.SearchAssets(ctx, AssetQuery{Type: "actors", Query: a, Limit: 50})
				if err != nil {
					return nil, err
				}
				ok := false
				for _, i := range p.Items {
					ok = ok || i["name"] == a
				}
				if !ok {
					return nil, Errf("not_found", "the game has no actor %s", a).WithHint("asset_search type actors")
				}
			}
		}
		s, o, f, _, err := c.terrain(in.terrainRef)
		if err != nil {
			return nil, err
		}
		space, r, m := or(in.Spacing, 2), rand.New(rand.NewSource(in.Seed+1)), in.mask(o)
		type cell [2]int
		grid := map[cell][][2]float64{}
		var at [][2]float64
		cx, cz, rx, rz := 0.0, 0.0, f.SizeX()/2, f.SizeZ()/2
		if in.At != nil && in.Radius > 0 {
			cx, cz, rx, rz = in.At[0]-o.Position[0], in.At[1]-o.Position[2], in.Radius, in.Radius
		}
	tries:
		for i := 0; i < in.Count*60 && len(at) < in.Count; i++ {
			x, z := cx+(r.Float64()*2-1)*rx, cz+(r.Float64()*2-1)*rz
			if in.At != nil && in.Radius > 0 && math.Hypot(x-cx, z-cz) > in.Radius {
				continue
			}
			h, ok := f.Height(x, z)
			if !ok || math.Abs(x) > f.SizeX()/2-0.5 || math.Abs(z) > f.SizeZ()/2-0.5 {
				continue
			}
			if s := f.Slope(x, z); s < m.MinSlope || s > m.MaxSlope || h < m.MinHeight || h > m.MaxHeight {
				continue
			}
			if len(in.Layers) > 0 {
				top, in2 := f.Top(x, z), false
				for _, l := range in.Layers {
					in2 = in2 || l == top
				}
				if !in2 {
					continue
				}
			}
			k := cell{int(math.Floor(x / space)), int(math.Floor(z / space))}
			for a := -1; a <= 1; a++ {
				for b := -1; b <= 1; b++ {
					for _, q := range grid[cell{k[0] + a, k[1] + b}] {
						if math.Hypot(q[0]-x, q[1]-z) < space {
							continue tries
						}
					}
				}
			}
			grid[k] = append(grid[k], [2]float64{x, z})
			at = append(at, [2]float64{x, z})
		}
		if len(at) == 0 {
			return nil, Errf("no_room", "nowhere on the ground fits those limits")
		}
		if in.Group == "" {
			in.Group = "Vegetation"
		}
		return c.S.Edit(c.By, "Plant "+in.Group, func(t *Tx) (any, error) {
			sc, err := t.Scene(s.ID)
			if err != nil {
				return nil, err
			}
			room := ""
			for _, g := range sc.Rooms {
				if g.Name == in.Group {
					room = g.ID
				}
			}
			if room == "" {
				room = NewID("r")
				sc.Rooms = append(sc.Rooms, &Room{room, in.Group})
			}
			for _, p := range at {
				h, _ := f.Height(p[0], p[1])
				k := in.Scale[0] + r.Float64()*(in.Scale[1]-in.Scale[0])
				pos, yaw, sca := Vec3{o.Position[0] + p[0], o.Position[1] + h - in.Sink, o.Position[2] + p[1]}, Vec3{0, r.Float64() * 360, 0}, Vec3{k, k, k}
				x := objectIn{Room: &room, Position: &pos, Rotation: &yaw, Scale: &sca}
				kind := KindActor
				if len(in.Actors) > 0 {
					x.Actor = &in.Actors[r.Intn(len(in.Actors))]
				} else {
					kind, x.Mesh = KindMesh, &in.Meshes[r.Intn(len(in.Meshes))]
				}
				if _, err := addObject(t, sc, kind, &x); err != nil {
					return nil, err
				}
				if in.Trunk > 0 {
					size, wood := Vec3{in.Trunk * k, 3, in.Trunk * k}, "Wood"
					if _, err := addObject(t, sc, KindCollision, &objectIn{Room: &room, Position: &pos, Rotation: &yaw, Size: &size, Physics: &wood}); err != nil {
						return nil, err
					}
				}
			}
			return map[string]any{"planted": len(at), "asked": in.Count, "group": room}, nil
		})
	})
	op("terrain_settle", 0, "Sets objects down on the ground under them, after it was reshaped: those named, or all of a group, or every actor, model and shape over the terrain. Moves the scene's spawn onto it too when it is over it.", func(_ context.Context, c *Call, in struct {
		terrainRef
		Objects []string `json:"objects" doc:"Ids; left out, all that are over the terrain."`
		Group   string   `json:"group" doc:"Only a group's, by id."`
		Sink    float64  `json:"sink" doc:"Metres into the ground."`
	}) (any, error) {
		s, o, f, _, err := c.terrain(in.terrainRef)
		if err != nil {
			return nil, err
		}
		return c.S.Edit(c.By, "Set down on the ground", func(t *Tx) (any, error) {
			sc, err := t.Scene(s.ID)
			if err != nil {
				return nil, err
			}
			want := map[string]bool{}
			for _, id := range in.Objects {
				want[id] = true
			}
			n := 0
			for _, x := range sc.Objects {
				if x.ID == o.ID || x.Kind == KindTerrain || len(want) > 0 && !want[x.ID] || in.Group != "" && x.Room != in.Group || x.Kind == KindActor && strings.Contains(x.Actor, "Water") && !want[x.ID] {
					continue
				}
				if h, ok := f.Height(x.Position[0]-o.Position[0], x.Position[2]-o.Position[2]); ok {
					x.Position[1] = math.Round((o.Position[1]+h-in.Sink)*1000) / 1000
					n++
				}
			}
			if p := &sc.Spawn; p.Set && len(want) == 0 && in.Group == "" {
				if h, ok := f.Height(p.Position[0]-o.Position[0], p.Position[2]-o.Position[2]); ok {
					p.Position[1] = math.Round((o.Position[1]+h+0.1)*1000) / 1000
				}
			}
			return map[string]any{"set": n}, nil
		})
	})
	op("terrain_water", 0, "Lays one of the game's own water surfaces over a place, sized to it, at a height: a lake or a stretch of river. In an area of the project's own Link swims in it where it is deep enough; in a map of the game's he wades on the ground below.", func(ctx context.Context, c *Call, in struct {
		sceneRef
		Position Vec3    `json:"position" req:"1" doc:"The world position of the surface's middle."`
		Size     P2      `json:"size" req:"1" doc:"Metres along x and z."`
		Yaw      float64 `json:"yaw"`
		Actor    string  `json:"actor" doc:"The game's water actor; Obj_WaterPlane_Field_A_01, Hyrule Field's, when left out. Land_ShallowWaterPlane_A_01 is a puddle: nothing to swim in."`
		Name     string  `json:"name"`
	}) (any, error) {
		if in.Actor == "" {
			in.Actor = "Obj_WaterPlane_Field_A_01"
		}
		if !finite(in.Position) || !finite2(in.Size) || in.Size[0] <= 0 || in.Size[1] <= 0 {
			return nil, Errf("bad_argument", "position: finite; size: above 0")
		}
		j := c.S.Jobs.Run("preview", in.Actor, func(ctx context.Context, say func(string)) (any, error) {
			return c.S.Engine.Models(ctx, []string{in.Actor}, say)
		})
		if _, err := c.S.Jobs.Wait(ctx, j.ID, 40*time.Second); err != nil {
			return nil, err
		}
		ms, err := c.S.Engine.Models(ctx, []string{in.Actor}, func(string) {})
		if err != nil {
			return nil, err
		}
		m, ok := ms[in.Actor]
		if !ok || m.Low == nil || m.High == nil {
			return nil, Errf("not_found", "%s has no model to lay", in.Actor)
		}
		w, d := m.High[0]-m.Low[0], m.High[2]-m.Low[2]
		if w < 0.05 || d < 0.05 {
			return nil, Errf("bad_argument", "%s does not lie flat", in.Actor)
		}
		sc := Vec3{in.Size[0] / w, 1, in.Size[1] / d}
		pos := Vec3{in.Position[0] - (m.High[0]+m.Low[0])/2*sc[0], in.Position[1] - m.High[1], in.Position[2] - (m.High[2]+m.Low[2])/2*sc[2]}
		if in.Name == "" {
			in.Name = "Water"
		}
		yaw := Vec3{0, in.Yaw, 0}
		return c.S.Edit(c.By, "Lay water", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			return addObject(t, s, KindActor, &objectIn{Name: &in.Name, Actor: &in.Actor, Position: &pos, Rotation: &yaw, Scale: &sc})
		})
	})
	op("terrain_check", 0, "Asks the running game whether the ground is there: casts rays down all over it, sets Link down on points across it, and compares with the ground as drawn. Says apart where the host map takes Link away as out of its bounds. Needs a playtest of the scene. The answer is kept with the terrain, so the editor can say it was proved.", func(ctx context.Context, c *Call, in struct {
		terrainRef
		Points int `json:"points" doc:"How many, 5 to 60; 16 when left out."`
	}) (any, error) {
		s, o, f, _, err := c.terrain(in.terrainRef)
		if err != nil {
			return nil, err
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		n := in.Points
		if n == 0 {
			n = 16
		}
		n = max(5, min(60, n))
		// points spread over it that Link can stand on
		var at []Vec3
		for i := 1; len(at) < n && i < 4000; i++ {
			x, z := (halton(i, 2)-0.5)*(f.SizeX()-3), (halton(i, 3)-0.5)*(f.SizeZ()-3)
			h, ok := f.Height(x, z)
			if !ok || f.Slope(x, z) > 25 {
				continue
			}
			at = append(at, Vec3{o.Position[0] + x, o.Position[1] + h, o.Position[2] + z})
		}
		if len(at) == 0 {
			return nil, Errf("too_steep", "nowhere on it is even enough to stand")
		}
		ask := func(fn string, args any, to any) error {
			v, err := l.Call(ctx, fn, args)
			if err != nil {
				return err
			}
			b, _ := json.Marshal(v)
			return json.Unmarshal(b, to)
		}
		k := &TerrainCheck{At: time.Now().Format(time.RFC3339), File: o.Terrain.File, Solid: o.Terrain.Solid, Points: len(at)}
		// rays first, all over it, steep places too
		var holes []Vec3
		const side = 16
		for i := 0; i < side; i++ {
			var from []Vec3
			for j := 0; j < side; j++ {
				x, z := ((float64(i)+0.37)/side-0.5)*(f.SizeX()-2), ((float64(j)+0.61)/side-0.5)*(f.SizeZ()-2)
				h, _ := f.Height(x, z)
				from = append(from, Vec3{o.Position[0] + x, o.Position[1] + h + 2.5, o.Position[2] + z})
			}
			var r struct {
				Y []*float64 `json:"y"`
			}
			if err := ask("rays", map[string]any{"from": from, "down": 5}, &r); err != nil {
				return nil, err
			}
			for j, y := range r.Y {
				k.Rays++
				// (a planted trunk or rock may stop one above the ground)
				if y != nil && *y > from[j][1]-2.5-0.5 {
					k.Stopped++
				} else {
					holes = append(holes, from[j])
				}
			}
		}
		type spot struct {
			Point Vec3    `json:"point"`
			Stood any     `json:"stoodAt"`
			Off   float64 `json:"off"`
			OK    bool    `json:"ok"`
			Taken bool    `json:"takenAway,omitempty"`
		}
		type look struct {
			Mode   string `json:"mode"`
			Player *struct {
				Position *Vec3    `json:"position"`
				OnGround *bool    `json:"onGround"`
				Life     *float64 `json:"life"`
			} `json:"player"`
		}
		var out []spot
		worst, sum := 0.0, 0.0
		for _, p := range at {
			q := spot{Point: p}
			// (after the map took him away, he is not ours to move until he stands again)
			moved := false
			for end := time.Now().Add(20 * time.Second); !moved && time.Now().Before(end); {
				var g look
				if err := ask("state", nil, &g); err != nil {
					return nil, err
				}
				if g.Mode == "play" && g.Player != nil && g.Player.Life != nil && *g.Player.Life > 0 {
					var m struct {
						Moved bool `json:"moved"`
					}
					if err := ask("movePlayer", map[string]any{"position": Vec3{p[0], p[1] + 1, p[2]}}, &m); err != nil {
						return nil, err
					}
					moved = m.Moved
				}
				if !moved {
					time.Sleep(300 * time.Millisecond)
				}
			}
			end := time.Now().Add(5 * time.Second)
			still, last := 0, math.NaN()
			for moved && time.Now().Before(end) {
				time.Sleep(150 * time.Millisecond)
				var g look
				if err := ask("state", nil, &g); err != nil {
					return nil, err
				}
				if g.Mode != "" && g.Mode != "play" || g.Player == nil || g.Player.Position == nil {
					q.Taken = true
					break
				}
				w := *g.Player.Position
				q.Stood, q.Off = w, math.Round((w[1]-p[1])*1000)/1000
				if math.Hypot(w[0]-p[0], w[2]-p[2]) > 8 {
					q.Taken = true
					break
				}
				if w[1] < p[1]-4 { // (he fell through)
					break
				}
				if math.Abs(w[1]-last) < 0.004 && (g.Player.OnGround == nil || *g.Player.OnGround) {
					if still++; still >= 2 {
						q.OK = math.Abs(q.Off) < 0.5
						break
					}
				} else {
					still = 0
				}
				last = w[1]
			}
			if q.Taken {
				k.Taken = append(k.Taken, p)
				_ = ask("heal", nil, &struct{}{})
			}
			if q.OK {
				k.Landed++
				worst, sum = math.Max(worst, math.Abs(q.Off)), sum+math.Abs(q.Off)
			}
			out = append(out, q)
		}
		k.Worst = worst
		k.OK = k.Stopped*100 >= k.Rays*98 && k.Landed > 0 && k.Landed*10 >= (len(at)-len(k.Taken))*9
		if k.Landed > 0 {
			k.Mean = math.Round(sum/float64(k.Landed)*1000) / 1000
		}
		if s.Spawn.Set {
			_, _ = l.Call(ctx, "movePlayer", map[string]any{"position": s.Spawn.Position})
		}
		if _, err := c.S.Edit(c.By, "Terrain checked in the game", func(t *Tx) (any, error) {
			sc, err := t.Scene(s.ID)
			if err != nil {
				return nil, err
			}
			if x := sc.Object(o.ID); x != nil && x.Terrain != nil {
				x.Terrain.Check = k
			}
			return nil, nil
		}); err != nil {
			return nil, err
		}
		sort.SliceStable(out, func(i, j int) bool { return !out[i].OK && out[j].OK })
		return map[string]any{"result": k, "holes": holes, "points": out}, nil
	})
}

func halton(i, base int) float64 {
	f, r := 1.0, 0.0
	for ; i > 0; i /= base {
		f /= float64(base)
		r += f * float64(i%base)
	}
	return r
}

// paintFrom takes the layers' paint from a picture each.
func paintFrom(f *terrain.Field, files []string) error {
	if len(files) == 0 {
		return nil
	}
	if len(files) != f.Layers {
		return Errf("bad_argument", "the terrain has %d layers: %d pictures", f.Layers, len(files))
	}
	w, d := f.PW(), f.PD()
	sum, all := make([]float64, w*d), make([][]float64, len(files))
	for l, n := range files {
		r, err := os.Open(n)
		if err != nil {
			return Errf("not_found", "%v", err)
		}
		m, err := png.Decode(r)
		r.Close()
		if err != nil {
			return Errf("bad_argument", "%s is no PNG picture: %v", n, err)
		}
		b := m.Bounds()
		grey := func(x, y int) float64 {
			return float64(color.Gray16Model.Convert(m.At(b.Min.X+min(x, b.Dx()-1), b.Min.Y+min(y, b.Dy()-1))).(color.Gray16).Y) / 65535
		}
		all[l] = make([]float64, w*d)
		for j := 0; j < d; j++ {
			for i := 0; i < w; i++ {
				u, v := float64(i)/float64(w-1)*float64(b.Dx()-1), float64(j)/float64(d-1)*float64(b.Dy()-1)
				x, y := int(u), int(v)
				p, q := u-float64(x), v-float64(y)
				g := (grey(x, y)*(1-p)+grey(x+1, y)*p)*(1-q) + (grey(x, y+1)*(1-p)+grey(x+1, y+1)*p)*q
				all[l][j*w+i], sum[j*w+i] = g, sum[j*w+i]+g
			}
		}
	}
	for k, t := range sum {
		left := 255
		for l := len(files) - 1; l > 0; l-- {
			v := 0
			if t > 1e-6 {
				v = min(left, int(math.Round(all[l][k]/t*255)))
			}
			f.P[l*w*d+k], left = uint8(v), left-v
		}
		f.P[k] = uint8(left)
	}
	return nil
}

// KokiriGround is the ground a new terrain starts with: the game's own, from Kokiri Forest.
var KokiriGround = []TerrainLayer{
	{Name: "Moss", Texture: "Plant_Kokiri_MossGround_A", Tile: 4, Physics: "Grass"},
	{Name: "Soil", Texture: "Sand_Kokiri_GroundMoss_A", Tile: 5, Physics: "Soil"},
	{Name: "Rock", Texture: "CmnTex_Map_HidingHole_KokiriCliff_A", Tile: 6, Physics: "Stone"},
	{Name: "Sand", Texture: "Sand_Kokiri_GroundC_C", Tile: 4, Physics: "Sand"},
}
