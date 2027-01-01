package longshot

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

const glowFile = "media/studio-glow.png"

// glow is a soft round light with a four-pointed star in it, white, for the runtime's particles to tint.
var glow = sync.OnceValue(func() []byte {
	const n = 64
	m := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			u, v := (float64(x)+0.5)/n*2-1, (float64(y)+0.5)/n*2-1
			r := math.Hypot(u, v)
			a := 0.75*math.Pow(math.Max(0, 1-r), 2.2) + 0.9*math.Pow(math.Max(0, 1-math.Sqrt(math.Abs(u))-math.Sqrt(math.Abs(v))), 0.8)
			m.SetNRGBA(x, y, color.NRGBA{255, 255, 255, uint8(255 * math.Min(1, a))})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, m)
	return b.Bytes()
})
