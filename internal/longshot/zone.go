package longshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
)

// A zone is a map of the project's own. The game finds a map in this way (read out of the game's own files):
//
//   - a row of RSDB/GameBancInfo names it, and Banc/GameBancParam/<map> is its settings: its placements' file, its sky,
//     light, weather and sounds (by the names of the game's own), its size;
//   - Banc/<folder>/<map>_Dynamic and _Static are its placements; those of the actor StartPos are where Link arrives, by
//     name, and Banc/BancBasedResource/StartPos lists them for all maps;
//   - Phive/StaticCompoundBody/<folder>/<map> is all of it that is solid and still, there before Link is;
//   - a door asks for the event Dm_SY_BancChangeGo with the map's name and the start place's. The studio gives each
//     place a door leads to an event of its own, which calls that one.
//
// Everything here is written by the studio: a mod with a zone holds nothing of the game's.

const (
	goEvent   = "Dm_SY_BancChangeGo"
	startName = "Start" // a zone's own arrival: its scene's spawn
	// (the game's name for a map whose solids are in one file, by its hash, as its small stages say it)
	oneCompound = 2165085917
)

// ZoneWay is how a zone's settings are written: the first of ZoneWays the running game took is kept (KeepZoneWay).
type ZoneWay struct {
	Name   string
	Parent bool   // settings over those of the map it is like, as the game's own small stages have them
	Bake   string `json:",omitempty"` // the game's map whose files of baked light stand in for the zone's, which has none
	Nav    string `json:",omitempty"` // the same for its navigation mesh
}

// ZoneWays are the ways there are, the simplest first.
var ZoneWays = []ZoneWay{
	{Name: "settings of its own"},
	{Name: "settings of its own, a small map's baked light", Bake: "Demo_ShootingLocation_Tapestry_ED"},
	{Name: "settings over the like map's", Parent: true},
	{Name: "settings over the like map's, a small map's baked light and paths", Parent: true, Bake: "DinolfosStage", Nav: "DinolfosStage"},
}

func (a *Adapter) zoneWayFile() string { return filepath.Join(a.cacheDir(), "zone-way.json") }

// KeepZoneWay remembers the way the game took.
func (a *Adapter) KeepZoneWay(w ZoneWay) error {
	b, _ := json.Marshal(w)
	if err := os.MkdirAll(a.cacheDir(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(a.zoneWayFile(), b, 0o644)
}

func (a *Adapter) zoneWay() ZoneWay {
	w := ZoneWay{}
	if b, err := os.ReadFile(a.zoneWayFile()); err != nil || json.Unmarshal(b, &w) != nil || w.Name == "" {
		return ZoneWays[0]
	}
	return w
}

// standIns are the files one of the game's small maps lends a zone, as the player's own game has them: aliases, no copy.
func (a *Adapter) standIns(w ZoneWay, m string) (out []alias, err error) {
	if w.Bake == "" && w.Nav == "" {
		return nil, nil
	}
	x, err := a.GameIndex()
	if err != nil {
		return nil, err
	}
	for _, f := range x.Files {
		of := ""
		switch {
		// (the files of baked light are a zone's own: probe.go, scenery.go)
		case w.Nav != "" && strings.HasPrefix(f.Name, "Phive/NavMesh/"+w.Nav+"."):
			of = w.Nav
		default:
			continue
		}
		out = append(out, alias{f.Name, strings.Replace(f.Name, "/"+of, "/"+m, 1)})
	}
	return out, nil
}

type alias struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// ground is what a zone's scene has that is solid and still.
type ground struct {
	placed []phive.Placed
	low    float64
	lit    []litPlace     // what its baked light has a place for
	near   map[[2]int]int // by 50 m cell, which of placed has its loose boxes
	waters []phive.Water
	tera   string          // the game's own kind of ground, by its name (tera.go)
	teraOf map[string]bool // the terrains it is made of
}

func zoneFiles(m string) []string {
	base, _ := ageOf(m)
	return []string{"Banc/" + base + "/" + m + "_Dynamic.bcett.byml.zs", "Banc/" + base + "/" + m + "_Static.bcett.byml.zs"}
}

// placeHash is the id Longshot gives a mod's placement.
func placeHash(mod, file, id string) uint64 {
	h := uint64(0xcbf29ce484222325)
	for _, p := range []string{"longshot content place", mod, file, id} {
		for _, b := range append([]byte(p), 0) {
			h = (h ^ uint64(b)) * 0x100000001b3
		}
	}
	return h
}

func placeID(s *core.Scene, obj, key string) string {
	return "S" + short([]byte(s.ID), []byte(obj), []byte(key))
}

// hold makes faces solid in a zone, in its own space, as the body of the placement key of an object.
func (c *compiler) hold(s *core.Scene, obj, key string, bodies []phive.Body) {
	g := c.grounds[s.ID]
	for _, b := range bodies {
		c.rep.Colliders += len(b.Quads)
		for _, q := range b.Quads {
			for _, p := range q.P {
				g.low = min(g.low, p[1])
			}
		}
	}
	g.placed = append(g.placed, phive.Placed{Hash: placeHash(c.p.ID, zoneFiles(s.Map)[0], placeID(s, obj, key)), Bodies: bodies})
}

// ownGround is a terrain as the zone's own ground, cell for cell what is drawn, with its middle chunk's placement.
func (c *compiler) ownGround(s *core.Scene, o *core.Object, f *terrain.Field, chunks []terrain.Chunk) error {
	by := map[string]*phive.Body{}
	var names []string
	for _, ch := range chunks {
		for _, q := range f.Faces(ch) {
			n := o.Terrain.Layers[q.Layer].Physics
			b := by[n]
			if b == nil {
				sf, err := c.surface(n)
				if err != nil {
					return err
				}
				b = &phive.Body{Surface: sf, Layer: phive.LayerGround}
				by[n], names = b, append(names, n)
			}
			w := phive.Quad{}
			for i, p := range q.P {
				for k := range p {
					w.P[i][k] = p[k] + ch.Mid[k] + o.Position[k]
				}
			}
			b.Quads = append(b.Quads, w)
		}
	}
	sort.Strings(names)
	bodies := make([]phive.Body, len(names))
	for i, n := range names {
		bodies[i] = *by[n]
	}
	c.hold(s, o.ID, middleOf(chunks), bodies)
	return nil
}

// middleOf is the key of a terrain's middle chunk, whose placement the whole ground is solid as.
func middleOf(chunks []terrain.Chunk) string {
	mid, near := 0, math.Inf(1)
	for i, ch := range chunks {
		if r := math.Hypot(ch.Mid[0], ch.Mid[2]); r < near {
			mid, near = i, r
		}
	}
	return "ground" + strconv.Itoa(mid)
}

// solidMesh is a model's faces, placed, as a zone's solid.
func (c *compiler) solidMesh(m *geom.Mesh, pos, deg core.Vec3, physics string) ([]phive.Body, error) {
	sf, err := c.surface(physics)
	if err != nil {
		return nil, err
	}
	b := phive.Body{Surface: sf, Layer: phive.LayerGround}
	at := func(i uint32) (p [3]float64) {
		p = geom.Rotate(geom.V3(deg), m.V[i].P)
		for k := range p {
			p[k] += pos[k]
		}
		return
	}
	had := map[[3]geom.V3]bool{} // (a wall drawn from both sides has each face twice, and is solid once)
	for i := 0; i+2 < len(m.I); i += 3 {
		x, y, z := at(m.I[i]), at(m.I[i+1]), at(m.I[i+2])
		if x == y || y == z || x == z {
			continue
		}
		f := [3]geom.V3{m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P}
		slices.SortFunc(f[:], func(a, b geom.V3) int { return slices.Compare(a[:], b[:]) })
		if had[f] {
			continue
		}
		had[f] = true
		b.Quads = append(b.Quads, phive.Quad{P: [4][3]float64{x, y, z, z}})
	}
	if len(b.Quads) == 0 {
		return nil, fmt.Errorf("it has no faces")
	}
	// (neighbours after one another: a piece of the file holds 255 corners, and is well filled when its faces share them)
	key := func(q phive.Quad) (k [3]int) {
		for a := range k {
			k[a] = int(math.Floor((q.P[0][a] + q.P[1][a] + q.P[2][a]) / 3 / 1.5))
		}
		return
	}
	sort.SliceStable(b.Quads, func(i, j int) bool {
		x, y := key(b.Quads[i]), key(b.Quads[j])
		return x[0] < y[0] || x[0] == y[0] && (x[2] < y[2] || x[2] == y[2] && x[1] < y[1])
	})
	return []phive.Body{b}, nil
}

// solidBox is a box as a zone's solid.
func (c *compiler) solidBox(b geom.Solid, physics string) ([]phive.Body, error) {
	m, err := geom.Shape("box", b.Size, 1)
	if err != nil {
		return nil, err
	}
	// (a shape's origin is the middle of its base)
	d := geom.Rotate(b.Rotation, geom.V3{0, -b.Size[1] / 2, 0})
	return c.solidMesh(m, core.Vec3{b.Center[0] + d[0], b.Center[1] + d[1], b.Center[2] + d[2]}, core.Vec3(b.Rotation), physics)
}

// foliage is all the game plants by itself: grass, small plants and stones on the zone's ground, and its far woods, in
// files the game names by the map's folder, the map and the map's foliage settings.
func (c *compiler) foliage(s *core.Scene, base string, param map[string]any) error {
	set := map[string]any{}
	put := func(kind string, b []byte) {
		if b != nil {
			c.files["romfs/Foliage/Placement/Scene/"+base+"/"+s.Map+"."+s.Map+"."+kind+".flnt.zs"] = phive.Frame(b)
			set["IsEnable"+kind] = true
		}
	}
	put("Turf", c.turf(s))
	most := 0
	for _, o := range s.Objects {
		if o.Kind != core.KindTerrain || o.Terrain == nil || o.Terrain.Far() {
			continue
		}
		gs, any := make([]terrain.Growth, len(o.Terrain.Layers)), false
		for i, l := range o.Terrain.Layers {
			g := terrain.Growth{Plants: l.Plants, Dense: l.Lush, Stones: l.Stones, Rocky: l.Rocky}
			if g.Dense == 0 {
				g.Dense = 0.5
			}
			if g.Rocky == 0 {
				g.Rocky = 0.3
			}
			gs[i], any = g, any || l.Plants != "" || l.Stones != ""
		}
		if !any {
			continue
		}
		f, err := core.LoadTerrain(c.dir, o.Terrain)
		if err != nil {
			continue // (said where the ground itself is made)
		}
		if p, q, n, m := f.Undergrowth([3]float64(o.Position), gs); n+m > most {
			most = n + m
			put("Undergrowth4", p)
			put("Stone", q)
		}
	}
	if s.Zone.Woods != "" {
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(s.Zone.Woods)))
		if err != nil {
			c.problem("error", s.ID, "%s: its far woods: %v", s.Name, err)
		}
		var l []terrain.FarTree
		for _, t := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			w := terrain.FarTree{}
			if _, err := fmt.Sscan(t, &w.At[0], &w.At[1], &w.At[2], &w.Kind, &w.W, &w.H); err == nil {
				l = append(l, w)
			}
		}
		g, _ := terrain.Forest(l)
		put("Forest", g)
	}
	if len(set) == 0 {
		return nil
	}
	for k, v := range map[string]any{"GridSize": terrain.TurfGrid, "LeafShadowMargin": 2.0, "LeafShadowMarginEx": 2.0, "TurfDensity": 200.0, "TurfMinBlades": 12, "TurfRoughness": 0.25} {
		set[k] = v
	}
	param["FoliageScene"] = "Work/Foliage/ResFoliageScene/" + s.Map + ".game__foliage__ResFoliageScene.gyml"
	b, err := phive.WriteTable(set)
	if err != nil {
		return err
	}
	c.files["romfs/Foliage/ResFoliageScene/"+s.Map+".game__foliage__ResFoliageScene.bgyml"] = b
	return nil
}

// turf is the game's grass on a zone's ground: nil when none of its layers grows any. One ground has it, the one with the
// most patches: the file is the map's.
func (c *compiler) turf(s *core.Scene) []byte {
	var best []byte
	most := 0
	for _, o := range s.Objects {
		if o.Kind != core.KindTerrain || o.Terrain == nil || o.Terrain.Far() {
			continue
		}
		gs, any := make([]terrain.Grass, len(o.Terrain.Layers)), false
		for i, l := range o.Terrain.Layers {
			if k, ok := terrain.Grasses[l.Grass]; ok && l.Grass != "" {
				g := terrain.Grass{Kind: k, On: true, Length: l.Length, Dense: l.Dense}
				if g.Length == 0 {
					g.Length = 0.28
				}
				if g.Dense == 0 {
					g.Dense = 1
				}
				gs[i], any = g, true
			}
		}
		if !any {
			continue
		}
		f, err := core.LoadTerrain(c.dir, o.Terrain)
		if err != nil {
			continue // (said where the ground itself is made)
		}
		if b, n := f.Turf([3]float64(o.Position), gs); n > most {
			best, most = b, n
		}
	}
	return best
}

// speck places something that is not seen, to hold what is solid and has no model.
func (c *compiler) speck(s *core.Scene, obj, key string, at core.Vec3) {
	id := c.solid(geom.Bounds(geom.V3{0.02, 0.02, 0.02}), map[string]string{"basecolor": c.flat()}, "none", "")
	c.put(s, obj, key, place{Prop: id, Layer: "dynamic", Position: at, CreateRange: propRange})
}

// post is a solid box with nothing to see: those near each other share one speck, for a wood's posts would else be as
// many things for the game to keep as its trees.
func (c *compiler) post(s *core.Scene, obj, key string, at core.Vec3, bodies []phive.Body) {
	if c.join(s, at, bodies) {
		return
	}
	c.speck(s, obj, key, at)
	c.hold(s, obj, key, bodies)
	c.hosts(s, at)
}

// near50 is the 50 m cell a place is in.
func near50(at core.Vec3) [2]int {
	return [2]int{int(math.Floor(at[0] / 50)), int(math.Floor(at[2] / 50))}
}

// hosts has what is solid about a place join what was held last.
func (c *compiler) hosts(s *core.Scene, at core.Vec3) {
	g := c.grounds[s.ID]
	if g.near == nil {
		g.near = map[[2]int]int{}
	}
	g.near[near50(at)] = len(g.placed) - 1
}

// join adds faces to those held already about the place, if there are any: the game's file has room for 4096 pieces, and
// many small things apart would each take one that is nearly empty.
func (c *compiler) join(s *core.Scene, at core.Vec3, bodies []phive.Body) bool {
	g := c.grounds[s.ID]
	i, ok := g.near[near50(at)]
	if !ok {
		return false
	}
	n := len(g.placed)
	c.hold(s, "", "", bodies)
	more := g.placed[n].Bodies
	g.placed = g.placed[:n]
next:
	for _, b := range more {
		for k := range g.placed[i].Bodies {
			if h := &g.placed[i].Bodies[k]; h.Surface == b.Surface && h.Layer == b.Layer {
				h.Quads = append(h.Quads, b.Quads...)
				continue next
			}
		}
		g.placed[i].Bodies = append(g.placed[i].Bodies, b)
	}
	return true
}

func startPos(name string, hash uint64, at core.Vec3, yaw float64) map[string]any {
	at = round(at)
	return map[string]any{"Gyaml": "StartPos", "Name": name, "Hash": hash, "SRTHash": uint32(hash), "Phive": map[string]any{"Placement": map[string]any{"ID": hash}},
		"Rotate": []any{0.0, yaw * math.Pi / 180, 0.0}, "Translate": []any{at[0], at[1], at[2]}}
}

// zone writes the files that make a scene's map one the game loads.
func (c *compiler) zone(s *core.Scene, spawn core.Vec3) error {
	g := c.grounds[s.ID]
	base, _ := ageOf(s.Map)
	if len(g.placed) == 0 {
		c.problem("warning", s.ID, "%s has nothing to stand on: Link is given a small plate at the spawn. terrain_create, room_build or a shape makes ground", s.Name)
		b, err := c.solidBox(geom.Solid{Center: geom.V3{spawn[0], spawn[1] - 0.6, spawn[2]}, Size: geom.V3{4, 1, 4}}, "Stone")
		if err != nil {
			return err
		}
		c.speck(s, s.ID, "plate", spawn)
		c.hold(s, s.ID, "plate", b)
	}
	like, err := c.like(s.Zone.Like)
	if err != nil {
		return err
	}
	file := "Work/Banc/Scene/" + base + "/" + s.Map + ".bcett.json"
	r := bounds(s.Zone.Reach)
	xyz := func(v float64) map[string]any { return map[string]any{"X": v, "Y": v, "Z": v} }
	param := map[string]any{"AreaIndex": 0, "IsEnableBakeAO": true, "IsEnableBakeLight": true, "IsEnableBakeLightResource": true, "IsEnableBakeTextureLOD": true, "Banc": map[string]any{"Main": file}, "WorldAabbMax": xyz(r), "WorldAabbMin": xyz(-r),
		"SceneShadowSetting": map[string]any{"IsEnableAutoCalcSDShadowAABB": true, "IsEnableStaticDepthShadow": false, "IsEnableStaticLocalDepthShadow": false, "IsEnableFadeStaticDepthShadow": false}}
	// (what it looks and sounds like, by the game's own names; nothing that was made for that map's own ground)
	looks := []string{"EnvSetName", "WorldMgrName", "SoundSceneryName", "RenderingMode", "SceneBakeType", "CloudEnvType", "EnvEffectType", "IsPlayerCameraWideMode"}
	if c.look.zoneWay.Parent {
		looks = nil
		for k, v := range map[string]any{"$parent": "Work/Banc/GameBancParam/" + s.Zone.Like + ".game__banc__GameBancParam.gyml", "BakeUSD": "", "OptimizeChangeBancUnits": []any{}, "EnemyAutoPlacementParams": []any{},
			"TerrainSceneName": "", "StaticCompoundMode": uint32(oneCompound), "VolumeStatsWorldName": "Work/VolumeStats/WorldParam/None.game__vstats__WorldParam.gyml"} {
			param[k] = v
		}
	}
	for _, k := range looks {
		switch v := like[k].(type) {
		case string, bool:
			param[k] = v
		case float64: // (these are hashes)
			param[k] = uint32(v)
		}
	}
	if g.tera != "" {
		param["TerrainSceneName"] = g.tera
		if v, ok := like["TerrainSceneCategoryForBake"].(float64); ok {
			param["TerrainSceneCategoryForBake"] = uint32(v)
		}
	}
	if n, ok := like["WorldMgrName"].(string); ok && slices.ContainsFunc(s.Objects, func(o *core.Object) bool { return o.Terrain != nil && o.Terrain.Far() }) {
		c.hills[n] = true
	}
	param["BaseLocation"] = locationFile(locationOf(s.Map))
	if t, ok := like["WorldMapLocationType"].(float64); ok { // (where on the world map: where the map it is like is)
		param["WorldMapLocationType"] = uint32(t)
	}
	c.light(s, base)
	if err := c.baked(s); err != nil {
		return err
	}
	if err := c.foliage(s, base, param); err != nil {
		return err
	}
	seat := c.seat(s)
	if seat != nil { // (the game goes by the type of the place whose seat on the map screen it has)
		in, err := c.like(seat.Map)
		if err != nil {
			return err
		}
		delete(param, "WorldMapLocationType")
		if t, ok := in["WorldMapLocationType"].(float64); ok {
			param["WorldMapLocationType"] = uint32(t)
		}
		if n, ok := in["AreaIndex"].(float64); ok {
			param["AreaIndex"] = int(n)
		}
	}
	if err := c.placeOf(s, seat); err != nil {
		return err
	}
	if c.look.standIns != nil {
		l, err := c.look.standIns(s.Map)
		if err != nil {
			return err
		}
		c.aliases = append(c.aliases, l...)
	}
	starts := map[string]any{}
	actors := []any{}
	dyn := zoneFiles(s.Map)
	arrive := func(name string, at core.Vec3, yaw float64) uint64 {
		h := placeHash(c.p.ID, dyn[0], "start "+name)
		actors = append(actors, startPos(name, h, at, yaw))
		starts[name] = map[string]any{"at": round(at), "yaw": yaw * math.Pi / 180}
		return h
	}
	first := arrive(startName, spawn, s.Spawn.Yaw)
	for _, o := range s.Objects {
		if o.Kind == core.KindArrival {
			arrive(arrivalName(o), o.Position, o.Rotation[1])
		}
	}
	solid, err := phive.Compound(s.Map, first, g.placed, g.waters)
	if err != nil {
		return err
	}
	c.files["romfs/Phive/StaticCompoundBody/"+base+"/"+s.Map+".Nin_Ounce_NVN2.bphsc.zs"] = phive.Frame(solid)
	for name, v := range map[string]map[string]any{
		"Banc/GameBancParam/" + s.Map + ".game__banc__GameBancParam.bgyml": param,
		dyn[0]: {"Actors": actors, "FilePath": file},
		dyn[1]: {"Actors": []any{}, "FilePath": file, "PhiveHeader": map[string]any{"PlacementGroups": []any{}}},
	} {
		b, err := phive.WriteTable(v)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, ".zs") {
			b = phive.Frame(b)
		}
		c.files["romfs/"+name] = b
	}
	row := map[string]any{"BancMain": file}
	for _, k := range []string{"SoundSceneryName"} {
		if v, ok := like[k].(string); ok {
			row[k] = v
		}
	}
	if err := c.row("GameBancInfo", map[string]any{"op": "add", "key": s.Map, "value": row}); err != nil {
		return err
	}
	names := []string{}
	for n := range starts {
		names = append(names, n)
	}
	sort.Strings(names)
	list := []string{}
	for _, n := range names {
		w := starts[n].(map[string]any)
		list = append(list, fmt.Sprintf(`%s: {"Rot": %s, "Trans": %s}`, js(n), triple(core.Vec3{0, w["yaw"].(float64), 0}), triple(w["at"].(core.Vec3))))
	}
	c.startRows = append(c.startRows, fmt.Sprintf(`{"op": "add", "path": "/%s", "value": {%s}}`, s.Map, strings.Join(list, ", ")))
	c.areaRows = append(c.areaRows, fmt.Sprintf(`{"op": "add", "path": "/%s", "value": {"Dungeon": [], "LargeZone": [], "Zone": [{"LocationName": %q, "PointDataList": []}]}}`, s.Map, locationFile(locationOf(s.Map))))
	return nil
}

func arrivalName(o *core.Object) string { return "At_" + o.ID }

// row adds a row to one of the game's lists.
func (c *compiler) row(table string, op map[string]any) error {
	f, err := c.table(table)
	if err != nil {
		return err
	}
	c.rows[f] = append(c.rows[f], js(op))
	return nil
}

// goTo is the event that takes Link to a start place of a map, made once.
func (c *compiler) goTo(m, start string) (string, error) {
	base, age := ageOf(m)
	name := goEvent + "_" + base
	if age == "adult" {
		name += "A"
	}
	name += "_" + short([]byte(m), []byte(start))[:6]
	if c.known["go "+name] {
		return name, nil
	}
	c.known["go "+name] = true
	flow := "Event/EventFlow/" + name + ".bfevfl.zs"
	c.files["patches/go-"+name+".json"] = []byte(js(map[string]any{"description": "OOT Studio: the way to " + m, "target": flow, "from": "Event/EventFlow/" + goEvent + ".bfevfl.zs", "flow": []any{
		map[string]any{"op": "subflow", "id": "Go", "flowchart": goEvent, "entry": "EntryPoint0",
			"params": map[string]any{"NextBanc": m, "NextStartPos": start, "BootEventName": "", "IsCheckAir": false, "NextStartPosAir": ""}},
		map[string]any{"op": "entry", "id": "Begin", "entry": "EntryPoint0", "to": "Go"},
	}}) + "\n")
	c.rep.Patches++
	if err := c.row("EventSetting", map[string]any{"op": "add", "key": name, "from": goEvent, "set": map[string]any{"/FlowchartFileName": "Work/Event/EventFlow/" + name + ".evfc"}}); err != nil {
		return "", err
	}
	return name, c.row("GameAnalyzedEventInfo", map[string]any{"op": "add", "key": name, "from": goEvent})
}

// finishZones writes the patches of the game's lists the zones and their ways need.
func (c *compiler) finishZones() {
	defer c.sunOverHills()
	put := func(name, target, kind string, ops []string) {
		c.files["patches/"+name+".json"] = []byte("{\"description\": \"OOT Studio: the project's own areas\",\n \"target\": " + js(target) + ",\n " + js(kind) + ": [\n  " + strings.Join(ops, ",\n  ") + "\n ]}\n")
		c.rep.Patches++
	}
	names := []string{}
	for f := range c.rows {
		names = append(names, f)
	}
	sort.Strings(names)
	for _, f := range names {
		put("list-"+strings.SplitN(path.Base(f), ".", 2)[0], f, "rows", c.rows[f])
	}
	if len(c.startRows) > 0 {
		for i, d := range []string{"Banc/BancBasedResource/", "AoC1/Banc/BancBasedResource/"} {
			put(fmt.Sprintf("starts-%d", i), d+"StartPos.byml.zs", "ops", c.startRows)
			put(fmt.Sprintf("areas-%d", i), d+"LocationArea.byml.zs", "ops", c.areaRows)
			if len(c.pageOps) > 0 {
				put(fmt.Sprintf("map-pages-%d", i), d+"MapParam.byml.zs", "ops", c.pageOps)
			}
		}
		if len(c.flagOps) > 0 && c.look.flags != nil {
			if f, err := c.look.flags(); err != nil {
				c.problem("error", "", "the areas' names: %v", err)
			} else {
				put("visited", f, "flags", c.flagOps)
				// (the game finds a place's flag through its list of places, by the hash of the place's name)
				at, err := c.look.visits()
				if err != nil {
					c.problem("error", "", "the areas' maps: %v", err)
				}
				ops := []string{}
				for _, m := range c.visits {
					ops = append(ops, fmt.Sprintf(`{"op": "add", "path": "Data/Struct/%d/DefaultValue/-", "from": "Data/Struct/%d/DefaultValue/0", "set": {"Hash": %d, "Value": %d}}`, at, at, NameHash(locationOf(m)), NameHash(visited(m))))
				}
				put("visited-places", f, "ops", ops)
			}
		}
		if len(c.menuOps) > 0 {
			put("map-menu", mapMenu, "ops", c.menuOps)
			put("map-capture", mapCapture, "ops", c.captureOps)
		}
	}
}

// sunOverHills keeps the sun on the land of zones with hills all round them: the game's fields are open to the horizon, and
// its sun goes as low as 20 degrees, behind such hills; then whole stretches of the land lie in their shadow, grey and flat. So it
// stays higher, and the shadows of the clouds, which do the same wherever they pass, are left out.
func (c *compiler) sunOverHills() {
	names := []string{}
	for n := range c.hills {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := strings.TrimPrefix(strings.TrimSuffix(n, ".gyml")+".bgyml", "Work/")
		if c.look.wmOf == nil {
			return
		}
		has, err := c.look.wmOf(f)
		if err != nil {
			c.problem("warning", "", "the sun over the hills: %v", err)
			continue
		}
		ops := []any{}
		for _, x := range []struct {
			key string
			v   any
			t   string
		}{{"MainLightMinElevation", 34.0, "float"}, {"CloudShadowOnOff", false, "bool"}} {
			op := "add" // (what it has from its parent is not in the file)
			if _, ok := has[x.key]; ok {
				op = "set"
			}
			ops = append(ops, map[string]any{"op": op, "path": x.key, "value": x.v, "type": x.t})
		}
		c.files["patches/sun-"+strings.SplitN(path.Base(f), ".", 2)[0]+".json"] = []byte(js(map[string]any{"description": "OOT Studio: the sun stays over the hills round the project's own areas", "target": f, "ops": ops}) + "\n")
		c.rep.Patches++
	}
}

// turns makes the events that set the game's clock, as the Sun's Song's does: one for each hour, and one that
// leads to the home scene at dawn.
func (c *compiler) turns(d *rtDays, home *core.Scene) error {
	d.Turns, d.Says = map[string]string{}, map[string]string{}
	for _, t := range [][4]string{
		{"slow", "Would you like to {red:slow} the flow of time?", "Yes", "No"}, {"slowed", "The flow of time has {red:slowed}."},
		{"usual", "Would you like to return the flow of time\nto {red:normal}?", "Yes", "No"}, {"usualled", "Time flows at its {red:normal} pace again."},
		{"back", "Would you like to return to the dawn of\nthe {red:First Day}?", "Yes", "No"}, {"late", "There is {red:no time left} to skip ahead to."},
	} {
		n, err := c.says(t[1], t[2], t[3])
		if err != nil {
			return err
		}
		d.Says[t[0]] = n
	}
	act := func(id, actor, name, next string, params map[string]any) map[string]any {
		m := map[string]any{"op": "action", "id": id, "actor": actor, "action": name, "params": params}
		if next != "" {
			m["next"] = next
		}
		return m
	}
	set := func(h int, next string) map[string]any {
		return act("Set", "EventWorldManagerController", "EventTrigger_SetTime", next, map[string]any{"TimeHour": h, "TimeMin": 0})
	}
	made := func(key, name string, flow ...any) error {
		d.Turns[key] = name
		c.files["patches/go-"+name+".json"] = []byte(js(map[string]any{"description": "OOT Studio: the songs of time", "target": "Event/EventFlow/" + name + ".bfevfl.zs", "from": "Event/EventFlow/" + goEvent + ".bfevfl.zs",
			"flow": append(flow, map[string]any{"op": "entry", "id": "Begin", "entry": "EntryPoint0", "to": "Set"})}) + "\n")
		c.rep.Patches++
		if err := c.row("EventSetting", map[string]any{"op": "add", "key": name, "from": goEvent, "set": map[string]any{"/FlowchartFileName": "Work/Event/EventFlow/" + name + ".evfc"}}); err != nil {
			return err
		}
		return c.row("GameAnalyzedEventInfo", map[string]any{"op": "add", "key": name, "from": goEvent})
	}
	for h := range 24 { // (an op's next is one before it)
		if err := made(strconv.Itoa(h), fmt.Sprintf("OotStudio_Time_%02d", h), act("Rest", "EventSystemActor", "EventWait", "", map[string]any{"IsWaitEnd": true, "Frames": 2}),
			act("People", "GameSystemActor", "EventAIScheduleNPCForceWarpToCurrentAnchor", "Rest", map[string]any{"IsWaitEnd": true}), set(h, "People")); err != nil {
			return err
		}
	}
	if home == nil || home.Zone == nil {
		return nil
	}
	return made("back", "OotStudio_Time_Back", map[string]any{"op": "subflow", "id": "Go", "flowchart": goEvent, "entry": "EntryPoint0",
		"params": map[string]any{"NextBanc": home.Map, "NextStartPos": startName, "BootEventName": "", "IsCheckAir": false, "NextStartPosAir": ""}}, set(6, "Go"))
}

// table finds one of the game's lists by its name: the file's own has the game's version in it.
func (a *Adapter) table(name string) (string, error) {
	x, err := a.GameIndex()
	if err != nil {
		return "", err
	}
	for _, f := range x.Files {
		if s, ok := strings.CutPrefix(f.Name, "RSDB/"+name+".Product."); ok && strings.HasSuffix(s, ".rstbl.byml.zs") {
			return f.Name, nil
		}
	}
	return "", core.Errf("engine_failed", "the game has no list %s", name)
}

// flagList is the file of the game's flags.
func (a *Adapter) flagList() (string, error) {
	x, err := a.GameIndex()
	if err != nil {
		return "", err
	}
	for _, f := range x.Files {
		if strings.HasPrefix(f.Name, "GameData/GameDataList.Product.") && strings.HasSuffix(f.Name, ".byml.zs") {
			return f.Name, nil
		}
	}
	return "", core.Errf("engine_failed", "the game has no list of flags")
}

// visits is where the list of the places Link has visited is among the flag file's structs.
func (a *Adapter) visits(ctx context.Context) (int, error) {
	f, err := a.flagList()
	if err != nil {
		return 0, err
	}
	v, err := a.DataRead(ctx, strings.TrimSuffix(f, ".zs"))
	if err != nil {
		return 0, err
	}
	m, _ := v.(map[string]any)
	d, _ := m["Data"].(map[string]any)
	l, _ := d["Struct"].([]any)
	for i, x := range l {
		e, _ := x.(map[string]any)
		if h, ok := e["Hash"].(float64); ok && uint32(h) == NameHash("IsVisitLocation") {
			if of, _ := e["DefaultValue"].([]any); len(of) > 0 {
				return i, nil
			}
		}
	}
	return 0, core.Errf("engine_failed", "the game's list of visited places is not as the studio knows it")
}

// like reads the settings of one of the game's maps, with those it takes from another.
func (a *Adapter) like(ctx context.Context, name string) (map[string]any, error) {
	out := map[string]any{}
	for n := 0; name != "" && n < 6; n++ {
		if name != path.Base(name) {
			return nil, core.Errf("bad_argument", "%q is no map's name", name)
		}
		v, err := a.DataRead(ctx, "Banc/GameBancParam/"+name+".game__banc__GameBancParam.bgyml")
		if err != nil {
			return nil, core.Errf("not_found", "the settings of the game's map %s: %v", name, err).WithHint("map_list names them")
		}
		d, _ := v.(map[string]any)
		for k, w := range d {
			if _, ok := out[k]; !ok {
				out[k] = w
			}
		}
		p, _ := d["$parent"].(string)
		name = strings.SplitN(path.Base(p), ".", 2)[0]
		if p == "" {
			break
		}
	}
	return out, nil
}

// Arrivals reads the start places of one of the game's maps.
func (a *Adapter) Arrivals(ctx context.Context, name string) ([]core.Arrival, error) {
	v, err := a.DataRead(ctx, "Banc/BancBasedResource/StartPos.byml.zs")
	if err != nil {
		return nil, err
	}
	all, _ := v.(map[string]any)
	m, ok := all[name].(map[string]any)
	if !ok {
		return nil, core.Errf("not_found", "the game names no start places for %s", name).WithHint("map_list names its maps")
	}
	out := []core.Arrival{}
	for n, w := range m {
		d, _ := w.(map[string]any)
		p := core.Arrival{Name: n}
		if l, _ := d["Trans"].([]any); len(l) == 3 {
			for i := range l {
				p.Position[i], _ = l[i].(float64)
			}
		}
		if l, _ := d["Rot"].([]any); len(l) == 3 {
			var r core.Vec3
			for i := range l {
				r[i], _ = l[i].(float64)
			}
			// (the game often writes a turn past a quarter as three half turns)
			if p.Yaw = r[1] * 180 / math.Pi; math.Abs(r[0]) > 3 {
				p.Yaw = 180 - p.Yaw
			}
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// ZoneParts are what a zone adds to the game, each of which a test can leave out (OnlyZoneParts). The lists have
// narrower forms for finding out what of one the game does not take: "starts base" and "starts add-on" patch one of the
// game's two copies, "starts rewritten" changes one of the game's own entries and adds none. "map settings", "map scene"
// and "map solids" are the three kinds of map file.
var ZoneParts = []string{"map files", "placements", "map list", "events", "starts", "areas"}

// OnlyZoneParts makes the next playtests hold only these of a zone's parts; nil gives all again.
func (a *Adapter) OnlyZoneParts(parts []string) {
	if parts == nil {
		a.extra = nil
		return
	}
	on := map[string]bool{}
	for _, p := range parts {
		on[p] = true
	}
	const own = "DinolfosStage"
	a.extra = func(files map[string][]byte) error {
		keep := func(f string) bool {
			switch {
			case strings.HasPrefix(f, "romfs/Banc/GameBancParam/"):
				return on["map files"] || on["map settings"]
			case strings.HasPrefix(f, "romfs/Banc/"):
				return on["map files"] || on["map scene"]
			case strings.HasPrefix(f, "romfs/Phive/StaticCompoundBody/"):
				return on["map files"] || on["map solids"]
			case f == "patches/list-GameBancInfo.json":
				return on["map list"] || on["map list rewritten"] || on["map list copy"]
			case strings.HasPrefix(f, "patches/go-"), strings.HasPrefix(f, "patches/list-"):
				return on["events"]
			case strings.HasPrefix(f, "patches/starts-"), strings.HasPrefix(f, "patches/areas-"):
				kind := f[len("patches/") : len("patches/")+strings.IndexByte(f[len("patches/"):], '-')]
				return on[kind] || on[kind+" rewritten"] || on[kind+" base"] && strings.HasSuffix(f, "-0.json") || on[kind+" add-on"] && strings.HasSuffix(f, "-1.json")
			}
			return true
		}
		for f := range files {
			if !keep(f) {
				delete(files, f)
			}
		}
		// (the forms that change an entry of the game's instead)
		instead := func(f, kind string, ops ...any) error {
			var d map[string]any
			if files[f] == nil {
				return nil
			}
			if err := json.Unmarshal(files[f], &d); err != nil {
				return err
			}
			d[kind] = ops
			files[f] = []byte(js(d))
			return nil
		}
		var err error
		if on["map list rewritten"] {
			err = errors.Join(err, instead("patches/list-GameBancInfo.json", "rows", map[string]any{"op": "set", "key": own, "path": "IsEnabledTimeSound", "value": false}))
		}
		if on["map list copy"] {
			err = errors.Join(err, instead("patches/list-GameBancInfo.json", "rows", map[string]any{"op": "add", "key": "DinolfosStage_2", "from": own}))
		}
		for _, n := range []string{"0", "1"} {
			if on["starts rewritten"] {
				err = errors.Join(err, instead("patches/starts-"+n+".json", "ops", map[string]any{"op": "set", "path": "/" + own + "/" + own + "/Trans/1", "value": 70.8}))
			}
			if on["areas rewritten"] {
				err = errors.Join(err, instead("patches/areas-"+n+".json", "ops", map[string]any{"op": "set", "path": "/" + own + "/Zone", "value": []any{}}))
			}
		}
		if err != nil || on["placements"] && on["map files"] {
			return err
		}
		var d map[string]any
		if err := json.Unmarshal(files["data/content.json"], &d); err != nil {
			return err
		}
		left := []any{}
		l, _ := d["places"].([]any)
		for _, x := range l {
			if m, _ := x.(map[string]any); m != nil && !strings.HasPrefix(fmt.Sprint(m["map"]), "Zn") {
				left = append(left, x)
			}
		}
		d["places"] = left
		files["data/content.json"] = []byte(js(d))
		return nil
	}
}
