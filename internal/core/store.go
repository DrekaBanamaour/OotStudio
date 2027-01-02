package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ootstudio/internal/update"
)

// Studio is the open project with its history, shared by every client. All changes go through Edit, so the UI and an
// AI agent see one state and one undo history.
type Studio struct {
	mu      sync.Mutex
	Root    string // the studio's data folder
	Engine  Engine
	dir     string
	project *Project
	scenes  []*Scene
	active  string
	rev     int64
	undo    []step
	redo    []step
	dirty   map[string]bool
	subs    map[chan Event]bool
	Jobs    *Jobs
	views   viewReqs
	mm      mmBook
	Updater *update.Updater // nil: this studio does not update itself
}

type step struct {
	Label  string
	By     string
	At     time.Time
	Before []byte
	After  []byte
}

type state struct {
	Project *Project `json:"project"`
	Scenes  []*Scene `json:"scenes"`
}

// Event tells clients something changed.
type Event struct {
	Type string `json:"type"`
	Rev  int64  `json:"rev"`
	By   string `json:"by,omitempty"`
	Data any    `json:"data,omitempty"`
}

const maxUndo = 100

// NewStudio opens the data folder.
func NewStudio(root string, e Engine) (*Studio, error) {
	if err := os.MkdirAll(filepath.Join(root, "projects"), 0o755); err != nil {
		return nil, err
	}
	s := &Studio{Root: root, Engine: e, subs: map[chan Event]bool{}, dirty: map[string]bool{}}
	s.Jobs = newJobs(s)
	s.views.wait = map[string]chan []byte{}
	return s, nil
}

// Subscribe gets events until cancel.
func (s *Studio) Subscribe() (<-chan Event, func()) {
	c := make(chan Event, 64)
	s.mu.Lock()
	s.subs[c] = true
	s.mu.Unlock()
	return c, func() {
		s.mu.Lock()
		delete(s.subs, c)
		s.mu.Unlock()
	}
}

// Clients is how many editor windows listen.
func (s *Studio) Clients() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.subs)
}

// Emit sends an event to every client; a client that does not keep up misses it.
func (s *Studio) Emit(t, by string, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emit(t, by, data)
}
func (s *Studio) emit(t, by string, data any) {
	for c := range s.subs {
		select {
		case c <- Event{Type: t, Rev: s.rev, By: by, Data: data}:
		default:
		}
	}
}

var errNoProject = Errf("no_project", "no project is open").WithHint("project_create or project_open first")

func (s *Studio) snap() []byte {
	b, _ := json.Marshal(state{s.project, s.scenes})
	return b
}

func (s *Studio) restore(b []byte) error {
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return err
	}
	s.project, s.scenes = st.Project, st.Scenes
	s.normal()
	return nil
}

// Tx is a change being made: the project and its scenes, live.
type Tx struct {
	P      *Project
	Scenes *[]*Scene
	s      *Studio
}

// Scene finds a scene by id, or the active one for "".
func (t *Tx) Scene(id string) (*Scene, error) { return find(*t.Scenes, id, t.s.active) }

func find(list []*Scene, id, active string) (*Scene, error) {
	if id == "" {
		id = active
	}
	for _, c := range list {
		if c.ID == id {
			return c, nil
		}
	}
	if id == "" {
		return nil, Errf("no_scene", "no scene is open").WithHint("scene_create, or scene_open one of scene_list")
	}
	ids := []string{}
	for _, c := range list {
		ids = append(ids, c.ID)
	}
	return nil, &Error{Code: "not_found", Message: "no scene " + id, Details: map[string]any{"scenes": ids}}
}

// Edit makes one undoable change. When f fails nothing is changed.
func (s *Studio) Edit(by, label string, f func(*Tx) (any, error)) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.project == nil {
		return nil, errNoProject
	}
	before := s.snap()
	out, err := f(&Tx{P: s.project, Scenes: &s.scenes, s: s})
	if err != nil {
		_ = s.restore(before)
		return nil, err
	}
	after := s.snap()
	if string(after) == string(before) {
		return out, nil
	}
	// (what the caller gets back is a copy, never the live state)
	if b, e := json.Marshal(out); e == nil {
		out = json.RawMessage(b)
	}
	s.undo = append(s.undo, step{label, by, time.Now(), before, after})
	if len(s.undo) > maxUndo {
		s.undo = s.undo[1:]
	}
	s.redo = nil
	s.rev++
	if err := s.write(); err != nil {
		return nil, Errf("save_failed", "the change is made but could not be saved: %v", err)
	}
	s.emit("changed", by, map[string]any{"label": label})
	return out, nil
}

// View reads the state; f must not keep or change what it is given.
func (s *Studio) View(f func(*Tx) (any, error)) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.project == nil {
		return nil, errNoProject
	}
	out, err := f(&Tx{P: s.project, Scenes: &s.scenes, s: s})
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(out)
	return json.RawMessage(b), err
}

// Copy is a deep copy of the project and its scenes, for long work outside the lock.
func (s *Studio) Copy() (*Project, []*Scene, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.project == nil {
		return nil, nil, "", errNoProject
	}
	var st state
	if err := json.Unmarshal(s.snap(), &st); err != nil {
		return nil, nil, "", err
	}
	return st.Project, st.Scenes, s.dir, nil
}

// Step undoes (or redoes) one change.
func (s *Studio) Step(by string, redo bool) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	from, to := &s.undo, &s.redo
	word := "undo"
	if redo {
		from, to, word = &s.redo, &s.undo, "redo"
	}
	if s.project == nil {
		return nil, errNoProject
	}
	if len(*from) == 0 {
		return nil, Errf("nothing", "nothing to %s", word)
	}
	st := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	*to = append(*to, st)
	b := st.Before
	if redo {
		b = st.After
	}
	if err := s.restore(b); err != nil {
		return nil, err
	}
	s.rev++
	if err := s.write(); err != nil {
		return nil, err
	}
	s.emit("changed", by, map[string]any{"label": word + ": " + st.Label})
	return map[string]any{"done": word, "change": st.Label, "undo": len(s.undo), "redo": len(s.redo)}, nil
}

// History lists the last changes, newest first.
func (s *Studio) History(n int) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]any{}
	for i := len(s.undo) - 1; i >= 0 && len(out) < n; i-- {
		out = append(out, map[string]any{"change": s.undo[i].Label, "by": s.undo[i].By, "at": s.undo[i].At.Format(time.RFC3339)})
	}
	return out
}

func (s *Studio) normal() {
	p := s.project
	if p.Materials == nil {
		p.Materials = []*Material{}
	}
	if p.Meshes == nil {
		p.Meshes = []*MeshAsset{}
	}
	if p.DataPatches == nil {
		p.DataPatches = []*DataPatch{}
	}
	if s.scenes == nil {
		s.scenes = []*Scene{}
	}
	ok := false
	for _, c := range s.scenes {
		if c.Rooms == nil {
			c.Rooms = []*Room{}
		}
		if c.Objects == nil {
			c.Objects = []*Object{}
		}
		if c.Overrides == nil {
			c.Overrides = map[string]*Override{}
		}
		ok = ok || c.ID == s.active
	}
	if !ok {
		s.active = ""
		if len(s.scenes) > 0 {
			s.active = s.scenes[0].ID
		}
	}
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if old, e := os.ReadFile(path); e == nil && string(old) == string(b) {
		return nil
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// write saves every change as it is made: project.json and scenes/<id>.json. A scene that is gone goes to trash/.
func (s *Studio) write() error {
	dir := filepath.Join(s.dir, "scenes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, c := range s.scenes {
		keep[c.ID+".json"] = true
		if err := writeJSON(filepath.Join(dir, c.ID+".json"), c); err != nil {
			return err
		}
	}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".json") && !keep[e.Name()] {
			t := filepath.Join(s.dir, "trash")
			_ = os.MkdirAll(t, 0o755)
			_ = os.Rename(filepath.Join(dir, e.Name()), filepath.Join(t, time.Now().Format("20060102-150405-")+e.Name()))
		}
	}
	return writeJSON(filepath.Join(s.dir, "project.json"), s.project)
}

// Projects lists the projects on this PC.
func (s *Studio) Projects() []map[string]any {
	out := []map[string]any{}
	es, _ := os.ReadDir(filepath.Join(s.Root, "projects"))
	for _, e := range es {
		var p Project
		f := filepath.Join(s.Root, "projects", e.Name(), "project.json")
		b, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(b, &p) != nil {
			continue
		}
		at := ""
		if i, err := os.Stat(f); err == nil {
			at = i.ModTime().Format(time.RFC3339)
		}
		sc, _ := filepath.Glob(filepath.Join(s.Root, "projects", e.Name(), "scenes", "*.json"))
		out = append(out, map[string]any{"folder": e.Name(), "id": p.ID, "name": p.Name, "game": p.Game, "scenes": len(sc), "modified": at})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["modified"].(string) > out[j]["modified"].(string) })
	return out
}

// Create makes a project and opens it.
func (s *Studio) Create(by, name, game string) error {
	folder := Slug(name)
	dir := filepath.Join(s.Root, "projects", folder)
	if _, err := os.Stat(dir); err == nil {
		return Errf("exists", "there is a project %q already", folder).WithHint("project_open it, or give another name")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	p := &Project{Format: 1, ID: "oot-studio/" + folder, Name: name, Version: "0.1.0", Engine: s.Engine.Name(), Game: game,
		Materials: DefaultMaterials()}
	return s.set(by, dir, p, nil, true)
}

// Open opens a project by its folder's name.
func (s *Studio) Open(by, folder string) error {
	if folder != filepath.Base(folder) || strings.HasPrefix(folder, ".") {
		return Errf("bad_argument", "a project is named by its folder in projects/")
	}
	dir := filepath.Join(s.Root, "projects", folder)
	b, err := os.ReadFile(filepath.Join(dir, "project.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Errf("not_found", "no project %q", folder).WithHint("project_list names them")
	} else if err != nil {
		return err
	}
	p := &Project{}
	if err := json.Unmarshal(b, p); err != nil {
		return Errf("damaged", "%s/project.json does not read: %v", folder, err)
	}
	fs, _ := filepath.Glob(filepath.Join(dir, "scenes", "*.json"))
	var scenes []*Scene
	for _, f := range fs {
		c := &Scene{}
		b, err := os.ReadFile(f)
		if err == nil {
			err = json.Unmarshal(b, c)
		}
		if err != nil { // (opening without it would send it to the trash at the next save)
			return Errf("damaged", "scenes/%s does not read: %v", filepath.Base(f), err)
		}
		scenes = append(scenes, c)
	}
	sweepTerrain(dir)
	if err := s.set(by, dir, p, scenes, false); err != nil {
		return err
	}
	s.TakeIncoming("studio")
	return nil
}

func (s *Studio) set(by, dir string, p *Project, scenes []*Scene, save bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dir, s.project, s.scenes, s.undo, s.redo, s.active = dir, p, scenes, nil, nil, p.StartScene
	s.normal()
	s.rev++
	if save {
		if err := s.write(); err != nil {
			return err
		}
	}
	_ = os.WriteFile(filepath.Join(s.Root, "last-project.txt"), []byte(filepath.Base(dir)), 0o644)
	s.emit("project", by, nil)
	return nil
}

// OpenLast opens the project used last, if it is there.
func (s *Studio) OpenLast() {
	if b, err := os.ReadFile(filepath.Join(s.Root, "last-project.txt")); err == nil {
		_ = s.Open("studio", strings.TrimSpace(string(b)))
	}
}

// SetActive opens a scene in the editor.
func (s *Studio) SetActive(by, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.project == nil {
		return errNoProject
	}
	if _, err := find(s.scenes, id, ""); err != nil {
		return err
	}
	s.active = id
	s.rev++
	s.emit("scene", by, map[string]any{"scene": id})
	return nil
}

// Full is everything the editor's window shows.
func (s *Studio) Full() any {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[string]any{"rev": s.rev, "active": s.active, "undo": len(s.undo), "redo": len(s.redo), "project": s.project, "scenes": s.scenes}
	if s.project != nil {
		m["folder"] = filepath.Base(s.dir)
	}
	b, _ := json.Marshal(m)
	return json.RawMessage(b)
}

// Rev counts the project's changes: a window whose own count differs is out of date.
func (s *Studio) Rev() int { s.mu.Lock(); defer s.mu.Unlock(); return int(s.rev) }

// Stamp changes when a file the viewport draws from does: one can be put in its place from outside the studio.
func (s *Studio) Stamp() string {
	dir, h := s.Dir(), fnv.New64a()
	if dir == "" {
		return ""
	}
	for _, d := range []string{"meshes", "textures", "terrain", "files/media"} {
		l, _ := os.ReadDir(filepath.Join(dir, filepath.FromSlash(d)))
		for _, e := range l {
			if i, err := e.Info(); err == nil && !e.IsDir() && !strings.HasSuffix(e.Name(), ".tmp") {
				fmt.Fprintf(h, "%s/%s %d %d\n", d, e.Name(), i.Size(), i.ModTime().UnixNano())
			}
		}
	}
	return fmt.Sprintf("%s %016x", filepath.Base(dir), h.Sum64())
}

// Dir is the open project's folder.
func (s *Studio) Dir() string { s.mu.Lock(); defer s.mu.Unlock(); return s.dir }

// DefaultMaterials are a new project's.
func DefaultMaterials() []*Material {
	m := func(id, name, pat, col string, r, t float64) *Material {
		return &Material{ID: id, Name: name, Pattern: pat, Color: col, Roughness: r, TileSize: t}
	}
	return []*Material{
		m("stone-brick", "Stone brick", "brick", "#b8b2a4", 0.85, 2),
		m("cobble", "Cobblestone", "cobble", "#a9a69c", 0.9, 2),
		m("planks", "Wood planks", "planks", "#b07d4c", 0.75, 2),
		m("grass", "Grass", "grass", "#6f9a45", 0.95, 4),
		m("dirt", "Dirt", "dirt", "#9a7650", 0.95, 4),
		m("sand", "Sand", "sand", "#dcc391", 0.95, 4),
		m("plaster", "Plaster", "plaster", "#e2d8c3", 0.9, 4),
		m("tiles", "Temple tiles", "tiles", "#8fa39b", 0.6, 4),
		{ID: "metal", Name: "Metal", Pattern: "metal", Color: "#a8adb3", Roughness: 0.4, Metallic: 1, TileSize: 2},
		m("grey", "Blockout grey", "flat", "#9a9a9a", 0.8, 1),
	}
}

// ---- pictures of the editor's viewport, asked of an open window ----

type viewReqs struct {
	mu   sync.Mutex
	wait map[string]chan []byte
}

// ViewShot asks an open editor window for a picture of a scene.
func (s *Studio) ViewShot(args any, wait time.Duration) ([]byte, error) {
	if s.Clients() == 0 {
		return nil, Errf("no_window", "no editor window is open to draw the viewport").WithHint("open OOT Studio's window, or use game_screenshot during a playtest")
	}
	id := NewID("v")
	c := make(chan []byte, 1)
	s.views.mu.Lock()
	s.views.wait[id] = c
	s.views.mu.Unlock()
	defer func() { s.views.mu.Lock(); delete(s.views.wait, id); s.views.mu.Unlock() }()
	s.Emit("viewshot", "", map[string]any{"id": id, "args": args})
	select {
	case b := <-c:
		return b, nil
	case <-time.After(wait):
		return nil, Errf("timeout", "the editor window did not answer in %v (is it minimised?)", wait)
	}
}

// ViewShotDone hands over the picture.
func (s *Studio) ViewShotDone(id string, b []byte) {
	s.views.mu.Lock()
	defer s.views.mu.Unlock()
	if c := s.views.wait[id]; c != nil {
		select {
		case c <- b:
		default:
		}
	}
}
