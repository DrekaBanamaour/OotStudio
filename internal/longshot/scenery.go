package longshot

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"ootstudio/internal/bntx"
	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
)

// The game's own scenery in an area of the project's.
//
// Its rocks, stumps, houses and cliffs have materials that take their light from pictures baked for the map they stand in,
// one place in them for each placement. In a map that has none they are black. So a zone gets its own: the open sky, the
// same for all of it. The map is cut in cells of 125 m, counted from the corner of its bounds, and Bake/Scene/<map>_G_x_y
// lists those whose middle is in the cell: the placement's id, its model, its materials, and where in which picture each
// has its light. _G1_ is the same again in cells of a kilometre, for what is far. The pictures are, by their names:
//
//	d0_t0       what is shut in (red) and what the sun does not reach (green)
//	d1_shgi0_uf3  three layers: the sun's light thrown back, how much sky is seen, the sky's light thrown back
//	d1_shgi0_un3  the way each of the three comes from, up first
//
// And it is solid: the game keeps the collision of what stands still with the map, so a zone has to make its own there
// too, of the model itself.

// scenery is one of the game's models, for a zone to light and to make solid.
type scenery struct {
	Mats  []sceneryMat
	Solid *geom.Mesh // what Link stands on and runs into; nil: nothing
	Mid   geom.V3
}

type sceneryMat struct {
	Name           string
	Baked          bool       // takes baked light
	Colour, Normal string     // the game's textures it shows first
	Textures       []string   // all of them
	Mesh           *geom.Mesh // what wears it
}

// passable is what no one runs into, by its material's name.
var passable = regexp.MustCompile(`(?i)leaf|leaves|branch|billboard|shadow|water|cloud|fog|grass|flower|vine|ivy|cobweb|farmodel|farmountain|decal|_fx`)

var wooden = regexp.MustCompile(`Tree|Stump|Wood_`)

// solidMost is how many triangles one object's collision has at the most: a detailed model is made plainer.
const (
	solidMost   = 2000
	sceneryMost = 600 // one of the game's, of which a map has hundreds
	trunk       = 6.0 // metres of a tree's trunk, from its foot
)

// readScenery reads a model of the catalog.
func readScenery(file string) (*scenery, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	if len(b) < 28 || string(b[:4]) != "glTF" {
		return nil, fmt.Errorf("not a model")
	}
	n := int(le.Uint32(b[12:]))
	if n < 0 || 28+n > len(b) {
		return nil, fmt.Errorf("its head is cut short")
	}
	var g struct {
		Materials []struct {
			Name   string
			Extras struct {
				Textures []string
				Colour   string `json:"game_texture"`
				Normal   string
			}
		}
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int
				Indices    *int
				Material   *int
			}
		}
		Accessors   []struct{ BufferView, ByteOffset, ComponentType, Count int }
		BufferViews []struct{ ByteOffset, ByteLength, ByteStride int }
	}
	if err := json.Unmarshal(b[20:20+n], &g); err != nil {
		return nil, err
	}
	bin := b[28+n:]
	s := &scenery{}
	for _, m := range g.Materials {
		x := sceneryMat{Name: m.Name, Colour: m.Extras.Colour, Normal: m.Extras.Normal, Textures: m.Extras.Textures}
		for _, t := range m.Extras.Textures {
			x.Baked = x.Baked || t == "CmnTex_BakeDefault"
		}
		s.Mats = append(s.Mats, x)
	}
	view := func(a int) (data []byte, count, kind, stride int, ok bool) {
		if a < 0 || a >= len(g.Accessors) {
			return
		}
		x := g.Accessors[a]
		if x.BufferView < 0 || x.BufferView >= len(g.BufferViews) {
			return
		}
		v := g.BufferViews[x.BufferView]
		if from, to := v.ByteOffset+x.ByteOffset, v.ByteOffset+v.ByteLength; from >= 0 && from <= to && to <= len(bin) {
			return bin[from:to], x.Count, x.ComponentType, v.ByteStride, true
		}
		return
	}
	solid, all := &geom.Mesh{}, &geom.Mesh{}
	for _, m := range g.Meshes {
		for _, p := range m.Primitives {
			at, have := p.Attributes["POSITION"]
			if !have || p.Indices == nil {
				continue
			}
			v, count, kind, stride, ok := view(at)
			if stride == 0 {
				stride = 12
			}
			if !ok || kind != 5126 || count < 1 || len(v) < stride*(count-1)+12 {
				continue
			}
			to := []*geom.Mesh{all}
			if p.Material != nil && *p.Material >= 0 && *p.Material < len(s.Mats) {
				x := &s.Mats[*p.Material]
				if x.Mesh == nil {
					x.Mesh = &geom.Mesh{}
				}
				to = append(to, x.Mesh)
			}
			// (which way it faces, and its places in its textures)
			floats := func(name string, n int) func(i, k int) float64 {
				j, have := p.Attributes[name]
				if !have {
					return func(int, int) float64 { return 0 }
				}
				b, c, kind, step, ok := view(j)
				if step == 0 {
					step = 4 * n
				}
				if !ok || kind != 5126 || c != count || len(b) < step*(c-1)+4*n {
					return func(int, int) float64 { return 0 }
				}
				return func(i, k int) float64 { return float64(math.Float32frombits(le.Uint32(b[i*step+4*k:]))) }
			}
			face, place := floats("NORMAL", 3), floats("TEXCOORD_0", 2)
			if p.Material == nil || *p.Material >= len(s.Mats) || *p.Material < 0 || !passable.MatchString(s.Mats[*p.Material].Name) {
				to = append(to, solid)
			}
			ix, many, size, _, ok := view(*p.Indices)
			w := map[int]int{5121: 1, 5123: 2, 5125: 4}[size]
			if !ok || w == 0 || len(ix) < w*many {
				continue
			}
			for _, o := range to {
				base := uint32(len(o.V))
				for i := 0; i < count; i++ {
					var q geom.Vertex
					for k := range q.P {
						q.P[k] = float64(math.Float32frombits(le.Uint32(v[i*stride+4*k:])))
						q.N[k] = face(i, k)
					}
					q.UV = [2]float64{place(i, 0), place(i, 1)}
					o.V = append(o.V, q)
				}
				for i := 0; i < many; i++ {
					var j uint32
					switch w {
					case 1:
						j = uint32(ix[i])
					case 2:
						j = uint32(le.Uint16(ix[2*i:]))
					default:
						j = le.Uint32(ix[4*i:])
					}
					if int(j) >= count {
						return nil, fmt.Errorf("a corner it does not have")
					}
					o.I = append(o.I, base+j)
				}
			}
		}
	}
	if len(all.V) > 0 {
		lo, hi := all.Box()
		for k := range s.Mid {
			s.Mid[k] = (lo[k] + hi[k]) / 2
		}
	}
	if len(solid.I) > 0 {
		if len(solid.I) < len(all.I) && wooden.MatchString(filepath.Base(file)) { // (a tree: no one gets up among its branches)
			lo, _ := solid.Box()
			low := solid.I[:0]
			for i := 0; i+2 < len(solid.I); i += 3 {
				if min(solid.V[solid.I[i]].P[1], solid.V[solid.I[i+1]].P[1], solid.V[solid.I[i+2]].P[1]) < lo[1]+trunk {
					low = append(low, solid.I[i:i+3]...)
				}
			}
			solid.I = low
		}
		s.Solid = solid.Simple(sceneryMost)
	}
	return s, nil
}

// litPlace is a placement a zone's baked light has a place for.
type litPlace struct {
	hash  uint64
	actor string
	at    core.Vec3
	s     *scenery
}

// furnish makes one of the game's pieces of scenery in a zone solid, and notes it for the zone's light. It says whether
// the placement takes baked light, and whether the studio's own objects stand in its place (coat.go).
func (c *compiler) furnish(s *core.Scene, o *core.Object, loose bool) (bakeable, done bool) {
	if c.look.scenery == nil || len(o.Actor) < 5 || o.Actor[:5] != "Land_" {
		return false, false
	}
	x, err := c.look.scenery(o.Actor)
	if err != nil || x == nil {
		c.problem("warning", o.ID, "%s: its model could not be read (%v): it is dark and Link walks through it", o.Name, err)
		return false, false
	}
	done = c.clothe(s, o, x)
	g := c.grounds[s.ID]
	file := zoneFiles(s.Map)[0]
	if o.Layer == "static" && !done {
		file = zoneFiles(s.Map)[1]
	}
	hash := placeHash(c.p.ID, file, placeID(s, o.ID, "actor"))
	what := "Stone"
	if wooden.MatchString(o.Actor) {
		what = "Wood"
	}
	if r := s.Zone.Reach; !loose && x.Solid != nil && math.Abs(o.Position[0]) < r && math.Abs(o.Position[2]) < r {
		h, err := c.solidMesh(x.Solid.Scaled(geom.V3(o.Scale)), o.Position, o.Rotation, what)
		if err == nil {
			if !c.join(s, o.Position, h) {
				c.hold(s, o.ID, "actor", h)
				g.placed[len(g.placed)-1].Hash = hash
				c.hosts(s, o.Position)
			}
		}
	}
	lit := false
	for _, m := range x.Mats {
		lit = lit || m.Baked
	}
	if !lit || done {
		return false, done
	}
	mid := geom.Rotate(geom.V3(o.Rotation), geom.V3{x.Mid[0] * o.Scale[0], x.Mid[1] * o.Scale[1], x.Mid[2] * o.Scale[2]})
	p := litPlace{hash: hash, actor: o.Actor, s: x}
	for k := range p.at {
		p.at[k] = o.Position[k] + mid[k]
	}
	g.lit = append(g.lit, p)
	return true, false
}

// bounds is how far a zone's map reaches from its middle: as the game's own, something its cells of light fit in.
func bounds(reach float64) float64 {
	for _, r := range []float64{125, 250, 500, 1000} {
		if reach <= r {
			return r
		}
	}
	return 2000
}

// baked writes a zone's light for the game's scenery in it.
func (c *compiler) baked(s *core.Scene) error {
	r := bounds(s.Zone.Reach)
	// (the map's lamps whose light is baked, in three lists: none)
	c.files["romfs/Bake/Light/"+s.Map+".bklight.zs"] = phive.Frame(append([]byte("BKLT\x01"), make([]byte, 15)...))
	lit := c.grounds[s.ID].lit
	// (the game reads the cells this names, and none when there is no such list; from how far, in metres)
	grid := []any{}
	for x := 0; x < int(2*r/125); x++ {
		for z := 0; z < int(2*r/125); z++ {
			grid = append(grid, map[string]any{"LoadDistance": 1000.0, "X": x, "Z": z})
		}
	}
	b, err := phive.WriteTable(map[string]any{"Grid": grid})
	if err != nil {
		return err
	}
	c.files["romfs/Game/BakeSceneLayerConfig/"+s.Map+".game__bake__SceneLayerConfig.bgyml"] = b
	for _, lod := range []struct {
		tag  string
		size float64
		n    int
	}{{"G", 125, 0}, {"G1", 1000, 1}} {
		side := int(math.Ceil(2 * r / lod.size))
		cells := map[[2]int][]litPlace{}
		for _, p := range lit {
			cell := func(v float64) int { return min(max(int(math.Floor((v+r)/lod.size)), 0), side-1) }
			k := [2]int{cell(p.at[0]), cell(p.at[2])}
			cells[k] = append(cells[k], p)
		}
		for x := 0; x < side; x++ {
			for y := 0; y < side; y++ {
				name := fmt.Sprintf("%s_%s_%d_%d", s.Map, lod.tag, x, y)
				l := cells[[2]int{x, y}]
				b, err := lightTable(name, lod.n, l)
				if err != nil {
					return err
				}
				c.files["romfs/Bake/Scene/"+name+".bkres.zs"] = phive.Frame(b)
				if len(l) == 0 {
					continue
				}
				pics, err := openSky("RBake_Scene_" + name)
				if err != nil {
					return err
				}
				for n, b := range pics {
					c.files["romfs/Tex/"+n+".bntx.zs"] = phive.Frame(b)
				}
			}
		}
	}
	return nil
}

// lightTable is a cell's list.
func lightTable(name string, lod int, l []litPlace) ([]byte, error) {
	part := func(second int) []any {
		models := []any{}
		for _, p := range l {
			mats := []any{}
			for i, m := range p.s.Mats {
				if m.Baked {
					mats = append(mats, map[string]any{"MaterialName": m.Name, "OriginalMaterialIndex": i, "TexcoordOffset": map[string]any{"X": 0.0, "Y": 0.0}, "TexcoordScale": map[string]any{"X": 1.0, "Y": 1.0},
						"TextureIndex": 0, "TextureIndex1": second})
				}
			}
			models = append(models, map[string]any{"Guid": strconv.FormatUint(p.hash, 10) + "_0", "MaterialElements": mats, "ModelName": p.actor, "OriginalMaterialCount": len(p.s.Mats)})
		}
		return models
	}
	pic := "RBake_Scene_" + name
	b, err := phive.WriteTableBig(map[string]any{"DataElements": []any{
		map[string]any{"BindingSpace": 0, "BouncedSkyLight": false, "DataType": 3, "ModelElements": part(-1), "MonoSH": false, "SkyVisibility": false, "TextureNames": []any{pic + "_d0_t0"}},
		map[string]any{"BindingSpace": 0, "BouncedSkyLight": true, "DataType": 5, "ModelElements": part(1), "MonoSH": true, "SkyVisibility": true, "TextureNames": []any{pic + "_d1_shgi0_uf3", pic + "_d1_shgi0_un3"}},
	}, "ExternalTexture": true, "LevelOfDetail": lod, "Version": 10})
	if err != nil {
		return nil, err
	}
	// (an archive of the one file)
	const file = "bkdat.byaml"
	le := binary.LittleEndian
	h := uint32(0)
	for _, ch := range file {
		h = h*0x65 + uint32(ch)
	}
	o := append([]byte("SARC"), 0x14, 0, 0xFF, 0xFE)
	o = le.AppendUint32(o, uint32(0x48+len(b)))
	o = append(o, 0x48, 0, 0, 0, 0, 1, 0, 0)
	o = append(o, 'S', 'F', 'A', 'T', 0x0C, 0, 1, 0, 0x65, 0, 0, 0)
	o = le.AppendUint32(o, h)
	o = append(o, 0, 0, 0, 1, 0, 0, 0, 0)
	o = le.AppendUint32(o, uint32(len(b)))
	o = append(o, 'S', 'F', 'N', 'T', 8, 0, 0, 0)
	o = append(append(o, file...), 0)
	return append(o, b...), nil
}

// openSky makes the three pictures of a cell where nothing is in the way: what the game's own have on its open ground.
func openSky(name string) (map[string][]byte, error) {
	const side = 16
	flat := func(b [16]byte) []byte {
		o := make([]byte, 0, side*side)
		for range side * side / 16 {
			o = append(o, b[:]...)
		}
		return o
	}
	out := map[string][]byte{}
	put := func(tail string, format uint32, channels [4]byte, layers ...[16]byte) error {
		l := [][]byte{}
		for _, b := range layers {
			l = append(l, flat(b))
		}
		b, err := bntx.WriteLayers(name+tail, format, channels, side, side, l)
		out[name+tail] = b
		return err
	}
	if err := put("_d0_t0", bntx.BC5, [4]byte{2, 3, 0, 1}, [16]byte{240, 240, 0, 0, 0, 0, 0, 0, 255, 255}); err != nil {
		return nil, err
	}
	if err := put("_d1_shgi0_uf3", bntx.BC6, [4]byte{2, 3, 4, 1}, bright(0.20, 0.17, 0.10), bright(1.5, 1.5, 1.5), bright(0.07, 0.065, 0.045)); err != nil {
		return nil, err
	}
	// (up is red: the sky from above, what the ground throws back from below)
	return out, put("_d1_shgi0_un3", bntx.BC7, [4]byte{2, 3, 4, 1}, one(100, 128, 128), one(190, 128, 128), one(98, 128, 128))
}

// bits puts numbers one after another in a block, the lowest bit first.
func bits(l ...[2]uint64) (b [16]byte) {
	at := 0
	for _, x := range l {
		for i := 0; i < int(x[1]); i++ {
			b[at/8] |= byte(x[0]>>i&1) << (at % 8)
			at++
		}
	}
	return
}

// bright is a BC6H block of one colour, brighter than white if need be.
func bright(c ...float64) [16]byte {
	l := [][2]uint64{{3, 5}}
	for range 2 {
		for _, v := range c {
			q := (float64(half(v))*64/31*1024 - 32768) / 65536
			l = append(l, [2]uint64{uint64(min(max(math.Round(q), 0), 1023)), 10})
		}
	}
	return bits(l...)
}

// one is a BC7 block of one colour (mode 5: seven bits a channel, each end the same).
func one(c ...uint8) [16]byte {
	l := [][2]uint64{{1 << 5, 6}, {0, 2}}
	for _, v := range c {
		l = append(l, [2]uint64{uint64(v >> 1), 7}, [2]uint64{uint64(v >> 1), 7})
	}
	return bits(append(l, [2]uint64{255, 8}, [2]uint64{255, 8})...)
}

// sceneryFor has the models of the game's scenery in the project's areas ready, each read once.
func (a *Adapter) sceneryFor(ctx context.Context, scenes []*core.Scene) (func(string) (*scenery, error), error) {
	var want []string
	seen := map[string]bool{}
	for _, s := range scenes {
		for _, o := range s.Objects {
			if s.Enabled && s.Zone != nil && o.Kind == core.KindActor && strings.HasPrefix(o.Actor, "Land_") && !seen[o.Actor] {
				seen[o.Actor] = true
				want = append(want, o.Actor)
			}
		}
	}
	if len(want) == 0 {
		return func(string) (*scenery, error) { return nil, nil }, nil
	}
	if _, err := a.Models(ctx, want, func(string) {}); err != nil {
		return nil, err
	}
	x, err := a.index()
	if err != nil {
		return nil, err
	}
	type got struct {
		s   *scenery
		err error
	}
	have := map[string]got{}
	return func(n string) (*scenery, error) {
		g, ok := have[n]
		if !ok {
			if i := x.Actors[n]; i.File == "" {
				g.err = fmt.Errorf("the studio has not got it")
			} else {
				g.s, g.err = readScenery(filepath.Join(a.CatalogDir(), filepath.FromSlash(i.File)))
			}
			have[n] = g
		}
		return g.s, g.err
	}, nil
}
