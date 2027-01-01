package longshot

import (
	"fmt"
	"strings"

	"ootstudio/internal/bntx"
	"ootstudio/internal/core"
	"ootstudio/internal/phive"
)

// The game knows its songs by a book, one entry for each: its notes, by the names of their pitches, and which of the
// game's songs it is. That last is one of thirteen the game's own code holds (the twelve and the Scarecrow's), so a new
// entry can only be another way to play one of them. The Scarecrow's does nothing where no scarecrow is: an entry of
// that kind has the game end a new tune as it ends its own, and the studio's script knows which it was.
const songBook = "GameParameter/MelodyScoreBook/Default.game__ocarina__MelodyScoreBook.bgyml"

// pitch is the book's name of each note.
var pitch = map[string]string{"a": "D", "down": "F", "right": "A", "left": "B", "up": "HighD"}

// like is an entry of the book with that many notes, to copy: a changed value keeps the kind of the one it replaces.
var bookLike = map[int]int{5: 8, 6: 1, 7: 10, 8: 7}

// SongBookPatch adds songs to the game's book. ok is false when one has a number of notes none of the game's has.
func SongBookPatch(songs []*core.Song) (patch []byte, ok bool) {
	ops := []string{}
	for _, s := range songs {
		from, has := bookLike[len(s.Notes)]
		if !has {
			return nil, false
		}
		set := []string{fmt.Sprintf(`"MelodyType": %d`, NameHash("ScarecrowSong"))}
		for i, n := range s.Notes {
			set = append(set, fmt.Sprintf(`"MelodyScore/%d": %d`, i, NameHash(pitch[n])))
		}
		ops = append(ops, fmt.Sprintf(`{"op": "add", "path": "MelodyScores/-", "from": "MelodyScores/%d", "set": {%s}}`, from, strings.Join(set, ", ")))
	}
	return []byte("{\"description\": \"OOT Studio: the project's own songs\",\n \"target\": " + js(songBook) + ",\n \"ops\": [\n  " + strings.Join(ops, ",\n  ") + "\n ]}\n"), true
}

// MapPicture is a map's picture as the game's file of it: big for the pause map, or the minimap's.
func MapPicture(name string, w, h int, rgba []byte) (file string, b []byte, err error) {
	t, err := bntx.Write(name, bntx.RGBA8SRGB, w, h, rgba, false)
	if err != nil {
		return "", nil, err
	}
	return "romfs/UI/CustomTex/Map/Field/" + name + ".bntx.zs", phive.Frame(t), nil
}

// AlsoBuild puts more files in the next playtests' mod, for a check; nil lets go of it.
func (a *Adapter) AlsoBuild(more map[string][]byte) {
	if a.extra = nil; more == nil {
		return
	}
	a.extra = func(files map[string][]byte) error {
		for f, b := range more {
			files[f] = b
		}
		if len(more) > 0 && !strings.Contains(string(files["mod.toml"]), "content.patch") {
			files["mod.toml"] = []byte(strings.Replace(string(files["mod.toml"]), "permissions = [", `permissions = ["content.patch",`, 1))
		}
		return nil
	}
}
