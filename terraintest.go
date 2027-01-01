package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"ootstudio/internal/core"
)

// terrainTest answers with the running game what nothing else can: whether ground made here is drawn, whether Link
// stands on it, where the host map takes him away, and whether one of the game's own objects, moved here, is moved there. It makes a valley high above
// Kokiri Forest, starts the game in it and sets Link down across it; should he fall through one kind of collision, the
// next is tried. Nothing of the player's is changed: it plays from a copy of the save.
func terrainTest(root string, padsToo bool) bool {
	t := newTester(root, "terraintest")
	defer t.stop()
	say, do := t.say, t.do
	say("OOT Studio %s terrain test, %s", version, time.Now().Format(time.RFC3339))
	b, _ := json.Marshal(t.eng.Status())
	say("engine: %s", b)
	const host, up = "KokiriForest_Child", 260.0
	at := core.Vec3{0, up, 0}
	plants := t.plants()
	do("project_create", map[string]any{"name": "Terrain test"})
	do("map_export", map[string]any{"map": host, "wait": 1})
	t.job("map:" + host)
	if do("scene_create", map[string]any{"name": "Valley", "map": host, "spawn": at, "yaw": 0}) == nil {
		return false
	}
	g := do("terrain_create", map[string]any{"name": "Valley", "position": at, "size": []float64{96, 96}, "cell": 1})
	if g == nil {
		return false
	}
	t.valley(plants)
	do("terrain_settle", map[string]any{})
	// one of the game's own objects, 3 metres from where the game has it
	var sign string
	var was, now core.Vec3
	for _, m := range []string{"Signboard", "Kanban", "Pot", "Npc_Kokiri"} {
		r := do("placement_list", map[string]any{"match": m, "within": 5000, "layer": "dynamic", "limit": 30})
		for _, x := range list(r["placements"]) {
			p, _ := x.(map[string]any)
			q := list(p["position"])
			id, _ := p["id"].(string)
			if id == "" || len(q) != 3 {
				continue
			}
			for i := range was {
				was[i], _ = q[i].(float64)
			}
			sign, _ = p["actor"].(string)
			now = core.Vec3{was[0] + 2.5, was[1] + 0.6, was[2]} // (aside: raised alone, a pot would fall back to where it was)
			if do("placement_change", map[string]any{"ids": []string{id}, "position": now}) == nil {
				sign = ""
			}
			break
		}
		if sign != "" {
			break
		}
	}
	do("scene_validate", map[string]any{})
	if padsToo {
		if ways, _, _ := t.pads(up + 40); len(ways) > 0 {
			_ = t.eng.KeepWay(ways[0])
		}
	}
	solid, solids, moved, bounds := "NO", "not tried", "not tried", "nowhere tried"
	launch := func(title string) bool {
		say("")
		say("==== %s", title)
		if r := do("project_build", nil); r == nil || r["ok"] != true {
			d, _ := json.MarshalIndent(r["problems"], "     ", " ")
			say("     %.6000s", d)
			return false
		}
		if do("playtest_start", map[string]any{}) == nil {
			return false
		}
		if !t.inGame() {
			do("playtest_stop", nil)
			t.gameLog(60)
			return false
		}
		return true
	}
	check := func(n int) string {
		r := do("terrain_check", map[string]any{"points": n})
		if r == nil {
			return "NO, the check failed"
		}
		k, _ := r["result"].(map[string]any)
		h, _ := json.Marshal(r["holes"])
		say("     holes: %.1500s", h)
		return fmt.Sprintf("%s: %v of %v rays stopped; Link stood on %v of %v points, at most %v m from the ground drawn, and was taken away by the map at %d", map[bool]string{true: "YES", false: "NO"}[k["ok"] == true],
			k["stopped"], k["rays"], k["landed"], k["points"], k["worst"], len(list(k["taken"])))
	}
	var lost []core.Vec3
	var suspects []core.Placement
	if launch("the valley, its collision an exact mesh") {
		time.Sleep(2 * time.Second)
		do("game_screenshot", nil)
		do("game_press", map[string]any{"stick": "L", "x": 0, "y": 1, "frames": 60})
		time.Sleep(2 * time.Second)
		do("game_screenshot", nil)
		solid = check(24)
		say("     %s", solid)
		say("---- where the forest takes Link away")
		var grid []core.Vec3
		for x := -54.0; x <= 54; x += 18 {
			for z := -54.0; z <= 54; z += 18 {
				grid = append(grid, core.Vec3{x, up + 24, z})
			}
		}
		lost = t.lost(grid)
		bounds = fmt.Sprintf("%d of %d places over the valley", len(lost), len(grid))
		say("     taken away at %s: %v", bounds, lost)
		for i, p := range lost {
			if i == 3 {
				break
			}
			for _, y := range []float64{150, 200, 400, 600} {
				say("     %v at height %.0f: taken away %v", p, y, len(t.lost([]core.Vec3{{p[0], y, p[2]}})) > 0)
			}
		}
		suspects = t.over(host, lost)
		if sign != "" {
			moved = t.where(sign, was, now)
		}
		do("playtest_stop", nil)
		t.gameLog(20)
	}
	if len(lost) > 0 && len(suspects) > 0 {
		var ids []string
		for _, p := range suspects {
			ids = append(ids, p.ID)
		}
		do("placement_change", map[string]any{"ids": ids, "remove": true, "confirm": true})
		if launch("the same without what lies over those places") {
			left := t.lost(lost)
			bounds += fmt.Sprintf("; without %d objects of the forest's over them, still at %d of those", len(ids), len(left))
			say("     still taken away at %v", left)
			do("playtest_stop", nil)
			t.gameLog(20)
		}
		do("placement_change", map[string]any{"ids": ids, "remove": false})
	}
	do("terrain_resize", map[string]any{"solid": "solids"})
	if launch("the valley, its collision sloped solids") {
		time.Sleep(2 * time.Second)
		solids = check(8)
		say("     %s", solids)
		do("playtest_stop", nil)
		t.gameLog(20)
	}
	say("")
	say("RESULT  ground solid in the game, exact mesh: %s", solid)
	say("RESULT  ground solid in the game, sloped solids: %s", solids)
	say("RESULT  the forest takes Link away at %s", bounds)
	say("RESULT  one of the game's own objects moved (%s, 2.5 m aside): %s", sign, moved)
	say("RESULT  steps that failed: %d. Pictures of the game: %v", t.bad, t.pics)
	return strings.HasPrefix(solid, "YES")
}

// lost holds Link in the air at each place for a moment and gives those the map took him away from.
func (t *tester) lost(at []core.Vec3) (out []core.Vec3) {
	live := t.eng.Live()
	call := func(fn string, a any, to any) {
		ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		if v, err := live.Call(ctx, fn, a); err == nil && to != nil {
			b, _ := json.Marshal(v)
			_ = json.Unmarshal(b, to)
		}
	}
	type look struct {
		Mode   string `json:"mode"`
		Player *struct {
			Position *core.Vec3 `json:"position"`
			Life     float64    `json:"life"`
		} `json:"player"`
	}
	for _, p := range at {
		// (his own again first)
		for end := time.Now().Add(25 * time.Second); time.Now().Before(end); time.Sleep(300 * time.Millisecond) {
			var g look
			call("state", nil, &g)
			if g.Mode == "play" && g.Player != nil && g.Player.Life > 0 {
				break
			}
		}
		call("hold", map[string]any{"position": p}, nil)
		taken := false
		for i := 0; i < 8 && !taken; i++ {
			time.Sleep(200 * time.Millisecond)
			var g look
			call("state", nil, &g)
			taken = g.Mode != "" && g.Mode != "play" || i > 1 && g.Player != nil && g.Player.Position != nil && math.Hypot(g.Player.Position[0]-p[0], g.Player.Position[2]-p[2]) > 6
		}
		if taken {
			out = append(out, p)
			call("hold", map[string]any{"position": nil}, nil)
			time.Sleep(2500 * time.Millisecond)
			call("heal", nil, nil)
		}
		if !t.eng.Status().Playing {
			return
		}
	}
	call("hold", map[string]any{"position": nil}, nil)
	return
}

// over names what of the map's own, without a model to see, reaches over the places: an area of the game's is a box as
// large as its scale, or twice that.
func (t *tester) over(host string, at []core.Vec3) (out []core.Placement) {
	m := t.eng.MapIfReady(host)
	if m == nil {
		return nil
	}
	for _, p := range m.Placements {
		if _, seen := m.Models[p.Actor]; seen || strings.HasPrefix(p.Actor, "EftLoc") || strings.HasPrefix(p.Actor, "Player") {
			continue
		}
		a := -p.Rotation[1] * math.Pi / 180
		n, inside := 0, 0
		for _, q := range at {
			dx, dz := q[0]-p.Position[0], q[2]-p.Position[2]
			x, z := dx*math.Cos(a)+dz*math.Sin(a), -dx*math.Sin(a)+dz*math.Cos(a)
			if math.Abs(x) <= math.Max(1, math.Abs(p.Scale[0])) && math.Abs(z) <= math.Max(1, math.Abs(p.Scale[2])) {
				n++
				if math.Abs(q[1]-p.Position[1]) <= math.Abs(p.Scale[1]) {
					inside++
				}
			}
		}
		if n > 0 {
			t.say("     over %d of them (%d in height too): %s at %.0f, size %.1f, turned %.0f", n, inside, p.Actor, p.Position, p.Scale, p.Rotation[1])
			if len(out) < 40 {
				out = append(out, p)
			}
		}
	}
	return
}

// where says whether an object of the game's is at its new place in the running game.
func (t *tester) where(actor string, was, now core.Vec3) string {
	t.do("game_go", map[string]any{"position": core.Vec3{was[0] + 1.5, was[1] + 0.5, was[2] + 1.5}})
	time.Sleep(6 * time.Second)
	r := t.do("game_actors", map[string]any{"match": actor, "within": 12, "limit": 20})
	t.do("game_screenshot", nil)
	near := math.Inf(1)
	for _, x := range list(r["actors"]) {
		m, _ := x.(map[string]any)
		p := list(m["position"])
		if len(p) != 3 {
			continue
		}
		d := 0.0
		for i := range p {
			v, _ := p[i].(float64)
			if i != 1 { // (it settles on the ground there)
				d += (v - now[i]) * (v - now[i])
			}
		}
		near = math.Min(near, math.Sqrt(d))
	}
	switch {
	case near < 1:
		return "yes"
	case math.IsInf(near, 1):
		return "NO, the game names none near"
	}
	return fmt.Sprintf("NO, the nearest is %.1f m from its new place", near)
}

func list(v any) []any { l, _ := v.([]any); return l }

// plants are game objects to scatter over a test's ground, those the player's game has.
func (t *tester) plants() (out []string) {
	for _, n := range []string{"Land_Kakariko_Tree_GenericBroadleaf_A_01", "Land_HrlField_Tree_A_01", "Land_Kokiri_Rock_A_01"} {
		if r := t.do("asset_search", map[string]any{"type": "actors", "match": n, "limit": 1}); r != nil && len(list(r["items"])) > 0 {
			out = append(out, n)
		}
	}
	return
}

// valley shapes the open scene's ground: hills, a mountain, a river bed, rock where it is steep, a path, trees.
func (t *tester) valley(plants []string) {
	for _, f := range []map[string]any{
		{"kind": "hills", "height": 4, "radius": 26, "roughness": 0.4, "seed": 3},
		{"kind": "mountain", "at": []float64{0, 32}, "radius": 22, "height": 16, "roughness": 0.6, "seed": 5},
		{"kind": "river", "points": [][]float64{{-46, 6}, {-14, 12}, {16, 8}, {46, 14}}, "radius": 4, "height": 2.5, "seed": 2},
	} {
		t.do("terrain_form", f)
	}
	t.do("terrain_sculpt", map[string]any{"tool": "smooth", "points": [][]float64{{0, 0}}, "radius": 8, "strength": 1})
	t.do("terrain_fill", map[string]any{"layer": 2, "minSlope": 34})
	t.do("terrain_paint", map[string]any{"layer": 1, "points": [][]float64{{0, -40}, {2, -20}, {-1, 0}}, "radius": 3, "strength": 0.9})
	if len(plants) > 0 {
		t.do("terrain_scatter", map[string]any{"actors": plants, "count": 14, "spacing": 7, "maxSlope": 22, "seed": 4, "trunk": 0.8})
	}
}
