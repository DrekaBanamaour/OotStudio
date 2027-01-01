package core

import (
	"bytes"
	"context"
	"image/png"
	"sort"
	"time"

	"ootstudio/internal/chart"
	"ootstudio/internal/geom"
)

// ChartOf gathers a scene's map and the part of the world it shows, measuring its actors where the engine can.
func ChartOf(ctx context.Context, e Engine, dir string, p *Project, s *Scene) (*chart.Area, ChartView, error) {
	models, _ := e.Models(ctx, ChartActors(s), func(string) {}) // (one it cannot measure is drawn by its name)
	a, err := ChartArea(dir, p, s, models)
	if err != nil {
		return nil, ChartView{}, err
	}
	v, ok := s.ChartFrame(a)
	if !ok {
		return nil, v, Errf("conflict", "there is no ground to draw a map of").WithHint("terrain_create, room_build or a shape makes ground")
	}
	return a, v, nil
}

func init() {
	op("minimap_draw", read, "Draws the map picture of an area of the project's own, as the pause map and the minimap show it: the ground Link can walk to from where he is set down, its water, cliffs, paths, buildings and trees, in the colours and pen of an old map. It is drawn from the scene as it is now.", func(ctx context.Context, c *Call, in struct {
		sceneRef
		Width int `json:"width" doc:"Pixels, 320 to 2000; 1280 when left out."`
	}) (any, error) {
		if in.Width == 0 {
			in.Width = 1280
		}
		if in.Width < 320 || in.Width > 2000 {
			return nil, Errf("bad_argument", "width is 320 to 2000 pixels")
		}
		p, s, dir, err := c.S.sceneCopy(in.Scene)
		if err != nil {
			return nil, err
		}
		ctx, stop := context.WithTimeout(ctx, 60*time.Second)
		defer stop()
		a, v, err := ChartOf(ctx, c.S.Engine, dir, p, s)
		if err != nil {
			return nil, err
		}
		var b bytes.Buffer
		if err := png.Encode(&b, DrawChart(s, a, v, in.Width)); err != nil {
			return nil, err
		}
		return Image{PNG: b.Bytes(), Info: map[string]any{"scene": s.ID, "view": v, "metresAcross": v.Depth * ChartAspect, "trees": len(a.Trees), "waters": len(a.Waters), "solids": len(a.Solids)}}, nil
	})
	op("minimap_update", 0, "Changes how an area's map picture is drawn: which part of the world it shows, which ground layers are paths, its colours, what is left out. Give only what changes. minimap_draw shows the result.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Show   *bool             `json:"show" doc:"false: the area has no map."`
		All    *bool             `json:"all" doc:"true: all its ground; false: only what Link can walk to."`
		Paths  *[]string         `json:"paths" doc:"Names of ground layers drawn as trodden paths; an empty list goes back to those named like one."`
		Margin *float64          `json:"margin" doc:"The empty edge round the area, 0.01 to 0.5 of its size."`
		View   *ChartView        `json:"view" doc:"The part of the world shown: its middle x and z, and depth, the metres from top to bottom. depth 0 fits it to the area again."`
		Colors map[string]string `json:"colors" doc:"land, warm (the land's second tone), path, cliff, water, tree, house, line: #rrggbb each, or an empty text for the usual one."`
		Hide   *[]string         `json:"hide" doc:"Ids of objects left out of the picture."`
	}) (any, error) {
		return c.S.Edit(c.By, "Change map picture", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			k := Chart{}
			if s.Chart != nil {
				k = *s.Chart
			}
			if in.Show != nil {
				k.Off = !*in.Show
			}
			if in.All != nil {
				k.All = *in.All
			}
			if in.Paths != nil {
				names := map[string]bool{}
				for _, o := range s.Objects {
					if o.Terrain != nil {
						for _, l := range o.Terrain.Layers {
							names[l.Name] = true
						}
					}
				}
				for _, n := range *in.Paths {
					if !names[n] {
						return nil, Errf("not_found", "no ground of the scene has a layer named %s", n)
					}
				}
				k.Paths = *in.Paths
			}
			if in.Margin != nil {
				if !(*in.Margin >= 0.01 && *in.Margin <= 0.5) {
					return nil, Errf("bad_argument", "margin is 0.01 to 0.5")
				}
				k.Margin = *in.Margin
			}
			if v := in.View; v != nil {
				if v.Depth == 0 {
					k.View = nil
				} else if !finite(Vec3{v.X, v.Z, v.Depth}) || v.Depth < 10 || v.Depth > 4000 {
					return nil, Errf("bad_argument", "a view shows 10 to 4000 metres")
				} else {
					k.View = v
				}
			}
			if in.Colors != nil {
				m := map[string]string{}
				for n, v := range k.Colors {
					m[n] = v
				}
				ink := chart.Parchment
				for n, v := range in.Colors {
					if inkOf(&ink, n) == nil {
						return nil, Errf("bad_argument", "a map has no colour named %s", n).WithHint("land, warm, path, cliff, water, tree, house, line")
					}
					if v == "" {
						delete(m, n)
						continue
					}
					if _, err := geom.Color(v); err != nil {
						return nil, Errf("bad_argument", "%s: %v", n, err)
					}
					m[n] = v
				}
				k.Colors = m
			}
			if in.Hide != nil {
				for _, id := range *in.Hide {
					if s.Object(id) == nil {
						return nil, Errf("not_found", "no object %s in the scene", id)
					}
				}
				k.Hide = append([]string{}, *in.Hide...)
				sort.Strings(k.Hide)
			}
			s.Chart = &k
			return map[string]any{"scene": s.ID, "chart": k}, nil
		})
	})
}

// sceneCopy is a copy of a scene and its project, for work that takes long.
func (s *Studio) sceneCopy(id string) (*Project, *Scene, string, error) {
	p, l, dir, err := s.Copy()
	if err != nil {
		return nil, nil, "", err
	}
	s.mu.Lock()
	open := s.active
	s.mu.Unlock()
	c, err := find(l, id, open)
	return p, c, dir, err
}
