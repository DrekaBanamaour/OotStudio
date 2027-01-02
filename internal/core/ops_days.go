package core

import (
	"context"
	"math"
)

func init() {
	op("sky_set", 0, "What hangs in the sky of an area of the project's own: models drawn by themselves over the world, which the game's sun does not light and which throw no shadow. A falling moon is one: ring, a shell about it, swells from it in waves, shake trembles it, nears makes it larger each of the three days (days_set). Gives the whole list; an empty one takes all down. Each model is a .glb whose colours are its own light (emissive), at most 2048 pixels a picture.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Things []SkyThing `json:"things" req:"1" doc:"file and ring: a .glb on this PC to bring in, or one the project has (media/...). at in metres; yaw, pitch in degrees."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change the sky", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if s.Zone == nil {
				return nil, Errf("bad_argument", "%s is one of the game's own maps: only an area of the project's own has a sky to hang things in", s.Name)
			}
			if len(in.Things) > 8 {
				return nil, Errf("limit", "at most 8 things in a sky")
			}
			l := []*SkyThing{}
			for i := range in.Things {
				x := in.Things[i]
				if x.Name == "" {
					x.Name = "Sky thing"
				}
				if x.Scale == 0 {
					x.Scale = 1
				}
				if !finite(x.At) || !(x.Scale >= .001 && x.Scale <= 1000) || math.IsNaN(x.Yaw+x.Pitch+x.Every+x.Reach+x.Shake+x.Nears) || x.Every < 0 || x.Reach < 0 || x.Nears < 0 || x.Nears > 2 || math.Abs(x.Shake) > 50 {
					return nil, Errf("bad_argument", "%s: numbers out of range", x.Name)
				}
				if x.File, err = bring(t.s.dir, x.File, NewID("sky-"), 48<<20, map[string]string{".glb": "glTF"}); err != nil {
					return nil, err
				}
				if x.Ring != "" {
					if x.Ring, err = bring(t.s.dir, x.Ring, NewID("ring-"), 16<<20, map[string]string{".glb": "glTF"}); err != nil {
						return nil, err
					}
				}
				l = append(l, &x)
			}
			s.Sky = l
			return l, nil
		})
	})
	op("days_set", 0, "A story of three days in the project's own areas: clock, the three-day dial at the foot of the picture; cards, a card at each dawn; masks and people, pages of the pause menu: a place for each mask, which is put on from there, and a row for each person with when they are to be met. off takes it all away. The days go by with the game's own hour.", func(_ context.Context, c *Call, in struct {
		Off      bool      `json:"off"`
		Clock    *bool     `json:"clock"`
		Cards    *bool     `json:"cards"`
		Minutes  *float64  `json:"minutes" doc:"Real minutes a day takes in a playtest, 12 to 240; 0: as the game has it (12)."`
		Sound    *string   `json:"sound" doc:"Heard as the card of a dawn comes up: a .wav or .ogg on this PC to bring in, or one the project has (media/...); empty: none."`
		Home     *string   `json:"home" doc:"The scene a song that turns time back leads to."`
		Masks    []Mask    `json:"masks" doc:"name; item, the game's item it is when it has one, such as Item_Mask_Bunny (it can be put on from the page); says, what it does; where, a hint until it is found."`
		People   []Person  `json:"people" doc:"name, where, says; meets: when they are to be met, from and to in hours from the first dawn (0 to 72), and what."`
		Numerals *Numerals `json:"numerals" doc:"Pictures of the numerals: dir media/num- for media/num-0.png to -9 and -c (the colon), wide: each one's width by its height."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change the three days", func(t *Tx) (any, error) {
			if in.Off {
				t.P.Days = nil
				return map[string]any{"off": true}, nil
			}
			d := Days{Clock: true, Cards: true}
			if t.P.Days != nil {
				d = *t.P.Days
			}
			if in.Clock != nil {
				d.Clock = *in.Clock
			}
			if in.Cards != nil {
				d.Cards = *in.Cards
			}
			if in.Minutes != nil {
				if d.Minutes = *in.Minutes; d.Minutes != 0 && !(d.Minutes >= 12 && d.Minutes <= 240) {
					return nil, Errf("bad_argument", "a day takes 12 to 240 minutes, or 0")
				}
			}
			if in.Sound != nil {
				if d.Sound = *in.Sound; d.Sound != "" {
					var err error
					if d.Sound, err = bring(t.s.dir, d.Sound, NewID("dawn-"), 16<<20, map[string]string{".ogg": "OggS", ".wav": "RIFF"}); err != nil {
						return nil, err
					}
				}
			}
			if in.Home != nil {
				if *in.Home != "" {
					if s, err := t.Scene(*in.Home); err != nil || s.Zone == nil {
						return nil, Errf("not_found", "no area of the project's own %q", *in.Home)
					}
				}
				d.Home = *in.Home
			}
			if in.Masks != nil {
				d.Masks = in.Masks
			}
			if in.People != nil {
				d.People = in.People
			}
			if in.Numerals != nil {
				d.Numerals = in.Numerals
			}
			for _, x := range d.People {
				for _, m := range x.Meets {
					if !(m.From >= 0 && m.To > m.From && m.To <= 72) {
						return nil, Errf("bad_argument", "%s: a meeting is from and to in hours from the first dawn, 0 to 72", x.Name)
					}
				}
			}
			if len(d.Masks) > 24 || len(d.People) > 14 {
				return nil, Errf("limit", "at most 24 masks and 14 people")
			}
			for _, m := range d.Masks {
				if m.Name == "" || len(m.Name) > 40 || m.Item != "" && !itemRe.MatchString(m.Item) {
					return nil, Errf("bad_argument", "a mask has a name, and item is one of the game's by its name")
				}
			}
			t.P.Days = &d
			return d, nil
		})
	})
}
