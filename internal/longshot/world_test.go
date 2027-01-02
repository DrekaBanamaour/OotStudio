package longshot

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"ootstudio/internal/core"
)

// TestWorldMap puts a map of its own in the game's real files (UI_DIR), which stay beside the test; UI_MAP is a picture
// to take, UI_OUT where the result goes to be looked at.
func TestWorldMap(t *testing.T) {
	dir := os.Getenv("UI_DIR")
	if dir == "" {
		t.Skip("UI_DIR")
	}
	f := os.Getenv("UI_MAP")
	if f == "" {
		im := image.NewRGBA(image.Rect(0, 0, 1536, 1120))
		for i := range 1536 * 1120 {
			im.Set(i%1536, i/1536, color.RGBA{byte(i % 1536 / 6), byte(i / 1536 / 5), 90, 255})
		}
		b := bytes.Buffer{}
		_ = png.Encode(&b, im)
		f = filepath.Join(t.TempDir(), "m.png")
		_ = os.WriteFile(f, b.Bytes(), 0o644)
	}
	w := &world{file: f, panes: map[string][2]float64{"Pa_Desert_00": {.5, .25}}, compass: &[2]float64{.9, .9}}
	lay, _ := filepath.Glob(filepath.Join(dir, "Common*.blarc"))
	pic, _ := filepath.Glob(filepath.Join(dir, "Common*.bntx"))
	if len(lay) == 0 || len(pic) == 0 {
		t.Fatal("no files")
	}
	a, _ := os.ReadFile(lay[0])
	b := bytes.Clone(a)
	if err := w.places(b); err != nil {
		t.Fatal(err)
	}
	ed := differ(a, b)
	n := 0
	for _, e := range ed {
		n += len(e.to)
	}
	if n < 300 || n > 20000 {
		t.Errorf("%d changes of %d bytes", len(ed), n)
	}
	// of each pane only its scale, its place and its size may differ: the game stops at anything else out of order
	le, same := binary.LittleEndian, 0
	for from := range len(a) - 0x1400 {
		if from%4 != 0 || string(a[from:from+4]) != "BFFH" || le.Uint64(a[from+0x118:]) != 0x608 || le.Uint64(a[from+0x320:]) != 0xbf8 {
			continue
		}
		for k := 0; ; k++ {
			p := le.Uint64(a[from+0x608+8*k:])
			if p < 0xbf8 || p > 1<<20 || from+int(p)+64 > len(a) {
				break
			}
			name, _, _ := bytes.Cut(a[from+int(p):from+int(p)+64], []byte{0})
			at := func(b []byte, i int) float64 {
				return float64(math.Float32frombits(le.Uint32(b[from+0xbf8+0x44*k+4*i:])))
			}
			for i := range 17 {
				if ok := i == 4 || i == 5 || i == 7 || i == 8 || i == 11 || i == 12; !ok && !bytes.Equal(a[from+0xbf8+0x44*k+4*i:][:4], b[from+0xbf8+0x44*k+4*i:][:4]) {
					t.Fatalf("%s: number %d of a pane is changed", name, i)
				}
			}
			if string(name) == "Pa_Desert_00" {
				if at(a, 7) != -2772 || at(a, 8) != 702 || at(b, 7) != 0 || at(b, 8) != 1400 || at(b, 4) != 1 {
					t.Errorf("the desert's name went from %v %v to %v %v", at(a, 7), at(a, 8), at(b, 7), at(b, 8))
				}
				same++
			}
		}
	}
	if same == 0 {
		t.Error("no layout looked at")
	}
	a, _ = os.ReadFile(pic[0])
	ed, err := w.picture(a, pictureEdits(a, &core.UILook{Menus: "#4b1d80", Maps: "#4b1d80"}))
	if err != nil {
		t.Fatal(err)
	}
	p := assetPatch(a, ed)
	t.Log("edits", len(ed), "patch", len(p))
	if len(p) < 1<<20 || len(p) > 20<<20 {
		t.Errorf("a patch of %d bytes", len(p))
	}
	if out := os.Getenv("UI_OUT"); out != "" {
		for _, e := range ed {
			copy(a[e.at:], e.to)
		}
		_ = os.WriteFile(filepath.Join(out, "map.bntx"), a, 0o644)
		_ = os.WriteFile(filepath.Join(out, "map.blarc"), b, 0o644)
		_ = os.WriteFile(filepath.Join(out, "map.lspatch"), p, 0o644)
	}
}
