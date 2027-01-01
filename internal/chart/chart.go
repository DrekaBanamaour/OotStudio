// Package chart draws the map picture of an area from the area itself: its ground, water, buildings and trees seen from
// above, inked and tinted by hand-drawn rules of the studio's own. It knows no engine and holds no picture of a game's.
package chart

import (
	"image"
	"math"
)

// P is a point of the ground: x and z, metres.
type P [2]float64

// Ground is a piece of land, by its heights.
type Ground struct {
	Low, High P // its corners
	Height    func(x, z float64) (float64, bool)
	Path      func(x, z float64) float64 // how much of a trodden path is there, 0 to 1; none when nil
}

// Water is a level sheet of it.
type Water struct {
	Middle P
	Size   P       // metres along its own x and z
	Yaw    float64 // degrees
	Level  float64
}

// Solid is a building, a wall, a rock: triangles of the world, seen from above.
type Solid struct {
	Triangles [][3][3]float64
	Rock      bool // drawn as the land's own cliffs are
}

// Tree is a crown over the ground.
type Tree struct {
	At     P
	Radius float64
}

// Area is what there is to draw.
type Area struct {
	Grounds []Ground
	Waters  []Water
	Solids  []Solid
	Trees   []Tree
	Seeds   []P  // where Link is set down: the map shows what he can walk to from there
	All     bool // all the ground, whether he can walk there or not
}

// View is the part of the world a picture shows: its middle and the metres it is high.
type View struct {
	X, Z, Depth float64
	W, H        int // pixels
}

// Ink is the colours a map is drawn in, 0 to 1.
type Ink struct{ Land, Warm, Path, Cliff, Water, Tree, House, Line [3]float64 }

// Parchment is the colours of an area's map unless it names others.
var Parchment = Ink{Land: hex(0xdcc254), Warm: hex(0xdba862), Path: hex(0xf1e6ac), Cliff: hex(0xb18a34), Water: hex(0x4f9096), Tree: hex(0x76841c), House: hex(0xdaa873), Line: hex(0x6e3412)}

func hex(v int) [3]float64 {
	return [3]float64{float64(v>>16) / 255, float64(v>>8&255) / 255, float64(v&255) / 255}
}

// steep is the rise of a metre Link does not walk up: the game slides him down from about 45 degrees.
const steep = 1.0

// grid is a raster of the world.
type grid struct {
	w, h int
	x, z float64 // the first cell's middle
	m    float64 // metres a cell
}

func (g grid) at(i, j int) P { return P{g.x + float64(i)*g.m, g.z + float64(j)*g.m} }
func (g grid) cell(p P) (int, int) {
	return int(math.Round((p[0] - g.x) / g.m)), int(math.Round((p[1] - g.z) / g.m))
}
func (g grid) in(i, j int) bool { return i >= 0 && j >= 0 && i < g.w && j < g.h }

// top is the ground's height at a point, or none.
func (a *Area) top(p P) (float64, bool) {
	best, ok := math.Inf(-1), false
	for _, g := range a.Grounds {
		if p[0] < g.Low[0] || p[1] < g.Low[1] || p[0] > g.High[0] || p[1] > g.High[1] {
			continue
		}
		if h, in := g.Height(p[0], p[1]); in && h > best {
			best, ok = h, true
		}
	}
	return best, ok
}

func (w Water) has(p P) bool {
	s, c := math.Sincos(w.Yaw * math.Pi / 180)
	x, z := p[0]-w.Middle[0], p[1]-w.Middle[1]
	return math.Abs(c*x-s*z) <= w.Size[0]/2 && math.Abs(s*x+c*z) <= w.Size[1]/2
}

func (a *Area) box() (lo, hi P) {
	lo, hi = P{math.Inf(1), math.Inf(1)}, P{math.Inf(-1), math.Inf(-1)}
	put := func(p P) {
		for k := range p {
			lo[k], hi[k] = math.Min(lo[k], p[k]), math.Max(hi[k], p[k])
		}
	}
	for _, g := range a.Grounds {
		put(g.Low)
		put(g.High)
	}
	if len(a.Grounds) == 0 {
		for _, s := range a.Solids {
			for _, t := range s.Triangles {
				for _, v := range t {
					put(P{v[0], v[2]})
				}
			}
		}
	}
	return
}

// land is a raster of what is on the map, and how high it is. Link's own ways over the ground decide it: from where he
// is set down, over ground he can climb, through water and onto low solids. Ground closed in by it is on the map too.
type land struct {
	grid
	on     []bool
	height []float32 // the highest thing there
	bare   []float32 // the ground alone
	earth  []bool    // there is ground
	ok     bool      // there is any
}

func (a *Area) land() land {
	lo, hi := a.box()
	if !(hi[0] > lo[0]) || !(hi[1] > lo[1]) {
		return land{}
	}
	m := math.Max(0.5, math.Max(hi[0]-lo[0], hi[1]-lo[1])/700)
	pad := 4.0
	g := grid{int((hi[0]-lo[0]+2*pad)/m) + 1, int((hi[1]-lo[1]+2*pad)/m) + 1, lo[0] - pad, lo[1] - pad, m}
	l := land{grid: g, on: make([]bool, g.w*g.h), height: make([]float32, g.w*g.h)}
	floor, there := l.height, make([]bool, g.w*g.h)
	for j := 0; j < g.h; j++ {
		for i := 0; i < g.w; i++ {
			if h, ok := a.top(g.at(i, j)); ok {
				floor[j*g.w+i], there[j*g.w+i] = float32(h), true
			}
		}
	}
	bare := append([]bool(nil), there...)
	l.bare, l.earth = append([]float32(nil), floor...), bare
	for _, s := range a.Solids {
		for _, t := range s.Triangles {
			g.triangle(t, func(k int, y float64) {
				if !there[k] || float64(floor[k]) < y {
					floor[k], there[k] = float32(y), true
				}
			})
		}
	}
	sheer := make([]bool, len(there)) // (ground as steep as that sends him down, whichever way he crosses it)
	for j := 1; j < g.h-1; j++ {
		for i := 1; i < g.w-1; i++ {
			k := j*g.w + i
			side := func(n int) float64 {
				if !there[n] {
					n = k
				}
				return float64(floor[n])
			}
			sheer[k] = there[k] && math.Hypot(side(k+1)-side(k-1), side(k+g.w)-side(k-g.w))/2/g.m > steep
		}
	}
	walk := func(k, n int, far float64) bool {
		if !there[n] {
			return false
		}
		d := float64(floor[n] - floor[k])
		if d < 0 { // (he jumps down, and a map shows where he lands)
			return -d < 12
		}
		return d <= math.Max(steep*far*g.m, 0.6) && !sheer[k] && !sheer[n]
	}
	queue := []int{}
	seed := func(p P) {
		i, j := g.cell(p)
		for r := 0; r < 6; r++ { // (a door stands in a wall: the nearest ground to it)
			for v := j - r; v <= j+r; v++ {
				for u := i - r; u <= i+r; u++ {
					if g.in(u, v) && there[v*g.w+u] {
						if k := v*g.w + u; !l.on[k] {
							l.on[k] = true
							queue = append(queue, k)
						}
						return
					}
				}
			}
		}
	}
	if !a.All {
		for _, p := range a.Seeds {
			seed(p)
		}
	}
	if len(queue) == 0 {
		for k := range l.on {
			l.on[k] = there[k]
			l.ok = l.ok || there[k]
		}
		return l
	}
	l.ok = true
	for len(queue) > 0 {
		k := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		i, j := k%g.w, k/g.w
		for _, d := range [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}} {
			u, v := i+d[0], j+d[1]
			if n := v*g.w + u; g.in(u, v) && !l.on[n] && walk(k, n, math.Hypot(float64(d[0]), float64(d[1]))) {
				l.on[n] = true
				queue = append(queue, n)
			}
		}
	}
	// (what he walks round is on the map: rocks, walls, houses, a hill, a town behind its walls)
	out := make([]bool, len(l.on))
	for k := range l.on {
		if l.on[k] || out[k] {
			continue
		}
		part, edge, any := []int{k}, false, false
		out[k] = true
		for n := 0; n < len(part); n++ {
			i, j := part[n]%g.w, part[n]/g.w
			any = any || bare[part[n]]
			for _, d := range [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				u, v := i+d[0], j+d[1]
				if !g.in(u, v) {
					edge = true
				} else if q := v*g.w + u; !l.on[q] && !out[q] {
					out[q] = true
					part = append(part, q)
				}
			}
		}
		if !edge && any && float64(len(part)) < math.Max(900/g.m/g.m, 0.12*float64(len(l.on))) {
			for _, q := range part {
				l.on[q], out[q] = true, false
			}
		}
	}
	return l
}

// triangle calls f for each cell a triangle covers, with its height there.
func (g grid) triangle(t [3][3]float64, f func(k int, y float64)) {
	ax, az := (t[0][0]-g.x)/g.m, (t[0][2]-g.z)/g.m
	bx, bz := (t[1][0]-g.x)/g.m, (t[1][2]-g.z)/g.m
	cx, cz := (t[2][0]-g.x)/g.m, (t[2][2]-g.z)/g.m
	area := (bx-ax)*(cz-az) - (cx-ax)*(bz-az)
	if math.Abs(area) < 1e-9 {
		return
	}
	x0, x1 := max(int(math.Ceil(min(ax, bx, cx))), 0), min(int(math.Floor(max(ax, bx, cx))), g.w-1)
	z0, z1 := max(int(math.Ceil(min(az, bz, cz))), 0), min(int(math.Floor(max(az, bz, cz))), g.h-1)
	for j := z0; j <= z1; j++ {
		for i := x0; i <= x1; i++ {
			px, pz := float64(i), float64(j)
			b := ((px-ax)*(cz-az) - (cx-ax)*(pz-az)) / area
			c := ((bx-ax)*(pz-az) - (px-ax)*(bz-az)) / area
			if b >= -1e-9 && c >= -1e-9 && b+c <= 1+1e-9 {
				f(j*g.w+i, t[0][1]+(t[1][1]-t[0][1])*b+(t[2][1]-t[0][1])*c)
			}
		}
	}
}

// wider adds the cells beside a raster's, so that a thin line of them is not lost when it is rounded off.
func (g grid) wider(on []bool) []bool {
	o := append([]bool(nil), on...)
	for k, v := range on {
		if i, j := k%g.w, k/g.w; v && i > 0 && j > 0 && i < g.w-1 && j < g.h-1 {
			o[k-1], o[k+1], o[k-g.w], o[k+g.w] = true, true, true, true
		}
	}
	return o
}

// Extent is the part of the world the area's map should show: all of what is on it, and a margin (a share of its size).
func (a *Area) Extent(aspect, margin float64) (x, z, depth float64, ok bool) {
	l := a.land()
	if !l.ok {
		return 0, 0, 0, false
	}
	lo, hi := P{math.Inf(1), math.Inf(1)}, P{math.Inf(-1), math.Inf(-1)}
	for k, on := range l.on {
		if on {
			p := l.at(k%l.w, k/l.w)
			for i := range p {
				lo[i], hi[i] = math.Min(lo[i], p[i]), math.Max(hi[i], p[i])
			}
		}
	}
	depth = math.Max(hi[1]-lo[1], (hi[0]-lo[0])/aspect) * (1 + 2*margin)
	return (lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, math.Max(depth, 10), true
}

// Draw makes the picture, clear outside the area, its colour not multiplied by its alpha.
func (a *Area) Draw(v View, ink Ink) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, v.W, v.H))
	l := a.land()
	if !l.ok {
		return img
	}
	n := v.W * v.H
	px := v.Depth / float64(v.H) // metres a pixel
	g := grid{v.W, v.H, v.X - float64(v.W-1)/2*px, v.Z - float64(v.H-1)/2*px, px}
	u := float64(v.H) / 720 // the pen's width goes with the picture's size

	// the pen shakes a little: what is where is read a hair beside its place
	read := func(f func(p P) float64, shake float64) []float32 {
		o := make([]float32, n)
		rows(v.H, func(j int) {
			for i := 0; i < v.W; i++ {
				p := g.at(i, j)
				s, t := float64(i)/u, float64(j)/u
				p[0] += shake * u * px * (noise(s/9, t/9, 1) + 0.6*noise(s/3.5, t/3.5, 2) - 0.8)
				p[1] += shake * u * px * (noise(s/9, t/9, 3) + 0.6*noise(s/3.5, t/3.5, 4) - 0.8)
				o[j*v.W+i] = float32(f(p))
			}
		})
		return o
	}
	mask := func(on []bool) []float32 { // (a raster's cells, rounded off)
		w := make([]float32, len(on))
		for k := range on {
			if on[k] {
				w[k] = 1
			}
		}
		return blur(w, l.w, l.h, max(1.1, 1.3*u*px/l.m))
	}
	soft := func(w []float32) func(p P) float64 {
		return func(p P) float64 { return bilinear(w, l.grid, p) }
	}
	onMap := read(soft(mask(l.on)), 1.6)
	edge := distance(onMap, v.W, v.H) // pixels to the shore, below 0 outside

	// cliffs: what of the map is too steep to walk
	cliff := make([]bool, len(l.on))
	for j := 1; j < l.h-1; j++ {
		for i := 1; i < l.w-1; i++ {
			k := j*l.w + i
			if l.on[k] && l.earth[k] {
				rise := func(a, b int) float64 { // (past the ground's end there is no slope)
					n := 2.0
					if !l.earth[a] {
						a, n = k, n-1
					}
					if !l.earth[b] {
						b, n = k, n-1
					}
					if n == 0 {
						return 0
					}
					return float64(l.bare[a]-l.bare[b]) / n / l.m
				}
				cliff[k] = math.Hypot(rise(k+1, k-1), rise(k+l.w, k-l.w)) > steep*0.85
			}
		}
	}
	house, rock := make([]bool, len(l.on)), make([]bool, len(l.on))
	for _, s := range a.Solids {
		as := house
		if s.Rock {
			as = rock
		}
		for _, t := range s.Triangles {
			l.triangle(t, func(k int, y float64) { as[k] = true })
		}
	}
	for k := range house {
		cliff[k] = (cliff[k] || rock[k] && l.on[k]) && !house[k]
	}
	cliff = l.wider(cliff)
	cliffs := distance(read(soft(mask(cliff)), 1.6), v.W, v.H)
	houses := distance(read(soft(mask(house)), 0.7), v.W, v.H)

	wet := make([]bool, len(l.on))
	any := false
	for k := range wet {
		if !l.on[k] || house[k] {
			continue
		}
		p := l.at(k%l.w, k/l.w)
		for _, w := range a.Waters {
			if w.has(p) && w.Level > float64(l.height[k])+0.05 {
				wet[k], any = true, true
			}
		}
	}
	var waters []float32
	if any {
		waters = distance(read(soft(mask(wet)), 1.4), v.W, v.H)
	}
	trod := false
	for _, q := range a.Grounds {
		trod = trod || q.Path != nil
	}
	var paths []float32
	if trod {
		w := make([]float32, len(l.on))
		for k := range w {
			p := l.at(k%l.w, k/l.w)
			for _, q := range a.Grounds {
				if q.Path != nil && l.on[k] && p[0] >= q.Low[0] && p[1] >= q.Low[1] && p[0] <= q.High[0] && p[1] <= q.High[1] {
					w[k] = max(w[k], float32(q.Path(p[0], p[1])))
				}
			}
		}
		paths = read(soft(blur(w, l.w, l.h, 1.1)), 2)
	}
	crowns := a.crowns(g, l, u)

	rows(v.H, func(j int) {
		for i := 0; i < v.W; i++ {
			k := j*v.W + i
			d := float64(edge[k]) / u
			s, t := float64(i)/u, float64(j)/u
			if d < -9 {
				continue
			}
			grain := noise(s*1.3, t*1.3, 11)*0.6 + noise(s*0.55, t*0.55, 12)*0.4 - 0.5
			patch := smooth(0.42, 0.72, 0.65*noise(s/70, t/70, 13)+0.35*noise(s/26, t/26, 14))
			c := mix(ink.Land, ink.Warm, 0.55*patch)
			c = scale(c, 1+0.10*grain+0.05*(noise(s/45, t/45, 15)-0.5))
			if paths != nil {
				k := smooth(0.25, 0.75, float64(paths[k])) * smooth(0.30, 0.75, noise(s*0.8, t*0.8, 16)*0.75+0.2)
				c = mix(c, ink.Path, 0.5*k)
			}
			if q := float64(cliffs[k]) / u; q > -2 {
				c = mix(c, ink.Cliff, 0.55*smooth(-0.4, 0.6, q))
				if q > 2 { // (broken lines along its heights)
					p := g.at(i, j)
					h := bilinear(l.bare, l.grid, p) / 3.2
					dx := bilinear(l.bare, l.grid, P{p[0] + px, p[1]})/3.2 - h
					dz := bilinear(l.bare, l.grid, P{p[0], p[1] + px})/3.2 - h
					if s0 := math.Hypot(dx, dz) * u; s0 > 1e-6 && s0 < 0.12 {
						off := math.Abs(h-math.Round(h)) / s0
						c = mix(c, ink.Line, 0.55*line(off, 0.8)*smooth(0.36, 0.44, noise(s/7, t/7, 19))*smooth(2, 5, q))
					}
				}
				c = mix(c, ink.Line, 0.72*line(q, 0.9)*(0.65+0.7*noise(s/6, t/6, 17)))
			}
			if q := float64(houses[k]) / u; q > -2.5 {
				c = mix(c, scale(ink.House, 1+0.10*grain), smooth(-0.5, 0.5, q))
				c = mix(c, ink.Line, 0.85*line(q, 1.25))
			}
			if waters != nil {
				if q := float64(waters[k]) / u; q > -2.5 {
					w := scale(ink.Water, 1+0.08*grain)
					w = mix(w, [3]float64{0.80, 0.92, 0.90}, 0.34*(1-smooth(0.02, 0.10, ripple(s/17, t/17))))
					w = mix(w, scale(ink.Water, 0.72), 0.5*(1-smooth(0.5, 5, q)))
					c = mix(c, w, smooth(-0.5, 0.5, q))
					c = mix(c, scale(ink.Line, 0.85), 0.85*line(q, 1.25))
				}
			}
			if r := crowns[k]; r.d > -2.5 {
				w := mix(scale(ink.Tree, 0.86), scale(ink.Tree, 1.12), smooth(0.40, 0.46, r.in))
				w = scale(w, 1+0.12*grain)
				c = mix(c, w, smooth(-0.5, 0.5, r.d))
				c = mix(c, ink.Line, 0.9*line(r.d, 1.3))
				dash := smooth(0.40, 0.46, noise(s/3.2, t/3.2, 18))
				c = mix(c, mix(ink.Line, ink.Land, 0.35), 0.75*r.ring*dash)
			}
			// the shore: a dark red-brown line with a darker land inside it, and a soft shadow round it all
			c = mix(c, scale(c, 0.74), 0.6*(1-smooth(0.5, 9, d)))
			c = mix(c, ink.Line, 0.95*(1-smooth(1.0, 2.4, d)))
			alpha := smooth(-0.9, 0.2, d)
			if alpha < 1 {
				shade := 0.30 * (1 - smooth(0, 7, -d))
				if whole := alpha + shade*(1-alpha); whole > 0 {
					c = scale(c, alpha/whole)
					alpha = whole
				}
			}
			o := img.Pix[4*k:]
			for q := range c {
				o[q] = uint8(math.Max(0, math.Min(1, c[q]))*255 + 0.5)
			}
			o[3] = uint8(alpha*255 + 0.5)
		}
	})
	return img
}

// crown is what of a tree is at a pixel: how far inside its edge (pen widths), how far out from its middle (1 the
// middle, 0 the edge), and the dashed line of its inner branches.
type crown struct{ d, in, ring float64 }

func (a *Area) crowns(g grid, l land, u float64) []crown {
	o := make([]crown, g.w*g.h)
	for k := range o {
		o[k].d = -99
	}
	for n, t := range a.Trees {
		if i, j := l.cell(t.At); !l.in(i, j) || !l.on[j*l.w+i] {
			near := false // (a tree at the foot of the hills round the area leans over it)
			for v := j - 2; v <= j+2; v++ {
				for w := i - 2; w <= i+2; w++ {
					near = near || l.in(w, v) && l.on[v*l.w+w]
				}
			}
			if !near {
				continue
			}
		}
		r := math.Max(t.Radius/g.m, 3.2*u) // (one too small to see is drawn a little larger)
		ci, cj := (t.At[0]-g.x)/g.m, (t.At[1]-g.z)/g.m
		lobes := math.Max(7, math.Round(2*math.Pi*r/(7*u)))
		turn := float64(n) * 2.4
		m := int(r*1.3) + 3
		for j := max(int(cj)-m, 0); j <= min(int(cj)+m, g.h-1); j++ {
			for i := max(int(ci)-m, 0); i <= min(int(ci)+m, g.w-1); i++ {
				x, y := float64(i)-ci, float64(j)-cj
				far, way := math.Hypot(x, y), math.Atan2(y, x)+turn
				wide := 1 + 0.16*(noise(3+1.6*math.Cos(way), 3+1.6*math.Sin(way), uint32(n)*7+21)-0.5)*2
				rim := r * wide * (1 - 0.055*(1-math.Abs(math.Sin(way*lobes/2))))
				d := (rim - far) / u
				k := j*g.w + i
				if d <= o[k].d || d < -3 {
					continue
				}
				w := crown{d: d, in: 1 - far/rim}
				if r > 9*u {
					in := r * 0.56 * wide * (1 + 0.18*(noise(9+2.4*math.Cos(way), 9+2.4*math.Sin(way), uint32(n)*7+22)-0.5)*2)
					w.ring = line((far-in)/u, 1.1)
				}
				o[k] = w
			}
		}
	}
	return o
}

func smooth(a, b, x float64) float64 {
	x = math.Max(0, math.Min(1, (x-a)/(b-a)))
	return x * x * (3 - 2*x)
}

// line is how much ink of a pen that wide lies at a distance from its stroke.
func line(d, wide float64) float64 { return 1 - smooth(wide*0.5, wide*0.5+0.8, math.Abs(d)) }

func mix(a, b [3]float64, k float64) [3]float64 {
	k = math.Max(0, math.Min(1, k))
	return [3]float64{a[0] + (b[0]-a[0])*k, a[1] + (b[1]-a[1])*k, a[2] + (b[2]-a[2])*k}
}
func scale(a [3]float64, k float64) [3]float64 { return [3]float64{a[0] * k, a[1] * k, a[2] * k} }
