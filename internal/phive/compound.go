package phive

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
)

// Body is a still solid of a map: its faces in the map's own space, all of one surface.
type Body struct {
	Quads   []Quad // (their Surface is not read)
	Surface Surface
	Layer   uint8 // the kind of thing it is to the game: LayerGround for a map's ground
}

// The game's layers a map's solids are on.
const LayerGround = 6

// Placed is one of a map's placements that is solid: its placement's hash and its bodies.
type Placed struct {
	Hash   uint64
	Bodies []Body
}

// Water is a box of water: At the middle of its surface, Size the box that hangs below it, Turn about the up axis in
// radians, Hash its placement's.
type Water struct {
	At, Size [3]float64
	Turn     float64
	Hash     uint64
}

const (
	headSize  = 51888
	slots     = 160
	waterKind = 28
)

// Compound writes the file a map's own solids and water are in (Phive/StaticCompoundBody/<folder>/<map>...bphsc): the
// ground is there as the map comes up, before Link is. actor is the hash of the map's own actor, which holds none of
// them. Longshot's writer (`static_compound`) in Go, checked against it like the mesh's.
func Compound(name string, actor uint64, placed []Placed, waters []Water) ([]byte, error) {
	if len(name) > 127 {
		return nil, fmt.Errorf("a map's name of %d letters is too long", len(name))
	}
	if len(waters) > math.MaxUint16 {
		return nil, fmt.Errorf("%d boxes of water", len(waters))
	}
	type made struct {
		*section
		surface, actor int
		layer          uint8
	}
	surfaces := []Surface{Ground}
	var all []made
	for k, p := range placed {
		for _, b := range p.Bodies {
			at := -1
			for i, s := range surfaces {
				if s == b.Surface {
					at = i
				}
			}
			if at < 0 {
				at = len(surfaces)
				surfaces = append(surfaces, b.Surface)
			}
			for _, q := range b.Quads {
				for _, c := range q.P {
					for _, v := range c {
						if !(math.Abs(v) <= reach) {
							return nil, fmt.Errorf("a corner past %v m from the middle, or no number", reach)
						}
					}
				}
			}
			ms, err := cut(b.Quads, false)
			if err != nil {
				return nil, err
			}
			for _, m := range ms {
				all = append(all, made{m, at, k + 1, b.Layer})
			}
		}
	}
	if len(all) == 0 || len(all) > mostPieces {
		return nil, fmt.Errorf("a map's solids are cut into %d meshes: it takes 1 to %d", len(all), mostPieces)
	}
	var layers []uint8
	for _, m := range all {
		has := false
		for _, l := range layers {
			has = has || l == m.layer
		}
		if !has {
			layers = append(layers, m.layer)
		}
	}
	place, shapes := make([]uint16, len(all)), [][]byte{}
	for _, l := range layers {
		var mine []instance
		for k, m := range all {
			if m.layer == l {
				place[k] = uint16(len(mine))
				mine = append(mine, instance{m.section, uint16(k)})
			}
		}
		shapes = append(shapes, group(mine))
	}
	le := binary.LittleEndian
	head := make([]byte, headSize)
	for i := 0; i < 4096; i++ {
		none := []byte{0, 0, 0, 0xff, 0xff, 0}
		copy(head[6*i:], none)
		copy(head[24576+6*i:], none)
		if i < len(layers) {
			copy(head[6*i:], []byte{0, 0, 0, layers[i], 0, 0})
		}
	}
	hashes := []uint64{actor}
	for _, p := range placed {
		hashes = append(hashes, p.Hash)
	}
	rows := len(hashes)
	for _, w := range waters {
		has := false
		for _, h := range hashes[1:rows] {
			has = has || h == w.Hash
		}
		if !has {
			hashes = append(hashes, w.Hash)
		}
	}
	for k, v := range []int{len(all), 0, len(layers), 0, len(hashes), len(all), len(surfaces), len(surfaces)} {
		le.PutUint32(head[49152+4*k:], uint32(v))
	}
	for k := 0; k < 63; k++ {
		copy(head[49248+40*k:], []byte{0xff, 0xff})
	}
	le.PutUint16(head[49210:], uint16(len(waters)))
	copy(head[51744:], name)
	le.PutUint32(head[51872:], uint32(len(waters)))
	var actors []byte
	for k, h := range hashes {
		first, last := int32(-1), int32(-1)
		for i, m := range all {
			if m.actor == k && k < rows {
				if first < 0 {
					first = int32(i)
				}
				last = int32(i)
			}
		}
		actors = le.AppendUint64(le.AppendUint32(le.AppendUint32(actors, uint32(first)), uint32(last)), h)
		if k == 0 {
			h = 0
		}
		actors = append(le.AppendUint32(actors, uint32(h)), make([]byte, 12)...)
	}
	n := 2 * len(hashes)
	table, index := make([]byte, 8*n), make([]byte, 2*n)
	for k, h := range hashes {
		for _, o := range hashes[:k] {
			if o == h {
				return nil, fmt.Errorf("two of the map's solids have the hash %x", h)
			}
		}
		if h == 0 {
			return nil, fmt.Errorf("one of the map's solids has no hash")
		}
		at := int(h % uint64(n))
		for le.Uint64(table[8*at:]) != 0 {
			at = (at + 1) % n
		}
		le.PutUint64(table[8*at:], h)
		le.PutUint16(index[2*at:], uint16(k))
	}
	if len(hashes) > 1 {
		for len(index)%16 != 0 {
			index = append(index, 0)
		}
	}
	var bodies, props, hits, water []byte
	for k, m := range all {
		bodies = append(le.AppendUint32(bodies, uint32(k)), 0, m.layer, 0, 1)
		bodies = le.AppendUint16(le.AppendUint16(bodies, uint16(m.actor)), place[k])
		bodies = le.AppendUint32(le.AppendUint32(bodies, uint32(m.surface)), 1)
	}
	for _, s := range surfaces {
		props = le.AppendUint64(le.AppendUint32(le.AppendUint32(props, s.Material), s.Sub), s.Tags)
		hits = le.AppendUint64(le.AppendUint64(hits, s.Layers), s.SubLayer)
	}
	for _, w := range waters {
		water = append(water, make([]byte, 8)...)
		for _, v := range []float64{1, w.Size[0], w.Size[1], w.Size[2], 0, w.Turn, 0, w.At[0], w.At[1], w.At[2]} {
			water = le.AppendUint32(water, math.Float32bits(float32(v)))
		}
		water = append(le.AppendUint64(le.AppendUint32(le.AppendUint32(water, waterKind), 0), w.Hash), make([]byte, 8)...)
	}
	parts := append([][]byte{head, actors, table, index, bodies, props, hits, make([]byte, 16*len(surfaces)), nil, nil, nil}, shapes...)
	if len(waters) > 0 {
		parts = append(parts, append(water, make([]byte, 8)...))
	}
	parts = append(parts, nil, nil)
	out := make([]byte, (12+8*slots+15)/16*16)
	copy(out, []byte{'P', 'h', 'i', 'v', 'e', 0, 2, 2, 0xff, 0xfe, 2, slots})
	for i, p := range parts {
		for len(out)%8 != 0 {
			out = append(out, 0)
		}
		le.PutUint32(out[12+4*i:], uint32(len(out)))
		le.PutUint32(out[12+4*slots+4*i:], uint32(len(p)))
		out = append(out, p...)
	}
	return out, nil
}

type instance struct {
	*section
	tag uint16
}

const (
	kCompound = 1
	kInstance = 48
)

// group is the tagfile of one layer's meshes, each where it is in the map.
func group(list []instance) []byte {
	n := len(list)
	var boxes []item
	lo, hi := [3]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}, [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	for i, m := range list {
		b := item{id: uint32(i)}
		for k := range b.lo {
			b.lo[k], b.hi[k] = m.lo[k]+m.centre[k], m.hi[k]+m.centre[k]
			lo[k], hi[k] = min(lo[k], b.lo[k]), max(hi[k], b.hi[k])
		}
		boxes = append(boxes, b)
	}
	tree := simdTree(boxes, false)
	at := 0
	place := func(size, count int) int {
		a := at
		at = (at + size*count + 15) / 16 * 16
		return a
	}
	comp, insts, nodes := place(184, 1), place(64, n), place(128, len(tree))
	type spot struct{ mesh, tags, nodes, sec, bvh, prims, verts, inner int }
	spots := make([]spot, n)
	for i, m := range list {
		spots[i] = spot{place(160, 1), place(8, 2), place(128, 3), place(64, 1), place(28, len(m.bvh)), place(4, len(m.prims)), place(1, m.vertexBytes()), place(1, m.interiorBytes())}
	}
	d, items, le := make([]byte, at), make([]byte, 12), binary.LittleEndian
	note := func(kind uint32, off, count int) {
		items = le.AppendUint32(le.AppendUint32(le.AppendUint32(items, kind), uint32(off)), uint32(count))
	}
	rel := func(field, to, count int) { // (the long form of view)
		if count > 0 {
			le.PutUint64(d[field:], uint64(int64(to-field)))
		}
		le.PutUint32(d[field+8:], uint32(count))
	}
	note(kCompound|object, comp, 1)
	note(kInstance|array, insts, n)
	note(kNode|array, nodes, len(tree))
	for _, s := range spots {
		note(kMesh|object, s.mesh, 1)
	}
	copy(d[comp+24:], []byte{9, 2, 0, 0, uint8(bits.Len32(uint32(n)))})
	rel(comp+56, insts, n)
	le.PutUint32(d[comp+72:], math.MaxUint32)
	le.PutUint32(d[comp+76:], uint32(n))
	rel(comp+80, nodes, len(tree))
	le.PutUint32(d[comp+96:], 1)
	d[comp+108] = 1
	le.PutUint32(d[comp+112:], uint32(n)<<9)
	var r float32
	for k := range lo {
		h := (hi[k] - lo[k]) / 2
		r += float32(h * h)
	}
	d[comp+116], d[comp+117] = 1, 1
	le.PutUint16(d[comp+118:], uint16((math.Float32bits(float32(math.Sqrt(float64(r))))+0xffff)>>16))
	putFloats(d, comp+120, hi[0], hi[1], hi[2], lo[2], lo[0], lo[1])
	le.PutUint32(d[comp+176:], math.MaxUint32)
	for k, m := range list {
		a := insts + 64*k
		putFloats(d, a, 0, 0, 0, 1, m.centre[0], m.centre[1], m.centre[2])
		le.PutUint32(d[a+28:], 0x162)
		putFloats(d, a+32, 1, 1, 1)
		le.PutUint16(d[a+44:], m.tag)
		le.PutUint16(d[a+46:], math.MaxUint16)
		le.PutUint64(d[a+48:], uint64(int64(spots[k].mesh-a-48)))
	}
	for k, t := range tree {
		putNode(d[nodes+128*k:], t)
	}
	for k, m := range list {
		s := spots[k]
		note(kTag|array, s.tags, 2)
		note(kNode|array, s.nodes, 3)
		note(kSec|array, s.sec, 1)
		note(kBox|array, s.bvh, len(m.bvh))
		note(kPrim|array, s.prims, len(m.prims))
		note(kByte|array, s.verts, m.vertexBytes())
		note(kByte|array, s.inner, m.interiorBytes())
		copy(d[s.mesh+24:], []byte{7, 2, 0x00, 0x40, 9})
		le.PutUint32(d[s.mesh+56:], math.MaxUint32)
		putFloats(d, s.mesh+64, 512, 512, 512, 0, 1.0/512, 1.0/512, 1.0/512, 0)
		view(d, s.mesh+96, s.tags, 2)
		rel(s.mesh+104, s.nodes, 3)
		le.PutUint32(d[s.mesh+120:], 1)
		d[s.mesh+132] = 1
		view(d, s.mesh+136, s.sec, 1)
		le.PutUint32(d[s.tags+8:], 1022)
		le.PutUint16(d[s.tags+12:], math.MaxUint16)
		putNode(d[s.nodes:], nil)
		putNode(d[s.nodes+128:], &treeNode{lanes: []item{{2, m.lo, m.hi}}, depth: 2, leaves: 1})
		putNode(d[s.nodes+256:], &treeNode{lanes: []item{{0, m.lo, m.hi}}, leaf: true, depth: 1, parent: 1, leaves: 1})
		m.put(d, s.sec, s.bvh, s.prims, s.verts, s.inner)
	}
	return block("TAG0", false, block("SDKV", true, []byte("20250200")), block("DATA", true, d), typeSection,
		block("INDX", false, block("ITEM", true, items)))
}
