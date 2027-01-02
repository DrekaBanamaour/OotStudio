package core

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg" // (the kinds a map comes as)
	_ "image/png"
	"os"
	"path/filepath"
)

// WorldWidth and WorldHeight are the size of the game's map of the world: a picture of the project's has the same shape.
const WorldWidth, WorldHeight = 4608, 3360

func init() {
	op("world_map_set", 0, "The project's own map of the world, in the place of the game's on the map page: a picture 4608 by 3360 (or of that shape), .png or .jpg, and where on it the names of the project's areas stand. The game writes the names itself; its own places are taken off. off brings the game's map back.", func(_ context.Context, c *Call, in struct {
		Off     bool                  `json:"off"`
		Picture string                `json:"picture" doc:"A .png or .jpg on this PC, or one the project has (media/...)."`
		OfGame  *bool                 `json:"ofGame" doc:"It has parts of the game's own pictures in it: it plays here, and no mod is exported with it."`
		Places  map[string][2]float64 `json:"places" doc:"By scene: where the middle of its name stands, across and down, 0 to 1 from the top left. Under the drawing of the place looks right. Areas without one are not on the map."`
		Compass *[2]float64           `json:"compass" doc:"The middle of the compass, 0 to 1."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change the world map", func(t *Tx) (any, error) {
			if in.Off {
				t.P.World = nil
				return map[string]any{"off": true}, nil
			}
			w := WorldMap{}
			if t.P.World != nil {
				w = *t.P.World
			}
			if in.Picture != "" {
				f, err := bring(t.s.dir, in.Picture, NewID("world-"), 64<<20, map[string]string{".png": "\x89PNG", ".jpg": "\xff\xd8\xff"})
				if err != nil {
					return nil, err
				}
				b, err := os.ReadFile(filepath.Join(t.s.dir, "files", filepath.FromSlash(f)))
				if err != nil {
					return nil, err
				}
				i, _, err := image.DecodeConfig(bytes.NewReader(b))
				if err != nil {
					return nil, Errf("bad_argument", "the picture cannot be read: %v", err)
				}
				if r := float64(i.Width) * WorldHeight / float64(i.Height) / WorldWidth; i.Width < 512 || i.Width > 9216 || !(r > .99 && r < 1.01) {
					return nil, Errf("bad_argument", "the game's map is %d by %d, and this is %d by %d", WorldWidth, WorldHeight, i.Width, i.Height)
				}
				w.Picture = f
			}
			if in.OfGame != nil {
				w.OfGame = *in.OfGame
			}
			if in.Places != nil {
				w.Places = in.Places
			}
			if in.Compass != nil {
				w.Compass = in.Compass
			}
			if w.Picture == "" {
				return nil, Errf("bad_argument", "a map has a picture")
			}
			on := func(p [2]float64) bool { return p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1 }
			if w.Compass != nil && !on(*w.Compass) {
				return nil, Errf("bad_argument", "the compass is off the map")
			}
			for id, p := range w.Places {
				if _, err := t.Scene(id); err != nil {
					return nil, err
				}
				if !on(p) {
					return nil, Errf("bad_argument", "%s is off the map: 0 to 1 across and down", id)
				}
			}
			t.P.World = &w
			return w, nil
		})
	})
}
