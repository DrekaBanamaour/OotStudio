package longshot

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"ootstudio/internal/core"
)

// A song the game knows is played back to the player: Link is seen from the front in a light of his own, the notes come
// again over the staff as the tune plays, and "You played ...!" ends it. The game does that for its own twelve songs only,
// each by its place in its book. So a song of the project's takes the place of one the project does without: its notes in
// the book, its name in every text, its tune in the two streams the game plays for it, and what the game's event does
// after it is the plain end Zelda's Lullaby has. What the song then does is the studio's.

// songNames are the songs as Longshot's songPlayed names them, in the book's order.
var songNames = []string{"zeldasLullaby", "eponasSong", "sariasSong", "sunsSong", "songOfTime", "songOfStorms", "minuetOfForest", "boleroOfFire", "serenadeOfWater", "requiemOfSpirit", "nocturneOfShadow", "preludeOfLight"}

// bookMarks tell the game's own tunes from others, without having them here: by a sum of each one's notes.
var bookMarks = []uint32{0x12a37abd, 0x387f2a70, 0xf5dea1f1, 0xc17d91c1, 0xc5ce05c8, 0xc4857268, 0xbcc08997, 0x8092618d, 0x98c2450d, 0xccee83d9, 0x5007f068, 0xfd4e7cb3}

const ocarinaSounds = "Sound/Resource/Ocarina.bars.zs"

// seat is a song of the project's in a place of the game's book.
type seat struct {
	at   int
	song *core.Song
}

// takeSeats gives the project's songs their places. One whose notes are a song's the game still has needs none.
func (c *compiler) takeSeats(p *core.Project) []seat {
	if len(p.Quiet) == 0 || c.look.raw == nil {
		return nil
	}
	free, own := map[int]bool{}, map[uint32]bool{}
	for i, n := range core.GameSongs {
		if free[i] = slices.Contains(p.Quiet, n); !free[i] {
			own[bookMarks[i]] = true
		}
	}
	var out []seat
	var wait []*core.Song
	take := func(s *core.Song, same bool) bool {
		for i := range core.GameSongs {
			if free[i] && (!same || bookNotes[i] == len(s.Notes)) {
				free[i] = false
				out = append(out, seat{i, s})
				return true
			}
		}
		return false
	}
	for _, s := range p.Songs {
		if len(s.Notes) < 4 || own[NameHash(strings.Join(s.Notes, " "))] {
			continue
		}
		if !take(s, true) {
			wait = append(wait, s)
		}
	}
	for _, s := range wait {
		if !take(s, false) {
			c.problem("warning", "", "the song %s has no place left in the game's songbook: it works, but Link does not play it back. Each song of the game's that is turned off makes room for one", s.Name)
		}
	}
	return out
}

// bookOps are the changes to the book for the songs in it.
func bookOps(l []seat) (ops []string) {
	for _, s := range l {
		for k := bookNotes[s.at]; k > len(s.song.Notes); k-- {
			ops = append(ops, fmt.Sprintf(`{"op": "remove", "path": "MelodyScores/%d/MelodyScore/%d"}`, s.at, k-1))
		}
		for k, n := range s.song.Notes {
			if k >= bookNotes[s.at] {
				ops = append(ops, fmt.Sprintf(`{"op": "add", "path": "MelodyScores/%d/MelodyScore/-", "from": "MelodyScores/%d/MelodyScore/0"}`, s.at, s.at))
			}
			ops = append(ops, fmt.Sprintf(`{"op": "set", "path": "MelodyScores/%d/MelodyScore/%d", "value": %d}`, s.at, k, NameHash(pitch[n])))
		}
	}
	return ops
}

// seated puts the songs' names, tunes and ends in the mod.
func (c *compiler) seated(l []seat) {
	if len(l) == 0 {
		return
	}
	when := map[string][]float64{}
	if b, err := c.look.raw(ocarinaSounds); err != nil {
		c.problem("warning", "", "the game's ocarina sounds: %v: the songs' notes may light up out of time", err)
	} else {
		when = noteTimes(b)
	}
	var ends []string
	for _, s := range l {
		n := core.GameSongs[s.at]
		text := func(file, label, t string) {
			c.notes = append(c.notes, note{file, label, strings.NewReplacer("{", "{{", "}", "}}").Replace(t)})
		}
		text("ActorMsg/PouchContent.msbt", "Item_Melody_"+n+"_Name", s.song.Name)
		text("ActorMsg/PouchContent.msbt", "Item_Melody_"+n+"_GetMessage", "You learned the "+s.song.Name+"!")
		text("ActorMsg/PouchContent.msbt", "Item_Melody_"+n+"_GetCaption", "You know this melody.")
		text("LayoutMsg/Ocarina_00.msbt", fmt.Sprintf("Title_%02d", s.at), s.song.Name)
		for _, k := range []string{"Ocarina_", "ExampleMelody_"} {
			f := "media/tunes/" + strings.ToLower(k+n) + ".wav"
			c.files[f] = tune(s.song.Notes, when[k+n])
			c.tunes = append(c.tunes, map[string]any{"replace": k + n, "file": f})
		}
		// (after it is played: no warp, no talk with Saria, no turn of the sun)
		if s.at != 0 {
			ends = append(ends, fmt.Sprintf(`{"op": "case", "id": "End%d", "switch": "Event14", "answer": %d, "like": 0}`, s.at, s.at))
		}
		if s.at == 3 {
			ends = append(ends, `{"op": "case", "id": "NoTalon", "switch": "Event13", "answer": 3, "like": 0}`, `{"op": "action", "id": "Nothing", "actor": "EventSystemActor", "action": "EventWait", "params": {"IsWaitEnd": true, "Frames": 1}}`, `{"op": "case", "id": "NoSun", "switch": "Event192", "answer": 3, "to": "Nothing"}`)
		}
	}
	if len(ends) > 0 {
		c.files["patches/songs-ends.json"] = []byte("{\"description\": \"OOT Studio: what the game does after the songs whose places the project's take\",\n \"target\": \"Event/EventFlow/Dm_SY_Ocarina.bfevfl.zs\",\n \"flow\": [\n  " + strings.Join(ends, ",\n  ") + "\n ]}\n")
		c.rep.Patches++
	}
}

// noteTimes reads when each note of the game's tunes sounds, seconds: the marks its staff lights the notes by.
func noteTimes(b []byte) map[string][]float64 {
	out := map[string][]float64{}
	defer func() { _ = recover() }() // (not as expected: none)
	u := func(b []byte, o int) int { return int(binary.LittleEndian.Uint32(b[o:])) }
	word := func(b []byte) string { s, _, _ := strings.Cut(string(b[:min(len(b), 80)]), "\x00"); return s }
	n := u(b, 12)
	for i := range n {
		m := b[u(b, 16+4*n+8*i):]
		name := word(m[0x24+u(m, 0x24):])
		at, info := u(m, 0x14), u(m, 0x18)
		if string(m[:4]) != "AMTA" || at == 0 || info == 0 {
			continue
		}
		rate := float64(u(m, info+0x14))
		if string(m[info:info+4]) != "MINF" || rate < 8000 {
			continue
		}
		for k := range u(m, at) {
			e := at + 4 + 16*k
			if word(m[e+4+u(m, e+4):]) == "UI" {
				out[name] = append(out[name], float64(u(m, e+8))/rate)
			}
		}
	}
	return out
}

// tuneHz is each note's pitch.
var tuneHz = map[string]float64{"a": 587.33, "down": 698.46, "right": 880, "left": 987.77, "up": 1174.66}

// tune plays notes on an ocarina, as a .wav: each at its time of `when`, and on at the same pace where there are more.
func tune(notes []string, when []float64) []byte {
	const rate = 32000
	if len(when) < 2 {
		when = []float64{0}
	}
	at := append([]float64{}, when[:min(len(when), len(notes))]...)
	gap := 0.42
	if len(at) > 1 {
		gap = math.Min(0.9, math.Max(0.25, (at[len(at)-1]-at[0])/float64(len(at)-1)))
	}
	for len(at) < len(notes) {
		at = append(at, at[len(at)-1]+gap)
	}
	end := at[len(at)-1] + 1.7
	pcm := make([]float64, int((end+0.3)*rate))
	seed := uint32(1)
	for i, n := range notes {
		stop := end
		if i+1 < len(at) {
			stop = math.Min(at[i+1]+0.03, at[i]+1.6)
		}
		hz, from, long, breath := tuneHz[n], int(at[i]*rate), stop-at[i], 0.0
		ph := 0.0
		for k := 0; k < int(long*rate) && from+k < len(pcm); k++ {
			t := float64(k) / rate
			vib := math.Min(1, math.Max(0, (t-0.25)/0.4)) * 0.006 * math.Sin(2*math.Pi*5.2*t)
			ph += 2 * math.Pi * hz * (1 - 0.02*math.Exp(-t*60) + vib) / rate
			env := math.Min(1, t/0.025) * math.Min(1, math.Max(0, (long-t)/math.Min(0.35, long*0.35)))
			seed = seed*1664525 + 1013904223
			breath += 0.12 * (float64(seed>>8)/float64(1<<23) - 1 - breath)
			pcm[from+k] += env * (0.30*math.Sin(ph) + 0.035*math.Sin(2*ph+0.4) + 0.022*math.Sin(3*ph) + 0.02*breath*(1+2*math.Exp(-t*30)))
		}
	}
	for _, e := range [][2]float64{{0.061, 0.22}, {0.113, 0.16}, {0.187, 0.11}} { // (a little room around it)
		d := int(e[0] * rate)
		for k := len(pcm) - 1; k >= d; k-- {
			pcm[k] += e[1] * pcm[k-d]
		}
	}
	b := make([]byte, 44+2*len(pcm))
	copy(b, "RIFF")
	copy(b[8:], "WAVEfmt ")
	copy(b[36:], "data")
	le := binary.LittleEndian
	le.PutUint32(b[4:], uint32(len(b)-8))
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], 1)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], rate)
	le.PutUint32(b[28:], 2*rate)
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	le.PutUint32(b[40:], uint32(2*len(pcm)))
	for i, v := range pcm {
		le.PutUint16(b[44+2*i:], uint16(int16(math.Max(-1, math.Min(1, v*1.5))*32000)))
	}
	return b
}
