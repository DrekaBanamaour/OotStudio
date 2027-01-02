package longshot

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestCutMusic cuts a track of the studio's (MUSIC_OGG) and hears with ffmpeg that each piece is the track from there.
func TestCutMusic(t *testing.T) {
	f := os.Getenv("MUSIC_OGG")
	if f == "" {
		t.Skip("MUSIC_OGG")
	}
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	files, at, err := cutMusic(b, 66.25725)
	if err != nil {
		t.Fatal(err)
	}
	hear := func(f string) []byte {
		c := exec.Command("ffmpeg", "-v", "error", "-i", f, "-f", "s16le", "-ac", "1", "-")
		var e bytes.Buffer
		c.Stderr = &e
		o, err := c.Output()
		if err != nil || e.Len() > 0 {
			t.Fatal(err, e.String())
		}
		return o
	}
	whole, size := hear(f), 0
	rate := float64(binary.LittleEndian.Uint32(b[40:]))
	s16 := func(b []byte, i int) float64 { return float64(int16(uint16(b[2*i]) | uint16(b[2*i+1])<<8)) }
	for i, x := range files {
		size += len(x)
		if i%9 != 1 && i != 0 && i != len(files)-1 {
			continue
		}
		p := filepath.Join(t.TempDir(), "x.ogg")
		_ = os.WriteFile(p, x, 0o644)
		o := hear(p)
		from, bad, loud := int(math.Round(at[i]*rate)), 0.0, 0.0
		n := len(o) / 2
		for k := 5000; k < n-3000; k += 7 {
			bad, loud = bad+math.Abs(s16(o, k)-s16(whole, from+k)), loud+math.Abs(s16(whole, from+k))
		}
		t.Logf("%d at %.3f: %.3f s, off %.4f", i, at[i], float64(n)/rate, bad/loud)
		if bad/loud > .02 || at[i]+float64(n)/rate < 66.25725 || at[i]+float64(n)/rate > 66.75 {
			t.Errorf("%d is not the track from there", i)
		}
	}
	t.Log(len(files), "pieces", size)
}
