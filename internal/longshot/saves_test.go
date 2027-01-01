package longshot

import (
	"os"
	"path/filepath"
	"testing"

	"ootstudio/internal/core"
)

// TestTestSavesStay: what a project's playtest saved is there in its next one, and no other project's; forgotten, the
// player's own save is where it starts from again.
func TestTestSavesStay(t *testing.T) {
	d := t.TempDir()
	a := &Adapter{data: filepath.Join(d, "data"), profile: filepath.Join(d, "mine"), mapCache: map[string]*core.MapData{}}
	mod := filepath.Join(d, "mod")
	slot := filepath.Join("saves", "save", "1", "slot_00", "progress.sav")
	put := func(f, s string) {
		_ = os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(a.profile, "profile.json"), "{}")
	put(filepath.Join(a.profile, slot), "mine")
	put(filepath.Join(a.profile, "settings", "x.json"), "s")
	put(filepath.Join(mod, "mod.toml"), "permissions = [\"state.read\"]\n")
	play := func(id, want string) {
		t.Helper()
		if ok, err := a.freshProfile(id, mod); !ok || err != nil {
			t.Fatal(ok, err)
		}
		if b, _ := os.ReadFile(filepath.Join(a.profileDir(), slot)); string(b) != want {
			t.Errorf("%s starts from %q, not %q", id, b, want)
		}
		if !isFile(filepath.Join(a.profileDir(), "settings", "x.json")) {
			t.Error("no settings")
		}
	}
	play("o/a", "mine")
	put(filepath.Join(a.profileDir(), slot), "a's")
	play("o/b", "mine")
	put(filepath.Join(a.profileDir(), slot), "b's")
	play("o/a", "a's")
	play("o/a", "a's")
	play("o/b", "b's")
	if err := a.ForgetSave("o/b"); err != nil {
		t.Fatal(err)
	}
	play("o/b", "mine")
	play("o/a", "a's")
	if b, _ := os.ReadFile(filepath.Join(a.profile, slot)); string(b) != "mine" {
		t.Error("the player's own save was written")
	}
}
