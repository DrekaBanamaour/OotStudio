package bntx

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {7, 5}, {64, 64}, {300, 170}} {
		px := make([]byte, s[0]*s[1]*4)
		rand.New(rand.NewSource(1)).Read(px)
		b, err := Write("Mini_X_00", RGBA8SRGB, s[0], s[1], px, true)
		if err != nil {
			t.Fatal(err)
		}
		w, h, got, err := Pixels(b)
		if err != nil || w != s[0] || h != s[1] || !bytes.Equal(got, px) {
			t.Fatalf("%v: %d by %d, %v", s, w, h, err)
		}
		if o, _ := Read(b); o.Name != "Mini_X_00" || o.Channels != [4]byte{2, 3, 4, 5} {
			t.Fatalf("%+v", o)
		}
	}
	for _, cut := range []int{0, 4, 0x47, 0x190, 0x300} {
		b, _ := Write("A", RGBA8, 4, 4, make([]byte, 64), true)
		if _, _, _, err := Pixels(b[:cut]); err == nil {
			t.Errorf("%d bytes were read", cut)
		}
	}
}

// The files are the ones Longshot writes, byte for byte: BNTX_ORACLE names a build of its writer (docs/ARCHITECTURE.md).
func TestLongshotsBytes(t *testing.T) {
	tool := os.Getenv("BNTX_ORACLE")
	if tool == "" {
		t.Skip("BNTX_ORACLE is not set")
	}
	dir := t.TempDir()
	for _, s := range [][2]int{{1, 1}, {16, 16}, {37, 91}, {512, 288}, {1024, 1024}} {
		px := make([]byte, s[0]*s[1]*4)
		rand.New(rand.NewSource(2)).Read(px)
		for i := 3; i < len(px); i += 4 {
			px[i] = 255
		}
		in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
		_ = os.WriteFile(in, px, 0o644)
		if said, err := exec.Command(tool, in, fmt.Sprint(s[0]), fmt.Sprint(s[1]), "b01", "Mini_Zn_A_00", out).CombinedOutput(); err != nil {
			t.Fatalf("%s", said)
		}
		want, _ := os.ReadFile(out)
		got, err := Write("Mini_Zn_A_00", RGBA8, s[0], s[1], px, true)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%v: %v, %d and %d bytes", s, err, len(got), len(want))
		}
	}
}

// TestASTC: a block's known bytes, and the size of the game's own pictures of the map.
func TestASTC(t *testing.T) {
	for _, x := range [][3]int{{2000, 1440, 2461800}, {1067, 1067, 888936}} {
		b, err := WriteASTC("Mini_Zn4dbe41_TestMap_Child_00", x[0], x[1], make([]byte, x[0]*x[1]*4))
		if err != nil || len(b) != x[2] {
			t.Errorf("%v %d, want %d", err, len(b), x[2])
		}
		o, err := Read(b)
		if err != nil || o.Format != ASTC5SRGB || o.Width != x[0] || o.BlockHeight != 4 {
			t.Errorf("%v %+v", err, o)
		}
	}
}
