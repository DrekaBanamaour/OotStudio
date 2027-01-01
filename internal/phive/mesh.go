// Package phive writes the game's own collision files: a mesh shape (`.bphsh`), what a piece of ground or a building of
// the game has. It is Longshot's writer (game/crates/content/src/phive, GPL-3.0-or-later) in Go: the same bytes for the
// same mesh, which its tests check against that writer. types.bin is the format's own description of its classes, which
// is the same in every file.
package phive

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"sort"
)

//go:embed types.bin
var typeSection []byte

// Quad is four corners, counter-clockwise seen from outside (a triangle's last two the same). The game cuts it from the
// first corner to the third.
type Quad struct {
	P       [4][3]float64
	Surface int
}

// Surface is what a face is to the game: its material and what it hits.
type Surface struct {
	Material, Sub          uint32
	Tags, Layers, SubLayer uint64
}

// Ground is the game's plain ground: stone, which all a still body hits.
var Ground = Surface{7, 5, 0x200, 0x3fffff, 0x07ffffffeeffffff}

const (
	piece      = 50.0
	mostVerts  = 255
	mostPrims  = 240
	reach      = 20000.0
	mostTags   = 1 << 16
	mostPieces = 4096
)

type node8 struct {
	boxes [6]uint32
	data  [4]uint8
}
type section struct {
	verts  [][3]uint16
	origin [3]int32
	prims  [][4]uint8
	bvh    []node8
	scale  [3]float32
	offset [3]int16
	lo, hi [3]float32
	centre [3]float32 // of a mesh in a map's compound, which is about its own box's middle
	props  []int
}

func (s *section) vertexBytes() int   { return 6*len(s.verts) + 2 }
func (s *section) interiorBytes() int { return (2*len(s.prims) + 7) / 8 }

// File writes a mesh shape's file of quads in the shape's own space.
func File(quads []Quad, surfaces []Surface) ([]byte, error) {
	if len(quads) == 0 || len(surfaces) == 0 || len(surfaces) > 4096 {
		return nil, fmt.Errorf("a mesh shape has quads, and 1 to 4096 surfaces")
	}
	for _, q := range quads {
		if q.Surface < 0 || q.Surface >= len(surfaces) {
			return nil, fmt.Errorf("a quad's surface is none of the mesh's")
		}
		for _, p := range q.P {
			for _, v := range p {
				if !(math.Abs(v) <= reach) {
					return nil, fmt.Errorf("a corner past %v m from the middle, or no number", reach)
				}
			}
		}
	}
	secs, err := sections(quads)
	if err != nil {
		return nil, err
	}
	if len(secs) > mostPieces {
		return nil, fmt.Errorf("%d sections: a mesh shape holds at most %d", len(secs), mostPieces)
	}
	tag, err := tagfile(secs)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	var props, hits []byte
	for _, s := range surfaces {
		props = le.AppendUint64(le.AppendUint32(le.AppendUint32(props, s.Material), s.Sub), s.Tags)
		hits = le.AppendUint64(le.AppendUint64(hits, s.Layers), s.SubLayer)
	}
	out := make([]byte, 48)
	copy(out, []byte{'P', 'h', 'i', 'v', 'e', 0, 1, 0, 0xff, 0xfe, 0, 4})
	at := 48
	for i, p := range [4][]byte{tag, props, hits, nil} {
		le.PutUint32(out[12+4*i:], uint32(at))
		le.PutUint32(out[28+4*i:], uint32(len(p)))
		at += len(p)
	}
	return append(append(append(out, tag...), props...), hits...), nil
}

func split(q Quad) []Quad {
	d := func(a, b [3]float64) float64 {
		return math.Sqrt((a[0]-b[0])*(a[0]-b[0]) + (a[1]-b[1])*(a[1]-b[1]) + (a[2]-b[2])*(a[2]-b[2]))
	}
	count := func(l float64) int { return int(math.Max(1, math.Ceil(l/piece))) }
	n, m := count(math.Max(d(q.P[0], q.P[1]), d(q.P[3], q.P[2]))), count(math.Max(d(q.P[0], q.P[3]), d(q.P[1], q.P[2])))
	if n == 1 && m == 1 {
		return []Quad{q}
	}
	mix := func(a, b [3]float64, t float64) (o [3]float64) {
		for k := range o {
			o[k] = a[k] + float64((b[k]-a[k])*t)
		}
		return
	}
	at := func(i, j int) [3]float64 {
		u, v := float64(i)/float64(n), float64(j)/float64(m)
		return mix(mix(q.P[0], q.P[1], u), mix(q.P[3], q.P[2], u), v)
	}
	var out []Quad
	for j := 0; j < m; j++ {
		for i := 0; i < n; i++ {
			out = append(out, Quad{[4][3]float64{at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)}, q.Surface})
		}
	}
	return out
}

func sections(quads []Quad) ([]*section, error) { return cut(quads, true) }

// cut groups quads by the 50 m cell of their middle into meshes of at most 255 corners and 240 quads: in the shape's
// own space, or each about the middle of its box.
func cut(quads []Quad, own bool) ([]*section, error) {
	cells := map[[3]int64][]Quad{}
	var keys [][3]int64
	for _, w := range quads {
		for _, q := range split(w) {
			var c [3]int64
			for k := range c {
				c[k] = int64(math.Floor((q.P[0][k] + q.P[1][k] + q.P[2][k] + q.P[3][k]) / 4 / piece))
			}
			if cells[c] == nil {
				keys = append(keys, c)
			}
			cells[c] = append(cells[c], q)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		for k := range keys[i] {
			if keys[i][k] != keys[j][k] {
				return keys[i][k] < keys[j][k]
			}
		}
		return false
	})
	var out []*section
	for _, c := range keys {
		var points [][3]float64
		var prims [][4]uint8
		var props []int
		have := map[[3]int64]uint8{}
		done := func() error {
			s, err := build(points, prims, own)
			if err != nil {
				return err
			}
			s.props = props
			out = append(out, s)
			points, prims, props = nil, nil, nil
			clear(have)
			return nil
		}
		for _, q := range cells[c] {
			var ks [4][3]int64
			fresh := map[[3]int64]bool{}
			for i, p := range q.P {
				for k := range p {
					ks[i][k] = int64(math.Round(p[k] * 512))
				}
				if _, ok := have[ks[i]]; !ok {
					fresh[ks[i]] = true
				}
			}
			if len(points)+len(fresh) > mostVerts || len(prims) == mostPrims {
				if err := done(); err != nil {
					return nil, err
				}
			}
			var prim [4]uint8
			for i, p := range q.P {
				v, ok := have[ks[i]]
				if !ok {
					v = uint8(len(points))
					have[ks[i]] = v
					points = append(points, p)
				}
				prim[i] = v
			}
			prims, props = append(prims, prim), append(props, q.Surface)
		}
		if len(prims) > 0 {
			if err := done(); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func build(points [][3]float64, prims [][4]uint8, own bool) (*section, error) {
	s := &section{prims: prims}
	var mid [3]float64
	if !own {
		for k := range mid {
			lo, hi := math.MaxFloat64, -math.MaxFloat64
			for _, p := range points {
				lo, hi = math.Min(lo, p[k]), math.Max(hi, p[k])
			}
			mid[k] = (lo + hi) / 2
			s.centre[k] = float32(mid[k])
		}
	}
	q := make([][3]int64, len(points))
	origin := [3]int64{math.MaxInt64, math.MaxInt64, math.MaxInt64}
	for i, p := range points {
		for k := range p {
			q[i][k] = int64(math.Round((p[k] - mid[k]) * 512))
			origin[k] = min(origin[k], q[i][k])
		}
	}
	real := make([][3]float64, len(points))
	lo, hi := [3]float64{math.MaxFloat64, math.MaxFloat64, math.MaxFloat64}, [3]float64{-math.MaxFloat64, -math.MaxFloat64, -math.MaxFloat64}
	for i := range q {
		var v [3]uint16
		for k := range v {
			u := q[i][k] - origin[k]
			if u > math.MaxUint16 {
				return nil, fmt.Errorf("a mesh spans more than 128 m")
			}
			v[k] = uint16(u)
			real[i][k] = float64(u+origin[k]) / 512
			lo[k], hi[k] = math.Min(lo[k], real[i][k]), math.Max(hi[k], real[i][k])
		}
		s.verts = append(s.verts, v)
	}
	for k := range lo {
		s.origin[k] = int32(origin[k])
		// (the tree's offset is 16 bits of steps: far from the middle its steps are longer)
		step := math.Max((hi[k]-lo[k])/250, 1.0/512)
		if own {
			step = math.Max(step, math.Max(math.Abs(lo[k]), math.Abs(hi[k]))/30000)
		}
		s.scale[k] = float32(step)
		s.offset[k] = int16(int64(math.Floor(lo[k]/float64(s.scale[k]))) - 2)
		s.lo[k], s.hi[k] = float32(lo[k]), float32(hi[k])
	}
	s.tree(real)
	if len(s.bvh) > 255 {
		return nil, fmt.Errorf("a mesh's tree has more than 255 nodes")
	}
	return s, nil
}

type steps struct{ a, b [3]uint32 }

// tree is the 8-bit tree over the primitives: up to four a leaf, up to four children a node, split along the longest
// axis of their middles.
func (s *section) tree(real [][3]float64) {
	bound := func(ids []int) steps {
		o := steps{a: [3]uint32{255, 255, 255}}
		for _, p := range ids {
			for _, v := range s.prims[p] {
				for k := range o.a {
					x := real[v][k]/float64(s.scale[k]) - float64(s.offset[k])
					o.a[k] = min(o.a[k], uint32(math.Min(255, math.Max(0, math.Floor(x)-1))))
					o.b[k] = max(o.b[k], uint32(math.Min(255, math.Max(0, math.Ceil(x)+1))))
				}
			}
		}
		return o
	}
	centre := func(p, k int) float64 {
		t := 0.0
		for _, v := range s.prims[p] {
			t += real[v][k]
		}
		return t / 4
	}
	type lane struct {
		on  bool
		id  uint8
		box steps
	}
	pack := func(l [4]lane) (w [6]uint32) {
		for c, x := range l {
			b := steps{a: [3]uint32{255, 255, 255}}
			if x.on {
				b = x.box
			}
			for k := range b.a {
				w[2*k] |= b.a[k] << (8 * c)
				w[2*k+1] |= b.b[k] << (8 * c)
			}
		}
		return
	}
	var grow func(ids []int) uint8
	grow = func(ids []int) uint8 {
		i := len(s.bvh)
		s.bvh = append(s.bvh, node8{})
		var l [4]lane
		var data [4]uint8
		if len(ids) <= 4 { // (a leaf: its third index above its fourth)
			o := append([]int(nil), ids...)
			sort.Ints(o)
			for c, p := range o {
				l[c] = lane{true, uint8(p), bound([]int{p})}
			}
			if len(o) == 4 {
				l[2], l[3] = l[3], l[2]
			}
			for c := range l {
				data[c] = l[c].id
			}
			if len(ids) <= 2 {
				data[2], data[3] = 1, 0
			}
			s.bvh[i] = node8{pack(l), data}
			return uint8(i)
		}
		axis, wide := 0, math.Inf(-1)
		for k := 0; k < 3; k++ {
			lo, hi := math.MaxFloat64, -math.MaxFloat64
			for _, p := range ids {
				lo, hi = math.Min(lo, centre(p, k)), math.Max(hi, centre(p, k))
			}
			if hi-lo >= wide {
				axis, wide = k, hi-lo
			}
		}
		o := append([]int(nil), ids...)
		sort.SliceStable(o, func(a, b int) bool { return centre(o[a], axis) < centre(o[b], axis) })
		per, n := (len(o)+3)/4, 0
		for c := 0; c < len(o); c += per {
			g := o[c:min(len(o), c+per)]
			id := grow(g)
			l[n] = lane{true, id, bound(g)}
			n++
		}
		if n == 3 { // (a node: its third index not above its fourth)
			l[2], l[3] = lane{}, l[2]
		}
		for c := range l {
			data[c] = l[c].id
		}
		s.bvh[i] = node8{pack(l), data}
		return uint8(i)
	}
	ids := make([]int, len(s.prims))
	for i := range ids {
		ids[i] = i
	}
	grow(ids)
}

type item struct {
	id     uint32
	lo, hi [3]float32
}
type treeNode struct {
	lanes          []item
	leaf           bool
	depth          uint8
	parent, leaves uint32
}

// simdTree is the tree over boxes: its root is a node of nodes even over one leaf when wrap, as a mesh's is.
func simdTree(items []item, wrap bool) []*treeNode {
	nodes := []*treeNode{nil}
	var grow func(l []item, parent uint32) (uint32, uint8, uint32)
	grow = func(l []item, parent uint32) (uint32, uint8, uint32) {
		i := uint32(len(nodes))
		nodes = append(nodes, nil)
		if len(l) <= 4 && (parent != 0 || !wrap) {
			nodes[i] = &treeNode{append([]item(nil), l...), true, 1, parent, uint32(len(l))}
			return i, 1, uint32(len(l))
		}
		mid := func(x item, k int) float32 { return (x.lo[k] + x.hi[k]) / 2 }
		axis, wide := 0, float32(math.Inf(-1))
		for k := 0; k < 3; k++ {
			lo, hi := float32(math.MaxFloat32), float32(-math.MaxFloat32)
			for _, x := range l {
				lo, hi = min(lo, mid(x, k)), max(hi, mid(x, k))
			}
			if hi-lo >= wide {
				axis, wide = k, hi-lo
			}
		}
		o := append([]item(nil), l...)
		sort.SliceStable(o, func(a, b int) bool { return mid(o[a], axis) < mid(o[b], axis) })
		per := max(1, (len(o)+3)/4)
		t := &treeNode{parent: parent}
		for c := 0; c < len(o); c += per {
			g := o[c:min(len(o), c+per)]
			id, d, n := grow(g, i)
			b := item{id: id, lo: g[0].lo, hi: g[0].hi}
			for _, x := range g {
				for k := range b.lo {
					b.lo[k], b.hi[k] = min(b.lo[k], x.lo[k]), max(b.hi[k], x.hi[k])
				}
			}
			t.lanes, t.depth, t.leaves = append(t.lanes, b), max(t.depth, d), t.leaves+n
		}
		t.depth++
		nodes[i] = t
		return i, t.depth, t.leaves
	}
	grow(items, 0)
	return nodes
}

func block(sig string, leaf bool, parts ...[]byte) []byte {
	n := 8
	for _, p := range parts {
		n += len(p)
	}
	v := uint32(n)
	if leaf {
		v |= 0x40000000
	}
	out := append(binary.BigEndian.AppendUint32(make([]byte, 0, n), v), sig...)
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// The kinds of the item table: a class's index in the type section, and whether one object or an array of them.
const (
	object, array                         = 0x10 << 24, 0x20 << 24
	kNode, kByte, kMesh, kTag, kSec, kBox = 7, 19, 60, 63, 65, 69
	kPrim                                 = 71
)

// putNode writes a tree's node, 128 bytes; none is an empty one.
func putNode(d []byte, t *treeNode) {
	le := binary.LittleEndian
	for x := 0; x < 3; x++ {
		for c := 0; c < 4; c++ {
			lo, hi := [4]byte{0xee, 0xff, 0x7f, 0x7f}, [4]byte{0xee, 0xff, 0x7f, 0xff}
			if t != nil && c < len(t.lanes) {
				le.PutUint32(lo[:], math.Float32bits(t.lanes[c].lo[x]))
				le.PutUint32(hi[:], math.Float32bits(t.lanes[c].hi[x]))
			}
			copy(d[32*x+4*c:], lo[:])
			copy(d[32*x+16+4*c:], hi[:])
		}
	}
	if t == nil {
		return
	}
	for c := 0; c < 4; c++ {
		v := uint32(0)
		if c < len(t.lanes) {
			v = t.lanes[c].id
		} else if t.leaf {
			v = math.MaxUint32
		}
		le.PutUint32(d[96+4*c:], v)
	}
	if t.leaf {
		d[116] = 1
	}
	d[117] = t.depth
	le.PutUint32(d[120:], t.parent)
	le.PutUint32(d[124:], t.leaves)
}

// view writes where an array is, from the field itself, and its length.
func view(d []byte, field, to, count int) {
	if count > 0 {
		binary.LittleEndian.PutUint32(d[field:], uint32(int32(to-field)))
	}
	binary.LittleEndian.PutUint32(d[field+4:], uint32(count))
}

func putFloats(d []byte, at int, v ...float32) {
	for i, x := range v {
		binary.LittleEndian.PutUint32(d[at+4*i:], math.Float32bits(x))
	}
}

// put writes a section at s and its arrays where they are.
func (m *section) put(d []byte, s, bvh, prims, verts, inner int) {
	le := binary.LittleEndian
	view(d, s, bvh, len(m.bvh))
	view(d, s+8, prims, len(m.prims))
	view(d, s+16, verts, m.vertexBytes())
	view(d, s+24, inner, m.interiorBytes())
	for j := 0; j < 3; j++ {
		le.PutUint32(d[s+32+4*j:], uint32(m.origin[j]))
		putFloats(d, s+44+4*j, m.scale[j])
		le.PutUint16(d[s+56+2*j:], uint16(m.offset[j]))
	}
	for j, x := range m.bvh {
		for i, w := range x.boxes {
			le.PutUint32(d[bvh+28*j+4*i:], w)
		}
		copy(d[bvh+28*j+24:], x.data[:])
	}
	for j, p := range m.prims {
		copy(d[prims+4*j:], p[:])
	}
	for j, v := range m.verts {
		for i, c := range v {
			le.PutUint16(d[verts+6*j+2*i:], c)
		}
	}
}

func tagfile(secs []*section) ([]byte, error) {
	n := len(secs)
	keyBits := uint8(9)
	if n > 1 {
		keyBits += uint8(bits.Len32(uint32(n - 1)))
	}
	type tagAt struct {
		key uint32
		tag uint16
	}
	var tags []tagAt
	for s, x := range secs {
		for k, p := range x.props {
			if len(tags) == 0 || int(tags[len(tags)-1].tag) != p {
				tags = append(tags, tagAt{uint32(s)<<9 + uint32(k)<<1, uint16(p)})
			}
		}
	}
	tags = append(tags, tagAt{uint32(n)<<9 + 510, math.MaxUint16})
	if len(tags) > mostTags {
		return nil, fmt.Errorf("the surfaces change too often along the mesh: %d times", len(tags))
	}
	var boxes []item
	for k, s := range secs {
		boxes = append(boxes, item{uint32(k), s.lo, s.hi})
	}
	tree := simdTree(boxes, true)
	at := 0
	place := func(size, count int) int {
		a := at
		at = (at + size*count + 15) / 16 * 16
		return a
	}
	each := func(size int, count func(*section) int) []int {
		var o []int
		for _, s := range secs {
			o = append(o, place(size, count(s)))
		}
		return o
	}
	mesh, table, nodes, sec := place(160, 1), place(8, len(tags)), place(128, len(tree)), place(64, n)
	nBvh, nPrim := func(s *section) int { return len(s.bvh) }, func(s *section) int { return len(s.prims) }
	bvh, prims, verts, inner := each(28, nBvh), each(4, nPrim), each(1, (*section).vertexBytes), each(1, (*section).interiorBytes)
	d := make([]byte, at)
	le := binary.LittleEndian
	items := make([]byte, 12)
	note := func(kind uint32, off, count int) {
		items = le.AppendUint32(le.AppendUint32(le.AppendUint32(items, kind), uint32(off)), uint32(count))
	}
	note(kMesh|object, mesh, 1)
	note(kTag|array, table, len(tags))
	note(kNode|array, nodes, len(tree))
	note(kSec|array, sec, n)
	for i, l := range [4][]int{bvh, prims, verts, inner} {
		for k, s := range secs {
			note([4]uint32{kBox, kPrim, kByte, kByte}[i]|array, l[k], [4]int{len(s.bvh), len(s.prims), s.vertexBytes(), s.interiorBytes()}[i])
		}
	}
	copy(d[mesh+24:], []byte{7, 2, 0x00, 0x40, keyBits})
	le.PutUint32(d[mesh+56:], math.MaxUint32)
	putFloats(d, mesh+64, 512, 512, 512, 0, 1.0/512, 1.0/512, 1.0/512, 0)
	view(d, mesh+96, table, len(tags))
	le.PutUint64(d[mesh+104:], uint64(int64(nodes-mesh-104)))
	le.PutUint32(d[mesh+112:], uint32(len(tree)))
	le.PutUint32(d[mesh+120:], 1)
	d[mesh+132] = 1
	view(d, mesh+136, sec, n)
	for k, t := range tags {
		le.PutUint32(d[table+8*k:], t.key)
		le.PutUint16(d[table+8*k+4:], t.tag)
	}
	for k, t := range tree {
		putNode(d[nodes+128*k:], t)
	}
	for k, m := range secs {
		m.put(d, sec+64*k, bvh[k], prims[k], verts[k], inner[k])
	}
	return block("TAG0", false, block("SDKV", true, []byte("20250200")), block("DATA", true, d), typeSection,
		block("INDX", false, block("ITEM", true, items))), nil
}
