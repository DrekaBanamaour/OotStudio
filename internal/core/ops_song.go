package core

import (
	"context"
	"regexp"
	"strings"

	"ootstudio/internal/geom"
)

var eventRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,79}$`)

// Song is a tune of the project's own for the ocarina, and what playing it does.
type Song struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Notes  []string   `json:"notes"` // of Notes, in order
	Color  string     `json:"color"` // #rrggbb, its notes' in menus
	Scenes []string   `json:"scenes,omitempty"`
	Effect SongEffect `json:"effect"`
}

// SongEffect is what a song does once it is played.
type SongEffect struct {
	Kind  string `json:"kind"` // of SongEffects
	Warp  *Warp  `json:"warp,omitempty"`
	Event string `json:"event,omitempty"` // one of the game's events, by name
	Text  string `json:"text,omitempty"`  // shown when it is played
	Plain bool   `json:"plain,omitempty"` // no particles around Link
	Time  string `json:"time,omitempty"`  // of TimeTurns
	// a cutscene of the project's, played once the player has said yes to a song of time and before time turns
	Cutscene string `json:"cutscene,omitempty"`
}

// TimeTurns are what a song of time can do with the three days: begin them again, let them pass more slowly until it is
// played once more, or go on to a later hour.
var TimeTurns = []string{"back", "slow", "fast"}

// GameSongs are the songs of the game itself, in the order of its book.
var GameSongs = []string{"ZeldaLullaby", "EponaSong", "SariaSong", "SunSong", "TimeSong", "StormSong", "ForestMinuet", "FireBolero", "WaterSerenade", "SpiritRequiem", "ShadowNocturne", "LightPrelude"}

// Notes are the ocarina's five, from the lowest: the button that plays each on the first game's controller.
var Notes = []string{"a", "down", "right", "left", "up"}

// SongEffects are what a song can do.
var SongEffects = []string{"none", "warp", "heal", "event", "time"}

// Song finds a song by id.
func (p *Project) Song(id string) *Song {
	for _, s := range p.Songs {
		if s.ID == id {
			return s
		}
	}
	return nil
}

type songIn struct {
	Name   *string   `json:"name"`
	Notes  *[]string `json:"notes" doc:"Its notes in order, 3 to 8 of a, down, right, left, up: the ocarina's five from the lowest, by the first game's buttons."`
	Color  *string   `json:"color" doc:"#rrggbb, its notes' colour in menus."`
	Scenes *[]string `json:"scenes" doc:"Ids of scenes it works in; an empty list: everywhere."`
	Effect *struct {
		Kind     string `json:"kind" req:"1" enum:"none,warp,heal,event,time" doc:"time: turns the three days (days_set), by time; warp: takes Link to a scene or a map; heal: fills his hearts; event: starts one of the game's events; none: it is only recognized."`
		Warp     *Warp  `json:"warp"`
		Event    string `json:"event" doc:"The game's name of the event."`
		Time     string `json:"time" enum:"back,slow,fast" doc:"back: to the first dawn, and to the scene days_set names as home; slow: a day takes twice as long until it is played again; fast: on to an hour the player picks."`
		Text     string `json:"text" doc:"Said in a speech bubble once it is played. {red:word} is in red, {gold:word} in gold."`
		Cutscene string `json:"cutscene" doc:"time: a cutscene of the project's, by id, that plays after the player says yes and before time turns. One with around: true plays wherever Link stands."`
		Plain    bool   `json:"plain" doc:"No particles: else lights in the song's colour rise around Link as it is played."`
	} `json:"effect"`
}

func (in *songIn) apply(t *Tx, s *Song) error {
	if in.Name != nil {
		if s.Name = strings.TrimSpace(*in.Name); s.Name == "" || len(s.Name) > 60 {
			return Errf("bad_argument", "a song's name is 1 to 60 characters")
		}
	}
	if in.Notes != nil {
		l := []string{}
		for _, n := range *in.Notes {
			n = strings.ToLower(n)
			if !has(Notes, n) {
				return Errf("bad_argument", "%q is not a note", n).WithHint(strings.Join(Notes, ", "))
			}
			l = append(l, n)
		}
		if len(l) < 3 || len(l) > 8 {
			return Errf("bad_argument", "a song has 3 to 8 notes")
		}
		for _, o := range t.P.Songs { // (the game knows a song by the last notes played: one that ends another would hide it)
			if a, b := strings.Join(l, " "), strings.Join(o.Notes, " "); o.ID != s.ID && (strings.HasSuffix(" "+a, " "+b) || strings.HasSuffix(" "+b, " "+a)) {
				return Errf("conflict", "%s has the same notes, or ends in them", o.Name).WithHint("change or add a note")
			}
		}
		s.Notes = l
	}
	if in.Color != nil {
		if _, err := geom.Color(*in.Color); err != nil {
			return Errf("bad_argument", "%v", err)
		}
		s.Color = *in.Color
	}
	if in.Scenes != nil {
		for _, id := range *in.Scenes {
			if _, err := t.Scene(id); id == "" || err != nil {
				return Errf("not_found", "no scene %q", id)
			}
		}
		s.Scenes = *in.Scenes
	}
	if e := in.Effect; e != nil {
		x := SongEffect{Kind: e.Kind, Text: e.Text, Plain: e.Plain}
		if !has(SongEffects, e.Kind) {
			return Errf("bad_argument", "a song does no %q", e.Kind).WithHint(strings.Join(SongEffects, ", "))
		}
		if len(e.Text) > 200 {
			return Errf("bad_argument", "text is at most 200 characters")
		}
		switch e.Kind {
		case "warp":
			if e.Warp == nil {
				return Errf("bad_argument", "a warp names where it leads: scene or map, and an arrival when it has one")
			}
			if err := checkWarp(t, e.Warp); err != nil {
				return err
			}
			x.Warp = e.Warp
		case "time":
			if !has(TimeTurns, e.Time) {
				return Errf("bad_argument", "time is one of %s", strings.Join(TimeTurns, ", "))
			}
			if t.P.Days == nil {
				return Errf("bad_argument", "the project counts no days").WithHint("days_set first")
			}
			x.Time = e.Time
			if x.Cutscene = e.Cutscene; x.Cutscene != "" && t.P.Cutscene(x.Cutscene) == nil {
				return Errf("not_found", "no cutscene %s", x.Cutscene)
			}
		case "event":
			if !eventRe.MatchString(e.Event) {
				return Errf("bad_argument", "an event's name is 1 to 79 letters, digits and _")
			}
			x.Event = e.Event
		}
		s.Effect = x
	}
	return nil
}

func init() {
	op("song_list", read, "The project's own ocarina songs: their notes, what each does.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			return map[string]any{"songs": append([]*Song{}, t.P.Songs...), "notes": Notes, "effects": SongEffects}, nil
		})
	})
	op("song_game", 0, "Which of the game's own songs the project does without: those are unknown to the ocarina, and Link forgets them. Gives the whole list; an empty one has them all.", func(_ context.Context, c *Call, in struct {
		Off []string `json:"off" req:"1" doc:"Of ZeldaLullaby, EponaSong, SariaSong, SunSong, TimeSong, StormSong, ForestMinuet, FireBolero, WaterSerenade, SpiritRequiem, ShadowNocturne, LightPrelude."`
	}) (any, error) {
		return c.S.Edit(c.By, "The game's own songs", func(t *Tx) (any, error) {
			l := []string{}
			for _, n := range GameSongs {
				if has(in.Off, n) {
					l = append(l, n)
				}
			}
			for _, n := range in.Off {
				if !has(GameSongs, n) {
					return nil, Errf("bad_argument", "the game has no song %q", n).WithHint(strings.Join(GameSongs, ", "))
				}
			}
			t.P.Quiet = l
			return map[string]any{"off": l}, nil
		})
	})
	op("song_create", 0, "Adds an ocarina song: 3 to 8 of the ocarina's five notes, and what playing them does. The notes are the author's own to give.", func(_ context.Context, c *Call, in songIn) (any, error) {
		if in.Name == nil || in.Notes == nil {
			return nil, Errf("bad_argument", "a song has a name and notes")
		}
		return c.S.Edit(c.By, "Add song "+*in.Name, func(t *Tx) (any, error) {
			if len(t.P.Songs) >= 16 {
				return nil, Errf("limit", "a project has at most 16 songs")
			}
			s := &Song{Color: "#8fb7e8", Effect: SongEffect{Kind: "none"}}
			for n := 1; ; n++ {
				if s.ID = Slug(*in.Name); n > 1 {
					s.ID += "-" + itoa(n)
				}
				if t.P.Song(s.ID) == nil {
					break
				}
			}
			if err := in.apply(t, s); err != nil {
				return nil, err
			}
			t.P.Songs = append(t.P.Songs, s)
			return s, nil
		})
	})
	op("song_update", 0, "Changes a song: its name, notes, colour, what it does. Give only what changes.", func(_ context.Context, c *Call, in struct {
		Song string `json:"song" req:"1"`
		songIn
	}) (any, error) {
		return c.S.Edit(c.By, "Change song", func(t *Tx) (any, error) {
			s := t.P.Song(in.Song)
			if s == nil {
				return nil, Errf("not_found", "no song %s", in.Song)
			}
			return s, in.songIn.apply(t, s)
		})
	})
	op("song_delete", 0, "Takes a song out of the project. Undo brings it back.", func(_ context.Context, c *Call, in struct {
		Song string `json:"song" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete song", func(t *Tx) (any, error) {
			if by := usedBy(t.P, "song", in.Song); by != "" {
				return nil, Errf("in_use", "%s waits for it", by)
			}
			for i, s := range t.P.Songs {
				if s.ID == in.Song {
					t.P.Songs = append(t.P.Songs[:i:i], t.P.Songs[i+1:]...)
					return map[string]any{"deleted": s.ID}, nil
				}
			}
			return nil, Errf("not_found", "no song %s", in.Song)
		})
	})
}
