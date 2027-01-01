package core

import (
	"context"
	"math"
	"path"
	"strings"

	"ootstudio/internal/geom"
)

type objectIn struct {
	Name        *string        `json:"name" doc:"A readable name."`
	Room        *string        `json:"room" doc:"The room (group) it belongs to, by id; empty for none."`
	Position    *Vec3          `json:"position" doc:"World position in metres, Y up: the centre of its base (an actor's feet; a collision or warp box's base)."`
	Rotation    *Vec3          `json:"rotation" doc:"Degrees about x, y, z. Y turns it on the spot."`
	Scale       *Vec3          `json:"scale" doc:"Multiplies its size. 1,1,1 when left out."`
	Hidden      *bool          `json:"hidden" doc:"Hidden in the editor only; it is still built."`
	Locked      *bool          `json:"locked" doc:"Not selectable in the viewport."`
	Actor       *string        `json:"actor" doc:"kind actor: the game's actor name, from asset_search."`
	Params      map[string]any `json:"params" doc:"kind actor: its placement parameters, by the game's own keys (placement_get shows real ones)."`
	Layer       *string        `json:"layer" enum:"dynamic,static" doc:"kind actor: the map layer. dynamic for anything that acts, static for scenery."`
	CreateRange *float64       `json:"createRange" doc:"kind actor: metres farther away than usual that it is made, 0 to 2000."`
	Shape       *string        `json:"shape" enum:"box,plane,wedge,stairs,cylinder,cone,sphere" doc:"kind shape. wedge and stairs rise towards -z."`
	Size        *Vec3          `json:"size" doc:"kind shape, collision, warp, trigger: width (x), height (y), depth (z) in metres."`
	Material    *string        `json:"material" doc:"kind shape: a material id from material_list. kind mesh: replaces the model's own texture."`
	Mesh        *string        `json:"mesh" doc:"kind mesh: an imported model's id, from asset_import."`
	Collision   *string        `json:"collision" enum:"auto,box,custom,none" doc:"auto: boxes that follow the shape. box: one box of its bounds. custom: the colliders given. none."`
	Physics     *string        `json:"physics" doc:"The surface it is to the game (footsteps, hits), one of studio_status's physicsMaterials."`
	Colliders   []Collider     `json:"colliders" doc:"collision custom: boxes in the object's own space, position the box's centre."`
	Warp        *Warp          `json:"warp" doc:"kind warp: {scene} a scene of this project, or {map} a map of the game's; with either, arrival: an arrival object's id in that scene, or one of that map's start places by name."`
}

func (in *objectIn) apply(t *Tx, c *Scene, o *Object) error {
	set := func(p *string, v *string) {
		if v != nil {
			*p = *v
		}
	}
	vec := func(p *Vec3, v *Vec3, what string, positive bool) error {
		if v == nil {
			return nil
		}
		if !finite(*v) {
			return Errf("bad_argument", "%s: three finite numbers", what)
		}
		if positive && (v[0] <= 0 || v[1] <= 0 || v[2] <= 0) {
			return Errf("bad_argument", "%s: every part above 0", what)
		}
		*p = *v
		return nil
	}
	set(&o.Name, in.Name)
	set(&o.Actor, in.Actor)
	set(&o.Layer, in.Layer)
	set(&o.Shape, in.Shape)
	set(&o.Material, in.Material)
	set(&o.Mesh, in.Mesh)
	set(&o.Collision, in.Collision)
	set(&o.Physics, in.Physics)
	if in.Room != nil {
		if *in.Room != "" && c.Room(*in.Room) == nil {
			return Errf("not_found", "no room %s in scene %s", *in.Room, c.ID).WithHint("room_create first")
		}
		o.Room = *in.Room
	}
	if in.Hidden != nil {
		o.Hidden = *in.Hidden
	}
	if in.Locked != nil {
		o.Locked = *in.Locked
	}
	if in.CreateRange != nil {
		o.CreateRange = *in.CreateRange
	}
	if in.Params != nil {
		o.Params = in.Params
	}
	if in.Colliders != nil {
		o.Colliders = in.Colliders
	}
	if in.Warp != nil {
		o.Warp = in.Warp
	}
	for _, e := range []error{vec(&o.Position, in.Position, "position", false), vec(&o.Rotation, in.Rotation, "rotation", false),
		vec(&o.Scale, in.Scale, "scale", true), vec(&o.Size, in.Size, "size", true)} {
		if e != nil {
			return e
		}
	}
	return check(t, o)
}

func check(t *Tx, o *Object) error {
	caps := t.s.Engine.Capabilities()
	if o.Scale == (Vec3{}) {
		o.Scale = Vec3{1, 1, 1}
	}
	if o.Physics != "" && !has(caps.PhysicsMaterials, o.Physics) {
		return &Error{Code: "bad_argument", Message: "physics: the game has no surface " + o.Physics, Details: caps.PhysicsMaterials}
	}
	if o.Collision != "" && !has([]string{"auto", "box", "custom", "none"}, o.Collision) {
		return Errf("bad_argument", "collision is auto, box, custom or none")
	}
	if len(o.Colliders) > 256 {
		return Errf("bad_argument", "at most 256 colliders on one object")
	}
	for _, c := range o.Colliders {
		if !finite(c.Position) || !finite(c.Rotation) || !finite(c.Size) || c.Size[0] <= 0 || c.Size[1] <= 0 || c.Size[2] <= 0 {
			return Errf("bad_argument", "a collider has a finite position and rotation, and a size above 0")
		}
	}
	if o.Material != "" && t.P.Material(o.Material) == nil {
		ids := []string{}
		for _, m := range t.P.Materials {
			ids = append(ids, m.ID)
		}
		return &Error{Code: "not_found", Message: "no material " + o.Material, Details: ids}
	}
	switch o.Kind {
	case KindActor:
		if o.Actor == "" {
			return Errf("bad_argument", "an actor object needs actor").WithHint("find one with asset_search type actors")
		}
		if o.CreateRange < 0 || o.CreateRange > 2000 {
			return Errf("bad_argument", "createRange is 0 to 2000")
		}
		if o.Layer == "" {
			o.Layer = "dynamic"
		}
	case KindShape:
		if !has(ShapeNames, o.Shape) {
			return Errf("bad_argument", "shape is one of %s", strings.Join(ShapeNames, ", "))
		}
		if o.Size == (Vec3{}) {
			o.Size = Vec3{1, 1, 1}
		}
		if o.Material == "" && len(t.P.Materials) > 0 {
			o.Material = t.P.Materials[0].ID
		}
		if o.Collision == "" {
			o.Collision = "auto"
		}
	case KindMesh:
		if t.P.Mesh(o.Mesh) == nil {
			return Errf("not_found", "no imported model %q", o.Mesh).WithHint("asset_import a .glb, or list them with asset_search type imported")
		}
		if o.Collision == "" {
			o.Collision = "auto"
		}
	case KindCollision, KindWarp, KindTrigger:
		if o.Size == (Vec3{}) {
			o.Size = Vec3{1, 1, 1}
		}
		if o.Kind == KindWarp {
			if err := checkWarp(t, o.Warp); err != nil {
				return err
			}
		}
	case KindArrival:
	case KindTerrain:
		if o.Terrain == nil {
			return Errf("bad_argument", "terrain is made with terrain_create")
		}
		if o.Rotation != (Vec3{}) || o.Scale != (Vec3{1, 1, 1}) {
			return Errf("bad_argument", "a terrain is not turned or scaled").WithHint("terrain_resize changes its size")
		}
	default:
		return Errf("bad_argument", "kind is actor, shape, mesh, collision, warp, trigger or arrival")
	}
	if (o.Kind == KindShape || o.Kind == KindMesh || o.Kind == KindCollision) && o.Physics == "" {
		o.Physics = "Stone"
	}
	return nil
}

func addObject(t *Tx, c *Scene, kind string, in *objectIn) (*Object, error) {
	if len(c.Objects) >= 4000 {
		return nil, Errf("limit", "a scene holds at most 4000 objects")
	}
	o := &Object{ID: NewID("o"), Kind: kind, Scale: Vec3{1, 1, 1}}
	if err := in.apply(t, c, o); err != nil {
		return nil, err
	}
	if o.Name == "" {
		o.Name = map[string]string{KindActor: o.Actor, KindShape: strings.ToUpper(o.Shape[:min(1, len(o.Shape))]) + o.Shape[min(1, len(o.Shape)):], KindCollision: "Collision", KindWarp: "Warp", KindTrigger: "Trigger", KindArrival: "Arrival"}[kind]
		if m := t.P.Mesh(o.Mesh); m != nil && kind == KindMesh {
			o.Name = m.Name
		}
	}
	c.Objects = append(c.Objects, o)
	return o, nil
}

func selectObjects(c *Scene, ids []string) ([]*Object, error) {
	var out []*Object
	var miss []string
	for _, id := range ids {
		if o := c.Object(id); o != nil {
			out = append(out, o)
		} else {
			miss = append(miss, id)
		}
	}
	if len(miss) > 0 {
		return nil, &Error{Code: "not_found", Message: "no such objects in scene " + c.ID, Details: miss}
	}
	return out, nil
}

// checkWarp says whether a warp leads somewhere there is.
func checkWarp(t *Tx, w *Warp) error {
	if w == nil || (w.Scene == "") == (w.Map == "") {
		return Errf("bad_argument", "a warp leads to {scene} or {map}")
	}
	if w.Scene == "" {
		return nil
	}
	to, err := find(*t.Scenes, w.Scene, "")
	if err != nil {
		return err
	}
	if a := to.Object(w.Arrival); w.Arrival != "" && (a == nil || a.Kind != KindArrival) {
		return Errf("not_found", "scene %s has no arrival %s", to.ID, w.Arrival).WithHint("object_create kind arrival makes one")
	}
	return nil
}

// ObjectBounds is an object's box in the world.
func ObjectBounds(p *Project, o *Object) (lo, hi Vec3) {
	s := o.Size
	if o.Kind == KindMesh {
		if m := p.Mesh(o.Mesh); m != nil {
			s = m.Size
		}
	} else if o.Kind == KindActor || o.Kind == KindArrival {
		s = Vec3{1, 1.8, 1}
	}
	if o.Kind == KindTerrain && o.Terrain != nil {
		x, z := float64(o.Terrain.Cells[0])*o.Terrain.Cell/2, float64(o.Terrain.Cells[1])*o.Terrain.Cell/2
		return Vec3{o.Position[0] - x, o.Position[1] + o.Terrain.Low, o.Position[2] - z}, Vec3{o.Position[0] + x, o.Position[1] + o.Terrain.High, o.Position[2] + z}
	}
	lo, hi = Vec3{1e9, 1e9, 1e9}, Vec3{-1e9, -1e9, -1e9}
	for i := 0; i < 8; i++ {
		q := geom.V3{s[0] * o.Scale[0] * (float64(i&1) - 0.5), s[1] * o.Scale[1] * float64(i>>1&1), s[2] * o.Scale[2] * (float64(i>>2) - 0.5)}
		q = geom.Rotate(geom.V3(o.Rotation), q)
		for k := range q {
			lo[k], hi[k] = math.Min(lo[k], q[k]+o.Position[k]), math.Max(hi[k], q[k]+o.Position[k])
		}
	}
	return
}

func summary(p *Project, c *Scene) map[string]any {
	kinds := map[string]int{}
	lo, hi := Vec3{1e9, 1e9, 1e9}, Vec3{-1e9, -1e9, -1e9}
	for _, o := range c.Objects {
		kinds[o.Kind]++
		a, b := ObjectBounds(p, o)
		for k := range a {
			lo[k], hi[k] = math.Min(lo[k], a[k]), math.Max(hi[k], b[k])
		}
	}
	m := map[string]any{"id": c.ID, "name": c.Name, "map": c.Map, "enabled": c.Enabled, "objects": len(c.Objects), "kinds": kinds,
		"rooms": c.Rooms, "zone": c.Zone, "changedPlacements": len(c.Overrides), "spawn": c.Spawn}
	if len(c.Objects) > 0 {
		m["bounds"] = map[string]any{"min": lo, "max": hi}
	}
	return m
}

type sceneRef struct {
	Scene string `json:"scene" doc:"The scene's id; left out, the one open in the editor."`
}

func init() {
	op("scene_list", read, "Every scene of the project: its host map, object counts, rooms, bounds and spawn.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			out := []any{}
			for _, s := range *t.Scenes {
				out = append(out, summary(t.P, s))
			}
			return map[string]any{"open": t.s.active, "startScene": t.P.StartScene, "scenes": out}, nil
		})
	})
	op("scene_create", 0, "Creates a scene and opens it. A scene adds to and changes one of the game's maps, its host. For an area from scratch use zone_create: a map of its own.",
		func(_ context.Context, c *Call, in struct {
			Name  string  `json:"name" req:"1"`
			Map   string  `json:"map" req:"1" doc:"The host map's full name, from map_list, such as KokiriForest_Child."`
			Notes string  `json:"notes"`
			Spawn *Vec3   `json:"spawn" doc:"Where a playtest puts Link; left out, the map's own entrance."`
			Yaw   float64 `json:"yaw" doc:"The way he faces there, degrees."`
		}) (any, error) {
			if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Map) == "" {
				return nil, Errf("bad_argument", "a scene has a name and a host map")
			}
			var id string
			out, err := c.S.Edit(c.By, "Create scene "+in.Name, func(t *Tx) (any, error) {
				id = Slug(in.Name)
				for n := 2; ; n++ {
					if _, err := find(*t.Scenes, id, ""); err != nil {
						break
					}
					id = Slug(in.Name) + "-" + itoa(n)
				}
				s := &Scene{ID: id, Name: in.Name, Map: in.Map, Notes: in.Notes, Enabled: true, Rooms: []*Room{}, Objects: []*Object{}, Overrides: map[string]*Override{}}
				if in.Spawn != nil {
					if !finite(*in.Spawn) {
						return nil, Errf("bad_argument", "spawn: three finite numbers")
					}
					s.Spawn = Spawn{true, *in.Spawn, in.Yaw}
				}
				*t.Scenes = append(*t.Scenes, s)
				if t.P.StartScene == "" {
					t.P.StartScene = id
				}
				t.s.active = id
				return summary(t.P, s), nil
			})
			return out, err
		})
	op("scene_open", 0, "Opens a scene in the editor window; other tools use it when scene is left out.", func(_ context.Context, c *Call, in struct {
		Scene string `json:"scene" req:"1"`
	}) (any, error) {
		return map[string]any{"open": in.Scene}, c.S.SetActive(c.By, in.Scene)
	})
	op("scene_get", read, "A scene whole: its rooms, objects with every property, changed game placements, spawn and environment. objects can be filtered; compact gives id, name, kind and position alone.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Room    string `json:"room" doc:"Only this room's objects."`
		Kind    string `json:"kind" enum:"actor,shape,mesh,collision,warp,trigger,arrival,terrain"`
		Compact bool   `json:"compact"`
	}) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			list := []any{}
			for _, o := range s.Objects {
				if in.Room != "" && o.Room != in.Room || in.Kind != "" && o.Kind != in.Kind {
					continue
				}
				if in.Compact {
					list = append(list, map[string]any{"id": o.ID, "name": o.Name, "kind": o.Kind, "room": o.Room, "position": o.Position})
				} else {
					list = append(list, o)
				}
			}
			m := summary(t.P, s)
			m["objects"], m["overrides"], m["environment"], m["notes"] = list, s.Overrides, s.Environment, s.Notes
			return m, nil
		})
	})
	op("scene_update", 0, "Changes a scene's name, notes, host map, spawn, or whether it is built into the mod.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Name       *string  `json:"name"`
		Notes      *string  `json:"notes"`
		Map        *string  `json:"map" doc:"A host map of the game's, in place of the one it has or of its own zone. Refused while the scene changes placements of the one it has."`
		Enabled    *bool    `json:"enabled" doc:"false leaves the scene out of builds."`
		Spawn      *Vec3    `json:"spawn"`
		Yaw        *float64 `json:"yaw"`
		ClearSpawn bool     `json:"clearSpawn" doc:"Playtests start at the map's own entrance again."`
		Start      bool     `json:"start" doc:"Makes it the project's start scene."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change scene", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
				s.Name = *in.Name
			}
			if in.Notes != nil {
				s.Notes = *in.Notes
			}
			if in.Map != nil && *in.Map != s.Map {
				if len(s.Overrides) > 0 {
					return nil, Errf("conflict", "the scene changes %d placements of %s", len(s.Overrides), s.Map).WithHint("placement_restore them first")
				}
				s.Map, s.Zone = *in.Map, nil
			}
			if in.Enabled != nil {
				s.Enabled = *in.Enabled
			}
			if in.Spawn != nil {
				if !finite(*in.Spawn) {
					return nil, Errf("bad_argument", "spawn: three finite numbers")
				}
				s.Spawn.Set, s.Spawn.Position = true, *in.Spawn
			}
			if in.Yaw != nil {
				s.Spawn.Yaw = *in.Yaw
			}
			if in.ClearSpawn {
				s.Spawn = Spawn{}
			}
			if in.Start {
				t.P.StartScene = s.ID
			}
			return summary(t.P, s), nil
		})
	})
	op("scene_duplicate", 0, "Copies a scene with everything in it.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Name string `json:"name" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Duplicate scene", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			n := clone(s)
			n.ID, n.Name = Slug(in.Name), in.Name
			if n.Zone != nil {
				n.Map = zoneMap(t, in.Name)
			}
			for k := 2; ; k++ {
				if _, err := find(*t.Scenes, n.ID, ""); err != nil {
					break
				}
				n.ID = Slug(in.Name) + "-" + itoa(k)
			}
			for _, o := range n.Objects {
				o.ID = NewID("o")
			}
			// (two enabled scenes over one map would both be built into it)
			n.Enabled = n.Zone != nil
			*t.Scenes = append(*t.Scenes, n)
			if n.Zone != nil {
				return map[string]any{"scene": summary(t.P, n)}, nil
			}
			return map[string]any{"scene": summary(t.P, n), "note": "the copy is not enabled: both would be built into " + n.Map + ". scene_update enabled: true when that is wanted"}, nil
		})
	})
	op("scene_delete", destroys, "Deletes a scene. Its file goes to the project's trash folder, and undo brings it back. Needs confirm.", func(_ context.Context, c *Call, in struct {
		Scene   string `json:"scene" req:"1"`
		Confirm bool   `json:"confirm"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete scene "+in.Scene, func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if err := confirmed(in.Confirm, "deletes the scene "+s.Name, summary(t.P, s)); err != nil {
				return nil, err
			}
			for _, x := range *t.Scenes {
				for _, o := range x.Objects {
					if x != s && o.Warp != nil && o.Warp.Scene == s.ID {
						return nil, Errf("in_use", "a warp (%s) of scene %s leads there", o.ID, x.ID).WithHint("change or delete the warp first")
					}
				}
			}
			for _, x := range t.P.Songs {
				if x.Effect.Warp != nil && x.Effect.Warp.Scene == s.ID {
					return nil, Errf("in_use", "the song %s leads there", x.Name).WithHint("change what the song does first")
				}
			}
			if by := usedBy(t.P, "scene", s.ID); by != "" {
				return nil, Errf("in_use", "%s plays there or leads there", by)
			}
			for i, x := range *t.Scenes {
				if x == s {
					*t.Scenes = append((*t.Scenes)[:i:i], (*t.Scenes)[i+1:]...)
					break
				}
			}
			if t.P.StartScene == s.ID {
				t.P.StartScene = ""
			}
			t.s.normal()
			return map[string]any{"deleted": s.ID, "open": t.s.active}, nil
		})
	})
	op("room_create", 0, "Adds an empty room: a named group of a scene's objects. room_build makes one with floor and walls.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Name string `json:"name" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Create room "+in.Name, func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			r := &Room{ID: NewID("r"), Name: in.Name}
			s.Rooms = append(s.Rooms, r)
			return r, nil
		})
	})
	op("room_update", 0, "Renames a room, or moves everything in it.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Room string  `json:"room" req:"1"`
		Name *string `json:"name"`
		Move *Vec3   `json:"move" doc:"Metres to move all of it by."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change room", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			r := s.Room(in.Room)
			if r == nil {
				return nil, Errf("not_found", "no room %s", in.Room)
			}
			if in.Name != nil {
				r.Name = *in.Name
			}
			n := 0
			if in.Move != nil {
				if !finite(*in.Move) {
					return nil, Errf("bad_argument", "move: three finite numbers")
				}
				for _, o := range s.Objects {
					if o.Room == r.ID {
						for k := range o.Position {
							o.Position[k] += in.Move[k]
						}
						n++
					}
				}
			}
			return map[string]any{"room": r, "moved": n}, nil
		})
	})
	op("room_delete", destroys, "Deletes a room and its objects, or with keepObjects only the group. Needs confirm.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Room        string `json:"room" req:"1"`
		KeepObjects bool   `json:"keepObjects"`
		Confirm     bool   `json:"confirm"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete room", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			r := s.Room(in.Room)
			if r == nil {
				return nil, Errf("not_found", "no room %s", in.Room)
			}
			keep, n := []*Object{}, 0
			for _, o := range s.Objects {
				if o.Room == r.ID {
					n++
					if !in.KeepObjects {
						continue
					}
					o.Room = ""
				}
				keep = append(keep, o)
			}
			if !in.KeepObjects {
				if err := confirmed(in.Confirm, "deletes the room "+r.Name+" and its "+itoa(n)+" objects", nil); err != nil {
					return nil, err
				}
			}
			s.Objects = keep
			for i, x := range s.Rooms {
				if x == r {
					s.Rooms = append(s.Rooms[:i:i], s.Rooms[i+1:]...)
					break
				}
			}
			return map[string]any{"deleted": r.ID, "objects": n, "kept": in.KeepObjects}, nil
		})
	})
	op("room_build", 0, "Builds a whole rectangular room in one step: a floor, four walls with door openings, and a ceiling when wanted, each its own solid object grouped as a room.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Name          string  `json:"name" req:"1"`
		Position      Vec3    `json:"position" req:"1" doc:"The centre of the walkable floor."`
		Size          Vec3    `json:"size" req:"1" doc:"Inside width (x), height (y), depth (z), metres. Link is about 1.3 m as a child, 1.7 m as an adult."`
		Wall          float64 `json:"wallThickness" doc:"0.4 when left out."`
		Ceiling       bool    `json:"ceiling"`
		FloorMaterial string  `json:"floorMaterial"`
		WallMaterial  string  `json:"wallMaterial"`
		CeilMaterial  string  `json:"ceilingMaterial"`
		Physics       string  `json:"physics"`
		Doors         []struct {
			Wall   string  `json:"wall" enum:"north,south,east,west" req:"1" doc:"north is -z, east +x."`
			Offset float64 `json:"offset" doc:"Metres along the wall from its middle (towards +x or +z)."`
			Width  float64 `json:"width" doc:"2 when left out."`
			Height float64 `json:"height" doc:"2.6 when left out."`
		} `json:"doors"`
	}) (any, error) {
		return c.S.Edit(c.By, "Build room "+in.Name, func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if !finite(in.Position) || !finite(in.Size) || in.Size[0] < 1 || in.Size[1] < 1 || in.Size[2] < 1 {
				return nil, Errf("bad_argument", "size: at least 1 metre each way")
			}
			w := in.Wall
			if w <= 0 {
				w = 0.4
			}
			r := &Room{ID: NewID("r"), Name: in.Name}
			s.Rooms = append(s.Rooms, r)
			var made []map[string]any
			box := func(name, mat string, at, size Vec3) error {
				if size[0] < 0.02 || size[1] < 0.02 || size[2] < 0.02 {
					return nil
				}
				shape, room, phys := "box", r.ID, in.Physics
				if phys == "" {
					phys = "Stone"
				}
				p := Vec3{in.Position[0] + at[0], in.Position[1] + at[1], in.Position[2] + at[2]}
				o := &objectIn{Name: &name, Room: &room, Position: &p, Size: &size, Shape: &shape, Physics: &phys}
				if mat != "" {
					o.Material = &mat
				}
				x, err := addObject(t, s, KindShape, o)
				if err == nil {
					made = append(made, map[string]any{"id": x.ID, "name": name})
				}
				return err
			}
			X, H, Z := in.Size[0], in.Size[1], in.Size[2]
			if err := box("Floor", in.FloorMaterial, Vec3{0, -w, 0}, Vec3{X + 2*w, w, Z + 2*w}); err != nil {
				return nil, err
			}
			if in.Ceiling {
				if err := box("Ceiling", in.CeilMaterial, Vec3{0, H, 0}, Vec3{X + 2*w, w, Z + 2*w}); err != nil {
					return nil, err
				}
			}
			for _, side := range []string{"north", "south", "east", "west"} {
				along, l := 0, X+2*w // (north and south span the corners)
				at := Vec3{0, 0, -(Z + w) / 2}
				switch side {
				case "south":
					at[2] = (Z + w) / 2
				case "east":
					along, l, at = 2, Z, Vec3{(X + w) / 2, 0, 0}
				case "west":
					along, l, at = 2, Z, Vec3{-(X + w) / 2, 0, 0}
				}
				type gap struct{ a, b, h float64 }
				gaps := []gap{}
				for _, d := range in.Doors {
					if d.Wall != side {
						if !has([]string{"north", "south", "east", "west"}, d.Wall) {
							return nil, Errf("bad_argument", "a door's wall is north, south, east or west")
						}
						continue
					}
					if d.Width <= 0 {
						d.Width = 2
					}
					if d.Height <= 0 {
						d.Height = 2.6
					}
					g := gap{d.Offset - d.Width/2, d.Offset + d.Width/2, math.Min(d.Height, H)}
					in := X
					if along == 2 {
						in = Z
					}
					if g.a < -in/2-1e-9 || g.b > in/2+1e-9 {
						return nil, Errf("bad_argument", "a door of the %s wall reaches past it", side)
					}
					k := 0
					for k < len(gaps) && gaps[k].a < g.a {
						k++
					}
					gaps = append(gaps[:k:k], append([]gap{g}, gaps[k:]...)...)
				}
				piece := func(name string, a, b, y, h float64) error {
					p, z := at, Vec3{w, h, w}
					p[along] += (a + b) / 2
					p[1] = y
					z[along] = b - a
					return box(name, in.WallMaterial, p, z)
				}
				title, from := strings.ToUpper(side[:1])+side[1:]+" wall", -l/2
				for _, g := range gaps {
					if g.a < from-1e-9 {
						return nil, Errf("bad_argument", "two doors of the %s wall overlap", side)
					}
					if err := piece(title, from, g.a, 0, H); err != nil {
						return nil, err
					}
					if err := piece(title+" lintel", g.a, g.b, g.h, H-g.h); err != nil {
						return nil, err
					}
					from = g.b
				}
				if err := piece(title, from, l/2, 0, H); err != nil {
					return nil, err
				}
			}
			return map[string]any{"room": r, "objects": made, "floorY": in.Position[1]}, nil
		})
	})
	op("object_create", 0, "Adds one object: kind actor (a game actor: enemy, character, chest, scenery), shape (a solid with a material), mesh (an imported model), collision (an invisible solid box) warp (a volume that takes Link to a scene or map) or arrival (a named place a warp can lead to, facing its y rotation). Answers with the object as made.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Kind string `json:"kind" req:"1" enum:"actor,shape,mesh,collision,warp,trigger,arrival"`
		objectIn
	}) (any, error) {
		return c.S.Edit(c.By, "Create "+in.Kind, func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			return addObject(t, s, in.Kind, &in.objectIn)
		})
	})
	op("object_create_many", 0, "Adds up to 500 objects as one change: all of them, or none when one is refused (the error names which).", func(_ context.Context, c *Call, in struct {
		sceneRef
		Objects []struct {
			Kind string `json:"kind" req:"1" enum:"actor,shape,mesh,collision,warp,trigger,arrival"`
			objectIn
		} `json:"objects" req:"1"`
	}) (any, error) {
		if len(in.Objects) == 0 || len(in.Objects) > 500 {
			return nil, Errf("bad_argument", "1 to 500 objects")
		}
		return c.S.Edit(c.By, "Create "+itoa(len(in.Objects))+" objects", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			out := []any{}
			for i := range in.Objects {
				o, err := addObject(t, s, in.Objects[i].Kind, &in.Objects[i].objectIn)
				if err != nil {
					e := AsError(err)
					return nil, &Error{Code: e.Code, Message: "objects[" + itoa(i) + "]: " + e.Message, Hint: e.Hint, Details: e.Details}
				}
				out = append(out, map[string]any{"id": o.ID, "name": o.Name, "kind": o.Kind, "position": o.Position})
			}
			return map[string]any{"made": out}, nil
		})
	})
	op("object_get", read, "One object with every property and its bounds in the world.", func(_ context.Context, c *Call, in struct {
		sceneRef
		ID string `json:"id" req:"1"`
	}) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			o, err := selectObjects(s, []string{in.ID})
			if err != nil {
				return nil, err
			}
			lo, hi := ObjectBounds(t.P, o[0])
			return map[string]any{"object": o[0], "bounds": map[string]any{"min": lo, "max": hi, "approximate": o[0].Kind == KindActor}}, nil
		})
	})
	op("object_update", 0, "Changes properties of one or more objects; what is left out stays. Answers with them as they are now.", func(_ context.Context, c *Call, in struct {
		sceneRef
		IDs []string `json:"ids" req:"1"`
		objectIn
	}) (any, error) {
		return c.S.Edit(c.By, "Change "+plural(len(in.IDs), "object"), func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			list, err := selectObjects(s, in.IDs)
			if err != nil {
				return nil, err
			}
			for _, o := range list {
				if err := in.objectIn.apply(t, s, o); err != nil {
					return nil, err
				}
			}
			return map[string]any{"objects": list}, nil
		})
	})
	op("object_transform", 0, "Moves, turns or resizes objects relative to where they are, together about pivot when given.", func(_ context.Context, c *Call, in struct {
		sceneRef
		IDs   []string `json:"ids" req:"1"`
		Move  Vec3     `json:"move" doc:"Metres."`
		Yaw   float64  `json:"yaw" doc:"Degrees about the up axis."`
		Scale float64  `json:"scale" doc:"Times their size; 1 when left out."`
		Pivot *Vec3    `json:"pivot" doc:"The point they turn and grow about; left out, each its own."`
	}) (any, error) {
		return c.S.Edit(c.By, "Move "+plural(len(in.IDs), "object"), func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			list, err := selectObjects(s, in.IDs)
			if err != nil {
				return nil, err
			}
			k := in.Scale
			if k == 0 {
				k = 1
			}
			if k < 0 || !finite(in.Move) {
				return nil, Errf("bad_argument", "scale above 0, move three finite numbers")
			}
			for _, o := range list {
				if in.Pivot != nil {
					d := geom.V3{}
					for i := range d {
						d[i] = (o.Position[i] - in.Pivot[i]) * k
					}
					d = geom.Rotate(geom.V3{0, in.Yaw, 0}, d)
					for i := range d {
						o.Position[i] = in.Pivot[i] + d[i]
					}
				}
				r := geom.Place(geom.Solid{Rotation: geom.V3(o.Rotation)}, geom.V3{}, geom.V3{0, in.Yaw, 0})
				if in.Yaw != 0 {
					o.Rotation = Vec3(r.Rotation)
				}
				for i := range o.Position {
					o.Position[i] += in.Move[i]
					o.Scale[i] *= k
				}
			}
			return map[string]any{"objects": list}, nil
		})
	})
	op("object_place", 0, "Sets where many objects are, each its own, as one change.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Items []struct {
			ID       string `json:"id" req:"1"`
			Position *Vec3  `json:"position"`
			Rotation *Vec3  `json:"rotation"`
			Scale    *Vec3  `json:"scale"`
		} `json:"items" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Move "+plural(len(in.Items), "object"), func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			for _, i := range in.Items {
				o := s.Object(i.ID)
				if o == nil {
					return nil, Errf("not_found", "no object %s", i.ID)
				}
				p := objectIn{Position: i.Position, Rotation: i.Rotation, Scale: i.Scale}
				if err := p.apply(t, s, o); err != nil {
					return nil, err
				}
			}
			return map[string]any{"moved": len(in.Items)}, nil
		})
	})
	op("object_duplicate", 0, "Copies objects, count times, each copy offset from the last (rows of pillars, fences).", func(_ context.Context, c *Call, in struct {
		sceneRef
		IDs    []string `json:"ids" req:"1"`
		Offset Vec3     `json:"offset"`
		Count  int      `json:"count" doc:"1 when left out, at most 100."`
	}) (any, error) {
		return c.S.Edit(c.By, "Duplicate "+plural(len(in.IDs), "object"), func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			list, err := selectObjects(s, in.IDs)
			if err != nil {
				return nil, err
			}
			if in.Count == 0 {
				in.Count = 1
			}
			if in.Count < 0 || in.Count > 100 || len(s.Objects)+in.Count*len(list) > 4000 || !finite(in.Offset) {
				return nil, Errf("bad_argument", "count is 1 to 100, and a scene holds 4000 objects")
			}
			made := []*Object{}
			for n := 1; n <= in.Count; n++ {
				for _, o := range list {
					x := clone(o)
					x.ID = NewID("o")
					for k := range x.Position {
						x.Position[k] += in.Offset[k] * float64(n)
					}
					s.Objects = append(s.Objects, x)
					made = append(made, x)
				}
			}
			return map[string]any{"made": made}, nil
		})
	})
	op("object_delete", destroys, "Deletes objects of the scene. More than 10 at once needs confirm. Undo brings them back.", func(_ context.Context, c *Call, in struct {
		sceneRef
		IDs     []string `json:"ids" req:"1"`
		Confirm bool     `json:"confirm"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete "+plural(len(in.IDs), "object"), func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			list, err := selectObjects(s, in.IDs)
			if err != nil {
				return nil, err
			}
			if len(list) > 10 {
				if err := confirmed(in.Confirm, "deletes "+itoa(len(list))+" objects", nil); err != nil {
					return nil, err
				}
			}
			gone := map[*Object]bool{}
			for _, o := range list {
				gone[o] = true
			}
			keep := []*Object{}
			for _, o := range s.Objects {
				if !gone[o] {
					keep = append(keep, o)
				}
			}
			s.Objects = keep
			return map[string]any{"deleted": in.IDs, "left": len(keep)}, nil
		})
	})
	op("object_find", read, "Finds objects by name or actor (a * pattern or part of the name), kind, or distance from a point.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Match  string  `json:"match"`
		Kind   string  `json:"kind"`
		Near   *Vec3   `json:"near"`
		Within float64 `json:"within" doc:"Metres from near; 10 when left out."`
	}) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if in.Within == 0 {
				in.Within = 10
			}
			out := []any{}
			for _, o := range s.Objects {
				if in.Kind != "" && o.Kind != in.Kind || in.Match != "" && !matches(in.Match, o.Name) && !matches(in.Match, o.Actor) {
					continue
				}
				m := map[string]any{"id": o.ID, "name": o.Name, "kind": o.Kind, "actor": o.Actor, "position": o.Position}
				if in.Near != nil {
					d := dist(o.Position, *in.Near)
					if d > in.Within {
						continue
					}
					m["distance"] = d
				}
				out = append(out, m)
			}
			return map[string]any{"found": out}, nil
		})
	})
	op("collision_generate", 0, "Works out collision boxes for an imported model that follow its surface (hollow inside, so a building can be entered), and keeps them on the model for every object that uses collision auto.", func(_ context.Context, c *Call, in struct {
		Mesh     string  `json:"mesh" req:"1" doc:"The imported model's id."`
		Cell     float64 `json:"cell" doc:"Detail in metres; chosen from its size when left out."`
		MaxBoxes int     `json:"maxBoxes" doc:"At most this many, 48 when left out, 256 at most."`
	}) (any, error) {
		if in.MaxBoxes <= 0 {
			in.MaxBoxes = 48
		}
		return c.S.Edit(c.By, "Generate collision", func(t *Tx) (any, error) {
			m := t.P.Mesh(in.Mesh)
			if m == nil {
				return nil, Errf("not_found", "no imported model %q", in.Mesh)
			}
			g, err := readMesh(t.s.dir, m.File)
			if err != nil {
				return nil, err
			}
			b, cell, err := geom.Fit(g, in.Cell, min(in.MaxBoxes, 256))
			if err != nil {
				return nil, Errf("failed", "%v", err)
			}
			m.Colliders = nil
			for _, s := range b {
				m.Colliders = append(m.Colliders, Collider{Vec3(s.Center), Vec3(s.Rotation), Vec3(s.Size)})
			}
			return map[string]any{"mesh": m.ID, "boxes": len(b), "cell": cell, "colliders": m.Colliders}, nil
		})
	})
	op("environment_set", 0, "Sets a scene's atmosphere for playtests: the hour, whether time stands still, and any of the engine's own settings by key (fog and picture; game_settings lists them while the game runs). These are applied live to the running game and are not part of the exported mod: for lighting a mod ships, change the game's data with data_patch_add.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Hour       *int               `json:"hour" doc:"0 to 23; -1 leaves the clock alone."`
		FreezeTime *bool              `json:"freezeTime"`
		Settings   map[string]float64 `json:"settings" doc:"Setting key to value, merged in: fog_ground_near_density, fog_sky_enabled, picture_brightness..."`
		Clear      []string           `json:"clear" doc:"Settings to leave alone again."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change environment", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			e := &s.Environment
			if in.Hour != nil {
				if *in.Hour > 23 || *in.Hour < -1 {
					return nil, Errf("bad_argument", "hour is 0 to 23, or -1")
				}
				e.Hour = in.Hour
				if *in.Hour < 0 {
					e.Hour = nil
				}
			}
			if in.FreezeTime != nil {
				e.FreezeTime = *in.FreezeTime
			}
			if e.Settings == nil {
				e.Settings = map[string]float64{}
			}
			for k, v := range in.Settings {
				e.Settings[k] = v
			}
			for _, k := range in.Clear {
				delete(e.Settings, k)
			}
			return e, nil
		})
	})
}

func matches(p, s string) bool {
	p, s = strings.ToLower(p), strings.ToLower(s)
	if !strings.ContainsAny(p, "*?") {
		return strings.Contains(s, p)
	}
	ok, _ := path.Match(p, s)
	return ok
}
func dist(a, b Vec3) float64 {
	return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
}
