package longshot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNavi recolours her glow in real effect files (NAVI_DIR) and writes the patches beside them for Longshot's reader.
func TestNavi(t *testing.T) {
	dir := os.Getenv("NAVI_DIR")
	if dir == "" {
		t.Skip("NAVI_DIR")
	}
	l, _ := filepath.Glob(filepath.Join(dir, "*.byml"))
	for _, f := range l {
		b, _ := os.ReadFile(f)
		ed, err := naviEdits(b, "#ffe070")
		if err != nil && !strings.HasPrefix(filepath.Base(f), "Npc_Navi.") {
			t.Error(f, err)
		}
		if n := filepath.Base(f); strings.HasPrefix(n, "Npc_Navi.") {
			ed = modelEdits(b, "#ffe070", n == "Npc_Navi.anim.byml")
		}
		if len(ed) == 0 {
			t.Error(filepath.Base(f), "has none of her glow")
			continue
		}
		p := assetPatch(b, ed)
		t.Log(filepath.Base(f), len(b), "edits", len(ed), "patch", len(p))
		_ = os.WriteFile(f+".lspatch", p, 0o644)
	}
}
