//go:build native

package bntx

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ootstudio/internal/bc7"
)

// The studio's packed files against Longshot's own of the same picture: all but the blocks' bytes the same.
// BNTX_PAIR names a folder with a.png and Longshot's a.bntx of it.
func TestPackedLikeLongshots(t *testing.T) {
	dir := os.Getenv("BNTX_PAIR")
	if dir == "" {
		t.Skip("BNTX_PAIR is not set")
	}
	l, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	for _, p := range l {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		m := image.NewNRGBA(im.Bounds())
		draw.Draw(m, m.Rect, im, image.Point{}, draw.Src)
		theirs, err := os.ReadFile(p[:len(p)-4] + ".bntx")
		if err != nil {
			t.Fatal(err)
		}
		i, err := Read(theirs)
		if err != nil {
			t.Fatal(err)
		}
		at := time.Now()
		ours, err := WritePacked(i.Name, i.Format == BC7SRGB, i.Channels, m.Rect.Dx(), m.Rect.Dy(), m.Pix, func(px []byte, w, h int) []byte { return bc7.Pack(px, w, h, i.Format == BC7SRGB) })
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: %#x %v, packed in %v", filepath.Base(p), i.Format, i.Channels, time.Since(at))
		_ = os.WriteFile(p[:len(p)-4]+".ours", ours, 0o644)
		if len(ours) != len(theirs) || !bytes.Equal(ours[:0x1000], theirs[:0x1000]) {
			for k := 0; k < 0x1000 && k < min(len(ours), len(theirs)); k++ {
				if ours[k] != theirs[k] {
					t.Errorf("%#x: %#x, theirs %#x", k, ours[k], theirs[k])
				}
			}
			t.Errorf("%d bytes, theirs %d", len(ours), len(theirs))
		}
	}
}
