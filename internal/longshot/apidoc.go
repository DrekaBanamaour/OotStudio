package longshot

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ootstudio/internal/core"
)

// apiEntry is one thing of the modding API: a function, an event, a type.
type apiEntry struct {
	Module     string `json:"module"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Signature  string `json:"signature"`
	Permission string `json:"permission,omitempty"`
	Doc        string `json:"doc,omitempty"`
}

var (
	apiModule = regexp.MustCompile(`^declare module "([^"]+)" \{`)
	apiDecl   = regexp.MustCompile(`^\s+(?:export )?(?:declare )?(?:abstract )?(function|const|interface|type|class|enum|namespace) ([A-Za-z0-9_$]+)`)
	apiPerm   = regexp.MustCompile(`@permission ([^\n]+)`)
	apiLink   = regexp.MustCompile(`\{@link ([^}|]+)(?:\|[^}]*)?\}`)
)

// readAPI reads the declarations Longshot writes for mod authors.
func readAPI(src string) []apiEntry {
	var out []apiEntry
	lines := strings.Split(strings.ReplaceAll(src, "\r", ""), "\n")
	mod, doc, spaces := "", "", []string{}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		if m := apiModule.FindStringSubmatch(l); m != nil {
			mod, doc, spaces = m[1], "", nil
			continue
		}
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "/**") {
			var b []string
			for ; i < len(lines); i++ {
				x := strings.TrimSpace(lines[i])
				b = append(b, strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(x, "/**"), "* "), "*/")))
				if strings.HasSuffix(x, "*/") {
					break
				}
			}
			doc = strings.TrimSpace(strings.Join(b, "\n"))
			continue
		}
		if t == "}" && len(spaces) > 0 && strings.HasPrefix(l, strings.Repeat("  ", len(spaces))+"}") {
			spaces = spaces[:len(spaces)-1]
		}
		m := apiDecl.FindStringSubmatch(l)
		if m == nil {
			if t != "" {
				doc = ""
			}
			continue
		}
		e := apiEntry{Module: mod, Name: strings.Join(append(append([]string{}, spaces...), m[2]), "."), Kind: m[1]}
		// (to its end: the line that closes every bracket it opens)
		depth, sig := 0, []string{}
		for j := i; j < len(lines) && len(sig) < 400; j++ {
			sig = append(sig, strings.TrimRight(lines[j], " "))
			depth += strings.Count(lines[j], "{") + strings.Count(lines[j], "(") - strings.Count(lines[j], "}") - strings.Count(lines[j], ")")
			if m[1] == "namespace" || depth <= 0 && (strings.HasSuffix(lines[j], ";") || strings.HasSuffix(lines[j], "}")) {
				if m[1] != "namespace" {
					i = j
				}
				break
			}
		}
		if m[1] == "namespace" {
			spaces = append(spaces, m[2])
			doc = ""
			continue
		}
		e.Signature = strings.TrimSpace(strings.Join(sig, "\n"))
		if p := apiPerm.FindStringSubmatch(doc); p != nil && strings.TrimSpace(p[1]) != "none" {
			e.Permission = strings.TrimSpace(p[1])
		}
		e.Doc = apiLink.ReplaceAllString(doc, "$1")
		doc = ""
		if m[2] != "namespace" {
			out = append(out, e)
		}
	}
	return out
}

func searchAPI(all []apiEntry, q string, limit int) map[string]any {
	words := strings.Fields(strings.ToLower(q))
	type hit struct {
		e apiEntry
		n int
	}
	var hits []hit
	for _, e := range all {
		name, sig, doc, mod := strings.ToLower(e.Name), strings.ToLower(e.Signature), strings.ToLower(e.Doc), strings.ToLower(e.Module)
		n := 0
		for _, w := range words {
			k := 0
			switch {
			case name == w || strings.HasSuffix(name, "."+w) || mod+"."+name == "longshot/"+w:
				k = 100
			case strings.Contains(name, w):
				k = 30
			case strings.HasSuffix(mod, "/"+w):
				k = 20
			case strings.Contains(sig, w):
				k = 8
			case strings.Contains(doc, w):
				k = 4
			}
			if k == 0 {
				n = 0
				break
			}
			n += k
		}
		if n > 0 {
			if e.Kind == "function" || e.Kind == "const" {
				n += 3
			}
			hits = append(hits, hit{e, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n > hits[j].n })
	out := []apiEntry{}
	for i, h := range hits {
		if i == limit {
			break
		}
		if e := h.e; i >= 5 || len(e.Signature) > 6000 { // (the best whole, the rest in short)
			e.Signature, e.Doc = cut(e.Signature, 500), cut(e.Doc, 300)
			h.e = e
		}
		out = append(out, h.e)
	}
	return map[string]any{"total": len(hits), "entries": out}
}

func cut(s string, n int) string {
	if len(s) > n {
		return strings.ToValidUTF8(s[:n], "") + " ..."
	}
	return s
}

// APISearch looks in the API as the player's own Longshot declares it.
func (a *Adapter) APISearch(ctx context.Context, q string, limit int) (any, error) {
	a.apiMu.Lock()
	defer a.apiMu.Unlock()
	if a.api == nil {
		dir := filepath.Join(a.data, "cache", "api-"+filepath.Base(a.version))
		f := filepath.Join(dir, "types", "longshot.d.ts")
		if !isFile(f) {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			toml := "id = \"oot-studio/api\"\nname = \"API\"\nversion = \"0.1.0\"\napi = \"0.1\"\n\n[game]\nbuilds = [\"*\"]\n"
			if err := os.WriteFile(filepath.Join(dir, "mod.toml"), []byte(toml), 0o644); err != nil {
				return nil, err
			}
			if _, err := a.mod(ctx, a.profile, "types", arg(dir)); err != nil {
				return nil, err
			}
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, core.Errf("engine_failed", "Longshot wrote no description of its API: %v", err)
		}
		a.api = readAPI(string(b))
	}
	return searchAPI(a.api, q, limit), nil
}
