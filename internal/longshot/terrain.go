package longshot

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
)

// The game's plain solid object every studio solid is a copy of (Longshot's own props are too), and the shape of its
// model that draws.
const (
	solidBase  = "Obj_LonLon_Obstacle_A_01"
	solidShape = "polySurface132_1__CmnTex_Wood_LonLon_WoodenBox_A_01"
)

// How much is asked of the game at once: solids in all, and bytes of one actor's declaration (the engine takes 64 KB).
const (
	mostSolids = 4000
	mostBoxes  = 1500
	actorBytes = 56000
	groundNear = 0.08
	// (each chunk is made this much farther than a prop is, so the whole of a valley is there to see)
	groundRange = 600
)

// terrain compiles sculpted ground: each chunk a static model with its own baked textures, and its solids.
func (c *compiler) terrain(s *core.Scene, o *core.Object) {
	t := o.Terrain
	f, err := core.LoadTerrain(c.dir, t)
	if err != nil {
		c.problem("error", o.ID, "%s: %v", o.Name, err)
		return
	}
	chunks := f.Chunks()
	if c.gameGround(s, o) {
		if t.Far() {
			return
		}
		if err := c.ownGround(s, o, f, chunks); err != nil {
			c.problem("error", o.ID, "%s: its collision: %v", o.Name, err)
		}
		c.speck(s, o.ID, middleOf(chunks), o.Position)
		return
	}
	layers, key, ok := c.ground(o)
	if !ok {
		return
	}
	at := func(ch terrain.Chunk) core.Vec3 {
		return core.Vec3{o.Position[0] + ch.Mid[0], o.Position[1] + ch.Mid[1], o.Position[2] + ch.Mid[2]}
	}
	baked := make([]terrain.Baked, len(chunks))
	var wg sync.WaitGroup
	gate := make(chan struct{}, max(1, runtime.NumCPU()-1))
	cache := filepath.Join(c.dir, "build", "cache")
	for i, ch := range chunks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- struct{}{}
			defer func() { <-gate }()
			baked[i] = bake(f, ch, layers, t.Detail, cache, short([]byte("sides 2"), []byte(t.File), key, []byte(strconv.Itoa(i)), []byte(strconv.Itoa(t.Detail))))
		}()
	}
	wg.Wait()
	for i, ch := range chunks {
		tex := map[string]string{}
		for k, b := range map[string][]byte{"basecolor": baked[i].Base, "normal": baked[i].Normal, "roughness": baked[i].Rough} {
			n := "surfaces/" + short(b) + ".png"
			c.files[n], tex[k] = b, n
		}
		c.put(s, o.ID, "ground"+strconv.Itoa(i), place{Prop: c.solid(f.Mesh(ch, t.Detail), tex, "none", ""), Layer: "dynamic", Position: at(ch), CreateRange: groundRange})
	}
	if s.Zone != nil && t.Solid != "none" { // (its own map's ground, there before Link is)
		if err := c.ownGround(s, o, f, chunks); err != nil {
			c.problem("error", o.ID, "%s: its collision: %v", o.Name, err)
		}
		return
	}
	switch t.Solid {
	case "", "mesh":
		for i, ch := range chunks {
			a, n, err := c.collisionMesh(f, ch, t.Layers)
			if err != nil {
				c.problem("error", o.ID, "%s: its collision: %v", o.Name, err)
				return
			}
			c.rep.Colliders += n
			c.put(s, o.ID, "mesh"+strconv.Itoa(i), place{Prop: a, Layer: "dynamic", Position: at(ch), CreateRange: groundRange})
		}
	case "solids":
		fit, off := f.Fit(chunks, groundNear, mostSolids)
		n := 0
		for i, l := range fit {
			for k, a := range c.polytopes(o, chunks[i], l) {
				c.put(s, o.ID, fmt.Sprintf("solids%d-%d", i, k), place{Prop: a, Layer: "dynamic", Position: at(chunks[i]), CreateRange: groundRange})
			}
			n += len(l)
		}
		c.rep.Colliders += n
		if off > 0.16 {
			c.problem("warning", o.ID, "%s is rugged: its solids follow it within about %.0f cm. terrain_sculpt smooth, or a larger cell, brings them closer", o.Name, off*100)
		}
	case "boxes":
		bs, off := f.Boxes(0.12, mostBoxes)
		for i, b := range bs {
			c.rep.Colliders++
			w := core.Vec3{o.Position[0] + b.Center[0], o.Position[1] + b.Center[1], o.Position[2] + b.Center[2]}
			id := c.solid(geom.Bounds(b.Size), map[string]string{"basecolor": c.flat()}, "box", t.Layers[b.Layer].Physics)
			c.put(s, o.ID, "box"+strconv.Itoa(i), place{Prop: id, Layer: "dynamic", Position: w, Rotation: core.Vec3(b.Rotation), CreateRange: groundRange})
		}
		if len(bs) > 300 {
			c.problem("warning", o.ID, "%s needs %d boxes, each an object of its own: the game was seen to stop loading at 1200. Use the exact mesh", o.Name, len(bs))
		}
		c.problem("warning", o.ID, "%s stands on %d turned boxes, within about %.0f cm of the ground drawn", o.Name, len(bs), off*100)
	default:
		c.problem("warning", o.ID, "%s has no collision: Link falls through it", o.Name)
	}
}

// ground reads a terrain's layers' textures; key says what they are.
func (c *compiler) ground(o *core.Object) (out []terrain.Surface, key []byte, ok bool) {
	ok = true
	var id []any
	pic := func(b []byte, err error) *image.NRGBA {
		if err == nil && b == nil {
			return nil
		}
		var m *image.NRGBA
		if err == nil {
			m, err = terrain.Picture(b)
		}
		if err != nil {
			c.problem("error", o.ID, "%s: %v", o.Name, err)
			ok = false
			return nil
		}
		return m
	}
	for _, l := range o.Terrain.Layers {
		s := terrain.Surface{Tile: l.Tile, Roughness: 0.9}
		if l.Texture != "" {
			if c.release {
				c.problem("error", o.ID, "%s: its layer %s wears the game's own texture, which stays on this PC: give the layer a material of the project's to make a mod others can install", o.Name, l.Name)
				ok = false
				continue
			}
			for i, suffix := range []string{"_Alb", "_Nrm", "_Rgh"} {
				p, err := c.texture(l.Texture + suffix)
				if err != nil {
					if i == 0 {
						c.problem("error", o.ID, "%s: %v", o.Name, err)
						ok = false
					}
					continue // (not every ground has all three)
				}
				m := pic(os.ReadFile(p))
				if st, err := os.Stat(p); err == nil {
					id = append(id, p, st.Size())
				}
				switch i {
				case 0:
					s.Base = m
				case 1:
					s.Normal, s.TwoChannel = m, true
				case 2:
					s.Rough = m
				}
			}
		} else {
			m := c.p.Material(l.Material)
			if m == nil {
				c.problem("error", o.ID, "%s: its layer %s's material is gone from the project", o.Name, l.Name)
				ok = false
				continue
			}
			tex, err := c.textures(m)
			if err != nil {
				c.problem("error", o.ID, "material %s: %v", m.ID, err)
				ok = false
				continue
			}
			read := func(k string) *image.NRGBA {
				if tex[k] == "" {
					return nil
				}
				id = append(id, tex[k])
				return pic(c.files[tex[k]], nil)
			}
			s.Base, s.Normal, s.Rough = read("basecolor"), read("normal"), read("roughness")
		}
		if s.Base == nil {
			ok = false
		}
		id = append(id, l.Tile)
		out = append(out, s)
	}
	key, _ = json.Marshal(id)
	return
}

// bake makes a chunk's textures, or takes them from an earlier build's.
func bake(f *terrain.Field, ch terrain.Chunk, layers []terrain.Surface, texels int, dir, key string) terrain.Baked {
	name := func(k string) string { return filepath.Join(dir, key+k+".png") }
	var b terrain.Baked
	var e1, e2, e3 error
	b.Base, e1 = os.ReadFile(name("b"))
	b.Normal, e2 = os.ReadFile(name("n"))
	b.Rough, e3 = os.ReadFile(name("r"))
	if e1 == nil && e2 == nil && e3 == nil && len(b.Base) > 60 && len(b.Normal) > 60 && len(b.Rough) > 60 {
		return b
	}
	b = f.Bake(ch, layers, texels)
	if texels >= 1024 { // (what shows is the colour: the other two at half size save a third of a large ground's memory)
		b.Normal, b.Rough = geom.Half(b.Normal), geom.Half(b.Rough)
	}
	if os.MkdirAll(dir, 0o755) == nil {
		for k, v := range map[string][]byte{"b": b.Base, "n": b.Normal, "r": b.Rough} {
			if os.WriteFile(name(k)+".tmp", v, 0o644) == nil {
				_ = os.Rename(name(k)+".tmp", name(k))
			}
		}
	}
	return b
}

// real is a number the game's reader takes for one with a fraction whatever wrote it: a whole one written "2" would be
// kept as an integer in a list that is new.
type real float64

func (r real) MarshalJSON() ([]byte, error) {
	v := math.Round(float64(r)*1e4) / 1e4
	if v == math.Trunc(v) {
		v += 0.0003
	}
	return []byte(strconv.FormatFloat(v, 'f', -1, 64)), nil
}

type xyz struct {
	X, Y, Z real
}

// polytope is a convex solid by its corners. The game moves it by OffsetTranslation (measured), so that stays at none.
type polytope struct {
	MaterialPresets   []string
	OffsetTranslation xyz
	Vertices          []xyz
}

// collisionMesh writes a chunk's collision as the game's own ground has it, a mesh shape's file, cell for cell what is
// drawn, and an actor that stands on it.
func (c *compiler) collisionMesh(f *terrain.Field, ch terrain.Chunk, layers []core.TerrainLayer) (string, int, error) {
	var surfaces []phive.Surface
	at := map[string]int{}
	of := make([]int, len(layers))
	for i, l := range layers {
		k, ok := at[l.Physics]
		if !ok {
			k = len(surfaces)
			at[l.Physics] = k
			s, err := c.surface(l.Physics)
			if err != nil {
				return "", 0, err
			}
			surfaces = append(surfaces, s)
		}
		of[i] = k
	}
	faces := f.Faces(ch)
	quads := make([]phive.Quad, len(faces))
	lo, hi := core.Vec3{1e9, 1e9, 1e9}, core.Vec3{-1e9, -1e9, -1e9}
	for i, q := range faces {
		quads[i] = phive.Quad{P: q.P, Surface: of[q.Layer]}
		for _, p := range q.P {
			for k := range p {
				lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
			}
		}
	}
	b, err := phive.File(quads, surfaces)
	if err != nil {
		return "", 0, err
	}
	name := "OotStudio_" + short(b)
	c.files["romfs/Phive/Shape/Dcc/"+name+".Nin_Ounce_NVN2.bphsh.zs"] = phive.Frame(b)
	w := c.look.way
	if w.From == "" {
		w = firstWay
	}
	return c.solidActor("G"+short(b), w, w.set("Work/Phive/Shape/Dcc/"+name+".phsh", nil, "", lo, hi)), len(quads), nil
}

// solidActor declares an actor that is nothing but collision: a copy of an object of the game's.
func (c *compiler) solidActor(id string, w Way, set map[string]any) string {
	if c.known[id] {
		return id
	}
	c.known[id] = true
	a := solids{ID: id, From: w.From, Remove: w.Remove, Components: map[string]any{"PhysicsRef": set}}
	if w.Blank {
		speck := geom.Bounds(geom.V3{0.1, 0.1, 0.1}).Encode()
		mesh := "meshes/" + short(speck) + ".lsmesh"
		c.files[mesh] = speck
		a.Mesh = map[string]any{"file": mesh, "shape": solidShape}
	}
	c.solids = append(c.solids, a)
	return id
}

// polytopes makes the actors that hold a chunk's solids, as many as their number needs, and gives their ids.
func (c *compiler) polytopes(o *core.Object, ch terrain.Chunk, l []terrain.Prism) []string {
	var ids []string
	var list []polytope
	size := 0
	lo, hi := core.Vec3{1e9, 1e9, 1e9}, core.Vec3{-1e9, -1e9, -1e9}
	flush := func() {
		if len(list) == 0 {
			return
		}
		w := firstWay
		w.Kind = "polytope"
		set := w.set("", list, "", lo, hi)
		b, _ := json.Marshal(set)
		id := c.solidActor("G"+short(b), w, set)
		ids = append(ids, id)
		list, size = nil, 0
		lo, hi = core.Vec3{1e9, 1e9, 1e9}, core.Vec3{-1e9, -1e9, -1e9}
	}
	for _, p := range l {
		q := polytope{MaterialPresets: []string{"Material_" + o.Terrain.Layers[p.Layer].Physics}}
		for _, y := range []func(t [3]float64) float64{func(t [3]float64) float64 { return t[1] }, func([3]float64) float64 { return p.Floor }} {
			for _, t := range p.Top {
				v := core.Vec3{t[0] - ch.Mid[0], y(t) - ch.Mid[1], t[2] - ch.Mid[2]}
				for k := range v {
					lo[k], hi[k] = min(lo[k], v[k]), max(hi[k], v[k])
				}
				q.Vertices = append(q.Vertices, xyz{real(v[0]), real(v[1]), real(v[2])})
			}
		}
		b, _ := json.Marshal(q)
		if size+len(b)+2 > actorBytes {
			flush()
		}
		list, size = append(list, q), size+len(b)+2
	}
	flush()
	return ids
}
