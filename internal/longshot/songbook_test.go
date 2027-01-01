package longshot

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"ootstudio/internal/bntx"
	"ootstudio/internal/core"
	"ootstudio/internal/phive"
)

// TestSongBook has Longshot's own merge code put a new song in a book laid out as the game's is.
func TestSongBook(t *testing.T) {
	s := &core.Song{ID: "tune", Name: "Tune", Notes: []string{"a", "up", "a", "down", "left", "left"}}
	b, ok := SongBookPatch([]*core.Song{s})
	if !ok || !json.Valid(b) {
		t.Fatalf("%s", b)
	}
	if _, ok := SongBookPatch([]*core.Song{{Notes: []string{"a", "a", "a"}}}); ok {
		t.Error("no song of the game's has three notes")
	}
	tool := os.Getenv("PATCH_ORACLE")
	if tool == "" {
		return
	}
	var book []any
	for i := 0; i < 12; i++ {
		n := 6
		for k, at := range bookLike {
			if at == i {
				n = k
			}
		}
		notes := []any{}
		for j := 0; j < n; j++ {
			notes = append(notes, uint32(NameHash("A")))
		}
		book = append(book, map[string]any{"MelodyScore": notes, "MelodyType": uint32(NameHash("SunSong"))})
	}
	base, err := phive.WriteTable(map[string]any{"MelodyScores": book})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, pt, out := filepath.Join(dir, "in"), filepath.Join(dir, "p"), filepath.Join(dir, "out")
	_ = os.WriteFile(in, base, 0o644)
	_ = os.WriteFile(pt, b, 0o644)
	if said, err := exec.Command(tool, in, pt, out, "").CombinedOutput(); err != nil {
		t.Fatalf("%s\n%s", said, b)
	}
	got, _ := os.ReadFile(out)
	v, err := phive.Table(got)
	if err != nil {
		t.Fatal(err)
	}
	l := v.(map[string]any)["MelodyScores"].([]any)
	if len(l) != 13 {
		t.Fatalf("%d songs", len(l))
	}
	j, _ := json.Marshal(l[12])
	t.Logf("%s", j)
	was, _ := json.Marshal(l[0].(map[string]any)["MelodyScore"].([]any)[0])
	notes := l[12].(map[string]any)["MelodyScore"].([]any)
	if a, _ := json.Marshal(notes[1]); len(notes) != 6 || string(a) == string(was) {
		t.Errorf("%s", j)
	}
}

func TestMapPicture(t *testing.T) {
	f, b, err := MapPicture("Mini_X_00", 8, 8, make([]byte, 256))
	if err != nil || f != "romfs/UI/CustomTex/Map/Field/Mini_X_00.bntx.zs" || len(b) == 0 {
		t.Fatal(f, err)
	}
	_ = bntx.RGBA8SRGB
}
