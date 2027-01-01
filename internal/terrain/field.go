// Package terrain is the studio's ground: a grid of heights with painted layers, the brushes that shape it, and what a
// game needs of it: meshes, baked textures and solids. It knows no engine.
package terrain

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// PaintScale is how many paint samples a cell has along each side.
const PaintScale = 2

// MaxCells is the most cells along a side, MaxLayers the most layers.
const (
	MaxCells  = 512
	MaxLayers = 8
)

// Field is a terrain's shape and paint. Its middle is the origin; heights are metres above it.
type Field struct {
	W, D   int     // cells along x and z
	Cell   float64 // metres
	Layers int
	H      []float32 // (W+1)*(D+1), row by row along z
	P      []uint8   // Layers planes of PW*PD weights, each sample's adding up to 255
}

// New makes flat ground, all of its first layer.
func New(w, d int, cell float64, layers int) (*Field, error) {
	if w < 4 || d < 4 || w > MaxCells || d > MaxCells {
		return nil, fmt.Errorf("a terrain has 4 to %d cells along a side: %d by %d", MaxCells, w, d)
	}
	if !(cell >= 0.25 && cell <= 8) {
		return nil, fmt.Errorf("a cell is 0.25 to 8 metres")
	}
	if layers < 1 || layers > MaxLayers {
		return nil, fmt.Errorf("a terrain has 1 to %d layers", MaxLayers)
	}
	f := &Field{W: w, D: d, Cell: cell, Layers: layers, H: make([]float32, (w+1)*(d+1))}
	f.P = make([]uint8, layers*f.PW()*f.PD())
	for i := 0; i < f.PW()*f.PD(); i++ {
		f.P[i] = 255
	}
	return f, nil
}

// PW and PD are the paint samples along x and z.
func (f *Field) PW() int { return f.W*PaintScale + 1 }
func (f *Field) PD() int { return f.D*PaintScale + 1 }

// SizeX and SizeZ are its metres.
func (f *Field) SizeX() float64 { return float64(f.W) * f.Cell }
func (f *Field) SizeZ() float64 { return float64(f.D) * f.Cell }

// Clone copies it.
func (f *Field) Clone() *Field {
	g := *f
	g.H = append([]float32(nil), f.H...)
	g.P = append([]uint8(nil), f.P...)
	return &g
}

func (f *Field) at(i, j int) float64 {
	return float64(f.H[clamp(j, 0, f.D)*(f.W+1)+clamp(i, 0, f.W)])
}

// X and Z are a grid line's place.
func (f *Field) X(i int) float64 { return float64(i)*f.Cell - f.SizeX()/2 }
func (f *Field) Z(j int) float64 { return float64(j)*f.Cell - f.SizeZ()/2 }

// flip says which way a cell is cut in two: along the diagonal that stands higher, so that the cell bulges. The solid
// under it is a convex one, so what is drawn is what is stood on.
func (f *Field) flip(i, j int) bool { return f.at(i, j)+f.at(i+1, j+1) < f.at(i+1, j)+f.at(i, j+1) }

// Height is the ground's height at a point, on the triangles drawn; false outside it.
func (f *Field) Height(x, z float64) (float64, bool) {
	u, v := (x+f.SizeX()/2)/f.Cell, (z+f.SizeZ()/2)/f.Cell
	if u < -1e-9 || v < -1e-9 || u > float64(f.W)+1e-9 || v > float64(f.D)+1e-9 {
		return 0, false
	}
	i, j := clamp(int(u), 0, f.W-1), clamp(int(v), 0, f.D-1)
	a, b := u-float64(i), v-float64(j)
	h00, h10, h01, h11 := f.at(i, j), f.at(i+1, j), f.at(i, j+1), f.at(i+1, j+1)
	if f.flip(i, j) { // cut from (1,0) to (0,1)
		if a+b <= 1 {
			return h00 + (h10-h00)*a + (h01-h00)*b, true
		}
		return h11 + (h01-h11)*(1-a) + (h10-h11)*(1-b), true
	}
	if a >= b {
		return h00 + (h10-h00)*a + (h11-h10)*b, true
	}
	return h00 + (h11-h01)*a + (h01-h00)*b, true
}

// Weight is how much of a layer lies at a point, 0 to 1.
func (f *Field) Weight(layer int, x, z float64) float64 {
	if layer < 0 || layer >= f.Layers {
		return 0
	}
	u, v := (x+f.SizeX()/2)/f.Cell*PaintScale, (z+f.SizeZ()/2)/f.Cell*PaintScale
	w, d := f.PW(), f.PD()
	if u < 0 || v < 0 || u > float64(w-1) || v > float64(d-1) {
		return 0
	}
	i, j := clamp(int(u), 0, w-2), clamp(int(v), 0, d-2)
	a, b := u-float64(i), v-float64(j)
	p := f.P[layer*w*d+j*w+i:]
	return ((float64(p[0])*(1-a)+float64(p[1])*a)*(1-b) + (float64(p[w])*(1-a)+float64(p[w+1])*a)*b) / 255
}

// Normal is the smooth normal at a grid point.
func (f *Field) Normal(i, j int) [3]float64 {
	x0, x1, z0, z1 := max(i-1, 0), min(i+1, f.W), max(j-1, 0), min(j+1, f.D)
	n := [3]float64{(f.at(x0, j) - f.at(x1, j)) / (float64(x1-x0) * f.Cell), 1, (f.at(i, z0) - f.at(i, z1)) / (float64(z1-z0) * f.Cell)}
	l := math.Sqrt(n[0]*n[0] + 1 + n[2]*n[2])
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}
}

// Slope is the steepness at a point, degrees.
func (f *Field) Slope(x, z float64) float64 {
	i := clamp(int(math.Round((x+f.SizeX()/2)/f.Cell)), 0, f.W)
	j := clamp(int(math.Round((z+f.SizeZ()/2)/f.Cell)), 0, f.D)
	return math.Acos(math.Min(1, f.Normal(i, j)[1])) * 180 / math.Pi
}

// Range is the lowest and highest height.
func (f *Field) Range() (lo, hi float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, h := range f.H {
		lo, hi = math.Min(lo, float64(h)), math.Max(hi, float64(h))
	}
	return
}

// Top is the layer with the most paint at a point.
func (f *Field) Top(x, z float64) int {
	p := clamp(int(math.Round((x+f.SizeX()/2)/f.Cell*PaintScale)), 0, f.PW()-1)
	q := clamp(int(math.Round((z+f.SizeZ()/2)/f.Cell*PaintScale)), 0, f.PD()-1)
	k, best := q*f.PW()+p, 0
	for l := 1; l < f.Layers; l++ {
		if f.P[l*f.PW()*f.PD()+k] > f.P[best*f.PW()*f.PD()+k] {
			best = l
		}
	}
	return best
}

// Share is how much of the ground is mostly each layer, 0 to 1.
func (f *Field) Share() []float64 {
	n, out := f.PW()*f.PD(), make([]float64, f.Layers)
	for k := 0; k < n; k++ {
		for l := range out {
			out[l] += float64(f.P[l*n+k]) / 255 / float64(n)
		}
	}
	return out
}

// Resample gives the same ground on another grid: stretched to it, or cut and extended about its middle.
func (f *Field) Resample(w, d int, cell float64, stretch bool) (*Field, error) {
	g, err := New(w, d, cell, f.Layers)
	if err != nil {
		return nil, err
	}
	sx, sz := 1.0, 1.0
	if stretch {
		sx, sz = f.SizeX()/g.SizeX(), f.SizeZ()/g.SizeZ()
	}
	lim := func(v, m float64) float64 { return math.Max(-m/2, math.Min(m/2, v)) }
	for j := 0; j <= d; j++ {
		for i := 0; i <= w; i++ {
			h, _ := f.Height(lim(g.X(i)*sx, f.SizeX()), lim(g.Z(j)*sz, f.SizeZ()))
			g.H[j*(w+1)+i] = float32(h)
		}
	}
	n, m := g.PW()*g.PD(), f.PW()*f.PD()
	for q := 0; q < g.PD(); q++ {
		for p := 0; p < g.PW(); p++ {
			x := lim((float64(p)/PaintScale*cell-g.SizeX()/2)*sx, f.SizeX())
			z := lim((float64(q)/PaintScale*cell-g.SizeZ()/2)*sz, f.SizeZ())
			a := clamp(int(math.Round((x+f.SizeX()/2)/f.Cell*PaintScale)), 0, f.PW()-1)
			b := clamp(int(math.Round((z+f.SizeZ()/2)/f.Cell*PaintScale)), 0, f.PD()-1)
			for l := 0; l < f.Layers; l++ {
				g.P[l*n+q*g.PW()+p] = f.P[l*m+b*f.PW()+a]
			}
		}
	}
	return g, nil
}

// SetLayers adds empty layers, or gives a removed one's paint to the first.
func (f *Field) SetLayers(n int, removed int) error {
	if n < 1 || n > MaxLayers {
		return fmt.Errorf("a terrain has 1 to %d layers", MaxLayers)
	}
	m := f.PW() * f.PD()
	if removed >= 0 && removed < f.Layers && f.Layers > 1 {
		to := 0
		if removed == 0 {
			to = 1
		}
		for k := 0; k < m; k++ {
			f.P[to*m+k] += f.P[removed*m+k]
		}
		f.P = append(f.P[:removed*m:removed*m], f.P[(removed+1)*m:]...)
		f.Layers--
	}
	for f.Layers < n {
		f.P = append(f.P, make([]uint8, m)...)
		f.Layers++
	}
	return nil
}

var magic = []byte("OOTTERR1")

// Encode writes it: the magic, W, D, layers, the paint's scale (u32 each), the cell (f64), heights (f32), paint.
func (f *Field) Encode() []byte {
	var b bytes.Buffer
	b.Write(magic)
	_ = binary.Write(&b, binary.LittleEndian, []uint32{uint32(f.W), uint32(f.D), uint32(f.Layers), PaintScale})
	_ = binary.Write(&b, binary.LittleEndian, f.Cell)
	_ = binary.Write(&b, binary.LittleEndian, f.H)
	b.Write(f.P)
	return b.Bytes()
}

// Decode reads it back.
func Decode(b []byte) (*Field, error) {
	if len(b) < 32 || !bytes.Equal(b[:8], magic) {
		return nil, fmt.Errorf("not a terrain of the studio's")
	}
	le := binary.LittleEndian
	w, d, l := int(le.Uint32(b[8:])), int(le.Uint32(b[12:])), int(le.Uint32(b[16:]))
	f, err := New(w, d, math.Float64frombits(le.Uint64(b[24:])), l)
	if err != nil {
		return nil, err
	}
	if le.Uint32(b[20:]) != PaintScale || len(b) != 32+4*len(f.H)+len(f.P) {
		return nil, fmt.Errorf("the terrain's file is cut short")
	}
	for i := range f.H {
		f.H[i] = math.Float32frombits(le.Uint32(b[32+4*i:]))
		if h := float64(f.H[i]); math.IsNaN(h) || math.Abs(h) > 4000 {
			return nil, fmt.Errorf("the terrain's file holds a height that is none")
		}
	}
	copy(f.P, b[32+4*len(f.H):])
	return f, nil
}

func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }
