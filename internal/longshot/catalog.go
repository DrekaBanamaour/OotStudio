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
	"sort"
	"strings"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/phive"
)

func (a *Adapter) cacheDir() string {
	v := a.version
	if v == "" {
		v = "custom"
	}
	return filepath.Join(a.data, "cache", v)
}

// CatalogDir is where the game's models and textures are exported: the player's own, on this PC alone.
func (a *Adapter) CatalogDir() string { return filepath.Join(a.cacheDir(), "catalog") }

const listNames = "actors,maps,items,sounds,messages,models,textures,tables"

// library reads the game's lists once and keeps them on disk.
func (a *Adapter) library(ctx context.Context) (map[string][]map[string]any, error) {
	a.reading.Lock()
	defer a.reading.Unlock()
	a.mu.Lock()
	l := a.lists
	a.mu.Unlock()
	if len(l) > 0 {
		return l, nil
	}
	f := filepath.Join(a.cacheDir(), "library.json")
	read := func() (map[string][]map[string]any, error) {
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		var d struct {
			Lists map[string][]map[string]any `json:"lists"`
		}
		if err := json.Unmarshal(b, &d); err != nil {
			return nil, err
		}
		if len(d.Lists["actors"]) == 0 {
			return nil, errors.New("no actors in the library")
		}
		return d.Lists, nil
	}
	l, err := read()
	if err != nil {
		if err := os.MkdirAll(a.cacheDir(), 0o755); err != nil {
			return nil, err
		}
		if _, err := a.mod(ctx, a.profile, "data", "--out", arg(f), "--lists", listNames); err != nil {
			return nil, err
		}
		if l, err = read(); err != nil {
			return nil, core.Errf("engine_failed", "the game's lists: %v", err)
		}
	}
	a.mu.Lock()
	a.lists = l
	a.mu.Unlock()
	return l, nil
}

// SearchAssets searches the lists.
func (a *Adapter) SearchAssets(ctx context.Context, q core.AssetQuery) (*core.AssetPage, error) {
	l, err := a.library(ctx)
	if err != nil {
		return nil, err
	}
	p := &core.AssetPage{Type: q.Type, Offset: q.Offset, Items: []map[string]any{}, Categories: map[string]int{}}
	want := strings.ToLower(q.Query)
	for _, r := range l[q.Type] {
		n, _ := r["name"].(string)
		d, _ := r["displayName"].(string)
		cat, _ := r["category"].(string)
		if want != "" {
			hit := strings.Contains(strings.ToLower(n), want) || strings.Contains(strings.ToLower(d), want)
			if strings.ContainsAny(want, "*?") {
				hit, _ = path.Match(want, strings.ToLower(n))
			}
			if !hit {
				continue
			}
		}
		if cat != "" {
			p.Categories[cat]++
		}
		if q.Category != "" && !strings.EqualFold(cat, q.Category) {
			continue
		}
		p.Total++
		if p.Total > q.Offset && len(p.Items) < q.Limit {
			p.Items = append(p.Items, r)
		}
	}
	return p, nil
}

// Maps lists the game's maps.
func (a *Adapter) Maps(ctx context.Context) ([]core.MapInfo, error) {
	l, err := a.library(ctx)
	if err != nil {
		return nil, err
	}
	out := []core.MapInfo{}
	for _, r := range l["maps"] {
		m := core.MapInfo{}
		m.Name, _ = r["name"].(string)
		m.Folder, _ = r["folder"].(string)
		m.Display, _ = r["displayName"].(string)
		fs, _ := r["files"].([]any)
		for _, f := range fs {
			if s, ok := f.(string); ok {
				m.Files = append(m.Files, s)
			}
		}
		m.Exported = isFile(a.mapFile(m.Name))
		out = append(out, m)
	}
	return out, nil
}

func (a *Adapter) mapFile(name string) string {
	return filepath.Join(a.CatalogDir(), "game", "maps", filepath.Base(name)+".json")
}

type index struct {
	Actors map[string]struct {
		Model    *string  `json:"model"`
		File     string   `json:"file"`
		Textures []string `json:"textures"`
	} `json:"actors"`
	Missing []string `json:"missing"`
}

func (a *Adapter) index() (*index, error) {
	b, err := os.ReadFile(filepath.Join(a.CatalogDir(), "index.json"))
	if err != nil {
		return nil, err
	}
	x := &index{}
	return x, json.Unmarshal(b, x)
}

// MapIfReady reads an exported map.
func (a *Adapter) MapIfReady(name string) *core.MapData {
	if core.ZoneMap(name) { // (a map of a project's own has nothing of the game's in it)
		return &core.MapData{Name: name, Placements: []core.Placement{}, Models: map[string]core.ModelInfo{}}
	}
	a.mu.Lock()
	m := a.mapCache[name]
	a.mu.Unlock()
	if m != nil {
		return m
	}
	b, err := os.ReadFile(a.mapFile(name))
	if err != nil {
		return nil
	}
	var d struct {
		Placements []struct {
			Actor    string    `json:"actor"`
			Hash     string    `json:"hash"`
			Layer    string    `json:"layer"`
			Position core.Vec3 `json:"position"`
			Rotate   core.Vec3 `json:"rotate"`
			Scale    core.Vec3 `json:"scale"`
		} `json:"placements"`
	}
	x, err := a.index()
	if err != nil || json.Unmarshal(b, &d) != nil {
		return nil
	}
	m = &core.MapData{Name: name, Placements: make([]core.Placement, 0, len(d.Placements)), Models: map[string]core.ModelInfo{}}
	for _, p := range d.Placements {
		for i := range p.Rotate {
			p.Rotate[i] = math.Round(p.Rotate[i]*180/math.Pi*1e4) / 1e4
		}
		m.Placements = append(m.Placements, core.Placement{ID: p.Hash, Actor: p.Actor, Layer: p.Layer, Position: p.Position, Rotation: p.Rotate, Scale: p.Scale})
		if i, ok := x.Actors[p.Actor]; ok && i.File != "" {
			m.Models[p.Actor] = core.ModelInfo{URL: "/catalog/" + i.File, Textures: i.Textures}
		}
	}
	a.mu.Lock()
	a.mapCache[name] = m
	a.mu.Unlock()
	go a.noteMaterials(m)
	return m
}

// export runs `mod catalog` over the studio's own empty mod. Actors asked for before are named in one of its files, which
// the tool reads names from, so its index keeps them.
func (a *Adapter) export(ctx context.Context, say func(string), actors []string, opts ...string) error {
	a.catalog.Lock()
	defer a.catalog.Unlock()
	dir := filepath.Join(a.cacheDir(), "catalog-mod")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "mod.toml"), []byte("id = \"oot-studio/catalog\"\nname = \"OOT Studio catalog\"\nversion = \"1.0.0\"\napi = \"0.1\"\n\n[game]\nbuilds = [\"*\"]\n"), 0o644); err != nil {
		return err
	}
	keep := map[string]bool{}
	f := filepath.Join(dir, "actors.json")
	var old []string
	if b, err := os.ReadFile(f); err == nil {
		_ = json.Unmarshal(b, &old)
	}
	for _, n := range append(old, actors...) {
		keep[n] = true
	}
	all := make([]string, 0, len(keep))
	for n := range keep {
		all = append(all, n)
	}
	sort.Strings(all)
	b, _ := json.Marshal(all)
	if err := os.WriteFile(f, b, 0o644); err != nil {
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		// (the tool says nothing until it ends: its folders say how far it is)
		count := func(d string) int { es, _ := os.ReadDir(filepath.Join(a.CatalogDir(), "game", d)); return len(es) }
		last := ""
		for {
			select {
			case <-done:
				return
			case <-time.After(1500 * time.Millisecond):
				if s := fmt.Sprintf("%d models, %d textures read", count("models"), count("textures")); s != last {
					last = s
					say(s)
				}
			}
		}
	}()
	r, err := a.mod(ctx, a.profile, append([]string{"catalog", arg(dir), "--out", arg(a.CatalogDir())}, opts...)...)
	if err != nil {
		return err
	}
	for _, n := range r.Notes {
		say(n)
	}
	a.mu.Lock()
	a.mapCache = map[string]*core.MapData{}
	a.mu.Unlock()
	return nil
}

// Map exports a map when it has not been, and reads it.
func (a *Adapter) Map(ctx context.Context, name string, say func(string)) (*core.MapData, error) {
	if m := a.MapIfReady(name); m != nil {
		return m, nil
	}
	ms, err := a.Maps(ctx)
	if err != nil {
		return nil, err
	}
	ok := false
	for _, m := range ms {
		ok = ok || m.Name == name
	}
	if !ok {
		return nil, core.Errf("not_found", "the game has no map %s", name).WithHint("map_list names them")
	}
	say("reading " + name + " from the game")
	if err := a.export(ctx, say, nil, "--maps", name); err != nil {
		return nil, err
	}
	if m := a.MapIfReady(name); m != nil {
		return m, nil
	}
	why := ""
	if x, err := a.index(); err == nil {
		for _, s := range x.Missing {
			if strings.Contains(s, name) {
				why = ": " + s
			}
		}
	}
	return nil, core.Errf("engine_failed", "%s could not be read%s", name, why)
}

// Models exports some actors' models.
func (a *Adapter) Models(ctx context.Context, actors []string, say func(string)) (map[string]core.ModelInfo, error) {
	get := func() (map[string]core.ModelInfo, []string) {
		out, miss := map[string]core.ModelInfo{}, []string{}
		x, err := a.index()
		for _, n := range actors {
			if err == nil {
				if i, ok := x.Actors[n]; ok {
					if i.File != "" {
						m := core.ModelInfo{URL: "/catalog/" + i.File, Textures: i.Textures}
						if d, err := glbHead(filepath.Join(a.CatalogDir(), filepath.FromSlash(i.File))); err == nil {
							m.Low, m.High = d.box()
						}
						out[n] = m
					}
					continue
				}
			}
			miss = append(miss, n)
		}
		return out, miss
	}
	out, miss := get()
	if len(miss) == 0 {
		a.tint(ctx, out)
		return out, nil
	}
	l, err := a.library(ctx)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, r := range l["actors"] {
		if n, _ := r["name"].(string); r["model"] != nil {
			known[n] = true
		}
	}
	want := []string{}
	for _, n := range miss {
		if known[n] {
			want = append(want, n)
		}
	}
	if len(want) == 0 {
		return out, nil
	}
	if err := a.export(ctx, say, want, "--actors", strings.Join(want, ",")); err != nil {
		return nil, err
	}
	out, _ = get()
	a.tint(ctx, out)
	return out, nil
}

// DataFiles lists the game's files.
func (a *Adapter) DataFiles(ctx context.Context, prefix, contains string, limit int) ([]string, int, error) {
	a.mu.Lock()
	all := a.files
	a.mu.Unlock()
	if all == nil {
		r, err := a.mod(ctx, a.profile, "asset", "files")
		if err != nil {
			return nil, 0, err
		}
		var d struct {
			Files []string `json:"files"`
		}
		if err := json.Unmarshal(r.Result, &d); err != nil {
			return nil, 0, err
		}
		all = d.Files
		a.mu.Lock()
		a.files = all
		a.mu.Unlock()
	}
	out, n := []string{}, 0
	want := strings.ToLower(contains)
	for _, f := range all {
		if strings.HasPrefix(f, prefix) && strings.Contains(strings.ToLower(f), want) {
			n++
			if len(out) < limit {
				out = append(out, f)
			}
		}
	}
	return out, n, nil
}

// DataRead reads a BYML file as JSON.
func (a *Adapter) DataRead(ctx context.Context, file string) (any, error) {
	if strings.HasSuffix(file, ".bfevfl.zs") { // (an event, as lines)
		got, bad := a.Extract(ctx, file)
		if err := bad[file]; err != nil {
			return nil, err
		}
		l, err := FlowText(got[file])
		if err != nil {
			return nil, core.Errf("engine_failed", "%s: %v", file, err)
		}
		out := make([]any, len(l))
		for i := range l {
			out[i] = l[i]
		}
		return out, nil
	}
	r, err := a.mod(ctx, a.profile, "asset", "json", file)
	if err != nil {
		return nil, err
	}
	var d struct {
		Document any `json:"document"`
	}
	err = json.Unmarshal(r.Result, &d)
	return d.Document, err
}

// ImportMesh makes a glTF an .lsmesh and its image with `mod mesh`.
func (a *Adapter) ImportMesh(ctx context.Context, src, mesh, img string, scale, height, yaw float64) (*core.MeshAsset, error) {
	args := []string{"mesh", arg(src), "--out", arg(mesh), "--image", arg(img)}
	if height > 0 {
		args = append(args, "--height", fmt.Sprint(height))
	} else if scale > 0 {
		args = append(args, "--scale", fmt.Sprint(scale))
	}
	if yaw != 0 {
		args = append(args, "--yaw", fmt.Sprint(yaw))
	}
	r, err := a.mod(ctx, a.profile, args...)
	if err != nil {
		return nil, err
	}
	var d struct {
		Triangles int       `json:"triangles"`
		Size      core.Vec3 `json:"size"`
	}
	if err := json.Unmarshal(r.Result, &d); err != nil {
		return nil, err
	}
	return &core.MeshAsset{Size: d.Size, Triangles: d.Triangles}, nil
}

// Textures gives the files of some of the game's textures by name, exporting those not read yet: the tool takes a
// texture's name wherever it takes an actor's.
func (a *Adapter) Textures(ctx context.Context, names []string, say func(string)) (map[string]string, error) {
	file := func(n string) string { return filepath.Join(a.CatalogDir(), "game", "textures", n+".png") }
	out, miss := map[string]string{}, []string{}
	for _, n := range names {
		if n != filepath.Base(n) || strings.HasPrefix(n, ".") {
			return nil, core.Errf("bad_argument", "%q is no texture's name", n)
		}
		if isFile(file(n)) {
			out[n] = file(n)
		} else {
			miss = append(miss, n)
		}
	}
	if len(miss) == 0 {
		return out, nil
	}
	l, err := a.library(ctx)
	if err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, t := range l["textures"] {
		if n, ok := t["name"].(string); ok {
			has[n] = true
		}
	}
	ask := []string{}
	for _, n := range miss {
		if has[n] {
			ask = append(ask, n)
		}
	}
	if len(ask) == 0 {
		return out, nil
	}
	say(fmt.Sprintf("reading %d textures from the game", len(ask)))
	if err := a.export(ctx, say, ask); err != nil {
		return nil, err
	}
	for _, n := range ask {
		if isFile(file(n)) {
			out[n] = file(n)
		}
	}
	return out, nil
}

// surface is what one of the game's physics materials is, by its own physics settings, read once.
func (a *Adapter) surface(ctx context.Context, name string) (phive.Surface, error) {
	keep := filepath.Join(a.cacheDir(), "surfaces.json")
	a.reading.Lock()
	defer a.reading.Unlock()
	all := map[string]phive.Surface{}
	if b, err := os.ReadFile(keep); err == nil {
		_ = json.Unmarshal(b, &all)
	}
	if s, ok := all[name]; ok {
		return s, nil
	}
	dir := filepath.Join(a.cacheDir(), "settings-mod")
	if err := emptyMod(dir, "oot-studio/settings"); err != nil {
		return phive.Surface{}, err
	}
	if _, err := a.mod(ctx, a.profile, "asset", "extract", phive.ConfigPack, "--mod", arg(dir)); err != nil {
		return phive.Surface{}, err
	}
	b, err := os.ReadFile(filepath.Join(dir, "extracted-assets", filepath.FromSlash(strings.TrimSuffix(phive.ConfigPack, ".zs"))))
	_ = os.RemoveAll(filepath.Join(dir, "extracted-assets"))
	if err != nil {
		return phive.Surface{}, err
	}
	if b, err = phive.Member(b, phive.ConfigFile); err != nil {
		return phive.Surface{}, err
	}
	config, err := phive.Table(b)
	if err != nil {
		return phive.Surface{}, err
	}
	for _, n := range physicsMaterials {
		if s, err := phive.Preset(config, "Material_"+n); err == nil {
			all[n] = s
		}
	}
	if b, err := json.MarshalIndent(all, "", " "); err == nil {
		_ = os.WriteFile(keep, b, 0o644)
	}
	s, ok := all[name]
	if !ok {
		_, err := phive.Preset(config, "Material_"+name)
		return s, err
	}
	return s, nil
}

func emptyMod(dir, id string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "mod.toml"), []byte("id = "+js(id)+"\nname = \"OOT Studio\"\nversion = \"1.0.0\"\napi = \"0.1\"\n\n[game]\nbuilds = [\"*\"]\n"), 0o644)
}
