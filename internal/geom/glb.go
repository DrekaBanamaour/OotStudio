package geom

import (
	"encoding/binary"
	"encoding/json"
	"math"
)

// Moved is the mesh scaled, then turned (degrees about x, y, z), then moved.
func (m *Mesh) Moved(pos, deg, size V3) *Mesh {
	o := m.Scaled(size)
	r := rot(deg)
	o.V = append([]Vertex(nil), o.V...)
	for i := range o.V {
		v := &o.V[i]
		v.P, v.N = add(r.apply(v.P), pos), r.apply(v.N)
		t := r.apply(V3{v.T[0], v.T[1], v.T[2]})
		v.T[0], v.T[1], v.T[2] = t[0], t[1], t[2]
	}
	return o
}

// GLB writes the mesh as a glTF binary of one primitive.
func (m *Mesh) GLB() []byte {
	var bin []byte
	f := func(v float64) { bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(float32(v))) }
	for _, v := range m.V {
		f(v.P[0])
		f(v.P[1])
		f(v.P[2])
	}
	for _, v := range m.V {
		f(v.N[0])
		f(v.N[1])
		f(v.N[2])
	}
	for _, v := range m.V {
		f(v.UV[0])
		f(v.UV[1])
	}
	for _, i := range m.I {
		bin = binary.LittleEndian.AppendUint32(bin, i)
	}
	n := len(m.V)
	lo, hi := m.Box()
	type o = map[string]any
	r32 := func(v V3) []float32 { return []float32{float32(v[0]), float32(v[1]), float32(v[2])} }
	doc, _ := json.Marshal(o{"asset": o{"version": "2.0", "generator": "OOT Studio"}, "scene": 0, "scenes": []any{o{"nodes": []int{0}}}, "nodes": []any{o{"mesh": 0}},
		"materials": []any{o{"name": "studio"}},
		"meshes":    []any{o{"primitives": []any{o{"attributes": o{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3, "material": 0}}}},
		"buffers":   []any{o{"byteLength": len(bin)}},
		"bufferViews": []any{o{"buffer": 0, "byteOffset": 0, "byteLength": 12 * n, "target": 34962}, o{"buffer": 0, "byteOffset": 12 * n, "byteLength": 12 * n, "target": 34962},
			o{"buffer": 0, "byteOffset": 24 * n, "byteLength": 8 * n, "target": 34962}, o{"buffer": 0, "byteOffset": 32 * n, "byteLength": 4 * len(m.I), "target": 34963}},
		"accessors": []any{o{"bufferView": 0, "componentType": 5126, "count": n, "type": "VEC3", "min": r32(lo), "max": r32(hi)}, o{"bufferView": 1, "componentType": 5126, "count": n, "type": "VEC3"},
			o{"bufferView": 2, "componentType": 5126, "count": n, "type": "VEC2"}, o{"bufferView": 3, "componentType": 5125, "count": len(m.I), "type": "SCALAR"}}})
	for len(doc)%4 != 0 {
		doc = append(doc, ' ')
	}
	out := append([]byte("glTF"), 2, 0, 0, 0)
	out = binary.LittleEndian.AppendUint32(out, uint32(12+8+len(doc)+8+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(doc)))
	out = append(append(out, "JSON"...), doc...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = append(append(out, "BIN\x00"...), bin...)
	return out
}
