package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"ootstudio/internal/terrain"
)

// ZoneMap says whether a map's name is one the studio makes for a zone.
func ZoneMap(name string) bool { return zoneRe.MatchString(name) }

var zoneRe = regexp.MustCompile(`^Zn[0-9a-f]{6}_[A-Za-z0-9]{1,32}_Child$`)

// zoneMap names a new zone's map: by the project, so that two mods' never meet, and by the scene. Its ending is the
// engine's own for a map's first version; Link of either age goes there.
func zoneMap(t *Tx, name string) string {
	h := sha256.Sum256([]byte(t.P.ID))
	b, up := "", true
	for _, r := range name {
		switch {
		case r > 127 || !(unicode.IsLetter(r) || unicode.IsDigit(r)):
			up = true
		case up:
			b, up = b+string(unicode.ToUpper(r)), false
		default:
			b += string(r)
		}
	}
	if b == "" {
		b = "Area"
	}
	b = b[:min(len(b), 28)]
	taken := map[string]bool{}
	for _, s := range *t.Scenes {
		taken[strings.ToLower(s.Map)] = true
	}
	for n := 1; ; n++ {
		k := b
		if n > 1 {
			k += itoa(n)
		}
		if m := "Zn" + hex.EncodeToString(h[:3]) + "_" + k + "_Child"; !taken[strings.ToLower(m)] {
			return m
		}
	}
}

func (t *Tx) zoneSet(s *Scene, like string, reach *float64) error {
	z := Zone{Reach: 500}
	if s.Zone != nil {
		z = *s.Zone
	}
	if like != "" {
		z.Like = like
	}
	if z.Like == "" {
		z.Like = t.s.Engine.Capabilities().ZoneLike
	}
	if ZoneMap(z.Like) {
		return Errf("bad_argument", "like names one of the game's own maps").WithHint("map_list")
	}
	if reach != nil {
		z.Reach = *reach
	}
	if !(z.Reach >= 50 && z.Reach <= 2000) {
		return Errf("bad_argument", "reach is 50 to 2000 metres")
	}
	s.Zone = &z
	return nil
}

func init() {
	op("zone_create", 0, "Creates a new area of the project's own and opens it: a map the game loads by itself, separate from every map it came with. It starts empty, with nothing of the game's in it: add ground (terrain_create), rooms, models and actors, a spawn, and a warp in another scene that leads to it. It takes the sky, light, weather and sounds of a map of the game's.",
		func(_ context.Context, c *Call, in struct {
			Name  string   `json:"name" req:"1"`
			Like  string   `json:"like" doc:"The game's map whose sky, light, weather and sounds it takes, by its full name from map_list, such as HyruleField_Child or IceCavern."`
			Reach *float64 `json:"reach" doc:"Metres from its middle to its edges, 50 to 2000; 500 when left out."`
			Notes string   `json:"notes"`
			Spawn *Vec3    `json:"spawn" doc:"Where Link arrives; 0,0,0 when left out."`
			Yaw   float64  `json:"yaw" doc:"The way he faces there, degrees."`
		}) (any, error) {
			if strings.TrimSpace(in.Name) == "" {
				return nil, Errf("bad_argument", "a zone has a name")
			}
			if !c.S.Engine.Capabilities().NewMaps {
				return nil, Errf("unsupported", "this engine loads no map that is not the game's")
			}
			return c.S.Edit(c.By, "Create zone "+in.Name, func(t *Tx) (any, error) {
				id := Slug(in.Name)
				for n := 2; ; n++ {
					if _, err := find(*t.Scenes, id, ""); err != nil {
						break
					}
					id = Slug(in.Name) + "-" + itoa(n)
				}
				s := &Scene{ID: id, Name: in.Name, Map: zoneMap(t, in.Name), Notes: in.Notes, Enabled: true, Rooms: []*Room{}, Objects: []*Object{}, Overrides: map[string]*Override{},
					Spawn: Spawn{Set: true, Yaw: in.Yaw}}
				if in.Spawn != nil {
					if !finite(*in.Spawn) {
						return nil, Errf("bad_argument", "spawn: three finite numbers")
					}
					s.Spawn.Position = *in.Spawn
				}
				if err := t.zoneSet(s, in.Like, in.Reach); err != nil {
					return nil, err
				}
				*t.Scenes = append(*t.Scenes, s)
				if t.P.StartScene == "" {
					t.P.StartScene = id
				}
				t.s.active = id
				return summary(t.P, s), nil
			})
		})
	op("zone_from_scene", 0, "Moves a scene out of the game's map that hosts it into a map of its own: everything the scene adds goes along, at the same places; nothing of the host map does. Undo, or scene_update with a map, takes it back.",
		func(_ context.Context, c *Call, in struct {
			sceneRef
			Like        string   `json:"like" doc:"The game's map whose sky, light, weather and sounds it takes; left out, the host it had."`
			Reach       *float64 `json:"reach"`
			DropChanges bool     `json:"dropChanges" doc:"Lets go of the scene's changes to the host map's own placements, which a map of its own has none of."`
		}) (any, error) {
			if !c.S.Engine.Capabilities().NewMaps {
				return nil, Errf("unsupported", "this engine loads no map that is not the game's")
			}
			return c.S.Edit(c.By, "Give the scene its own zone", func(t *Tx) (any, error) {
				s, err := t.Scene(in.Scene)
				if err != nil {
					return nil, err
				}
				if s.Zone != nil {
					return nil, Errf("conflict", "%s is a zone of its own already", s.ID).WithHint("zone_update changes it")
				}
				if n := len(s.Overrides); n > 0 && !in.DropChanges {
					return nil, Errf("conflict", "the scene changes %d of %s's own placements, which would be lost", n, s.Map).WithHint("dropChanges: true lets them go")
				}
				if in.Like == "" {
					in.Like = s.Map
				}
				if err := t.zoneSet(s, in.Like, in.Reach); err != nil {
					return nil, err
				}
				s.Map, s.Overrides = zoneMap(t, s.Name), map[string]*Override{}
				if !s.Spawn.Set { // (its host's own entrance is gone)
					s.Spawn = Spawn{Set: true}
					for _, o := range s.Objects {
						if o.Kind == KindTerrain {
							lo, hi := ObjectBounds(t.P, o)
							s.Spawn.Position = Vec3{o.Position[0], (lo[1] + hi[1]) / 2, o.Position[2]}
							if f, err := LoadTerrain(t.s.dir, o.Terrain); err == nil {
								if h, ok := f.Height(0, 0); ok {
									s.Spawn.Position[1] = o.Position[1] + h + 0.1
								}
							}
							break
						}
					}
				}
				return summary(t.P, s), nil
			})
		})
	op("map_arrivals", read, "The named places of one of the game's maps where a door can set Link down, for a warp's arrival.", func(ctx context.Context, c *Call, in struct {
		Map string `json:"map" req:"1" doc:"Its full name, from map_list."`
	}) (any, error) {
		l, err := c.S.Engine.Arrivals(ctx, in.Map)
		if err != nil {
			return nil, err
		}
		return map[string]any{"map": in.Map, "arrivals": l}, nil
	})
	op("zone_update", 0, "Changes a zone: the game's map it looks and sounds like, or how far it reaches.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Like  string   `json:"like"`
		Reach *float64 `json:"reach"`
	}) (any, error) {
		return c.S.Edit(c.By, "Change zone", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if s.Zone == nil {
				return nil, Errf("conflict", "scene %s is hosted by %s: it is no zone of its own", s.ID, s.Map).WithHint("zone_from_scene makes it one")
			}
			if err := t.zoneSet(s, in.Like, in.Reach); err != nil {
				return nil, err
			}
			return summary(t.P, s), nil
		})
	})
	op("zone_woods", 0, "Far woods of a zone: the game's own distant trees, which face the camera and cost next to nothing, by the thousand, for hills Link does not reach. Takes all of them anew; an empty list takes them away. Within 1000 m of the middle.", func(_ context.Context, c *Call, in struct {
		sceneRef
		File  string  `json:"file" doc:"A text file on this PC, a tree a line: x y z kind width height, in world metres; kind by number."`
		Trees [][]any `json:"trees" doc:"Or the trees themselves: [x, y, z, kind, width, height]. Kinds: pine, broadleaf, broadleaf2, broadleaf3, dark pine, snowy pine, fir."`
	}) (any, error) {
		var out strings.Builder
		n := 0
		add := func(x, y, z, w, h float64, kind int) error {
			for _, v := range []float64{x, y, z} {
				if !(math.Abs(v) < 1010) {
					return Errf("bad_argument", "tree %d is past 1000 m from the middle", n)
				}
			}
			if kind < 0 || kind > 10 || !(w > 0 && w < 40) || !(h > 0 && h < 60) {
				return Errf("bad_argument", "tree %d: its kind, width or height", n)
			}
			n++
			fmt.Fprintf(&out, "%.2f %.2f %.2f %d %.1f %.1f\n", x, y, z, kind, w, h)
			return nil
		}
		if in.File != "" {
			b, err := os.ReadFile(in.File)
			if err != nil {
				return nil, Errf("missing_file", "%v", err)
			}
			for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
				var x, y, z, w, h float64
				var k int
				if _, err := fmt.Sscan(l, &x, &y, &z, &k, &w, &h); err != nil {
					return nil, Errf("bad_argument", "line %d: %v", n+1, err)
				}
				if err := add(x, y, z, w, h, k); err != nil {
					return nil, err
				}
			}
		}
		for _, t := range in.Trees {
			if len(t) != 6 {
				return nil, Errf("bad_argument", "a tree is [x, y, z, kind, width, height]")
			}
			v := [6]float64{}
			for i, q := range t {
				if s, ok := q.(string); ok && i == 3 {
					k, ok := terrain.Woods[s]
					if !ok {
						return nil, Errf("bad_argument", "no far tree %s: %s", s, strings.Join(keysOf(terrain.Woods), ", "))
					}
					v[i] = float64(k)
				} else if f, ok := q.(float64); ok {
					v[i] = f
				} else {
					return nil, Errf("bad_argument", "a tree is [x, y, z, kind, width, height]")
				}
			}
			if err := add(v[0], v[1], v[2], v[4], v[5], int(v[3])); err != nil {
				return nil, err
			}
		}
		if n > 60000 {
			return nil, Errf("bad_argument", "%d trees: at most 60000", n)
		}
		return c.S.Edit(c.By, "Far woods", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if s.Zone == nil {
				return nil, Errf("conflict", "scene %s is hosted by %s: it is no zone of its own", s.ID, s.Map)
			}
			z := *s.Zone
			z.Woods = ""
			if n > 0 {
				sum := sha256.Sum256([]byte(out.String()))
				z.Woods = "woods/" + hex.EncodeToString(sum[:6]) + ".txt"
				p := filepath.Join(t.s.dir, filepath.FromSlash(z.Woods))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(p, []byte(out.String()), 0o644); err != nil {
					return nil, err
				}
			}
			s.Zone = &z
			return map[string]any{"trees": n}, nil
		})
	})
}
