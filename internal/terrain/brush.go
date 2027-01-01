package terrain

import (
	"fmt"
	"math"
)

// Stroke is one use of a brush: dabs along Points, each spread over Radius.
type Stroke struct {
	Tool     string       // raise, lower, smooth, flatten, set, noise, terrace
	Points   [][2]float64 // metres from the terrain's middle
	Radius   float64      // metres
	Strength float64      // metres a dab for raise, lower and noise; 0 to 1 for the others
	Hard     float64      // 0 a soft edge, 1 a hard one
	Height   float64      // set: the height; terrace: the step
	Target   *float64     // flatten: the height; left out, the ground's at the stroke's start
	Seed     int64
}

// falloff is a brush's weight at t of its radius: the editor's own brush (web/src/terrain.js) is the same.
func falloff(t, hard float64) float64 {
	if t >= 1 {
		return 0
	}
	h := math.Min(0.999, math.Max(0, hard))
	if t <= h {
		return 1
	}
	u := 1 - (t-h)/(1-h)
	return u * u * (3 - 2*u)
}

// dab calls f for each grid point (n of them a cell) within r of a place, with its weight.
func (f *Field) dab(at [2]float64, r, hard float64, n int, do func(i, j int, w float64)) {
	step := f.Cell / float64(n)
	cx, cz := (at[0]+f.SizeX()/2)/step, (at[1]+f.SizeZ()/2)/step
	k := r / step
	for j := max(0, int(math.Ceil(cz-k))); j <= min(f.D*n, int(math.Floor(cz+k))); j++ {
		for i := max(0, int(math.Ceil(cx-k))); i <= min(f.W*n, int(math.Floor(cx+k))); i++ {
			if w := falloff(math.Hypot(float64(i)-cx, float64(j)-cz)/k, hard); w > 0 {
				do(i, j, w)
			}
		}
	}
}

// Sculpt applies a stroke to the heights.
func (f *Field) Sculpt(s Stroke) error {
	if len(s.Points) == 0 || len(s.Points) > 20000 {
		return fmt.Errorf("a stroke has 1 to 20000 points")
	}
	if !(s.Radius > 0 && s.Radius <= 1000) {
		return fmt.Errorf("the brush's radius is above 0, up to 1000 metres")
	}
	target := 0.0
	if s.Target != nil {
		target = *s.Target
	} else if h, ok := f.Height(s.Points[0][0], s.Points[0][1]); ok {
		target = h
	}
	unit := math.Min(1, math.Max(0, s.Strength))
	nz := newNoise(s.Seed)
	for _, p := range s.Points {
		old := f.H
		if s.Tool == "smooth" {
			old = append([]float32(nil), f.H...)
		}
		var bad error
		f.dab(p, s.Radius, s.Hard, 1, func(i, j int, w float64) {
			k := j*(f.W+1) + i
			h := float64(f.H[k])
			switch s.Tool {
			case "raise":
				h += s.Strength * w
			case "lower":
				h -= s.Strength * w
			case "noise":
				h += s.Strength * w * nz.fbm(f.X(i)/s.Radius*2, f.Z(j)/s.Radius*2, 4)
			case "set":
				h += (s.Height - h) * unit * w
			case "flatten":
				h += (target - h) * unit * w
			case "terrace":
				step := math.Max(0.1, s.Height)
				q := h / step
				b := math.Floor(q)
				u := q - b
				u = u * u * u * u * (5 - 4*u) // (flat steps, steep risers)
				h += ((b+u)*step - h) * unit * w
			case "smooth":
				sum, m := 0.0, 0.0
				for dj := -1; dj <= 1; dj++ {
					for di := -1; di <= 1; di++ {
						if a, b := i+di, j+dj; a >= 0 && b >= 0 && a <= f.W && b <= f.D {
							sum += float64(old[b*(f.W+1)+a])
							m++
						}
					}
				}
				h += (sum/m - h) * unit * w
			default:
				bad = fmt.Errorf("no brush %q", s.Tool)
			}
			f.H[k] = float32(math.Max(-2000, math.Min(2000, h)))
		})
		if bad != nil {
			return bad
		}
	}
	return nil
}

// Mask limits paint to slopes (degrees) and heights.
type Mask struct{ MinSlope, MaxSlope, MinHeight, MaxHeight float64 }

// Open is a mask that lets all through.
func Open() Mask { return Mask{0, 90, math.Inf(-1), math.Inf(1)} }

// Paint puts a layer on the ground along a stroke.
func (f *Field) Paint(layer int, points [][2]float64, radius, strength, hard float64, m Mask) error {
	if layer < 0 || layer >= f.Layers {
		return fmt.Errorf("the terrain has layers 0 to %d", f.Layers-1)
	}
	if len(points) == 0 || len(points) > 20000 || !(radius > 0 && radius <= 1000) {
		return fmt.Errorf("a stroke has 1 to 20000 points and a radius above 0")
	}
	for _, p := range points {
		f.dab(p, radius, hard, PaintScale, func(i, j int, w float64) { f.blend(layer, i, j, w*math.Min(1, strength), m) })
	}
	return nil
}

// within says how far a point is inside a mask, 0 to 1: its limits fade over a few degrees and part of a metre, so a layer
// ends in a soft edge and not in a staircase of cells.
func (f *Field) within(m Mask, x, z float64) float64 {
	h, _ := f.Height(x, z)
	s, w := f.soft(x, z), 1.0
	edge := func(d, fade float64) { t := math.Min(1, math.Max(0, d/fade/2+0.5)); w *= t * t * (3 - 2*t) }
	if m.MinSlope > 0 {
		edge(s-m.MinSlope, 5)
	}
	if m.MaxSlope < 90 {
		edge(m.MaxSlope-s, 5)
	}
	if !math.IsInf(m.MinHeight, -1) {
		edge(h-m.MinHeight, 0.4)
	}
	if !math.IsInf(m.MaxHeight, 1) {
		edge(m.MaxHeight-h, 0.4)
	}
	return w
}

// soft is the slope between the grid's points, in degrees.
func (f *Field) soft(x, z float64) float64 {
	u, v := (x+f.SizeX()/2)/f.Cell, (z+f.SizeZ()/2)/f.Cell
	i, j := clamp(int(u), 0, f.W-1), clamp(int(v), 0, f.D-1)
	a, b := u-float64(i), v-float64(j)
	y := (f.Normal(i, j)[1]*(1-a)+f.Normal(i+1, j)[1]*a)*(1-b) + (f.Normal(i, j+1)[1]*(1-a)+f.Normal(i+1, j+1)[1]*a)*b
	return math.Acos(math.Min(1, y)) * 180 / math.Pi
}

func (f *Field) blend(layer, i, j int, w float64, m Mask) {
	x, z := float64(i)/PaintScale*f.Cell-f.SizeX()/2, float64(j)/PaintScale*f.Cell-f.SizeZ()/2
	if m != Open() {
		if w *= f.within(m, x, z); w < 1.0/512 {
			return
		}
	}
	n, k := f.PW()*f.PD(), j*f.PW()+i
	have := float64(f.P[layer*n+k])
	now := math.Round(have + (255-have)*w)
	if now == have && w > 0 && have < 255 {
		now = have + 1
	}
	rest, left := 255-have, 255-now
	sum := 0.0
	last := -1
	for l := 0; l < f.Layers; l++ {
		if l == layer {
			continue
		}
		v := 0.0
		if rest > 0 {
			v = math.Floor(float64(f.P[l*n+k]) * left / rest)
		}
		if v > 0 || last < 0 {
			last = l
		}
		f.P[l*n+k] = uint8(v)
		sum += v
	}
	f.P[layer*n+k] = uint8(now)
	// (what rounding lost goes back, so the weights always add up)
	if d := 255 - now - sum; d > 0 {
		if last >= 0 && rest > 0 {
			f.P[last*n+k] += uint8(d)
		} else {
			f.P[layer*n+k] = uint8(now + d)
		}
	}
}

// Fill paints a layer wherever the mask lets it.
func (f *Field) Fill(layer int, strength float64, m Mask) error {
	if layer < 0 || layer >= f.Layers {
		return fmt.Errorf("the terrain has layers 0 to %d", f.Layers-1)
	}
	for j := 0; j < f.PD(); j++ {
		for i := 0; i < f.PW(); i++ {
			f.blend(layer, i, j, math.Min(1, strength), m)
		}
	}
	return nil
}

// Form is a natural formation added to the ground.
type Form struct {
	Kind      string       // hills, mountain, plateau, crater, valley, ridge, river, lake, cliff, erode
	At        [2]float64   // its middle
	Points    [][2]float64 // a valley's, ridge's, river's or cliff's line
	Radius    float64      // its reach, or half a line's width
	Height    float64      // metres up, or down for a hollow
	Roughness float64      // 0 smooth to 1 rugged
	Seed      int64
}

// Shape adds a formation.
func (f *Field) Shape(s Form) error {
	line := s.Kind == "valley" || s.Kind == "ridge" || s.Kind == "river" || s.Kind == "cliff"
	if line && len(s.Points) < 2 {
		return fmt.Errorf("a %s follows a line of 2 points or more", s.Kind)
	}
	if s.Kind != "erode" && s.Kind != "hills" && !(s.Radius > 0) {
		return fmt.Errorf("a %s has a radius", s.Kind)
	}
	nz, rough := newNoise(s.Seed), math.Min(1, math.Max(0, s.Roughness))
	if s.Kind == "erode" {
		f.erode(int(20000+60000*rough), s.Seed)
		return nil
	}
	path := curve(s.Points)
	// (a river's bed never rises along its way)
	var bed []float64
	if s.Kind == "river" {
		low := math.Inf(1)
		for _, p := range path {
			h, ok := f.Height(p[0], p[1])
			if ok {
				low = math.Min(low, h)
			}
			bed = append(bed, low)
		}
		for i, b := range bed {
			if math.IsInf(b, 0) {
				bed[i] = 0
			}
		}
	}
	src := f.Clone()
	scale := math.Max(s.Radius, 8)
	if s.Kind == "hills" && !(s.Radius > 0) {
		scale = math.Max(f.SizeX(), f.SizeZ()) / 5
	}
	for j := 0; j <= f.D; j++ {
		for i := 0; i <= f.W; i++ {
			x, z := f.X(i), f.Z(j)
			k := j*(f.W+1) + i
			h := float64(src.H[k])
			wob := nz.fbm(x/scale*2.2, z/scale*2.2, 5)
			switch s.Kind {
			case "hills":
				h += s.Height * (0.5 + 0.5*nz.fbm(x/scale, z/scale, 3+int(3*rough)))
			case "mountain":
				d := math.Hypot(x-s.At[0], z-s.At[1])/s.Radius + wob*0.25*rough
				if d < 1 {
					u := 1 - d
					body := math.Pow(u, 1.5)
					h += s.Height * body * (1 - rough*0.45*math.Abs(nz.fbm(x/scale*5, z/scale*5, 5))*1.6*(1-body*0.5))
				}
			case "plateau":
				d := math.Hypot(x-s.At[0], z-s.At[1])/s.Radius + wob*0.3*rough
				h += s.Height * step(1.0, 0.86, d)
			case "crater":
				d := math.Hypot(x-s.At[0], z-s.At[1])/s.Radius + wob*0.12*rough
				if d < 1.5 {
					rim := math.Exp(-math.Pow((d-1)/0.18, 2)) * 0.35
					h += s.Height * (rim - math.Max(0, 1-d*d))
				}
			case "lake":
				d := math.Hypot(x-s.At[0], z-s.At[1])/s.Radius + wob*0.25*rough
				h -= math.Abs(s.Height) * step(1.0, 0.55, d)
			case "valley", "ridge":
				d, _, _ := near(path, x, z)
				w := math.Exp(-math.Pow(d/s.Radius, 2) * 1.6)
				if s.Kind == "valley" {
					w = -w
				}
				h += s.Height * w * (1 + wob*0.35*rough)
			case "river":
				d, at, _ := near(path, x, z)
				d = d/s.Radius + wob*0.12*rough
				b := bed[at] - math.Abs(s.Height)
				// (flat bottomed, its banks sloping up to the ground over as much again)
				w := step(2.0, 0.7, d)
				if h > b {
					h += (b - h) * w
				}
			case "cliff":
				d, _, side := near(path, x, z)
				d = d*side + wob*s.Radius*0.6*rough
				h += s.Height * step(0, 1, d/s.Radius)
			default:
				return fmt.Errorf("no formation %q", s.Kind)
			}
			f.H[k] = float32(math.Max(-2000, math.Min(2000, h)))
		}
	}
	return nil
}

func step(a, b, x float64) float64 {
	t := math.Min(1, math.Max(0, (x-a)/(b-a)))
	return t * t * (3 - 2*t)
}

// curve rounds a line through its points (Catmull-Rom).
func curve(p [][2]float64) [][2]float64 {
	if len(p) < 3 {
		return p
	}
	at := func(i int) [2]float64 { return p[clamp(i, 0, len(p)-1)] }
	var out [][2]float64
	for i := 0; i+1 < len(p); i++ {
		a, b, c, d := at(i-1), at(i), at(i+1), at(i+2)
		for k := 0; k < 12; k++ {
			t := float64(k) / 12
			var q [2]float64
			for n := range q {
				q[n] = 0.5 * (2*b[n] + (c[n]-a[n])*t + (2*a[n]-5*b[n]+4*c[n]-d[n])*t*t + (3*b[n]-a[n]-3*c[n]+d[n])*t*t*t)
			}
			out = append(out, q)
		}
	}
	return append(out, p[len(p)-1])
}

// near is how far a point is from a line, the line's point there, and the side it is on (1 right of the way along).
func near(p [][2]float64, x, z float64) (dist float64, at int, side float64) {
	dist, side = math.Inf(1), 1
	for i := 0; i+1 < len(p); i++ {
		a, b := p[i], p[i+1]
		dx, dz := b[0]-a[0], b[1]-a[1]
		l := dx*dx + dz*dz
		t := 0.0
		if l > 0 {
			t = math.Min(1, math.Max(0, ((x-a[0])*dx+(z-a[1])*dz)/l))
		}
		if d := math.Hypot(x-a[0]-t*dx, z-a[1]-t*dz); d < dist {
			dist, at, side = d, i, 1
			if t > 0.5 {
				at = i + 1
			}
			if dx*(z-a[1])-dz*(x-a[0]) < 0 {
				side = -1
			}
		}
	}
	return
}

// erode lets drops of water run down, carrying soil: gullies above, soft ground below.
func (f *Field) erode(drops int, seed int64) {
	r := uint64(seed)*0x9E3779B97F4A7C15 + 0x1234567
	rnd := func() float64 {
		r ^= r << 13
		r ^= r >> 7
		r ^= r << 17
		return float64(r>>11) / (1 << 53)
	}
	w := f.W + 1
	grad := func(x, z float64) (gx, gz, h float64) {
		i, j := int(x), int(z)
		u, v := x-float64(i), z-float64(j)
		a, b, c, d := f.at(i, j), f.at(i+1, j), f.at(i, j+1), f.at(i+1, j+1)
		return (b-a)*(1-v) + (d-c)*v, (c-a)*(1-u) + (d-b)*u, a*(1-u)*(1-v) + b*u*(1-v) + c*(1-u)*v + d*u*v
	}
	put := func(x, z, m float64) {
		i, j := int(x), int(z)
		u, v := x-float64(i), z-float64(j)
		for _, q := range [4][3]float64{{0, 0, (1 - u) * (1 - v)}, {1, 0, u * (1 - v)}, {0, 1, (1 - u) * v}, {1, 1, u * v}} {
			f.H[(j+int(q[1]))*w+i+int(q[0])] += float32(m * q[2])
		}
	}
	for n := 0; n < drops; n++ {
		x, z := rnd()*float64(f.W-1), rnd()*float64(f.D-1)
		dx, dz, speed, water, soil := 0.0, 0.0, 1.0, 1.0, 0.0
		for s := 0; s < 40; s++ {
			gx, gz, h := grad(x, z)
			dx, dz = dx*0.3-gx*0.7, dz*0.3-gz*0.7
			l := math.Hypot(dx, dz)
			if l < 1e-9 {
				break
			}
			dx, dz = dx/l, dz/l
			nx, nz := x+dx, z+dz
			if nx < 0 || nz < 0 || nx >= float64(f.W) || nz >= float64(f.D) {
				break
			}
			_, _, nh := grad(nx, nz)
			dh := nh - h
			hold := math.Max(-dh, 0.01) * speed * water * 3
			if soil > hold || dh > 0 {
				m := (soil - hold) * 0.3
				if dh > 0 {
					m = math.Min(dh, soil)
				}
				soil -= m
				put(x, z, m)
			} else {
				m := math.Min((hold-soil)*0.12, -dh)
				soil += m
				put(x, z, -m)
			}
			speed = math.Sqrt(math.Max(0, speed*speed-dh*1.5))
			water *= 0.97
			x, z = nx, nz
		}
	}
	// (one light smoothing takes the single-cell scratches away)
	old := append([]float32(nil), f.H...)
	for j := 1; j < f.D; j++ {
		for i := 1; i < f.W; i++ {
			k := j*w + i
			f.H[k] = old[k]*0.6 + (old[k-1]+old[k+1]+old[k-w]+old[k+w])*0.1
		}
	}
}

type noise struct{ s uint32 }

func newNoise(seed int64) noise { return noise{uint32(seed)*2654435761 + 12345} }
func (n noise) hash(x, y int) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + n.s
	h = (h ^ h>>13) * 1274126177
	h ^= h >> 16
	return float64(h)/float64(math.MaxUint32)*2 - 1
}
func (n noise) at(x, y float64) float64 {
	i, j := math.Floor(x), math.Floor(y)
	u, v := x-i, y-j
	u, v = u*u*u*(u*(u*6-15)+10), v*v*v*(v*(v*6-15)+10)
	a, b := int(i), int(j)
	return (n.hash(a, b)*(1-u)+n.hash(a+1, b)*u)*(1-v) + (n.hash(a, b+1)*(1-u)+n.hash(a+1, b+1)*u)*v
}

// fbm is noise from -1 to 1, each octave finer.
func (n noise) fbm(x, y float64, oct int) float64 {
	s, a, t := 0.0, 1.0, 0.0
	for i := 0; i < oct; i++ {
		s += a * n.at(x, y)
		t += a
		a *= 0.5
		x, y = x*2.03+17.1, y*2.03+9.7
	}
	return math.Max(-1, math.Min(1, s/t*1.5))
}
