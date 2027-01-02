package longshot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/core"
)

// mayAsk are the permissions a project may have. A playtest gives them without the game asking each time. Longshot's
// unsafe ones (the game's memory and code), its own mods' and the network are not among them: a project that uses one
// does not build here.
var mayAsk = []string{"state.read", "state.write", "actors.read", "actors.write", "actors.pose", "actors.animate", "actors.spawn", "actors.remove", "actors.sound",
	"items.read", "items.grant", "input.read", "input.write", "camera.write", "content.add", "content.read", "content.patch", "storage", "settings.read", "save.flags",
	"audio", "audio.game", "audio.pad", "ui.hud", "ui.pausemenu", "ui.titlemenu", "ui.window", "ui.settings", "map.draw", "navi", "romfs.read", "stats.read",
	"gfx.world", "gfx.shader", "gfx.coat", "gfx.capture", "gfx.seen", "gfx.material", "gfx.afterdraw", "gfx.pipeline", "gfx.curve", "gfx.constants", "gfx.post", "gfx.textures", "gfx.particles",
	"hooks.observe", "hooks.change"}

// liveAsk are those a playtest with full access has from its start, for code run in it later.
var liveAsk = []string{"actors.pose", "actors.animate", "actors.remove", "actors.sound", "camera.write", "content.read", "audio.game", "ui.hud", "map.draw", "navi", "gfx.world", "gfx.coat", "gfx.post", "gfx.particles", "save.flags", "storage", "romfs.read"}

var permLine = regexp.MustCompile(`(?m)^permissions = (\[.*\])$`)

// grant adds permissions to a built mod's paper.
func grant(files map[string][]byte, more []string) {
	has, m := permsOf(files["mod.toml"]), files["mod.toml"]
	for _, p := range more {
		if !slices.Contains(has, p) {
			has = append(has, p)
		}
	}
	files["mod.toml"] = permLine.ReplaceAllLiteral(m, []byte("permissions = "+js(has)))
}

// undeclared reads the permission a finding of Longshot's checker says is missing.
var undeclared = regexp.MustCompile(`the code uses ([a-z.]+)(?:,| \()`)

// entry is the module that starts everything: the studio's own part first, then each script. A mod's modules are its
// static imports; a script that throws as it starts is named in the log and stops none of the others.
func scriptEntry(first string, l []*core.Script) []byte {
	b := &strings.Builder{}
	fmt.Fprintf(b, "// Made by OOT Studio: starts the project's own scripts.\nimport log from \"longshot/log\";\nimport %s;\n", js("./"+first))
	for i, s := range l {
		fmt.Fprintf(b, "import * as s%d from %s;\n", i, js("./user/"+s.ID+".ts"))
	}
	b.WriteString("\nconst start = (name: string, m: object): void => {\n  const f = (m as { default?: unknown }).default;\n  if (typeof f !== \"function\") return;\n" +
		"  const bad = (e: unknown): void => { log.error(`script ${name}: ${e}\\n${(e as Error)?.stack ?? \"\"}`); };\n" +
		"  try { Promise.resolve(f()).catch(bad); } catch (e) { bad(e); }\n};\n")
	for i, s := range l {
		fmt.Fprintf(b, "start(%s, s%d);\n", js(s.ID), i)
	}
	return []byte(b.String())
}

// ownFiles puts the project's own files in the mod.
func (c *compiler) ownFiles() {
	l, err := core.ModFiles(c.dir)
	if err != nil {
		c.problem("error", "", "the project's files: %v", err)
		return
	}
	names := []string{}
	for n := range l {
		names = append(names, n)
	}
	sort.Strings(names)
	used := map[string]bool{} // (the title's old videos and what one is made of stay in the project)
	if t := c.p.Title; t != nil {
		used[t.Logo], used[t.Video], used[t.Music] = true, true, true
		for _, y := range t.Layers {
			used[y.File] = true
		}
	}
	for _, n := range names {
		if strings.HasPrefix(n, "media/title-") && !used[n] || strings.HasPrefix(n, "media/world-") { // (the map goes into the game's own file)
			continue
		}
		if d := c.p.Days; c.release && d != nil && d.Numerals != nil && d.Numerals.OfGame && strings.HasPrefix(n, d.Numerals.Dir) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(c.dir, "files", filepath.FromSlash(n)))
		if err != nil {
			c.problem("error", "", "%v", err)
			continue
		}
		if c.files[n] != nil || n == "data/studio.json" || n == "data/content.json" || strings.HasPrefix(n, "patches/placements-") || strings.HasPrefix(n, "patches/data-") {
			c.problem("error", "", "the project's own file %s has a name the studio's build uses", n)
			continue
		}
		c.files[n] = b
		if strings.HasPrefix(n, "patches/") {
			c.rep.Patches++
		}
	}
}

var (
	wholeModule = regexp.MustCompile(`(?m)^\s*export default\b`)
	apiModules  = []string{"game", "player", "actors", "items", "world", "camera", "audio", "navi", "map", "log", "time", "storage", "content", "stats"}
)

// runModule makes a module of a piece of code: the parts of the API it names are imported for it.
func runModule(code string) string {
	if wholeModule.MatchString(code) {
		return code
	}
	b, body := &strings.Builder{}, []string{}
	for _, l := range strings.Split(code, "\n") { // (its own imports stay at the top)
		if strings.HasPrefix(strings.TrimSpace(l), "import ") {
			b.WriteString(l + "\n")
		} else {
			body = append(body, l)
		}
	}
	own, text := b.String(), strings.Join(body, "\n")
	for _, m := range apiModules {
		if regexp.MustCompile(`(^|[^\w.$])`+m+`\.`).MatchString(text) && !regexp.MustCompile(`\b`+m+`\b[^"]*from`).MatchString(own) &&
			!regexp.MustCompile(`\b(const|let|var) `+m+`\b`).MatchString(text) {
			fmt.Fprintf(b, "import %s from \"longshot/%s\";\n", m, m)
		}
	}
	if regexp.MustCompile(`(^|[^\w.$])input\.`).MatchString(text) && !strings.Contains(own, "longshot/input") {
		b.WriteString("import * as input from \"longshot/input\";\n")
	}
	if !regexp.MustCompile(`\breturn\b`).MatchString(text) && !strings.ContainsAny(strings.TrimRight(strings.TrimSpace(text), ";"), ";\n") {
		text = "return (" + strings.TrimRight(strings.TrimSpace(text), ";") + ");" // (one expression: its value)
	}
	fmt.Fprintf(b, "export default (await (async () => {\n%s\n})()) ?? null;\n", text)
	return b.String()
}

// Run runs a piece of code in the running mod.
func (l live) Run(ctx context.Context, code string, wait time.Duration) (any, error) {
	return l.a.eval(ctx, runModule(code), "the code", wait)
}
