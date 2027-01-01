package core

import (
	"context"

	"ootstudio/internal/geom"
)

// UILook is the project's own colours for the game's interface, part by part. Its shapes stay the game's. A part with no
// colour stays as the game has it.
type UILook struct {
	Off      bool    `json:"off,omitempty"`
	Menus    string  `json:"menus,omitempty"`    // the pause menu, equipment, items, options, save files, the title's menu
	Messages string  `json:"messages,omitempty"` // message windows, hints, the shop's card
	HUD      string  `json:"hud,omitempty"`      // what lies over the game: buttons, counters, timers, names of places
	Ocarina  string  `json:"ocarina,omitempty"`  // the ocarina's sheet and its parchment
	Maps     string  `json:"maps,omitempty"`     // the maps' frames and paper
	Text     string  `json:"text,omitempty"`     // the cream words of the coloured parts; a pale shade when left out
	Navi     string  `json:"navi,omitempty"`     // her glow, light and dust; a lock-on's red stays
	Light    float64 `json:"light,omitempty"`    // -0.6 darker to 1.5 lighter
}

// Any says whether a part has a colour.
func (u *UILook) Any() bool {
	return u != nil && !u.Off && u.Menus+u.Messages+u.HUD+u.Ocarina+u.Maps != ""
}

// Look says whether anything of it is coloured, Navi included.
func (u *UILook) Look() bool { return u.Any() || u != nil && !u.Off && u.Navi != "" }

func init() {
	op("ui_look_get", read, "The project's own colours for the game's menus, windows and HUD.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) { return map[string]any{"look": t.P.UI}, nil })
	})
	op("ui_look_update", 0, "Recolours the game's interface part by part and keeps its design: the browns, golds and creams of a part, its wood or parchment included, turn to the colour given; how dark each thing is stays. Hearts, magic, items, icons and warnings keep their colours. An empty colour gives a part back to the game. Seen at the next playtest's start.", func(_ context.Context, c *Call, in struct {
		Menus    *string  `json:"menus" doc:"#rrggbb: the pause menu, equipment, items, options, save files and the title's menu."`
		Messages *string  `json:"messages" doc:"#rrggbb: message windows, hints, the shop's card."`
		HUD      *string  `json:"hud" doc:"#rrggbb: buttons, counters, timers, places' names."`
		Ocarina  *string  `json:"ocarina" doc:"#rrggbb: the ocarina's sheet and parchment."`
		Maps     *string  `json:"maps" doc:"#rrggbb: the maps' frames and paper."`
		Text     *string  `json:"text" doc:"#rrggbb for the words of the coloured parts; empty: a pale shade of each part's colour."`
		Navi     *string  `json:"navi" doc:"#rrggbb: the glow, light and dust of Navi, e.g. #ffe070 for Tatl's. Her red on a lock-on stays. Empty: her own blue."`
		Light    *float64 `json:"light" doc:"-0.6 (darker) to 1.5 (lighter); 0 as the game."`
		Off      *bool    `json:"off" doc:"The game's own colours again; the settings are kept."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change the interface's colours", func(t *Tx) (any, error) {
			x := UILook{}
			if t.P.UI != nil {
				x = *t.P.UI
			}
			for _, v := range []struct{ to, from *string }{{&x.Menus, in.Menus}, {&x.Messages, in.Messages}, {&x.HUD, in.HUD}, {&x.Ocarina, in.Ocarina}, {&x.Maps, in.Maps}, {&x.Text, in.Text}, {&x.Navi, in.Navi}} {
				if v.from == nil {
					continue
				}
				if _, err := geom.Color(*v.from); err != nil && *v.from != "" {
					return nil, Errf("bad_argument", "%v", err)
				}
				*v.to = *v.from
			}
			if in.Light != nil {
				if x.Light = *in.Light; x.Light < -0.6 || x.Light > 1.5 {
					return nil, Errf("bad_argument", "light goes from -0.6 to 1.5")
				}
			}
			if in.Off != nil {
				x.Off = *in.Off
			}
			t.P.UI = &x
			return t.P.UI, nil
		})
	})
}
