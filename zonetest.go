package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/longshot"
)

// zoneTest answers with the running game whether it loads a map that is none of its own: a valley in a zone of the
// project's, with doors from Kokiri Forest and back. It starts the game in the valley, sets Link down across it, sends
// him out through its door and in again through the forest's; should the game not take the map as it is written, the
// next way of writing it is tried. Nothing of the player's is changed: it plays from a copy of the save.
func zoneTest(root string, partsToo bool) bool {
	t := newTester(root, "zonetest")
	defer t.stop()
	say, do := t.say, t.do
	say("OOT Studio %s zone test, %s", version, time.Now().Format(time.RFC3339))
	b, _ := json.Marshal(t.eng.Status())
	say("engine: %s", b)
	const host, hostStart = "KokiriForest_Child", "LostWoodBridge_FrontOfHyruleField"
	plants := t.plants()
	do("project_create", map[string]any{"name": "Zone test"})
	z := do("zone_create", map[string]any{"name": "Valley", "like": host, "yaw": 0})
	if z == nil {
		return false
	}
	own, _ := z["map"].(string)
	if do("terrain_create", map[string]any{"name": "Valley", "position": core.Vec3{0, 0, 0}, "size": []float64{96, 96}, "cell": 1}) == nil {
		return false
	}
	t.valley(plants)
	ground := func(x, z float64) float64 {
		h := 0.0
		if l := list(do("terrain_height", map[string]any{"points": [][]float64{{x, z}}})["points"]); len(l) == 1 {
			p, _ := l[0].(map[string]any)
			h, _ = p["height"].(float64)
		}
		return h
	}
	do("object_create_many", map[string]any{"objects": []any{
		map[string]any{"kind": "shape", "shape": "wedge", "name": "Ramp", "size": []float64{4, 2, 6}, "material": "planks", "position": []float64{10, ground(10, -10), -10}},
		map[string]any{"kind": "shape", "shape": "cylinder", "name": "Pillar", "size": []float64{1.5, 5, 1.5}, "material": "stone-brick", "position": []float64{-8, ground(-8, -6), -6}},
	}})
	do("terrain_settle", map[string]any{})
	gate := do("object_create", map[string]any{"kind": "arrival", "name": "Gate", "position": []float64{0, ground(0, -36) + 0.1, -36}})
	out := core.Vec3{0, ground(0, -47), -47} // (past where the check sets him down)
	do("object_create", map[string]any{"kind": "warp", "name": "To the forest", "size": []float64{6, 5, 1}, "position": out, "warp": map[string]any{"map": host, "arrival": hostStart}})
	// (the way in: a scene the forest hosts, its door beside where the bridge sets Link down)
	do("scene_create", map[string]any{"name": "Forest side", "map": host})
	in := core.Vec3{-120, 114.7, -38.4}
	do("object_create", map[string]any{"kind": "warp", "name": "To the valley", "size": []float64{2, 4, 2}, "position": in, "warp": map[string]any{"scene": z["id"], "arrival": gate["id"]}})
	do("scene_update", map[string]any{"scene": z["id"], "start": true})
	do("scene_open", map[string]any{"scene": z["id"]})
	do("scene_validate", map[string]any{})

	live := t.eng.Live()
	type look struct {
		Mode   string  `json:"mode"`
		Map    string  `json:"map"`
		Phase  string  `json:"phase"`
		Error  *string `json:"error"`
		Player *struct {
			Position *core.Vec3 `json:"position"`
			OnGround *bool      `json:"onGround"`
		} `json:"player"`
	}
	state := func() (g look) {
		ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
		defer stop()
		if v, err := live.Call(ctx, "state", nil); err == nil {
			b, _ := json.Marshal(v)
			_ = json.Unmarshal(b, &g)
		}
		return
	}
	// arrives waits for Link to be in play in a map, and says where
	arrives := func(m string, near core.Vec3, within time.Duration) string {
		last := ""
		for end := time.Now().Add(within); time.Now().Before(end) && t.eng.Status().Playing; time.Sleep(time.Second) {
			g := state()
			if l := fmt.Sprintf("%s, %s", g.Map, g.Mode); l != last {
				last = l
				say("     in %s", l)
			}
			if g.Map == m && g.Mode == "play" && g.Player != nil && g.Player.Position != nil {
				time.Sleep(3 * time.Second)
				if g = state(); g.Map != m || g.Player == nil || g.Player.Position == nil {
					continue
				}
				p := *g.Player.Position
				do("game_screenshot", nil)
				d := math.Hypot(p[0]-near[0], p[2]-near[2])
				return fmt.Sprintf("%s: Link is in %s at %.1f, %.1f m from where he should arrive", map[bool]string{true: "YES", false: "NO"}[d < 8], m, p, d)
			}
		}
		return "NO, he did not get to " + m + " (" + last + ")"
	}
	loads, stands, leaves, enters, how := "NO", "not tried", "not tried", "not tried", "none"
	parts := "all"
	if partsToo {
		var good []string
		good, parts = t.zoneParts()
		t.eng.OnlyZoneParts(good)
	}
	for i, w := range longshot.ZoneWays {
		say("")
		say("==== way %d: %s", i+1, w.Name)
		if err := t.eng.KeepZoneWay(w); err != nil {
			say("     %v", err)
		}
		r := do("project_build", nil)
		if r == nil || r["ok"] != true {
			d, _ := json.MarshalIndent(r["problems"], "     ", " ")
			say("     %.6000s", d)
			break
		}
		if do("playtest_start", map[string]any{}) == nil {
			break
		}
		there := t.inGame()
		g := state()
		b, _ := json.Marshal(g)
		say("     the game says: %s", b)
		there = there && g.Map == own
		if there {
			loads, how = "YES, "+own, w.Name
			time.Sleep(2 * time.Second)
			do("game_screenshot", nil)
			do("game_press", map[string]any{"stick": "L", "x": 0, "y": 1, "frames": 90})
			time.Sleep(3 * time.Second)
			do("game_screenshot", nil)
			do("game_actors", map[string]any{"within": 60, "limit": 40})
			if r := do("terrain_check", map[string]any{"points": 24}); r != nil {
				k, _ := r["result"].(map[string]any)
				h, _ := json.Marshal(r["holes"])
				say("     holes: %.1200s", h)
				stands = fmt.Sprintf("%s: %v of %v rays stopped; Link stood on %v of %v points, at most %v m from the ground drawn, and was taken away %d times", map[bool]string{true: "YES", false: "NO"}[k["ok"] == true],
					k["stopped"], k["rays"], k["landed"], k["points"], k["worst"], len(list(k["taken"])))
			}
			do("game_ray", map[string]any{"from": []float64{10, ground(10, -10) + 8, -11}, "to": []float64{10, ground(10, -10) - 3, -11}})
			do("game_go", map[string]any{"position": core.Vec3{0, ground(0, -30) + 0.2, -30}})
			time.Sleep(2 * time.Second)
			do("game_screenshot", nil)
			say("---- out through the valley's door")
			do("game_go", map[string]any{"position": core.Vec3{out[0], out[1] + 0.3, out[2]}})
			leaves = arrives(host, core.Vec3{-126.5, 114.7, -38.4}, 100*time.Second)
			say("     %s", leaves)
			if strings.HasPrefix(leaves, "YES") {
				say("---- in through the forest's")
				do("game_go", map[string]any{"position": core.Vec3{in[0], in[1] + 0.3, in[2]}})
				enters = arrives(own, core.Vec3{0, 0, -36}, 100*time.Second)
				say("     %s", enters)
			}
		}
		do("playtest_stop", nil)
		t.gameLog(120)
		if there {
			break
		}
		if i == len(longshot.ZoneWays)-1 {
			_ = t.eng.KeepZoneWay(longshot.ZoneWays[0])
		}
		time.Sleep(3 * time.Second)
	}
	say("")
	say("RESULT  the game loads a map of the project's own: %s", loads)
	say("RESULT  the parts the game starts with: %s", parts)
	say("RESULT  written as: %s", how)
	say("RESULT  its ground is solid: %s", stands)
	say("RESULT  its door leads out to the game's map: %s", leaves)
	say("RESULT  a door in the game's map leads in: %s", enters)
	say("RESULT  steps that failed: %d. Pictures of the game: %v", t.bad, t.pics)
	return strings.HasPrefix(loads, "YES")
}

// zoneParts starts the game with what a zone adds to it, a part more each time, and gives the parts it starts with; of a
// list it does not take, narrower forms are tried, to find what of it that is.
func (t *tester) zoneParts() (good []string, said string) {
	defer t.eng.OnlyZoneParts(nil)
	var told []string
	try := func(on ...string) bool {
		name := "the scenes alone"
		if len(on) > 0 {
			name = strings.Join(on, " + ")
		}
		t.say("")
		t.say("==== starts with: %s", name)
		t.eng.OnlyZoneParts(append([]string{}, on...))
		if t.do("playtest_start", map[string]any{}) == nil {
			told = append(told, "NOT TRIED "+name)
			return false
		}
		begun, last, ok, waits := time.Now(), "", false, 0
		for time.Since(begun) < 120*time.Second && !ok {
			time.Sleep(time.Second)
			x := t.eng.Status()
			if strings.Contains(x.Phase, "press Close") && waits < 1200 { // (the time does not run while it waits for the player)
				begun, waits = begun.Add(time.Second), waits+1
			}
			if p := fmt.Sprintf("playing %v, live %v, %s", x.Playing, x.Live, x.Phase); p != last {
				last = p
				t.say("     %4.0f s  %s", time.Since(begun).Seconds(), p)
			}
			if !x.Playing {
				break
			}
			ok = x.Live && !strings.HasPrefix(x.Phase, "loading") && !strings.HasPrefix(x.Phase, "starting") && !strings.HasPrefix(x.Phase, "waiting for the game") && x.Phase != ""
		}
		word := map[bool]string{true: "STARTS", false: "DOES NOT START"}[ok]
		if !ok && strings.Contains(strings.Join(t.eng.Live().Log(200), "\n"), "already running for the profile") || !ok && t.eng.CrashWindow() {
			word = "NOT TRIED (another playtest or a window of Longshot was in the way)"
			longshot.EndLeftPlaytests()
		}
		t.say("     %s after %.0f s", word, time.Since(begun).Seconds())
		told = append(told, word+" "+name)
		if !ok {
			t.gameLog(40)
			t.eng.EndNow() // (a game that hangs answers no request to close)
		}
		t.do("playtest_stop", nil)
		time.Sleep(3 * time.Second)
		return ok
	}
	defer func() {
		t.say("")
		for _, l := range told {
			t.say("RESULT  %s", l)
		}
		said = strings.Join(good, " + ")
	}()
	with := func(p string) []string { return append(append([]string{}, good...), p) }
	// more adds a part, or the first of its narrower forms that starts
	more := func(p string, forms ...string) {
		for _, f := range append([]string{p}, forms...) {
			if try(with(f)...) {
				if !strings.HasSuffix(f, "rewritten") && !strings.HasSuffix(f, "copy") {
					good = append(good, f)
				}
				return
			}
		}
	}
	// (the lists were seen to start together, on 31 December 2026)
	if try("map list", "starts", "areas") {
		good = []string{"map list", "starts", "areas"}
	} else {
		more("map list", "map list rewritten", "map list copy")
		more("starts", "starts base", "starts add-on", "starts rewritten")
		more("areas", "areas base", "areas add-on", "areas rewritten")
	}
	more("events")
	if try(with("map files")...) {
		good = append(good, "map files")
		more("placements")
		return good, ""
	}
	for _, f := range []string{"map settings", "map scene", "map solids"} {
		more(f)
	}
	return good, ""
}
