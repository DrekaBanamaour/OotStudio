package longshot

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ootstudio/internal/bntx"
	"ootstudio/internal/core"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
)

// wornLook is what a compile asks about the look of one of the game's things.
type wornLook struct {
	Model    string // <project>.<file>
	Shapes   []shape
	Textures map[string]bool // those of its materials the game has, by name
	Same     []string        // what else of the game's is that thing: in a shop, in a chest, on the ground
}
type shape struct {
	Name     string `json:"name"`
	Material string `json:"material"`
	Vertices int    `json:"vertices"`
	of       string
}

// pics is what its textures' names begin with: its material's, or that and the model's where models share the name.
func (s *shape) pics() string {
	if s.of != "" {
		return s.of
	}
	return s.Material
}

// wornLook reads an actor's model's parts out of the player's game.
func (a *Adapter) wornLook(ctx context.Context, actor string) (*wornLook, error) {
	l, err := a.library(ctx)
	if err != nil {
		return nil, err
	}
	w := &wornLook{Textures: map[string]bool{}}
	for _, r := range l["actors"] {
		if r["name"] == actor {
			w.Model, _ = r["model"].(string)
		}
	}
	if w.Model == "" {
		return nil, fmt.Errorf("the game's %s has no model", actor)
	}
	for _, r := range l["actors"] {
		n, _ := r["name"].(string)
		for _, k := range []string{"Obj_", "Shop_", "TBox_", "Item_"} {
			if strings.HasPrefix(n, k) && r["model"] == w.Model {
				w.Same = append(w.Same, n)
			}
		}
	}
	sort.Strings(w.Same)
	r, err := a.mod(ctx, a.profile, "shapes", "--model", w.Model)
	if err != nil {
		return nil, err
	}
	var d struct {
		Shapes []shape `json:"shapes"`
	}
	if err := json.Unmarshal(r.Result, &d); err != nil {
		return nil, err
	}
	if w.Shapes = d.Shapes; len(w.Shapes) == 0 {
		return nil, fmt.Errorf("%s has no shapes", w.Model)
	}
	sort.SliceStable(w.Shapes, func(i, j int) bool { return w.Shapes[i].Vertices > w.Shapes[j].Vertices })
	has := map[string]bool{}
	for _, r := range l["textures"] {
		if n, _ := r["name"].(string); n != "" {
			has[n] = true
		}
	}
	file, _, _ := strings.Cut(w.Model, ".")
	for i := range w.Shapes {
		s := &w.Shapes[i]
		if long := s.Material + "_" + file; !has[s.Material+"_Alb"] && has[long+"_Alb"] {
			s.of = long
		}
		for _, k := range []string{"_Alb", "_Nrm", "_Rgh", "_AO"} {
			if n := s.pics() + k; has[n] {
				w.Textures[n] = true
			}
		}
	}
	return w, nil
}

// Events are the names of the game's events.
func (a *Adapter) Events(ctx context.Context) ([]string, error) {
	a.apiMu.Lock()
	defer a.apiMu.Unlock()
	if a.events != nil {
		return a.events, nil
	}
	f, err := a.table("EventSetting")
	if err != nil {
		return nil, err
	}
	t, err := a.DataRead(ctx, f)
	if err != nil {
		return nil, err
	}
	rows, _ := t.([]any)
	out := []string{}
	for _, r := range rows {
		m, _ := r.(map[string]any)
		if n, _ := m["__RowId"].(string); n != "" {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return nil, core.Errf("engine_failed", "the game's list of events is not as expected")
	}
	sort.Strings(out)
	a.events = out
	return out, nil
}

func flat(c color.NRGBA) []byte {
	m := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	draw.Draw(m, m.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return b.Bytes()
}

// dress is an own item's look, as content.item and content.changeActor take it, and the model it needs declared.
// Nothing is named here that was not seen in the player's game: Longshot leaves out the whole project over one name.
func (c *compiler) dress(x *core.Item, from string) (look, model map[string]any) {
	if x.Mesh == "" && x.Texture == "" && x.Color == "" {
		return nil, nil
	}
	if c.worn == nil {
		return nil, nil
	}
	w, err := c.worn(from)
	if err != nil {
		c.problem("warning", "", "%s looks like %s: that one's model could not be read (%v)", x.Name, from, err)
		return nil, nil
	}
	png := func(b []byte) string {
		f := "surfaces/" + short(b) + ".png"
		c.files[f] = b
		return f
	}
	var surface []byte
	read := func(rel string) []byte {
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(rel)))
		if err != nil {
			c.problem("error", "", "%s: %v", x.Name, err)
		}
		return b
	}
	mesh := c.p.Mesh(x.Mesh)
	if mesh != nil && (mesh.Origin != nil || c.ofGame(mesh)) && c.release {
		c.problem("error", "", "%s looks like %s out of %s, which stays on this PC: give it a model of your own to make a mod others can install", x.Name, mesh.Name, mesh.Source)
		return nil, nil
	}
	switch {
	case x.Texture != "":
		surface = read(x.Texture)
	case x.Color != "":
		rgb, _ := geom.Color(x.Color)
		surface = flat(rgbOf(rgb))
	case mesh != nil && mesh.Texture != "":
		surface = read(mesh.Texture)
	}
	// (the largest of its parts whose surface the game has by name)
	var main *shape
	for i, s := range w.Shapes {
		if w.Textures[s.pics()+"_Alb"] {
			main = &w.Shapes[i]
			break
		}
	}
	skin := map[string]any{}
	if main != nil && surface != nil {
		skin[main.pics()+"_Alb"] = png(surface)
	} else if surface != nil {
		c.problem("warning", "", "%s keeps the surface of %s: its texture was not found by name", x.Name, from)
	}
	if mesh == nil {
		if x.Mesh != "" {
			c.problem("error", "", "%s: its model is gone from the project", x.Name)
		}
		if len(skin) == 0 {
			return nil, nil
		}
		for _, s := range w.Shapes { // (a colour or a texture goes on all its parts)
			if n := s.pics() + "_Alb"; w.Textures[n] && skin[n] == nil {
				skin[n] = skin[main.pics()+"_Alb"]
			}
		}
		return map[string]any{"skin": skin}, nil
	}
	if main == nil && len(w.Shapes) > 1 {
		c.problem("warning", "", "%s looks like %s: none of that one's parts can take your model", x.Name, from)
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(mesh.File)))
	var m *geom.Mesh
	if err == nil {
		m, err = geom.Decode(b)
	}
	if err != nil {
		c.problem("error", "", "%s: %v", x.Name, err)
		return nil, nil
	}
	if f := x.Fit; f != nil {
		m = m.Moved(geom.V3(f.Position), geom.V3(f.Rotation), geom.V3(f.Scale))
	}
	g := m.GLB()
	file := "models/" + short(g) + ".glb"
	c.files[file] = g
	model = map[string]any{"id": x.ID + "M", "gltf": file, "from": w.Model}
	if main != nil {
		if len(w.Shapes) > 1 {
			model["wears"] = main.pics() + "_Alb"
		}
		for _, k := range []struct { // (the copied one's relief, sheen and shade do not fit another shape)
			of, own string
			c       color.NRGBA
		}{{"_Nrm", mesh.Normal, color.NRGBA{128, 128, 255, 255}}, {"_Rgh", mesh.Rough, color.NRGBA{140, 140, 140, 255}}, {"_AO", "", color.NRGBA{255, 255, 255, 255}}} {
			if n := main.pics() + k.of; w.Textures[n] {
				b := flat(k.c)
				if k.own != "" {
					b = read(k.own)
				} else if o := c.beside(mesh, map[string]string{"_Nrm": "-normal.png", "_Rgh": "-rough.png"}[k.of]); o != nil {
					b = o
				}
				if b != nil {
					skin[n] = map[string]any{"file": png(b)}
				}
			}
		}
	}
	if len(skin) > 0 {
		model["skin"] = skin
	}
	return nil, model
}

// beside is a file that lies by a mesh's own, by its name.
func (c *compiler) beside(a *core.MeshAsset, end string) []byte {
	if end == "" {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(strings.TrimSuffix(a.File, ".lsmesh")+end)))
	if err != nil {
		return nil
	}
	return b
}

// ofGame is whether a mesh is made of a game's own model or pictures, which stay on this PC.
func (c *compiler) ofGame(a *core.MeshAsset) bool { return a.OfGame || c.beside(a, ".ofgame") != nil }

func rgbOf(v any) color.NRGBA {
	switch c := v.(type) {
	case color.NRGBA:
		return c
	case color.RGBA:
		return color.NRGBA{c.R, c.G, c.B, 255}
	case [3]float64:
		k := func(f float64) uint8 { return uint8(max(0, min(255, f*255+0.5))) }
		return color.NRGBA{k(c[0]), k(c[1]), k(c[2]), 255}
	}
	return color.NRGBA{200, 200, 200, 255}
}

// gear is an own thing for the content module: declared new, or as a change of the one it takes the place of.
type gear struct {
	Model  map[string]any `json:"model,omitempty"`
	Item   map[string]any `json:"item,omitempty"`
	Change map[string]any `json:"change,omitempty"`
	Also   []string       `json:"also,omitempty"` // changed as that one is
	Texts  [][2]string    `json:"texts,omitempty"`
}

func (c *compiler) gear(x *core.Item) (*gear, error) {
	if !x.Replaces {
		v, err := c.item(x)
		if err != nil {
			return nil, err
		}
		g := &gear{Item: v}
		look, model := c.dress(x, v["from"].(string))
		for k, s := range look {
			v[k] = s
		}
		g.Model = model
		return g, nil
	}
	g := &gear{}
	look, model := c.dress(x, x.From)
	if g.Model = model; look != nil || model != nil {
		g.Change = map[string]any{"actor": x.From}
		for k, s := range look {
			g.Change[k] = s
		}
		if w, err := c.worn(x.From); err == nil && model != nil {
			g.Also = w.Same
		}
	}
	say := x.Description
	if say == "" {
		say = x.Name
	}
	get := x.GetMessage
	if get == "" {
		get = x.Name
	}
	g.Texts = [][2]string{{x.From + "_Name", x.Name}, {x.From + "_Caption", say}, {x.From + "_GetCaption", say}, {x.From + "_GetMessage", get}}
	if x.Icon != "" {
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(x.Icon)))
		if err != nil {
			return nil, err
		}
		im, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return nil, err
		}
		r := im.Bounds()
		m := image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		draw.Draw(m, m.Rect, im, r.Min, draw.Src)
		t, err := bntx.Write(x.From, bntx.RGBA8SRGB, r.Dx(), r.Dy(), m.Pix, false)
		if err != nil {
			return nil, err
		}
		c.files["romfs/UI/Tex/Icon/"+x.From+".bntx.zs"] = phive.Frame(t)
	}
	return g, nil
}

// rtGear is a thing whose powers the runtime gives Link while he has it on.
type rtGear struct {
	Item    string  `json:"item"` // the game's name, or the end of an own one's
	Own     bool    `json:"own"`
	Kind    string  `json:"kind"`
	Attack  float64 `json:"attack,omitempty"`
	Defence float64 `json:"defence,omitempty"`
	Speed   float64 `json:"speed,omitempty"`
	Regen   float64 `json:"regen,omitempty"`
}

func gearOf(p *core.Project) (out []rtGear) {
	for _, x := range p.Items {
		if w := x.Powers; w != nil && x.Kind != "" && x.Kind != "item" {
			g := rtGear{Item: x.From, Kind: x.Kind, Attack: w.Attack, Defence: w.Defence, Speed: w.Speed, Regen: w.Regen}
			if !x.Replaces {
				g.Item, g.Own = x.ID, true
			}
			out = append(out, g)
		}
	}
	return
}

// standIns are the game's names of the own things that take one's place, by id.
func standInNames(p *core.Project) map[string]string {
	m := map[string]string{}
	for _, x := range p.Items {
		if x.Replaces {
			m[x.ID] = strings.TrimSpace(x.From)
		}
	}
	return m
}
