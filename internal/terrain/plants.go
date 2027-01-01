package terrain

import (
	"math"
	"math/rand"
)

// What else the game plants over its ground by itself, in files of the same layout as the grass's: Undergrowth4, its
// small plants and flowers (Foliage/ResShootLeafUndergrowthList), Stone, its pebbles (ResStoneList), and Forest, the
// trees of far woods, which face the camera (ResForestList).

// Growth is what stands on a layer besides grass.
type Growth struct {
	Plants string  // one of Plantings
	Dense  float64 // 0 to 1
	Stones string  // one of Pebbles
	Rocky  float64 // 0 to 1
}

type share struct {
	kind   byte
	weight float64
	patchy float64 // how much they keep together: metres across
	lo, hi float64 // of their own size
}

// Plantings are mixes of the game's small plants, as its own fields have them.
var Plantings = map[string][]share{
	"meadow":  {{14, 3, 9, 0.7, 1}, {9, 3, 14, 0.7, 1}, {35, 3, 11, 0.7, 1}, {23, 1.6, 7, 0.7, 1}, {22, 0.8, 5, 0.8, 1}, {24, 0.7, 6, 0.8, 1}},
	"flowers": {{16, 2, 5, 0.8, 1}, {22, 2, 6, 0.8, 1}, {23, 2, 7, 0.8, 1}, {24, 2, 6, 0.8, 1}, {25, 2, 5, 0.8, 1}, {14, 1, 9, 0.7, 1}},
	"woods":   {{2, 3, 8, 0.7, 1}, {14, 3, 9, 0.7, 1}, {1, 2, 6, 0.7, 1}, {5, 1.6, 5, 0.7, 1}, {12, 1.2, 6, 0.7, 1}, {15, 1, 7, 0.7, 1}},
	"canyon":  {{26, 2, 8, 0.6, 1}, {27, 2, 9, 0.6, 1}, {28, 1.5, 7, 0.6, 1}, {29, 1, 6, 0.6, 1}},
	"desert":  {{8, 1, 12, 0.6, 1}},
	"snow":    {{45, 1, 9, 0.6, 1}, {46, 1, 9, 0.6, 1}},
}

// Pebbles are mixes of the game's small stones.
var Pebbles = map[string][]share{
	"field":  {{12, 2, 6, 0.15, 0.5}, {13, 1, 5, 0.15, 0.45}, {14, 1, 5, 0.15, 0.45}, {16, 2, 6, 0.15, 0.5}},
	"path":   {{15, 1, 3, 0.1, 0.3}, {16, 2, 3, 0.1, 0.35}},
	"canyon": {{5, 2, 6, 0.2, 0.7}, {19, 1, 6, 0.2, 0.6}},
	"sand":   {{1, 1, 8, 0.15, 0.5}, {16, 1, 7, 0.1, 0.4}},
	"snow":   {{8, 1, 9, 0.2, 0.6}},
}

// bumps is smooth noise, 0 to 1, in patches about size metres across.
func bumps(x, z, size float64, seed uint32) float64 {
	h := func(i, j int) float64 {
		n := uint32(i)*374761393 + uint32(j)*668265263 + seed*2246822519
		n = (n ^ n>>13) * 1274126177
		return float64((n^n>>16)&0xffff) / 65535
	}
	x, z = x/size, z/size
	i, j := math.Floor(x), math.Floor(z)
	a, b := x-i, z-j
	a, b = a*a*(3-2*a), b*b*(3-2*b)
	p, q := int(i), int(j)
	return (h(p, q)*(1-a)+h(p+1, q)*a)*(1-b) + (h(p, q+1)*(1-a)+h(p+1, q+1)*a)*b
}

// Undergrowth plants the small plants and the stones of every layer, about a point of the world: the two files, nil for
// one with nothing in it.
func (f *Field) Undergrowth(at [3]float64, layers []Growth) (plants, stones []byte, n, m int) {
	grow, lie := map[cellKey][]patch{}, map[cellKey][]patch{}
	rng := rand.New(rand.NewSource(7))
	const step = 0.7
	for z := -f.SizeZ()/2 + step/2; z < f.SizeZ()/2; z += step {
		for x := -f.SizeX()/2 + step/2; x < f.SizeX()/2; x += step {
			px, pz := x+(rng.Float64()-0.5)*step, z+(rng.Float64()-0.5)*step
			r, tilt, size, pick, stone := rng.Float64(), rng.NormFloat64(), rng.Float64(), rng.Float64(), rng.Float64()
			best, w := -1, 0.45
			for l := range layers {
				if v := f.Weight(l, px, pz); v > w {
					best, w = l, v
				}
			}
			if best < 0 {
				continue
			}
			g := layers[best]
			put := func(to map[cellKey][]patch, mix []share, dense float64, pebble bool) bool {
				if len(mix) == 0 || dense <= 0 {
					return false
				}
				// (each kind has its own places; where two meet the stronger stands)
				top, k := 0.0, -1
				for i, s := range mix {
					v := bumps(px+at[0], pz+at[2], s.patchy, uint32(s.kind)*31+uint32(i))
					v = math.Max(0, v-0.52) * 2.1 * math.Sqrt(s.weight) * (0.7 + 0.6*pick)
					if v > top {
						top, k = v, i
					}
				}
				u := r
				if pebble {
					u = stone
				}
				if k < 0 || u > dense*math.Min(1, top*1.6) {
					return false
				}
				slope := f.Slope(px, pz)
				if slope > 42 {
					return false
				}
				h, ok := f.Height(px, pz)
				if !ok {
					return false
				}
				c, q, ok := cellOf([3]float64{px + at[0], h + at[1], pz + at[2]})
				if !ok {
					return false
				}
				s := mix[k]
				q[3] = b8(3 + math.Tan(slope*math.Pi/180)*40)
				q[4] = b8(255 * (s.lo + (s.hi-s.lo)*size))
				q[5] = s.kind
				if !pebble {
					q[6] = b8(126 + 18*tilt)
					q[10] = b8(2 + 4*pick)
				}
				q[7] = 255
				to[c] = append(to[c], q)
				return true
			}
			if put(grow, Plantings[g.Plants], g.Dense, false) {
				n++
			}
			if put(lie, Pebbles[g.Stones], g.Rocky, true) {
				m++
			}
		}
	}
	if n > 0 {
		plants = packPatches(grow, [6]float32{})
	}
	if m > 0 {
		stones = packPatches(lie, [6]float32{0.005, 0.2})
	}
	return
}

// Woods are the kinds of far trees.
var Woods = map[string]byte{"pine": 0, "broadleaf": 2, "broadleaf2": 3, "broadleaf3": 4, "dark pine": 8, "snowy pine": 9, "fir": 10}

// WoodGrid is the side of the far woods' cells: four of the grass's. (Written in the grass's own they stood four times as
// far out and as high: a wood in the sky.)
const WoodGrid = 4 * TurfGrid

// FarTree is one tree of a far wood.
type FarTree struct {
	At   [3]float64
	Kind byte
	W, H float64 // metres
}

// Forest writes the far trees' file.
func Forest(l []FarTree) ([]byte, int) {
	const w0, w1, h0, h1 = 1.5, 10.0, 4.0, 22.0
	by, n := map[cellKey][]patch{}, 0
	rng := rand.New(rand.NewSource(3))
	for _, t := range l {
		k, q, ok := cellIn(t.At, WoodGrid)
		if !ok {
			continue
		}
		q[5], q[7] = t.Kind, b8(205+50*rng.Float64())
		q[8], q[9] = b8((t.W-w0)/w1*255), b8((t.H-h0)/h1*255)
		by[k] = append(by[k], q)
		n++
	}
	if n == 0 {
		return nil, 0
	}
	return packPatches(by, [6]float32{0, 0, w0, w1, h0, h1}), n
}
