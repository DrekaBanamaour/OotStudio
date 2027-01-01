package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"ootstudio/internal/geom"
	"ootstudio/internal/n3ds"
)

// Majora's Mask 3D, out of the player's own dump of it: models and whole places come into the project as its own
// meshes, and wear textures of the engine's game where the author says so. What comes of it stays on this PC.

const mmRoom = 0.03 // metres a unit of its places: Link is 1.7 m tall there

type mmBook struct {
	mu   sync.Mutex
	rom  *n3ds.ROM
	path string
	kept []*mmThing
}

// mmThing is a place or a model as it was read.
type mmThing struct {
	kind, from string
	models     []*n3ds.Model
	scene      *n3ds.Scene
	place      *n3ds.Place
}

func (s *Studio) mmFile() string { return filepath.Join(s.Root, "majora3d.json") }

// mmOpen opens the dump: the one named before, or one found in Downloads or beside the studio.
func (s *Studio) mmOpen() (*n3ds.ROM, error) {
	s.mm.mu.Lock()
	defer s.mm.mu.Unlock()
	if s.mm.rom != nil {
		return s.mm.rom, nil
	}
	var in struct{ Path string }
	if b, err := os.ReadFile(s.mmFile()); err == nil {
		_ = json.Unmarshal(b, &in)
	}
	var last error
	if in.Path != "" {
		if last = s.mmSet(in.Path); last == nil {
			return s.mm.rom, nil
		}
	}
	for _, p := range mmFind(s.Root) {
		if err := s.mmSet(p); err == nil {
			return s.mm.rom, nil
		} else if last == nil {
			last = fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
	}
	e := Errf("missing_file", "no dump of Majora's Mask 3D is chosen").WithHint("mm_source with the path of your own decrypted .cci or .3ds")
	if last != nil {
		e.Message += ": " + last.Error()
	}
	return nil, e
}

func (s *Studio) mmSet(p string) error {
	r, err := n3ds.Open(p)
	if err != nil {
		return err
	}
	if s.mm.rom != nil {
		s.mm.rom.Close()
	}
	s.mm.rom, s.mm.path, s.mm.kept = r, p, nil
	b, _ := json.Marshal(map[string]string{"path": p})
	return os.WriteFile(s.mmFile(), b, 0o644)
}

// mmFind looks where a dump usually is.
func mmFind(root string) (out []string) {
	dirs := []string{filepath.Dir(root), filepath.Dir(filepath.Dir(root))}
	if h, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(h, "Downloads"), filepath.Join(h, "Documents"), filepath.Join(h, "Desktop"))
	}
	see := func(d string, es []os.DirEntry) {
		for _, e := range es {
			if x := strings.ToLower(filepath.Ext(e.Name())); !e.IsDir() && (x == ".cci" || x == ".3ds") {
				out = append(out, filepath.Join(d, e.Name()))
			}
		}
	}
	for _, d := range dirs {
		es, _ := os.ReadDir(d)
		see(d, es)
		for _, e := range es {
			if e.IsDir() {
				in, _ := os.ReadDir(filepath.Join(d, e.Name()))
				see(filepath.Join(d, e.Name()), in)
			}
		}
	}
	return out
}

// mmRead reads a place's rooms, or one model ("actors/x.gar.lzs#2").
func (s *Studio) mmRead(kind, from string) (*mmThing, error) {
	r, err := s.mmOpen()
	if err != nil {
		return nil, err
	}
	s.mm.mu.Lock()
	defer s.mm.mu.Unlock()
	for _, t := range s.mm.kept {
		if t.kind == kind && t.from == from {
			return t, nil
		}
	}
	t := &mmThing{kind: kind, from: from}
	if kind == "place" {
		for _, p := range r.Places() {
			if p.ID == from {
				t.place = p
			}
		}
		if t.place == nil {
			return nil, Errf("not_found", "the game has no place %q", from).WithHint("mm_places lists them")
		}
		b, err := r.Read(t.place.Scene)
		if err == nil {
			t.scene, err = n3ds.ReadScene(b)
		}
		if err != nil {
			return nil, Errf("damaged", "%s: %v", t.place.Scene, err)
		}
		for _, f := range t.place.Rooms {
			b, err := r.Read(f)
			if err != nil {
				return nil, Errf("damaged", "%s: %v", f, err)
			}
			m := &n3ds.Model{Name: f}
			for _, e := range n3ds.Models(f, b) { // (one a room, as far as is known)
				if m, err = n3ds.ReadModel(e.Data); err != nil {
					return nil, Errf("damaged", "%s: %v", f, err)
				}
				break
			}
			t.models = append(t.models, m)
		}
	} else {
		file, num, _ := strings.Cut(from, "#")
		b, err := r.Read(file)
		if err != nil {
			return nil, Errf("not_found", "%v", err).WithHint("mm_models lists them")
		}
		l := n3ds.Models(file, b)
		n, _ := strconv.Atoi(num)
		if n < 0 || n >= len(l) {
			return nil, Errf("not_found", "%s holds %d models", file, len(l))
		}
		m, err := n3ds.ReadModel(l[n].Data)
		if err != nil {
			return nil, Errf("damaged", "%s: %v", from, err)
		}
		if l[n].Name != "" {
			m.Name = l[n].Name
		}
		t.models = []*n3ds.Model{m}
	}
	s.mm.kept = append(s.mm.kept, t)
	if len(s.mm.kept) > 4 {
		s.mm.kept = s.mm.kept[1:]
	}
	return t, nil
}

// mmScale is how large a model most likely is meant: the game sizes each by its own code, so this is a first guess.
func mmScale(file string, m *n3ds.Model) float64 {
	k := mmRoom * 0.01
	if strings.Contains(file, "_gi_") {
		k = mmRoom * 0.2
	}
	lo, hi := m.Box()
	big := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	for big*k < 0.12 && big > 0 {
		k *= 10
	}
	for big*k > 60 {
		k /= 10
	}
	return k
}

// MMModel is a place or a model with its own textures, as .glb.
func (s *Studio) MMModel(kind, from string) ([]byte, error) {
	t, err := s.mmRead(kind, from)
	if err != nil {
		return nil, err
	}
	k := mmRoom
	if kind != "place" {
		k = mmScale(from, t.models[0])
	}
	return n3ds.GLB(t.models[0].Name, t.models, k)
}

// MMTexture is one of its textures, as .png.
func (s *Studio) MMTexture(kind, from, key string) ([]byte, error) {
	t, err := s.mmRead(kind, from)
	if err != nil {
		return nil, err
	}
	for _, m := range t.models {
		for _, x := range m.Tex {
			if x.Key() == key {
				im, err := x.Image()
				if err != nil {
					return nil, err
				}
				return pngOf(im), nil
			}
		}
	}
	return nil, Errf("not_found", "no texture %s there", key)
}

func pngOf(m image.Image) []byte {
	var b bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, m)
	return b.Bytes()
}

// mmTex is what is known of a texture of an import.
type mmTex struct {
	Key     string  `json:"key"`
	Name    string  `json:"name"`
	W       int     `json:"width"`
	H       int     `json:"height"`
	Repeats bool    `json:"repeats"` // it tiles: any surface that repeats suits it; else it is a picture of something
	Metres  float64 `json:"metres"`  // that one repeat covers
	Area    float64 `json:"area"`    // square metres of the model that wear it
	Color   string  `json:"color"`
	Looks   string  `json:"looksLike,omitempty"`
	Swap    *Swap   `json:"swap,omitempty"`
	avg     [3]float64
	rough   float64 // how much light and dark it has: blocks and bricks, or plain
	patchy  float64 // how far its sixteenths differ: a sheet of several things, a mural, a wall with its foot
	hues    float64 // how many colours it has
}

func average(m *image.NRGBA) (a [3]float64) {
	n := 0.0
	for i := 0; i+3 < len(m.Pix); i += 4 {
		if m.Pix[i+3] < 100 {
			continue
		}
		for k := range a {
			a[k] += float64(m.Pix[i+k])
		}
		n++
	}
	for k := range a {
		a[k] /= max(n, 1)
	}
	return
}

// contrast is how far a picture's light strays from its mean, as a share of it.
func contrast(m *image.NRGBA) float64 {
	s, q, n := 0.0, 0.0, 0.0
	for i := 0; i+3 < len(m.Pix); i += 4 {
		l := 0.3*float64(m.Pix[i]) + 0.59*float64(m.Pix[i+1]) + 0.11*float64(m.Pix[i+2])
		s, q, n = s+l, q+l*l, n+1
	}
	s /= max(n, 1)
	return math.Sqrt(max(0, q/max(n, 1)-s*s)) / max(s, 1)
}

func patchy(m *image.NRGBA) float64 {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	var c [16][3]float64
	var mid [3]float64
	for i := range c {
		x0, x1, y0, y1, n := i%4*w/4, (i%4+1)*w/4, i/4*h/4, (i/4+1)*h/4, 0.0
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				for k := range mid {
					c[i][k] += float64(m.Pix[m.PixOffset(x, y)+k])
				}
				n++
			}
		}
		for k := range mid {
			c[i][k] /= max(n, 1)
			mid[k] += c[i][k] / 16
		}
	}
	s := 0.0
	for i := range c {
		for k := range mid {
			s += (c[i][k] - mid[k]) * (c[i][k] - mid[k]) / 16
		}
	}
	return math.Sqrt(s) / ((mid[0]+mid[1]+mid[2])/3 + 20)
}

func hues(m *image.NRGBA) float64 {
	var s, q [2]float64
	n := 0.0
	for i := 0; i+3 < len(m.Pix); i += 4 {
		r, g, b := float64(m.Pix[i]), float64(m.Pix[i+1]), float64(m.Pix[i+2])
		for k, v := range [2]float64{(r - g) / (r + g + b + 30), (g - b) / (r + g + b + 30)} {
			s[k], q[k] = s[k]+v, q[k]+v*v
		}
		n++
	}
	n = max(n, 1)
	return math.Sqrt(max(0, q[0]/n-s[0]*s[0]/n/n+q[1]/n-s[1]*s[1]/n/n))
}

func (t *mmThing) textures(scale float64, swaps map[string]*Swap) []*mmTex {
	by, out := map[string]*mmTex{}, []*mmTex{}
	uv := map[string]float64{}
	for _, m := range t.models {
		for i, x := range m.Tex {
			k := x.Key()
			e := by[k]
			if e == nil {
				e = &mmTex{Key: k, Name: x.Name, W: x.W, H: x.H, Swap: swaps[k]}
				if im, err := x.Image(); err == nil {
					e.avg, e.rough, e.patchy, e.hues = average(im), contrast(im), patchy(im), hues(im)
				}
				e.Color = fmt.Sprintf("#%02x%02x%02x", int(e.avg[0]), int(e.avg[1]), int(e.avg[2]))
				by[k], out = e, append(out, e)
			}
			e.Repeats = e.Repeats || m.Tiles(i)
			for _, p := range m.Parts {
				if p.Tex != i {
					continue
				}
				if p.Cut || p.Glass {
					e.Looks = "cut out"
				}
				for q := 0; q+2 < len(p.Mesh.I); q += 3 {
					a, b, c := p.Mesh.V[p.Mesh.I[q]], p.Mesh.V[p.Mesh.I[q+1]], p.Mesh.V[p.Mesh.I[q+2]]
					u, v := geom.V3{b.P[0] - a.P[0], b.P[1] - a.P[1], b.P[2] - a.P[2]}, geom.V3{c.P[0] - a.P[0], c.P[1] - a.P[1], c.P[2] - a.P[2]}
					x, y, z := u[1]*v[2]-u[2]*v[1], u[2]*v[0]-u[0]*v[2], u[0]*v[1]-u[1]*v[0]
					e.Area += math.Sqrt(x*x+y*y+z*z) / 2 * scale * scale
					uv[k] += math.Abs((b.UV[0]-a.UV[0])*(c.UV[1]-a.UV[1])-(c.UV[0]-a.UV[0])*(b.UV[1]-a.UV[1])) / 2
				}
			}
		}
	}
	for _, e := range out {
		if uv[e.Key] > 1e-6 {
			e.Metres = math.Round(math.Sqrt(e.Area/uv[e.Key])*100) / 100
		}
		e.Area = math.Round(e.Area*100) / 100
		if k := lookOf(e); e.Looks == "" {
			e.Looks = k
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Area > out[j].Area })
	return out
}

// What the textures' names say, in the game's own Japanese.
var mmWords = []struct {
	look  string
	words []string
}{
	{"picture", []string{"mark", "kimark", "mon", "mado", "window", "pos", "hata", "star", "statue", "mirror", "sky", "tenkyu", "kasumi", "hikari", "tokei", "tower", "towe", "decal", "chair", "iriguc", "multi", "obj"}},
	{"water", []string{"water", "mizu", "umi", "hunsui", "wt", "taki"}},
	{"brick", []string{"renga", "brick"}},
	{"roof", []string{"yane", "roof", "kawara"}},
	{"snow", []string{"yuki", "snow"}},
	{"ice", []string{"koori", "ice"}},
	{"sand", []string{"suna", "sand"}},
	{"grass", []string{"kusa", "grass", "siba", "koke"}},
	{"wood", []string{"ita", "wood", "ki", "maruta", "hashira", "nuki", "hasi", "yanekiwa", "ki"}},
	{"rock", []string{"iwa", "rock", "gake"}},
	{"soil", []string{"tuti", "tuchi", "tsuchi", "soil", "ana"}},
	{"metal", []string{"metal", "tetu", "pipe", "iron"}},
	{"floor", []string{"yuka", "tile", "isi", "ishi", "floor", "step", "miti"}},
	{"wall", []string{"kabe", "wall", "hasira", "tenjo", "ten"}},
}

func lookOf(t *mmTex) string {
	look := ""
	parts := strings.FieldsFunc(strings.ToLower(t.Name), func(r rune) bool { return r == '_' || r >= '0' && r <= '9' })
	for _, w := range mmWords {
		for _, p := range parts[min(1, len(parts)):] { // (the first word is the place's)
			if look == "" && (has(w.words, p) || len(p) > 4 && strings.HasPrefix(p, w.words[0]) && w.look != "picture") {
				look = w.look
			}
		}
	}
	// (measured on the textures of five places: what is one surface all over stays under this)
	if !t.Repeats || t.patchy > 0.205 || look == "wall" && t.hues > 0.083 {
		return "picture"
	}
	r, g, b := t.avg[0], t.avg[1], t.avg[2]
	green := g > r*1.08 && g > b*1.5
	switch look {
	case "floor", "", "soil":
		if green {
			return "grass"
		}
		if look == "" {
			if r > b*1.9 {
				return "wood"
			}
			return "wall"
		}
	case "wall":
		if green {
			return "moss"
		}
		if t.rough > 0.2 {
			return "stone wall"
		}
	}
	return look
}

// MMLooks are the engine's game's textures that were looked at and repeat well, by what they look like, the plainest
// first. None of the places exists in that game, so these stand in, tinted to the colour the place has.
var MMLooks = map[string][]string{
	"wall":       {"CmnTex_Map_CityPartsPlasterA", "CmnTex_Map_LakeHrlBuilding_HouseWall_Tile_A_01", "CmnTex_Map_SpiritTemple_Wall_A"},
	"stone wall": {"CmnTex_Map_Desert_A", "CmnTex_Map_CityParts_OldLimeStoneWallA", "CmnTex_Map_HrlFieldWallBrickB"},
	"brick":      {"CmnTex_Map_BrickWallA", "CmnTex_Map_HrlFieldWallBrickB", "CmnTex_Map_Desert_A"},
	"roof":       {"CmnTex_Map_CityPartsRoofA", "CmnTex_Map_LakeHrlBuilding_HouseRoof_Tile_A_01"},
	"wood":       {"CmnTex_Map_CityParts_Wood_Repeat_A_01", "CmnTex_Map_LakeHrlBuilding_HouseIn_TilingWoodPlank_A_01"},
	"floor":      {"Land_HrlCity_GroundStone_A_01", "Land_HrlCity_MainGround_A_01", "CmnTex_Map_Desert_A"},
	"grass":      {"CmnTex_Map_HrlFieldGrassA", "CmnTex_Map_HrlField_RuinMoss_A", "CmnTex_Ground_Kakariko_Grass_A"},
	"moss":       {"CmnTex_Map_HrlField_RuinMoss_A", "Plant_Kokiri_MossGround_A"},
	"soil":       {"CmnTex_Map_HidingHole_GroundSoil_A", "CmnTex_Map_KakaEntranceSoil_A"},
	"sand":       {"CmnTex_Map_SpiritTemple_Floor_A"},
	"rock":       {"CmnTex_Map_LakeHrlNature_Cliff_A_01", "CmnTex_Map_HrlFieldCliffE", "CmnTex_Map_HrlFieldRock_A", "CmnTex_Map_DodongoCave_Rock_A"},
	"snow":       {"CmnTex_Map_IceCave_Snow_A_00"},
	"ice":        {"CmnTex_Map_IceCave_Snow_C"},
	"metal":      {"CmnTex_Map_CityPartsMetal_A"},
}

// repeatFor keeps a new texture's grain the size it has in its own game, about 2.5 metres a repeat.
func repeatFor(t *mmTex) float64 {
	if t.Metres <= 0 {
		return 1
	}
	return math.Exp2(math.Round(math.Log2(min(8, max(0.125, t.Metres/2.5)))))
}

// suggested are the swaps a place starts with: what repeats and what there is a fitting surface for.
func (s *Studio) suggested(ctx context.Context, l []*mmTex) map[string]*Swap {
	out := map[string]*Swap{}
	there := map[string]bool{}
	is := func(n string) bool {
		if v, ok := there[n]; ok {
			return v
		}
		p, err := s.Engine.SearchAssets(ctx, AssetQuery{Type: "textures", Query: n + "_Alb", Limit: 1})
		there[n] = err == nil && p.Total > 0
		return there[n]
	}
	used := map[string]int{}
	for _, t := range l {
		var c []string
		for _, n := range MMLooks[t.Looks] {
			if is(n) {
				c = append(c, n)
			}
		}
		if len(c) == 0 {
			continue
		}
		// (walls of one place take turns, so that houses differ)
		n := c[used[t.Looks]%len(c)]
		if t.Looks != "wall" && t.Looks != "stone wall" {
			n = c[0]
		}
		used[t.Looks]++
		out[t.Key] = &Swap{Texture: n, Repeat: repeatFor(t), Match: 0.85}
	}
	return out
}

// toColour shifts a picture's mean colour towards another.
func toColour(m *image.NRGBA, want [3]float64, by float64) *image.NRGBA {
	if by <= 0 {
		return m
	}
	a := average(m)
	var k [3]float64
	for i := range k {
		k[i] = 1 + (min(6, max(0.05, (want[i]+2)/(a[i]+2)))-1)*min(1, by)
	}
	o := image.NewNRGBA(m.Rect)
	for i := 0; i+3 < len(m.Pix); i += 4 {
		for q := 0; q < 3; q++ {
			o.Pix[i+q] = uint8(min(255, float64(m.Pix[i+q])*k[q]))
		}
		o.Pix[i+3] = m.Pix[i+3]
	}
	return o
}

func readPicture(p string, most int) (*image.NRGBA, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	r := m.Bounds()
	n, ok := m.(*image.NRGBA)
	if !ok || r.Min != (image.Point{}) {
		n = image.NewNRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		for y := 0; y < r.Dy(); y++ {
			for x := 0; x < r.Dx(); x++ {
				n.Set(x, y, m.At(r.Min.X+x, r.Min.Y+y))
			}
		}
	}
	w, h := r.Dx(), r.Dy()
	for max(w, h) > most {
		w, h = (w+1)/2, (h+1)/2
	}
	return n3ds.Resize(n, w, h), nil
}

// mmWear makes what an import's textures wear now.
func (s *Studio) mmWear(ctx context.Context, dir string, im *Import, t *mmThing, only map[string]bool, say func(string)) (map[string]*n3ds.Skin, error) {
	var want []string
	for k, w := range im.Swaps {
		if only != nil && !only[k] {
			continue
		}
		if w.Texture != "" {
			want = append(want, w.Texture+"_Alb", w.Texture+"_Nrm", w.Texture+"_Rgh")
		}
	}
	files := map[string]string{}
	if len(want) > 0 {
		sort.Strings(want)
		say("reading the remake's textures")
		for i := 0; i < len(want); i += 60 {
			f, err := s.Engine.Textures(ctx, want[i:min(len(want), i+60)], say)
			if err != nil {
				return nil, err
			}
			for k, v := range f {
				files[k] = v
			}
		}
	}
	out := map[string]*n3ds.Skin{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	var bad error
	gate := make(chan bool, max(1, runtime.NumCPU()-1))
	seen := map[string]bool{}
	for _, m := range t.models {
		for _, x := range m.Tex {
			k := x.Key()
			if seen[k] || only != nil && !only[k] {
				continue
			}
			seen[k] = true
			wg.Add(1)
			go func() {
				defer wg.Done()
				gate <- true
				defer func() { <-gate }()
				sk, err := s.skin(dir, x, im.Swaps[k], im.Crisp, files)
				mu.Lock()
				defer mu.Unlock()
				if err != nil && bad == nil {
					bad = err
				}
				out[k] = sk
			}()
		}
	}
	wg.Wait()
	return out, bad
}

func (s *Studio) skin(dir string, x *n3ds.Tex, w *Swap, crisp bool, files map[string]string) (*n3ds.Skin, error) {
	old, err := x.Image()
	if err != nil {
		return nil, err
	}
	if w == nil {
		if crisp {
			return n3ds.Better(old), nil
		}
		return &n3ds.Skin{Base: old}, nil
	}
	sk := &n3ds.Skin{Repeat: w.Repeat, Plain: true}
	if w.Image != "" {
		if sk.Base, err = readPicture(filepath.Join(dir, filepath.FromSlash(w.Image)), 2048); err != nil {
			return nil, Errf("missing_file", "%s: %v", w.Image, err)
		}
	} else if w.Texture != "" {
		f, ok := files[w.Texture+"_Alb"]
		if !ok {
			return nil, Errf("not_found", "the game has no texture %s_Alb", w.Texture).WithHint("asset_search type textures")
		}
		if sk.Base, err = readPicture(f, 1024); err != nil {
			return nil, Errf("damaged", "%s: %v", w.Texture, err)
		}
		size := sk.Base.Rect
		if f, ok := files[w.Texture+"_Nrm"]; ok {
			if n, err := readPicture(f, 1024); err == nil {
				n = n3ds.Resize(n, size.Dx(), size.Dy())
				for i := 0; i+3 < len(n.Pix); i += 4 { // (the game's keep x and y alone)
					x, y := float64(n.Pix[i])/127.5-1, float64(n.Pix[i+1])/127.5-1
					n.Pix[i+2], n.Pix[i+3] = uint8(127.5+127.5*math.Sqrt(max(0, 1-x*x-y*y))), 255
				}
				sk.Normal = n
			}
		}
		if f, ok := files[w.Texture+"_Rgh"]; ok {
			if n, err := readPicture(f, 1024); err == nil {
				sk.Rough = n3ds.Resize(n, size.Dx(), size.Dy())
			}
		}
	} else {
		sk.Base, sk.Plain = old, false
	}
	sk.Base = toColour(sk.Base, average(old), w.Match)
	return sk, nil
}

// piece is a mesh made of an import, before it is an asset.
type piece struct {
	origin Origin
	name   string
	size   Vec3
	tris   int
	file   string
	pics   [3]string
}

// mmBuild makes an import's meshes and pictures, each in a file named by what is in it.
func (s *Studio) mmBuild(ctx context.Context, dir string, im *Import, t *mmThing, known map[string]Vec3, only map[string]bool, say func(string)) ([]*piece, error) {
	wear, err := s.mmWear(ctx, dir, im, t, only, say)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dir, "meshes"), 0o755); err != nil {
		return nil, err
	}
	write := func(b []byte, ext string) (string, error) {
		h := sha256.Sum256(b)
		rel := "meshes/x" + hex.EncodeToString(h[:10]) + ext
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if st, err := os.Stat(p); err == nil && st.Size() == int64(len(b)) {
			return rel, nil
		}
		tmp := p + NewID(".t")
		if err := os.WriteFile(tmp, b, 0o644); err != nil {
			return "", err
		}
		return rel, os.Rename(tmp, p)
	}
	var out []*piece
	type job struct {
		p *piece
		s *n3ds.Solid
	}
	var jobs []job
	for room, m := range t.models {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(t.models) > 1 {
			say(fmt.Sprintf("building room %d of %d", room+1, len(t.models)))
		}
		sk := make([]*n3ds.Skin, len(m.Tex))
		any := false
		for i, x := range m.Tex {
			sk[i] = wear[x.Key()]
		}
		for _, p := range m.Parts {
			any = any || len(p.Mesh.I) > 3
		}
		if !any { // (a room may hold nothing to see)
			continue
		}
		l, err := m.Build(sk, n3ds.Options{Scale: im.Scale, Glass: im.Glass, OneTex: im.Kind == "model"})
		if err != nil {
			if im.Kind == "place" && len(t.models) > 1 {
				say(err.Error())
				continue
			}
			return nil, Errf("unsupported", "%v", err)
		}
		for _, x := range l {
			if only != nil && im.Kind == "place" && (x.Tex < 0 || !only[m.Tex[x.Tex].Key()]) {
				continue
			}
			o := Origin{Import: im.ID, Room: room, Key: x.Key}
			name := im.Name
			if x.Tex >= 0 {
				o.Tex = m.Tex[x.Tex].Key()
				if im.Kind == "place" {
					name = x.Name
				}
			}
			jobs = append(jobs, job{&piece{origin: o, name: name}, x})
		}
	}
	say("writing " + itoa(len(jobs)) + " models")
	var wg sync.WaitGroup
	var mu sync.Mutex
	var bad error
	gate := make(chan bool, max(1, runtime.NumCPU()-1))
	for _, j := range jobs {
		out = append(out, j.p)
		wg.Add(1)
		go func() {
			defer wg.Done()
			gate <- true
			defer func() { <-gate }()
			err := settle(j.p, j.s.Mesh, known)
			if err == nil {
				j.p.file, err = write(j.s.Mesh.Encode(), ".lsmesh")
			}
			for i, m := range []*image.NRGBA{j.s.Base, j.s.Normal, j.s.Rough} {
				if m != nil && err == nil {
					j.p.pics[i], err = write(pngOf(m), ".png")
				}
			}
			if err != nil {
				mu.Lock()
				bad = err
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if bad != nil {
		return nil, bad
	}
	if t.scene != nil && known == nil {
		for _, x := range t.scene.Pieces() {
			for i := range x.Mesh.V {
				for k := range x.Mesh.V[i].P {
					x.Mesh.V[i].P[k] *= im.Scale
				}
			}
			p := &piece{origin: Origin{Import: im.ID, Solid: x.Part, Ground: x.Ground}, name: "Solid " + x.Part + ", " + strings.ToLower(x.Ground)}
			if err := settle(p, x.Mesh, nil); err != nil {
				return nil, err
			}
			if p.file, err = write(x.Mesh.Encode(), ".lsmesh"); err != nil {
				return nil, err
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func (o *Origin) id() string { return itoa(o.Room) + ":" + itoa(o.Key) + ":" + o.Solid + o.Ground }

// settle moves a mesh's origin to the middle of its base, or to where it was before.
func settle(p *piece, m *geom.Mesh, known map[string]Vec3) error {
	lo, hi := m.Box()
	at := Vec3{(lo[0] + hi[0]) / 2, lo[1], (lo[2] + hi[2]) / 2}
	if k, ok := known[p.origin.id()]; ok {
		at = k
	}
	for i := range m.V {
		for k := range at {
			m.V[i].P[k] -= at[k]
		}
	}
	p.origin.At, p.size, p.tris = at, Vec3{max(hi[0]-lo[0], 0.01), max(hi[1]-lo[1], 0.01), max(hi[2]-lo[2], 0.01)}, len(m.I)/3
	return nil
}

func (p *piece) onto(a *MeshAsset) {
	a.File, a.Texture, a.Normal, a.Rough, a.Size, a.Triangles = p.file, p.pics[0], p.pics[1], p.pics[2], p.size, p.tris
	o := p.origin
	a.Origin = &o
}

func (p *Project) Import(id string) *Import {
	for _, x := range p.Imports {
		if x.ID == id {
			return x
		}
	}
	return nil
}
