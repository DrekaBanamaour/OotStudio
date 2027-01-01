package geom

import "math"

// Simple is the mesh with few enough triangles to stand on: most at the most, or near it. Corners closer together than a
// few centimetres become one, then ever farther ones, half a metre at the most. One with few stays as it is.
func (m *Mesh) Simple(most int) *Mesh {
	if len(m.I)/3 <= most {
		return m
	}
	var o *Mesh
	for cell := 0.04; cell < 0.55; cell *= 1.35 {
		if o = m.weld(cell); len(o.I)/3 <= most {
			break
		}
	}
	return o
}

// weld makes one corner, their mean, of those in each cell, and drops what has no face left.
func (m *Mesh) weld(cell float64) *Mesh {
	o := &Mesh{}
	at, n := map[[3]int32]uint32{}, []float64{}
	to := make([]uint32, len(m.V))
	for i, v := range m.V {
		var k [3]int32
		for a := range k {
			k[a] = int32(math.Floor(v.P[a] / cell))
		}
		j, ok := at[k]
		if !ok {
			j = uint32(len(o.V))
			at[k] = j
			o.V, n = append(o.V, Vertex{N: v.N}), append(n, 0)
		}
		o.V[j].P = add(o.V[j].P, v.P)
		n[j]++
		to[i] = j
	}
	for j := range o.V {
		o.V[j].P = mul(o.V[j].P, 1/n[j])
	}
	seen := map[[3]uint32]bool{}
	for i := 0; i+2 < len(m.I); i += 3 {
		a, b, c := to[m.I[i]], to[m.I[i+1]], to[m.I[i+2]]
		if a == b || b == c || a == c {
			continue
		}
		for a > b || a > c { // (the least first, the same way round)
			a, b, c = b, c, a
		}
		if k := [3]uint32{a, b, c}; !seen[k] {
			seen[k] = true
			o.I = append(o.I, a, b, c)
		}
	}
	return o
}
