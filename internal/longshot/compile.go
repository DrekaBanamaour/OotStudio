package longshot

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ootstudio/internal/chart"
	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
)

//go:embed runtime/content.ts
var contentTS []byte

//go:embed runtime/main.ts
var mainTS []byte

//go:embed runtime/music.ts
var musicTS []byte

//go:embed runtime/title.ts
var titleTS []byte

//go:embed runtime/story.ts
var storyTS []byte

//go:embed runtime/songs.ts
var songsTS []byte

//go:embed runtime/gear.ts
var gearTS []byte

//go:embed runtime/live.ts
var liveTS []byte

//go:embed runtime/pass.ts
var passTS []byte

//go:embed runtime/film.ts
var filmTS []byte

//go:embed runtime/sky.ts
var skyTS []byte

//go:embed runtime/ask.ts
var askTS []byte

//go:embed runtime/days.ts
var daysTS []byte

//go:embed runtime/art/*.png
var artFS embed.FS

// rtSky is a thing in an area's sky, as the runtime hangs it.
type rtSky struct {
	Map string `json:"map"`
	*core.SkyThing
}
type rtDays struct {
	Maps  []string          `json:"maps"`
	Turns map[string]string `json:"turns,omitempty"` // the events that set the clock: by the hour, and back
	Says  map[string]string `json:"says,omitempty"`  // and those that ask and tell, in the game's own window
	*core.Days
}

type prop struct {
	ID        string            `json:"id"`
	Mesh      string            `json:"mesh,omitempty"`
	Textures  map[string]string `json:"textures,omitempty"`
	Worn      *worn             `json:"worn,omitempty"` // in place of textures: fast.go
	Collision string            `json:"collision"`
	Material  string            `json:"material,omitempty"`
}

// solids is an actor of nothing but collision: a copy of the game's own plain solid object with its box shrunk away and
// sloped solids in its place.
type solids struct {
	ID         string         `json:"id"`
	From       string         `json:"from"`
	Mesh       map[string]any `json:"mesh,omitempty"`
	Remove     []string       `json:"remove,omitempty"`
	Components map[string]any `json:"components,omitempty"`
	Skin       map[string]any `json:"skin,omitempty"`
}
type place struct {
	ID          string         `json:"id"`
	Map         string         `json:"map"`
	Age         string         `json:"age"`
	Layer       string         `json:"layer"`
	Actor       string         `json:"actor,omitempty"`
	Prop        string         `json:"prop,omitempty"`
	Position    core.Vec3      `json:"position"`
	Rotation    core.Vec3      `json:"rotation"`
	Scale       *core.Vec3     `json:"scale,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
	CreateRange float64        `json:"createRange,omitempty"`
	Bakeable    bool           `json:"bakeable,omitempty"` // it has a place in its map's baked light
}
type rtWarp struct {
	ID       string    `json:"id"`
	Position core.Vec3 `json:"position"`
	Yaw      float64   `json:"yaw"`
	Size     core.Vec3 `json:"size"`
	Scene    string    `json:"scene,omitempty"`
	Map      string    `json:"map,omitempty"`
	Go       string    `json:"go,omitempty"` // the event that leads there
}

// rtSong is a song as the runtime listens for it.
type rtSong struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Notes  []string `json:"notes"`
	Scenes []string `json:"scenes"`
	Does   string   `json:"does"`
	Scene  string   `json:"scene,omitempty"`
	Map    string   `json:"map,omitempty"`
	Go     string   `json:"go,omitempty"`
	Event  string   `json:"event,omitempty"`
	Glow   string   `json:"glow,omitempty"` // the colour of its particles
	Text   string   `json:"text,omitempty"`
	Time   string   `json:"time,omitempty"`
	Film   string   `json:"film,omitempty"`
	Seat   string   `json:"seat,omitempty"` // the song of the game's whose place it has, as songPlayed names it
}

// noteButton is the button of the game's controller that plays each note.
var noteButton = map[string]string{"a": "l", "down": "r", "right": "a", "left": "y", "up": "x"}

type rtSpawn struct {
	Position core.Vec3 `json:"position"`
	Yaw      float64   `json:"yaw"`
}
type rtScene struct {
	ID    string   `json:"id"`
	Map   string   `json:"map"`
	Age   *string  `json:"age"`
	Spawn *rtSpawn `json:"spawn"`
	Warps []rtWarp `json:"warps"`
	Go    string   `json:"go,omitempty"`  // a zone's: the event that leads there
	Low   *float64 `json:"low,omitempty"` // a zone's: below this Link has fallen out of it
}

// how much farther than the base prop a studio solid is made: a room's far wall is part of the view.
const propRange = 400

// look is what a compile asks of the player's game.
type look struct {
	slow    bool                                      // leave the packing of pictures to Longshot
	raw     func(name string) ([]byte, error)         // one of the game's files as it is, unpacked
	texture func(name string) (string, error)         // a file of one of the game's textures
	surface func(name string) (phive.Surface, error)  // what a physics material is in a collision file
	way     Way                                       // how a terrain's mesh is made solid
	table   func(name string) (string, error)         // the file of one of the game's lists
	flags   func() (string, error)                    // the file of its flags
	wmOf    func(file string) (map[string]any, error) // the light settings in a file of the game's
	like    func(m string) (map[string]any, error)    // the settings of one of the game's maps

	worn     func(actor string) (*wornLook, error) // the parts of a thing's model
	slots    func() (map[string]string, error)     // the pause menu's lists, by what is in them
	zoneWay  ZoneWay
	visits   func() (int, error)                                                    // where the game's list of visited places is
	chart    func(s *core.Scene) (*chart.Area, core.ChartView, error)               // a scene's map and what it shows
	mapLists func() (menus, captures int, err error)                                // how many places the game's map screen has
	scenery  func(actor string) (*scenery, error)                                   // one of the game's models, for a zone to light and make solid
	standIns func(m string) ([]alias, error)                                        // what the game's maps lend a zone
	ui       func(u *core.UILook, noLogo bool, w *world) (map[string][]byte, error) // the game's menus in other colours, and the title without its logo
}

type compiler struct {
	p      *core.Project
	dir    string // the project's
	files  map[string][]byte
	props  []prop
	solids []solids
	look
	release bool
	known   map[string]bool
	places  []place
	patches map[string][]string // map file to placement ops
	rep     *core.BuildReport
	maps    map[string]core.MapInfo
	n       int

	areas               []areaMusic         // the zones' own music
	grounds             map[string]*ground  // the zones', by scene
	rows                map[string][]string // rows added to the game's lists, by file
	startRows, areaRows []string
	aliases             []alias
	tunes               []map[string]any // sounds in place of streams of the game's
	notes               []note           // texts in the game's message files
	menuOps, captureOps []string         // the zones' places on the map screen
	pageOps, flagOps    []string
	hills               map[string]bool    // the light settings of the zones with far hills
	visits              []string           // the zones' maps, for the game's list of places visited
	used                map[string]bool    // the places the project's scenes are in, by their maps' name without the age
	dressed             map[string]dressed // the materials made already
	coated              map[string][]coat  // the game's scenery in the studio's materials, by its name
	gears               any                // the items, for what they name
	seats               int                // how many of mapSeats are taken or passed over

	noLogo bool                // the title screen without the game's logo
	world  *world              // the project's map of the world
	loose  map[string]bool     // the objects events take away or bring, by id: each solid by itself
	parts  map[string][]rtPart // what each of them is made of in the map
	music  map[string]any      // a sound in place of one of the game's
	talks  []talk              // texts in the game's own window
	told   map[string]bool     // the imports a release was refused for
}

// way is the event that leads where a warp does, when the engine's own travel cannot take Link there.
func (c *compiler) way(w *core.Warp, to *core.Scene) (string, error) {
	switch {
	case to != nil && to.Zone != nil:
		start := startName
		if w.Arrival != "" {
			a := to.Object(w.Arrival)
			if a == nil {
				return "", fmt.Errorf("it leads to an arrival of %s that is gone", to.Name)
			}
			start = arrivalName(a)
		}
		return c.goTo(to.Map, start)
	case to == nil && w.Arrival != "":
		return c.goTo(w.Map, w.Arrival)
	}
	return "", nil
}

func (c *compiler) problem(sev, obj, f string, a ...any) {
	c.rep.Problems = append(c.rep.Problems, core.Problem{Severity: sev, Message: fmt.Sprintf(f, a...), Object: obj})
}

func short(b ...[]byte) string {
	h := sha256.New()
	for _, x := range b {
		h.Write(x)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:12]
}

// textures writes a material's images once and gives their paths.
func (c *compiler) textures(m *core.Material) (map[string]string, error) {
	t, ok := c.dressed[m.ID]
	if !ok {
		t.art, t.err = c.art(m)
		c.dressed[m.ID] = t
	}
	if t.err != nil {
		return nil, t.err
	}
	out := map[string]string{}
	for k, b := range t.art {
		if b != nil {
			f := "surfaces/" + short(b) + ".png"
			c.files[f], out[k] = b, f
		}
	}
	return out, nil
}

type dressed struct {
	art map[string][]byte
	err error
}

// wardrobe makes the images of the materials the scenes wear, on all cores: each takes a good part of a second, and
// each is made once a build however many objects wear it.
func (c *compiler) wardrobe(scenes []*core.Scene) {
	c.dressed = map[string]dressed{}
	want := map[string]*core.Material{}
	add := func(id string) {
		if m := c.p.Material(id); m != nil {
			want[id] = m
		}
	}
	for _, s := range scenes {
		if !s.Enabled {
			continue
		}
		for _, o := range s.Objects {
			add(o.Material)
			if o.Terrain != nil {
				for _, l := range o.Terrain.Layers {
					add(l.Material)
				}
			}
		}
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	gate := make(chan struct{}, runtime.NumCPU())
	for id, m := range want {
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- struct{}{}
			defer func() { <-gate }()
			a, err := c.art(m)
			mu.Lock()
			c.dressed[id] = dressed{a, err}
			mu.Unlock()
		}()
	}
	wg.Wait()
}

// art makes a material's images. It changes nothing, so several are made at once.
func (c *compiler) art(m *core.Material) (map[string][]byte, error) {
	tint, err := geom.Color(m.Color)
	if err != nil {
		return nil, err
	}
	base, nrm, rgh := geom.Textures(m.Pattern, tint, m.Roughness)
	if m.Pattern == "image" {
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(m.Image)))
		if err != nil {
			return nil, err
		}
		if base, err = geom.Tint(b, tint); err != nil {
			return nil, err
		}
		nrm, rgh = nil, geom.Flat(m.Roughness)
	}
	if m.Pattern == "game" {
		if c.release {
			return nil, fmt.Errorf("it wears the game's own texture, which stays on this PC: give it one of your own to make a mod others can install")
		}
		read := func(suffix string) ([]byte, error) {
			p, err := c.texture(m.Texture + suffix)
			if err != nil {
				return nil, err
			}
			return os.ReadFile(p)
		}
		b, err := read("_Alb")
		if err != nil {
			return nil, err
		}
		if base, err = geom.Tint(b, tint); err != nil {
			return nil, err
		}
		nrm, rgh = nil, geom.Flat(m.Roughness)
		if b, err := read("_Nrm"); err == nil { // (it holds x and y alone)
			if nrm, err = geom.Relief(b); err != nil {
				nrm = nil
			}
		}
		if b, err := read("_Rgh"); err == nil {
			rgh = b
		}
		if m.Over > 0 && m.Image != "" {
			paint, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(m.Image)))
			if err != nil {
				return nil, err
			}
			if base, err = geom.Paint(paint, base, m.Over); err != nil {
				return nil, err
			}
			nrm, rgh = geom.Repeat(nrm, m.Over), geom.Repeat(rgh, m.Over)
		}
	}
	out := map[string][]byte{"basecolor": base, "normal": nrm, "roughness": rgh}
	if m.Metallic > 0 {
		out["metallic"] = geom.Flat(m.Metallic)
	}
	return out, nil
}

// solid makes (or finds) the prop of a mesh, its textures and its collision.
func (c *compiler) solid(mesh *geom.Mesh, tex map[string]string, collision, physics string) string {
	b := mesh.Encode()
	f := "meshes/" + short(b) + ".lsmesh"
	c.files[f] = b
	t, _ := json.Marshal(tex)
	if collision == "none" {
		physics = ""
	}
	id := "P" + short(b, t, []byte(collision), []byte(physics))
	if !c.known[id] {
		c.known[id] = true
		c.props = append(c.props, prop{ID: id, Mesh: f, Textures: tex, Collision: collision, Material: physics})
	}
	return id
}

func round(v core.Vec3) core.Vec3 {
	for i := range v {
		v[i] = math.Round(v[i]*1e5) / 1e5
		if v[i] == 0 { // (no -0, which the game's reader takes for another kind of number)
			v[i] = 0
		}
	}
	return v
}

// put places an actor or a prop in a scene's map.
func (c *compiler) put(s *core.Scene, obj, key string, l place) {
	mi, ok := c.maps[s.Map]
	if !ok {
		return // (said once for the scene)
	}
	l.Position, l.Rotation = round(l.Position), round(l.Rotation)
	c.n++
	c.rep.Placed++
	l.ID = placeID(s, obj, key)
	if c.loose[obj] {
		n := l.Actor
		if l.Prop != "" {
			n = ":" + l.Prop
		}
		c.parts[obj] = append(c.parts[obj], rtPart{n, l.Position, l.Rotation})
	}
	base, age := ageOf(s.Map)
	want := fmt.Sprintf("Banc/%s/%s_%s_%s.bcett.byml.zs", base, base, title(age), title(l.Layer))
	for _, f := range mi.Files {
		if age != "" && f == want {
			l.Map, l.Age = base, age
			c.places = append(c.places, l)
			return
		}
	}
	c.problem("error", obj, "%s keeps its placements in no file content.place reaches (%s): host the scene on a _Child or _Adult map", s.Map, strings.Join(mi.Files, ", "))
}

func title(s string) string {
	if s == "" {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ageOf splits a map's name: KokiriForest_Child is KokiriForest, child.
func ageOf(m string) (base, age string) {
	for _, a := range []string{"Child", "Adult"} {
		if b, ok := strings.CutSuffix(m, "_"+a); ok {
			return b, strings.ToLower(a)
		}
	}
	return m, ""
}

func (c *compiler) object(s *core.Scene, o *core.Object) {
	pos, deg := geom.V3(o.Position), geom.V3(o.Rotation)
	prop := func(key, id string) {
		c.put(s, o.ID, key, place{Prop: id, Layer: "dynamic", Position: o.Position, Rotation: o.Rotation, CreateRange: propRange})
	}
	// (what an event takes away carries its own solid, as in a map of the game's: a zone's ground stays as it is)
	zone := s.Zone != nil && !c.loose[o.ID]
	box := func(i int, b geom.Solid) {
		w := geom.Place(b, pos, deg)
		if zone {
			key := "collider" + strconv.Itoa(i)
			h, err := c.solidBox(w, o.Physics)
			if err != nil {
				c.problem("error", o.ID, "%s: its collision: %v", o.Name, err)
				return
			}
			c.post(s, o.ID, key, core.Vec3(w.Center), h)
			return
		}
		c.rep.Colliders++
		id := c.solid(geom.Bounds(b.Size), map[string]string{"basecolor": c.flat()}, "box", o.Physics)
		c.put(s, o.ID, "collider"+strconv.Itoa(i), place{Prop: id, Layer: "dynamic", Position: core.Vec3(w.Center), Rotation: core.Vec3(w.Rotation), CreateRange: propRange})
	}
	// (in a zone a model's own faces are solid, not boxes near them)
	exact := func(m *geom.Mesh) {
		h, err := c.solidMesh(m.Simple(solidMost), o.Position, o.Rotation, o.Physics)
		if err != nil {
			c.problem("error", o.ID, "%s: its collision: %v", o.Name, err)
			return
		}
		if !c.join(s, o.Position, h) {
			c.hold(s, o.ID, "body", h)
			c.hosts(s, o.Position)
		}
	}
	size := geom.V3{o.Size[0] * o.Scale[0], o.Size[1] * o.Scale[1], o.Size[2] * o.Scale[2]}
	switch o.Kind {
	case core.KindTerrain:
		c.terrain(s, o)
	case core.KindActor:
		l := place{Actor: o.Actor, Layer: o.Layer, Position: o.Position, Rotation: o.Rotation, Params: o.Params, CreateRange: o.CreateRange}
		if o.Scale != (core.Vec3{1, 1, 1}) {
			sc := round(o.Scale)
			l.Scale = &sc
		}
		if s.Zone != nil {
			c.swim(s, o)
			var done bool
			if l.Bakeable, done = c.furnish(s, o, !zone); done {
				return
			}
		}
		if s.Zone != nil {
			if a := c.steady(o.Actor); a != "" {
				l.Actor, l.Prop = "", a
			}
		}
		c.put(s, o.ID, "actor", l)
	case core.KindCollision:
		box(0, geom.Solid{Center: geom.V3{0, size[1] / 2, 0}, Size: size})
	case core.KindShape:
		m := c.p.Material(o.Material)
		if m == nil {
			c.problem("error", o.ID, "%s has no material", o.Name)
			return
		}
		mesh, err := geom.Shape(o.Shape, size, m.TileSize)
		if err != nil {
			c.problem("error", o.ID, "%s: %v", o.Name, err)
			return
		}
		tex, err := c.textures(m)
		if err != nil {
			c.problem("error", o.ID, "material %s: %v", m.ID, err)
			return
		}
		if zone && o.Collision == "auto" {
			prop("body", c.solid(mesh, tex, "none", ""))
			exact(mesh)
			return
		}
		own := o.Collision == "box" || o.Collision == "auto" && (o.Shape == "box" || o.Shape == "plane")
		col := "none"
		if own && zone {
			box(0, geom.Solid{Center: geom.V3{0, size[1] / 2, 0}, Size: size})
		} else if own {
			col = "box"
		}
		prop("body", c.solid(mesh, tex, col, o.Physics))
		if o.Collision == "auto" && !own {
			for i, b := range geom.ShapeSolids(o.Shape, size) {
				box(i, b)
			}
		}
		c.custom(o, box)
	case core.KindMesh:
		a := c.p.Mesh(o.Mesh)
		if a == nil {
			c.problem("error", o.ID, "%s: its model is gone from the project", o.Name)
			return
		}
		if (a.Origin != nil || c.ofGame(a)) && c.release {
			if !c.told[a.Origin.Import] {
				c.told[a.Origin.Import] = true
				c.problem("error", o.ID, "%s comes out of %s, which stays on this PC: it plays in your playtests, and a mod others can install needs a model of your own in its place", o.Name, a.Source)
			}
			return
		}
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(a.File)))
		var mesh *geom.Mesh
		if err == nil {
			mesh, err = geom.Decode(b)
		}
		if err != nil {
			c.problem("error", o.ID, "%s: %v", a.File, err)
			return
		}
		if o.Scale != (core.Vec3{1, 1, 1}) {
			mesh = mesh.Scaled(geom.V3(o.Scale))
		}
		if a.Origin != nil && a.Origin.Solid != "" { // (solid and never seen)
			if !zone {
				c.problem("warning", o.ID, "%s is solid in an area of its own alone: here Link walks through it", o.Name)
				return
			}
			if o.Collision != "none" {
				c.speck(s, o.ID, "body", o.Position)
				exact(mesh)
			}
			return
		}
		tex := map[string]string{}
		if m := c.p.Material(o.Material); m != nil {
			tex, err = c.textures(m)
		} else {
			b, e := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(a.Texture)))
			err = e
			if e == nil {
				f := "surfaces/" + short(b) + ".png"
				c.files[f], tex["basecolor"] = b, f
			}
			for k, n := range map[string]string{"normal": a.Normal, "roughness": a.Rough} {
				if n == "" || err != nil {
					continue
				}
				if b, err = os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(n))); err == nil {
					f := "surfaces/" + short(b) + ".png"
					c.files[f], tex[k] = b, f
				}
			}
		}
		if err != nil {
			c.problem("error", o.ID, "%s: %v", o.Name, err)
			return
		}
		if zone && o.Collision == "auto" && len(a.Colliders) == 0 {
			for i, m := range mesh.Split() {
				key := "body"
				if i > 0 {
					key += strconv.Itoa(i)
				}
				prop(key, c.solid(m, tex, "none", ""))
			}
			exact(mesh)
			return
		}
		col := "none"
		if zone && o.Collision == "box" {
			lo, hi := mesh.Box()
			box(0, geom.Solid{Center: geom.V3{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}, Size: geom.V3{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}})
		} else if o.Collision == "box" || o.Collision == "auto" && len(a.Colliders) == 0 {
			col = "box"
		}
		for i, m := range mesh.Split() {
			key := "body"
			if i > 0 {
				key += strconv.Itoa(i)
			}
			prop(key, c.solid(m, tex, col, o.Physics))
		}
		if o.Collision == "auto" {
			for i, k := range a.Colliders {
				box(i, scaled(k, o.Scale))
			}
		}
		c.custom(o, box)
	}
}

func scaled(k core.Collider, by core.Vec3) geom.Solid {
	s := geom.Solid{Center: geom.V3(k.Position), Rotation: geom.V3(k.Rotation), Size: geom.V3(k.Size)}
	for i := range by {
		s.Center[i] *= by[i]
		s.Size[i] *= by[i] // (exact for boxes along the axes, near for turned ones)
	}
	return s
}

func (c *compiler) custom(o *core.Object, box func(int, geom.Solid)) {
	if o.Collision == "custom" {
		for i, k := range o.Colliders {
			box(i, scaled(k, o.Scale))
		}
	}
}

func (c *compiler) flat() string {
	b := geom.Flat(0.5)
	f := "surfaces/" + short(b) + ".png"
	c.files[f] = b
	return f
}

// fl writes a float the game's reader keeps a float.
func fl(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 32)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	if s == "-0.0" {
		s = "0.0"
	}
	return s
}
func triple(v core.Vec3) string { return "[" + fl(v[0]) + ", " + fl(v[1]) + ", " + fl(v[2]) + "]" }
func js(v any) string {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(v)
	return strings.TrimSpace(b.String())
}

func (c *compiler) override(s *core.Scene, id string, o *core.Override) {
	file := ""
	for _, f := range c.maps[s.Map].Files {
		if strings.HasSuffix(strings.ToLower(f), "_"+o.Layer+".bcett.byml.zs") {
			file = f
		}
	}
	if file == "" {
		c.problem("error", id, "%s has no %s placements file", s.Map, o.Layer)
		return
	}
	put := func(path, value string) {
		c.patches[file] = append(c.patches[file], fmt.Sprintf(`{"op": "set", "hash": "%s", "path": "%s", "value": %s}`, id, path, value))
	}
	c.rep.Changes++
	if o.Removed {
		c.patches[file] = append(c.patches[file], fmt.Sprintf(`{"op": "remove", "hash": "%s"}`, id))
		return
	}
	if o.Position != nil {
		put("Translate", triple(*o.Position))
	}
	if o.Rotation != nil {
		r := *o.Rotation
		for i := range r {
			r[i] *= math.Pi / 180
		}
		put("Rotate", triple(r))
	}
	if o.Scale != nil {
		put("Scale", triple(*o.Scale))
	}
	if o.Replace != "" {
		put("Gyaml", js(o.Replace))
	}
	keys := []string{}
	for k := range o.Params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		put("Dynamic/"+strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1"), js(o.Params[k]))
	}
}

// compile makes the mod's files. maps are the game's, by name.
func compile(p *core.Project, scenes []*core.Scene, projectDir string, maps map[string]core.MapInfo, start string, release bool, ask look) (map[string][]byte, *core.BuildReport) {
	of := maps
	maps = map[string]core.MapInfo{}
	for k, m := range of {
		maps[k] = m
	}
	for _, s := range scenes {
		if s.Zone != nil {
			base, _ := ageOf(s.Map)
			maps[s.Map] = core.MapInfo{Name: s.Map, Folder: base, Files: zoneFiles(s.Map)}
		}
	}
	used := map[string]bool{}
	for _, s := range scenes {
		base, _ := ageOf(s.Map)
		used[base] = true
	}
	c := &compiler{p: p, used: used, dir: projectDir, look: ask, release: release, files: map[string][]byte{}, known: map[string]bool{}, told: map[string]bool{}, patches: map[string][]string{}, maps: maps,
		grounds: map[string]*ground{}, parts: map[string][]rtPart{}, rows: map[string][]string{}, hills: map[string]bool{},
		rep: &core.BuildReport{Problems: []core.Problem{}}}
	c.world = c.worldOf(p, release)
	began := time.Now()
	lap := func(what string) {
		log.Printf("build: %s in %.1f s", what, time.Since(began).Seconds())
		began = time.Now()
	}
	c.wardrobe(scenes)
	lap("materials")
	rt := struct {
		Scenes []rtScene         `json:"scenes"`
		Start  *string           `json:"start"`
		Songs  []rtSong          `json:"songs,omitempty"`
		Quiet  []string          `json:"quiet,omitempty"`
		Known  []string          `json:"known,omitempty"` // the melodies Link has for the project's songs
		Kit    *rtKit            `json:"kit,omitempty"`
		Gear   []rtGear          `json:"gear,omitempty"`
		Own    map[string]string `json:"own,omitempty"`
		Seen   []string          `json:"seen,omitempty"`
		*rtStory
		Title *core.Title `json:"title,omitempty"`
		Music []areaMusic `json:"music,omitempty"`
		Sky   []rtSky     `json:"sky,omitempty"`
		Days  *rtDays     `json:"days,omitempty"`
	}{Scenes: []rtScene{}}
	if start != "" && !release {
		rt.Start = &start
	}
	warps := false
	on := map[string]*core.Scene{}
	for _, s := range scenes {
		if s.Enabled {
			on[s.ID] = s
		}
	}
	c.loose = looseThings(p)
	for _, s := range scenes {
		if !s.Enabled {
			continue
		}
		if _, ok := maps[s.Map]; !ok {
			c.problem("error", s.ID, "scene %s: the game has no map %s", s.ID, s.Map)
			continue
		}
		r := rtScene{ID: s.ID, Map: s.Map, Warps: []rtWarp{}}
		if _, a := ageOf(s.Map); a != "" && s.Zone == nil {
			r.Age = &a
		}
		if s.Zone != nil {
			c.grounds[s.ID] = &ground{low: s.Spawn.Position[1]}
		}
		if s.Spawn.Set {
			at := s.Spawn.Position
			for _, o := range s.Objects { // (ground raised since the spawn was set: Link starts on it, not in it)
				if o.Kind == core.KindTerrain && o.Terrain != nil {
					if f, err := core.LoadTerrain(projectDir, o.Terrain); err == nil {
						if h, ok := f.Height(at[0]-o.Position[0], at[2]-o.Position[2]); ok && at[1] < o.Position[1]+h+0.1 && at[1] > o.Position[1]+h-60 {
							at[1] = o.Position[1] + h + 0.1
						}
					}
				}
			}
			r.Spawn = &rtSpawn{round(at), s.Spawn.Yaw}
		}
		for _, o := range s.Objects {
			if o.Kind == core.KindArrival {
				if s.Zone == nil {
					c.problem("warning", o.ID, "%s is an arrival in a scene the game's %s hosts: doors lead to its spawn alone. zone_from_scene gives it a map of its own", o.Name, s.Map)
				}
				continue
			}
			if o.Kind == core.KindTrigger {
				continue // (an event's: in what it waits for)
			}
			if o.Kind == core.KindWarp {
				to := on[o.Warp.Scene]
				if o.Warp.Scene != "" && to == nil {
					c.problem("error", o.ID, "%s leads to %s, which is not built", o.Name, o.Warp.Scene)
					continue
				}
				warps = true
				w := rtWarp{ID: o.ID, Position: round(o.Position), Yaw: o.Rotation[1], Scene: o.Warp.Scene, Map: o.Warp.Map,
					Size: core.Vec3{o.Size[0] * o.Scale[0], o.Size[1] * o.Scale[1], o.Size[2] * o.Scale[2]}}
				var err error
				if w.Go, err = c.way(o.Warp, to); err != nil {
					c.problem("error", o.ID, "%s: %v", o.Name, err)
				}
				r.Warps = append(r.Warps, w)
				continue
			}
			c.object(s, o)
		}
		ids := []string{}
		for id := range s.Overrides {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			c.override(s, id, s.Overrides[id])
		}
		if s.Zone != nil {
			at := s.Spawn.Position
			if r.Spawn != nil {
				at = r.Spawn.Position
			}
			c.areaMusic(s)
			for _, x := range s.Sky {
				if x.OfGame && release {
					c.problem("error", s.ID, "%s is made of a game's own model, which stays on this PC: a mod others can install needs one of your own in the sky", x.Name)
				}
				rt.Sky = append(rt.Sky, rtSky{s.Map, x})
			}
			if p.Days != nil {
				if rt.Days == nil {
					d := *p.Days
					if d.Numerals != nil && d.Numerals.OfGame && release { // (they are of the game's own: its title face has some too)
						d.Numerals = nil
					}
					rt.Days = &rtDays{Days: &d}
				}
				rt.Days.Maps = append(rt.Days.Maps, s.Map)
			}
			err := c.zone(s, at)
			if err == nil {
				r.Go, err = c.goTo(s.Map, startName)
			}
			if err != nil {
				c.problem("error", s.ID, "zone %s: %v", s.Name, err)
			}
			low := math.Floor(min(c.grounds[s.ID].low, at[1])) - 20
			r.Low = &low
		}
		rt.Scenes = append(rt.Scenes, r)
	}
	turns, seats := false, c.takeSeats(p)
	c.seated(seats)
	for _, x := range p.Songs {
		r := rtSong{ID: x.ID, Name: x.Name, Scenes: append([]string{}, x.Scenes...), Does: x.Effect.Kind, Event: x.Effect.Event, Time: x.Effect.Time, Film: x.Effect.Cutscene}
		if x.Effect.Text != "" {
			n, err := c.says(x.Effect.Text, "", "")
			if err != nil {
				c.problem("error", "", "the song %s: %v", x.Name, err)
			}
			r.Text = n
		}
		for _, s := range seats {
			if s.song == x {
				r.Seat = songNames[s.at]
				rt.Known = append(rt.Known, "Item_Melody_"+core.GameSongs[s.at])
			}
		}
		if r.Time != "" {
			if rt.Days == nil {
				c.problem("error", "", "the song %s turns the days, and none go by in this build: days_set, and an area of the project's own", x.Name)
				continue
			}
			turns = true
		}
		if !x.Effect.Plain {
			r.Glow = x.Color
			c.files[glowFile] = glow()
		}
		for _, n := range x.Notes {
			r.Notes = append(r.Notes, noteButton[n])
		}
		if w := x.Effect.Warp; x.Effect.Kind == "warp" && w != nil {
			to := on[w.Scene]
			if w.Scene != "" && to == nil {
				c.problem("error", "", "the song %s leads to %s, which is not built", x.Name, w.Scene)
				continue
			}
			var err error
			r.Scene, r.Map = w.Scene, w.Map
			if r.Go, err = c.way(w, to); err != nil {
				c.problem("error", "", "the song %s: %v", x.Name, err)
			}
		}
		rt.Songs = append(rt.Songs, r)
	}
	if turns {
		if err := c.turns(rt.Days, on[rt.Days.Home]); err != nil {
			c.problem("error", "", "the songs of time: %v", err)
		}
	}
	if len(p.Quiet) > 0 {
		c.files["patches/songs-quiet.json"] = quietSongs(p.Quiet, seats)
		c.rep.Patches++
		if len(rt.Songs) > 0 {
			for _, n := range p.Quiet {
				if !slices.Contains(rt.Known, "Item_Melody_"+n) {
					rt.Quiet = append(rt.Quiet, "Item_Melody_"+n)
				}
			}
		}
	}
	rt.rtStory = c.story(p, on)
	rt.Title = c.title(p.Title)
	rt.Music = c.areas
	if c.look.ui != nil && (c.noLogo || p.UI.Look() || c.world != nil) {
		l, err := c.look.ui(p.UI, c.noLogo, c.world)
		if err != nil {
			c.problem("error", "", "the interface: %v", err)
		}
		for n, b := range l {
			c.files[n] = b
		}
	}
	c.finishZones()
	var items []*gear
	for _, x := range p.Items {
		v, err := c.gear(x)
		if err != nil {
			c.problem("error", "", "the item %s: %v", x.Name, err)
			continue
		}
		items = append(items, v)
	}
	if !release {
		rt.Kit = kitOf(p)
	}
	rt.Own = standInNames(p)
	rt.Gear = gearOf(p)
	if n := len(c.places) + len(c.props) + len(c.solids); n > 4000 {
		c.problem("error", "", "%d solids and placements: the engine takes 4096 declarations a mod", n)
	}
	c.rep.Props = len(c.props)
	perms, extra := []string{}, ""
	if len(c.places) > 0 || len(items) > 0 || len(c.talks) > 0 || c.music != nil || len(c.tunes) > 0 || len(c.aliases) > 0 || len(c.notes) > 0 {
		perms = append(perms, "content.add")
		if len(items) > 0 { // (a bag keeps a new item only in a save that knows its flags)
			perms = append(perms, "save.flags")
		}
		extra += "content = \"src/content.ts\"\n"
		if !warps && len(p.Songs) == 0 && !hasScripts(p) && len(rt.Gear) == 0 && !rt.any() && rt.Title == nil && len(rt.Music) == 0 && len(rt.Sky) == 0 && rt.Days == nil && release { // (with an entry the runtime is named there)
			extra += "runtime = \"js\"\nmultiplayer = \"all\"\n"
		}
		if c.places == nil {
			c.places = []place{}
		}
		// (what asks for more is left out of a mod that does not use it)
		whole, talks, _ := bytes.Cut(contentTS, []byte("// (texts in the game's own window"))
		c.files["src/content.ts"] = append([]byte{}, whole...)
		if len(c.talks) > 0 {
			c.files["src/content.ts"] = append(append(c.files["src/content.ts"], "// (texts in the game's own window"...), talks...)
		}
		c.gears = items
		lap("scenes")
		c.quick()
		lap("textures packed")
		c.files["data/content.json"] = []byte(js(map[string]any{"props": c.props, "solids": append([]solids{}, c.solids...), "places": c.places, "items": append([]*gear{}, items...), "aliases": append([]alias{}, c.aliases...), "talks": append([]talk{}, c.talks...), "music": c.music, "tunes": append([]map[string]any{}, c.tunes...), "notes": append([]note{}, c.notes...)}) + "\n")
	}
	names := []string{}
	for f := range c.patches {
		names = append(names, f)
	}
	sort.Strings(names)
	for i, f := range names {
		for k, l := 0, c.patches[f]; k < len(l); k += 4000 {
			c.files[fmt.Sprintf("patches/placements-%d-%d.json", i, k/4000)] = []byte("{\"description\": \"OOT Studio: the game's placements changed\",\n \"target\": " + js(f) +
				",\n \"placements\": [\n  " + strings.Join(l[k:min(len(l), k+4000)], ",\n  ") + "\n ]}\n")
			c.rep.Patches++
		}
	}
	for _, d := range p.DataPatches {
		if d.Enabled {
			c.files["patches/data-"+d.ID+".json"] = []byte(js(map[string]any{"description": "OOT Studio: " + d.Description, "target": d.Target, d.Kind: d.Ops}) + "\n")
			c.rep.Patches++
		}
	}
	c.ownFiles()
	if c.rep.Patches > 0 || len(c.talks) > 0 {
		perms = append(perms, "content.patch")
	}
	var scripts []*core.Script
	for _, x := range p.Scripts {
		if x.Enabled {
			scripts = append(scripts, x)
			c.files["src/user/"+x.ID+".ts"] = []byte(x.Source)
		}
	}
	if len(c.visits) > 0 { // (it has areas of its own)
		rt.Seen = []string{firstPlace, firstField, laterHours}
	}
	run := warps || len(rt.Seen) > 0 || len(rt.Songs) > 0 || len(rt.Gear) > 0 || rt.any() || rt.Title != nil || len(rt.Music) > 0 || len(rt.Sky) > 0 || rt.Days != nil || len(scripts) > 0 // (a mod to share needs a script only for these)
	if run || !release {
		// (what the scripts it ships ask for: TestPermissions holds the two together)
		perms = append(perms, "state.read", "state.write", "actors.read", "actors.write")
		listener := songsTS
		if len(rt.Songs) > 0 || !release {
			perms = append(perms, "input.read", "input.write", "gfx.world")
		} else { // (nothing to listen for: a mod to share does not ask to read the controller)
			listener = []byte("// Made by OOT Studio: the project has no songs.\nexport type Song = any;\nexport const listen = (..._: unknown[]): void => {};\nexport const onSong = (..._: unknown[]): void => {};\nexport const holding = false;\n")
		}
		// (a playtest's entry is the live link, which imports the scenes' script: one copy of both runs)
		entry := "src/live.ts"
		if release {
			entry = "src/main.ts"
		}
		if len(scripts) > 0 {
			c.files["src/entry.ts"] = scriptEntry(strings.TrimPrefix(entry, "src/"), scripts)
			entry = "src/entry.ts"
		}
		extra += "runtime = \"js\"\nentry = " + js(entry) + "\nmultiplayer = \"all\"\n"
		c.files["src/sky.ts"] = []byte("// Made by OOT Studio: nothing hangs in the sky.\nexport type SkyThing = any;\nexport const sky = (..._: unknown[]): void => {};\n")
		c.files["src/days.ts"] = []byte("// Made by OOT Studio: the project counts no days.\nexport type Days = any;\nexport const day = (): number => 0;\nexport const pace = (): number => 0;\nexport const dawning = (): boolean => false;\nexport const turn = async (..._: unknown[]): Promise<string> => \"the project counts no days\";\nexport const days = (..._: unknown[]): void => {};\n")
		asks := func(l ...string) {
			for _, x := range l {
				if !slices.Contains(perms, x) {
					perms = append(perms, x)
				}
			}
		}
		c.files["src/pass.ts"] = []byte("// Made by OOT Studio: the project has no exits.\nexport const passing = (): boolean => false;\nexport const through = (..._: unknown[]): unknown => null;\nexport const pass = async (_: unknown, go: () => Promise<string | null>, ..._x: unknown[]): Promise<string | null> => go();\n")
		if warps {
			c.files["src/pass.ts"] = passTS
			asks("state.read", "actors.read", "input.read", "input.write", "ui.hud")
		}
		if len(rt.Sky) > 0 {
			c.files["src/sky.ts"] = skyTS
			asks("gfx.world", "state.read")
		}
		if rt.Days != nil {
			c.files["src/days.ts"] = daysTS
			l, _ := artFS.ReadDir("runtime/art")
			for _, e := range l {
				c.files["art/"+e.Name()], _ = artFS.ReadFile("runtime/art/" + e.Name())
			}
			if len(rt.Days.Masks) > 0 { // (a mask is put on from its page)
				asks("state.write")
			}
			asks("ui.hud", "audio")
			if len(rt.Days.Masks)+len(rt.Days.People) > 0 {
				asks("ui.pausemenu")
			}
			if release {
				asks("items.read")
			}
		}
		c.files["src/main.ts"], c.files["src/songs.ts"], c.files["src/gear.ts"] = mainTS, listener, []byte("// Made by OOT Studio: the project has no equipment with powers.\nexport type Gear = any;\nexport const equip = (..._: unknown[]): void => {};\n")
		c.files["src/title.ts"] = []byte("// Made by OOT Studio: the title screen is the game's own.\nexport type Title = any;\nexport const title = (..._: unknown[]): void => {};\n")
		if rt.Title != nil {
			c.files["src/title.ts"] = titleTS
			perms = append(perms, "ui.titlemenu")
			if release && !rt.any() {
				perms = append(perms, "ui.hud")
				if rt.Title.Music != "" {
					perms = append(perms, "audio")
				}
			}
		}
		c.files["src/music.ts"] = []byte("// Made by OOT Studio: the project's areas have no music of their own.\nexport type AreaMusic = any;\nexport const music = (..._: unknown[]): void => {};\n")
		if len(rt.Music) > 0 {
			c.files["src/music.ts"] = musicTS
			if !slices.Contains(perms, "audio") {
				perms = append(perms, "audio")
			}
		}
		c.files["src/hush.ts"] = []byte("// Made by OOT Studio: while `on` is over 0 the areas' music rests: a song does what it does, or a film plays.\nexport const hush = { on: 0 };\n")
		if rt.any() || !release {
			c.files["src/story.ts"] = storyTS
			c.files["src/film.ts"] = []byte("// Made by OOT Studio: no cutscene is a film from Blender.\nexport class Reel { static open(..._: unknown[]): Promise<any> { return Promise.reject(new Error(\"no film\")); } }\n")
			if !release || slices.ContainsFunc(rt.Cutscenes, func(x rtCutscene) bool { return x.Reel != "" }) {
				c.files["src/film.ts"] = filmTS
				asks("gfx.world", "actors.pose")
			}
			for _, x := range storyAsks {
				if !slices.Contains(perms, x) && (x != "items.read" && x != "items.grant" && x != "actors.spawn" || release) {
					perms = append(perms, x)
				}
			}
		} else {
			c.files["src/story.ts"] = []byte("// Made by OOT Studio: the project has no events.\nexport const tell = (..._: unknown[]): void => {};\nexport const film = async (..._: unknown[]): Promise<void> => {};\n")
		}
		if len(rt.Songs) > 0 || !release || rt.Days != nil {
			c.files["src/ask.ts"] = askTS
		}
		if len(rt.Gear) > 0 {
			c.files["src/gear.ts"] = gearTS
			if release && !rt.any() {
				perms = append(perms, "items.read")
			}
		}
		if release && len(rt.Songs) > 0 { // (Link forgets the songs the project does without)
			asks("items.read", "items.grant")
		}

		c.files["data/studio.json"] = []byte(js(rt) + "\n")
	}
	if !release {
		perms = append(perms, "actors.spawn", "items.read", "items.grant")
		c.files["src/live.ts"] = liveTS
	}
	toml := "id = " + js(p.ID) + "\nname = " + js(p.Name) + "\nversion = " + js(p.Version) + "\napi = \"0.1\"\n"
	if p.Description != "" {
		toml += "description = " + js(p.Description) + "\n"
	}
	if p.License != "" {
		toml += "license = " + js(p.License) + "\n"
	}
	for _, l := range c.places {
		if l.Bakeable {
			toml += "requires = [\"content.place.bakeable\"]\n"
			break
		}
	}
	toml += extra + "permissions = " + js(perms) + "\n\n[game]\nbuilds = [\"*\"]\n"
	c.files["mod.toml"] = []byte(toml)
	c.rep.OK = true
	for _, x := range c.rep.Problems {
		c.rep.OK = c.rep.OK && x.Severity != "error"
	}
	return c.files, c.rep
}

func hasScripts(p *core.Project) bool {
	for _, s := range p.Scripts {
		if s.Enabled {
			return true
		}
	}
	return false
}

// writeMod puts the files in dir, only those that differ, and takes away what an earlier build left there. It says
// whether anything the game reads only at its start changed.
func writeMod(dir string, files map[string][]byte) (changed bool, err error) {
	const mark = ".oot-studio-build"
	if es, e := os.ReadDir(dir); e == nil && len(es) > 0 {
		if _, e := os.Stat(filepath.Join(dir, mark)); e != nil {
			return false, core.Errf("refused", "%s holds files that are not a build's: not written over", dir)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(dir, mark), []byte("Made by OOT Studio: written over at each build.\n"), 0o644); err != nil {
		return false, err
	}
	live := func(f string) bool {
		return f == "data/studio.json" || f == "src/main.ts" || f == "src/songs.ts" || f == "src/gear.ts" || f == "src/story.ts" || f == "src/hush.ts" || f == "src/film.ts" || strings.HasPrefix(f, "films/") || f == "src/title.ts" || f == "src/music.ts" || f == "src/sky.ts" || f == "src/pass.ts" || f == "src/days.ts" || f == "src/ask.ts" || f == "src/live.ts" || f == "src/entry.ts" || strings.HasPrefix(f, "src/user/") || f == mark
	}
	err = filepath.WalkDir(dir, func(f string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return e
		}
		rel, _ := filepath.Rel(dir, f)
		rel = filepath.ToSlash(rel)
		if files[rel] == nil && rel != mark {
			changed = changed || !live(rel)
			return os.Remove(f)
		}
		return nil
	})
	if err != nil {
		return changed, err
	}
	for f, b := range files {
		to := filepath.Join(dir, filepath.FromSlash(f))
		if old, e := os.ReadFile(to); e == nil && bytes.Equal(old, b) {
			continue
		}
		changed = changed || !live(f)
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return changed, err
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			return changed, err
		}
	}
	return changed, nil
}
