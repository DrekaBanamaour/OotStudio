package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/longshot"
)

// zoneLook writes down what the game has for a map: which files, which rows of its lists, what its settings name. It is
// what a map of the studio's own has to have too. It starts no game and writes only under data/zonelook.
func zoneLook(root string) bool {
	dir := filepath.Join(root, "zonelook")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		die(err)
	}
	f, err := os.Create(filepath.Join(dir, "report-2.txt"))
	if err != nil {
		die(err)
	}
	defer f.Close()
	ctx := context.Background()
	say := func(s string, a ...any) { fmt.Fprintf(io.MultiWriter(f), s+"\r\n", a...) }
	head := func(s string, a ...any) {
		say("\r\n==== "+s, a...)
		fmt.Printf("  "+s+"\r\n", a...)
	}
	eng := longshot.New(root)
	say("OOT Studio %s, a look at the game's maps, %s", version, time.Now().Format(time.RFC3339))
	x, err := eng.GameIndex()
	if err != nil {
		say("RESULT  the index: %v", err)
		return false
	}
	text := func(v any, max int) string {
		var b bytes.Buffer
		e := json.NewEncoder(&b)
		e.SetEscapeHTML(false)
		_ = e.Encode(v)
		s := strings.TrimSpace(b.String())
		if len(s) > max {
			s = s[:max] + fmt.Sprintf(" ...(%d)", len(s))
		}
		return s
	}
	read := map[string]any{}
	get := func(n string) any {
		if v, ok := read[n]; ok {
			return v
		}
		v, err := eng.DataRead(ctx, n)
		if err != nil {
			say("!! %s: %v", n, err)
			v = nil
		}
		read[n] = v
		return v
	}
	put := func(n string, v any) { // (a whole document beside the report, when it is long)
		b, _ := json.Marshal(v)
		_ = os.WriteFile(filepath.Join(dir, n+".json"), b, 0o644)
		say("  %s.json: %d bytes", n, len(b))
	}
	head("the settings of every map")
	all := map[string]any{}
	maps := []string{}
	for _, g := range x.Files {
		if s, ok := strings.CutPrefix(g.Name, "Banc/GameBancParam/"); ok {
			m := strings.SplitN(s, ".", 2)[0]
			maps = append(maps, m)
			all[m] = get(g.Name)
		}
	}
	put("banc-params", all)
	other := map[string]any{}
	for _, g := range x.Files {
		if strings.HasPrefix(g.Name, "WorldMgr/") || strings.HasPrefix(g.Name, "Scene/Component/DungeonParam/") || strings.HasPrefix(g.Name, "Foliage/ResFoliageScene/") {
			other[g.Name] = get(g.Name)
		}
	}
	put("worlds", other)

	head("the lists made of the maps")
	for _, g := range x.Files {
		if !strings.Contains(g.Name, "BancBasedResource") {
			continue
		}
		v := get(g.Name)
		say("---- %s: %s", g.Name, text(v, 700))
		if d, ok := v.(map[string]any); ok {
			for _, m := range []string{"DinolfosStage", "Demo_ShootingLocation_Tapestry_ED", "KokiriForest_Child", "SageRoom"} {
				if w, ok := d[m]; ok {
					say("  %s: %s", m, text(w, 3500))
				}
			}
			for _, k := range keys(d) {
				if _, ok := all[k]; !ok {
					say("  %s: %s", k, text(d[k], 900))
				}
			}
		}
	}

	head("the rows of the events that change the map")
	for _, g := range x.Files {
		if !strings.HasPrefix(g.Name, "RSDB/") || strings.Contains(g.Name, "XLink") || strings.Contains(g.Name, "Actor") {
			continue
		}
		l, _ := get(g.Name).([]any)
		n := 0
		for _, r := range l {
			d, _ := r.(map[string]any)
			id := fmt.Sprint(d["__RowId"])
			if strings.HasPrefix(id, "Dm_SY_BancChange") || strings.Contains(g.Name, "Location") || strings.Contains(g.Name, "GameBancInfo") {
				if n++; n < 90 {
					say("  %s %s", strings.SplitN(g.Name, ".", 2)[0], text(d, 1500))
				}
			}
		}
	}

	head("the ways out of some maps: the logic that watches them, and all it names")
	for _, m := range []string{"KokiriForest/KokiriForest_Child", "LostWood/LostWood_Child", "SageRoom/SageRoom", "IceCavern/IceCavern"} {
		by := map[string]map[string]any{}
		groups := []any{}
		for _, l := range []string{"_Dynamic", "_Static"} {
			d, _ := get("Banc/" + m + l + ".bcett.byml.zs").(map[string]any)
			as, _ := d["Actors"].([]any)
			for _, v := range as {
				o, _ := v.(map[string]any)
				by[fmt.Sprint(o["Hash"])] = o
			}
			gs, _ := d["AiGroups"].([]any)
			groups = append(groups, gs...)
		}
		shown := 0
		for _, g := range groups {
			s := text(g, 1<<20)
			if !strings.Contains(s, "EntranceSet") || shown > 3 {
				continue
			}
			shown++
			say("---- %s: %s", m, text(g, 6000))
			d, _ := g.(map[string]any)
			rs, _ := d["References"].([]any)
			seen := map[string]bool{}
			for _, r := range rs {
				q, _ := r.(map[string]any)
				h := fmt.Sprint(q["Reference"])
				if seen[h] = true; by[h] != nil {
					say("    %v is %s", q["Id"], text(by[h], 1500))
					ls, _ := by[h]["Links"].([]any)
					for _, l := range ls {
						e, _ := l.(map[string]any)
						if t := fmt.Sprint(e["Dst"]); by[t] != nil && !seen[t] {
							seen[t] = true
							say("      linked: %s", text(by[t], 1500))
						}
					}
				}
			}
		}
	}

	head("what is in the logic, the paths and the solids of the small maps")
	files := []string{"Phive/StaticCompoundBody/KokiriForest/Demo_ShootingLocation_Tapestry_ED.Nin_Ounce_NVN2.bphsc.zs", "Phive/StaticCompoundBody/DreamWorld/DinolfosStage.Nin_Ounce_NVN2.bphsc.zs", "Phive/NavMesh/DinolfosStage.Nin_Ounce_NVN2.bphnm.zs"}
	for _, g := range x.Files {
		if strings.HasPrefix(g.Name, "Logic/") && strings.Contains(g.Name, "EntranceSet") {
			files = append(files, g.Name)
		}
	}
	got, bad := eng.Extract(ctx, files...)
	for _, n := range files {
		b := got[n]
		say("---- %s: %d bytes %v", n, len(b), orNone(bad[n]))
		if strings.HasPrefix(n, "Logic/") {
			say("  %s", plain(b))
			continue
		}
		if len(b) < 1400 {
			continue
		}
		say("  begins %x", b[:32])
		if !strings.Contains(n, ".bphsc") {
			continue
		}
		le := binary.LittleEndian
		part := func(i int) []byte {
			at, size := int(le.Uint32(b[12+4*i:])), int(le.Uint32(b[12+640+4*i:]))
			if at+size > len(b) {
				return nil
			}
			return b[at : at+size]
		}
		sizes := []int{}
		for i := 0; i < 20; i++ {
			sizes = append(sizes, len(part(i)))
		}
		say("  parts %v", sizes)
		h := part(0)
		if len(h) < 51888 {
			continue
		}
		say("  counts %x", h[49152:49248])
		say("  its name %q, then %x", plain(h[51744:51872]), h[51872:])
		who := map[string]string{}
		for _, f := range []string{"Banc/DreamWorld/DinolfosStage_Dynamic", "Banc/DreamWorld/DinolfosStage_Static", "Banc/KokiriForest/Demo_ShootingLocation_Tapestry_ED_Dynamic"} {
			d, _ := get(f + ".bcett.byml.zs").(map[string]any)
			as, _ := d["Actors"].([]any)
			for _, v := range as {
				o, _ := v.(map[string]any)
				who[fmt.Sprint(o["Hash"])] = fmt.Sprint(o["Gyaml"])
			}
		}
		a := part(1)
		for i := 0; i+32 <= len(a) && i < 32*40; i += 32 {
			id := fmt.Sprint(le.Uint64(a[i+8:]))
			say("    solid of %s (%s): bodies %d to %d, %x", id, who[id], int32(le.Uint32(a[i:])), int32(le.Uint32(a[i+4:])), a[i+16:i+32])
		}
		say("    bodies %x", part(4)[:min(400, len(part(4)))])
		say("    properties %x", part(5)[:min(320, len(part(5)))])
		say("    hits %x", part(6)[:min(320, len(part(6)))])
	}
	say("\r\nRESULT  done")
	fmt.Println("Done.")
	return true
}

func keys[V any](m map[string]V) []string {
	l := make([]string, 0, len(m))
	for k := range m {
		l = append(l, k)
	}
	sort.Strings(l)
	return l
}

// plain is what of some bytes can be read, each run of other bytes a dot.
func plain(b []byte) string {
	o := []byte{}
	for _, c := range b {
		if c >= 0x20 && c < 0x7f {
			o = append(o, c)
		} else if len(o) > 0 && o[len(o)-1] != '.' {
			o = append(o, '.')
		}
	}
	return string(o)
}
