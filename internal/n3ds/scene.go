package n3ds

import (
	"bytes"
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"

	"ootstudio/internal/geom"
)

// Spot is a place someone stands at, and the way they face in degrees.
type Spot struct {
	At  geom.V3
	Yaw float64
}

// Water is a level surface: its corner nearest -x, -z, and how far it reaches.
type Water struct {
	At   geom.V3
	X, Z float64
}

// Scene is what a place's own file says beside its rooms' models.
type Scene struct {
	Starts []Spot
	Solid  map[int]*geom.Mesh // its solid faces, by the kind of ground
	Water  []Water
}

// Ground names the kinds of ground (a face's low four bits), as the studio's physics materials.
var Ground = map[int]string{0: "Soil", 1: "Sand", 2: "Stone", 3: "Stone", 4: "Stone", 5: "Stone", 6: "Grass", 7: "Stone", 8: "Grass", 9: "Wood", 10: "Wood", 11: "Soil", 12: "Ice", 13: "Cloth", 14: "Sand", 15: "Stone"}

// ReadScene reads a place's file (scenes/<name>_info.zsi).
func ReadScene(d []byte) (s *Scene, err error) {
	defer func() {
		if recover() != nil {
			s, err = nil, fmt.Errorf("the scene is not laid out as expected")
		}
	}()
	if !bytes.HasPrefix(d, []byte("ZSI")) {
		return nil, fmt.Errorf("not a scene")
	}
	d = d[16:]
	i16 := func(o int) float64 { return float64(int16(le.Uint16(d[o:]))) }
	at := func(o int) geom.V3 { return geom.V3{i16(o), i16(o + 2), i16(o + 4)} }
	u32 := func(o int) int { return int(le.Uint32(d[o:])) }
	u16 := func(o int) int { return int(le.Uint16(d[o:])) }
	s = &Scene{Solid: map[int]*geom.Mesh{}}
	for o := 0; o < 8*64 && d[o] != 0x14; o += 8 {
		n, a := int(d[o+1]), u32(o+4)
		switch d[o] {
		case 0x00:
			for i := 0; i < n; i++ {
				e := a + 16*i
				s.Starts = append(s.Starts, Spot{at(e + 2), float64(u16(e+10) >> 7)}) // (its turn is in degrees, over seven bits of something else)
			}
		case 0x03:
			nv, np, nt, nw := u16(a+0xe), u16(a+0x10), u16(a+0x12), u16(a+0x16)
			vs, ps, ts, ws := u32(a+0x18), u32(a+0x1c), u32(a+0x20), u32(a+0x28)
			for i := 0; i < np; i++ {
				p := ps + 20*i
				kind := 2
				if t := u16(p); t < nt {
					kind = u32(ts+8*t+4) & 15
				}
				a, b, c := u16(p+2)&0x1fff, u16(p+4)&0x1fff, u16(p+6)&0x1fff
				if a >= nv || b >= nv || c >= nv {
					return nil, fmt.Errorf("a solid face names a corner that is not there")
				}
				m := s.Solid[kind]
				if m == nil {
					m = &geom.Mesh{}
					s.Solid[kind] = m
				}
				norm := geom.V3{i16(p+8) / 32767, i16(p+10) / 32767, i16(p+12) / 32767}
				x, y, z := at(vs+6*a), at(vs+6*b), at(vs+6*c)
				// (the corners go round the front as the face's own normal has it)
				e, f := geom.V3{y[0] - x[0], y[1] - x[1], y[2] - x[2]}, geom.V3{z[0] - x[0], z[1] - x[1], z[2] - x[2]}
				if (e[1]*f[2]-e[2]*f[1])*norm[0]+(e[2]*f[0]-e[0]*f[2])*norm[1]+(e[0]*f[1]-e[1]*f[0])*norm[2] < 0 {
					y, z = z, y
				}
				uv := [2]float64{}
				t := geom.V3{1, 0, 0}
				m.Tri(m.Add(x, norm, t, uv), m.Add(y, norm, t, uv), m.Add(z, norm, t, uv))
			}
			for i := 0; i < nw && ws > 0; i++ {
				e := ws + 16*i
				s.Water = append(s.Water, Water{at(e), i16(e + 6), i16(e + 8)})
			}
		}
	}
	return s, nil
}

// Height is the solid ground under a point, if there is any, no more than reach below it.
func (s *Scene) Height(p geom.V3, reach float64) (float64, bool) {
	best, ok := math.Inf(-1), false
	for _, m := range s.Solid {
		for i := 0; i+2 < len(m.I); i += 3 {
			a, b, c := m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P
			d := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
			if math.Abs(d) < 1e-9 || m.V[m.I[i]].N[1] < 0.3 {
				continue
			}
			u := ((b[2]-c[2])*(p[0]-c[0]) + (c[0]-b[0])*(p[2]-c[2])) / d
			v := ((c[2]-a[2])*(p[0]-c[0]) + (a[0]-c[0])*(p[2]-c[2])) / d
			if u < -1e-6 || v < -1e-6 || u+v > 1+1e-6 {
				continue
			}
			if y := u*a[1] + v*b[1] + (1-u-v)*c[1]; y <= p[1]+20 && y >= p[1]-reach && y > best {
				best, ok = y, true
			}
		}
	}
	return best, ok
}

// Place is a place of the game: its scene file and its rooms'.
type Place struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Group string   `json:"group"`
	Scene string   `json:"-"`
	Rooms []string `json:"-"`
	Count int      `json:"rooms"`
	Size  int64    `json:"bytes"`
}

var roomRe = regexp.MustCompile(`^(.*)_(\d+)_info\.zsi$`)

// Places lists them.
func (r *ROM) Places() []*Place {
	by := map[string]*Place{}
	get := func(id string) *Place {
		if by[id] == nil {
			p := &Place{ID: id, Name: strings.TrimPrefix(id, "z2_"), Group: "Other"}
			if n, ok := placeNames[id]; ok {
				p.Group, p.Name, _ = strings.Cut(n, "/")
			}
			by[id] = p
		}
		return by[id]
	}
	for _, f := range r.Files {
		dir, n := path.Split(f.Name)
		if dir != "scenes/" && dir != "scene/" {
			continue
		}
		if m := roomRe.FindStringSubmatch(n); m != nil {
			p := get(m[1])
			p.Rooms, p.Count, p.Size = append(p.Rooms, f.Name), p.Count+1, p.Size+f.Size
		} else if id, ok := strings.CutSuffix(n, "_info.zsi"); ok {
			get(id).Scene = f.Name
		}
	}
	out := []*Place{}
	for _, p := range by {
		if p.Count > 0 && p.Scene != "" {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// What players call the places, by their files' names.
var placeNames = map[string]string{
	"z2_clocktower": "Clock Town/South Clock Town", "z2_town": "Clock Town/East Clock Town", "z2_backtown": "Clock Town/North Clock Town", "z2_ichiba": "Clock Town/West Clock Town", "z2_alley": "Clock Town/Laundry Pool",
	"z2_insidetower": "Clock Town/Inside the Clock Tower", "z2_okujou": "Clock Town/Clock Tower rooftop", "z2_yadoya": "Clock Town/Stock Pot Inn", "z2_milk_bar": "Clock Town/Milk Bar", "z2_sonchonoie": "Clock Town/Mayor's Residence",
	"z2_8itemshop": "Clock Town/Trading Post", "z2_ayashiishop": "Clock Town/Curiosity Shop", "z2_bomya": "Clock Town/Bomb Shop", "z2_bowling": "Clock Town/Honey and Darling's Shop", "z2_doujou": "Clock Town/Swordsman's School", "z2_posthouse": "Clock Town/Post Office",
	"z2_takarakuji": "Clock Town/Lottery Shop", "z2_takaraya": "Clock Town/Treasure Chest Shop", "z2_syateki_mizu": "Clock Town/Town Shooting Gallery", "z2_dekutes": "Clock Town/Deku Scrub Playground", "z2_tenmon_dai": "Clock Town/Astral Observatory",
	"z2_00keikoku": "Termina Field/Termina Field", "z2_lost_woods": "Termina Field/Lost Woods", "z2_openingdan": "Termina Field/Before Clock Town", "z2_kakusiana": "Termina Field/Grottos", "kakusiana": "Termina Field/Grottos", "z2_yousei_izumi": "Termina Field/Fairy's Fountain",
	"z2_24kemonomiti": "Swamp/Road to Southern Swamp", "z2_20sichitai": "Swamp/Southern Swamp", "z2_20sichitai2": "Swamp/Southern Swamp, cleared", "z2_26sarunomori": "Swamp/Woods of Mystery", "z2_22dekucity": "Swamp/Deku Palace", "z2_deku_king": "Swamp/Deku King's Chamber",
	"z2_21miturinmae": "Swamp/Woodfall", "z2_miturin": "Swamp/Woodfall Temple", "z2_miturin_bs": "Swamp/Odolwa's Lair", "z2_kinsta1": "Swamp/Swamp Spider House", "z2_map_shop": "Swamp/Tourist Information", "z2_witch_shop": "Swamp/Magic Hags' Potion Shop", "z2_syateki_mori": "Swamp/Swamp Shooting Gallery", "z2_danpei": "Swamp/Deku Shrine",
	"z2_10yukiyamanomura": "Mountain/Mountain Village, winter", "z2_10yukiyamanomura2": "Mountain/Mountain Village, spring", "z2_11goronnosato": "Mountain/Goron Village, winter", "z2_11goronnosato2": "Mountain/Goron Village, spring", "z2_12hakuginmae": "Mountain/Snowhead",
	"z2_13hubukinomiti": "Mountain/Path to Mountain Village", "z2_14yukidamanomiti": "Mountain/Path to Snowhead", "z2_16goron_house": "Mountain/Goron Shrine", "z2_17setugen": "Mountain/Path to Goron Village, winter", "z2_17setugen2": "Mountain/Path to Goron Village, spring",
	"z2_goron_haka": "Mountain/Goron Graveyard", "z2_goronrace": "Mountain/Goron Racetrack", "z2_goronshop": "Mountain/Goron Shop", "z2_hakugin": "Mountain/Snowhead Temple", "z2_hakugin_bs": "Mountain/Goht's Lair", "z2_kajiya": "Mountain/Mountain Smithy", "z2_meganeana": "Mountain/Lone Peak Shrine",
	"z2_romanymae": "Ranch/Milk Road", "z2_f01": "Ranch/Romani Ranch", "z2_f01_b": "Ranch/Doggy Racetrack", "z2_f01c": "Ranch/Cucco Shack", "z2_omoya": "Ranch/Ranch House and Barn", "z2_koeponarace": "Ranch/Gorman Track",
	"z2_30gyoson": "Great Bay/Great Bay Coast", "z2_31misaki": "Great Bay/Zora Cape", "z2_33zoracity": "Great Bay/Zora Hall", "z2_bandroom": "Great Bay/Zora Hall rooms", "z2_zolashop": "Great Bay/Zora Shop", "z2_35taki": "Great Bay/Waterfall Rapids", "z2_sea": "Great Bay/Great Bay Temple", "z2_sea_bs": "Great Bay/Gyorg's Lair",
	"z2_sinkai": "Great Bay/Pinnacle Rock", "z2_labo": "Great Bay/Marine Research Lab", "z2_fisherman": "Great Bay/Fisherman's Hut", "z2_kindan2": "Great Bay/Oceanside Spider House", "z2_toride": "Great Bay/Pirates' Fortress, outside", "z2_kaizoku": "Great Bay/Pirates' Fortress", "z2_pirate": "Great Bay/Pirates' Fortress, inside", "z2_konpeki_ent": "Great Bay/Great Bay",
	"z2_ikanamae": "Ikana/Road to Ikana", "z2_ikana": "Ikana/Ikana Canyon", "z2_boti": "Ikana/Ikana Graveyard", "z2_hakashita": "Ikana/Beneath the Graveyard", "z2_castle": "Ikana/Ancient Castle of Ikana", "z2_ikninside": "Ikana/Igos du Ikana's Lair", "z2_redead": "Ikana/Beneath the Well", "z2_musichouse": "Ikana/Music Box House",
	"z2_f40": "Ikana/Stone Tower", "z2_f41": "Ikana/Stone Tower, turned over", "z2_inisie_n": "Ikana/Stone Tower Temple", "z2_inisie_r": "Ikana/Stone Tower Temple, turned over", "z2_inisie_bs": "Ikana/Twinmold's Lair", "z2_random": "Ikana/Secret Shrine", "z2_tougites": "Ikana/Poe Hut", "z2_secom": "Ikana/Sakon's Hideout", "z2_danpei2test": "Ikana/Dampe's House",
	"z2_sougen": "The Moon/The Moon", "z2_last_bs": "The Moon/Majora's Lair", "z2_last_deku": "The Moon/Deku Trial", "z2_last_goron": "The Moon/Goron Trial", "z2_last_zora": "The Moon/Zora Trial", "z2_last_link": "The Moon/Link Trial", "z2_kyojinnoma": "The Moon/Giants' Chamber",
	"z2_turibori": "Fishing/Swamp Fishing Hole", "z2_turibori2": "Fishing/Ocean Fishing Hole",
}

// Piece is a part of a place's solid faces: of its floor, the lowest ground there is, or of all else; and of one kind.
type Piece struct {
	Part   string // floor or walls
	Ground string
	Mesh   *geom.Mesh
}

// Lowest is the lowest ground at a point, whatever is above it, and its kind.
func (s *Scene) Lowest(x, z float64) (y float64, kind int, ok bool) {
	y = math.Inf(1)
	for k, m := range s.Solid {
		for i := 0; i+2 < len(m.I); i += 3 {
			a, b, c := m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P
			if m.V[m.I[i]].N[1] < 0.5 || x < min(a[0], b[0], c[0]) || x > max(a[0], b[0], c[0]) || z < min(a[2], b[2], c[2]) || z > max(a[2], b[2], c[2]) {
				continue
			}
			d := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
			if math.Abs(d) < 1e-9 {
				continue
			}
			u, v := ((b[2]-c[2])*(x-c[0])+(c[0]-b[0])*(z-c[2]))/d, ((c[2]-a[2])*(x-c[0])+(a[0]-c[0])*(z-c[2]))/d
			if u < -1e-6 || v < -1e-6 || u+v > 1+1e-6 {
				continue
			}
			if h := u*a[1] + v*b[1] + (1-u-v)*c[1]; h < y {
				y, kind, ok = h, k, true
			}
		}
	}
	return
}

// Pieces parts the solid faces.
func (s *Scene) Pieces() []*Piece {
	by := map[string]*Piece{}
	keys := []string{}
	for k, m := range s.Solid {
		for i := 0; i+2 < len(m.I); i += 3 {
			part := "walls"
			a, b, c := m.V[m.I[i]], m.V[m.I[i+1]], m.V[m.I[i+2]]
			if a.N[1] >= 0.5 {
				x, y, z := (a.P[0]+b.P[0]+c.P[0])/3, (a.P[1]+b.P[1]+c.P[1])/3, (a.P[2]+b.P[2]+c.P[2])/3
				if h, _, ok := s.Lowest(x, z); ok && y-h < 1 {
					part = "floor"
				}
			}
			g := Ground[k]
			id := part + g
			p := by[id]
			if p == nil {
				p = &Piece{part, g, &geom.Mesh{}}
				by[id], keys = p, append(keys, id)
			}
			n := uint32(len(p.Mesh.V))
			p.Mesh.V = append(p.Mesh.V, a, b, c)
			p.Mesh.Tri(n, n+1, n+2)
		}
	}
	sort.Strings(keys)
	out := []*Piece{}
	for _, k := range keys {
		out = append(out, by[k])
	}
	return out
}

// Grid is Lowest at the points of a grid, all at once; no ground is +Inf.
func (s *Scene) Grid(nx, nz int, x0, z0, dx, dz float64) (ys []float64, kinds []int) {
	ys, kinds = make([]float64, nx*nz), make([]int, nx*nz)
	for i := range ys {
		ys[i] = math.Inf(1)
	}
	for k, m := range s.Solid {
		for i := 0; i+2 < len(m.I); i += 3 {
			a, b, c := m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P
			d := (b[2]-c[2])*(a[0]-c[0]) + (c[0]-b[0])*(a[2]-c[2])
			if m.V[m.I[i]].N[1] < 0.5 || math.Abs(d) < 1e-12 {
				continue
			}
			i0, i1 := int(math.Ceil((min(a[0], b[0], c[0])-x0)/dx-1e-6)), int(math.Floor((max(a[0], b[0], c[0])-x0)/dx+1e-6))
			j0, j1 := int(math.Ceil((min(a[2], b[2], c[2])-z0)/dz-1e-6)), int(math.Floor((max(a[2], b[2], c[2])-z0)/dz+1e-6))
			for j := max(0, j0); j <= min(nz-1, j1); j++ {
				for q := max(0, i0); q <= min(nx-1, i1); q++ {
					x, z := x0+float64(q)*dx, z0+float64(j)*dz
					u, v := ((b[2]-c[2])*(x-c[0])+(c[0]-b[0])*(z-c[2]))/d, ((c[2]-a[2])*(x-c[0])+(a[0]-c[0])*(z-c[2]))/d
					if u < -1e-6 || v < -1e-6 || u+v > 1+1e-6 {
						continue
					}
					if h := u*a[1] + v*b[1] + (1-u-v)*c[1]; h < ys[j*nx+q] {
						ys[j*nx+q], kinds[j*nx+q] = h, k
					}
				}
			}
		}
	}
	return
}
