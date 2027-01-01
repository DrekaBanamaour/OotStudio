package longshot

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
)

// The game's own rocks, stumps and houses in an area of the project's, in materials that need no baked light.
//
// Their own materials take all the light of the shade from pictures baked for their map, and the game does not put an
// area's own on them: they were black wherever the sun did not reach. So in a playtest each is an object of the studio's
// in the same place, of the same mesh and the same textures, lit as everything else of the studio's is. Nothing of it
// goes in a mod to share, which keeps the game's own objects.
//
// A rock of the game's is two textures laid over each other (its stone, and the grass on top), its own relief and its
// own shade. Those are painted into one picture here, on the model's own map of itself.

// coat is a part of a model, and what it wears.
type coat struct {
	mesh *geom.Mesh
	tex  map[string]string // files of the build, by channel
}

var unseen = regexp.MustCompile(`(?i)fade|billboard|shadow|namecrash|water|farmodel`)

// coatMost is how many parts a model is taken apart in at the most.
const coatMost = 28

// baked says whether the model takes baked light.
func (x *scenery) baked() bool {
	for _, m := range x.Mats {
		if m.Baked {
			return true
		}
	}
	return false
}

// rough is the texture of a material's that says how rough it is: the one named as its colours, or the first.
func (m *sceneryMat) rough() string {
	stem := strings.TrimSuffix(m.Colour, "_Alb")
	first := ""
	for _, t := range m.Textures {
		if strings.HasSuffix(t, "_Rgh") || strings.HasSuffix(t, "_RAH") {
			if strings.TrimSuffix(strings.TrimSuffix(t, "_Rgh"), "_RAH") == stem {
				return t
			}
			if first == "" {
				first = t
			}
		}
	}
	return first
}

// layers are a material's colour textures.
func (m *sceneryMat) layers() (l []string) {
	for _, t := range m.Textures {
		if strings.HasSuffix(t, "_Alb") && t != "MaterialAlb" {
			l = append(l, t)
		}
	}
	return
}

// own is the texture with this ending made for the model alone.
func (m *sceneryMat) own(ending string) string {
	stem := strings.TrimPrefix(m.Name, "Mt_")
	for _, t := range m.Textures {
		if n, ok := strings.CutSuffix(t, ending); ok && !strings.HasPrefix(n, "CmnTex_") && (strings.HasPrefix(stem, n) || strings.HasPrefix(n, stem)) {
			return t
		}
	}
	return ""
}

// wants are the game's textures the coats of a model are made of.
func (x *scenery) wants() (l []string) {
	if !x.baked() {
		return
	}
	for i := range x.Mats {
		m := &x.Mats[i]
		for _, n := range append(m.layers(), m.Normal, m.rough(), m.own("_Nrm"), m.own("_AO")) {
			if n != "" {
				l = append(l, n)
			}
		}
	}
	return
}

func area(m *geom.Mesh) (world, flat float64) {
	for i := 0; i+2 < len(m.I); i += 3 {
		a, b, c := &m.V[m.I[i]], &m.V[m.I[i+1]], &m.V[m.I[i+2]]
		var e, f geom.V3
		for k := range e {
			e[k], f[k] = b.P[k]-a.P[k], c.P[k]-a.P[k]
		}
		world += math.Sqrt(sq(e[1]*f[2]-e[2]*f[1])+sq(e[2]*f[0]-e[0]*f[2])+sq(e[0]*f[1]-e[1]*f[0])) / 2
		flat += math.Abs((b.UV[0]-a.UV[0])*(c.UV[1]-a.UV[1])-(b.UV[1]-a.UV[1])*(c.UV[0]-a.UV[0])) / 2
	}
	return
}

func sq(v float64) float64 { return v * v }

// coats takes a model apart by what it wears. None: it is to stay the game's own.
func (c *compiler) coats(actor string, x *scenery) ([]coat, error) {
	if l, ok := c.coated[actor]; ok {
		return l, nil
	}
	if c.coated == nil {
		c.coated = map[string][]coat{}
	}
	c.coated[actor] = nil
	if c.release || !x.baked() {
		return nil, nil
	}
	total := 0.0
	type part struct {
		m    *sceneryMat
		mesh *geom.Mesh
		big  float64
	}
	var l []*part
	by := map[string]*part{}
	for i := range x.Mats {
		m := &x.Mats[i]
		if m.Mesh == nil || m.Colour == "" || unseen.MatchString(m.Name) {
			continue
		}
		a, _ := area(m.Mesh)
		total += a
		k := m.Colour + " " + m.Normal
		if len(m.layers()) > 1 {
			k += m.Name
		}
		if p := by[k]; p != nil {
			p.mesh, p.big = merged(p.mesh, m.Mesh), p.big+a
			continue
		}
		by[k] = &part{m, m.Mesh, a}
		l = append(l, by[k])
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].big > l[j].big })
	var out []coat
	for _, p := range l {
		if p.big < .0008*total || len(out) == coatMost {
			continue // (a nail, a lantern's glass: too small to be a whole object each)
		}
		t, err := c.coat(p.m, p.mesh)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	c.coated[actor] = out
	return out, nil
}

func merged(a, b *geom.Mesh) *geom.Mesh {
	o := &geom.Mesh{V: append(append([]geom.Vertex(nil), a.V...), b.V...), I: append([]uint32(nil), a.I...)}
	for _, i := range b.I {
		o.I = append(o.I, i+uint32(len(a.V)))
	}
	return o
}

func (c *compiler) coat(m *sceneryMat, mesh *geom.Mesh) (coat, error) {
	l := m.layers()
	if len(l) > 1 && !strings.HasPrefix(m.Colour, "Land_") {
		if t, err := c.painted(m, mesh, l); err != nil || t.mesh != nil {
			return t, err
		}
	}
	t := coat{mesh: &geom.Mesh{V: append([]geom.Vertex(nil), mesh.V...), I: mesh.I}, tex: map[string]string{}}
	t.mesh.Tangents()
	wear := func(key, n string) error {
		if n == "" {
			return nil
		}
		p, err := c.texture(n)
		if err != nil {
			return err
		}
		b, err := ready(c.dir, p)
		if err != nil {
			return fmt.Errorf("%s: %w", n, err)
		}
		t.tex[key] = c.picture(b)
		return nil
	}
	if err := wear("basecolor", m.Colour); err != nil {
		return coat{}, err
	}
	_ = wear("normal", m.Normal)
	_ = wear("roughness", m.rough())
	return t, nil
}

// ready is one of the game's textures as a model of the studio's wears it: colours with nothing see-through, relief with
// all its three measures. It is kept, each takes a good part of a second.
func ready(project, file string) ([]byte, error) {
	turn := geom.Opaque
	switch {
	case strings.HasSuffix(file, "_Nrm.png"):
		turn = geom.Relief
	case !strings.HasSuffix(file, "_Alb.png"):
		return os.ReadFile(file)
	}
	i, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	at := filepath.Join(project, "build", "cache", "coats", short([]byte("ready 1"), []byte(fmt.Sprint(file, i.Size(), i.ModTime().UnixNano())))+".png")
	if b, err := os.ReadFile(at); err == nil && len(b) > 0 {
		return b, nil
	}
	b, err := os.ReadFile(file)
	if err == nil {
		b, err = turn(b)
	}
	if err != nil {
		return nil, err
	}
	_ = os.MkdirAll(filepath.Dir(at), 0o755)
	if os.WriteFile(at+".tmp", b, 0o644) == nil {
		_ = os.Rename(at+".tmp", at)
	}
	return b, nil
}

// readyAll has the textures of a build's scenery ready, on all of the PC's cores.
func readyAll(project string, names []string, have map[string]string) {
	todo := make(chan string)
	var wg sync.WaitGroup
	for range max(1, runtime.NumCPU()-2) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range todo {
				_, _ = ready(project, f)
			}
		}()
	}
	seen := map[string]bool{}
	for _, n := range names {
		if f := have[n]; f != "" && !seen[n] {
			seen[n] = true
			todo <- f
		}
	}
	close(todo)
	wg.Wait()
}

func (c *compiler) picture(b []byte) string {
	f := "surfaces/" + short(b) + ".png"
	c.files[f] = b
	return f
}

// painted makes one picture of a rock's layers. No mesh: its map lies over itself, and it cannot have one.
func (c *compiler) painted(m *sceneryMat, mesh *geom.Mesh, layers []string) (coat, error) {
	lo, hi := [2]float64{1e9, 1e9}, [2]float64{-1e9, -1e9}
	for _, v := range mesh.V {
		for k := range lo {
			lo[k], hi[k] = min(lo[k], v.UV[k]), max(hi[k], v.UV[k])
		}
	}
	ext := max(hi[0]-lo[0], hi[1]-lo[1])
	if ext > 1.15 || ext <= 0 {
		return coat{}, nil
	}
	ext *= 1.01
	o := &geom.Mesh{V: append([]geom.Vertex(nil), mesh.V...), I: mesh.I}
	for i := range o.V {
		for k := range lo {
			o.V[i].UV[k] = (mesh.V[i].UV[k]-lo[k])/ext + .005
		}
	}
	world, flat := area(o)
	if flat <= 0 || world <= 0 {
		return coat{}, nil
	}
	dense := math.Sqrt(flat / world) // of the picture, a metre
	size := 512
	for size < 2048 && float64(size)*dense < 70 {
		size *= 2
	}
	o.Tangents()
	key := short([]byte("coat 1"), o.Encode(), []byte(strings.Join(m.Textures, " ")), []byte(fmt.Sprint(size)))
	dir := filepath.Join(c.dir, "build", "cache", "coats")
	a, _ := os.ReadFile(filepath.Join(dir, key+"-a.png"))
	n, _ := os.ReadFile(filepath.Join(dir, key+"-n.png"))
	if len(a) == 0 || len(n) == 0 {
		read := func(name string) (*image.NRGBA, error) {
			if name == "" {
				return nil, nil
			}
			p, err := c.texture(name)
			if err != nil {
				return nil, err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			return geom.Picture(b)
		}
		j := geom.Rock{Mesh: o, Size: size, From: lo, Ext: ext, Grass: strings.Contains(layers[1], "Grass")}
		var err error
		if j.Stone, err = read(layers[0]); err != nil {
			return coat{}, err
		}
		if j.Top, err = read(layers[1]); err != nil {
			return coat{}, err
		}
		j.Relief, _ = read(m.own("_Nrm"))
		j.Shade, _ = read(m.own("_AO"))
		var ok bool
		if a, n, ok = j.Paint(max(1, runtime.NumCPU()-1)); !ok {
			return coat{}, nil
		}
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, key+"-a.png"), a, 0o644)
		_ = os.WriteFile(filepath.Join(dir, key+"-n.png"), n, 0o644)
	}
	return coat{o, map[string]string{"basecolor": c.picture(a), "normal": c.picture(n), "roughness": c.picture(geom.Flat(.88))}}, nil
}

// clothe puts a piece of the game's scenery in a zone as objects of the studio's. False: it stays as it is.
func (c *compiler) clothe(s *core.Scene, o *core.Object, x *scenery) bool {
	l, err := c.coats(o.Actor, x)
	if err != nil {
		if !c.told[o.Actor] {
			c.told[o.Actor] = true
			c.problem("warning", o.ID, "%s: it stays the game's own and is dark in the shade: %v", o.Name, err)
		}
		return false
	}
	for i, t := range l {
		m := t.mesh
		if o.Scale != (core.Vec3{1, 1, 1}) {
			m = m.Scaled(geom.V3(o.Scale))
		}
		key := "actor"
		if i > 0 {
			key += fmt.Sprint(i)
		}
		far := 1500.0 // (a rock of a field is seen across it)
		if lo, hi := m.Box(); math.Hypot(math.Hypot(hi[0]-lo[0], hi[1]-lo[1]), hi[2]-lo[2]) < 4 {
			far = propRange
		}
		c.put(s, o.ID, key, place{Prop: c.solid(m, t.tex, "none", ""), Layer: "dynamic", Position: o.Position, Rotation: o.Rotation, CreateRange: far})
	}
	return len(l) > 0
}

// coatWants are the textures a build's scenery will ask for, each model read once.
func coatWants(scenes []*core.Scene, read func(string) (*scenery, error)) (l []string) {
	seen := map[string]bool{}
	for _, s := range scenes {
		if !s.Enabled || s.Zone == nil {
			continue
		}
		for _, o := range s.Objects {
			if o.Kind != core.KindActor || !strings.HasPrefix(o.Actor, "Land_") || seen[o.Actor] {
				continue
			}
			seen[o.Actor] = true
			if x, err := read(o.Actor); err == nil && x != nil {
				l = append(l, x.wants()...)
			}
			if t, ok := steadyTrees[o.Actor]; ok {
				for _, n := range t.skin {
					l = append(l, n)
				}
			}
		}
	}
	return
}

// steadyTrees are trees of the game's that change for a flat picture of themselves some way off, and in an area of the
// project's keep changing back and forth: each is another tree of the game's, of the same shape and always whole, in this
// one's colours.
var steadyTrees = map[string]struct {
	from string
	skin map[string]string
}{
	"Land_HrlField_Tree_A_01": {"Land_ZoraFountain_Tree_A_01", map[string]string{
		"Tree_ZoraFountain_SpruceLeaf_A_01_Alb": "Tree_HrlField_SpruceLeaf_A_01_Alb", "Tree_ZoraFountain_SpruceLeaf_A_01_Nrm": "Tree_HrlField_SpruceLeaf_A_01_Nrm", "Tree_ZoraFountain_SpruceLeaf_A_01_Rgh": "Tree_HrlField_SpruceLeaf_A_01_Rgh",
		"Tree_ZoraFountain_SpruceTrunk_A_01_Alb": "Tree_HrlField_SpruceTrunk_A_01_Alb", "Tree_ZoraFountain_SpruceTrunk_A_01_Nrm": "Tree_HrlField_SpruceTrunk_A_01_Nrm", "Tree_ZoraFountain_SpruceTrunk_A_01_Rgh": "Tree_HrlField_SpruceTrunk_A_01_Rgh"}},
}

// steady is the project's own actor for such a tree; none in a mod to share, which has the game's.
func (c *compiler) steady(actor string) string {
	t, ok := steadyTrees[actor]
	if !ok || c.release || c.look.texture == nil {
		return ""
	}
	id := "Steady" + short([]byte(actor))[:8]
	for _, x := range c.solids {
		if x.ID == id {
			return id
		}
	}
	skin := map[string]any{}
	for to, n := range t.skin {
		f, err := c.look.texture(n)
		if err != nil {
			return ""
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return ""
		}
		if strings.HasSuffix(n, "_Alb") {
			skin[to] = c.picture(b)
		} else {
			if strings.HasSuffix(n, "_Nrm") {
				if b, err = ready(c.dir, f); err != nil {
					return ""
				}
			}
			skin[to] = map[string]any{"file": c.picture(b)}
		}
	}
	c.solids = append(c.solids, solids{ID: id, From: t.from, Skin: skin})
	return id
}
