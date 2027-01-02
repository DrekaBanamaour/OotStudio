package core

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// Changes made to a project while the studio had it open, or not at all, wait for it in the project's folder as
// incoming/<name>.zip: the files that are new, and changes.json, which has the project and its scenes as they were and as
// they are to be. What was changed there is changed here; what someone has changed here meanwhile stays.

type incoming struct {
	Label string         `json:"label"`
	Was   map[string]any `json:"was"` // {"project": {}, "scenes": {id: {}}}
	Now   map[string]any `json:"now"`
}

// merge3 is mine with the changes that lead from was to now.
func merge3(mine, was, now any) any {
	if reflect.DeepEqual(was, now) {
		return mine
	}
	if reflect.DeepEqual(mine, was) {
		return now
	}
	a, ok1 := mine.(map[string]any)
	n, ok2 := now.(map[string]any)
	if ok1 && ok2 {
		w, _ := was.(map[string]any)
		out := map[string]any{}
		for k, v := range a {
			out[k] = v
		}
		for k, v := range n {
			if old, had := w[k]; !had || !reflect.DeepEqual(old, v) {
				if cur, have := a[k]; have {
					out[k] = merge3(cur, old, v)
				} else if !had || !reflect.DeepEqual(old, v) {
					out[k] = v
				}
			}
		}
		for k := range w {
			if _, still := n[k]; !still {
				delete(out, k)
			}
		}
		return out
	}
	l, ok1 := mine.([]any)
	m, ok2 := now.([]any)
	if !ok1 || !ok2 {
		return now
	}
	id := func(v any) string {
		d, _ := v.(map[string]any)
		s, _ := d["id"].(string)
		return s
	}
	by := func(l []any) map[string]any {
		out := map[string]any{}
		for _, v := range l {
			if id(v) == "" {
				return nil
			}
			out[id(v)] = v
		}
		return out
	}
	o, _ := was.([]any)
	mi, ni, wi := by(l), by(m), by(o)
	if mi == nil || ni == nil || wi == nil {
		return now
	}
	out := []any{}
	for _, v := range l {
		old, had := wi[id(v)]
		if x, still := ni[id(v)]; still {
			out = append(out, merge3(v, old, x))
		} else if !had {
			out = append(out, v)
		}
	}
	for _, v := range m {
		_, have := mi[id(v)]
		if _, had := wi[id(v)]; !have && !had {
			out = append(out, v)
		}
	}
	return out
}

var incomingFile = regexp.MustCompile(`^(terrain|woods|meshes|textures|files/media|files/data)/[A-Za-z0-9._-]+$`)

// takeIn puts one file of changes into the open project, as one change that can be undone.
func (s *Studio) takeIn(by, file string) (any, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, Errf("bad_argument", "%s: %v", filepath.Base(file), err)
	}
	defer z.Close()
	dir, in, n := s.Dir(), incoming{}, 0
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(r, 512<<20))
		r.Close()
		if err != nil {
			return nil, err
		}
		if f.Name == "changes.json" {
			d := json.NewDecoder(bytes.NewReader(b))
			if err := d.Decode(&in); err != nil {
				return nil, Errf("bad_argument", "%s: changes.json: %v", filepath.Base(file), err)
			}
			continue
		}
		if !incomingFile.MatchString(f.Name) {
			continue
		}
		to := filepath.Join(dir, filepath.FromSlash(f.Name))
		if old, err := os.ReadFile(to); err == nil && bytes.Equal(old, b) {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(to+".tmp", b, 0o644); err != nil {
			return nil, err
		}
		if err := os.Rename(to+".tmp", to); err != nil {
			return nil, err
		}
		n++
	}
	if in.Now == nil {
		return nil, Errf("bad_argument", "%s has no changes.json", filepath.Base(file))
	}
	if in.Label == "" {
		in.Label = "Changes that were waiting"
	}
	return s.Edit(by, in.Label, func(t *Tx) (any, error) {
		plain := func(v any) (out any) {
			b, _ := json.Marshal(v)
			_ = json.Unmarshal(b, &out)
			return
		}
		was, now := in.Was, in.Now
		p := merge3(plain(t.P), was["project"], now["project"])
		b, _ := json.Marshal(p)
		np := &Project{}
		if err := json.Unmarshal(b, np); err != nil {
			return nil, err
		}
		ws, _ := was["scenes"].(map[string]any)
		ns, _ := now["scenes"].(map[string]any)
		out := []*Scene{}
		done := map[string]bool{}
		for _, c := range *t.Scenes {
			done[c.ID] = true
			v, still := ns[c.ID]
			if !still {
				if _, had := ws[c.ID]; !had {
					out = append(out, c)
				}
				continue
			}
			b, _ := json.Marshal(merge3(plain(c), ws[c.ID], v))
			x := &Scene{}
			if err := json.Unmarshal(b, x); err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		ids := []string{}
		for id := range ns {
			if _, had := ws[id]; !done[id] && !had {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			b, _ := json.Marshal(ns[id])
			x := &Scene{}
			if err := json.Unmarshal(b, x); err != nil {
				return nil, err
			}
			out = append(out, x)
		}
		*t.P, *t.Scenes = *np, out
		t.s.normal()
		return map[string]any{"change": in.Label, "files": n, "scenes": len(out)}, nil
	})
}

// TakeIncoming takes in all that waits for the open project.
func (s *Studio) TakeIncoming(by string) (out []any) {
	d := filepath.Join(s.Dir(), "incoming")
	l, _ := filepath.Glob(filepath.Join(d, "*.zip"))
	// (in a folder of its own, what a studio before 1.7 would read with parts left out: those look only at the above)
	m, _ := filepath.Glob(filepath.Join(d, "1.7", "*.zip"))
	n, _ := filepath.Glob(filepath.Join(d, "1.8", "*.zip"))
	m = append(m, n...)
	l = append(l, m...)
	sort.Strings(l)
	for _, f := range l {
		r, err := s.takeIn(by, f)
		if err != nil {
			log.Printf("incoming %s: %v", filepath.Base(f), err)
			out = append(out, map[string]any{"file": filepath.Base(f), "error": err.Error()})
			_ = os.Rename(f, strings.TrimSuffix(f, ".zip")+".failed")
			continue
		}
		out = append(out, r)
		_ = os.MkdirAll(filepath.Join(d, "taken"), 0o755)
		_ = os.Rename(f, filepath.Join(d, "taken", filepath.Base(f)))
	}
	return
}

func init() {
	op("project_incoming", 0, "Takes in changes that wait in the open project's folder (incoming/*.zip: new files, and changes.json with the project and scenes as they were and as they are to be), each as one change that can be undone; what was changed here meanwhile stays. Done by itself as a project opens.", func(_ context.Context, c *Call, _ none) (any, error) {
		return map[string]any{"taken": c.S.TakeIncoming(c.By)}, nil
	})
}
