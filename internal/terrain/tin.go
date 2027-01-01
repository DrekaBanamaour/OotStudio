package terrain

import (
	"container/heap"
	"math"
)

// tin fits triangles to the ground: from two, it adds the point furthest off again and again, keeping the triangles
// well shaped (Delaunay), until no grid point is further off than asked. Triangles share their edges, so there are no
// cracks. (The method is Garland and Heckbert's greedy insertion.)
type tin struct {
	f     *Field
	x, y  []int // points, in grid lines
	t, h  []int // corners, and the half edge across each side (-1 none)
	cand  [][2]int
	ver   []int
	q     tinQueue
	dirty []int
}
type tinItem struct {
	err  float64
	t, v int
}
type tinQueue []tinItem

func (q tinQueue) Len() int           { return len(q) }
func (q tinQueue) Less(i, j int) bool { return q[i].err > q[j].err }
func (q tinQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *tinQueue) Push(v any)        { *q = append(*q, v.(tinItem)) }
func (q *tinQueue) Pop() any          { o := *q; v := o[len(o)-1]; *q = o[:len(o)-1]; return v }

// widest is the most cells a triangle spans: a solid belongs to one chunk, so it stays near it.
const widest = 20

func (f *Field) tin(near float64) *tin {
	d := &tin{f: f}
	a, b, c, e := d.point(0, 0), d.point(f.W, 0), d.point(0, f.D), d.point(f.W, f.D)
	t0 := d.add(e, a, c, -1, -1, -1, -1)
	d.add(a, e, b, t0, -1, -1, -1)
	d.flush()
	for d.q.Len() > 0 {
		i := heap.Pop(&d.q).(tinItem)
		if i.v != d.ver[i.t] {
			continue
		}
		if i.err <= near {
			break
		}
		d.split(i.t)
		d.flush()
	}
	return d
}

func (d *tin) point(x, y int) int { d.x, d.y = append(d.x, x), append(d.y, y); return len(d.x) - 1 }

func (d *tin) add(a, b, c, ab, bc, ca, e int) int {
	if e < 0 {
		e = len(d.t)
		d.t, d.h = append(d.t, 0, 0, 0), append(d.h, 0, 0, 0)
		d.cand, d.ver = append(d.cand, [2]int{}), append(d.ver, 0)
	}
	d.t[e], d.t[e+1], d.t[e+2] = a, b, c
	d.h[e], d.h[e+1], d.h[e+2] = ab, bc, ca
	for i, o := range [3]int{ab, bc, ca} {
		if o >= 0 {
			d.h[o] = e + i
		}
	}
	d.ver[e/3]++
	d.dirty = append(d.dirty, e/3)
	return e
}

func (d *tin) flush() {
	done := map[int]bool{}
	for _, t := range d.dirty {
		if done[t] {
			continue
		}
		done[t] = true
		if err := d.worst(t); err > 0 {
			heap.Push(&d.q, tinItem{err, t, d.ver[t]})
		}
	}
	d.dirty = d.dirty[:0]
}

func side(ax, ay, bx, by, cx, cy int) int { return (bx-cx)*(ay-cy) - (by-cy)*(ax-cx) }

// worst finds the grid point furthest from a triangle, and how far.
func (d *tin) worst(t int) float64 {
	a, b, c := d.t[t*3], d.t[t*3+1], d.t[t*3+2]
	ax, ay, bx, by, cx, cy := d.x[a], d.y[a], d.x[b], d.y[b], d.x[c], d.y[c]
	area := side(ax, ay, bx, by, cx, cy)
	if area == 0 {
		return 0
	}
	x0, x1, y0, y1 := min(ax, bx, cx), max(ax, bx, cx), min(ay, by, cy), max(ay, by, cy)
	za, zb, zc := d.f.at(ax, ay), d.f.at(bx, by), d.f.at(cx, cy)
	wide := x1-x0 > widest || y1-y0 > widest
	best, mx, my := 0.0, float64(ax+bx+cx)/3, float64(ay+by+cy)/3
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			u, v, w := side(bx, by, cx, cy, x, y), side(cx, cy, ax, ay, x, y), side(ax, ay, bx, by, x, y)
			if area < 0 {
				u, v, w = -u, -v, -w
			}
			if u < 0 || v < 0 || w < 0 || x == ax && y == ay || x == bx && y == by || x == cx && y == cy {
				continue
			}
			n := math.Abs(float64(area))
			e := math.Abs((za*float64(u)+zb*float64(v)+zc*float64(w))/n - d.f.at(x, y))
			if wide { // (cut near its middle whatever the ground does)
				e = 1e6 - math.Hypot(float64(x)-mx, float64(y)-my)
			}
			// (a cell's middle, where it folds, counts too, for the point of its corner it starts at)
			if !wide {
				for _, q := range [4][2]int{{0, 0}, {-1, 0}, {0, -1}, {-1, -1}} {
					i, j := x+q[0], y+q[1]
					if i < 0 || j < 0 || i >= d.f.W || j >= d.f.D {
						continue
					}
					u, v, w := side(2*bx, 2*by, 2*cx, 2*cy, 2*i+1, 2*j+1), side(2*cx, 2*cy, 2*ax, 2*ay, 2*i+1, 2*j+1), side(2*ax, 2*ay, 2*bx, 2*by, 2*i+1, 2*j+1)
					if area < 0 {
						u, v, w = -u, -v, -w
					}
					if u < 0 || v < 0 || w < 0 {
						continue
					}
					h := math.Max(d.f.at(i, j)+d.f.at(i+1, j+1), d.f.at(i+1, j)+d.f.at(i, j+1)) / 2
					e = math.Max(e, math.Abs((za*float64(u)+zb*float64(v)+zc*float64(w))/n/4-h))
				}
			}
			if e > best {
				best, d.cand[t] = e, [2]int{x, y}
			}
		}
	}
	return best
}

func (d *tin) split(t int) {
	e := t * 3
	a, b, c := d.t[e], d.t[e+1], d.t[e+2]
	px, py := d.cand[t][0], d.cand[t][1]
	p := d.point(px, py)
	on := func(a, b int) bool { return side(d.x[a], d.y[a], d.x[b], d.y[b], px, py) == 0 }
	switch {
	case on(a, b):
		d.onEdge(p, e)
	case on(b, c):
		d.onEdge(p, e+1)
	case on(c, a):
		d.onEdge(p, e+2)
	default:
		h0, h1, h2 := d.h[e], d.h[e+1], d.h[e+2]
		t0 := d.add(a, b, p, h0, -1, -1, e)
		t1 := d.add(b, c, p, h1, -1, t0+1, -1)
		t2 := d.add(c, a, p, h2, t0+2, t1+1, -1)
		d.legal(t0)
		d.legal(t1)
		d.legal(t2)
	}
}

func (d *tin) onEdge(p, a int) {
	a0 := a - a%3
	al, ar := a0+(a+1)%3, a0+(a+2)%3
	p0, pr, pl := d.t[ar], d.t[a], d.t[al]
	hal, har, b := d.h[al], d.h[ar], d.h[a]
	if b < 0 {
		t0 := d.add(p, p0, pr, -1, har, -1, a0)
		t1 := d.add(p0, p, pl, t0, -1, hal, -1)
		d.legal(t0 + 1)
		d.legal(t1 + 2)
		return
	}
	b0 := b - b%3
	bl, br := b0+(b+2)%3, b0+(b+1)%3
	p1, hbl, hbr := d.t[bl], d.h[bl], d.h[br]
	t0 := d.add(p0, pr, p, har, -1, -1, a0)
	t1 := d.add(pr, p1, p, hbr, -1, t0+1, b0)
	t2 := d.add(p1, pl, p, hbl, -1, t1+1, -1)
	t3 := d.add(pl, p0, p, hal, t0+2, t2+1, -1)
	d.legal(t0)
	d.legal(t1)
	d.legal(t2)
	d.legal(t3)
}

// legal turns the edge between two triangles when the other way makes better ones.
func (d *tin) legal(a int) {
	b := d.h[a]
	if b < 0 {
		return
	}
	a0, b0 := a-a%3, b-b%3
	al, ar, bl, br := a0+(a+1)%3, a0+(a+2)%3, b0+(b+2)%3, b0+(b+1)%3
	p0, pr, pl, p1 := d.t[ar], d.t[a], d.t[al], d.t[bl]
	if !d.inside(p0, pr, pl, p1) {
		return
	}
	hal, har, hbl, hbr := d.h[al], d.h[ar], d.h[bl], d.h[br]
	t0 := d.add(p0, p1, pl, -1, hbl, hal, a0)
	t1 := d.add(p1, p0, pr, t0, har, hbr, b0)
	d.legal(t0 + 1)
	d.legal(t1 + 2)
}

func (d *tin) inside(a, b, c, p int) bool {
	dx, dy, ex, ey, fx, fy := d.x[a]-d.x[p], d.y[a]-d.y[p], d.x[b]-d.x[p], d.y[b]-d.y[p], d.x[c]-d.x[p], d.y[c]-d.y[p]
	ap, bp, cp := dx*dx+dy*dy, ex*ex+ey*ey, fx*fx+fy*fy
	v := dx*(ey*cp-bp*fy) - dy*(ex*cp-bp*fx) + ap*(ex*fy-ey*fx)
	if side(d.x[a], d.y[a], d.x[b], d.y[b], d.x[c], d.y[c]) < 0 {
		v = -v
	}
	return v < 0
}
