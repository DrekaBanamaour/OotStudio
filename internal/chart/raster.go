package chart

import (
	"math"
	"runtime"
	"sync"
)

// rows runs f for each row, on all the processors.
func rows(n int, f func(j int)) {
	var wg sync.WaitGroup
	for p, k := 0, runtime.NumCPU(); p < k; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := p; j < n; j += k {
				f(j)
			}
		}()
	}
	wg.Wait()
}

func spot(x, y int32, s uint32) float64 {
	h := uint32(x)*374761393 + uint32(y)*668265263 + s*2246822519
	h = (h ^ h>>13) * 1274126177
	h ^= h >> 16
	return float64(h&0xffffff) / 0xffffff
}

// noise is smooth and random, 0 to 1, about one bump a unit.
func noise(x, y float64, s uint32) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	u, v := x-fx, y-fy
	u, v = u*u*(3-2*u), v*v*(3-2*v)
	i, j := int32(fx), int32(fy)
	a, b := spot(i, j, s), spot(i+1, j, s)
	c, d := spot(i, j+1, s), spot(i+1, j+1, s)
	return a + (b-a)*u + (c-a)*v + (a-b-c+d)*u*v
}

// ripple is how far a point is from the border between the two nearest of some scattered points: light on water.
func ripple(x, y float64) float64 {
	fx, fy := math.Floor(x), math.Floor(y)
	a, b := 9.0, 9.0
	for j := -1; j <= 1; j++ {
		for i := -1; i <= 1; i++ {
			u, v := int32(fx)+int32(i), int32(fy)+int32(j)
			dx, dy := float64(u)+spot(u, v, 31)-x, float64(v)+spot(u, v, 32)-y
			if d := math.Hypot(dx, dy); d < a {
				a, b = d, a
			} else if d < b {
				b = d
			}
		}
	}
	return b - a
}

func bilinear(w []float32, g grid, p P) float64 {
	x, y := (p[0]-g.x)/g.m, (p[1]-g.z)/g.m
	if x < 0 || y < 0 || x > float64(g.w-1) || y > float64(g.h-1) {
		return 0
	}
	i, j := min(int(x), g.w-2), min(int(y), g.h-2)
	u, v := x-float64(i), y-float64(j)
	k := j*g.w + i
	return (float64(w[k])*(1-u)+float64(w[k+1])*u)*(1-v) + (float64(w[k+g.w])*(1-u)+float64(w[k+g.w+1])*u)*v
}

// blur softens a raster by a bell that wide (its deviation, cells).
func blur(w []float32, wide, high int, r float64) []float32 {
	n := int(math.Ceil(r * 2.6))
	bell, sum := make([]float64, 2*n+1), 0.0
	for i := range bell {
		d := float64(i - n)
		bell[i] = math.Exp(-d * d / (2 * r * r))
		sum += bell[i]
	}
	pass := func(src []float32, count, length, step, along int) []float32 {
		out := make([]float32, len(src))
		rows(count, func(j int) {
			for i := 0; i < length; i++ {
				v := 0.0
				for q, b := range bell {
					v += b * float64(src[j*step+min(max(i+q-n, 0), length-1)*along])
				}
				out[j*step+i*along] = float32(v / sum)
			}
		})
		return out
	}
	return pass(pass(w, high, wide, wide, 1), wide, high, 1, wide)
}

// distance is how far each pixel is from the line where a soft mask is a half: above 0 inside, below outside. Near the
// line the mask's own slope places it between the pixels, so that a pen's stroke along it is smooth.
func distance(w []float32, wide, high int) []float32 {
	inside, outside := make([]float64, len(w)), make([]float64, len(w))
	far := float64(wide*wide + high*high)
	for k, v := range w {
		if v >= 0.5 {
			outside[k], inside[k] = 0, far
		} else {
			outside[k], inside[k] = far, 0
		}
	}
	squares(inside, wide, high)
	squares(outside, wide, high)
	o := make([]float32, len(w))
	rows(high, func(j int) {
		for i := 0; i < wide; i++ {
			k := j*wide + i
			d := math.Sqrt(inside[k]) - math.Sqrt(outside[k])
			if d > 0 {
				d -= 0.5
			} else {
				d += 0.5
			}
			if math.Abs(d) < 2 {
				dx := float64(w[j*wide+min(i+1, wide-1)]-w[j*wide+max(i-1, 0)]) / 2
				dy := float64(w[min(j+1, high-1)*wide+i]-w[max(j-1, 0)*wide+i]) / 2
				if s := math.Hypot(dx, dy); s > 0.02 {
					if e := (float64(w[k]) - 0.5) / s; math.Abs(e) < 2.5 {
						d = e
					}
				}
			}
			o[k] = float32(d)
		}
	})
	return o
}

// squares turns 0 and far into the square of the distance to the nearest 0 (Felzenszwalb and Huttenlocher's way).
func squares(f []float64, wide, high int) {
	one := func(at, step, n int, v []int, z, src []float64) {
		for i := 0; i < n; i++ {
			src[i] = f[at+i*step]
		}
		k := 0
		v[0], z[0], z[1] = 0, math.Inf(-1), math.Inf(1)
		for q := 1; q < n; q++ {
			for {
				p := v[k]
				s := (src[q] + float64(q*q) - src[p] - float64(p*p)) / float64(2*(q-p))
				if s <= z[k] {
					k--
					continue
				}
				k++
				v[k], z[k], z[k+1] = q, s, math.Inf(1)
				break
			}
		}
		k = 0
		for q := 0; q < n; q++ {
			for z[k+1] < float64(q) {
				k++
			}
			d := float64(q - v[k])
			f[at+q*step] = d*d + src[v[k]]
		}
	}
	line := func(count, n, start, step int) {
		rows(count, func(j int) { one(j*start, step, n, make([]int, n), make([]float64, n+1), make([]float64, n)) })
	}
	line(wide, high, 1, wide)
	line(high, wide, wide, 1)
}
