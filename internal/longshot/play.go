package longshot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ootstudio/internal/chart"
	"ootstudio/internal/core"
	"ootstudio/internal/phive"
)

type playState struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	stop     context.CancelFunc
	br       *bridge
	addr     string
	flow     *flow // how fast time passes
	frozen   bool  // (the scene Link is in, or was last, stops time)
	modID    string
	phase    string
	detail   string
	log      []string
	lastExit string
	env      core.Environment
	envs     map[string]core.Environment
	applied  string // the scene whose environment is set
	mod      map[string]any
	crash    bool   // Longshot has a window up about a crash (CrashWindow), and starts nothing until it is closed
	lost     string // why Longshot left out everything the project adds
	boot     string // what the game does before its first frame, when that takes long
	call     sync.Mutex
}

// chatter is the renderer's own running figures, hundreds of lines a minute that would push out what matters.
func chatter(l string) bool {
	if !strings.HasPrefix(l, "[hos ") || strings.Contains(l, "error") {
		return false
	}
	for _, k := range []string{"] vk:", "] nvn:", "] mem:", "] vi:", "] vcores:", "] cloth ", "] sleep:", "] zstd:", "] codec:", "] hid: vibration", "[trace]", "inventory probe", "system/christmas", "setting freeze_day_passage"} {
		if strings.Contains(l, k) {
			return true
		}
	}
	return false
}

// shaders is how far Longshot is with the graphics card's shaders, from its log: after a driver update it makes them all
// anew once, minutes in which the game shows nothing and a closed window throws the work away.
var shaders = regexp.MustCompile(`start-up: pipelines (\d+) of (\d+)(?:.*about ([^,]+) left)?`)

func (p *playState) say(l string) {
	if _, why, ok := strings.Cut(l, "its content cannot be made: "); ok && strings.Contains(l, "oot-studio") {
		p.mu.Lock()
		p.lost = why
		p.mu.Unlock()
	}
	if m := shaders.FindStringSubmatch(l); m != nil {
		n, _ := strconv.Atoi(m[1])
		of, _ := strconv.Atoi(m[2])
		t := fmt.Sprintf("preparing your graphics card's shaders, %d%%", n*100/max(1, of))
		if m[3] != "" && n*10 > of {
			t += ", about " + m[3] + " left"
		}
		p.mu.Lock()
		p.boot = t + ". Once after a driver update: leave the game's window open"
		p.mu.Unlock()
	} else if strings.Contains(l, "start-up: the shaders took") {
		p.mu.Lock()
		p.boot = ""
		p.mu.Unlock()
	}
	if chatter(l) {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log = append(p.log, l)
	if len(p.log) > 2000 {
		p.log = p.log[len(p.log)-2000:]
	}
}
func (p *playState) set(phase string) { p.mu.Lock(); p.phase = phase; p.mu.Unlock() }

// Status is where things are.
func (a *Adapter) Status() core.EngineStatus {
	a.mu.Lock()
	s := core.EngineStatus{Ready: a.problem == "", Problem: a.problem, Version: a.version,
		Paths: map[string]any{"longshot": a.root, "program": a.exe, "studio": self(), "playtestProfile": a.profileDir(), "cache": a.cacheDir()}}
	a.mu.Unlock()
	p := &a.play
	p.mu.Lock()
	defer p.mu.Unlock()
	s.Playing, s.Live, s.Phase, s.LastExit = p.cmd != nil, p.br != nil, p.phase, p.lastExit
	if p.crash && s.Playing && !s.Live {
		s.Phase += ": Longshot shows a window about an earlier crash, press Close in it to go on"
		return s
	}
	if p.lost != "" && s.Playing {
		s.Phase += ": Longshot left out everything the project adds (" + p.lost + ")"
		return s
	}
	if p.boot != "" && s.Playing && strings.HasPrefix(s.Phase, "loading") {
		s.Phase += ": " + p.boot
		return s
	}
	if p.detail != "" {
		s.Phase += ": " + p.detail
	}
	return s
}

var physicsMaterials = []string{"Wood", "Wood_Thin", "Wood_Thick", "Stone", "Stone_Heavy", "Metal", "Metal_Light", "Metal_Heavy", "Glass", "Cloth", "Grass", "Soil", "Sand", "Ice", "Bone"}

// Capabilities are this game's, as this version of Longshot has them.
func (a *Adapter) Capabilities() core.Capabilities {
	return core.Capabilities{Game: "oot", GameName: "The Legend of Zelda: Ocarina of Time",
		PhysicsMaterials: physicsMaterials,
		CollisionShapes:  []string{"box", "terrain mesh"}, MapVariants: []string{"_Child", "_Adult"}, NewMaps: true, ZoneLike: "HyruleField_Child",
		Notes: []string{
			"A new area is a zone (zone_create): a map of its own that the game loads like any of its maps, with nothing of the game's in it. In a zone every solid has the exact shape of its model. It has no navigation mesh yet: enemies and characters do not find their way in it.",
			"A terrain has the game's own kind of ground collision, a mesh of exactly what is drawn. Other solids are made of boxes (turned any way): ramps, cylinders and imported models are covered with several.",
			"Studio solids do not cut the game's own navigation mesh for new areas: enemies and characters may not find their way on floors the game did not have.",
			"Fog, picture and clock settings are applied live in playtests; a mod ships lighting only as changes of the game's data files.",
		}}
}

// Build compiles into dir and has Longshot check it.
func (a *Adapter) Build(ctx context.Context, p *core.Project, scenes []*core.Scene, dir string, release bool) (*core.BuildReport, error) {
	return a.build(ctx, p, scenes, dir, "", release)
}

func projectDir(dir string) string { return filepath.Dir(filepath.Dir(dir)) } // <project>/build/<mod>

func (a *Adapter) build(ctx context.Context, p *core.Project, scenes []*core.Scene, dir, start string, release bool) (*core.BuildReport, error) {
	a.building.Lock()
	defer a.building.Unlock()
	ms, err := a.Maps(ctx)
	if err != nil {
		return nil, err
	}
	maps := map[string]core.MapInfo{}
	for _, m := range ms {
		maps[m.Name] = m
	}
	// (the game's textures the terrains wear are read out of the game before the compile asks for them)
	var want []string
	for _, s := range scenes {
		for _, o := range s.Objects {
			if s.Enabled && o.Terrain != nil {
				for _, l := range o.Terrain.Layers {
					if l.Texture != "" {
						want = append(want, l.Texture+"_Alb", l.Texture+"_Nrm", l.Texture+"_Rgh")
					}
				}
			}
		}
	}
	for _, m := range p.Materials {
		if m.Pattern == "game" {
			want = append(want, m.Texture+"_Alb", m.Texture+"_Nrm", m.Texture+"_Rgh")
		}
	}
	scene, err := a.sceneryFor(ctx, scenes)
	if err != nil {
		return nil, err
	}
	var coats []string
	if !release {
		coats = coatWants(scenes, scene)
		want = append(want, coats...)
	}
	have, err := a.Textures(ctx, want, func(string) {})
	if err != nil {
		return nil, err
	}
	readyAll(projectDir(dir), coats, have)
	zw := a.zoneWay()
	began := time.Now()
	files, rep := compile(p, scenes, projectDir(dir), maps, start, release, look{slow: a.slow(), raw: func(n string) ([]byte, error) {
		got, bad := a.Extract(ctx, n)
		return got[n], bad[n]
	}, texture: func(n string) (string, error) {
		if f, ok := have[n]; ok {
			return f, nil
		}
		return "", fmt.Errorf("the game's texture %s could not be read", n)
	}, surface: func(n string) (phive.Surface, error) { return a.surface(ctx, n) }, way: a.groundWay(), table: a.table, flags: a.flagList, visits: func() (int, error) { return a.visits(ctx) }, like: func(m string) (map[string]any, error) { return a.like(ctx, m) }, wmOf: func(f string) (map[string]any, error) {
		v, err := a.DataRead(ctx, f)
		m, _ := v.(map[string]any)
		return m, err
	},
		worn: func(n string) (*wornLook, error) { return a.wornLook(ctx, n) },
		slots: func() (map[string]string, error) {
			t, err := a.DataRead(ctx, pouchTable)
			if err != nil {
				return nil, err
			}
			m := menuSlots(t)
			if len(m) == 0 {
				return nil, errors.New("it is not as expected")
			}
			return m, nil
		},
		chart: func(s *core.Scene) (*chart.Area, core.ChartView, error) {
			return core.ChartOf(ctx, a, projectDir(dir), p, s)
		},
		mapLists: func() (int, int, error) { return a.mapLists(ctx) },
		zoneWay:  zw, scenery: scene, standIns: func(m string) ([]alias, error) { return a.standIns(zw, m) },
		ui: func(u *core.UILook, noLogo bool, w *world) (map[string][]byte, error) {
			return a.uiFiles(ctx, u, noLogo, w)
		}})
	rep.Folder = dir
	if !rep.OK {
		return rep, nil
	}
	log.Printf("build: %d files made in %.1f s", len(files), time.Since(began).Seconds())
	defer func(t time.Time) { log.Printf("build: written and checked in %.1f s", time.Since(t).Seconds()) }(time.Now())
	if a.extra != nil && !release {
		if err := a.extra(files); err != nil {
			return nil, err
		}
	}
	if a.full && !release {
		grant(files, liveAsk)
	}
	return a.checked(ctx, files, rep, dir)
}

// checked writes a build and has Longshot check it. What its code turns out to use, the mod asks for.
func (a *Adapter) checked(ctx context.Context, files map[string][]byte, rep *core.BuildReport, dir string) (*core.BuildReport, error) {
	var err error
	var d struct {
		Errors   int              `json:"errors"`
		Problems []map[string]any `json:"problems"`
	}
	var r *answer
	for try := 0; ; try++ {
		ch, e := writeMod(dir, files)
		if rep.Changed = rep.Changed || ch; e != nil {
			return nil, e
		}
		if r, err = a.mod(ctx, a.profile, "check", arg(dir)); r == nil {
			return nil, err
		}
		d.Errors, d.Problems = 0, nil
		_ = json.Unmarshal(r.Result, &d)
		// (what the code turns out to use, the mod asks for: its author need not know the names)
		var more []string
		for _, x := range d.Problems {
			if m := undeclared.FindStringSubmatch(fmt.Sprint(x["message"], x["text"])); m != nil && x["severity"] == "error" && slices.Contains(mayAsk, m[1]) {
				more = append(more, m[1])
			}
		}
		if len(more) == 0 || try == 2 {
			break
		}
		grant(files, more)
	}
	rep.Checked = true
	rep.Permissions = permsOf(files["mod.toml"])
	for _, x := range d.Problems {
		sev := fmt.Sprint(x["severity"])
		if sev == "hint" {
			continue
		}
		msg := ""
		for _, k := range []string{"file", "text", "message"} {
			if s, ok := x[k].(string); ok && s != "" {
				if msg != "" {
					msg += ": "
				}
				msg += s
			}
		}
		if msg == "" {
			b, _ := json.Marshal(x)
			msg = string(b)
		}
		rep.Problems = append(rep.Problems, core.Problem{Severity: sev, Message: msg})
	}
	if err != nil {
		rep.OK = false
		if d.Errors == 0 {
			rep.Problems = append(rep.Problems, core.Problem{Severity: "error", Message: err.Error()})
		}
	}
	return rep, nil
}

// Package builds a release and packs it.
func (a *Adapter) Package(ctx context.Context, p *core.Project, scenes []*core.Scene, dir, out string) (*core.BuildReport, error) {
	rep, err := a.build(ctx, p, scenes, dir, "", true)
	if err != nil || !rep.OK {
		return rep, err
	}
	_ = os.Remove(out)
	if _, err := a.mod(ctx, a.profile, "pack", arg(dir), "--out", arg(out)); err != nil {
		return nil, err
	}
	rep.Output = out
	return rep, nil
}

func (a *Adapter) profileDir() string { return filepath.Join(a.data, "playtest-profile") }

const profileMark = ".oot-studio-playtest"

// freshProfile copies the player's settings and saves into the studio's own profile, so a playtest never writes to
// theirs. It says whether there is a save to start from.
func (a *Adapter) freshProfile(id, mod string) (save bool, err error) {
	to := a.profileDir()
	if es, e := os.ReadDir(to); e == nil && len(es) > 0 && !isFile(filepath.Join(to, profileMark)) {
		return false, core.Errf("refused", "%s is not a profile the studio made: left alone", to)
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return false, err
	}
	if err := os.WriteFile(filepath.Join(to, profileMark), []byte("Made by OOT Studio from your profile at each playtest. Your own saves are never written.\n"), 0o644); err != nil {
		return false, err
	}
	if err := a.putBySaves(); err != nil {
		return false, err
	}
	var p map[string]any
	b, err := os.ReadFile(filepath.Join(a.profile, "profile.json"))
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return false, err
	}
	p["name"] = "OOT Studio playtest"
	delete(p, "mods")
	delete(p, "mods_recorded")
	toml, err := os.ReadFile(filepath.Join(mod, "mod.toml"))
	if err != nil {
		return false, err
	}
	if err := allow(p, id, toml); err != nil {
		return false, err
	}
	b, _ = json.MarshalIndent(p, "", "  ")
	if err := os.WriteFile(filepath.Join(to, "profile.json"), b, 0o644); err != nil {
		return false, err
	}
	for _, d := range []string{"settings", "saves"} {
		if err := os.RemoveAll(filepath.Join(to, d)); err != nil {
			return false, core.Errf("in_use", "the playtest profile is in use: %v", err).WithHint("playtest_stop, and close any game started from here")
		}
		src := filepath.Join(a.profile, d)
		if own := a.savesOf(id); d == "saves" && hasSlot(own) { // (what this project's playtests saved)
			src = own
		}
		err := filepath.WalkDir(src, func(f string, e os.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				return err
			}
			rel, _ := filepath.Rel(src, f)
			t := filepath.Join(to, d, rel)
			if e.IsDir() {
				return os.MkdirAll(t, 0o755)
			}
			if strings.HasSuffix(f, ".lock") || !e.Type().IsRegular() {
				return nil
			}
			if d == "saves" && strings.Contains(filepath.ToSlash(rel), "/slot_") {
				save = true
			}
			return copyFile(f, t)
		})
		if err != nil {
			return false, err
		}
	}
	if save && slices.Contains(permsOf(toml), "save.flags") {
		if err := seedOwnSaves(filepath.Join(to, "saves"), id); err != nil {
			return false, err
		}
	}
	return save, nil
}

// permsOf is what a mod's paper asks for.
func permsOf(toml []byte) (asks []string) {
	if m := permLine.FindSubmatch(toml); m != nil {
		_ = json.Unmarshal(m[1], &asks)
	}
	return
}

// allow writes into the studio's playtest profile that the project being played may do what its mod.toml asks, so the
// game does not ask at every start, and as it must be: the game adds a mod's objects while it starts, before it could
// ask, and leaves them all out when it would have to. It is the entry the game's own Allow makes for a mod of the
// profile. Only the studio's own copy of the profile is written, only for the project played, and none of Longshot's
// unsafe permissions: a project cannot ask for one.
func allow(p map[string]any, id string, toml []byte) error {
	asks := permsOf(toml)
	for _, a := range asks {
		if !slices.Contains(mayAsk, a) {
			return core.Errf("refused", "the project asks for %s, which the studio allows none", a)
		}
	}
	if len(asks) > 0 {
		p["mods"] = []any{map[string]any{"id": id, "on": true, "granted": asks}}
	}
	return nil
}

func copyFile(from, to string) error {
	r, err := os.Open(from)
	if err != nil {
		return err
	}
	defer r.Close()
	w, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err = io.Copy(w, r); err != nil {
		w.Close()
		return err
	}
	return w.Close()
}

// PlayStart builds and starts the game in a scene.
func (a *Adapter) PlayStart(ctx context.Context, proj *core.Project, scenes []*core.Scene, dir, scene string, opt core.PlayOptions) error {
	p := &a.play
	p.mu.Lock()
	if p.cmd != nil || p.phase == "building" {
		p.mu.Unlock()
		return core.Errf("already_playing", "a playtest runs already").WithHint("playtest_apply to bring changes in, game_go to another scene, or playtest_stop")
	}
	p.phase, p.detail, p.lastExit, p.log, p.boot, p.lost = "building", "", "", nil, "", ""
	p.mu.Unlock()
	fail := func(err error) error { p.set("stopped"); return err }
	a.building.Lock()
	a.full = opt.FullAccess
	a.building.Unlock()
	if opt.Title {
		scene = ""
	}
	rep, err := a.build(ctx, proj, scenes, dir, scene, false)
	if err != nil {
		return fail(err)
	}
	if !rep.OK {
		return fail(&core.Error{Code: "build_failed", Message: "the project does not build", Hint: "fix the problems named", Details: rep.Problems})
	}
	save, err := a.freshProfile(proj.ID, dir)
	if err != nil {
		return fail(err)
	}
	r, err := a.mod(ctx, a.profileDir(), "where")
	if err != nil {
		return fail(err)
	}
	var w struct {
		Bridge string `json:"bridge"`
	}
	if err := json.Unmarshal(r.Result, &w); err != nil || w.Bridge == "" {
		return fail(core.Errf("engine_failed", "Longshot did not say where its control bridge is"))
	}
	args := []string{"--profile", arg(a.profileDir()), "mod", "run", arg(dir), "--eval", "--"}
	if opt.Title {
		args = append(args, "--set", "system/skip-title:skip_title_screen=false")
	} else if save {
		args = append(args, "--set", "system/skip-title:skip_title_screen=true")
	} else {
		args = append(args, "--set", "system/skip-title:start=new")
	}
	args = append(args, "--set", fmt.Sprintf("system/graphics:fullscreen=%v", !opt.Windowed))
	// (the shaders when the game first wants them, out of the driver's cache: Longshot goes back to loading all forty thousand
	// before the title for good once a session waited long for some, as one does whose cache was emptied)
	if !a.slow() {
		args = append(args, "--set", "system/renderer-settings:program_load=1") // (Create)
	}
	run, stop := context.WithCancel(context.Background())
	cmd, err := a.command(run, args...)
	if err != nil {
		stop()
		return fail(err)
	}
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		stop()
		return fail(core.Errf("engine_failed", "the game could not be started: %v", err))
	}
	p.mu.Lock()
	p.cmd, p.stop, p.addr, p.modID, p.phase, p.applied, p.mod = cmd, stop, w.Bridge, proj.ID, "starting", "", nil
	p.envs = map[string]core.Environment{}
	for _, s := range scenes {
		p.envs[s.ID] = s.Environment
	}
	p.mu.Unlock()
	go lines(pr, p.say)
	go func() {
		err := cmd.Wait()
		pw.Close()
		stop()
		p.mu.Lock()
		if p.br != nil {
			p.br.close()
		}
		p.cmd, p.br, p.phase, p.detail = nil, nil, "stopped", ""
		p.lastExit = "closed"
		if err != nil {
			p.lastExit = err.Error()
		}
		p.mu.Unlock()
	}()
	go a.watch(run)
	return nil
}

// watch keeps the connection and follows where the game is.
func (a *Adapter) watch(ctx context.Context) {
	p := &a.play
	for ctx.Err() == nil {
		time.Sleep(time.Second)
		p.mu.Lock()
		br, addr := p.br, p.addr
		p.mu.Unlock()
		if br == nil {
			b, err := dialBridge(addr)
			if err != nil {
				c := a.CrashWindow()
				p.mu.Lock()
				p.crash = c
				p.mu.Unlock()
				continue
			}
			p.mu.Lock()
			p.br, p.phase, p.applied, p.frozen, p.flow = b, "loading", "", false, newFlow()
			go a.slowly(ctx, b, p.flow)
			p.mu.Unlock()
			p.say("studio: connected to the game's control bridge")
			continue
		}
		if _, err := br.request(ctx, "status", nil, 15*time.Second); err != nil {
			if !br.alive() {
				p.mu.Lock()
				if p.br == br {
					p.br, p.phase = nil, "starting"
				}
				p.mu.Unlock()
			}
			continue
		}
		v, err := a.callMod(ctx, "phase", nil, 10*time.Second)
		if err != nil {
			// (the mod is not up yet, or was refused: the game says which)
			if r, e := br.request(ctx, "mods", nil, 10*time.Second); e == nil {
				a.noteMod(r)
			}
			continue
		}
		m, _ := v.(map[string]any)
		ph, _ := m["phase"].(string)
		pace, _ := m["pace"].(float64)
		hour, ok := m["hour"].(float64)
		if !ok {
			hour = -1
		}
		sc, _ := m["scene"].(string)
		why, _ := m["error"].(string)
		p.mu.Lock()
		p.phase, p.detail = ph, why
		if p.flow != nil {
			p.flow.see(pace, hour, time.Now())
		}
		if ph == "in scene" {
			p.detail = "" // (what went wrong on the way is in game_state)
		}
		env, want := p.envs[sc], ph == "in scene" && p.applied != sc
		if want {
			p.applied = sc
		}
		p.mu.Unlock()
		if want {
			a.applyEnv(ctx, br, env)
		}
	}
}

func (a *Adapter) noteMod(r map[string]any) {
	list, _ := r["mods"].([]any)
	p := &a.play
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, x := range list {
		if m, _ := x.(map[string]any); m != nil && m["id"] == p.modID {
			p.mod = m
			if s, _ := m["state"].(string); s != "" && s != "running" {
				p.detail = "the project's mod is " + s
				if w, _ := m["why"].(string); w != "" {
					if s == "waiting" && strings.Contains(w, "grant") {
						p.detail = "the game asks whether to allow this project: allow it in the game's Mods page"
					} else {
						p.detail += " (" + w + ")"
					}
				}
			}
		}
	}
}

func (a *Adapter) applyEnv(ctx context.Context, br *bridge, e core.Environment) {
	set := func(k string, v float64) {
		if _, err := br.request(ctx, "option_set", map[string]any{"name": k, "value": v}, 10*time.Second); err != nil {
			a.play.say("studio: " + k + ": " + err.Error())
		}
	}
	if e.Hour != nil || e.FreezeTime {
		a.tools(ctx, br)
	}
	if e.Hour != nil { // (the choice, then the button that sets the clock to it)
		set("clock_hour", float64(*e.Hour))
		set("set_time", 1)
	}
	// (time stood still in the scene before: it goes on in this one)
	p := &a.play
	p.mu.Lock()
	was := p.frozen
	p.frozen = e.FreezeTime
	p.mu.Unlock()
	if e.FreezeTime {
		set("freeze_day_passage", 1)
	} else if was {
		set("freeze_day_passage", 0)
	}
	for k, v := range e.Settings {
		set(k, v)
	}
}

// PlayStop closes the game: asked first, and ended as soon as it says its work is done, or after eight seconds. It is not
// left to end by itself: on some PCs the NVIDIA driver's own library crashes in a game that is on its way out, and
// Longshot then holds up the next start with a window about the crash.
func (a *Adapter) PlayStop(ctx context.Context) error {
	p := &a.play
	p.mu.Lock()
	cmd, br, stop := p.cmd, p.br, p.stop
	from := len(p.log)
	p.mu.Unlock()
	if cmd == nil {
		return nil
	}
	if br != nil {
		go func() { _, _ = br.request(ctx, "quit", nil, 5*time.Second) }()
		for i := 0; i < 400; i++ {
			time.Sleep(20 * time.Millisecond)
			p.mu.Lock()
			gone, done := p.cmd == nil, false
			for _, l := range p.log[min(from, len(p.log)):] {
				done = done || strings.Contains(l, "stop: close work done")
			}
			p.mu.Unlock()
			if gone {
				return nil
			}
			if done {
				break
			}
		}
	}
	endTree(cmd)
	stop()
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		p.mu.Lock()
		gone := p.cmd == nil
		p.mu.Unlock()
		if gone {
			break
		}
	}
	return nil
}

// CrashWindow says whether Longshot has a crash to tell the player of: it starts no game until its window about it is
// closed. Its records are only read.
func (a *Adapter) CrashWindow() bool {
	a.mu.Lock()
	exe := a.exe
	a.mu.Unlock()
	dirs, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), "builds", "*", "diagnostics", "bug-reports"))
	for _, d := range dirs {
		seen, _ := os.ReadFile(filepath.Join(d, "shown.txt"))
		l, _ := filepath.Glob(filepath.Join(d, "pending", "crash-*.txt"))
		for _, f := range l {
			if !strings.Contains(string(seen), filepath.Base(f)) {
				return true
			}
		}
	}
	return false
}

// EndNow ends the game without asking it first.
func (a *Adapter) EndNow() {
	a.play.mu.Lock()
	cmd := a.play.cmd
	a.play.mu.Unlock()
	if cmd != nil {
		endTree(cmd)
	}
}

// Live is the link to the running game.
func (a *Adapter) Live() core.LiveLink { return live{a} }

type live struct{ a *Adapter }

func (l live) get() *bridge {
	l.a.play.mu.Lock()
	defer l.a.play.mu.Unlock()
	return l.a.play.br
}
func (l live) Connected() bool { return l.get() != nil }

var errNotLive = core.Errf("not_playing", "no running game answers")

func (l live) Request(ctx context.Context, cmd string, args map[string]any) (map[string]any, error) {
	b := l.get()
	if b == nil {
		return nil, errNotLive
	}
	return b.request(ctx, cmd, args, 60*time.Second)
}

func (l live) Status(ctx context.Context) (map[string]any, error) {
	r, err := l.Request(ctx, "status", nil)
	if err == nil {
		l.a.play.mu.Lock()
		if l.a.play.mod != nil {
			r["mod"] = l.a.play.mod
		}
		l.a.play.mu.Unlock()
	}
	return r, err
}

func (l live) Call(ctx context.Context, fn string, args any) (any, error) {
	return l.a.callMod(ctx, fn, args, 30*time.Second)
}

func (l live) Log(n int) []string {
	p := &l.a.play
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.log[max(0, len(p.log)-n):]...)
}

func (l live) Screenshot(ctx context.Context) ([]byte, error) {
	if !l.Connected() {
		return nil, errNotLive
	}
	f := filepath.Join(l.a.data, "cache", "shot-"+core.NewID("")+".png")
	defer os.Remove(f)
	if _, err := l.a.mod(ctx, l.a.profileDir(), "shot", arg(f), "--timeout", "20"); err != nil {
		return nil, err
	}
	return os.ReadFile(f)
}

// callMod runs one of the live link's calls in the mod, through mod_eval.
func (a *Adapter) callMod(ctx context.Context, fn string, args any, wait time.Duration) (any, error) {
	return a.eval(ctx, fmt.Sprintf("import { call } from \"./src/live.ts\";\nexport default await call(%s, %s);\n", js(fn), js(args)), fn, wait)
}

// eval runs a module in the running mod and gives its default export.
func (a *Adapter) eval(ctx context.Context, code, fn string, wait time.Duration) (any, error) {
	p := &a.play
	p.call.Lock() // (the game takes one eval a mod at a time)
	defer p.call.Unlock()
	p.mu.Lock()
	b, id := p.br, p.modID
	p.mu.Unlock()
	if b == nil {
		return nil, errNotLive
	}
	r, err := b.request(ctx, "mod_eval", map[string]any{"mod": id, "code": code}, 10*time.Second)
	if err != nil {
		return nil, err
	}
	t, ok := r["ticket"].(float64)
	if !ok {
		return nil, core.Errf("game_refused", "the game did not run it: %s", js(r))
	}
	end := time.Now().Add(wait)
	for {
		r, err = b.request(ctx, "mod_job", map[string]any{"ticket": t}, 10*time.Second)
		if err != nil {
			return nil, err
		}
		if r["state"] == "done" {
			break
		}
		if time.Now().After(end) || ctx.Err() != nil {
			_, _ = b.request(ctx, "mod_drop", map[string]any{"ticket": t}, 5*time.Second)
			return nil, core.Errf("timeout", "%s did not finish in %v", fn, wait)
		}
		time.Sleep(40 * time.Millisecond)
	}
	if e, _ := r["error"].(map[string]any); e != nil {
		return nil, core.Errf("game_error", "%v", e["message"]).WithHint(cut(fmt.Sprint(e["stack"]), 400))
	}
	return r["value"], nil
}

func self() string { p, _ := os.Executable(); return p }
