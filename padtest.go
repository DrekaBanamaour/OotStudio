package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/longshot"
)

// Objects of the game's that stand on their own and hold Link, most plainly made first: which of them bring a body of
// their own when made anew is what the test asks.
var bases = []string{"Obj_Graveyard_Ground_A_01", "Obj_Goron_Carpet_A_01", "Obj_Kokiri_Bed_A_01", "Obj_Kakariko_Bed_A_01", "Obj_TimeTemple_MasterSwordBase_A_01",
	"Obj_Kokiri_MessageBoard_A_01", "Obj_LakeHrl_StoneTablet_A_01", "Obj_Graveyard_Monument_A_01", "Obj_Dream_Battle_StoneMonument_A_01", "Obj_InsideGanonCastle_ElevatedFloor_A_01",
	"Obj_InsideTheDekuTree_FallingFloor_A_02", "Obj_InsideTheDekuTree_ElevatorLiftLim_A_01", "Obj_HrlField_DrawBridge_A_01", "Obj_ShadowTemple_GimmickFloor_A_01", "Obj_RedIce_A_01"}

type padResult struct {
	pad   longshot.Pad
	alive bool
	hits  int
	kind  string
	note  string
	stood string
}

// pads hangs small squares in the air, each made solid in another way, and asks the running game which are. It gives
// the ways that hold a mesh, best first, and what else holds.
func (t *tester) pads(up float64) (ways []longshot.Way, solids, box bool) {
	t.say("")
	t.say("==== which ways make a thing solid in the running game")
	ctx := context.Background()
	const hurdle = "Obj_LonLon_Obstacle_A_01"
	bodies, err := t.eng.Bodies(ctx, append([]string{hurdle}, bases...))
	if err != nil {
		t.say("FAIL how the game's objects are made solid was not read: %v", err)
	}
	for _, n := range append([]string{hurdle}, bases...) {
		if b := bodies[n]; b != nil {
			t.say("     %.900s", b)
		}
	}
	nav := []string{"NavMeshObjectRef"}
	both := []int{0, 1}
	core0 := []longshot.Way{
		{Name: "Longshot's own box", From: hurdle, Kind: "box", Layer: "dynamic"},
		{Name: "hurdle, box", From: hurdle, Shapes: both, Kind: "box", Auto: both, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, box, no navigation", From: hurdle, Shapes: both, Kind: "box", Auto: both, Remove: nav, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, mesh", From: hurdle, Shapes: []int{1}, Kind: "mesh", Specks: both, Remove: nav, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, mesh, bounds", From: hurdle, Shapes: []int{1}, Kind: "mesh", Specks: both, Auto: both, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, mesh alone", From: hurdle, Shapes: []int{1}, Kind: "mesh", Specks: []int{0}, Clear: []string{"ControllerSetPath/ShapeNamePathAry/1/FilePath/Box"}, Auto: both, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, solids", From: hurdle, Shapes: []int{1}, Kind: "polytope", Specks: both, Remove: nav, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, solids alone", From: hurdle, Shapes: []int{1}, Kind: "polytope", Specks: []int{0}, Clear: []string{"ControllerSetPath/ShapeNamePathAry/1/FilePath/Box"}, Auto: both, Blank: true, Layer: "dynamic"},
		{Name: "hurdle, mesh, fixed list", From: hurdle, Shapes: []int{1}, Kind: "mesh", Specks: both, Auto: both, Blank: true, Layer: "static"},
	}
	var all []longshot.Pad
	for i, w := range core0 {
		all = append(all, longshot.Pad{ID: fmt.Sprintf("Pad%d", i+1), Way: w, At: core.Vec3{float64(i-4) * 6, up, 0}})
	}
	for i, n := range []int{1, 3, 5, 7} { // (the same made while the game runs)
		all = append(all, longshot.Pad{ID: fmt.Sprintf("PadL%d", i+1), Way: core0[n], At: core.Vec3{0, up, 14}, Live: true})
	}
	other := ""
	var held []longshot.Pad
	for _, n := range bases {
		b := bodies[n]
		if b == nil || b.MeshShape() < 0 {
			continue
		}
		k := b.MeshShape()
		if other == "" {
			other = b.Shapes[k].Mesh[0]
		}
		w := longshot.Way{Name: n, From: n, Shapes: []int{k}, Kind: "mesh", Layer: "dynamic"}
		if b.Shapes[k].Auto {
			w.Auto = []int{k}
		}
		held = append(held, longshot.Pad{ID: fmt.Sprintf("PadB%d", len(held)+1), Way: w, At: core.Vec3{0, up, 14}, Live: true})
	}
	if other != "" {
		w := core0[4]
		w.Name = "hurdle, a mesh of the game's (" + other + ")"
		all = append(all, longshot.Pad{ID: "PadO1", Way: w, At: core.Vec3{0, up, 14}, Live: true, Other: other})
	}
	all = append(all, held...)
	res := map[string]*padResult{}
	left := all
	for run := 0; run < 4 && len(left) > 0; run++ {
		t.eng.Probe(left)
		ok := t.do("playtest_start", map[string]any{}) != nil && t.inGame()
		if ok {
			left, ok = t.ask(left, res, up)
		}
		if !t.eng.Status().Playing {
			t.say("     the game ended by itself or was closed: %v", t.eng.Status().LastExit)
		}
		t.gameLog(20)
		t.do("playtest_stop", nil)
		if !ok {
			// (made of too much that is new: the copies of other objects are left out, then what is placed one by one)
			var fewer []longshot.Pad
			for _, p := range left {
				if run == 0 && p.Way.From == hurdle || run == 1 && p.Way.From == hurdle && p.Way.Clear == nil && p.Way.Layer != "static" || run == 2 && p.ID == "Pad1" {
					fewer = append(fewer, p)
				}
			}
			left = fewer
		}
	}
	t.eng.Probe(nil)
	t.say("")
	t.say("---- what held")
	for _, p := range all {
		r := res[p.ID]
		if r == nil {
			t.say("  not asked  %-6s %s", p.ID, p.Way.Name)
			continue
		}
		how := "placed"
		if p.Live {
			how = "made live"
		}
		t.say("  %-9s  %-6s %s (%s): there %v, rays stopped %d of 5 %s %s %s", map[bool]string{true: "SOLID", false: "no"}[r.hits >= 4], p.ID, p.Way.Name, how, r.alive, r.hits, r.kind, r.stood, r.note)
		if r.hits < 4 || p.Other != "" {
			continue
		}
		switch p.Way.Kind {
		case "mesh":
			ways = append(ways, p.Way)
		case "polytope":
			solids = true
		default:
			box = true
		}
	}
	return ways, solids, box
}

// ask goes over the pads in the running game; it gives those that were not come to, should the game stop.
func (t *tester) ask(l []longshot.Pad, res map[string]*padResult, up float64) (rest []longshot.Pad, made bool) {
	live := t.eng.Live()
	call := func(fn string, a any) map[string]any {
		ctx, stop := context.WithTimeout(context.Background(), 25*time.Second)
		defer stop()
		v, err := live.Call(ctx, fn, a)
		if err != nil {
			return map[string]any{"error": err.Error()}
		}
		b, _ := json.Marshal(v)
		m := map[string]any{}
		_ = json.Unmarshal(b, &m)
		return m
	}
	call("hold", map[string]any{"position": core.Vec3{0, up + 5, 6}})
	time.Sleep(12 * time.Second)
	there := map[string]bool{}
	seen := call("actors", map[string]any{"match": "Pad", "within": 120, "limit": 200})
	for _, x := range list(seen["actors"]) {
		m, _ := x.(map[string]any)
		n, _ := m["actor"].(string)
		there[n[strings.LastIndex(n, "_")+1:]] = true
	}
	t.say("     pads there: %d %v", len(there), seen["error"])
	t.do("game_screenshot", nil)
	if len(there) == 0 {
		t.say("     the game made nothing of the project: it refused something in it")
		call("hold", map[string]any{"position": nil})
		return l, false
	}
	for i, p := range l {
		r := &padResult{pad: p, alive: there[p.ID]}
		res[p.ID] = r
		if p.Live {
			m := call("spawn", map[string]any{"actor": ":" + p.ID, "position": p.At})
			key, _ := m["key"].(string)
			r.alive = key != ""
			if !r.alive {
				r.note = fmt.Sprint(m["note"], m["error"])
			}
			time.Sleep(1500 * time.Millisecond)
		}
		// (away from the middle, where a shrunken box may be)
		for _, d := range [][2]float64{{0.7, 0.6}, {-0.8, 0.5}, {0.6, -0.9}, {-1.4, -1.3}, {1.5, 1.2}} {
			m := call("ray", map[string]any{"from": core.Vec3{p.At[0] + d[0], up + 1.5, p.At[2] + d[1]}, "to": core.Vec3{p.At[0] + d[0], up - 1.2, p.At[2] + d[1]}})
			if m["hit"] == true {
				r.hits++
				r.kind = fmt.Sprint(m["kind"])
				if q := list(m["position"]); len(q) == 3 {
					y, _ := q[1].(float64)
					r.kind += fmt.Sprintf(" at %+.2f m", y-up)
				}
			} else if m["error"] != nil {
				r.note = fmt.Sprint(m["error"])
			}
		}
		if r.hits >= 4 {
			call("movePlayer", map[string]any{"position": core.Vec3{p.At[0] + 0.7, up + 0.3, p.At[2] + 0.6}})
			time.Sleep(1500 * time.Millisecond)
			s, _ := call("state", nil)["player"].(map[string]any)
			if q := list(s["position"]); len(q) == 3 {
				y, _ := q[1].(float64)
				r.stood = fmt.Sprintf("Link stands %v at %+.2f m", s["onGround"], y-up)
			}
			call("hold", map[string]any{"position": core.Vec3{0, up + 5, 6}})
			time.Sleep(300 * time.Millisecond)
		}
		if p.Live {
			call("clearSpawned", nil)
			time.Sleep(700 * time.Millisecond)
		}
		t.say("     %s %s: there %v, rays stopped %d of 5 %s %s %s", p.ID, p.Way.Name, r.alive, r.hits, r.kind, r.stood, r.note)
		if !t.eng.Status().Playing {
			r.note += " THE GAME STOPPED HERE"
			return l[i+1:], true
		}
	}
	call("hold", map[string]any{"position": nil})
	return nil, true
}
