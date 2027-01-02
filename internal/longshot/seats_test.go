package longshot

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"ootstudio/internal/core"
)

// TestSeats: songs of the project's get the places of the game's songs it does without, with as many notes where one is free.
func TestSeats(t *testing.T) {
	c := &compiler{rep: &core.BuildReport{}, files: map[string][]byte{}}
	c.look.raw = func(string) ([]byte, error) {
		if f := os.Getenv("OCARINA_BARS"); f != "" {
			return os.ReadFile(f)
		}
		return nil, os.ErrNotExist
	}
	p := &core.Project{Quiet: []string{"SunSong", "FireBolero", "ShadowNocturne"}, Songs: []*core.Song{
		{ID: "a", Name: "Seven", Notes: []string{"a", "up", "a", "up", "a", "up", "a"}}, {ID: "b", Name: "Seven more", Notes: []string{"up", "up", "a", "a", "up", "up", "a"}}, {ID: "c", Name: "Three", Notes: []string{"a", "a", "a"}}}}
	l := c.takeSeats(p)
	if len(l) != 2 || l[0].at != 10 || l[1].at != 3 {
		t.Fatal(l)
	}
	c.seated(l)
	for _, n := range []string{"patches/songs-ends.json"} {
		if !json.Valid(c.files[n]) {
			t.Errorf("%s: %s", n, c.files[n])
		}
	}
	b := quietSongs(p.Quiet, l)
	if !json.Valid(b) || strings.Count(string(b), "MelodyScores/3/") != 7+2 || strings.Count(string(b), "MelodyScores/10/") != 7 || strings.Count(string(b), "MelodyScores/7/") != 8 {
		t.Errorf("%s", b)
	}
	if len(c.tunes) != 4 || len(c.files["media/tunes/ocarina_sunsong.wav"]) < 100000 {
		t.Error(c.tunes)
	}
	if os.Getenv("OCARINA_BARS") != "" {
		b, _ := c.look.raw("")
		w := noteTimes(b)
		if len(w["Ocarina_SunSong"]) != 6 || len(w["Ocarina_FireBolero"]) != 8 || !slices.IsSorted(w["Ocarina_FireBolero"]) {
			t.Error(w)
		}
		t.Log(w)
	}
}
