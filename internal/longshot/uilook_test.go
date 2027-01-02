package longshot

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"ootstudio/internal/core"
)

// TestUILook makes the patches of real files (UI_DIR) for Longshot's own reader to check (UI_OUT).
func TestUILook(t *testing.T) {
	dir, out := os.Getenv("UI_DIR"), os.Getenv("UI_OUT")
	if dir == "" {
		t.Skip("UI_DIR")
	}
	u := &core.UILook{Menus: "#4b1d80"}
	l, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range l {
		b, _ := os.ReadFile(f)
		var ed []edit
		n := 0
		if filepath.Ext(f) == ".bntx" {
			ed = pictureEdits(b, u)
		} else {
			ed, n = layoutEdits(b, u, filepath.Base(f)[:5] == "Title")
		}
		p := assetPatch(b, ed)
		t.Log(filepath.Base(f), len(b), "edits", len(ed), "colours", n, "patch", len(p))
		_ = os.WriteFile(filepath.Join(out, filepath.Base(f)+".lspatch"), p, 0o644)
	}
}

// TestWindow: Longshot reads a patch whose body asks for a window of 8 MiB at most, however much is in it.
func TestWindow(t *testing.T) {
	b := make([]byte, 20<<20)
	f := windowed(b)
	if f[4]&0x20 != 0 || 1<<(10+f[5]>>3) > 8<<20 {
		t.Fatalf("frame header %x", f[:10])
	}
	if n := binary.LittleEndian.Uint32(f[6:]); int(n) != len(b) {
		t.Fatalf("says %d", n)
	}
	if n := len(b) + 10 + 3*160; len(f) != n || f[10+159*(3+128<<10)]&1 == 0 {
		t.Fatalf("%d bytes, not %d", len(f), n)
	}
}
