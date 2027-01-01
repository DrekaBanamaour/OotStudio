// Package longshot is the studio's engine adapter for Longshot: it drives the player's own Longshot.exe (`mod ...`: its
// asset reader, checker, packer and dev run) and talks to the running game over its control bridge.
package longshot

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ootstudio/internal/core"
)

// Adapter is the engine.
type Adapter struct {
	data string // the studio's data folder

	mu       sync.Mutex
	root     string // Longshot's own folder
	exe      string
	version  string
	profile  string // the player's: read, never written
	problem  string
	maps     []core.MapInfo
	mapCache map[string]*core.MapData
	lists    map[string][]map[string]any
	files    []string

	catalog  sync.Mutex // one export at a time
	reading  sync.Mutex // one reading of the lists at a time
	building sync.Mutex

	play playState

	apiMu  sync.Mutex
	api    []apiEntry // the modding API
	events []string
	full   bool // the playtest running, or the next, has full access

	extra func(files map[string][]byte) error // what a test adds to the next builds
}

type config struct {
	LongshotFolder string `json:"longshotFolder,omitempty"`
	LongshotExe    string `json:"longshotExe,omitempty"`
	Profile        string `json:"profile,omitempty"`
}

// New finds Longshot. data is the studio's folder: caches, the playtest profile and settings.json.
func New(data string) *Adapter {
	a := &Adapter{data: data, mapCache: map[string]*core.MapData{}, lists: map[string][]map[string]any{}}
	a.play.phase = "stopped"
	a.locate()
	return a
}

// Name is the adapter's.
func (a *Adapter) Name() string { return "longshot" }

func isFile(p string) bool { i, err := os.Stat(p); return err == nil && !i.IsDir() }
func isDir(p string) bool  { i, err := os.Stat(p); return err == nil && i.IsDir() }

// locate finds the folder, the version the player's profile uses, and its program.
func (a *Adapter) locate() {
	a.mu.Lock()
	defer a.mu.Unlock()
	var c config
	if b, err := os.ReadFile(filepath.Join(a.data, "settings.json")); err == nil {
		if err := json.Unmarshal(b, &c); err != nil {
			a.problem = "settings.json does not read: " + err.Error()
			return
		}
	}
	a.root = c.LongshotFolder
	if a.root == "" {
		a.root = filepath.Join(os.Getenv("LOCALAPPDATA"), "Longshot")
	}
	a.profile = c.Profile
	if a.profile == "" {
		a.profile = filepath.Join(a.root, "data", "profiles", "default")
	}
	a.exe, a.problem = c.LongshotExe, ""
	if a.exe == "" {
		var p struct {
			Version string `json:"version"`
		}
		b, err := os.ReadFile(filepath.Join(a.profile, "profile.json"))
		if err != nil {
			a.problem = "Longshot was not found in " + a.root + ": install it and play once, or name its folder in " + filepath.Join(a.data, "settings.json") + " (longshotFolder)"
			return
		}
		_ = json.Unmarshal(b, &p)
		a.version = p.Version
		a.exe = filepath.Join(a.root, "data", "versions", filepath.Base(p.Version), "Longshot.exe")
	}
	if !isFile(a.exe) {
		a.problem = "Longshot's program is not at " + a.exe
	}
}

// shaderDir is a folder for NVIDIA's driver to keep compiled shaders in: the playtests' or the studio's own window's.
func shaderDir(whose string) string {
	l := os.Getenv("LOCALAPPDATA")
	if runtime.GOOS != "windows" || l == "" {
		return ""
	}
	d := filepath.Join(l, "OOTStudio", "shaders", whose)
	if os.MkdirAll(filepath.Join(d, "GLCache"), 0o755) != nil {
		return ""
	}
	return d
}

// OwnShaders has the studio's own window keep its shaders apart: opening the shared folder is what has it emptied.
func OwnShaders() {
	if d := shaderDir("window"); d != "" && os.Getenv("__GL_SHADER_DISK_CACHE_PATH") == "" {
		_ = os.Setenv("__GL_SHADER_DISK_CACHE_PATH", d)
	}
}

func (a *Adapter) env() []string {
	e := os.Environ()
	if d := filepath.Join(a.root, "cache", "longshot-builder"); isDir(d) && os.Getenv("LONGSHOT_CACHE") == "" {
		e = append(e, "LONGSHOT_CACHE="+d)
	}
	// (NVIDIA's driver keeps the game's shaders, compiled, in a folder all programs share, and when it holds more than a
	// gigabyte, which this game's alone are, it empties it as one of them starts: ten minutes of compiling at each start.
	// A playtest has a folder no other program opens, with room enough)
	if d := shaderDir("game"); d != "" {
		e = slices.DeleteFunc(e, func(s string) bool { return strings.HasPrefix(strings.ToUpper(s), "__GL_SHADER_DISK_CACHE") })
		e = append(e, "__GL_SHADER_DISK_CACHE=1", "__GL_SHADER_DISK_CACHE_PATH="+d, "__GL_SHADER_DISK_CACHE_SIZE=10737418240", "__GL_SHADER_DISK_CACHE_SKIP_CLEANUP=1")
	}
	return e
}

func (a *Adapter) command(ctx context.Context, args ...string) (*exec.Cmd, error) {
	if a.problem != "" {
		return nil, core.Errf("engine_missing", "%s", a.problem)
	}
	name := a.exe
	if runtime.GOOS != "windows" { // (the studio's own tests, under Wine)
		args, name = append([]string{a.exe}, args...), "wine"
	}
	c := exec.CommandContext(ctx, name, args...)
	c.Env = a.env()
	c.Dir = filepath.Dir(a.exe)
	c.WaitDelay = 5 * time.Second
	hide(c)
	return c, nil
}

// arg is a path as the tool takes it.
func arg(p string) string {
	if runtime.GOOS != "windows" && strings.HasPrefix(p, "/") {
		return "Z:" + strings.ReplaceAll(p, "/", "\\")
	}
	return p
}

type answer struct {
	OK      bool            `json:"ok"`
	Command string          `json:"command"`
	Result  json.RawMessage `json:"result"`
	Notes   []string        `json:"notes"`
	Error   *struct {
		Code string `json:"code"`
		Text string `json:"text"`
	} `json:"error"`
}

// mod runs `Longshot.exe --profile P --output json mod ...` and reads its one document.
func (a *Adapter) mod(ctx context.Context, profile string, args ...string) (*answer, error) {
	c, err := a.command(ctx, append([]string{"--profile", arg(profile), "--output", "json", "mod"}, args...)...)
	if err != nil {
		return nil, err
	}
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	runErr := c.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r := &answer{}
	b := out.Bytes()
	if i := bytes.IndexByte(b, '{'); i >= 0 {
		if e := json.NewDecoder(bytes.NewReader(b[i:])).Decode(r); e == nil {
			if !r.OK && r.Error != nil {
				return r, core.Errf("engine_"+r.Error.Code, "%s", strings.TrimSpace(r.Error.Text))
			}
			return r, nil
		}
	}
	t := strings.TrimSpace(errs.String() + "\n" + out.String())
	if len(t) > 600 {
		t = "..." + t[len(t)-600:]
	}
	if runErr != nil {
		return nil, core.Errf("engine_failed", "Longshot's mod %s: %v: %s", args[0], runErr, t)
	}
	return nil, core.Errf("engine_failed", "Longshot's mod %s gave no answer: %s", args[0], t)
}

func lines(r io.Reader, f func(string)) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 64<<10), 4<<20)
	for s.Scan() {
		f(strings.TrimRight(s.Text(), "\r"))
	}
	_, _ = io.Copy(io.Discard, r) // (a line past the buffer: the program must not block on a full pipe)
}
