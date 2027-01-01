package core

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/geom"
	"ootstudio/internal/n3ds"
	"ootstudio/internal/terrain"
)

type mmEntry struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Part      string  `json:"part"`
	Kind      string  `json:"category"`
	Triangles int     `json:"triangles"`
	Bones     int     `json:"bones"`
	Textures  int     `json:"textures"`
	Size      Vec3    `json:"size"`
	Scale     float64 `json:"scale"`
}

// mmIndex lists every model of the game, once read kept beside the studio's caches.
func (s *Studio) mmIndex(ctx context.Context, say func(string)) ([]*mmEntry, error) {
	r, err := s.mmOpen()
	if err != nil {
		return nil, err
	}
	f := filepath.Join(s.Root, "cache", fmt.Sprintf("majora3d-%016x-2.json", r.Title))
	var out []*mmEntry
	if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &out) == nil && len(out) > 0 {
		return out, nil
	}
	n := 0
	for _, x := range r.Files {
		if !strings.HasPrefix(x.Name, "actors/") && !strings.HasPrefix(x.Name, "actor/") {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if n++; n%60 == 0 {
			say(itoa(n) + " archives read")
		}
		b, err := r.Read(x.Name)
		if err != nil {
			continue // (one that does not read hides no other)
		}
		for i, e := range n3ds.Models(x.Name, b) {
			m, err := n3ds.ReadModel(e.Data)
			if err != nil {
				continue
			}
			t := 0
			for _, p := range m.Parts {
				t += len(p.Mesh.I) / 3
			}
			if t == 0 {
				continue
			}
			short, k := mmShort(x.Name), mmScale(x.Name, m)
			lo, hi := m.Box()
			name := mmKnown[short]
			if name == "" {
				if name = mmPart(e.Name); name == "" {
					name = mmPart(short)
				}
			}
			q := &mmEntry{ID: x.Name + "#" + itoa(i), Name: name, Part: e.Name, Kind: mmKind(short, m.Bones), Triangles: t, Bones: m.Bones, Textures: len(m.Tex), Scale: k}
			for a := range q.Size {
				q.Size[a] = math.Round((hi[a]-lo[a])*k*1000) / 1000
			}
			out = append(out, q)
		}
	}
	if b, err := json.Marshal(out); err == nil && os.MkdirAll(filepath.Dir(f), 0o755) == nil {
		_ = os.WriteFile(f, b, 0o644)
	}
	return out, nil
}

func wait(s float64) time.Duration {
	return time.Duration(math.Min(50, math.Max(0, s)) * float64(time.Second))
}

const mmPrivate = "It is the other game's own work: it plays in your playtests, and a mod you export or share cannot hold it."

func (c *Call) importOf(id string) (*Project, *Import, string, error) {
	p, _, dir, err := c.S.Copy()
	if err != nil {
		return nil, nil, "", err
	}
	im := p.Import(id)
	if im == nil {
		ids := []string{}
		for _, x := range p.Imports {
			ids = append(ids, x.ID+" "+x.Name)
		}
		return nil, nil, "", &Error{Code: "not_found", Message: "no import " + id, Details: ids}
	}
	return p, im, dir, nil
}

// remake builds an import again, for the textures named or all, and puts what comes of it where the old was.
func (c *Call) remake(ctx context.Context, im *Import, dir string, only map[string]bool, label string, say func(string)) (any, error) {
	t, err := c.S.mmRead(im.Kind, im.From)
	if err != nil {
		return nil, err
	}
	if im.Kind == "model" {
		only = nil
	}
	p, _, _, err := c.S.Copy()
	if err != nil {
		return nil, err
	}
	known := map[string]Vec3{}
	for _, m := range p.Meshes {
		if m.Origin != nil && m.Origin.Import == im.ID {
			known[m.Origin.id()] = m.Origin.At
		}
	}
	l, err := c.S.mmBuild(ctx, dir, im, t, known, only, say)
	if err != nil {
		return nil, err
	}
	return c.S.Edit(c.By, label, func(tx *Tx) (any, error) {
		now := tx.P.Import(im.ID)
		if tx.s.dir != dir || now == nil {
			return nil, Errf("conflict", "the project changed meanwhile")
		}
		*now = *im
		n := 0
		for _, x := range l {
			for _, m := range tx.P.Meshes {
				if m.Origin != nil && m.Origin.Import == im.ID && m.Origin.id() == x.origin.id() {
					x.onto(m)
					n++
				}
			}
		}
		return map[string]any{"import": im.ID, "models": n}, nil
	})
}

func okSwap(ctx context.Context, s *Studio, w *Swap) error {
	if w.Texture != "" && w.Image != "" {
		return Errf("bad_argument", "texture or image, not both")
	}
	w.Texture = strings.TrimSuffix(w.Texture, "_Alb")
	if w.Repeat == 0 {
		w.Repeat = 1
	}
	if !(w.Repeat >= 0.05 && w.Repeat <= 32) || !(w.Match >= 0 && w.Match <= 1) {
		return Errf("bad_argument", "repeat is 0.05 to 32, match 0 to 1")
	}
	if w.Texture != "" {
		p, err := s.Engine.SearchAssets(ctx, AssetQuery{Type: "textures", Query: w.Texture + "_Alb", Limit: 1})
		if err != nil {
			return err
		}
		if p.Total == 0 {
			return Errf("not_found", "the game has no texture %s_Alb", w.Texture).WithHint("asset_search type textures, match *_Alb")
		}
	}
	return nil
}

func init() {
	op("mm_source", 0, "Majora's Mask 3D as a source of models and places: says whether the player's own dump of it was found, or sets its path. It is only read, never changed.", func(_ context.Context, c *Call, in struct {
		Path string `json:"path" doc:"A decrypted .cci or .3ds on this PC. Left out: says what is set, or looks in Downloads, Documents and beside the studio."`
	}) (any, error) {
		if in.Path != "" {
			c.S.mm.mu.Lock()
			err := c.S.mmSet(strings.Trim(in.Path, `" `))
			c.S.mm.mu.Unlock()
			if err != nil {
				return nil, Errf("bad_argument", "%v", err)
			}
		}
		r, err := c.S.mmOpen()
		if err != nil {
			e := AsError(err)
			return map[string]any{"ready": false, "problem": e.Message, "hint": e.Hint}, nil
		}
		return map[string]any{"ready": true, "path": c.S.mm.path, "game": n3ds.Games[r.Title], "places": len(r.Places()), "note": mmPrivate}, nil
	})
	op("mm_places", read, "The places of Majora's Mask 3D, by what players call them, grouped by region: Clock Town's parts, Termina Field, the temples, shops and houses. mm_place_import brings one in.", func(_ context.Context, c *Call, in struct {
		Match string `json:"match"`
	}) (any, error) {
		r, err := c.S.mmOpen()
		if err != nil {
			return nil, err
		}
		out := []*n3ds.Place{}
		for _, p := range r.Places() {
			if strings.Contains(strings.ToLower(p.ID+" "+p.Name+" "+p.Group), strings.ToLower(in.Match)) {
				out = append(out, p)
			}
		}
		return map[string]any{"places": out}, nil
	})
	op("mm_models", read, "The models of Majora's Mask 3D: characters, bosses, masks, items, doors, things. The first time reads them all, a minute at most. Names are the game's working names where no better is known.", func(ctx context.Context, c *Call, in struct {
		Match    string  `json:"match"`
		Category string  `json:"category" doc:"Characters, Bosses, Link, Masks, Items, Doors, Things or Parts of places."`
		Offset   int     `json:"offset"`
		Limit    int     `json:"limit" doc:"100 when left out, 2000 at most."`
		Wait     float64 `json:"wait" doc:"Seconds to wait for the first reading, 45 when left out."`
	}) (any, error) {
		j := c.S.Jobs.Run("majora-index", "all", func(ctx context.Context, say func(string)) (any, error) { return c.S.mmIndex(ctx, say) })
		d, err := c.S.Jobs.Wait(ctx, j.ID, wait(or(in.Wait, 45)))
		if err != nil {
			return nil, err
		}
		if d.State == "failed" {
			return nil, d.Error
		}
		l, ok := d.Result.([]*mmEntry)
		if !ok {
			return map[string]any{"reading": true, "models": []any{}}, nil
		}
		out, cats, total := []*mmEntry{}, map[string]int{}, 0
		for _, x := range l {
			if !strings.Contains(strings.ToLower(x.Name+" "+x.Part+" "+x.ID), strings.ToLower(in.Match)) {
				continue
			}
			cats[x.Kind]++
			if in.Category != "" && x.Kind != in.Category {
				continue
			}
			if total++; total > in.Offset && len(out) < min(2000, int(or(float64(in.Limit), 100))) {
				out = append(out, x)
			}
		}
		return map[string]any{"total": total, "categories": cats, "models": out}, nil
	})
	op("mm_place_import", 0, "Brings a whole place of Majora's Mask 3D into the project as an area of its own: its rooms as models that can be moved, retextured or deleted, its real solid faces, Link's start, its other entrances as arrivals. A job. "+mmPrivate, func(ctx context.Context, c *Call, in struct {
		Place   string  `json:"place" req:"1" doc:"Its id from mm_places, such as z2_clocktower (South Clock Town)."`
		Name    string  `json:"name"`
		Like    string  `json:"like" doc:"The engine's game's map whose sky, light and sounds it takes, from map_list."`
		Dress   *bool   `json:"dress" doc:"Wear the closest textures of the engine's game wherever a texture repeats, tinted to the old colour; true when left out. False: its own textures, made sharper."`
		Crisp   *bool   `json:"crisp" doc:"Textures not swapped are made larger and sharper, with relief; true when left out."`
		Glass   bool    `json:"glass" doc:"Keep light shafts, haze and glows, which have no see-through here."`
		IntoNow bool    `json:"intoOpenScene" doc:"Add it to the scene that is open, round the position, in place of making an area."`
		At      Vec3    `json:"position" doc:"With intoOpenScene: where its own middle goes."`
		Wait    float64 `json:"wait" doc:"Seconds to wait here, 0 to 50; then job_status."`
	}) (any, error) {
		t, err := c.S.mmRead("place", in.Place)
		if err != nil {
			return nil, err
		}
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		if !in.IntoNow && !c.S.Engine.Capabilities().NewMaps {
			return nil, Errf("unsupported", "this engine loads no map that is not the game's").WithHint("intoOpenScene: true")
		}
		if !finite(in.At) {
			return nil, Errf("bad_argument", "position: three finite numbers")
		}
		name := in.Name
		if name == "" {
			name = t.place.Name
		}
		im := &Import{ID: NewID("i"), Name: name, Kind: "place", Game: "Majora's Mask 3D", From: in.Place, Scale: mmRoom, Glass: in.Glass, Crisp: in.Crisp == nil || *in.Crisp, Swaps: map[string]*Swap{}}
		j := c.S.Jobs.Run("majora-place", in.Place, func(ctx context.Context, say func(string)) (any, error) {
			if in.Dress == nil || *in.Dress {
				im.Swaps = c.S.suggested(ctx, t.textures(im.Scale, nil))
			}
			l, err := c.S.mmBuild(ctx, dir, im, t, nil, nil, say)
			if err != nil {
				return nil, err
			}
			return c.S.Edit(c.By, "Bring in "+name, func(tx *Tx) (any, error) {
				if tx.s.dir != dir {
					return nil, Errf("conflict", "another project was opened meanwhile")
				}
				return placeIn(tx, t, im, l, in.Like, in.IntoNow, in.At)
			})
		})
		return c.S.Jobs.Wait(ctx, j.ID, wait(in.Wait))
	})
	op("mm_model_import", 0, "Brings a model of Majora's Mask 3D into the project's own models, in the pose it was made in, as one texture. Place it with object_create kind mesh, or wear it as an item's look. "+mmPrivate, func(ctx context.Context, c *Call, in struct {
		Model  string  `json:"model" req:"1" doc:"Its id from mm_models."`
		Name   string  `json:"name"`
		Height float64 `json:"height" doc:"Metres tall to make it. Left out, a guess: the game sizes each model by its own code."`
		Scale  float64 `json:"scale" doc:"Or metres for one of the model's units."`
		Crisp  *bool   `json:"crisp"`
		Glass  bool    `json:"glass"`
		Wait   float64 `json:"wait" doc:"Seconds to wait here, 45 when left out."`
	}) (any, error) {
		t, err := c.S.mmRead("model", in.Model)
		if err != nil {
			return nil, err
		}
		if in.Height < 0 || in.Scale < 0 || in.Height > 0 && in.Scale > 0 {
			return nil, Errf("bad_argument", "height or scale, above 0")
		}
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		m := t.models[0]
		k := mmScale(in.Model, m)
		if lo, hi := m.Box(); in.Height > 0 && hi[1] > lo[1] {
			k = in.Height / (hi[1] - lo[1])
		} else if in.Scale > 0 {
			k = in.Scale
		}
		name := in.Name
		if name == "" {
			if name = mmKnown[mmShort(strings.Split(in.Model, "#")[0])]; name == "" {
				name = mmPart(m.Name)
			}
		}
		im := &Import{ID: NewID("i"), Name: name, Kind: "model", Game: "Majora's Mask 3D", From: in.Model, Scale: k, Glass: in.Glass, Crisp: in.Crisp == nil || *in.Crisp, Swaps: map[string]*Swap{}}
		j := c.S.Jobs.Run("majora-model", in.Model, func(ctx context.Context, say func(string)) (any, error) {
			l, err := c.S.mmBuild(ctx, dir, im, t, nil, nil, say)
			if err != nil {
				return nil, err
			}
			return c.S.Edit(c.By, "Bring in "+name, func(tx *Tx) (any, error) {
				if tx.s.dir != dir {
					return nil, Errf("conflict", "another project was opened meanwhile")
				}
				a := newMesh(im, l[0])
				tx.P.Imports, tx.P.Meshes = append(tx.P.Imports, im), append(tx.P.Meshes, a)
				return a, nil
			})
		})
		return c.S.Jobs.Wait(ctx, j.ID, wait(or(in.Wait, 45)))
	})
	op("mm_imports", read, "What of Majora's Mask 3D is in the project, or with import, one of them with its textures: each one's size, whether it repeats (then any surface suits it; else it is a picture of a window, a door, a sign), what it looks like, and what it wears instead.", func(_ context.Context, c *Call, in struct {
		Import string `json:"import"`
	}) (any, error) {
		p, _, _, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		if in.Import == "" {
			return map[string]any{"imports": p.Imports}, nil
		}
		_, im, _, err := c.importOf(in.Import)
		if err != nil {
			return nil, err
		}
		t, err := c.S.mmRead(im.Kind, im.From)
		if err != nil {
			return nil, err
		}
		return map[string]any{"import": im, "textures": t.textures(im.Scale, im.Swaps), "looks": MMLooks}, nil
	})
	op("mm_texture_swap", 0, "Changes what an import's textures wear: a texture of the engine's game with its relief, a picture of yours, or a tint. Its models change everywhere they stand; their shape stays. A job.", func(ctx context.Context, c *Call, in struct {
		Import string `json:"import" req:"1"`
		Swaps  []struct {
			Key     string  `json:"key" req:"1" doc:"The old texture's key, from mm_imports."`
			Texture string  `json:"texture" doc:"One of the engine's game, without _Alb. With neither this nor image: what it wears stays, and repeat and match change."`
			Image   string  `json:"image" doc:"Or a .png on this PC."`
			Repeat  float64 `json:"repeat" doc:"How often it repeats where the old one did once. Left out with a texture: so that a repeat is about 2.5 m."`
			Match   float64 `json:"match" doc:"0 to 1: how far it is tinted to the old one's colour."`
			Reset   bool    `json:"reset" doc:"Back to its own texture."`
		} `json:"swaps" req:"1"`
		Wait float64 `json:"wait" doc:"Seconds to wait here, 45 when left out."`
	}) (any, error) {
		_, im, dir, err := c.importOf(in.Import)
		if err != nil {
			return nil, err
		}
		t, err := c.S.mmRead(im.Kind, im.From)
		if err != nil {
			return nil, err
		}
		by := map[string]*mmTex{}
		for _, x := range t.textures(im.Scale, im.Swaps) {
			by[x.Key] = x
		}
		if im.Swaps == nil {
			im.Swaps = map[string]*Swap{}
		}
		only := map[string]bool{}
		for _, x := range in.Swaps {
			if by[x.Key] == nil {
				return nil, Errf("not_found", "%s has no texture %s", im.Name, x.Key).WithHint("mm_imports with the import lists them")
			}
			only[x.Key] = true
			if x.Reset {
				delete(im.Swaps, x.Key)
				continue
			}
			w := &Swap{Texture: x.Texture, Repeat: x.Repeat, Match: x.Match}
			if old := im.Swaps[x.Key]; old != nil && x.Texture == "" && x.Image == "" { // (only how it lies changes)
				w.Texture, w.Image = old.Texture, old.Image
			}
			if x.Image != "" {
				b, err := os.ReadFile(x.Image)
				if err != nil {
					return nil, Errf("missing_file", "%v", err)
				}
				if _, err := readPicture(x.Image, 2048); err != nil {
					return nil, Errf("bad_argument", "%s is no PNG picture: %v", x.Image, err)
				}
				w.Image = "textures/" + NewID("x") + ".png"
				if err := os.MkdirAll(filepath.Join(dir, "textures"), 0o755); err != nil {
					return nil, err
				}
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(w.Image)), b, 0o644); err != nil {
					return nil, err
				}
			}
			if w.Repeat == 0 && w.Texture != "" && by[x.Key].Repeats {
				w.Repeat = repeatFor(by[x.Key])
			}
			if err := okSwap(ctx, c.S, w); err != nil {
				return nil, err
			}
			im.Swaps[x.Key] = w
		}
		j := c.S.Jobs.Run("majora-swap", im.ID+NewID("-"), func(ctx context.Context, say func(string)) (any, error) {
			return c.remake(ctx, im, dir, only, "Change textures of "+im.Name, say)
		})
		return c.S.Jobs.Wait(ctx, j.ID, wait(or(in.Wait, 45)))
	})
	op("mm_dress", 0, "Dresses an import anew: the closest textures of the engine's game wherever one repeats (dress true), or its own (false); its other textures sharper or as they were (crisp). Swaps made by hand are let go. A job.", func(ctx context.Context, c *Call, in struct {
		Import string  `json:"import" req:"1"`
		Dress  bool    `json:"dress"`
		Crisp  *bool   `json:"crisp"`
		Wait   float64 `json:"wait" doc:"Seconds to wait here, 45 when left out."`
	}) (any, error) {
		_, im, dir, err := c.importOf(in.Import)
		if err != nil {
			return nil, err
		}
		t, err := c.S.mmRead(im.Kind, im.From)
		if err != nil {
			return nil, err
		}
		if in.Crisp != nil {
			im.Crisp = *in.Crisp
		}
		j := c.S.Jobs.Run("majora-swap", im.ID+NewID("-"), func(ctx context.Context, say func(string)) (any, error) {
			im.Swaps = map[string]*Swap{}
			if in.Dress {
				im.Swaps = c.S.suggested(ctx, t.textures(im.Scale, nil))
			}
			return c.remake(ctx, im, dir, nil, "Dress "+im.Name, say)
		})
		return c.S.Jobs.Wait(ctx, j.ID, wait(or(in.Wait, 45)))
	})
	op("mm_export", 0, "Writes a place or model of Majora's Mask 3D as .glb with its own textures, for Blender, into the project's exports folder. asset_import brings back what you made of it.", func(_ context.Context, c *Call, in struct {
		Place string `json:"place" doc:"From mm_places."`
		Model string `json:"model" doc:"Or from mm_models."`
	}) (any, error) {
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		if (in.Place == "") == (in.Model == "") {
			return nil, Errf("bad_argument", "place or model")
		}
		kind := "place"
		if in.Model != "" {
			kind = "model"
		}
		b, err := c.S.MMModel(kind, in.Place+in.Model)
		if err != nil {
			return nil, err
		}
		n := in.Place
		if kind == "model" {
			n = mmShort(strings.Split(in.Model, "#")[0]) + "-" + in.Model[strings.Index(in.Model+"#", "#"):]
		}
		p := filepath.Join(dir, "exports", Slug(n)+".glb")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return nil, err
		}
		return map[string]any{"file": p, "bytes": len(b), "note": mmPrivate}, os.WriteFile(p, b, 0o644)
	})
	op("mm_ground", 0, "Turns the ground of a place brought in into terrain: sculptable, paintable ground of the same shape, in the remake's own textures, for the terrain_ tools. The old ground's models and solid floor go; walls and buildings stay. Undo brings all back.", func(ctx context.Context, c *Call, in struct {
		Scene string  `json:"scene"`
		Cell  float64 `json:"cell" doc:"Metres between heights, 0.25 to 8; by the place's size when left out."`
	}) (any, error) {
		p, sc, dir, err := c.S.sceneCopy(in.Scene)
		if err != nil {
			return nil, err
		}
		return c.mmGround(ctx, p, sc, dir, in.Cell)
	})
}

func newMesh(im *Import, x *piece) *MeshAsset {
	a := &MeshAsset{ID: NewID("m"), Name: x.name, Source: im.Game}
	x.onto(a)
	return a
}

// placeIn puts a place's meshes in a scene of its own, or the open one.
func placeIn(tx *Tx, t *mmThing, im *Import, l []*piece, like string, now bool, at Vec3) (any, error) {
	lo, hi := Vec3{1e9, 1e9, 1e9}, Vec3{-1e9, -1e9, -1e9}
	for _, x := range l {
		for k := range lo {
			half := x.size[k] / 2
			a, b := x.origin.At[k]-half, x.origin.At[k]+half
			if k == 1 {
				a, b = x.origin.At[k], x.origin.At[k]+x.size[k]
			}
			if x.origin.Solid == "" || t.scene == nil {
				lo[k], hi[k] = min(lo[k], a), max(hi[k], b)
			}
		}
	}
	type stand struct {
		at  Vec3
		yaw float64
	}
	var starts []stand
	for _, s := range t.scene.Starts {
		y := s.At[1]
		if h, ok := t.scene.Height(s.At, 400); ok {
			y = h
		}
		p := Vec3{s.At[0] * im.Scale, y*im.Scale + 0.02, s.At[2] * im.Scale}
		near := false
		for _, o := range starts {
			near = near || math.Hypot(o.at[0]-p[0], o.at[2]-p[2]) < 0.5 && math.Abs(o.at[1]-p[1]) < 1
		}
		if !near {
			starts = append(starts, stand{p, s.Yaw})
		}
	}
	off := Vec3{}
	var s *Scene
	if now {
		var err error
		if s, err = tx.Scene(""); err != nil {
			return nil, err
		}
		off = Vec3{at[0] - (lo[0]+hi[0])/2, at[1] - lo[1], at[2] - (lo[2]+hi[2])/2}
	} else {
		id := Slug(im.Name)
		for n := 2; ; n++ {
			if _, err := find(*tx.Scenes, id, ""); err != nil {
				break
			}
			id = Slug(im.Name) + "-" + itoa(n)
		}
		reach := 50.0
		for _, k := range []int{0, 2} {
			reach = max(reach, math.Abs(lo[k])+30, math.Abs(hi[k])+30)
		}
		reach = min(2000, math.Ceil(reach/10)*10)
		s = &Scene{ID: id, Name: im.Name, Map: zoneMap(tx, im.Name), Enabled: true, Rooms: []*Room{}, Objects: []*Object{}, Overrides: map[string]*Override{}, Spawn: Spawn{Set: true}}
		if len(starts) > 0 {
			s.Spawn.Position, s.Spawn.Yaw = starts[0].at, starts[0].yaw
		}
		if err := tx.zoneSet(s, like, &reach); err != nil {
			return nil, err
		}
		*tx.Scenes = append(*tx.Scenes, s)
		if tx.P.StartScene == "" {
			tx.P.StartScene = id
		}
		tx.s.active = id
	}
	rooms := map[string]string{}
	room := func(n string) string {
		if rooms[n] == "" {
			r := &Room{NewID("r"), n}
			s.Rooms = append(s.Rooms, r)
			rooms[n] = r.ID
		}
		return rooms[n]
	}
	tx.P.Imports = append(tx.P.Imports, im)
	placed, tris := 0, 0
	for _, x := range l {
		a := newMesh(im, x)
		tx.P.Meshes = append(tx.P.Meshes, a)
		o := &Object{ID: NewID("o"), Name: x.name, Kind: KindMesh, Mesh: a.ID, Scale: Vec3{1, 1, 1}, Collision: "none", Physics: "Stone"}
		o.Position = Vec3{x.origin.At[0] + off[0], x.origin.At[1] + off[1], x.origin.At[2] + off[2]}
		group := im.Name
		if len(t.models) > 1 {
			group = im.Name + ", room " + itoa(x.origin.Room+1)
		}
		if x.origin.Solid != "" {
			group, o.Collision, o.Physics = im.Name+", solid", "auto", x.origin.Ground
		}
		o.Room = room(group)
		s.Objects = append(s.Objects, o)
		placed, tris = placed+1, tris+x.tris
	}
	for i, p := range starts {
		if i == 0 && !now {
			continue
		}
		if s.Zone != nil {
			s.Objects = append(s.Objects, &Object{ID: NewID("o"), Name: "Entrance " + itoa(i+1), Kind: KindArrival, Room: room(im.Name + ", entrances"), Scale: Vec3{1, 1, 1}, Position: Vec3{p.at[0] + off[0], p.at[1] + off[1], p.at[2] + off[2]}, Rotation: Vec3{0, p.yaw, 0}})
		}
	}
	water := []map[string]any{}
	for _, w := range t.scene.Water {
		k := im.Scale
		water = append(water, map[string]any{"position": Vec3{(w.At[0]+w.X/2)*k + off[0], w.At[1]*k + off[1], (w.At[2]+w.Z/2)*k + off[2]}, "size": P2{w.X * k, w.Z * k}})
	}
	out := map[string]any{"scene": s.ID, "import": im.ID, "objects": placed, "triangles": tris, "swapped": len(im.Swaps), "entrances": len(starts), "water": water, "size": Vec3{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}, "note": mmPrivate}
	if len(water) > 0 {
		out["hint"] = "terrain_water lays the remake's water over each of water's places"
	}
	return out, nil
}

// mmGround makes terrain of the lowest ground of a scene's imported places.
func (c *Call) mmGround(ctx context.Context, p *Project, sc *Scene, dir string, cell float64) (any, error) {
	g := &n3ds.Scene{Solid: map[int]*geom.Mesh{}}
	kinds, gone := []string{}, []string{}
	var from *Import
	group := ""
	lo, hi := Vec3{1e9, 0, 1e9}, Vec3{-1e9, 0, -1e9}
	for _, o := range sc.Objects {
		a := p.Mesh(o.Mesh)
		if o.Kind != KindMesh || a == nil || a.Origin == nil || a.Origin.Solid != "floor" {
			continue
		}
		m, err := readMesh(dir, a.File)
		if err != nil {
			return nil, err
		}
		w := m.Moved(geom.V3(o.Position), geom.V3(o.Rotation), geom.V3(o.Scale))
		k := 0
		for k < len(kinds) && kinds[k] != o.Physics {
			k++
		}
		if k == len(kinds) {
			kinds = append(kinds, o.Physics)
			g.Solid[k] = &geom.Mesh{}
		}
		n := uint32(len(g.Solid[k].V))
		g.Solid[k].V = append(g.Solid[k].V, w.V...)
		for _, i := range w.I {
			g.Solid[k].I = append(g.Solid[k].I, n+i)
		}
		b, e := w.Box()
		for _, q := range []int{0, 2} {
			lo[q], hi[q] = min(lo[q], b[q]), max(hi[q], e[q])
		}
		gone = append(gone, o.ID)
		from, group = p.Import(a.Origin.Import), o.Room
	}
	if len(gone) == 0 || from == nil {
		return nil, Errf("not_found", "the scene has no ground of a place brought in").WithHint("mm_place_import first; a place's ground is turned once")
	}
	size := max(hi[0]-lo[0], hi[2]-lo[2])
	if cell == 0 {
		cell = min(8, max(0.25, math.Ceil(size/220*4)/4))
	}
	if len(kinds) > 8 {
		kinds = kinds[:8]
	}
	f, err := terrain.New(max(4, int(math.Ceil((hi[0]-lo[0])/cell))), max(4, int(math.Ceil((hi[2]-lo[2])/cell))), cell, len(kinds))
	if err != nil {
		return nil, Errf("bad_argument", "%v", err)
	}
	mid := Vec3{(lo[0] + hi[0]) / 2, 0, (lo[2] + hi[2]) / 2}
	known := make([]bool, len(f.H))
	ys, _ := g.Grid(f.W+1, f.D+1, f.X(0)+mid[0], f.Z(0)+mid[2], f.Cell, f.Cell)
	// (the ground is what can be walked to from where Link arrives: a roof with nothing under it is none)
	var todo []int
	take := func(n int) { f.H[n], known[n] = float32(ys[n]), true; todo = append(todo, n) }
	for _, p := range append([]Vec3{sc.Spawn.Position}, arrivals(sc)...) {
		i, j := int(math.Round((p[0]-mid[0]+f.SizeX()/2)/cell)), int(math.Round((p[2]-mid[2]+f.SizeZ()/2)/cell))
		if i < 0 || j < 0 || i > f.W || j > f.D {
			continue
		}
		if n := j*(f.W+1) + i; !known[n] && math.Abs(ys[n]-p[1]) < 3 {
			take(n)
		}
	}
	if len(todo) == 0 {
		for n, y := range ys {
			if !math.IsInf(y, 1) {
				take(n)
			}
		}
	}
	got := len(todo)
	for len(todo) > 0 {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			i, j := n%(f.W+1)+d[0], n/(f.W+1)+d[1]
			if i < 0 || j < 0 || i > f.W || j > f.D {
				continue
			}
			if k := j*(f.W+1) + i; !known[k] && math.Abs(ys[k]-ys[n]) < max(1.2, cell*1.5) {
				take(k)
				got++
			}
		}
	}
	if got == 0 {
		return nil, Errf("unsupported", "its ground is smaller than a cell").WithHint("a smaller cell")
	}
	// (where there is no ground, under houses and beyond the edge, it goes on from what is beside it)
	for left := len(f.H) - got; left > 0; {
		next := append([]bool(nil), known...)
		for j := 0; j <= f.D; j++ {
			for i := 0; i <= f.W; i++ {
				n := j*(f.W+1) + i
				if known[n] {
					continue
				}
				s, k := 0.0, 0.0
				for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					x, z := i+d[0], j+d[1]
					if x >= 0 && z >= 0 && x <= f.W && z <= f.D && known[z*(f.W+1)+x] {
						s, k = s+float64(f.H[z*(f.W+1)+x]), k+1
					}
				}
				if k > 0 {
					f.H[n], next[n] = float32(s/k), true
					left--
				}
			}
		}
		known = next
	}
	pw, pd := f.PW(), f.PD()
	if len(kinds) > 1 {
		ys, ks := g.Grid(pw, pd, f.X(0)+mid[0], f.Z(0)+mid[2], f.SizeX()/float64(pw-1), f.SizeZ()/float64(pd-1))
		for n, y := range ys {
			if k := ks[n]; !math.IsInf(y, 1) && k < len(kinds) {
				for q := range kinds {
					f.P[q*pw*pd+n] = 0
				}
				f.P[k*pw*pd+n] = 255
			}
		}
	}
	// (what of the floor is not that ground stays solid: roofs, ledges, bridges)
	var kept []*piece
	for k, m := range g.Solid {
		if k >= len(kinds) {
			continue
		}
		rest := &geom.Mesh{}
		for i := 0; i+2 < len(m.I); i += 3 {
			a, b, c := m.V[m.I[i]], m.V[m.I[i+1]], m.V[m.I[i+2]]
			off := 0.0
			for _, v := range []geom.Vertex{a, b, c} {
				h, _ := f.Height(min(f.SizeX()/2, max(-f.SizeX()/2, v.P[0]-mid[0])), min(f.SizeZ()/2, max(-f.SizeZ()/2, v.P[2]-mid[2])))
				off = max(off, v.P[1]-h)
			}
			if off > 1 {
				n := uint32(len(rest.V))
				rest.V = append(rest.V, a, b, c)
				rest.Tri(n, n+1, n+2)
			}
		}
		if len(rest.I) > 0 {
			x := &piece{origin: Origin{Solid: "walls", Ground: kinds[k]}, name: "Solid ledges, " + strings.ToLower(kinds[k])}
			if err := settle(x, rest, nil); err != nil {
				return nil, err
			}
			x.file = "meshes/" + NewID("g") + ".lsmesh"
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(x.file)), rest.Encode(), 0o644); err != nil {
				return nil, err
			}
			kept = append(kept, x)
		}
	}
	// the models that were that ground: most of their faces lie on it
	old := 0
	for _, o := range sc.Objects {
		a := p.Mesh(o.Mesh)
		if o.Kind != KindMesh || a == nil || a.Origin == nil || a.Origin.Solid != "" || p.Import(a.Origin.Import) == nil || p.Import(a.Origin.Import).Kind != "place" {
			continue
		}
		m, err := readMesh(dir, a.File)
		if err != nil {
			return nil, err
		}
		m = m.Moved(geom.V3(o.Position), geom.V3(o.Rotation), geom.V3(o.Scale))
		all, on := 0.0, 0.0
		for i := 0; i+2 < len(m.I); i += 3 {
			x, y, z := m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P
			u, v := Vec3{y[0] - x[0], y[1] - x[1], y[2] - x[2]}, Vec3{z[0] - x[0], z[1] - x[1], z[2] - x[2]}
			n := Vec3{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
			w := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
			all += w
			if n[1] > 0.5*w {
				if h, ok := f.Height((x[0]+y[0]+z[0])/3-mid[0], (x[2]+y[2]+z[2])/3-mid[2]); ok && math.Abs(h-(x[1]+y[1]+z[1])/3) < 0.3 {
					on += w
				}
			}
		}
		if all > 0 && on > 0.6*all {
			gone = append(gone, o.ID)
			old++
		}
	}
	look := map[string]string{"Grass": "grass", "Soil": "soil", "Sand": "sand", "Wood": "wood", "Ice": "ice", "Stone": "floor"}
	t := &Terrain{Detail: 1024, Solid: "mesh"}
	for _, k := range kinds {
		w := look[k]
		if w == "" {
			w = "floor"
		}
		t.Layers = append(t.Layers, TerrainLayer{Name: k, Texture: MMLooks[w][0], Tile: 4, Physics: k})
	}
	if err := t.save(dir, f); err != nil {
		return nil, err
	}
	return c.S.Edit(c.By, "Turn the ground into terrain", func(tx *Tx) (any, error) {
		s, err := tx.Scene(sc.ID)
		if err != nil {
			return nil, err
		}
		for i := range t.Layers {
			if err := layerOK(tx, &t.Layers[i]); err != nil {
				return nil, err
			}
		}
		drop := map[string]bool{}
		for _, id := range gone {
			drop[id] = true
		}
		keep := []*Object{}
		for _, o := range s.Objects {
			if !drop[o.ID] {
				keep = append(keep, o)
			}
		}
		o := &Object{ID: NewID("o"), Name: "Ground", Kind: KindTerrain, Position: mid, Scale: Vec3{1, 1, 1}, Size: Vec3{f.SizeX(), 0.01, f.SizeZ()}, Terrain: t}
		s.Objects = append(keep, o)
		for _, x := range kept {
			x.origin.Import = from.ID
			a := newMesh(from, x)
			tx.P.Meshes = append(tx.P.Meshes, a)
			s.Objects = append(s.Objects, &Object{ID: NewID("o"), Name: x.name, Kind: KindMesh, Mesh: a.ID, Room: group, Scale: Vec3{1, 1, 1}, Position: x.origin.At, Collision: "auto", Physics: x.origin.Ground})
		}
		r := terrainInfo(o, f)
		sort.Strings(gone)
		r["replaced"] = map[string]any{"models": old, "solids": len(gone) - old}
		return r, nil
	})
}

func arrivals(s *Scene) (out []Vec3) {
	for _, o := range s.Objects {
		if o.Kind == KindArrival {
			out = append(out, o.Position)
		}
	}
	return
}
