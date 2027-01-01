package core

import (
	"image"
	"math"
	"regexp"
	"strings"

	"ootstudio/internal/chart"
	"ootstudio/internal/geom"
)

// Chart is how an area's map picture is drawn: what the pause map and the minimap show of a zone. The picture itself is
// drawn from the scene each time, so it is never out of date.
type Chart struct {
	Off    bool              `json:"off,omitempty"`    // the area has no map
	All    bool              `json:"all,omitempty"`    // all its ground, not only what Link can walk to
	Paths  []string          `json:"paths,omitempty"`  // the ground's layers drawn as trodden paths; none: those named like one
	Margin float64           `json:"margin,omitempty"` // the empty edge round it, a share of its size; 0: a small one
	Colors map[string]string `json:"colors,omitempty"` // land, warm, path, cliff, water, tree, house, line: #rrggbb
	View   *ChartView        `json:"view,omitempty"`   // the part of the world shown; none: what fits the area
	Hide   []string          `json:"hide,omitempty"`   // objects left out of it
}

// ChartView is the part of the world a map shows.
type ChartView struct {
	X     float64 `json:"x"`
	Z     float64 `json:"z"`
	Depth float64 `json:"depth"` // metres from its top to its bottom
}

var (
	rockRe  = regexp.MustCompile(`(?i)rock|cliff|stone|crag|boulder`)
	farRe   = regexp.MustCompile(`(?i)far(mountain|model|_)|mountain|cloud|sky|snow_a|_far`)
	waterRe = regexp.MustCompile(`(?i)water|river|pond|lake`)
	treeRe  = regexp.MustCompile(`(?i)tree|_palm`)
	pathRe  = regexp.MustCompile(`(?i)path|road|dirt|soil|gravel|sand|trail|pav`)
	thinRe  = regexp.MustCompile(`(?i)grass|flower|plant|bush|fern|vine|enemy|npc|light|effect|area`)
)

// ChartAspect is a map picture's width over its height.
const ChartAspect = 2000.0 / 1440

// ChartArea gathers what is on a scene's map. models are the measured boxes of its actors, by name; one that is not
// there is taken for a small thing, or a tree of an ordinary size.
func ChartArea(dir string, p *Project, s *Scene, models map[string]ModelInfo) (*chart.Area, error) {
	c := Chart{}
	if s.Chart != nil {
		c = *s.Chart
	}
	a := &chart.Area{All: c.All}
	if s.Spawn.Set {
		a.Seeds = append(a.Seeds, chart.P{s.Spawn.Position[0], s.Spawn.Position[2]})
	}
	// (the view round an area is none of its map: hills and mountains past its land, what hangs in the sky)
	lo, hi, landed := Vec3{}, Vec3{}, false
	for _, o := range s.Objects {
		if o.Kind != KindTerrain || o.Terrain == nil || o.Terrain.Far() {
			continue
		}
		f, err := LoadTerrain(dir, o.Terrain)
		if err != nil {
			return nil, err
		}
		x, z := f.SizeX()/2, f.SizeZ()/2
		a, b := Vec3{o.Position[0] - x, o.Position[1] + o.Terrain.Low, o.Position[2] - z}, Vec3{o.Position[0] + x, o.Position[1] + o.Terrain.High, o.Position[2] + z}
		if !landed {
			lo, hi, landed = a, b, true
		}
		for k := range a {
			lo[k], hi[k] = math.Min(lo[k], a[k]), math.Max(hi[k], b[k])
		}
	}
	afar := func(l, h [3]float64) bool { // (what of it is over the land: less than half its own width and depth)
		if !landed {
			return false
		}
		part := 1.0
		for _, k := range [2]int{0, 2} {
			if w := h[k] - l[k]; w > 0 {
				part *= math.Max(0, math.Min(h[k], hi[k])-math.Max(l[k], lo[k])) / w
			}
		}
		return part < 0.5 || l[1] > hi[1]+40
	}
	for _, o := range s.Objects {
		at := chart.P{o.Position[0], o.Position[2]}
		if has(c.Hide, o.ID) {
			continue
		}
		switch o.Kind {
		case KindArrival, KindWarp, KindTrigger:
			a.Seeds = append(a.Seeds, at)
		case KindTerrain:
			if o.Terrain.Far() {
				continue
			}
			f, err := LoadTerrain(dir, o.Terrain)
			if err != nil {
				return nil, err
			}
			g := chart.Ground{Low: chart.P{at[0] - f.SizeX()/2, at[1] - f.SizeZ()/2}, High: chart.P{at[0] + f.SizeX()/2, at[1] + f.SizeZ()/2}}
			g.Height = func(x, z float64) (float64, bool) {
				h, ok := f.Height(x-at[0], z-at[1])
				return h + o.Position[1], ok
			}
			trod := []int{}
			for i, l := range o.Terrain.Layers {
				if len(c.Paths) == 0 && i > 0 && (pathRe.MatchString(l.Name) || pathRe.MatchString(l.Texture)) || has(c.Paths, l.Name) {
					trod = append(trod, i)
				}
			}
			if len(trod) > 0 {
				g.Path = func(x, z float64) float64 {
					w := 0.0
					for _, i := range trod {
						w += f.Weight(i, x-at[0], z-at[1])
					}
					return w
				}
			}
			a.Grounds = append(a.Grounds, g)
		case KindShape, KindMesh:
			m, err := objectMesh(dir, p, o)
			if err != nil {
				return nil, err
			}
			var t chart.Solid
			for i := 0; i+2 < len(m.I); i += 3 {
				var q [3][3]float64
				for k := range q {
					v := m.V[m.I[i+k]].P
					for n := range v {
						v[n] *= o.Scale[n]
					}
					v = geom.Rotate(geom.V3(o.Rotation), v)
					q[k] = [3]float64{v[0] + o.Position[0], v[1] + o.Position[1], v[2] + o.Position[2]}
				}
				t.Triangles = append(t.Triangles, q)
			}
			l, h := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			for _, q := range t.Triangles {
				for _, v := range q {
					for n := range v {
						l[n], h[n] = math.Min(l[n], v[n]), math.Max(h[n], v[n])
					}
				}
			}
			if !afar(l, h) {
				a.Solids = append(a.Solids, t)
			}
		case KindActor:
			i, known := models[o.Actor]
			known = known && i.Low != nil && i.High != nil
			lo, hi := Vec3{-0.5, 0, -0.5}, Vec3{0.5, 1, 0.5}
			if known {
				lo, hi = *i.Low, *i.High
			}
			w, d := (hi[0]-lo[0])*o.Scale[0], (hi[2]-lo[2])*o.Scale[2]
			mid := geom.Rotate(geom.V3(o.Rotation), geom.V3{(lo[0] + hi[0]) / 2 * o.Scale[0], 0, (lo[2] + hi[2]) / 2 * o.Scale[2]})
			middle := chart.P{at[0] + mid[0], at[1] + mid[2]}
			switch {
			case waterRe.MatchString(o.Actor) && known && (hi[1]-lo[1])*o.Scale[1] < 0.25*math.Max(w, d):
				a.Waters = append(a.Waters, chart.Water{Middle: middle, Size: chart.P{w, d}, Yaw: o.Rotation[1], Level: o.Position[1] + hi[1]*o.Scale[1]})
			case treeRe.MatchString(o.Actor):
				r := 3 * math.Max(o.Scale[0], o.Scale[2])
				if known {
					r = (w + d) / 4 * 0.85 // (a crown's box reaches to its longest twigs)
				}
				a.Trees = append(a.Trees, chart.Tree{At: middle, Radius: math.Min(r, 60)})
			case known && w >= 3 && d >= 3 && !thinRe.MatchString(o.Actor) && !farRe.MatchString(o.Actor):
				// (a building or a great rock, by its box)
				top := o.Position[1] + hi[1]*o.Scale[1]
				var q [4][3]float64
				for k, e := range [4][2]float64{{lo[0], lo[2]}, {hi[0], lo[2]}, {hi[0], hi[2]}, {lo[0], hi[2]}} {
					v := geom.Rotate(geom.V3{0, o.Rotation[1], 0}, geom.V3{e[0] * o.Scale[0], 0, e[1] * o.Scale[2]})
					q[k] = [3]float64{at[0] + v[0], top, at[1] + v[2]}
				}
				a.Solids = append(a.Solids, chart.Solid{Triangles: [][3][3]float64{{q[0], q[1], q[2]}, {q[0], q[2], q[3]}}, Rock: rockRe.MatchString(o.Actor)})
			}
		}
	}
	return a, nil
}

// objectMesh is a studio object's shape, before its scale and place.
func objectMesh(dir string, p *Project, o *Object) (*geom.Mesh, error) {
	if o.Kind == KindMesh {
		m := p.Mesh(o.Mesh)
		if m == nil {
			return nil, Errf("not_found", "%s uses a model the project does not have", o.ID)
		}
		return readMesh(dir, m.File)
	}
	return geom.Shape(o.Shape, geom.V3(o.Size), 1)
}

// ChartFrame is the part of the world a scene's map shows; false when there is nothing to show.
func (s *Scene) ChartFrame(a *chart.Area) (ChartView, bool) {
	m := 0.06
	if s.Chart != nil {
		if s.Chart.View != nil {
			return *s.Chart.View, true
		}
		if s.Chart.Margin > 0 {
			m = s.Chart.Margin
		}
	}
	x, z, d, ok := a.Extent(ChartAspect, m)
	r := func(v float64) float64 { return math.Round(v*100) / 100 }
	return ChartView{r(x), r(z), r(math.Max(d, 30))}, ok // (a tiny room would fill it, and Link's mark the room)
}

// ChartInk is the colours a scene's map is drawn in.
func (s *Scene) ChartInk() chart.Ink {
	k := chart.Parchment
	if s.Chart == nil {
		return k
	}
	for n, v := range s.Chart.Colors {
		if c, err := geom.Color(v); err == nil {
			if at := inkOf(&k, n); at != nil {
				*at = c
			}
		}
	}
	return k
}

func inkOf(k *chart.Ink, name string) *[3]float64 {
	return map[string]*[3]float64{"land": &k.Land, "warm": &k.Warm, "path": &k.Path, "cliff": &k.Cliff, "water": &k.Water, "tree": &k.Tree, "house": &k.House, "line": &k.Line}[strings.ToLower(name)]
}

// ChartActors are the actors of a scene whose size its map needs.
func ChartActors(s *Scene) []string {
	l, seen := []string{}, map[string]bool{}
	for _, o := range s.Objects {
		if o.Kind == KindActor && !seen[o.Actor] && !thinRe.MatchString(o.Actor) {
			seen[o.Actor] = true
			l = append(l, o.Actor)
		}
	}
	return l
}

// DrawChart draws a scene's map, that many pixels wide.
func DrawChart(s *Scene, a *chart.Area, v ChartView, width int) *image.NRGBA {
	return a.Draw(chart.View{X: v.X, Z: v.Z, Depth: v.Depth, W: width, H: int(math.Round(float64(width) / ChartAspect))}, s.ChartInk())
}
