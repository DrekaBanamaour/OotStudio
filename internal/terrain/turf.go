package terrain

import (
	"encoding/binary"
	"math"
	"math/rand"
	"sort"
)

// The game's own grass. It lies in a file of each map's (Foliage/Placement/Scene/<map>/<map>.<scene>.Turf.flnt), which
// the game grows its blades from by itself:
//
//   - 4, and how many cells follow; then three pairs of a least value and a span, for three of a patch's bytes: how deep
//     it is, how long its blades are, and one more; 32 bytes in all;
//   - the cells, GridSize metres each way: a byte for x, y and z, 127 the one that begins at 0 (measured against the
//     things that lie on the ground of the game's own field), and a zero, in the order of the number they make; a cell with more patches than 256 is there again;
//   - where each cell's patches begin, and where the last ends;
//   - the patches, 12 bytes each: its place in the cell, a 256th each; how deep it is on a slope; its blades' length; the
//     kind of grass, by its place in Foliage/ResTurfList; and how it is coloured and drawn.

// Grasses are the kinds of grass a layer grows, by the game's list of them.
var Grasses = map[string]byte{"green": 0, "half-withered": 1, "mostly-withered": 2, "withered": 3, "fresh": 4, "half-fresh": 5, "icy": 6, "desert": 7, "mountain": 8}

// Grass is what grows on a layer.
type Grass struct {
	Kind   byte
	On     bool
	Length float64 // metres, 0.08 to 1.2
	Dense  float64 // 0 to 1: how much of the ground it covers
}

// TurfGrid is the cells' size, and turfStep how far apart two patches are.
const (
	TurfGrid = 8.0
	turfStep = 0.5
	turfMost = 256
)

type cellKey [3]byte // z, y, x: in the order the cells stand
type patch [12]byte

// cellOf is the cell a point of the world is in, and a patch that stands there.
func cellOf(p [3]float64) (k cellKey, q patch, ok bool) { return cellIn(p, TurfGrid) }

func cellIn(p [3]float64, grid float64) (k cellKey, q patch, ok bool) {
	for i := range p {
		cell := math.Floor(p[i] / grid)
		if cell < -127 || cell > 128 {
			return k, q, false
		}
		k[2-i] = byte(int(cell) + 127)
		q[i] = byte(math.Min(255, math.Floor((p[i]/grid-cell)*256)))
	}
	return k, q, true
}

// Turf plants grass over the ground, about a point of the world: the file, and how many patches it has. Steeper ground
// than 48 degrees grows none.
func (f *Field) Turf(at [3]float64, layers []Grass) ([]byte, int) {
	by := map[cellKey][]patch{}
	rng := rand.New(rand.NewSource(1))
	n := 0
	const least, span = 0.08, 1.2
	for z := -f.SizeZ()/2 + turfStep/2; z < f.SizeZ()/2; z += turfStep {
		for x := -f.SizeX()/2 + turfStep/2; x < f.SizeX()/2; x += turfStep {
			px, pz := x+(rng.Float64()-0.5)*turfStep*0.9, z+(rng.Float64()-0.5)*turfStep*0.9
			roll, a, b, c, d, e := rng.Float64(), rng.Float64(), rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64(), rng.Float64()
			best, w := -1, 0.0
			all := 0.0
			for l, g := range layers {
				if !g.On {
					continue
				}
				v := f.Weight(l, px, pz)
				all += v
				if v*g.Dense > w {
					best, w = l, v*g.Dense
				}
			}
			if best < 0 || all < 0.35 || roll > w*1.6 {
				continue
			}
			slope := f.Slope(px, pz)
			if slope > 48 {
				continue
			}
			h, ok := f.Height(px, pz)
			if !ok {
				continue
			}
			g := layers[best]
			k, q, ok := cellOf([3]float64{px + at[0], h + at[1], pz + at[2]})
			if !ok {
				continue
			}
			// (shorter where the ground is thinly covered, as at a path's edge)
			long := g.Length * (0.75 + 0.5*a) * math.Min(1, 0.45+all*0.6)
			q[3] = b8(5 + math.Tan(slope*math.Pi/180)*60)
			q[4] = b8((long - least) / span * 255)
			q[5] = g.Kind
			q[6] = b8(70 + 70*e)
			q[7] = 255
			q[9] = b8(148 + 10*b)
			q[10] = b8(48 + 8*c + 2*d)
			by[k] = append(by[k], q)
			n++
		}
	}
	return packPatches(by, [6]float32{0.01, 0.82, least, span, 0, 0.4}), n
}

// packPatches writes what stands in the cells as the game's file has it.
func packPatches(by map[cellKey][]patch, head [6]float32) []byte {
	keys := make([]cellKey, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		return uint(a[0])<<16|uint(a[1])<<8|uint(a[2]) < uint(b[0])<<16|uint(b[1])<<8|uint(b[2])
	})
	var cells, from, body []byte
	le := binary.LittleEndian
	count, done := uint32(0), uint32(0)
	for _, k := range keys {
		for l := by[k]; len(l) > 0; {
			m := min(len(l), turfMost)
			cells = append(cells, k[2], k[1], k[0], 0)
			from = le.AppendUint32(from, done)
			for _, q := range l[:m] {
				body = append(body, q[:]...)
			}
			done += uint32(m)
			count++
			l = l[m:]
		}
	}
	b := le.AppendUint32(nil, 4)
	b = le.AppendUint32(b, count)
	for _, v := range head {
		b = le.AppendUint32(b, math.Float32bits(v))
	}
	b = append(append(b, cells...), from...)
	return append(le.AppendUint32(b, done), body...)
}
