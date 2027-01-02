package core

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/geom"
)

var modID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,38}/[a-z0-9][a-z0-9-]{0,62}$`)
var semver = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// Guide is what an agent reads first (docs/AGENTS.md is made of it).
const Guide = `OOT Studio makes new areas for the game and changes its own maps, and compiles them into a Longshot mod.

Units and axes: metres, Y up, rotations in degrees. An object's position is the centre of its base. North is -z, east +x. yaw 0 faces +z, 90 faces +x.

A usual order of work
1. studio_status: is the engine ready, is a project open. project_create or project_open.
2. For a new area, zone_create: a map of its own, empty, that takes its sky, light and sounds from one of the game's (map_list). To change a map the game has, scene_create over it. zone_from_scene moves what a scene added into a map of its own. Set spawn to stand on your own ground.
3. room_build for floors, walls and doorways. object_create or object_create_many for the rest: shape (box, plane, wedge, stairs, cylinder, cone, sphere) with material_list's materials, actor from asset_search, mesh from asset_import, collision for invisible walls, warp to join areas (to a scene, at its spawn or at an arrival object of it; to a map of the game's, at one of map_arrivals).
4. scene_validate, then viewport_screenshot to look at it.
   For outdoor ground, terrain_create, then terrain_form (hills, mountain, river, cliff...), terrain_fill and terrain_paint for its layers, terrain_scatter for trees and rocks, terrain_water for lakes. terrain_height finds where to stand things. In a playtest, terrain_check proves the ground is solid.
5. project_build runs the engine's own checker. playtest_start plays the scene; playtest_status until phase is "in scene"; then game_screenshot, game_state, game_actors, game_log.
6. While it plays, edit and call playtest_apply: actors and spawn follow at once; new solids need the restart it offers.

Anything these do not cover
- Gameplay: script_write adds TypeScript of the project's own to the mod (new enemy behaviour, quests, HUD, cameras, rules). Look calls up with api_search first; project_build checks the code and works out its permissions.
- The running game, now: game_run runs code in the playtest and answers with its value (playtest_start fullAccess: true for camera, HUD, map, animations). game_player, game_item, game_flag, game_event and game_travel are the common ones.
- The game's data: data_files, data_read, data_patch_add change any value. mod_file_write puts a file of your own in the mod.
- Story: event_create (what sets it off, conditions, steps: dialogue, choices, items, flags, things that vanish or appear), with trigger boxes made by object_create kind trigger; cutscene_create (camera keys and cues); title_update for the title screen. event_run and cutscene_play show them in a playtest at once. event_read writes out one of the game's own events, to learn from.
- Places and models of Majora's Mask 3D, from the player's own dump: mm_source, mm_places, mm_place_import (Clock Town's squares, Termina Field, temples, each an area of its own, its textures the closest of the remake's), mm_models, mm_model_import, mm_imports and mm_texture_swap to change what each texture wears, mm_ground to turn a place's ground into terrain, mm_export for Blender. None of it goes into an exported mod.
- Many small steps: batch runs them in one call. song_create, minimap_draw: ocarina songs and an area's map.
Never say something works in the game until game_state, game_screenshot, terrain_check or game_run has shown it there.

Every change is saved at once and can be undone (undo). Deleting much asks for confirm: true. Errors carry a code, a message and often a hint.`

func init() {
	op("studio_status", read, "The studio's state: the open project and scene, whether the engine was found and works, whether a playtest runs, what this engine and game can do, and a short guide to working here. Call it first.", func(_ context.Context, c *Call, _ none) (any, error) {
		m := map[string]any{"engine": c.S.Engine.Status(), "capabilities": c.S.Engine.Capabilities(), "guide": Guide,
			"projects": c.S.Projects(), "editorWindows": c.S.Clients(), "jobs": c.S.Jobs.List(), "rev": c.S.Rev(), "files": c.S.Stamp()}
		if p, sc, dir, err := c.S.Copy(); err == nil {
			ids := []string{}
			for _, s := range sc {
				ids = append(ids, s.ID)
			}
			c.S.mu.Lock()
			active := c.S.active
			c.S.mu.Unlock()
			m["project"] = map[string]any{"folder": filepath.Base(dir), "path": dir, "id": p.ID, "name": p.Name, "scenes": ids, "openScene": active,
				"materials": len(p.Materials), "importedModels": len(p.Meshes), "dataPatches": len(p.DataPatches)}
		}
		return m, nil
	})
	op("project_list", read, "The projects on this PC, last changed first.", func(_ context.Context, c *Call, _ none) (any, error) {
		return map[string]any{"projects": c.S.Projects()}, nil
	})
	op("project_create", 0, "Creates a project with a set of starting materials and opens it.", func(_ context.Context, c *Call, in struct {
		Name string `json:"name" req:"1"`
	}) (any, error) {
		if strings.TrimSpace(in.Name) == "" {
			return nil, Errf("bad_argument", "a project has a name")
		}
		if err := c.S.Create(c.By, in.Name, c.S.Engine.Capabilities().Game); err != nil {
			return nil, err
		}
		return c.S.View(func(t *Tx) (any, error) { return t.P, nil })
	})
	op("project_open", 0, "Opens a project by its folder's name. The one open is saved already; its undo history ends.", func(_ context.Context, c *Call, in struct {
		Folder string `json:"folder" req:"1"`
	}) (any, error) {
		if err := c.S.Open(c.By, in.Folder); err != nil {
			return nil, err
		}
		return c.S.View(func(t *Tx) (any, error) { return t.P, nil })
	})
	op("project_update", 0, "Changes the project's name, version, description, mod id or start scene.", func(_ context.Context, c *Call, in struct {
		Name        *string `json:"name"`
		Version     *string `json:"version" doc:"major.minor.patch"`
		Description *string `json:"description"`
		ID          *string `json:"id" doc:"The mod's id, owner/name. Changing it changes every id the game knows the mod's things by."`
		License     *string `json:"license" doc:"An SPDX name such as MIT: a mod repository takes no release without one."`
		StartScene  *string `json:"startScene"`
	}) (any, error) {
		return c.S.Edit(c.By, "Change project", func(t *Tx) (any, error) {
			p := t.P
			if in.ID != nil {
				if !modID.MatchString(*in.ID) || strings.HasPrefix(*in.ID, "system/") {
					return nil, Errf("bad_argument", "a mod's id is owner/name: small letters, digits and -")
				}
				p.ID = *in.ID
			}
			if in.Version != nil {
				if !semver.MatchString(*in.Version) {
					return nil, Errf("bad_argument", "version is major.minor.patch")
				}
				p.Version = *in.Version
			}
			if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
				p.Name = *in.Name
			}
			if in.Description != nil {
				p.Description = *in.Description
			}
			if in.License != nil {
				p.License = *in.License
			}
			if in.StartScene != nil {
				if _, err := find(*t.Scenes, *in.StartScene, ""); err != nil {
					return nil, err
				}
				p.StartScene = *in.StartScene
			}
			return p, nil
		})
	})
	op("scene_save", 0, "Every change is written to disk as it is made; this says where the scene is and confirms its file is there.", func(_ context.Context, c *Call, in sceneRef) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if err := t.s.write(); err != nil {
				return nil, Errf("save_failed", "%v", err)
			}
			f := filepath.Join(t.s.dir, "scenes", s.ID+".json")
			i, err := os.Stat(f)
			if err != nil {
				return nil, err
			}
			return map[string]any{"file": f, "bytes": i.Size()}, nil
		})
	})
	op("undo", 0, "Undoes the last change, whoever made it (the editor's window or an agent: history says).", func(_ context.Context, c *Call, _ none) (any, error) { return c.S.Step(c.By, false) })
	op("redo", 0, "Makes the last undone change again.", func(_ context.Context, c *Call, _ none) (any, error) { return c.S.Step(c.By, true) })
	op("history", read, "The last changes, newest first, and who made each.", func(_ context.Context, c *Call, _ none) (any, error) {
		return map[string]any{"changes": c.S.History(50)}, nil
	})
	op("job_status", read, "A long job's state, log and result (a map export, a build). Waits up to wait seconds for it to end.", func(ctx context.Context, c *Call, in struct {
		ID   string  `json:"id" doc:"Left out: every job."`
		Wait float64 `json:"wait" doc:"0 to 50."`
	}) (any, error) {
		if in.ID == "" {
			return map[string]any{"jobs": c.S.Jobs.List()}, nil
		}
		return c.S.Jobs.Wait(ctx, in.ID, time.Duration(math.Min(50, math.Max(0, in.Wait))*float64(time.Second)))
	})
	op("job_cancel", 0, "Stops a job.", func(_ context.Context, c *Call, in struct {
		ID string `json:"id" req:"1"`
	}) (any, error) {
		return map[string]any{"cancelled": in.ID}, c.S.Jobs.Cancel(in.ID)
	})

	// ---- materials ----
	op("material_list", read, "The project's materials and the patterns one can be made of.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			return map[string]any{"materials": t.P.Materials, "patterns": PatternNames}, nil
		})
	})
	type matIn struct {
		Name      *string  `json:"name"`
		Pattern   *string  `json:"pattern" enum:"flat,brick,cobble,planks,grass,dirt,sand,plaster,tiles,metal,image,game"`
		Over      *float64 `json:"over" doc:"pattern game with imageFile: the picture is painted over the game's texture, which repeats this many times across it. The game's relief and gloss stay."`
		Texture   *string  `json:"texture" doc:"pattern game: one of the game's textures by name (asset_search type textures, ending _Alb). It stays on this PC: a mod made to share must not wear it."`
		Color     *string  `json:"color" doc:"#rrggbb, multiplied into the pattern."`
		ImageFile *string  `json:"imageFile" doc:"pattern image: a PNG on this PC, copied into the project. It should tile."`
		Roughness *float64 `json:"roughness" doc:"0 to 1."`
		Metallic  *float64 `json:"metallic" doc:"0 to 1."`
		TileSize  *float64 `json:"tileSize" doc:"Metres one repeat covers, 0.1 to 100."`
	}
	apply := func(t *Tx, m *Material, in *matIn) error {
		if in.Name != nil {
			m.Name = *in.Name
		}
		if in.Texture != nil {
			m.Texture, m.Pattern = strings.TrimSuffix(*in.Texture, "_Alb"), "game"
		}
		if in.Pattern != nil {
			m.Pattern = *in.Pattern
		}
		if in.Color != nil {
			m.Color = strings.ToLower(*in.Color)
		}
		if in.Roughness != nil {
			m.Roughness = *in.Roughness
		}
		if in.Metallic != nil {
			m.Metallic = *in.Metallic
		}
		if in.TileSize != nil {
			m.TileSize = *in.TileSize
		}
		if in.ImageFile != nil {
			b, err := os.ReadFile(*in.ImageFile)
			if err != nil {
				return Errf("missing_file", "%v", err)
			}
			w, h, err := pngSize(b)
			if err != nil || w > 4096 || h > 4096 {
				return Errf("bad_argument", "%s: a PNG of at most 4096 pixels a side", *in.ImageFile)
			}
			rel := "textures/" + m.ID + ".png"
			if err := os.MkdirAll(filepath.Join(t.s.dir, "textures"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(t.s.dir, filepath.FromSlash(rel)), b, 0o644); err != nil {
				return err
			}
			m.Image, m.Pattern = rel, "image"
			if m.Texture != "" && in.Over != nil {
				m.Pattern = "game"
			}
		}
		if in.Over != nil {
			if !(*in.Over >= 0 && *in.Over <= 64) {
				return Errf("bad_argument", "over is 0 to 64")
			}
			m.Over = *in.Over
		}
		if !has(PatternNames, m.Pattern) {
			return Errf("bad_argument", "pattern is one of %s", strings.Join(PatternNames, ", "))
		}
		if m.Pattern == "game" && m.Texture == "" {
			return Errf("bad_argument", "pattern game needs texture")
		}
		if m.Pattern == "image" && m.Image == "" {
			return Errf("bad_argument", "pattern image needs imageFile")
		}
		if _, err := geom.Color(m.Color); err != nil {
			return Errf("bad_argument", "%v", err)
		}
		if m.Roughness < 0 || m.Roughness > 1 || m.Metallic < 0 || m.Metallic > 1 || m.TileSize < 0.1 || m.TileSize > 100 {
			return Errf("bad_argument", "roughness and metallic are 0 to 1, tileSize 0.1 to 100")
		}
		return nil
	}
	op("material_create", 0, "Creates a material: a built-in pattern or a PNG, with a tint, roughness and metal.", func(_ context.Context, c *Call, in struct{ matIn }) (any, error) {
		return c.S.Edit(c.By, "Create material", func(t *Tx) (any, error) {
			n := "Material"
			if in.Name != nil {
				n = *in.Name
			}
			m := &Material{ID: Slug(n), Name: n, Pattern: "flat", Color: "#ffffff", Roughness: 0.8, TileSize: 2}
			for k := 2; t.P.Material(m.ID) != nil; k++ {
				m.ID = Slug(n) + "-" + itoa(k)
			}
			t.P.Materials = append(t.P.Materials, m)
			return m, apply(t, m, &in.matIn)
		})
	})
	op("material_update", 0, "Changes a material; every object that has it changes.", func(_ context.Context, c *Call, in struct {
		ID string `json:"id" req:"1"`
		matIn
	}) (any, error) {
		return c.S.Edit(c.By, "Change material", func(t *Tx) (any, error) {
			m := t.P.Material(in.ID)
			if m == nil {
				return nil, Errf("not_found", "no material %s", in.ID)
			}
			return m, apply(t, m, &in.matIn)
		})
	})
	op("material_delete", destroys, "Deletes a material nothing uses.", func(_ context.Context, c *Call, in struct {
		ID string `json:"id" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete material", func(t *Tx) (any, error) {
			n := 0
			for _, s := range *t.Scenes {
				for _, o := range s.Objects {
					if o.Material == in.ID {
						n++
					}
				}
			}
			if n > 0 {
				return nil, Errf("in_use", "%s has it", plural(n, "object")).WithHint("give them another first")
			}
			for i, m := range t.P.Materials {
				if m.ID == in.ID {
					t.P.Materials = append(t.P.Materials[:i:i], t.P.Materials[i+1:]...)
					return map[string]any{"deleted": in.ID}, nil
				}
			}
			return nil, Errf("not_found", "no material %s", in.ID)
		})
	})

	// ---- the game's library ----
	op("asset_search", read, "Searches the game's own library, read from the player's copy: actors (what can be placed), models, textures, maps, sounds, items, messages, tables; or imported, this project's own models. match is part of a name or a * pattern; actors also have a category (Enemy, Npc, Obj, Item...). The first search of a session reads the game and can take a while.", func(ctx context.Context, c *Call, in struct {
		Type     string `json:"type" enum:"actors,models,textures,maps,sounds,items,messages,tables,imported" doc:"actors when left out."`
		Match    string `json:"match"`
		Category string `json:"category"`
		Offset   int    `json:"offset"`
		Limit    int    `json:"limit" doc:"50 when left out, 500 at most."`
	}) (any, error) {
		if in.Type == "" {
			in.Type = "actors"
		}
		if in.Limit <= 0 {
			in.Limit = 50
		}
		in.Limit = min(in.Limit, 500)
		if in.Type == "imported" {
			return c.S.View(func(t *Tx) (any, error) {
				out := []any{}
				for _, m := range t.P.Meshes {
					if in.Match == "" || matches(in.Match, m.Name) {
						out = append(out, m)
					}
				}
				return map[string]any{"type": "imported", "total": len(out), "items": out}, nil
			})
		}
		return c.S.Engine.SearchAssets(ctx, AssetQuery{in.Type, in.Match, in.Category, max(0, in.Offset), in.Limit})
	})
	op("asset_preview", 0, "Makes the previews (model and textures) of some of the game's actors, for the viewport. A job: its result names each model's file.", func(ctx context.Context, c *Call, in struct {
		Actors []string `json:"actors" req:"1" doc:"At most 200."`
		Wait   float64  `json:"wait"`
	}) (any, error) {
		if len(in.Actors) == 0 || len(in.Actors) > 200 {
			return nil, Errf("bad_argument", "1 to 200 actors")
		}
		sort.Strings(in.Actors)
		j := c.S.Jobs.Run("preview", strings.Join(in.Actors[:min(3, len(in.Actors))], ",")+"-"+itoa(len(in.Actors)), func(ctx context.Context, say func(string)) (any, error) {
			return c.S.Engine.Models(ctx, in.Actors, say)
		})
		return c.S.Jobs.Wait(ctx, j.ID, time.Duration(math.Min(50, in.Wait)*float64(time.Second)))
	})
	op("texture_read", 0, "Reads some of the game's textures out of the game file, for the viewport and for terrain layers. A job.", func(ctx context.Context, c *Call, in struct {
		Names []string `json:"names" req:"1" doc:"Full names, as asset_search type textures gives them. At most 60."`
		Wait  float64  `json:"wait"`
	}) (any, error) {
		if len(in.Names) == 0 || len(in.Names) > 60 {
			return nil, Errf("bad_argument", "1 to 60 textures")
		}
		j := c.S.Jobs.Run("textures", in.Names[0]+"-"+itoa(len(in.Names)), func(ctx context.Context, say func(string)) (any, error) {
			got, err := c.S.Engine.Textures(ctx, in.Names, say)
			out := []string{}
			for n := range got {
				out = append(out, n)
			}
			sort.Strings(out)
			return map[string]any{"read": out}, err
		})
		return c.S.Jobs.Wait(ctx, j.ID, time.Duration(math.Min(50, in.Wait)*float64(time.Second)))
	})
	op("asset_import", 0, "Imports a model of yours (.glb or .gltf, exported from Blender or another tool) into the project. Its materials become one texture; it stands on its base, centred.", func(ctx context.Context, c *Call, in struct {
		File      string  `json:"file" req:"1" doc:"Its path on this PC. A .lsmesh, the engine's own kind, is taken as it is: its own middle and texture places, for a material to dress. Pictures beside it by its name are its own: name.png its colours, name-normal.png, name-rough.png."`
		Name      string  `json:"name"`
		Height    float64 `json:"height" doc:"Metres tall to make it; left out, its own size."`
		Scale     float64 `json:"scale" doc:"Or a factor of its own size."`
		Yaw       float64 `json:"yaw" doc:"Degrees to turn it first."`
		OfGame    bool    `json:"ofGame" doc:"It is made of a game's own model or pictures: it plays here, and no mod is exported with it."`
		Collision bool    `json:"generateCollision" doc:"Work out collision boxes too, as collision_generate does."`
	}) (any, error) {
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		if i, err := os.Stat(in.File); err != nil || i.IsDir() {
			return nil, Errf("missing_file", "no file %s on this PC", in.File)
		}
		if in.Height > 0 && in.Scale > 0 {
			return nil, Errf("bad_argument", "height or scale, not both")
		}
		name := in.Name
		if name == "" {
			name = strings.TrimSuffix(filepath.Base(in.File), filepath.Ext(in.File))
		}
		id := NewID("m")
		if err := os.MkdirAll(filepath.Join(dir, "meshes"), 0o755); err != nil {
			return nil, err
		}
		rel, tex := "meshes/"+id+".lsmesh", "meshes/"+id+".png"
		if strings.EqualFold(filepath.Ext(in.File), ".lsmesh") { // (the engine's own: as it is, about its own middle, for a material to dress)
			b, err := os.ReadFile(in.File)
			if err != nil {
				return nil, err
			}
			g, err := geom.Decode(b)
			if err != nil {
				return nil, Errf("bad_argument", "%s: %v", in.File, err)
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(rel)), b, 0o644); err != nil {
				return nil, err
			}
			beside := func(k string) []byte {
				b, err := os.ReadFile(strings.TrimSuffix(in.File, filepath.Ext(in.File)) + k + ".png")
				if err != nil {
					return nil
				}
				if w, h, err := pngSize(b); err != nil || w > 4096 || h > 4096 {
					return nil
				}
				return b
			}
			look := beside("")
			if look == nil {
				look = geom.Flat(0.7)
			}
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(tex)), look, 0o644); err != nil {
				return nil, err
			}
			own := map[string]string{}
			for _, k := range []string{"-normal", "-rough"} {
				if b := beside(k); b != nil {
					own[k] = "meshes/" + id + k + ".png"
					if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(own[k])), b, 0o644); err != nil {
						return nil, err
					}
				}
			}
			lo, hi := g.Box()
			m := &MeshAsset{ID: id, Name: name, File: rel, Texture: tex, Source: filepath.Base(in.File), Size: Vec3{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}, Triangles: len(g.I) / 3, Normal: own["-normal"], Rough: own["-rough"], OfGame: in.OfGame}
			return c.S.Edit(c.By, "Import "+name, func(t *Tx) (any, error) {
				if t.s.dir != dir {
					return nil, Errf("conflict", "another project was opened meanwhile")
				}
				t.P.Meshes = append(t.P.Meshes, m)
				return m, nil
			})
		}
		m, err := c.S.Engine.ImportMesh(ctx, in.File, filepath.Join(dir, filepath.FromSlash(rel)), filepath.Join(dir, filepath.FromSlash(tex)), in.Scale, in.Height, in.Yaw)
		if err != nil {
			return nil, err
		}
		m.ID, m.Name, m.File, m.Texture, m.Source, m.OfGame = id, name, rel, tex, filepath.Base(in.File), in.OfGame
		if in.Collision {
			if g, err := readMesh(dir, rel); err == nil {
				if b, _, err := geom.Fit(g, 0, 48); err == nil {
					for _, s := range b {
						m.Colliders = append(m.Colliders, Collider{Vec3(s.Center), Vec3(s.Rotation), Vec3(s.Size)})
					}
				}
			}
		}
		return c.S.Edit(c.By, "Import "+name, func(t *Tx) (any, error) {
			if t.s.dir != dir {
				return nil, Errf("conflict", "another project was opened meanwhile")
			}
			t.P.Meshes = append(t.P.Meshes, m)
			return m, nil
		})
	})

	// ---- the game's maps ----
	op("map_list", read, "The game's maps, by name (match filters): any can host a scene. exported says its models are already here for the viewport.", func(ctx context.Context, c *Call, in struct {
		Match string `json:"match"`
	}) (any, error) {
		l, err := c.S.Engine.Maps(ctx)
		if err != nil {
			return nil, err
		}
		out := []MapInfo{}
		for _, m := range l {
			if in.Match == "" || matches(in.Match, m.Name) || matches(in.Match, m.Display) {
				out = append(out, m)
			}
		}
		return map[string]any{"total": len(out), "maps": out}, nil
	})
	op("map_export", 0, "Reads a map out of the player's own game for the viewport and the map_ and placement_ tools: its placements, models and textures. A job; the first time for a large map takes minutes.", func(ctx context.Context, c *Call, in struct {
		Map  string  `json:"map" req:"1"`
		Wait float64 `json:"wait" doc:"Seconds to wait here, 0 to 50; then job_status."`
	}) (any, error) {
		j := c.S.Jobs.Run("map", in.Map, func(ctx context.Context, say func(string)) (any, error) {
			m, err := c.S.Engine.Map(ctx, in.Map, say)
			if err != nil {
				return nil, err
			}
			return mapSummary(m), nil
		})
		return c.S.Jobs.Wait(ctx, j.ID, time.Duration(math.Min(50, math.Max(0, in.Wait))*float64(time.Second)))
	})
	op("map_info", read, "An exported map's size: bounds of its placements, where they are densest, and how many of each actor.", func(_ context.Context, c *Call, in struct {
		Map string `json:"map" req:"1"`
	}) (any, error) {
		m := c.S.Engine.MapIfReady(in.Map)
		if m == nil {
			return nil, notExported(in.Map)
		}
		return mapSummary(m), nil
	})
	op("placement_list", read, "The game's own placements in the scene's host map (its exits, enemies, chests, scenery), filtered by actor and distance, with the changes this scene makes to them.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Match  string  `json:"match" doc:"Part of the actor's name, or a * pattern."`
		Near   *Vec3   `json:"near"`
		Within float64 `json:"within" doc:"Metres; 20 when left out."`
		Layer  string  `json:"layer" enum:"dynamic,static"`
		Limit  int     `json:"limit" doc:"100 when left out, 1000 at most."`
	}) (any, error) {
		s, err := c.scene(in.Scene)
		if err != nil {
			return nil, err
		}
		m := c.S.Engine.MapIfReady(s.Map)
		if m == nil {
			return nil, notExported(s.Map)
		}
		if in.Limit <= 0 {
			in.Limit = 100
		}
		if in.Within == 0 {
			in.Within = 20
		}
		type row struct {
			Placement
			Distance *float64  `json:"distance,omitempty"`
			Change   *Override `json:"change,omitempty"`
		}
		rows := []row{}
		for _, p := range m.Placements {
			if in.Match != "" && !matches(in.Match, p.Actor) || in.Layer != "" && in.Layer != p.Layer {
				continue
			}
			r := row{Placement: p, Change: s.Overrides[p.ID]}
			if in.Near != nil {
				d := dist(p.Position, *in.Near)
				if d > in.Within {
					continue
				}
				r.Distance = &d
			}
			rows = append(rows, r)
		}
		if in.Near != nil {
			sort.SliceStable(rows, func(a, b int) bool { return *rows[a].Distance < *rows[b].Distance })
		}
		n := len(rows)
		return map[string]any{"total": n, "placements": rows[:min(n, in.Limit, 1000)]}, nil
	})
	op("placement_change", 0, "Changes some of the game's own placements in the scene's map: moved, turned, resized, another actor in their place, their parameters, or taken away. Solid scenery's collision follows. Only the mod changes; the game's files never do.", func(_ context.Context, c *Call, in struct {
		sceneRef
		IDs      []string       `json:"ids" req:"1" doc:"Placement ids from placement_list."`
		Remove   *bool          `json:"remove"`
		Position *Vec3          `json:"position"`
		Rotation *Vec3          `json:"rotation"`
		Scale    *Vec3          `json:"scale"`
		Replace  *string        `json:"replace" doc:"The actor to place there instead."`
		Params   map[string]any `json:"params" doc:"Values of parameters it already has."`
		Confirm  bool           `json:"confirm" doc:"Needed to remove more than 10."`
	}) (any, error) {
		sc, err := c.scene(in.Scene)
		if err != nil {
			return nil, err
		}
		m := c.S.Engine.MapIfReady(sc.Map)
		if m == nil {
			return nil, notExported(sc.Map)
		}
		by := map[string]Placement{}
		for _, p := range m.Placements {
			by[p.ID] = p
		}
		return c.S.Edit(c.By, "Change "+plural(len(in.IDs), "placement"), func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if in.Remove != nil && *in.Remove && len(in.IDs) > 10 {
				if err := confirmed(in.Confirm, "takes "+itoa(len(in.IDs))+" of the game's placements away", nil); err != nil {
					return nil, err
				}
			}
			for _, v := range []*Vec3{in.Position, in.Rotation, in.Scale} {
				if v != nil && !finite(*v) {
					return nil, Errf("bad_argument", "three finite numbers")
				}
			}
			if in.Position != nil && len(in.IDs) > 1 {
				return nil, Errf("bad_argument", "a position is for one placement at a time")
			}
			for k, v := range in.Params {
				switch v.(type) {
				case string, bool, float64:
				default:
					return nil, Errf("bad_argument", "params.%s: a string, a number or true/false", k)
				}
			}
			out := map[string]any{}
			for _, id := range in.IDs {
				p, ok := by[id]
				if !ok {
					return nil, Errf("not_found", "%s has no placement %s", s.Map, id)
				}
				o := s.Overrides[id]
				if o == nil {
					o = &Override{Actor: p.Actor, Layer: p.Layer}
					s.Overrides[id] = o
				}
				if in.Remove != nil {
					o.Removed = *in.Remove
				}
				if in.Position != nil {
					o.Position = in.Position
				}
				if in.Rotation != nil {
					o.Rotation = in.Rotation
				}
				if in.Scale != nil {
					o.Scale = in.Scale
				}
				if in.Replace != nil {
					o.Replace = *in.Replace
				}
				for k, v := range in.Params {
					if o.Params == nil {
						o.Params = map[string]any{}
					}
					o.Params[k] = v
				}
				out[id] = o
			}
			return map[string]any{"changed": out}, nil
		})
	})
	op("placement_restore", 0, "Gives the game's placements back as the game has them; with no ids, all the scene changed.", func(_ context.Context, c *Call, in struct {
		sceneRef
		IDs []string `json:"ids"`
	}) (any, error) {
		return c.S.Edit(c.By, "Restore placements", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			n := len(s.Overrides)
			if len(in.IDs) == 0 {
				s.Overrides = map[string]*Override{}
			}
			for _, id := range in.IDs {
				delete(s.Overrides, id)
			}
			return map[string]any{"restored": n - len(s.Overrides), "stillChanged": len(s.Overrides)}, nil
		})
	})

	// ---- the game's data ----
	op("data_files", read, "The game's data files (parameters, tables, lighting, areas), by path prefix and part of the name. The way to find what controls something, such as its light or fog.", func(ctx context.Context, c *Call, in struct {
		Prefix   string `json:"prefix" doc:"A folder of the game's files, such as Banc/."`
		Contains string `json:"contains" doc:"Part of the path, any case."`
		Limit    int    `json:"limit" doc:"200 when left out."`
	}) (any, error) {
		if in.Limit <= 0 {
			in.Limit = 200
		}
		f, n, err := c.S.Engine.DataFiles(ctx, in.Prefix, in.Contains, min(in.Limit, 5000))
		if err != nil {
			return nil, err
		}
		return map[string]any{"total": n, "files": f}, nil
	})
	op("data_read", read, "One of the game's BYML data files as JSON (paths ending .byml.zs or .bgyml), or one of its events as lines (.bfevfl.zs). at picks a part by its path, as data_patch_add names one.", func(ctx context.Context, c *Call, in struct {
		File string `json:"file" req:"1"`
		At   string `json:"at" doc:"Such as Lighting/0/Color."`
		Find string `json:"find" doc:"Of a list, only what has this text anywhere in it, each with its place in the list."`
	}) (any, error) {
		v, err := c.S.Engine.DataRead(ctx, in.File)
		if err != nil {
			return nil, err
		}
		if v, err = walk(v, in.At); err != nil {
			return nil, err
		}
		if l, ok := v.([]any); ok && in.Find != "" {
			hits := []any{}
			for i, x := range l {
				if b, err := json.Marshal(x); err == nil && bytes.Contains(b, []byte(in.Find)) {
					hits = append(hits, map[string]any{"n": i, "value": x})
				}
			}
			v = hits
		}
		return map[string]any{"file": in.File, "at": in.At, "value": trim(v, 0)}, nil
	})
	op("data_patch_add", 0, "Changes one of the game's data files in the mod, value by value (lighting, fog, enemy strength...). ops: {op: set|add|remove, path: \"A/0/B\", value} on a parameter file; rows: {op, key, path, value} on a table. The build applies them to the player's own copy.", func(ctx context.Context, c *Call, in struct {
		Target      string           `json:"target" req:"1" doc:"The file, from data_files."`
		Kind        string           `json:"kind" enum:"ops,rows" doc:"ops when left out."`
		Ops         []map[string]any `json:"ops" req:"1"`
		Description string           `json:"description"`
	}) (any, error) {
		if in.Kind == "" {
			in.Kind = "ops"
		}
		if len(in.Ops) == 0 || len(in.Ops) > 5000 {
			return nil, Errf("bad_argument", "1 to 5000 ops")
		}
		for i, o := range in.Ops {
			if k, _ := o["op"].(string); k != "set" && k != "add" && k != "remove" {
				return nil, Errf("bad_argument", "ops[%d]: op is set, add or remove", i)
			}
			if p, _ := o["path"].(string); in.Kind == "ops" && p == "" {
				return nil, Errf("bad_argument", "ops[%d] needs path", i)
			}
			if in.Kind == "rows" && o["key"] == nil && o["where"] == nil {
				return nil, Errf("bad_argument", "ops[%d] needs key (the row's)", i)
			}
		}
		return c.S.Edit(c.By, "Change game data", func(t *Tx) (any, error) {
			d := &DataPatch{ID: NewID("d"), Target: in.Target, Kind: in.Kind, Ops: in.Ops, Description: in.Description, Enabled: true}
			t.P.DataPatches = append(t.P.DataPatches, d)
			return d, nil
		})
	})
	op("data_patch_list", read, "The project's changes of the game's data.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) { return map[string]any{"patches": t.P.DataPatches}, nil })
	})
	op("data_patch_remove", destroys, "Takes a data change out of the project (undo brings it back).", func(_ context.Context, c *Call, in struct {
		ID string `json:"id" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Remove data change", func(t *Tx) (any, error) {
			for i, d := range t.P.DataPatches {
				if d.ID == in.ID {
					t.P.DataPatches = append(t.P.DataPatches[:i:i], t.P.DataPatches[i+1:]...)
					return map[string]any{"removed": in.ID}, nil
				}
			}
			return nil, Errf("not_found", "no data change %s", in.ID)
		})
	})
}

func (c *Call) scene(id string) (*Scene, error) {
	_, sc, _, err := c.S.Copy()
	if err != nil {
		return nil, err
	}
	c.S.mu.Lock()
	a := c.S.active
	c.S.mu.Unlock()
	return find(sc, id, a)
}

func notExported(m string) error {
	return Errf("not_exported", "%s is not read out of the game yet", m).WithHint("map_export it first")
}

func mapSummary(m *MapData) map[string]any {
	lo, hi := Vec3{1e9, 1e9, 1e9}, Vec3{-1e9, -1e9, -1e9}
	n, cells := map[string]int{}, map[[2]int]int{}
	for _, p := range m.Placements {
		n[p.Actor]++
		cells[[2]int{int(math.Floor(p.Position[0] / 20)), int(math.Floor(p.Position[2] / 20))}]++
		for k := range lo {
			lo[k], hi[k] = math.Min(lo[k], p.Position[k]), math.Max(hi[k], p.Position[k])
		}
	}
	type kv struct {
		Actor string `json:"actor"`
		Count int    `json:"count"`
	}
	l := []kv{}
	for a, k := range n {
		l = append(l, kv{a, k})
	}
	sort.Slice(l, func(a, b int) bool {
		return l[a].Count > l[b].Count || l[a].Count == l[b].Count && l[a].Actor < l[b].Actor
	})
	var top [2]int
	best := 0
	for c, k := range cells {
		if k > best {
			top, best = c, k
		}
	}
	return map[string]any{"map": m.Name, "placements": len(m.Placements), "models": len(m.Models), "bounds": map[string]any{"min": lo, "max": hi},
		"busiest": map[string]any{"x": float64(top[0])*20 + 10, "z": float64(top[1])*20 + 10}, "actorKinds": len(l), "actors": l[:min(len(l), 60)],
		"note": "bounds are of the placements' origins: scenery reaches past them"}
}

func walk(v any, at string) (any, error) {
	for _, p := range strings.Split(strings.Trim(at, "/"), "/") {
		if p == "" {
			continue
		}
		p = strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		switch x := v.(type) {
		case map[string]any:
			y, ok := x[p]
			if !ok {
				ks := []string{}
				for k := range x {
					ks = append(ks, k)
				}
				sort.Strings(ks)
				return nil, &Error{Code: "not_found", Message: "no " + p + " there", Details: ks[:min(len(ks), 100)]}
			}
			v = y
		case []any:
			n := -1
			if i, err := atoi(p); err == nil {
				n = i
			}
			if n < 0 || n >= len(x) {
				return nil, Errf("not_found", "no item %s: the list has %d", p, len(x))
			}
			v = x[n]
		default:
			return nil, Errf("not_found", "%s is inside a plain value", p)
		}
	}
	return v, nil
}

// trim keeps an answer readable: long lists are cut, saying so.
func trim(v any, depth int) any {
	most := []int{200, 60, 30, 20}[min(depth, 3)]
	switch x := v.(type) {
	case []any:
		out := []any{}
		for i, e := range x {
			if i == most {
				out = append(out, map[string]any{"$more": len(x) - i, "$hint": "read them with at"})
				break
			}
			out = append(out, trim(e, depth+1))
		}
		return out
	case map[string]any:
		if depth > 6 {
			return map[string]any{"$keys": len(x), "$hint": "read it with at"}
		}
		out := map[string]any{}
		for k, e := range x {
			out[k] = trim(e, depth+1)
		}
		return out
	}
	return v
}
