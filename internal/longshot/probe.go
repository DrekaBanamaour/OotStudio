package longshot

import (
	"encoding/binary"
	"math"

	"ootstudio/internal/core"
	"ootstudio/internal/phive"
	"ootstudio/internal/terrain"
)

// The light in the shade. The game's scenery takes the sky's light, and the light its surroundings throw back, from
// probes each map has in a grid (Bake/Probe/Scene/<map>): meta says where the grid begins, how large its cells are and
// how many there are, resident has the eight at each cell's corners, and the finer ones are in files of their own, which
// a cell may say it has none of (5). A probe is where it stands, whether it counts, and 28 halves: the first four terms
// of spherical harmonics (even; up; the two sides) of the sun's light thrown back, red, green and blue, with how much of
// the sky it sees as the fourth; then of the sky's own light thrown back. Where a map has no probes its scenery is black
// but for the sun, so a zone gets its own.

const probeCell = 64.0

// probeMost is how many cells a zone's grid has at most. The game's own maps, all on 64 m cells, have 330 at the most
// (Death Mountain Trail; Hyrule Field has 324), and a grid far past that brings the game down as the map loads.
const probeMost = 320

// probeGrid is the grid over lo to hi: where it begins and how many cells it is each way. What is too large for one loses
// its height first, from the top, then its far sides.
func probeGrid(lo, hi core.Vec3) (o [3]float64, n [3]int) {
	for i := range o {
		n[i] = max(1, int(math.Ceil((hi[i]-lo[i]+8)/probeCell)))
	}
	for n[0]*n[1]*n[2] > probeMost {
		switch {
		case n[1] > 3:
			n[1]--
		case n[0] >= n[2]:
			n[0]--
		default:
			n[2]--
		}
	}
	for i := range o {
		o[i] = math.Floor((lo[i]+hi[i])/2 - float64(n[i])*probeCell/2)
	}
	o[1] = math.Floor(lo[1] - 4)
	return o, n
}

func half(v float64) uint16 {
	f := math.Float32bits(float32(v))
	s, e, m := uint16(f>>16&0x8000), int(f>>23&255)-112, f&0x7fffff
	switch {
	case e <= 0:
		if e < -10 {
			return s
		}
		m |= 0x800000
		return s | uint16((m>>(14-e)+1)>>1)
	case e >= 31:
		return s | 0x7bff
	}
	r := uint32(e)<<10 | m>>13
	if m&0x1000 != 0 {
		r++
	}
	return s | uint16(r)
}

// probes writes a zone's: lo and hi bound what is in it.
func probes(lo, hi core.Vec3, height func(x, z float64) (float64, bool), tone func(x, z float64) [3]float64) (meta, resident []byte) {
	le := binary.LittleEndian
	o, n := probeGrid(lo, hi)
	cells := n[0] * n[1] * n[2]
	u := func(b []byte, v ...uint32) []byte {
		for _, x := range v {
			b = le.AppendUint32(b, x)
		}
		return b
	}
	f := func(b []byte, v ...float64) []byte {
		for _, x := range v {
			b = le.AppendUint32(b, math.Float32bits(float32(x)))
		}
		return b
	}
	meta = u(nil, 2, 0, 0, 0)
	meta = f(meta, o[0], o[1], o[2], probeCell)
	meta = u(meta, uint32(n[0]), uint32(n[1]), uint32(n[2]), 32, 4, 4, 1, 0)
	for i := 0; i < 4; i++ {
		meta = u(meta, 8, 0, 0, 0)
	}
	for i := 0; i < cells; i++ {
		meta = u(meta, 5, 0, 0, 0)
	}
	probe := map[[3]int][]byte{}
	at := func(i, j, k int) []byte {
		key := [3]int{i, j, k}
		if b, ok := probe[key]; ok {
			return b
		}
		p := [3]float64{o[0] + float64(i)*probeCell, o[1] + float64(j)*probeCell, o[2] + float64(k)*probeCell}
		b := f(nil, p[0], p[1], p[2])
		b = u(b, 1)
		// (one under the ground is between those above it for what stands on the ground: it sees what is seen from there)
		eye := p
		if h, ok := height(p[0], p[2]); ok {
			eye[1] = math.Max(eye[1], h+2)
		}
		// how much of the sky it sees: rings of looks over the hills about it
		even, up := 0.0, 0.0
		const around, rings = 12, 6
		for a := 0; a < around; a++ {
			rise := -1.0 // the horizon, as the height's share of the way
			s, c := math.Sincos(2 * math.Pi * (float64(a) + 0.5) / around)
			for d := 6.0; d < 260; d *= 1.35 {
				if h, ok := height(eye[0]+s*d, eye[2]+c*d); ok {
					rise = math.Max(rise, (h-eye[1])/math.Hypot(d, h-eye[1]))
				}
			}
			rise = math.Max(0, rise)
			// (the sky from the horizon up: the two terms' integrals over it)
			even += 0.28209 * 2 * math.Pi * (1 - rise) / around
			up += 0.48860 * math.Pi * (1 - rise*rise) / around
		}
		t := tone(p[0], p[2])
		fade := math.Exp(-math.Max(0, p[1]-eye[1]) / 60)
		if h, ok := height(p[0], p[2]); ok {
			fade = math.Exp(-math.Max(0, p[1]-h) / 60)
		}
		open := even / 1.7725
		v := [28]float64{}
		for i := 0; i < 3; i++ {
			v[i] = 1.15 * t[i] * open * (0.45 + 0.55*fade)    // the sun's, off the ground
			v[4+i] = -v[i] * 0.42                             // and from below
			v[16+i] = 0.24 * t[i] * open * (0.45 + 0.55*fade) // the sky's
			v[19+i] = -v[16+i] * 0.7
		}
		v[3], v[7] = even, up
		for _, x := range v {
			b = le.AppendUint16(b, half(x))
		}
		probe[key] = b
		return b
	}
	resident = u(nil, 2, 0, 0, 0, uint32(cells), 0, 0, 0)
	for k := 0; k < n[2]; k++ {
		for j := 0; j < n[1]; j++ {
			for i := 0; i < n[0]; i++ {
				resident = u(resident, 1, 0, 1, 2, 3, 4, 5, 6, 7, 0, 0, 0)
				resident = f(resident, 1)
				resident = u(resident, 4, 8, 0, 0, 0, 0, 0, 0)
				for c := 0; c < 8; c++ {
					resident = append(resident, at(i+c&1, j+c>>1&1, k+c>>2)...)
				}
			}
		}
	}
	return meta, resident
}

// light writes a zone's probes over all that is in it.
func (c *compiler) light(s *core.Scene, base string) {
	// (over the land, where there is one: woods and hills beyond it are only looked at, and would make the grid huge)
	lo, hi, landed := core.Vec3{-64, -16, -64}, core.Vec3{64, 48, 64}, false
	for _, o := range s.Objects {
		landed = landed || o.Kind == core.KindTerrain && o.Terrain != nil
	}
	type land struct {
		f  *terrain.Field
		at core.Vec3
		l  [][3]float64
	}
	var ls []land
	grow := func(p core.Vec3) {
		for i := range p {
			lo[i], hi[i] = math.Min(lo[i], p[i]), math.Max(hi[i], p[i])
		}
	}
	for _, o := range s.Objects {
		if math.Abs(o.Position[0]) > 1500 || math.Abs(o.Position[2]) > 1500 { // (what stands at the sky's edge has its light)
			continue
		}
		if o.Kind == core.KindTerrain && o.Terrain != nil {
			f, err := core.LoadTerrain(c.dir, o.Terrain)
			if err != nil {
				continue
			}
			w := land{f: f, at: o.Position}
			for _, l := range o.Terrain.Layers {
				w.l = append(w.l, toneOf(l))
			}
			ls = append(ls, w)
			grow(core.Vec3{o.Position[0] - f.SizeX()/2, o.Position[1] + o.Terrain.Low, o.Position[2] - f.SizeZ()/2})
			grow(core.Vec3{o.Position[0] + f.SizeX()/2, o.Position[1] + o.Terrain.High + 20, o.Position[2] + f.SizeZ()/2})
			continue
		}
		if landed {
			continue
		}
		grow(o.Position)
		grow(core.Vec3{o.Position[0], o.Position[1] + math.Max(20, o.Size[1]), o.Position[2]})
	}
	height := func(x, z float64) (float64, bool) {
		y, ok := math.Inf(-1), false
		for _, w := range ls {
			if h, in := w.f.Height(x-w.at[0], z-w.at[2]); in {
				y, ok = math.Max(y, h+w.at[1]), true
			}
		}
		return y, ok
	}
	tone := func(x, z float64) [3]float64 {
		// (the ground's colour, over the stretch about it)
		t, n := [3]float64{}, 0.0
		for _, w := range ls {
			for i := -2; i <= 2; i++ {
				for j := -2; j <= 2; j++ {
					px, pz := x-w.at[0]+float64(i)*14, z-w.at[2]+float64(j)*14
					if _, in := w.f.Height(px, pz); !in {
						continue
					}
					for k, q := range w.l {
						v := w.f.Weight(k, px, pz)
						n += v
						for e := range t {
							t[e] += q[e] * v
						}
					}
				}
			}
		}
		if n == 0 {
			return [3]float64{0.25, 0.22, 0.16}
		}
		for e := range t {
			t[e] /= n
		}
		return t
	}
	meta, resident := probes(lo, hi, height, tone)
	d := "romfs/Bake/Probe/Scene/" + s.Map + "/"
	c.files[d+"meta.bkprmb.zs"], c.files[d+"resident.bkprcb.zs"] = phive.Frame(meta), phive.Frame(resident)
}

// toneOf is the light a layer's ground throws back, by what it is.
func toneOf(l core.TerrainLayer) [3]float64 {
	switch l.Physics {
	case "Grass":
		return [3]float64{0.20, 0.22, 0.09}
	case "Sand":
		if l.Grass == "icy" {
			return [3]float64{0.55, 0.60, 0.68}
		}
		return [3]float64{0.46, 0.37, 0.25}
	case "Ice":
		return [3]float64{0.55, 0.60, 0.68}
	case "Stone", "Stone_Heavy":
		return [3]float64{0.24, 0.24, 0.24}
	}
	return [3]float64{0.27, 0.20, 0.13}
}
