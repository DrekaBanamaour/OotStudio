package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/bntx"
	"ootstudio/internal/longshot"
)

// gameLook writes down how the game keeps its ocarina songs and its map pictures, so that new ones can be made: which
// files, which settings, what the pictures' sizes and formats are. No picture and no melody goes in the report: of a
// song only how many notes it has and which notes there are at all. It starts no game.
func gameLook(root string) bool {
	dir := filepath.Join(root, "gamelook")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		die(err)
	}
	f, err := os.Create(filepath.Join(dir, "report.txt"))
	if err != nil {
		die(err)
	}
	defer f.Close()
	ctx := context.Background()
	say := func(s string, a ...any) { fmt.Fprintf(f, s+"\r\n", a...) }
	head := func(s string, a ...any) {
		say("\r\n==== "+s, a...)
		fmt.Printf("  "+s+"\r\n", a...)
	}
	eng := longshot.New(root)
	say("OOT Studio %s, a look at the game's songs and maps, %s", version, time.Now().Format(time.RFC3339))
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

	head("the book of songs")
	const book = "GameParameter/MelodyScoreBook/Default.game__ocarina__MelodyScoreBook.bgyml"
	if d, ok := get(book).(map[string]any); ok {
		for _, k := range keys(d) {
			l, ok := d[k].([]any)
			if !ok {
				say("  %s: %s", k, text(unordered(d[k]), 3000))
				continue
			}
			say("  %s: %d", k, len(l))
			for i, v := range l {
				say("    %d: %s", i, text(unordered(v), 2000))
			}
		}
	}
	for _, n := range []string{"zeldasLullaby", "eponasSong", "sariasSong", "sunsSong", "songOfTime", "songOfStorms", "ZeldaLullaby", "EponaSong", "SariaSong", "SunSong", "TimeSong", "StormSong", "ForestMinuet", "FireBolero", "WaterSerenade", "SpiritRequiem", "ShadowNocturne", "LightPrelude", "ScarecrowSong", "Scarecrow", "None", "Invalid", "Max",
		"A", "B", "X", "Y", "L", "R", "ZL", "ZR", "CUp", "CDown", "CLeft", "CRight", "Up", "Down", "Left", "Right"} {
		say("  the hash of %s: %d", n, longshot.NameHash(n))
	}

	head("what happens when a song is played")
	song := regexp.MustCompile(`Ocarina|Melody`)
	flows, logic := []string{}, []string{}
	for _, g := range x.Files {
		switch {
		case strings.HasPrefix(g.Name, "Event/EventFlow/Dm_SY_Ocarina"), strings.HasPrefix(g.Name, "Event/EventFlow/Dm_MelodyGet_Storm"), strings.HasSuffix(g.Name, "Npc_Pierre_CallOcarina.bfevfl.zs"):
			flows = append(flows, g.Name)
		case strings.HasPrefix(g.Name, "Sequence/Ocarina"), strings.HasPrefix(g.Name, "Logic/") && song.MatchString(g.Name):
			logic = append(logic, g.Name)
		case song.MatchString(g.Name) && (strings.HasSuffix(g.Name, ".bgyml") || strings.HasSuffix(g.Name, ".byml.zs") && !strings.HasPrefix(g.Name, "Effect/")) && g.Name != book:
			say("---- %s: %s", g.Name, text(get(g.Name), 2500))
		}
	}
	got, bad := eng.Extract(ctx, append(append([]string{}, flows...), logic...)...)
	for _, n := range flows {
		l, err := longshot.FlowText(got[n])
		say("---- %s: %d bytes %v %v", n, len(got[n]), orNone(bad[n]), orNone(err))
		for i, s := range l {
			if i < 500 {
				say("  %.1200s", s)
			}
		}
	}
	for _, n := range logic {
		say("---- %s: %d bytes %v", n, len(got[n]), orNone(bad[n]))
		say("  %.30000s", plain(got[n]))
	}

	head("the rows of the game's lists that name a song")
	for _, g := range x.Files {
		if !strings.HasPrefix(g.Name, "RSDB/") || strings.Contains(g.Name, "XLink") {
			continue
		}
		l, _ := get(g.Name).([]any)
		n := 0
		for _, r := range l {
			d, _ := r.(map[string]any)
			id, s := fmt.Sprint(d["__RowId"]), text(r, 1<<20)
			if strings.Contains(id, "StormSong") || strings.HasPrefix(id, "Dm_SY_Ocarina") || !strings.HasPrefix(id, "Item_Melody") && !strings.Contains(id, "MelodyGet") && song.MatchString(s) {
				if n++; n <= 25 {
					say("  %s %.2200s", strings.SplitN(g.Name, ".", 2)[0], s)
				}
			}
		}
		if n > 25 {
			say("  %s: %d in all", strings.SplitN(g.Name, ".", 2)[0], n)
		}
	}

	head("the maps' places, captures and pages")
	for _, n := range []string{"Game/MapMenuInfo/MapMenuInfo.game__ui__MapMenuInfo.bgyml", "Game/MapCaptureInfo/MapCaptureInfo.game__MapCaptureInfo.bgyml"} {
		d, _ := get(n).(map[string]any)
		for _, k := range keys(d) {
			l, ok := d[k].([]any)
			if !ok {
				say("  %s: %s", k, text(d[k], 3000))
				continue
			}
			say("---- %s: %d", k, len(l))
			for i, v := range l {
				say("  %d: %s", i, text(v, 1500))
			}
		}
	}
	for _, n := range []string{"Banc/BancBasedResource/MapParam.byml.zs", "AoC1/Banc/BancBasedResource/MapParam.byml.zs"} {
		d, _ := get(n).(map[string]any)
		say("---- %s: %d pages", n, len(d))
		for _, k := range keys(d) {
			p, _ := d[k].(map[string]any)
			line := []string{}
			for _, q := range keys(p) {
				if l, ok := p[q].([]any); ok {
					line = append(line, fmt.Sprintf("%s[%d]", q, len(l)))
				} else {
					line = append(line, q+"="+text(p[q], 60))
				}
			}
			say("  %s: %s", k, strings.Join(line, " "))
		}
		for _, k := range []string{"KokiriForest_Child", "LonLonRanch_Child", "HyruleField_Child"} {
			p, _ := d[k].(map[string]any)
			for _, q := range keys(p) {
				say("    %s %s: %s", k, q, text(p[q], 1200))
			}
		}
	}
	for _, g := range x.Files {
		if strings.HasPrefix(g.Name, "Location/") && (strings.Contains(g.Name, "Kokiri") || strings.Contains(g.Name, "LonLon")) || strings.HasPrefix(g.Name, "Game/Map") && !strings.Contains(g.Name, "MapMenuInfo") && !strings.Contains(g.Name, "MapCaptureInfo") {
			say("---- %s: %s", g.Name, text(get(g.Name), 1500))
		}
	}

	head("the maps' pictures: sizes and formats")
	files := []string{}
	for _, g := range x.Files {
		if strings.HasPrefix(g.Name, "UI/CustomTex/Map/") {
			if !strings.Contains(g.Name, "/Dungeon/") || strings.Contains(g.Name, "IceCavern") || strings.Contains(g.Name, "BottomOfTheWell") {
				files = append(files, g.Name)
			}
		}
	}
	got, bad = eng.Extract(ctx, files...)
	for _, n := range files {
		o, err := bntx.Read(got[n])
		say("  %s: %+v %v %v", n, o, orNone(bad[n]), orNone(err))
	}

	head("the layouts and parameters that draw a map")
	for _, g := range x.Files {
		l := strings.ToLower(g.Name)
		if (strings.Contains(l, "minimap") || strings.Contains(l, "mapmenu") || strings.Contains(l, "/map") || strings.Contains(l, "songbook") || strings.Contains(l, "ocarina") || strings.Contains(l, "melody")) &&
			!strings.HasPrefix(g.Name, "Sound/") && !strings.HasPrefix(g.Name, "Tex/") && !strings.HasPrefix(g.Name, "Model/") && !strings.HasPrefix(g.Name, "UI/CustomTex/") {
			say("  %s (%d)", g.Name, g.Size)
		}
	}
	seen := map[string]int{}
	for _, g := range x.Files {
		if strings.HasPrefix(g.Name, "UI/") {
			seen[g.Name[:strings.LastIndexByte(g.Name, '/')]]++
		}
	}
	for _, k := range keys(seen) {
		say("  %s: %d files", k, seen[k])
	}
	say("\r\nRESULT  done")
	fmt.Println("Done.")
	return true
}

// unordered gives what is in a value without the order its lists have: how many there are, and which there are at all.
func unordered(v any) any {
	switch v := v.(type) {
	case map[string]any:
		o := map[string]any{}
		for k, w := range v {
			o[k] = unordered(w)
		}
		return o
	case []any:
		if len(v) < 2 {
			return v
		}
		in := map[string]bool{}
		for _, w := range v {
			b, _ := json.Marshal(w)
			if d, ok := w.(map[string]any); ok { // (each of its settings by itself)
				for k, z := range d {
					c, _ := json.Marshal(z)
					in[k+" "+string(c)] = true
				}
				continue
			}
			in[string(b)] = true
		}
		l := []string{}
		for k := range in {
			l = append(l, k)
		}
		sort.Strings(l)
		return map[string]any{"count": len(v), "of": l}
	}
	return v
}
