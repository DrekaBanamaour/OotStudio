package longshot

import (
	"encoding/binary"
	"os"
	"testing"

	"ootstudio/internal/core"
)

func TestMorningTune(t *testing.T) {
	f := os.Getenv("BWAV")
	if f == "" {
		t.Skip("BWAV names one of the game's streams")
	}
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	w, err := bwavToWav(b)
	if err != nil {
		t.Fatal(err)
	}
	peak, jump, last := 0, 0, 0
	for i := 44; i+4 <= len(w); i += 4 {
		v := int(int16(binary.LittleEndian.Uint16(w[i:])))
		peak, jump, last = max(peak, v, -v), max(jump, v-last, last-v), v
	}
	t.Logf("%d bytes, peak %d, largest step %d", len(w), peak, jump)
	if peak < 2000 || jump > 20000 {
		t.Error("that is no music")
	}
	_ = os.WriteFile(os.TempDir()+"/morning.wav", w, 0o644)
}

func TestProbes(t *testing.T) {
	flat := func(x, z float64) (float64, bool) { return 3, x*x+z*z < 1e6 }
	m, r := probes(core.Vec3{-100, 0, -100}, core.Vec3{100, 40, 100}, flat, func(x, z float64) [3]float64 { return [3]float64{0.2, 0.2, 0.1} })
	le := binary.LittleEndian
	nx, ny, nz := le.Uint32(m[32:]), le.Uint32(m[36:]), le.Uint32(m[40:])
	n := int(nx * ny * nz)
	if len(m) != 128+16*n || len(r) != 32+660*n || int(le.Uint32(r[16:])) != n {
		t.Fatalf("%d x %d x %d: %d and %d bytes", nx, ny, nz, len(m), len(r))
	}
	// (the game's own open sky: 3.54 over an empty map, both ways seen; 1.5 and 1.5 over its field)
	if a, b := le.Uint16(r[32+84+16+6:]), le.Uint16(r[32+84+16+14:]); a != half(1.7725) && a != half(1.77245) || b < half(1.5) || b > half(1.55) {
		t.Errorf("sky %x up %x, want about %x and %x", a, b, half(1.7725), half(1.535))
	}
}

// A grid far larger than any of the game's own brought the game down as the map loaded.
func TestProbeGridSize(t *testing.T) {
	for _, c := range []struct{ lo, hi core.Vec3 }{
		{core.Vec3{-280, -19.2, -250}, core.Vec3{280, 117.5, 250}}, // Termina Field's land
		{core.Vec3{-960, -60, -1210}, core.Vec3{1390, 950, 1500}},
		{core.Vec3{-5000, 0, -10}, core.Vec3{5000, 3000, 10}},
		{core.Vec3{0, 0, 0}, core.Vec3{1, 1, 1}},
	} {
		o, n := probeGrid(c.lo, c.hi)
		if k := n[0] * n[1] * n[2]; k < 1 || k > probeMost {
			t.Errorf("%v to %v: %v cells", c.lo, c.hi, n)
		}
		t.Log(o, n)
	}
	o, n := probeGrid(core.Vec3{-280, -19.2, -250}, core.Vec3{280, 117.5, 250})
	if o[0] > -280 || o[2] > -250 || o[1] > -19.2 || o[0]+float64(n[0])*64 < 280 || o[2]+float64(n[2])*64 < 250 || o[1]+float64(n[1])*64 < 117.5 {
		t.Errorf("the land is not all inside: %v %v", o, n)
	}
}
