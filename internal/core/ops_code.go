package core

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Script is code of the project's own that runs in the game: a TypeScript module over the engine's modding API.
type Script struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Source  string `json:"source"`
	Enabled bool   `json:"enabled"`
}

const maxScript = 256 << 10

// Script finds a script by id.
func (p *Project) Script(id string) *Script {
	for _, s := range p.Scripts {
		if s.ID == id {
			return s
		}
	}
	return nil
}

// ScriptStart is what a new script holds.
const ScriptStart = `import game from "longshot/game";
import player from "longshot/player";
import log from "longshot/log";

export default function start() {
  // Runs once as the mod starts. This says when Link lands in a map.
  game.mapLoaded.on(() => {
    const p = player.state();
    log.info("in " + game.state().map + ", hearts " + (p ? p.life / 4 : "?"));
  });
}
`

// FileFolders are the folders of the mod a project may put files of its own in.
var FileFolders = []string{"romfs/", "patches/", "data/", "media/", "strings/"}

func modFile(p string) (string, error) {
	c := path.Clean(strings.ReplaceAll(p, "\\", "/"))
	for _, f := range FileFolders {
		if strings.HasPrefix(c, f) && len(c) < 240 && !strings.ContainsAny(c, ":*?\"<>|\x00") {
			return c, nil
		}
	}
	return "", Errf("bad_argument", "%q is not a place for a file of the mod", p).WithHint("a path under " + strings.Join(FileFolders, ", "))
}

// ModFiles are the project's own files for the mod, by their path in it.
func ModFiles(projectDir string) (map[string]int64, error) {
	root, out := filepath.Join(projectDir, "files"), map[string]int64{}
	err := filepath.WalkDir(root, func(f string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, f)
			i, err := d.Info()
			if err != nil {
				return err
			}
			out[filepath.ToSlash(rel)] = i.Size()
		}
		return nil
	})
	return out, err
}

func init() {
	op("batch", 0, "Runs up to 100 other tools in order in one call: the quick way through many small steps. Stops at the first that fails unless keepGoing. What ran before a failure stays (undo takes it back). Pictures are left out of the answers: ask for those on their own.", func(ctx context.Context, c *Call, in struct {
		Steps []struct {
			Tool      string         `json:"tool" req:"1"`
			Arguments map[string]any `json:"arguments"`
		} `json:"steps" req:"1"`
		KeepGoing bool `json:"keepGoing"`
	}) (any, error) {
		if len(in.Steps) == 0 || len(in.Steps) > 100 {
			return nil, Errf("bad_argument", "1 to 100 steps")
		}
		out, failed := []any{}, 0
		for i, s := range in.Steps {
			r := map[string]any{"step": i, "tool": s.Tool}
			var v any
			var err error
			if s.Tool == "batch" {
				err = Errf("bad_argument", "a batch holds no batch")
			} else {
				v, err = c.S.Do(ctx, c.By, s.Tool, jsonOf(s.Arguments))
			}
			if err != nil {
				r["error"] = AsError(err)
				failed++
			} else if m, ok := v.(Image); ok {
				r["result"] = map[string]any{"picture": "left out", "info": m.Info}
			} else {
				r["result"] = v
			}
			if out = append(out, r); err != nil && !in.KeepGoing {
				break
			}
		}
		return map[string]any{"ran": len(out), "of": len(in.Steps), "failed": failed, "results": out}, nil
	})

	// ---- code of the project's own ----
	op("api_search", read, "Looks things up in the engine's modding API, as the player's own copy documents it: functions, events and types for script_write and game_run, each with its module, signature, permission and notes. Search by word (damage, minimap, camera) or an exact name (PlayerState).", func(ctx context.Context, c *Call, in struct {
		Query string `json:"query" req:"1"`
		Limit int    `json:"limit" doc:"12 when left out."`
	}) (any, error) {
		if in.Limit <= 0 {
			in.Limit = 12
		}
		return c.S.Engine.APISearch(ctx, in.Query, min(in.Limit, 60))
	})
	op("script_list", read, "The project's own scripts.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			l := []any{}
			for _, s := range t.P.Scripts {
				l = append(l, map[string]any{"id": s.ID, "name": s.Name, "enabled": s.Enabled, "lines": strings.Count(s.Source, "\n") + 1})
			}
			return map[string]any{"scripts": l}, nil
		})
	})
	op("script_read", read, "A script's source.", func(_ context.Context, c *Call, in struct {
		Script string `json:"script" req:"1"`
	}) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			if s := t.P.Script(in.Script); s != nil {
				return clone(s), nil
			}
			return nil, Errf("not_found", "no script %s", in.Script).WithHint("script_list")
		})
	})
	op("script_write", 0, "Writes a script of the project's own: any gameplay the modding API allows (enemies, items, quests, HUD, cameras, rules). TypeScript; its default export is a function called once as the mod starts, which sets up events (game.update.on(...)). Modules are longshot/* (api_search) and other scripts (./other-id.ts); there is no import(). project_build checks it and finds the permissions it needs. With no script given, makes a new one.", func(_ context.Context, c *Call, in struct {
		Script  string  `json:"script" doc:"An id, to change that script."`
		Name    *string `json:"name"`
		Source  *string `json:"source" doc:"The whole source."`
		Find    *string `json:"find" doc:"Instead of source: a piece of the text now there, found once,"`
		Replace *string `json:"replace" doc:"and what takes its place."`
		Enabled *bool   `json:"enabled"`
	}) (any, error) {
		return c.S.Edit(c.By, "Write script", func(t *Tx) (any, error) {
			s := t.P.Script(in.Script)
			if s == nil {
				if in.Script != "" {
					return nil, Errf("not_found", "no script %s", in.Script).WithHint("leave script out to make a new one")
				}
				if len(t.P.Scripts) >= 64 {
					return nil, Errf("limit", "a project has at most 64 scripts")
				}
				s = &Script{Name: "Script", Source: ScriptStart, Enabled: true}
				if in.Name != nil {
					s.Name = strings.TrimSpace(*in.Name)
				}
				for n := 1; ; n++ {
					if s.ID = Slug(s.Name); n > 1 {
						s.ID += "-" + itoa(n)
					}
					if t.P.Script(s.ID) == nil {
						break
					}
				}
				t.P.Scripts = append(t.P.Scripts, s)
			}
			if in.Name != nil {
				if s.Name = strings.TrimSpace(*in.Name); s.Name == "" || len(s.Name) > 60 {
					return nil, Errf("bad_argument", "a script's name is 1 to 60 characters")
				}
			}
			if in.Find != nil {
				if n := strings.Count(s.Source, *in.Find); in.Source != nil || in.Replace == nil || *in.Find == "" || n != 1 {
					return nil, Errf("bad_argument", "find is in the source %d times: it takes a piece found once, with replace and no source", n)
				}
				s.Source = strings.Replace(s.Source, *in.Find, *in.Replace, 1)
			}
			if in.Source != nil {
				s.Source = *in.Source
			}
			if len(s.Source) > maxScript {
				return nil, Errf("limit", "a script is at most 256 kB")
			}
			if in.Enabled != nil {
				s.Enabled = *in.Enabled
			}
			return map[string]any{"id": s.ID, "name": s.Name, "enabled": s.Enabled, "lines": strings.Count(s.Source, "\n") + 1, "next": "project_build checks it; in a playtest, playtest_apply brings it in"}, nil
		})
	})
	op("script_delete", 0, "Takes a script out of the project. Undo brings it back.", func(_ context.Context, c *Call, in struct {
		Script string `json:"script" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete script", func(t *Tx) (any, error) {
			for i, s := range t.P.Scripts {
				if s.ID == in.Script {
					t.P.Scripts = append(t.P.Scripts[:i:i], t.P.Scripts[i+1:]...)
					return map[string]any{"deleted": s.ID}, nil
				}
			}
			return nil, Errf("not_found", "no script %s", in.Script)
		})
	})

	// ---- files of the project's own ----
	op("mod_file_list", read, "The project's own files that go into the mod as they are.", func(_ context.Context, c *Call, _ none) (any, error) {
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		l, err := ModFiles(dir)
		return map[string]any{"files": l, "folders": FileFolders}, err
	})
	op("mod_file_write", 0, "Puts a file into the mod as it is, for what no other tool makes: romfs/ (a file the game reads in place of its own, or a new one), patches/ (a Longshot patch as JSON), data/ and media/ (what scripts read: JSON, pictures, sounds), strings/. Give text, base64, or from, a file on this PC. Only your own work: never a file of the game's unchanged. Not covered by undo.", func(_ context.Context, c *Call, in struct {
		Path   string `json:"path" req:"1"`
		Text   string `json:"text"`
		Base64 string `json:"base64"`
		From   string `json:"from" doc:"A file on this PC, whole path."`
	}) (any, error) {
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		rel, err := modFile(in.Path)
		if err != nil {
			return nil, err
		}
		n := 0
		for _, s := range []string{in.Text, in.Base64, in.From} {
			if s != "" {
				n++
			}
		}
		if n != 1 {
			return nil, Errf("bad_argument", "one of text, base64 and from")
		}
		b := []byte(in.Text)
		if in.Base64 != "" {
			if b, err = base64.StdEncoding.DecodeString(in.Base64); err != nil {
				return nil, Errf("bad_argument", "base64: %v", err)
			}
		} else if in.From != "" {
			i, err := os.Stat(in.From)
			if err != nil || !i.Mode().IsRegular() || i.Size() > 256<<20 {
				return nil, Errf("missing_file", "%s is not a file of at most 256 MB", in.From)
			}
			if b, err = os.ReadFile(in.From); err != nil {
				return nil, Errf("missing_file", "%v", err)
			}
		}
		if strings.HasSuffix(rel, ".json") && !json.Valid(b) {
			return nil, Errf("bad_argument", "%s is not JSON", rel)
		}
		to := filepath.Join(dir, "files", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(to, b, 0o644); err != nil {
			return nil, err
		}
		return map[string]any{"path": rel, "bytes": len(b), "next": "it is in the next build; files the game reads at its start need a restart"}, nil
	})
	op("mod_file_delete", destroys, "Takes one of the project's own files out of the mod. Needs confirm: undo does not bring it back.", func(_ context.Context, c *Call, in struct {
		Path    string `json:"path" req:"1"`
		Confirm bool   `json:"confirm"`
	}) (any, error) {
		_, _, dir, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		rel, err := modFile(in.Path)
		if err != nil {
			return nil, err
		}
		f := filepath.Join(dir, "files", filepath.FromSlash(rel))
		if i, err := os.Stat(f); err != nil || !i.Mode().IsRegular() {
			return nil, Errf("not_found", "no file %s", rel).WithHint("mod_file_list")
		}
		if err := confirmed(in.Confirm, "delete "+rel+" for good?", nil); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": rel}, os.Remove(f)
	})

	// ---- the running game, anything ----
	op("game_run", 0, "Runs TypeScript in the running playtest and answers with what it returns: the way to do or read anything in the game that has no tool of its own. Write a body with return; await works. game, player, actors, items, world, camera, input, audio, navi, map, log and time (the modules longshot/*) are there without an import; or write a whole module with an export default. api_search has every call. A PermissionError means: start the playtest with fullAccess.", func(ctx context.Context, c *Call, in struct {
		Code    string  `json:"code" req:"1"`
		Seconds float64 `json:"seconds" doc:"How long to wait for it, 20 when left out, at most 120."`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		if in.Seconds <= 0 {
			in.Seconds = 20
		}
		v, err := l.Run(ctx, in.Code, time.Duration(min(120, in.Seconds)*float64(time.Second)))
		return map[string]any{"value": v}, err
	})
	op("game_player", 0, "Changes Link in the running game: hearts, rupees, magic, speed, his age. Life is in quarter hearts. The playtest's save is a copy.", func(ctx context.Context, c *Call, in struct {
		Life    *int     `json:"life"`
		MaxLife *int     `json:"maxLife"`
		Rupees  *int     `json:"rupees"`
		Magic   bool     `json:"refillMagic"`
		Speed   *float64 `json:"speed" doc:"Times his own speed; 1 gives it back."`
		Age     string   `json:"age" enum:"child,adult"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "changePlayer", in)
	})
	op("game_item", 0, "Gives Link an item in the running game, takes it away, or says how many he has. Items go by the game's names (asset_search type items), such as Item_Ocarina_Fairy.", func(ctx context.Context, c *Call, in struct {
		Item  string `json:"item" req:"1"`
		Do    string `json:"do" req:"1" enum:"give,take,count"`
		Count int    `json:"count" doc:"1 when left out."`
	}) (any, error) {
		if !itemRe.MatchString(in.Item) {
			return nil, Errf("bad_argument", "%q is no item's name", in.Item)
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "item", map[string]any{"item": in.Item, "do": in.Do, "count": max(1, in.Count)})
	})
	op("game_flag", 0, "Reads flags of the running game's save (what has happened, what is owned, counters), or sets one with value. Names are the game's own, such as HavePlayedEvent.Dm_Kokiri_0145.", func(ctx context.Context, c *Call, in struct {
		Names []string `json:"names" req:"1"`
		Value *float64 `json:"value" doc:"Sets the one flag named; a yes or no flag is 1 or 0."`
	}) (any, error) {
		if len(in.Names) == 0 || len(in.Names) > 200 || in.Value != nil && len(in.Names) != 1 {
			return nil, Errf("bad_argument", "1 to 200 names, and one alone to set it")
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "flags", in)
	})
	op("game_event", 0, "Starts one of the game's own events (a cutscene, a conversation) in the running game, by name.", func(ctx context.Context, c *Call, in struct {
		Name string `json:"name" req:"1"`
	}) (any, error) {
		if !eventRe.MatchString(in.Name) {
			return nil, Errf("bad_argument", "an event's name is 1 to 79 letters, digits and _")
		}
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "event", in)
	})
	op("game_travel", 0, "Takes Link to any of the game's maps in the running game (map_list). game_go takes him to a scene or a point.", func(ctx context.Context, c *Call, in struct {
		Map string `json:"map" req:"1"`
	}) (any, error) {
		l, err := c.live()
		if err != nil {
			return nil, err
		}
		return l.Call(ctx, "travel", in)
	})
}
