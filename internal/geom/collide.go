package geom

import (
	"errors"
	"math"
	"sort"
)

// Solid is a box: centre, turn (degrees about x, y, z; Rz*Ry*Rx, as the game's placements), size.
type Solid struct {
	Center, Rotation, Size V3
}

type m3 [3]V3

func rot(d V3) m3 {
	r := mul(d, math.Pi/180)
	sx, cx, sy, cy, sz, cz := math.Sin(r[0]), math.Cos(r[0]), math.Sin(r[1]), math.Cos(r[1]), math.Sin(r[2]), math.Cos(r[2])
	return m3{
		{cz * cy, cz*sy*sx - sz*cx, cz*sy*cx + sz*sx},
		{sz * cy, sz*sy*sx + cz*cx, sz*sy*cx - cz*sx},
		{-sy, cy * sx, cy * cx},
	}
}
func (a m3) apply(v V3) V3 {
	var o V3
	for i := 0; i < 3; i++ {
		o[i] = a[i][0]*v[0] + a[i][1]*v[1] + a[i][2]*v[2]
	}
	return o
}
func (a m3) times(b m3) m3 {
	var o m3
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			o[i][j] = a[i][0]*b[0][j] + a[i][1]*b[1][j] + a[i][2]*b[2][j]
		}
	}
	return o
}
func (a m3) angles() V3 {
	sy := math.Max(-1, math.Min(1, -a[2][0]))
	y := math.Asin(sy)
	var x, z float64
	if math.Abs(sy) < 0.999999 {
		x, z = math.Atan2(a[2][1], a[2][2]), math.Atan2(a[1][0], a[0][0])
	} else {
		x, z = math.Atan2(-a[1][2], a[1][1]), 0
	}
	return mul(V3{x, y, z}, 180/math.Pi)
}

// Rotate turns a point by degrees about x, y, z as the game does.
func Rotate(deg, v V3) V3 { return rot(deg).apply(v) }

// Place puts a solid of an object's space into the world.
func Place(s Solid, pos, deg V3) Solid {
	r := rot(deg)
	return Solid{Center: add(pos, r.apply(s.Center)), Rotation: r.times(rot(s.Rotation)).angles(), Size: s.Size}
}

// ShapeSolids are the boxes that stand for a built-in solid, in its own space.
func ShapeSolids(kind string, s V3) []Solid {
	h := s[1]
	switch kind {
	case "stairs":
		// (one ramp the player walks up smoothly, its line through the steps' edges)
		return ShapeSolids("wedge", s)
	case "wedge":
		l := math.Hypot(h, s[2])
		a := math.Atan2(h, s[2])
		t := math.Min(0.5, math.Max(0.1, math.Min(h, s[2])/2))
		// (a slab under the slope, its top on it, and a wall at the high end)
		n := V3{0, math.Cos(a), math.Sin(a)}
		out := []Solid{{Center: add(V3{0, h / 2, 0}, mul(n, -t/2)), Rotation: V3{a * 180 / math.Pi, 0, 0}, Size: V3{s[0], t, l}}}
		if h > 2*t {
			out = append(out, Solid{Center: V3{0, (h - t) / 2, -s[2]/2 + t/2}, Size: V3{s[0], h - t, t}})
		}
		return out
	case "cylinder":
		var out []Solid
		if math.Abs(s[0]-s[2]) < 0.01*s[0] {
			const n = 4
			w := s[0] * math.Cos(math.Pi/(2*n))
			d := s[0] * math.Sin(math.Pi/(2*n))
			for i := 0; i < n; i++ {
				out = append(out, Solid{Center: V3{0, h / 2, 0}, Rotation: V3{0, 180 * float64(i) / n, 0}, Size: V3{w, h, d}})
			}
			return out
		}
		return []Solid{{Center: V3{0, h / 2, 0}, Size: V3{s[0] * 0.86, h, s[2] * 0.86}}}
	case "cone", "sphere":
		const n = 5
		var out []Solid
		for i := 0; i < n; i++ {
			f := (float64(i) + 0.5) / n
			r := 1 - f
			if kind == "sphere" {
				r = math.Sqrt(math.Max(0, 1-(2*f-1)*(2*f-1)))
			}
			k := r * 0.8
			out = append(out, Solid{Center: V3{0, h * f, 0}, Size: V3{s[0] * k, h / n, s[2] * k}})
		}
		return out
	}
	return []Solid{{Center: V3{0, h / 2, 0}, Size: s}}
}

// Fit covers a mesh's surface with at most max axis-aligned boxes: its triangles marked in a grid, the marked cells
// merged greedily. Hollow inside, so a room stays a room.
func Fit(m *Mesh, cell float64, max int) ([]Solid, float64, error) {
	lo, hi := m.Box()
	size := sub(hi, lo)
	if len(m.V) == 0 {
		return nil, 0, errors.New("the mesh is empty")
	}
	if cell <= 0 {
		cell = math.Max(0.25, math.Max(size[0], math.Max(size[1], size[2]))/24)
	}
	for try := 0; try < 12; try++ {
		var n [3]int
		total := 1
		for k := range n {
			n[k] = int(math.Ceil(size[k]/cell-1e-6)) + 1
			total *= n[k]
		}
		if total > 4_000_000 {
			cell *= 1.5
			continue
		}
		grid := make([]bool, total)
		at := func(x, y, z int) int { return x + n[0]*(y+n[1]*z) }
		idx := func(p V3) (int, int, int) {
			var q [3]int
			for k := range q {
				q[k] = int(math.Min(float64(n[k]-1), math.Max(0, math.Floor((p[k]-lo[k])/cell))))
			}
			return q[0], q[1], q[2]
		}
		for i := 0; i+2 < len(m.I); i += 3 {
			a, b, c := m.V[m.I[i]].P, m.V[m.I[i+1]].P, m.V[m.I[i+2]].P
			e := math.Max(length(sub(b, a)), math.Max(length(sub(c, a)), length(sub(c, b))))
			k := int(math.Ceil(e/(cell*0.5))) + 1
			if k > 400 {
				k = 400
			}
			for u := 0; u <= k; u++ {
				for v := 0; u+v <= k; v++ {
					p := add(a, add(mul(sub(b, a), float64(u)/float64(k)), mul(sub(c, a), float64(v)/float64(k))))
					x, y, z := idx(p)
					grid[at(x, y, z)] = true
				}
			}
		}
		var out []Solid
		for z := 0; z < n[2]; z++ {
			for y := 0; y < n[1]; y++ {
				for x := 0; x < n[0]; x++ {
					if !grid[at(x, y, z)] {
						continue
					}
					ex, ez, ey := x, z, y
					for ex+1 < n[0] && grid[at(ex+1, y, z)] {
						ex++
					}
					full := func(y, z int) bool {
						for i := x; i <= ex; i++ {
							if !grid[at(i, y, z)] {
								return false
							}
						}
						return true
					}
					for ez+1 < n[2] && full(y, ez+1) {
						ez++
					}
				up:
					for ey+1 < n[1] {
						for k := z; k <= ez; k++ {
							if !full(ey+1, k) {
								break up
							}
						}
						ey++
					}
					for k := z; k <= ez; k++ {
						for j := y; j <= ey; j++ {
							for i := x; i <= ex; i++ {
								grid[at(i, j, k)] = false
							}
						}
					}
					var a, b V3
					for k, r := range [3][2]int{{x, ex}, {y, ey}, {z, ez}} {
						a[k] = lo[k] + float64(r[0])*cell
						b[k] = math.Min(hi[k], lo[k]+float64(r[1]+1)*cell)
						if b[k]-a[k] < 0.05 {
							a[k] = b[k] - 0.05
						}
					}
					out = append(out, Solid{Center: mul(add(a, b), 0.5), Size: sub(b, a)})
				}
			}
		}
		if len(out) <= max {
			sort.Slice(out, func(i, j int) bool {
				v := func(s Solid) float64 { return s.Size[0] * s.Size[1] * s.Size[2] }
				return v(out[i]) > v(out[j])
			})
			return out, cell, nil
		}
		cell *= 1.35
	}
	return nil, cell, errors.New("the mesh needs more boxes than allowed: raise maxBoxes or simplify it")
}

// Angles are the degrees about x, y, z that turn the axes to these (each the way x, y or z goes).
func Angles(x, y, z V3) V3 {
	return m3{{x[0], y[0], z[0]}, {x[1], y[1], z[1]}, {x[2], y[2], z[2]}}.angles()
}
