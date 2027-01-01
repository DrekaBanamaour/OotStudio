package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/longshot"
)

// tester runs operations of the studio one after another, in a project of its own, and writes what came of each to a
// report in data/<name>.
type tester struct {
	dir  string
	out  io.Writer
	eng  *longshot.Adapter
	st   *core.Studio
	bad  int
	stop func()
	pics []string
}

func newTester(root, name string) *tester {
	t := &tester{dir: filepath.Join(root, name), eng: longshot.New(root)}
	t.alone()
	_ = os.RemoveAll(t.dir)
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		die(err)
	}
	f, err := os.Create(filepath.Join(t.dir, "report.txt"))
	if err != nil {
		die(err)
	}
	t.stop, t.out = func() { f.Close() }, io.MultiWriter(f, os.Stdout)
	if t.st, err = core.NewStudio(t.dir, t.eng); err != nil {
		die(err)
	}
	return t
}

func (t *tester) say(s string, a ...any) { fmt.Fprintf(t.out, s+"\r\n", a...) }

// do runs an operation; what it answers is said, cut to a line, and given back; nil when it failed.
func (t *tester) do(name string, args any) map[string]any {
	b, _ := json.Marshal(args)
	at := time.Now()
	v, err := t.st.Do(context.Background(), "test", name, b)
	took := time.Since(at).Seconds()
	if err != nil {
		t.bad++
		t.say("FAIL %-20s %6.1fs  %v", name, took, err)
		if e := core.AsError(err); e.Details != nil {
			d, _ := json.Marshal(e.Details)
			t.say("     %.1500s", d)
		}
		return nil
	}
	if i, ok := v.(core.Image); ok {
		n := fmt.Sprintf("picture-%d.png", len(t.pics)+1)
		_ = os.WriteFile(filepath.Join(t.dir, n), i.PNG, 0o644)
		t.pics = append(t.pics, n)
		t.say("ok   %-20s %6.1fs  %s", name, took, n)
		return map[string]any{"ok": true}
	}
	r, _ := json.Marshal(v)
	t.say("ok   %-20s %6.1fs  %.700s", name, took, r)
	m := map[string]any{}
	_ = json.Unmarshal(r, &m)
	return m
}

// job waits for a job and says how it goes.
func (t *tester) job(id string) bool {
	for {
		j, err := t.st.Jobs.Wait(context.Background(), id, 20*time.Second)
		if err != nil {
			return false
		}
		if n := len(j.Lines); n > 0 {
			t.say("     %s", j.Lines[n-1])
		}
		if j.State != "running" {
			if j.Error != nil {
				t.bad++
				t.say("FAIL %s: %v", id, j.Error)
			}
			return j.State == "done"
		}
	}
}

// inGame waits until the game that was started is in the scene.
func (t *tester) inGame() bool {
	last, end, shot, since := "", time.Now().Add(8*time.Minute), false, time.Now()
	for time.Now().Before(end) {
		time.Sleep(2 * time.Second)
		x := t.eng.Status()
		if p := fmt.Sprintf("playing %v, live %v, %s", x.Playing, x.Live, x.Phase); p != last {
			last, since = p, time.Now()
			t.say("     %s", p)
		}
		if x.Live && strings.HasPrefix(x.Phase, "loading") && time.Since(since) > 150*time.Second { // (it hangs)
			break
		}
		if strings.HasPrefix(x.Phase, "settling") && !shot { // (Link held at the spawn: what is drawn there, solid or not)
			shot = true
			time.Sleep(3 * time.Second)
			t.do("game_screenshot", nil)
		}
		if !x.Playing || strings.HasPrefix(x.Phase, "in scene") || strings.HasPrefix(x.Phase, "failed") || strings.Contains(x.Phase, "mod is stopped") {
			break
		}
	}
	x := t.eng.Status()
	if !strings.HasPrefix(x.Phase, "in scene") {
		t.bad++
		t.say("FAIL the game did not get to the scene: %s", x.Phase)
	}
	return x.Live && strings.HasPrefix(x.Phase, "in scene")
}

func (t *tester) gameLog(n int) {
	t.say("---- what the game says of the project")
	for _, l := range t.eng.Live().Log(2000) {
		if strings.Contains(l, "oot-studio/") || strings.Contains(l, "content") || strings.Contains(l, "OotStudio") || strings.Contains(l, "[error]") {
			t.say("%.700s", l)
		}
	}
	t.say("---- the end of the game's log")
	for _, l := range t.eng.Live().Log(n) {
		t.say("%.400s", l)
	}
}

// selftest runs what the studio needs of Longshot, step by step, with a small scene of its own. It plays from the
// studio's copy of the profile, as every playtest does.
func selftest(root string, play bool) {
	t := newTester(root, "selftest")
	defer t.stop()
	eng, say, do := t.eng, t.say, t.do
	say("OOT Studio %s self-test, %s", version, time.Now().Format(time.RFC3339))
	s, _ := json.Marshal(eng.Status())
	say("engine: %s", s)
	const host = "KokiriForest_Child"
	if do("asset_search", map[string]any{"type": "actors", "match": "Enemy_", "limit": 12}) == nil {
		say("nothing more can be tried without the game's library")
		return
	}
	do("asset_search", map[string]any{"type": "maps", "limit": 200})
	for _, w := range []string{"light", "fog", "sky", "env"} {
		do("data_files", map[string]any{"contains": w, "limit": 25})
	}
	do("project_create", map[string]any{"name": "Self test"})
	do("map_export", map[string]any{"map": host, "wait": 1})
	t.job("map:" + host)
	do("map_info", map[string]any{"map": host})
	do("scene_create", map[string]any{"name": "Sky room", "map": host, "spawn": []float64{0, 300, 3}, "yaw": 180})
	do("room_build", map[string]any{"name": "Room", "position": []float64{0, 300, 0}, "size": []float64{12, 5, 12}, "floorMaterial": "tiles", "wallMaterial": "stone-brick", "doors": []any{map[string]any{"wall": "south"}}})
	do("object_create_many", map[string]any{"objects": []any{
		map[string]any{"kind": "shape", "shape": "stairs", "size": []float64{3, 1.2, 2.4}, "material": "cobble", "position": []float64{0, 300, -3.6}},
		map[string]any{"kind": "shape", "shape": "cylinder", "size": []float64{0.8, 5, 0.8}, "material": "plaster", "position": []float64{-4, 300, -4}},
		map[string]any{"kind": "shape", "shape": "sphere", "size": []float64{1, 1, 1}, "material": "metal", "position": []float64{4, 300, -4}},
		map[string]any{"kind": "collision", "size": []float64{1, 2, 1}, "position": []float64{4, 300, 0}},
	}})
	b := do("project_build", nil)
	if b == nil || b["ok"] != true {
		play = false
	}
	if play {
		if do("playtest_start", nil) != nil {
			if t.inGame() {
				time.Sleep(2 * time.Second)
				do("playtest_status", nil)
				do("game_state", nil)
				do("game_screenshot", nil)
				for _, r := range [][2][]float64{{{0, 302, 3}, {0, 296, 3}}, {{0, 301, 0}, {-10, 301, 0}}, {{4, 304, 0}, {4, 296, 0}}, {{0, 303, -3.6}, {0, 298, -3.6}}} {
					do("game_ray", map[string]any{"from": r[0], "to": r[1]})
				}
				do("game_actors", map[string]any{"within": 40, "limit": 12})
				do("game_settings", map[string]any{"match": "fog"})
				do("environment_set", map[string]any{"hour": 20})
				do("game_setting_set", map[string]any{"key": "clock_hour", "value": 20})
				do("game_press", map[string]any{"stick": "L", "x": 0, "y": 1, "frames": 60})
				time.Sleep(2 * time.Second)
				do("game_state", nil)
				do("game_screenshot", nil)
			}
			do("playtest_stop", nil)
			t.gameLog(150)
		}
	}
	if t.bad == 0 {
		say("Everything asked for worked.")
	} else {
		say("%d steps failed.", t.bad)
	}
}
