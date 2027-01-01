package core

import (
	"context"
	"path/filepath"
	"strings"
	"time"
)

func (c *Call) live() (LiveLink, error) {
	l := c.S.Engine.Live()
	if l == nil || !l.Connected() {
		return nil, Errf("not_playing", "no running game answers").WithHint("playtest_start, then playtest_status until live is true")
	}
	return l, nil
}

func buildDir(dir string) string { return filepath.Join(dir, "build", "mod") }

func init() {
	op("scene_validate", read, "Looks for mistakes before a build: a spawn over nothing, objects inside each other, actors the game does not have, warps to scenes that are off, objects with no floor.", func(ctx context.Context, c *Call, in sceneRef) (any, error) {
		p, _, _, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		s, err := c.scene(in.Scene)
		if err != nil {
			return nil, err
		}
		pr := Validate(p, s)
		names := map[string]bool{}
		for _, o := range s.Objects {
			if o.Kind == KindActor && !names[o.Actor] {
				names[o.Actor] = true
				r, err := c.S.Engine.SearchAssets(ctx, AssetQuery{Type: "actors", Query: o.Actor, Limit: 500})
				if err != nil {
					pr = append(pr, Problem{"warning", "the actors' names were not checked: " + err.Error(), ""})
					break
				}
				ok := false
				for _, i := range r.Items {
					ok = ok || i["name"] == o.Actor
				}
				if !ok {
					pr = append(pr, Problem{"error", "the game has no actor " + o.Actor, o.ID})
				}
			}
		}
		n := 0
		for _, x := range pr {
			if x.Severity == "error" {
				n++
			}
		}
		return map[string]any{"ok": n == 0, "problems": pr}, nil
	})
	op("viewport_screenshot", read, "A picture of a scene as the editor's viewport draws it, from a point or framing the whole scene. Needs an editor window open; needs no running game.", func(_ context.Context, c *Call, in struct {
		sceneRef
		From    *Vec3 `json:"from" doc:"The eye; left out, a high three-quarter view of the scene's objects."`
		To      *Vec3 `json:"to" doc:"What it looks at."`
		HostMap *bool `json:"hostMap" doc:"Draw the host map too; true when left out."`
	}) (any, error) {
		s, err := c.scene(in.Scene)
		if err != nil {
			return nil, err
		}
		b, err := c.S.ViewShot(map[string]any{"scene": s.ID, "from": in.From, "to": in.To, "hostMap": in.HostMap}, 25*time.Second)
		if err != nil {
			return nil, err
		}
		return Image{b, map[string]any{"scene": s.ID}}, nil
	})
	op("project_build", 0, "Compiles the project into a mod the engine loads and runs the engine's own checker over it. Says what was made and every problem.", func(ctx context.Context, c *Call, _ none) (any, error) {
		p, sc, dir, err := c.S.settled(ctx)
		if err != nil {
			return nil, err
		}
		return c.S.Engine.Build(ctx, p, sc, buildDir(dir), false)
	})
	op("project_export", 0, "Builds the project for others and packs it as one file the engine's launcher installs, without the studio's own live link. No file of the game's is in it.", func(ctx context.Context, c *Call, _ none) (any, error) {
		p, sc, dir, err := c.S.settled(ctx)
		if err != nil {
			return nil, err
		}
		return c.S.Engine.Package(ctx, p, sc, filepath.Join(dir, "build", "release"), filepath.Join(dir, "build", filepath.Base(p.ID)+"-"+p.Version+".lsmod"))
	})
	op("playtest_start", 0, "Builds the project and starts the game straight in a scene, at its spawn. It plays from a copy of the player's save, never the real one. Answers once the game is starting: playtest_status says when it is in the scene.", func(ctx context.Context, c *Call, in struct {
		sceneRef
		Fullscreen bool `json:"fullscreen"`
		Title      bool `json:"title" doc:"Stops at the title screen instead, to see the project's own."`
		FullAccess bool `json:"fullAccess" doc:"Lets game_run use the camera, HUD, animations, map, sound and effects too, not only what the project itself uses."`
	}) (any, error) {
		p, sc, dir, err := c.S.settled(ctx)
		if err != nil {
			return nil, err
		}
		s, err := c.scene(in.Scene)
		if err != nil {
			return nil, err
		}
		if !s.Enabled {
			return nil, Errf("not_enabled", "%s is left out of builds", s.ID).WithHint("scene_update enabled: true")
		}
		if err := c.S.Engine.PlayStart(ctx, p, sc, buildDir(dir), s.ID, PlayOptions{Windowed: !in.Fullscreen, FullAccess: in.FullAccess, Title: in.Title}); err != nil {
			return nil, err
		}
		return map[string]any{"starting": s.ID, "next": "playtest_status"}, nil
	})
	op("playtest_status", read, "Whether the game runs, answers and is in the scene, its frame rate and map; waits up to wait seconds for it to be in the scene.", func(ctx context.Context, c *Call, in struct {
		Wait float64 `json:"wait" doc:"0 to 50."`
	}) (any, error) {
		end := time.Now().Add(time.Duration(min(50, max(0, in.Wait)) * float64(time.Second)))
		for {
			st := c.S.Engine.Status()
			m := map[string]any{"playing": st.Playing, "live": st.Live, "phase": st.Phase, "lastExit": st.LastExit}
			if st.Live {
				if g, err := c.S.Engine.Live().Status(ctx); err == nil {
					m["game"] = g
				}
			}
			if !st.Playing || strings.HasPrefix(st.Phase, "in scene") || time.Now().After(end) || ctx.Err() != nil {
				return m, nil
			}
			time.Sleep(500 * time.Millisecond)
		}
	})
	op("playtest_apply", 0, "Builds again while the game runs and brings what can follow at once into it (spawn, environment, warps). needsRestart says when objects or solids changed, which the game reads only as it starts; restart: true starts it again there.", func(ctx context.Context, c *Call, in struct {
		sceneRef
		Restart bool `json:"restart"`
	}) (any, error) {
		p, sc, dir, err := c.S.settled(ctx)
		if err != nil {
			return nil, err
		}
		s, err := c.scene(in.Scene)
		if err != nil {
			return nil, err
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		r, err := c.S.Engine.Build(ctx, p, sc, buildDir(dir), false)
		if err != nil {
			return nil, err
		}
		if !r.OK {
			return r, nil
		}
		out := map[string]any{"build": r, "needsRestart": r.Changed && !in.Restart}
		if in.Restart {
			_, err = l.Request(ctx, "relaunch", nil)
			out["restarting"] = err == nil
			return out, err
		}
		out["applied"], err = l.Call(ctx, "goScene", map[string]any{"scene": s.ID, "stay": true})
		return out, err
	})
	op("playtest_stop", 0, "Closes the running game and goes back to editing.", func(ctx context.Context, c *Call, _ none) (any, error) {
		return map[string]any{"stopped": true}, c.S.Engine.PlayStop(ctx)
	})

	// ---- the running game ----
	op("game_state", read, "The running game now: map, age, hour, Link's position, health and whether he stands on something, the camera, and the current scene.", func(ctx context.Context, c *Call, _ none) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "state", nil)
	})
	op("game_screenshot", read, "A picture of the running game.", func(ctx context.Context, c *Call, _ none) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		b, err := l.Screenshot(ctx)
		if err != nil {
			return nil, err
		}
		return Image{PNG: b}, nil
	})
	op("game_actors", read, "The actors alive in the running game, nearest first: name, position, health.", func(ctx context.Context, c *Call, in struct {
		Match  string  `json:"match"`
		Within float64 `json:"within" doc:"Metres from Link; 30 when left out."`
		Limit  int     `json:"limit" doc:"50 when left out."`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "actors", in)
	})
	op("game_log", read, "The last lines of the running (or last) game's log and of the studio's part in it.", func(_ context.Context, c *Call, in struct {
		Lines int `json:"lines" doc:"60 when left out."`
	}) (any, error) {
		if in.Lines <= 0 {
			in.Lines = 60
		}
		return map[string]any{"lines": c.S.Engine.Live().Log(min(in.Lines, 1000))}, nil
	})
	op("game_go", 0, "Takes Link to a scene's spawn in the running game, or to a point of the map he is in.", func(ctx context.Context, c *Call, in struct {
		Scene    string   `json:"scene"`
		Position *Vec3    `json:"position"`
		Yaw      *float64 `json:"yaw"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		if (in.Scene == "") == (in.Position == nil) {
			return nil, Errf("bad_argument", "scene or position")
		}
		if in.Position != nil {
			return l.Call(ctx, "movePlayer", map[string]any{"position": in.Position, "yaw": in.Yaw})
		}
		return l.Call(ctx, "goScene", map[string]any{"scene": in.Scene})
	})
	op("game_spawn", 0, "Makes an actor appear in the running game, to try it before placing it; it is not kept. Answers with its key.", func(ctx context.Context, c *Call, in struct {
		Actor    string  `json:"actor" req:"1"`
		Position Vec3    `json:"position" req:"1"`
		Yaw      float64 `json:"yaw"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "spawn", in)
	})
	op("game_clear_spawned", 0, "Takes away every actor game_spawn made.", func(ctx context.Context, c *Call, _ none) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "clearSpawned", nil)
	})
	op("game_ray", read, "Casts a ray against the running game's real collision: what it hits, where, and what kind of thing. Checks that a floor or wall is solid.", func(ctx context.Context, c *Call, in struct {
		From Vec3 `json:"from" req:"1"`
		To   Vec3 `json:"to" req:"1"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "ray", in)
	})
	op("game_press", 0, "Holds controller buttons in the running game for some frames (A, B, L+R...), or a stick, to try things out.", func(ctx context.Context, c *Call, in struct {
		Buttons string  `json:"buttons" doc:"Such as A or L+R."`
		Stick   string  `json:"stick" enum:"L,R"`
		X       float64 `json:"x" doc:"-1 to 1"`
		Y       float64 `json:"y" doc:"-1 to 1"`
		Frames  int     `json:"frames" doc:"12 when left out."`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		if in.Frames <= 0 {
			in.Frames = 12
		}
		if in.Stick != "" {
			return l.Request(ctx, "stick", map[string]any{"stick": in.Stick, "x": in.X, "y": in.Y, "frames": in.Frames})
		}
		return l.Request(ctx, "press", map[string]any{"buttons": in.Buttons, "frames": in.Frames})
	})
	op("game_settings", read, "The running game's own settings (picture, fog, clock...): key, value, range. The keys environment_set takes.", func(ctx context.Context, c *Call, in struct {
		Match string `json:"match"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		r, err := l.Request(ctx, "option_get", nil)
		if err != nil {
			return nil, err
		}
		out := []any{}
		list, _ := r["options"].([]any)
		for _, o := range list {
			m, _ := o.(map[string]any)
			k, _ := m["key"].(string)
			n, _ := m["name"].(string)
			if in.Match == "" || matches(in.Match, k) || matches(in.Match, n) {
				out = append(out, m)
			}
		}
		return map[string]any{"settings": out}, nil
	})
	op("game_setting_set", 0, "Sets one of the running game's settings, in the playtest's own profile.", func(ctx context.Context, c *Call, in struct {
		Key   string  `json:"key" req:"1"`
		Value float64 `json:"value" req:"1"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Request(ctx, "option_set", map[string]any{"name": in.Key, "value": in.Value})
	})
}

// Validate finds what a scene's own data can tell is wrong.
func Validate(p *Project, s *Scene) []Problem {
	out := []Problem{}
	add := func(sev, msg, id string) { out = append(out, Problem{sev, msg, id}) }
	type box struct {
		o      *Object
		lo, hi Vec3
	}
	var solid []box
	seen := map[string]string{}
	for _, o := range s.Objects {
		lo, hi := ObjectBounds(p, o)
		if o.Kind != KindActor && o.Kind != KindWarp && o.Kind != KindTrigger && (o.Kind == KindCollision || o.Collision != "none") {
			solid = append(solid, box{o, lo, hi})
		}
		if o.Kind != KindActor {
			k := o.Kind + o.Shape + o.Mesh + string(jsonOf([]Vec3{o.Position, o.Rotation, o.Scale, o.Size}))
			if x := seen[k]; x != "" {
				add("warning", o.Name+" is exactly where "+x+" is", o.ID)
			}
			seen[k] = o.Name
		}
		if o.Kind == KindWarp && o.Warp != nil && o.Warp.Scene == s.ID && !s.Spawn.Set {
			add("warning", "a warp leads to this scene, which has no spawn: Link goes to the map's entrance", o.ID)
		}
	}
	under := func(q Vec3, within float64) bool {
		for _, b := range solid {
			if q[0] >= b.lo[0] && q[0] <= b.hi[0] && q[2] >= b.lo[2] && q[2] <= b.hi[2] && b.lo[1] <= q[1]+0.5 && b.hi[1] >= q[1]-within {
				return true
			}
		}
		return false
	}
	if len(solid) > 0 {
		// (only where the scene has solids of its own: elsewhere the host map's ground, which is not known here, may do)
		if s.Spawn.Set && !under(s.Spawn.Position, 3) {
			add("warning", "no solid of the scene is under the spawn: right only when the host map's own ground is", "")
		}
	}
	if s.Spawn.Set {
		for _, b := range solid {
			q, in := Vec3{s.Spawn.Position[0], s.Spawn.Position[1] + 0.9, s.Spawn.Position[2]}, true
			for k := range q {
				in = in && q[k] > b.lo[k] && q[k] < b.hi[k]
			}
			if in && b.o.Kind == KindShape && b.o.Shape == "box" && b.o.Rotation == (Vec3{}) {
				add("error", "the spawn is inside "+b.o.Name, b.o.ID)
			}
		}
	} else if len(s.Objects) > 0 {
		add("warning", "the scene has no spawn: a playtest starts at the map's entrance", "")
	}
	return out
}
