package longshot

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"ootstudio/internal/core"
)

// storyAsks are the permissions story.ts uses beside those every script of the studio has.
var storyAsks = []string{"input.read", "input.write", "camera.write", "ui.hud", "audio", "storage", "actors.animate", "actors.remove", "actors.spawn", "items.read", "items.grant"}

var objectID = regexp.MustCompile(`^o[0-9a-f]{10}$`)

// rtPart is something of an object as it stands in the map: an actor by the name the engine finds it by.
type rtPart struct {
	Actor    string    `json:"actor"`
	Position core.Vec3 `json:"position"`
	Rotation core.Vec3 `json:"rotation"`
}

// rtThing is an object events name.
type rtThing struct {
	Map    string     `json:"map"`
	At     core.Vec3  `json:"at"`
	Yaw    float64    `json:"yaw"`
	Size   *core.Vec3 `json:"size,omitempty"` // a trigger box's
	Parts  []rtPart   `json:"parts,omitempty"`
	Hidden bool       `json:"hidden,omitempty"` // not there until an event brings it
}

// talk is a text in the game's own window: the event that says it.
type talk struct {
	Event string `json:"event"`
	Label string `json:"label"`
	Text  string `json:"text"`
	Yes   string `json:"yes,omitempty"` // a question: its two answers
	No    string `json:"no,omitempty"`
}

var marked = regexp.MustCompile(`\{(?:red|gold):([^{}]*)\}`)

// says is the event that shows a text in the game's own window, made once; with yes and no it is a question. {red:word} is
// in the colour the game gives the words that matter.
func (c *compiler) says(text, yes, no string) (string, error) {
	n := "Dm_SY_StudioTalk_" + short([]byte(c.p.ID), []byte(text+yes+no))[:10]
	if c.known["talk "+n] {
		return n, nil
	}
	c.known["talk "+n] = true
	t := strings.NewReplacer("{", "{{", "}", "}}", "\x01", "{color:highlight}", "\x02", "{/color}").Replace(marked.ReplaceAllString(text, "\x01$1\x02"))
	c.talks = append(c.talks, talk{n, "T" + n[len(n)-10:], t, yes, no})
	if err := c.row("EventSetting", map[string]any{"op": "add", "key": n, "from": goEvent, "set": map[string]any{"/FlowchartFileName": "Work/Event/EventFlow/" + n + ".evfc"}}); err != nil {
		return n, err
	}
	return n, c.row("GameAnalyzedEventInfo", map[string]any{"op": "add", "key": n, "from": goEvent})
}

type rtStep struct {
	*core.Step
	Go   string `json:"go,omitempty"`   // a warp's event
	Talk string `json:"talk,omitempty"` // the event that says a text in the game's own window
	Own  bool   `json:"own,omitempty"`  // it comes with a cutscene's film
}

type rtFrom struct {
	At  core.Vec3 `json:"at"`
	Yaw float64   `json:"yaw"`
}

type rtCutscene struct {
	From *rtFrom `json:"from,omitempty"` // it plays wherever Link stands: where its points have him stand
	*core.Cutscene
	Cues []rtStep `json:"cues"`
	Reel string   `json:"reel,omitempty"` // the film's tracks, as film.ts reads them
}

type rtEvent struct {
	*core.Happening
	Do []rtStep `json:"do"`
}

type rtStory struct {
	Cutscenes []rtCutscene       `json:"cutscenes,omitempty"`
	Events    []rtEvent          `json:"events,omitempty"`
	Things    map[string]rtThing `json:"things,omitempty"`
}

func (r *rtStory) any() bool { return r != nil && len(r.Events)+len(r.Cutscenes) > 0 }

// eachStep goes through every step of the project's events and cutscenes that are built.
func eachStep(p *core.Project, f func(x *core.Step)) {
	for _, e := range p.Events {
		if !e.Off {
			for _, x := range e.Do {
				f(x)
			}
		}
	}
	for _, c := range p.Cutscenes {
		for _, x := range c.Cues {
			f(x)
		}
	}
}

// looseThings are the objects events name: what they are made of is kept.
func looseThings(p *core.Project) map[string]bool {
	out := map[string]bool{}
	eachStep(p, func(x *core.Step) {
		if x.Who != "" {
			out[x.Who] = true
		}
	})
	for _, e := range p.Events {
		for _, id := range e.On.Objects {
			out[id] = true
		}
	}
	return out
}

// story makes the events and cutscenes as the runtime plays them, and says what of them cannot work.
func (c *compiler) story(p *core.Project, on map[string]*core.Scene) *rtStory {
	out := &rtStory{Things: map[string]rtThing{}}
	if len(p.Events)+len(p.Cutscenes) == 0 {
		return out
	}
	hidden := map[string]bool{}
	eachStep(p, func(x *core.Step) {
		if x.Kind == "appear" {
			hidden[x.Who] = true
		}
	})
	thing := func(whose, scene, id string) {
		if _, ok := out.Things[id]; ok || id == "" {
			return
		}
		s := on[scene]
		if s == nil {
			return
		}
		o := s.Object(id)
		if o == nil {
			if objectID.MatchString(id) {
				c.problem("error", "", "%s names an object that is gone from %s", whose, s.Name)
			}
			return // (one of the game's characters, by name)
		}
		t := rtThing{Map: s.Map, At: round(o.Position), Yaw: o.Rotation[1], Parts: c.parts[id], Hidden: hidden[id]}
		if o.Kind == core.KindTrigger {
			t.Size = &core.Vec3{o.Size[0] * o.Scale[0], o.Size[1] * o.Scale[1], o.Size[2] * o.Scale[2]}
		}
		out.Things[id] = t
	}
	steps := func(whose, scene string, l []*core.Step) []rtStep {
		r := []rtStep{}
		for i, x := range l {
			s := rtStep{Step: x}
			thing(whose, scene, x.Who)
			switch {
			case x.Kind == "warp" && x.Warp != nil:
				to := on[x.Warp.Scene]
				if x.Warp.Scene != "" && to == nil {
					c.problem("error", "", "%s, step %d: leads to %s, which is not built", whose, i+1, x.Warp.Scene)
					continue
				}
				var err error
				if s.Go, err = c.way(x.Warp, to); err != nil {
					c.problem("error", "", "%s, step %d: %v", whose, i+1, err)
				}
			case x.Kind == "sound":
				if _, err := os.Stat(filepath.Join(c.dir, "files", filepath.FromSlash(path.Clean(x.File)))); err != nil {
					c.problem("error", "", "%s, step %d: the sound %s is gone from the project", whose, i+1, x.File)
				}
			case x.Kind == "text" && x.Box == "game":
				t := x.Text
				if x.Speaker != "" {
					t = x.Speaker + ": " + t
				}
				n, err := c.says(t, "", "")
				if err != nil {
					c.problem("error", "", "%s, step %d: %v", whose, i+1, err)
				}
				s.Talk = n
			}
			r = append(r, s)
		}
		return r
	}
	for _, x := range p.Cutscenes {
		whose := "the cutscene " + x.Name
		if on[x.Scene] == nil {
			c.problem("warning", "", "%s plays in a scene that is not built: left out", whose)
			continue
		}
		reel, own := "", []*core.Step(nil)
		if x.Film != "" {
			var err error
			if reel, own, err = c.reel(x); err != nil {
				c.problem("error", "", "%s: its film: %v", whose, err)
				continue
			}
		} else if len(x.Keys) == 0 {
			c.problem("warning", "", "%s has no camera key: it is seen from the game's own camera", whose)
		}
		var from *rtFrom
		if x.Around {
			s := on[x.Scene].Spawn
			from = &rtFrom{s.Position, s.Yaw}
		}
		out.Cutscenes = append(out.Cutscenes, rtCutscene{from, x, withOwn(steps(whose, x.Scene, x.Cues), own), reel})
	}
	for _, e := range p.Events {
		if e.Off {
			continue
		}
		whose := "the event " + e.Name
		if e.Scene != "" && on[e.Scene] == nil {
			c.problem("warning", "", "%s is in a scene that is not built: left out", whose)
			continue
		}
		empty := ""
		switch o := e.On; o.Kind {
		case "area", "check":
			if o.Object == "" {
				empty = "has no object to wait at"
			}
		case "defeat":
			if len(o.Objects) == 0 && o.Actor == "" {
				empty = "names no enemy to beat"
			}
		case "flag":
			if o.Flag == "" {
				empty = "names no flag"
			}
		case "item":
			if o.Item == "" {
				empty = "names no item"
			}
		case "song":
			if o.Song == "" {
				empty = "names no song"
			}
		}
		if empty != "" {
			c.problem("warning", "", "%s %s: nothing sets it off", whose, empty)
		}
		if len(e.Do) == 0 {
			c.problem("warning", "", "%s does nothing yet", whose)
		}
		thing(whose, e.Scene, e.On.Object)
		for _, id := range e.On.Objects {
			thing(whose, e.Scene, id)
		}
		out.Events = append(out.Events, rtEvent{e, steps(whose, e.Scene, e.Do)})
	}
	return out
}

// title is the project's own title screen as the runtime shows it.
func (c *compiler) title(t *core.Title) *core.Title {
	if t == nil || t.Off || t.Logo == "" && t.Video == "" && t.Music == "" && t.Entry == nil && len(t.Layers) == 0 {
		return nil
	}
	files := []string{t.Logo, t.Video, t.Music}
	for _, l := range t.Layers {
		files = append(files, l.File)
	}
	for _, f := range files {
		if f != "" {
			if _, err := os.Stat(filepath.Join(c.dir, "files", filepath.FromSlash(path.Clean(f)))); err != nil {
				c.problem("error", "", "the title screen: %s is gone from the project", f)
			}
		}
	}
	// (a see-through logo asks for none: the engine's own swap misses the copy the menu shows, so the layout loses it)
	if t.Logo != "" && c.look.ui != nil && seeThrough(filepath.Join(c.dir, "files", filepath.FromSlash(path.Clean(t.Logo)))) {
		c.noLogo = true
		x := *t
		x.Logo = ""
		t = &x
	}
	if t.Music == "" {
		return t
	}
	if !strings.HasPrefix(t.MusicFor, "Dm_Title_") { // (one of the game's plain streams, by its own name)
		c.music = map[string]any{"replace": t.MusicFor, "file": t.Music}
		x := *t
		x.Music = ""
		return &x
	}
	// The title's own music is of six channels and another codec, which the engine replaces with nothing yet: title.ts
	// plays the project's, and the title's events are given the sounds of an event that knows no such name, so they are still.
	for _, n := range titleMovies {
		c.aliases = append(c.aliases, alias{silentEvent, "Sound/Resource/Event_Dm_Title_" + n + ".bars.zs"})
	}
	return t
}

const silentEvent = "Sound/Resource/Event_Dm_SY_BancChangeGo_InsideJabujabu.bars.zs"

var titleMovies = []string{"0005", "0045", "0055", "0065", "0075", "0095"}

// EventRead writes out one of the game's events: the flow its row names.
func (a *Adapter) EventRead(ctx context.Context, name string) (any, error) {
	f, err := a.table("EventSetting")
	if err != nil {
		return nil, err
	}
	t, err := a.DataRead(ctx, f)
	if err != nil {
		return nil, err
	}
	rows, _ := t.([]any)
	for _, r := range rows {
		m, _ := r.(map[string]any)
		if m["__RowId"] != name {
			continue
		}
		flow, _ := m["FlowchartFileName"].(string)
		file := "Event/EventFlow/" + strings.TrimSuffix(path.Base(flow), ".evfc") + ".bfevfl.zs"
		got, bad := a.Extract(ctx, file)
		if got[file] == nil {
			return nil, core.Errf("engine_failed", "%s could not be read: %v", file, bad[file])
		}
		l, err := FlowText(got[file])
		if err != nil {
			return nil, err
		}
		return map[string]any{"event": name, "settings": m, "flow": file, "lines": l}, nil
	}
	return nil, core.Errf("not_found", "the game has no event %s", name).WithHint("event_list finds one")
}
