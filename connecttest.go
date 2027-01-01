package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/longshot"
)

// connectTest proves, or disproves, that the studio reads the player's own game: it forgets all it read before, has the
// player's Longshot read a real map again, and checks what came against the index of the game's files. It starts no
// game and changes nothing outside the studio's data folder.
func connectTest(root string) bool {
	const want = "KokiriForest_Child"
	dir := filepath.Join(root, "connection")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		die(err)
	}
	f, err := os.Create(filepath.Join(dir, "report.txt"))
	if err != nil {
		die(err)
	}
	defer f.Close()
	out := io.MultiWriter(f, os.Stdout)
	say := func(s string, a ...any) { fmt.Fprintf(out, s+"\r\n", a...) }
	bad := 0
	check := func(ok bool, s string, a ...any) bool {
		w := "PASS"
		if !ok {
			w, bad = "FAIL", bad+1
		}
		say(w+"  "+s, a...)
		return ok
	}
	end := func() bool {
		say("")
		if bad > 0 {
			say("RESULT: NOT CONNECTED (%d checks failed)", bad)
			return false
		}
		say("RESULT: CONNECTED. The studio read this map, its models and its textures out of the game file named above.")
		return true
	}
	ctx := context.Background()
	exe, _ := os.Executable()
	say("OOT Studio %s connection test, %s", version, time.Now().Format(time.RFC3339))
	say("this program:  %s", exe)
	say("writes only to: %s", root)
	eng := longshot.New(root)
	say("Longshot:      %s", eng.Exe())
	if p := eng.Status().Problem; !check(p == "", "Longshot is found %s", p) {
		return end()
	}

	say("\r\n1. The game's files, by Longshot's index")
	x, err := eng.GameIndex()
	if !check(err == nil, "the index reads %v", orNone(err)) {
		return end()
	}
	var total uint64
	size := map[string]uint64{}
	for _, g := range x.Files {
		total += g.Size
		size[g.Name] = g.Size
	}
	say("      index:     %s", x.Path)
	say("      game file: %s", x.Source)
	say("      it lists %d files, %d bytes", len(x.Files), total)
	st, err := os.Stat(x.Source)
	if check(err == nil, "the game file is there %v", orNone(err)) {
		check(uint64(st.Size()) == x.SourceSize, "the game file is the one indexed: %d bytes on the disk, %d in the index", st.Size(), x.SourceSize)
	}

	say("\r\n2. The game's lists, read afresh (Longshot.exe mod data)")
	if err := eng.Forget(); err != nil {
		check(false, "what was read before could not be removed: %v", err)
		return end()
	}
	n, err := eng.Lists(ctx)
	if !check(err == nil, "the lists read %v", orNone(err)) {
		return end()
	}
	b, _ := json.Marshal(n)
	say("      %s", b)

	say("\r\n3. A real map: %s (Longshot.exe mod catalog)", want)
	t := time.Now()
	m, err := eng.Map(ctx, want, func(s string) { fmt.Println("      " + s) })
	if !check(err == nil, "the map, its models and textures were read, %.0f s %v", time.Since(t).Seconds(), orNone(err)) {
		return end()
	}
	actors := map[string]int{}
	for _, p := range m.Placements {
		actors[p.Actor]++
	}
	say("      %d objects placed, of %d kinds; %d kinds have a model", len(m.Placements), len(actors), len(m.Models))
	check(len(m.Placements) > 0 && len(m.Models) > 0, "the map is not empty")
	unknown := []string{}
	for a := range actors {
		if size["Pack/Actor/"+a+".pack.zs"] == 0 {
			unknown = append(unknown, a)
		}
	}
	sort.Strings(unknown)
	say("      %d of the %d kinds have their own actor file in the game's index; without: %.600s", len(actors)-len(unknown), len(actors), strings.Join(unknown, ", "))
	check(len(unknown)*2 < len(actors), "the objects are the game's own actors")

	say("\r\n4. The same map's own data files, read one by one (Longshot.exe mod asset json)")
	for _, l := range []string{"Static", "Dynamic"} {
		file := "Banc/KokiriForest/" + want + "_" + l + ".bcett.byml.zs"
		raw, err := eng.Raw(ctx, file)
		if !check(err == nil, "%s: %d bytes in the game file, %d as JSON %v", file, size[file], len(raw), orNone(err)) {
			continue
		}
		in, hit := string(raw), 0
		var some []string
		for a := range actors {
			if strings.Contains(in, `"`+a+`"`) {
				hit++
				some = append(some, a)
			}
		}
		sort.Strings(some)
		check(hit > 0, "it names %d of the kinds read in step 3", hit)
	}

	say("\r\n5. What was written, from the game")
	var files, bytes int64
	kinds := map[string]int{}
	type wrote struct {
		p string
		n int64
	}
	var big []wrote
	_ = filepath.Walk(eng.CatalogDir(), func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			files++
			bytes += i.Size()
			kinds[filepath.Ext(p)]++
			if e := filepath.Ext(p); e == ".glb" || e == ".png" {
				big = append(big, wrote{p, i.Size()})
			}
		}
		return nil
	})
	say("      %d files, %d bytes in %s: %d models (.glb), %d textures (.png)", files, bytes, eng.CatalogDir(), kinds[".glb"], kinds[".png"])
	check(kinds[".glb"] > 0, "real models were written")
	check(kinds[".png"] > 0, "real textures were written")
	sort.Slice(big, func(i, j int) bool { return big[i].n > big[j].n })
	for i, w := range big {
		if i == 8 {
			break
		}
		if b, err := os.ReadFile(w.p); err == nil {
			say("      %10d  %x  %s", w.n, sha256.Sum256(b), filepath.Base(w.p))
		}
	}

	say("\r\n6. Things to recognise from the game (metres)")
	see := regexp.MustCompile(`(?i)ladder|sign|house|lamp|lantern|light|mushroom|bridge|door|npc_kokiri`)
	seen := map[string]int{}
	for _, p := range m.Placements {
		if see.MatchString(p.Actor) && seen[p.Actor] < 1 && len(seen) < 60 {
			seen[p.Actor]++
			say("      %-46s at %8.2f %8.2f %8.2f  x%d", p.Actor, p.Position[0], p.Position[1], p.Position[2], actors[p.Actor])
		}
	}

	say("\r\n7. What this does not read yet, so the editor will look emptier and flatter than the game")
	for _, k := range [][2]string{{"Foliage/", "plants, grass, moss"}, {"Bake/", "baked light and shade"}, {"Effect/", "fog, light shafts, fireflies, falls"}, {"Phive/", "collision and paths"}, {"TerrainArc/", "terrain"}, {"System/GameGraphics/", "fog areas and lights"}} {
		c := 0
		var s uint64
		for _, g := range x.Files {
			if strings.HasPrefix(g.Name, k[0]) && strings.Contains(g.Name, "KokiriForest") {
				c++
				s += g.Size
			}
		}
		say("      %-38s %4d files, %11d bytes named for this map in %s", k[1], c, s, k[0])
	}
	if s := eng.Missing(); len(s) > 0 {
		say("      Longshot's own export left out %d things, such as: %.900s", len(s), strings.Join(s, "; "))
	}
	ok := end()
	if ok {
		// (the editor then opens on this map: nothing added, nothing changed)
		say("")
		if err := openReal(root, eng, want); err != nil {
			say("the editor could not be set to open on it: %v", err)
		} else {
			say("OOT Studio now opens on this map, as the game has it.")
		}
	}
	return ok
}

// openReal makes a project whose one scene is the game's map with nothing added, for the editor to open on.
func openReal(root string, eng *longshot.Adapter, m string) error {
	s, err := core.NewStudio(root, eng)
	if err != nil {
		return err
	}
	const name = "Kokiri Forest"
	do := func(op string, a map[string]any) error {
		b, _ := json.Marshal(a)
		_, err := s.Do(context.Background(), "studio", op, b)
		return err
	}
	if _, err := os.Stat(filepath.Join(root, "projects", core.Slug(name))); err == nil {
		return do("project_open", map[string]any{"folder": core.Slug(name)})
	}
	if err := do("project_create", map[string]any{"name": name}); err != nil {
		return err
	}
	return do("scene_create", map[string]any{"name": name, "map": m})
}

func orNone(err error) string {
	if err == nil {
		return ""
	}
	return "(" + err.Error() + ")"
}
