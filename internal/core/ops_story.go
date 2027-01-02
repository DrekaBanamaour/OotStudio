package core

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"ootstudio/internal/film"
	"ootstudio/internal/geom"
)

// Cutscene is a scene of the project's own that plays by itself: a camera moved along its keys, and what happens
// meanwhile. Its points are in the map of the scene it belongs to.
type Cutscene struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scene  string   `json:"scene"`
	Length float64  `json:"length"` // seconds
	Keys   []CamKey `json:"keys"`
	Cues   []*Step  `json:"cues"`
	NoBars bool     `json:"noBars,omitempty"` // the whole picture, without black bars
	NoSkip bool     `json:"noSkip,omitempty"`
	// it plays wherever Link stands: its points are as if he stood at its scene's spawn, and are turned to where he is
	Around bool `json:"around,omitempty"`
	// what was animated in Blender: the camera, Link's body and things, frame by frame (an .ootfilm in files/media)
	Film string `json:"film,omitempty"`
}

// CamKey is where the camera is at a time.
type CamKey struct {
	T    float64 `json:"t" req:"1" doc:"Seconds from the start."`
	Eye  Vec3    `json:"eye" req:"1"`
	Look Vec3    `json:"look" req:"1" doc:"The point it looks at."`
	Fov  float64 `json:"fov" doc:"Field of view up and down, degrees; 50 when left out."`
	Roll float64 `json:"roll,omitempty"`
	Cut  bool    `json:"cut,omitempty" doc:"The view jumps here. Else it glides here from the key before."`
}

// Happening is something that happens in the game: what sets it off, what must be so, and what is done, step by step.
type Happening struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Scene  string    `json:"scene,omitempty"` // where it can happen; none: anywhere
	Off    bool      `json:"off,omitempty"`
	On     EventOn   `json:"on"`
	If     []EventIf `json:"if,omitempty"`
	Repeat string    `json:"repeat"`         // of EventRepeats
	Free   bool      `json:"free,omitempty"` // Link can move meanwhile
	Do     []*Step   `json:"do"`
}

// EventOn is what sets an event off.
type EventOn struct {
	Kind    string   `json:"kind" req:"1" enum:"enter,area,check,defeat,flag,item,song,call" doc:"enter: Link arrives in the scene; area: he walks into a trigger box (object); check: he presses A beside an object; defeat: every enemy of objects, or count of actor, is beaten; flag: a flag is set; item: he gets an item; song: one of the project's songs is played; call: only when another event, a script or event_run starts it."`
	Object  string   `json:"object,omitempty" doc:"area: a trigger object's id. check: any object's id."`
	Objects []string `json:"objects,omitempty" doc:"defeat: the enemies placed in the scene, by object id."`
	Actor   string   `json:"actor,omitempty" doc:"defeat: an enemy's actor name, instead of objects."`
	Count   int      `json:"count,omitempty" doc:"defeat with actor: how many; 1 when left out."`
	Flag    string   `json:"flag,omitempty"`
	Item    string   `json:"item,omitempty"`
	Song    string   `json:"song,omitempty" doc:"A song's id."`
	Range   float64  `json:"range,omitempty" doc:"check: metres from the object, 2 when left out."`
	Prompt  string   `json:"prompt,omitempty" enum:"Check,Talk,Open" doc:"check: what the A button says."`
	Delay   float64  `json:"delay,omitempty" doc:"Seconds to wait before it starts."`
}

// EventIf is something that must be so.
type EventIf struct {
	Kind  string  `json:"kind" req:"1" enum:"flag,item,age,hour"`
	Flag  string  `json:"flag,omitempty" doc:"A name of your own, or game: and one of the game's flags."`
	Item  string  `json:"item,omitempty"`
	Value float64 `json:"value,omitempty" doc:"At least this much of the flag, or this many of the item; 1 when left out."`
	Age   string  `json:"age,omitempty" enum:"child,adult"`
	From  float64 `json:"from,omitempty" doc:"hour: from this hour..."`
	To    float64 `json:"to,omitempty" doc:"...to this one."`
	Not   bool    `json:"not,omitempty" doc:"It must not be so."`
}

// Step is one thing done: by an event in its turn, or by a cutscene at its time.
type Step struct {
	T        float64  `json:"t,omitempty" doc:"In a cutscene: seconds from its start."`
	Kind     string   `json:"kind" req:"1" enum:"text,choice,title,notice,fade,shake,sound,link,actor,spawn,vanish,appear,flag,cutscene,event,game,give,take,warp,wait,heal,hurt"`
	For      float64  `json:"for,omitempty" doc:"Seconds it takes. A text with 0 waits for the A button."`
	Text     string   `json:"text,omitempty"`
	Speaker  string   `json:"speaker,omitempty" doc:"text: the name over it."`
	Box      string   `json:"box,omitempty" enum:"studio,game" doc:"text in an event: studio, the studio's own window; game, the game's own, through an event of the game's kind."`
	Options  []Option `json:"options,omitempty" doc:"choice: 2 to 4 answers."`
	Who      string   `json:"who,omitempty" doc:"actor, vanish, appear: an object's id of the scene; actor also takes one of the game's characters in the map, by actor name."`
	At       *Vec3    `json:"at,omitempty" doc:"link, actor: where to. spawn: where."`
	Face     *float64 `json:"face,omitempty" doc:"The way it faces then, degrees; 0 is +z."`
	Play     string   `json:"play,omitempty" doc:"link, actor: an animation of its own by the game's name."`
	Color    string   `json:"color,omitempty" doc:"fade: #rrggbb."`
	In       bool     `json:"in,omitempty" doc:"fade: back to the picture. Else the picture goes to the colour."`
	File     string   `json:"file,omitempty" doc:"sound: a file of the project, from sound_add."`
	Volume   float64  `json:"volume,omitempty"`
	Strength float64  `json:"strength,omitempty" doc:"shake: 0.1 to 3."`
	Flag     string   `json:"flag,omitempty" doc:"A name of your own, or game: and one of the game's flags."`
	Value    *float64 `json:"value,omitempty" doc:"flag: 1 when left out, 0 clears it. heal, hurt: quarter hearts; heal fills them when left out."`
	Item     string   `json:"item,omitempty"`
	Count    int      `json:"count,omitempty"`
	Actor    string   `json:"actor,omitempty" doc:"spawn: the actor's name."`
	Warp     *Warp    `json:"warp,omitempty"`
	Event    string   `json:"event,omitempty" doc:"event: one of the project's, by id. game: one of the game's, by name."`
	Cutscene string   `json:"cutscene,omitempty"`
}

// Option is an answer of a choice.
type Option struct {
	Text  string `json:"text" req:"1"`
	Event string `json:"event,omitempty" doc:"An event of the project to do next."`
	Flag  string `json:"flag,omitempty" doc:"A flag to set."`
}

// Every kind of thing an event or a cutscene knows.
var (
	EventKinds   = []string{"enter", "area", "check", "defeat", "flag", "item", "song", "call"}
	EventRepeats = []string{"once", "visit", "always"}
	StepKinds    = []string{"text", "choice", "title", "notice", "fade", "shake", "sound", "link", "actor", "spawn", "vanish", "appear", "flag", "cutscene", "event", "game", "give", "take", "warp", "wait", "heal", "hurt"}
	CueKinds     = []string{"text", "title", "fade", "shake", "sound", "link", "actor", "spawn", "vanish", "appear", "flag"}

	flagRe  = regexp.MustCompile(`^(game:)?[A-Za-z][A-Za-z0-9_.-]{0,79}$`)
	gameRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,62}$`)
	soundRe = regexp.MustCompile(`^media/[a-z0-9_-]{1,60}\.(wav|ogg)$`)
)

// Cutscene finds a cutscene by id.
func (p *Project) Cutscene(id string) *Cutscene {
	for _, x := range p.Cutscenes {
		if x.ID == id {
			return x
		}
	}
	return nil
}

// Event finds an event by id.
func (p *Project) Event(id string) *Happening {
	for _, x := range p.Events {
		if x.ID == id {
			return x
		}
	}
	return nil
}

// free is an id made of a name that nothing of a list has.
func free(name string, taken func(string) bool) string {
	id := Slug(name)
	for n := 2; taken(id); n++ {
		id = Slug(name) + "-" + itoa(n)
	}
	return id
}

func (t *Tx) named(name *string, to *string) error {
	if name == nil {
		return nil
	}
	if *to = strings.TrimSpace(*name); *to == "" || len(*to) > 60 {
		return Errf("bad_argument", "a name is 1 to 60 characters")
	}
	return nil
}

// thing checks an object of the scene something happens in.
func (t *Tx) thing(scene, id string, kinds ...string) error {
	s, err := find(*t.Scenes, scene, "")
	if scene == "" || err != nil {
		return Errf("bad_argument", "choose the scene first: %q is an object of one", id)
	}
	o := s.Object(id)
	if o == nil {
		return Errf("not_found", "scene %s has no object %q", s.Name, id)
	}
	if len(kinds) > 0 && !slices.Contains(kinds, o.Kind) {
		return Errf("bad_argument", "%s is %s, not %s", o.Name, o.Kind, strings.Join(kinds, " or "))
	}
	return nil
}

func checkSteps(t *Tx, scene string, l []*Step, cue bool) error {
	if len(l) > 100 {
		return Errf("limit", "at most 100 steps")
	}
	for i, x := range l {
		bad := func(f string, a ...any) error {
			e := Errf("bad_argument", f, a...)
			e.Message = "step " + itoa(i+1) + " (" + x.Kind + "): " + e.Message
			return e
		}
		kinds := StepKinds
		if cue {
			kinds = CueKinds
		}
		if !slices.Contains(kinds, x.Kind) {
			return bad("not one a %s has: %s", map[bool]string{true: "cutscene", false: "event"}[cue], strings.Join(kinds, ", "))
		}
		if x.For < 0 || x.For > 120 || x.T < 0 {
			return bad("0 to 120 seconds")
		}
		if len(x.Text) > 600 || len(x.Speaker) > 40 {
			return bad("a text is at most 600 characters, a speaker 40")
		}
		if x.Play != "" && !gameRe.MatchString(x.Play) {
			return bad("%q is no animation's name", x.Play)
		}
		switch x.Kind {
		case "text", "title", "notice", "choice":
			if strings.TrimSpace(x.Text) == "" {
				return bad("write what it says")
			}
			if x.Box != "" && x.Box != "studio" && x.Box != "game" {
				return bad("box is studio or game")
			}
			if cue && x.Box == "game" {
				return bad("the game's own window works in an event, not in a cutscene")
			}
			if x.Kind == "choice" {
				if len(x.Options) < 2 || len(x.Options) > 4 {
					return bad("2 to 4 answers")
				}
				for _, o := range x.Options {
					if strings.TrimSpace(o.Text) == "" || len(o.Text) > 60 {
						return bad("an answer is 1 to 60 characters")
					}
					if o.Event != "" && t.P.Event(o.Event) == nil {
						return bad("no event %q", o.Event)
					}
					if o.Flag != "" && !flagRe.MatchString(o.Flag) {
						return bad("%q is no flag's name", o.Flag)
					}
				}
			}
		case "fade":
			if x.Color == "" {
				x.Color = "#000000"
			}
			if _, err := geom.Color(x.Color); err != nil {
				return bad("%v", err)
			}
		case "shake":
			if x.Strength < 0 || x.Strength > 3 {
				return bad("strength is 0.1 to 3")
			}
		case "sound":
			if !soundRe.MatchString(x.File) {
				return bad("choose a sound: sound_add brings a .wav or .ogg into the project")
			}
			if x.Volume < 0 || x.Volume > 2 {
				return bad("volume is 0 to 2")
			}
		case "link":
			if x.At == nil && x.Play == "" && x.Face == nil {
				return bad("say where to (at), which way (face) or what he does (play)")
			}
		case "actor":
			if t.thing(scene, x.Who) != nil && !gameRe.MatchString(x.Who) {
				return bad("choose who: an object of the scene, or one of the game's characters by name")
			}
		case "vanish", "appear":
			if err := t.thing(scene, x.Who, KindActor, KindShape, KindMesh, KindCollision); err != nil {
				return bad("%v", err)
			}
		case "spawn":
			if !gameRe.MatchString(x.Actor) || x.At == nil {
				return bad("choose an actor and where (at)")
			}
		case "flag":
			if !flagRe.MatchString(x.Flag) {
				return bad("a flag's name begins with a letter, then letters, digits, _ . and -; game: before one of the game's")
			}
		case "cutscene":
			if t.P.Cutscene(x.Cutscene) == nil {
				return bad("no cutscene %q", x.Cutscene)
			}
		case "event":
			if t.P.Event(x.Event) == nil {
				return bad("no event %q", x.Event)
			}
		case "game":
			if !eventRe.MatchString(x.Event) {
				return bad("choose one of the game's events (event_list)")
			}
		case "give", "take":
			if !itemRe.MatchString(x.Item) {
				return bad("choose an item")
			}
			if id, own := strings.CutPrefix(x.Item, "my:"); own && t.P.Item(id) == nil {
				return bad("the project has no item %s", id)
			}
			if x.Count < 0 || x.Count > 99 {
				return bad("1 to 99 of it")
			}
		case "warp":
			if err := checkWarp(t, x.Warp); err != nil {
				return bad("%v", err)
			}
		}
	}
	return nil
}

func (e *Happening) check(t *Tx) error {
	o := &e.On
	if !slices.Contains(EventKinds, o.Kind) {
		return Errf("bad_argument", "nothing sets an event off by %q", o.Kind).WithHint(strings.Join(EventKinds, ", "))
	}
	if !slices.Contains(EventRepeats, e.Repeat) {
		return Errf("bad_argument", "repeat is %s", strings.Join(EventRepeats, ", "))
	}
	if o.Delay < 0 || o.Delay > 600 || o.Range < 0 || o.Range > 50 || o.Count < 0 || o.Count > 200 {
		return Errf("bad_argument", "a delay is at most 600 seconds, a range 50 metres, a count 200")
	}
	if e.Scene != "" {
		if _, err := find(*t.Scenes, e.Scene, ""); err != nil {
			return err
		}
	}
	// (what it waits for may be left empty while it is being made: the build says so)
	switch o.Kind {
	case "area":
		if o.Object != "" {
			if err := t.thing(e.Scene, o.Object, KindTrigger); err != nil {
				return err
			}
		}
	case "check":
		if o.Object != "" {
			if err := t.thing(e.Scene, o.Object); err != nil {
				return err
			}
		}
	case "defeat":
		for _, id := range o.Objects {
			if err := t.thing(e.Scene, id, KindActor); err != nil {
				return err
			}
		}
		if o.Actor != "" && !gameRe.MatchString(o.Actor) {
			return Errf("bad_argument", "%q is no actor's name", o.Actor)
		}
	case "flag":
		if o.Flag != "" && !flagRe.MatchString(o.Flag) {
			return Errf("bad_argument", "%q is no flag's name", o.Flag)
		}
	case "item":
		if o.Item != "" && !itemRe.MatchString(o.Item) {
			return Errf("bad_argument", "%q is no item's name", o.Item)
		}
	case "song":
		if o.Song != "" && t.P.Song(o.Song) == nil {
			return Errf("not_found", "no song %s", o.Song)
		}
	}
	for _, x := range e.If {
		ok := map[string]bool{"flag": flagRe.MatchString(x.Flag), "item": itemRe.MatchString(x.Item), "age": x.Age == "child" || x.Age == "adult", "hour": x.From >= 0 && x.From <= 24 && x.To >= 0 && x.To <= 24}[x.Kind]
		if !ok {
			return Errf("bad_argument", "a condition is a flag with its name, an item, an age (child, adult) or hours (from, to)")
		}
	}
	return checkSteps(t, e.Scene, e.Do, false)
}

func (x *Cutscene) check(t *Tx) error {
	if _, err := find(*t.Scenes, x.Scene, ""); x.Scene == "" || err != nil {
		return Errf("not_found", "no scene %q", x.Scene)
	}
	if x.Length < 0.5 || x.Length > 600 {
		return Errf("bad_argument", "a cutscene lasts 0.5 to 600 seconds")
	}
	if len(x.Keys) > 5000 {
		return Errf("limit", "at most 5000 camera keys")
	}
	for i := range x.Keys {
		k := &x.Keys[i]
		if k.Fov == 0 {
			k.Fov = 50
		}
		if k.T < 0 || k.T > x.Length || k.Fov < 5 || k.Fov > 140 || k.Roll < -180 || k.Roll > 180 {
			return Errf("bad_argument", "camera key %d: a time within the cutscene, fov 5 to 140, roll -180 to 180", i+1)
		}
		if d := (geom.V3{k.Eye[0] - k.Look[0], k.Eye[1] - k.Look[1], k.Eye[2] - k.Look[2]}); d[0]*d[0]+d[1]*d[1]+d[2]*d[2] < 0.0025 {
			return Errf("bad_argument", "camera key %d looks at its own eye", i+1)
		}
	}
	sort.SliceStable(x.Keys, func(i, j int) bool { return x.Keys[i].T < x.Keys[j].T })
	for i := 1; i < len(x.Keys); i++ {
		if x.Keys[i].T-x.Keys[i-1].T < 0.02 {
			return Errf("conflict", "two camera keys at %.2f seconds", x.Keys[i].T)
		}
	}
	sort.SliceStable(x.Cues, func(i, j int) bool { return x.Cues[i].T < x.Cues[j].T })
	for _, c := range x.Cues {
		if c.T > x.Length {
			return Errf("bad_argument", "a cue at %.2f seconds is past the end (%.2f)", c.T, x.Length)
		}
	}
	return checkSteps(t, x.Scene, x.Cues, true)
}

type cutsceneIn struct {
	Name      *string   `json:"name"`
	Scene     *string   `json:"scene" doc:"The scene it plays in, by id; its points are in that scene's map. The open one when left out."`
	Length    *float64  `json:"length" doc:"Seconds."`
	Keys      *[]CamKey `json:"keys" doc:"The camera's way, all of it. It glides through the keys; cut: true jumps to one."`
	Cues      *[]*Step  `json:"cues" doc:"What happens meanwhile, all of it, each at t seconds: text, title, fade, shake, sound, link, actor, spawn, vanish, appear, flag. A text with for 0 holds the cutscene until A is pressed."`
	Bars      *bool     `json:"bars" doc:"Black bars above and below; on when left out."`
	Around    *bool     `json:"around" doc:"It plays wherever Link stands, in any area: give its points as if he stood at the scene's spawn, facing as the spawn faces; the game turns them to where he is. For what a song sets off."`
	Skippable *bool     `json:"skippable" doc:"The player may skip it; on when left out."`
}

func (in *cutsceneIn) apply(t *Tx, x *Cutscene) error {
	if err := t.named(in.Name, &x.Name); err != nil {
		return err
	}
	if in.Scene != nil {
		x.Scene = *in.Scene
	}
	if in.Length != nil {
		x.Length = *in.Length
	}
	if in.Keys != nil {
		x.Keys = *in.Keys
	}
	if in.Cues != nil {
		x.Cues = *in.Cues
	}
	if in.Bars != nil {
		x.NoBars = !*in.Bars
	}
	if in.Around != nil {
		x.Around = *in.Around
	}
	if in.Skippable != nil {
		x.NoSkip = !*in.Skippable
	}
	return x.check(t)
}

type eventIn struct {
	Name   *string    `json:"name"`
	Scene  *string    `json:"scene" doc:"Where it can happen, by id; empty: anywhere."`
	Off    *bool      `json:"off"`
	On     *EventOn   `json:"on" doc:"What sets it off."`
	If     *[]EventIf `json:"if" doc:"What must be so, all of it."`
	Repeat *string    `json:"repeat" enum:"once,visit,always" doc:"once: once in a save; visit: once each time Link comes to the map; always."`
	Free   *bool      `json:"free" doc:"Link can move while it happens. Else he stands still."`
	Do     *[]*Step   `json:"do" doc:"The steps, all of them, in order."`
}

func (in *eventIn) apply(t *Tx, e *Happening) error {
	if err := t.named(in.Name, &e.Name); err != nil {
		return err
	}
	if in.Scene != nil {
		e.Scene = *in.Scene
	}
	if in.Off != nil {
		e.Off = *in.Off
	}
	if in.On != nil {
		e.On = *in.On
	}
	if in.If != nil {
		e.If = *in.If
	}
	if in.Repeat != nil {
		e.Repeat = *in.Repeat
	}
	if in.Free != nil {
		e.Free = *in.Free
	}
	if in.Do != nil {
		e.Do = *in.Do
	}
	return e.check(t)
}

// usedBy names an event or a cutscene that names an object, a scene, an event, a cutscene or a song, if one does.
func usedBy(p *Project, what string, id string) string {
	steps := func(l []*Step) bool {
		for _, s := range l {
			switch {
			case what == "object" && s.Who == id, what == "scene" && s.Warp != nil && s.Warp.Scene == id, what == "cutscene" && s.Kind == "cutscene" && s.Cutscene == id,
				what == "event" && s.Kind == "event" && s.Event == id, what == "item" && s.Item == "my:"+id:
				return true
			}
			for _, o := range s.Options {
				if what == "event" && o.Event == id {
					return true
				}
			}
		}
		return false
	}
	for _, e := range p.Events {
		if steps(e.Do) || what == "object" && (e.On.Object == id || slices.Contains(e.On.Objects, id)) || what == "scene" && e.Scene == id || what == "song" && e.On.Song == id || what == "item" && e.On.Item == "my:"+id {
			return "the event " + e.Name
		}
	}
	for _, c := range p.Cutscenes {
		if steps(c.Cues) || what == "scene" && c.Scene == id {
			return "the cutscene " + c.Name
		}
	}
	for _, s := range p.Songs {
		if what == "cutscene" && s.Effect.Cutscene == id {
			return "the song " + s.Name
		}
	}
	return ""
}

func init() {
	op("cutscene_list", read, "The project's cutscenes: each one's scene, length, camera keys and cues.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			return map[string]any{"cutscenes": append([]*Cutscene{}, t.P.Cutscenes...), "cueKinds": CueKinds}, nil
		})
	})
	op("cutscene_create", 0, "Adds a cutscene: a camera that moves along keys through a scene, and cues (dialogue, titles, fades, sounds, Link and actors moved, things that vanish or appear). An event plays it in the game; cutscene_play shows it in a running playtest.", func(_ context.Context, c *Call, in cutsceneIn) (any, error) {
		if in.Name == nil {
			return nil, Errf("bad_argument", "a cutscene has a name")
		}
		return c.S.Edit(c.By, "Add cutscene "+*in.Name, func(t *Tx) (any, error) {
			if len(t.P.Cutscenes) >= 200 {
				return nil, Errf("limit", "a project has at most 200 cutscenes")
			}
			x := &Cutscene{Length: 8, Keys: []CamKey{}, Cues: []*Step{}}
			if s, err := t.Scene(""); err == nil {
				x.Scene = s.ID
			}
			if err := in.apply(t, x); err != nil {
				return nil, err
			}
			x.ID = free(x.Name, func(id string) bool { return t.P.Cutscene(id) != nil })
			t.P.Cutscenes = append(t.P.Cutscenes, x)
			return x, nil
		})
	})
	op("cutscene_import", 0, "Makes a cutscene of an animation made in Blender, or puts a new one in a cutscene's place: the camera, Link's whole body, and any number of other things that move, turn, grow and fade. Give the .ootfilm the studio's Blender add-on wrote (cutscene_addon). It plays wherever Link stands, and a film with a void has the world out of sight. Cues of the studio's own (texts, titles, flags) can be added to it with cutscene_update.", func(_ context.Context, c *Call, in struct {
		File     string `json:"file" req:"1" doc:"The .ootfilm on this PC."`
		Cutscene string `json:"cutscene" doc:"The cutscene that gets it; a new one when left out."`
		Name     string `json:"name" doc:"The new cutscene's name; the film's own when left out."`
		Scene    string `json:"scene" doc:"The scene it is kept with; the open one when left out."`
	}) (any, error) {
		if strings.ToLower(filepath.Ext(in.File)) != ".ootfilm" {
			return nil, Errf("bad_argument", "give an .ootfilm").WithHint("cutscene_addon gives the Blender add-on that writes them")
		}
		b, err := os.ReadFile(in.File)
		if err != nil {
			return nil, Errf("not_found", "%v", err)
		}
		f, err := film.Read(b)
		if err != nil {
			return nil, Errf("bad_argument", "%s: %v", filepath.Base(in.File), err)
		}
		dir := c.S.Dir()
		if dir == "" {
			return nil, Errf("no_project", "open a project first")
		}
		sum := sha256.Sum256(b)
		n := Slug(strings.TrimSuffix(filepath.Base(in.File), filepath.Ext(in.File)))
		n = fmt.Sprintf("media/%s-%x.ootfilm", n[:min(len(n), 50)], sum[:4]) // (undo finds the one before)
		to := filepath.Join(dir, "files", filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			return nil, err
		}
		return c.S.Edit(c.By, "Import a film from Blender", func(t *Tx) (any, error) {
			x := t.P.Cutscene(in.Cutscene)
			if in.Cutscene != "" && x == nil {
				return nil, Errf("not_found", "no cutscene %s", in.Cutscene)
			}
			if x == nil {
				if len(t.P.Cutscenes) >= 200 {
					return nil, Errf("limit", "a project has at most 200 cutscenes")
				}
				x = &Cutscene{Name: in.Name, Scene: in.Scene, Keys: []CamKey{}, Cues: []*Step{}, Around: true}
				if x.Name == "" {
					x.Name = cmp.Or(f.Name, "Film")
				}
				if x.Scene == "" {
					if s, err := t.Scene(""); err == nil {
						x.Scene = s.ID
					}
				}
				x.ID = free(x.Name, func(id string) bool { return t.P.Cutscene(id) != nil })
				t.P.Cutscenes = append(t.P.Cutscenes, x)
			}
			if f.Camera {
				x.Keys = []CamKey{} // (the film's camera goes before them)
			}
			x.Film, x.Length = n, max(0.5, f.Length())
			x.Cues = slices.DeleteFunc(slices.Clone(x.Cues), func(s *Step) bool { return s.T > x.Length })
			if err := x.check(t); err != nil {
				return nil, err
			}
			return map[string]any{"cutscene": x, "film": map[string]any{"seconds": f.Length(), "fps": f.Fps, "camera": f.Camera, "link": f.Link, "things": len(f.Things), "void": f.Void, "sound": f.Sound != "", "cues": f.Cues}, "notes": f.Notes}, nil
		})
	})
	op("cutscene_addon", 0, "Writes the studio's Blender add-on (one Python file) and says where it is. In Blender, install it from disk or run it as a script: it adds an OOT Studio page beside the 3D view, and the function oot_film.bake(path) for scripts. It writes the .ootfilm that cutscene_import takes. The answer says how a scene is set out for it.", func(_ context.Context, c *Call, _ struct{}) (any, error) {
		d, err := os.UserCacheDir()
		if err != nil {
			return nil, err
		}
		to := filepath.Join(d, "OOT Studio", "oot_film.py")
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(to, film.Addon, 0o644); err != nil {
			return nil, err
		}
		return map[string]any{"addon": to, "guide": film.Guide()}, nil
	})
	op("cutscene_update", 0, "Changes a cutscene. Give only what changes; keys and cues are given whole.", func(_ context.Context, c *Call, in struct {
		Cutscene string `json:"cutscene" req:"1"`
		cutsceneIn
	}) (any, error) {
		return c.S.Edit(c.By, "Change cutscene", func(t *Tx) (any, error) {
			x := t.P.Cutscene(in.Cutscene)
			if x == nil {
				return nil, Errf("not_found", "no cutscene %s", in.Cutscene)
			}
			return x, in.cutsceneIn.apply(t, x)
		})
	})
	op("cutscene_delete", 0, "Takes a cutscene out of the project. Undo brings it back.", func(_ context.Context, c *Call, in struct {
		Cutscene string `json:"cutscene" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete cutscene", func(t *Tx) (any, error) {
			if by := usedBy(t.P, "cutscene", in.Cutscene); by != "" {
				return nil, Errf("in_use", "%s plays it", by)
			}
			i := slices.IndexFunc(t.P.Cutscenes, func(x *Cutscene) bool { return x.ID == in.Cutscene })
			if i < 0 {
				return nil, Errf("not_found", "no cutscene %s", in.Cutscene)
			}
			t.P.Cutscenes = slices.Delete(slices.Clone(t.P.Cutscenes), i, i+1)
			return map[string]any{"deleted": in.Cutscene}, nil
		})
	})
	op("event_own_list", read, "The project's own events: what sets each off, its conditions and its steps. event_list has the game's.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			return map[string]any{"events": append([]*Happening{}, t.P.Events...), "triggers": EventKinds, "stepKinds": StepKinds}, nil
		})
	})
	op("event_create", 0, "Adds an event of the project's own: what sets it off (on), what must be so (if), and what then happens, step by step (do): cutscenes, dialogue, choices, items, flags, things that vanish or appear, enemies, warps, sounds. Trigger boxes are objects of kind trigger.", func(_ context.Context, c *Call, in eventIn) (any, error) {
		if in.Name == nil {
			return nil, Errf("bad_argument", "an event has a name")
		}
		return c.S.Edit(c.By, "Add event "+*in.Name, func(t *Tx) (any, error) {
			if len(t.P.Events) >= 500 {
				return nil, Errf("limit", "a project has at most 500 events")
			}
			e := &Happening{On: EventOn{Kind: "call"}, Repeat: "once", Do: []*Step{}}
			if s, err := t.Scene(""); err == nil {
				e.Scene = s.ID
			}
			if err := in.apply(t, e); err != nil {
				return nil, err
			}
			e.ID = free(e.Name, func(id string) bool { return t.P.Event(id) != nil })
			t.P.Events = append(t.P.Events, e)
			return e, nil
		})
	})
	op("event_update", 0, "Changes one of the project's own events. Give only what changes; on, if and do are given whole.", func(_ context.Context, c *Call, in struct {
		Event string `json:"event" req:"1"`
		eventIn
	}) (any, error) {
		return c.S.Edit(c.By, "Change event", func(t *Tx) (any, error) {
			e := t.P.Event(in.Event)
			if e == nil {
				return nil, Errf("not_found", "no event %s", in.Event)
			}
			return e, in.eventIn.apply(t, e)
		})
	})
	op("event_delete", 0, "Takes one of the project's own events out. Undo brings it back.", func(_ context.Context, c *Call, in struct {
		Event string `json:"event" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete event", func(t *Tx) (any, error) {
			if by := usedBy(t.P, "event", in.Event); by != "" && by != "the event "+nameOf(t.P.Event(in.Event)) {
				return nil, Errf("in_use", "%s starts it", by)
			}
			i := slices.IndexFunc(t.P.Events, func(x *Happening) bool { return x.ID == in.Event })
			if i < 0 {
				return nil, Errf("not_found", "no event %s", in.Event)
			}
			t.P.Events = slices.Delete(slices.Clone(t.P.Events), i, i+1)
			return map[string]any{"deleted": in.Event}, nil
		})
	})
	op("sound_add", 0, "Brings a sound (.wav or .ogg) into the project, for a sound step of a cutscene or an event. Answers with the name to give as its file.", func(_ context.Context, c *Call, in struct {
		File string `json:"file" req:"1" doc:"Its path on this PC."`
		Name string `json:"name"`
	}) (any, error) {
		ext := strings.ToLower(filepath.Ext(in.File))
		if ext != ".wav" && ext != ".ogg" {
			return nil, Errf("bad_argument", "a sound is a .wav or an .ogg file")
		}
		b, err := os.ReadFile(in.File)
		if err != nil {
			return nil, Errf("not_found", "%v", err)
		}
		if len(b) > 32<<20 || len(b) < 16 || string(b[:4]) != map[string]string{".wav": "RIFF", ".ogg": "OggS"}[ext] {
			return nil, Errf("bad_argument", "not a %s sound of at most 32 MB", ext)
		}
		if in.Name == "" {
			in.Name = strings.TrimSuffix(filepath.Base(in.File), filepath.Ext(in.File))
		}
		n := Slug(in.Name)
		n = "media/" + n[:min(len(n), 60)] + ext
		dir := c.S.Dir()
		if dir == "" {
			return nil, Errf("no_project", "open a project first")
		}
		to := filepath.Join(dir, "files", filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		return map[string]any{"file": n}, os.WriteFile(to, b, 0o644)
	})
	op("cutscene_play", 0, "Plays one of the project's cutscenes in the running playtest as it is now, without a build. Link is taken to its scene first. A sound or an object new since the game started is missing until it starts again.", func(ctx context.Context, c *Call, in struct {
		Cutscene string  `json:"cutscene" req:"1"`
		From     float64 `json:"from" doc:"Seconds to start at."`
	}) (any, error) {
		v, err := c.S.View(func(t *Tx) (any, error) {
			x := t.P.Cutscene(in.Cutscene)
			if x == nil {
				return nil, Errf("not_found", "no cutscene %s", in.Cutscene)
			}
			return x, nil
		})
		if err != nil {
			return nil, err
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "cutscene", map[string]any{"cutscene": v, "from": in.From})
	})
	op("event_run", 0, "Does one of the project's own events in the running playtest as it is now, whatever its trigger, conditions and repeat say.", func(ctx context.Context, c *Call, in struct {
		Event string `json:"event" req:"1"`
	}) (any, error) {
		v, err := c.S.View(func(t *Tx) (any, error) {
			if t.P.Event(in.Event) == nil {
				return nil, Errf("not_found", "no event %s", in.Event)
			}
			return map[string]any{"event": in.Event, "events": t.P.Events, "cutscenes": t.P.Cutscenes}, nil
		})
		if err != nil {
			return nil, err
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "ownEvent", v)
	})
	op("event_state", 0, "What the running playtest remembers of the project's events: the flags of its own, which events are done, what has vanished or appeared. forget: true clears it, so that events can happen again.", func(ctx context.Context, c *Call, in struct {
		Forget bool `json:"forget"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "story", in)
	})
	op("event_read", read, "One of the game's own events written out as lines: its actors, what each does and is asked, with every parameter, and where it goes. For learning how the game does something.", func(ctx context.Context, c *Call, in struct {
		Event string `json:"event" req:"1" doc:"Its name, as event_list gives it."`
	}) (any, error) {
		if !eventRe.MatchString(in.Event) {
			return nil, Errf("bad_argument", "an event's name is 1 to 79 letters, digits and _")
		}
		return c.S.Engine.EventRead(ctx, in.Event)
	})
}

func nameOf(e *Happening) string {
	if e == nil {
		return ""
	}
	return e.Name
}
