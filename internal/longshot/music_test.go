package longshot

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// TestAreaMusic has Longshot play an area's track over its fake game: it goes on under the pause menu, and into its loop.
func TestAreaMusic(t *testing.T) {
	a := theReal(t)
	dir := t.TempDir()
	p, sc, maps := zoneSample(t, dir)
	wav := func(seconds int) []byte {
		le, n := binary.LittleEndian, 8000*2*seconds
		b := le.AppendUint32([]byte("RIFF"), uint32(36+n))
		b = le.AppendUint32(append(b, "WAVEfmt "...), 16)
		b = le.AppendUint16(le.AppendUint16(b, 1), 1)
		b = le.AppendUint32(le.AppendUint32(b, 8000), 16000)
		b = le.AppendUint16(le.AppendUint16(b, 2), 16)
		return append(le.AppendUint32(append(b, "data"...), uint32(n)), make([]byte, n)...)
	}
	_ = os.MkdirAll(filepath.Join(dir, "files", "media"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "files", "media", "a.wav"), wav(10), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "files", "media", "b.wav"), wav(3), 0o644)
	k := &core.Track{ID: "song", Name: "Song", Source: "music/song.ogg", Length: 10, Gain: 1, Loops: true, LoopA: 7, LoopB: 10}
	k.Made = &core.TrackMade{Key: k.Key(), Out: "media/a.wav", Loop: "media/b.wav", Length: 10}
	p.Tracks = append(p.Tracks, k)
	for _, s := range sc {
		if s.ID == "valley" {
			s.Music = &core.SceneMusic{Track: "song", Volume: 1}
		}
	}
	files, rep := compile(p, sc, dir, maps, "valley", false, nothing)
	if !rep.OK {
		t.Fatalf("%+v", rep.Problems)
	}
	files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "music": { fake: true, run: async (game, assert) => {
  const on = () => game.audio.voices.map((v) => v.sound).join(), logs = () => game.logs.map((l) => l.text).join("|") + game.faults.map((f) => f.message + f.stack).join("|");
  game.enterMap("Zn012345_Valley_Child", { age: "child" }); await game.frames(180);
  assert.match(on(), /a\.wav/, on() + logs());
  game.setState({ mode: "paused" }); await game.frames(200); assert.match(on(), /a\.wav/, "the menu ends it: " + on());
  game.setState({ mode: "play" }); await game.frames(60); assert.equal(logs().split("music plays").length, 2, logs());
  await game.frames(600); assert.match(on(), /b\.wav/, "no loop: " + on()); assert.doesNotMatch(on(), /a\.wav/);
  await game.frames(900); assert.match(on(), /b\.wav/, "the loop ended"); assert.equal(logs().split("music plays").length, 2, "again");
  game.setState({ mode: "title" }); await game.frames(300); assert.doesNotMatch(on(), /b\.wav/, "it plays on the title");
  assert.equal(game.faults.length, 0, logs());
} } } satisfies Tests;
`)
	mod := filepath.Join(t.TempDir(), "mod")
	if rep, err := a.checked(context.Background(), files, rep, mod); err != nil || !rep.OK {
		t.Fatalf("%v %+v", err, rep)
	}
	c := exec.Command("wine", a.exe, "--profile", arg(a.profile), "mod", "test", arg(mod))
	c.Dir = filepath.Dir(a.exe)
	o, err := c.CombinedOutput()
	if err != nil || !strings.Contains(string(o), "1 passed, 0 failed") {
		t.Errorf("%v\n%.5000s", err, o)
	}
}
