package longshot

import (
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
