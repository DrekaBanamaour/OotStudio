package longshot

import (
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
	"ootstudio/internal/tera"
	"ootstudio/internal/terrain"
)

// A zone's ground as the game has its own: a terrain scene (internal/tera), of the game's own ninety grounds. What the
// studio has painted is which of them lies where; the pictures, the relief, the sand that gives under Link's feet are the
// game's. It is the player's own game's in a playtest and in a mod alike: nothing of it is in the files but numbers.

// two are the grounds a painted layer is: mostly the first, the second here and there, so it does not look laid by rule.
type two struct {
	first, second uint8
	share         float64
}

// teraOf is, for the game's textures, the ground of its terrains that is the same stuff.
var teraOf = []struct {
	part string
	two
}{
	{"HrlFieldGrassA", two{0, 7, .45}}, {"HrlFieldGrassB", two{7, 0, .4}}, {"GroundMoss", two{11, 47, .5}}, {"FieldGrass", two{0, 24, .3}},
	{"HrlCity_Soil", two{16, 8, .5}}, {"GroundSoil", two{35, 37, .5}}, {"SandTiling", two{57, 19, .35}}, {"gr_sand", two{57, 22, .4}}, {"FarDesert_Sand", two{57, 18, .3}},
	{"Snow", two{73, 44, .5}}, {"BrickTile", two{52, 52, 0}}, {"PavingStone", two{52, 69, .2}}, {"UmeCliff", two{3, 60, .3}}, {"Cliff", two{3, 60, .3}}, {"Rock", two{3, 9, .3}},
	{"Sand_", two{8, 17, .5}}, {"Soil", two{16, 17, .5}}, {"Grass", two{0, 7, .4}}, {"Gravel", two{25, 9, .5}}, {"Brick", two{52, 52, 0}},
}

const (
	teraLike  = "TerrainArc/DeathMountainTrail_01.tscb" // as large as a zone may be: 1000 m
	teraLight = "TerrainArc/HyruleField_02/3600000C0B." // a piece of the open field, whose light a zone's ground has
	teraSteep = 3                                       // the rock that shows where it is steep
	teraSize  = 1000.0
)

func teraGround(l core.TerrainLayer) (two, bool) {
	for _, t := range teraOf {
		if l.Texture != "" && strings.Contains(l.Texture, t.part) {
			return t.two, true
		}
	}
	return two{}, false
}

// soft is noise between 0 and 1, which changes over `over` metres.
func soft(x, z, over float64, seed uint32) float64 {
	h := func(i, j int) float64 {
		v := uint32(i)*374761393 + uint32(j)*668265263 + seed*2654435761
		v = (v ^ v>>13) * 1274126177
		return float64(v^v>>16) / math.MaxUint32
	}
	sum, all, k := 0.0, 0.0, 1.0
	for o := 0; o < 4; o++ {
		u, v := x/over, z/over
		i, j := math.Floor(u), math.Floor(v)
		a, b := u-i, v-j
		a, b = a*a*(3-2*a), b*b*(3-2*b)
		p, q := int(i), int(j)
		sum += k * ((h(p, q)*(1-a)+h(p+1, q)*a)*(1-b) + (h(p, q+1)*(1-a)+h(p+1, q+1)*a)*b)
		all += k
		k, over, seed = k/2, over/2.1, seed+1
	}
	return sum / all
}

func rise(a, b, v float64) float64 { v = min(max((v-a)/(b-a), 0), 1); return v * v * (3 - 2*v) }

// teraPart is one of the terrains a zone's ground is made of.
type teraPart struct {
	o   *core.Object
	f   *terrain.Field
	lay []two
}

// over says how far a place is from the part's own square: 0 in it.
func (p *teraPart) over(x, z float64) float64 {
	return math.Hypot(max(0, math.Abs(x-p.o.Position[0])-p.f.SizeX()/2), max(0, math.Abs(z-p.o.Position[2])-p.f.SizeZ()/2))
}

// at is the part's height and grounds at a place, or at the nearest one it has.
func (p *teraPart) at(x, z float64) (float64, func() tera.Ground) {
	hx, hz := p.f.SizeX()/2-.02, p.f.SizeZ()/2-.02
	x, z = min(max(x-p.o.Position[0], -hx), hx), min(max(z-p.o.Position[2], -hz), hz)
	h, _ := p.f.Height(x, z)
	return h + p.o.Position[1], func() tera.Ground { return teraMix(p.f, p.lay, x, z) }
}

// teraParts are a zone's terrains the game can have as its own, those Link walks on first.
func (c *compiler) teraParts(s *core.Scene) []*teraPart {
	var near, far []*teraPart
next:
	for _, o := range s.Objects {
		t := o.Terrain
		if o.Kind != core.KindTerrain || t == nil || t.Drawn == "studio" {
			continue
		}
		p := &teraPart{o: o, lay: make([]two, len(t.Layers))}
		for i, l := range t.Layers {
			ok := false
			if p.lay[i], ok = teraGround(l); !ok {
				continue next
			}
		}
		f, err := core.LoadTerrain(c.dir, t)
		if err != nil {
			continue // (said where it is made)
		}
		p.f = f
		if lo, _ := f.Range(); lo+o.Position[1] < 1 {
			c.problem("warning", o.ID, "%s goes below height 0, where the game's own ground ends: it is drawn the studio's way. scene_raise lifts the whole area", o.Name)
			continue
		}
		if math.Abs(o.Position[0])+f.SizeX()/2 > teraSize*2 || math.Abs(o.Position[2])+f.SizeZ()/2 > teraSize*2 {
			continue // (past the largest of the game's)
		}
		if t.Far() {
			far = append(far, p)
		} else {
			near = append(near, p)
		}
	}
	return append(near, far...)
}

// gameGround makes a zone's terrains its ground in the game's own way, all of them one. False: this one is drawn the
// studio's way.
func (c *compiler) gameGround(s *core.Scene, o *core.Object) bool {
	g := c.grounds[s.ID]
	if s.Zone == nil || c.look.raw == nil || g == nil {
		return false
	}
	if g.teraOf == nil {
		g.teraOf = map[string]bool{}
		parts := c.teraParts(s)
		if len(parts) == 0 {
			return false
		}
		if err := c.teraMake(s, g, parts); err != nil {
			c.problem("warning", o.ID, "%s: drawn the studio's way: %v", o.Name, err)
			return false
		}
		for _, p := range parts {
			g.teraOf[p.o.ID] = true
		}
	}
	return g.teraOf[o.ID]
}

// teraLikes are scenes of the game's of 1000, 2000 and 4000 metres, by how often 500 goes into them halved.
var teraLikes = map[int]string{1: teraLike, 2: "TerrainArc/DesertColossus.tscb", 3: "TerrainArc/HyruleField_02.tscb"}

func (c *compiler) teraMake(s *core.Scene, g *ground, parts []*teraPart) error {
	size, whole := 1, teraSize
	for _, p := range parts {
		for math.Abs(p.o.Position[0])+p.f.SizeX()/2 > whole/2 || math.Abs(p.o.Position[2])+p.f.SizeZ()/2 > whole/2 {
			size, whole = size+1, whole*2
		}
	}
	like, err := c.look.raw(teraLikes[size])
	if err != nil {
		return err
	}
	base, _ := ageOf(s.Map)
	type job struct {
		level, x, z int
		sq          *tera.Square
		h, m        []byte
	}
	var jobs []*job
	var cut func(level, x, z int)
	cut = func(level, x, z int) {
		side := whole / float64(int(1)<<level)
		mx, mz := (float64(x)+.5)*side-whole/2, (float64(z)+.5)*side-whole/2
		jobs = append(jobs, &job{level: level, x: x, z: z, sq: &tera.Square{X: float32(mx / tera.Unit), Z: float32(mz / tera.Unit), Side: float32(side / tera.Unit),
			Name: tera.Name(size, level, x, z), Has: []uint32{tera.HasHeights, tera.HasNormals, tera.HasGrounds, tera.HasShade, tera.HasLight}}})
		// (fine where Link walks, coarser the farther from there)
		far := 1e9
		for _, p := range parts {
			d := math.Hypot(max(0, math.Abs(mx-p.o.Position[0])-p.f.SizeX()/2-side/2), max(0, math.Abs(mz-p.o.Position[2])-p.f.SizeZ()/2-side/2))
			if p.o.Terrain.Far() && len(parts) > 1 {
				continue
			}
			far = min(far, d)
		}
		if side > 126 && (far <= 0 || side > max(125, far)) {
			for i := 0; i < 4; i++ {
				cut(level+1, 2*x+i%2, 2*z+i/2)
			}
		}
	}
	cut(0, 0, 0)
	sort.SliceStable(jobs, func(i, j int) bool {
		if jobs[i].level != jobs[j].level {
			return jobs[i].level < jobs[j].level
		}
		return jobs[i].sq.Name < jobs[j].sq.Name
	})
	const meet = 22.0 // metres in which the land round an area comes to meet it
	var wg sync.WaitGroup
	gate := make(chan struct{}, max(1, runtime.NumCPU()-1))
	for _, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- struct{}{}
			defer func() { <-gate }()
			side := whole / float64(int(1)<<j.level)
			x0, z0 := float64(j.x)*side-whole/2, float64(j.z)*side-whole/2
			h, m := make([]float32, tera.Side*tera.Side), make([]tera.Ground, tera.Side*tera.Side)
			low, high := math.Inf(1), math.Inf(-1)
			for q := 0; q < tera.Side; q++ {
				for p := 0; p < tera.Side; p++ {
					x, z := x0+float64(p-tera.Border)/256*side, z0+float64(q-tera.Border)/256*side
					i := q*tera.Side + p
					v, lies, left := 0.0, func() tera.Ground { return tera.Ground{Of: [4]uint8{teraSteep}, Much: [4]uint8{255}} }, 1.0
					for _, t := range parts {
						d := t.over(x, z)
						if d >= meet {
							continue
						}
						hh, of := t.at(x, z)
						k := left * (1 - rise(0, meet, d))
						v, left = v+k*hh, left-k
						if k > .5+.35*(soft(x, z, 6, 9)-.5) || k >= left && k > .3 {
							lies = of
						}
						if left < 1e-6 {
							break
						}
					}
					h[i] = float32(v)
					low, high = min(low, v), max(high, v)
					m[i] = lies()
				}
			}
			j.sq.Low, j.sq.High = float32(low/tera.Tall), float32(high/tera.Tall)
			j.h, j.m = tera.Heights(h, tera.Pack), tera.Grounds(m, tera.Pack)
		}()
	}
	wg.Wait()
	l := make([]tera.Square, len(jobs))
	for i, j := range jobs {
		l[i] = *j.sq
	}
	b, err := tera.Scene(like, l)
	if err != nil {
		return err
	}
	c.files["romfs/TerrainArc/"+base+".tscb"] = b
	for _, j := range jobs { // (every one of its tiles has its light, as the game's do)
		c.files["romfs/TerrainArc/"+base+"/"+j.sq.Name+".hght"] = j.h
		c.files["romfs/TerrainArc/"+base+"/"+j.sq.Name+".mate"] = j.m
		for _, k := range []string{"child.bake_ao.extm", "child.bake_gi.extm"} {
			c.aliases = append(c.aliases, alias{teraLight + k, "TerrainArc/" + base + "/" + j.sq.Name + "." + k})
		}
	}
	g.tera = base
	return nil
}

// teraMix is what lies at a place.
func teraMix(f *terrain.Field, lay []two, x, z float64) tera.Ground {
	var much [90]float64
	patch := rise(.46, .62, soft(x, z, 17, 5))
	for i, t := range lay {
		w := f.Weight(i, x, z)
		if w <= 0 {
			continue
		}
		b := patch * min(1, 2*t.share)
		much[t.first] += w * (1 - b)
		much[t.second] += w * b
	}
	if k := rise(38, 50, f.Slope(x, z)); k > 0 {
		for i := range much {
			much[i] *= 1 - k
		}
		much[teraSteep] += k * 255
	}
	var g tera.Ground
	var top [4]float64
	sum := 0.0
	for k := range top {
		at := 0
		for i, v := range much {
			if v > much[at] {
				at = i
			}
		}
		if much[at] <= 0 {
			break
		}
		g.Of[k], top[k] = uint8(at), much[at]
		sum += much[at]
		much[at] = 0
	}
	if sum == 0 {
		return tera.Ground{Much: [4]uint8{255}}
	}
	left := 255
	for k := 3; k > 0; k-- {
		v := int(math.Round(top[k]/sum*17)) * 15 // (in steps that pack well)
		g.Much[k] = uint8(v)
		left -= v
	}
	g.Much[0] = uint8(max(left, 0))
	return g
}

// pools are the game's water that Link swims in: planes of ten metres, which a zone gives a body of water each.
var pools = map[string]bool{"Obj_WaterPlane_Field_A_01": true, "Obj_WaterPlane_A_01": true, "FldObj_WaterPlane_A_01": true, "Land_ZoraDomain_WaterPlane_A_01": true, "Land_Kokiri_WaterPlane_A_02": true,
	"Land_Zora_WaterPlane_A_01": true, "Land_Zora_WaterPlane_A_02": true}

// swim makes a plane of water one to swim in: a box below it, down to the lowest ground under it.
func (c *compiler) swim(s *core.Scene, o *core.Object) {
	g := c.grounds[s.ID]
	if g == nil || !pools[o.Actor] {
		return
	}
	layer := zoneFiles(s.Map)[0]
	if o.Layer == "static" {
		layer = zoneFiles(s.Map)[1]
	}
	deep := 30.0
	for _, t := range s.Objects {
		if t.Terrain == nil || t.Terrain.Far() {
			continue
		}
		if f, err := core.LoadTerrain(c.dir, t.Terrain); err == nil {
			lo, _ := f.Range()
			deep = max(4, min(200, o.Position[1]-(lo+t.Position[1])+2))
		}
	}
	g.waters = append(g.waters, phive.Water{At: geom.V3(o.Position), Size: [3]float64{10 * o.Scale[0], deep, 10 * o.Scale[2]}, Turn: o.Rotation[1] * math.Pi / 180, Hash: placeHash(c.p.ID, layer, placeID(s, o.ID, "actor"))})
}
