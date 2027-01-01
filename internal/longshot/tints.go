package longshot

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"

	"ootstudio/internal/core"
)

// colour0 is the hash of a material's first colour: what its first picture is multiplied by, in linear light. Roofs,
// plaster and painted wood are pale pictures that get their colour here; the catalog's models do not have it.
const colour0 = 0xe647277d46e8c1d8

// tint reads, once, the colours of models' materials out of the game, for the view: tints/<actor>.json beside the
// models holds each material's that has one.
func (a *Adapter) tint(ctx context.Context, models map[string]core.ModelInfo) {
	a.catalog.Lock()
	defer a.catalog.Unlock()
	x, err := a.index()
	if err != nil {
		return
	}
	dir := filepath.Join(a.CatalogDir(), "tints")
	of := map[string][]string{} // the game's file: the actors whose model it is
	var files []string
	for n := range models {
		i, ok := x.Actors[n]
		if !ok || i.Model == nil || *i.Model == "" {
			continue
		}
		out := filepath.Join(dir, strings.TrimSuffix(filepath.Base(i.File), ".glb")+".json")
		if _, err := os.Stat(out); err == nil {
			continue
		}
		f := "Model/" + *i.Model + ".bfres.zs"
		if of[f] == nil {
			files = append(files, f)
		}
		of[f] = append(of[f], out)
	}
	if len(files) == 0 || os.MkdirAll(dir, 0o755) != nil {
		return
	}
	for i := 0; i < len(files) && ctx.Err() == nil; i += 20 {
		batch := files[i:min(i+20, len(files))]
		got, _ := a.Extract(ctx, batch...)
		if ctx.Err() != nil {
			return
		}
		for _, f := range batch { // (one that does not read has none: it is not asked for again)
			b, _ := json.Marshal(modelTints(got[f]))
			for _, out := range of[f] {
				_ = os.WriteFile(out, b, 0o644)
			}
		}
	}
}

// modelTints are the materials of a model (.bfres) whose first picture is multiplied by a colour.
func modelTints(b []byte) map[string][3]float32 {
	le, out := binary.LittleEndian, map[string][3]float32{}
	u64 := func(o int) int {
		if o < 0 || o+8 > len(b) {
			return -1
		}
		if v := le.Uint64(b[o:]); v < uint64(len(b)) {
			return int(v)
		}
		return -1
	}
	u16 := func(o int) int {
		if o < 0 || o+2 > len(b) {
			return 0
		}
		return int(le.Uint16(b[o:]))
	}
	fm := u64(0x28)
	if fm < 0 {
		return out
	}
	first, n := u64(fm+0x38), u16(fm+0x6c)
	for k := 0; k < n && first > 0; k++ {
		m := first + 0xb0*k
		vals, at := u64(m+0x58), u64(m+8)
		if at <= 0 || at+2+u16(at) > len(b) {
			continue
		}
		name := string(b[at+2 : at+2+u16(at)])
		if moving(name) {
			continue
		}
		for r := u64(u64(u64(m+0x10))+0x20) + 8; vals > 0 && r >= 8 && r+16 <= len(b) && le.Uint64(b[r-8:]) == 0 && le.Uint64(b[r:]) != 0; r += 24 {
			v := vals + u16(r+8)
			if le.Uint64(b[r:]) != colour0 || b[r+10] != 15 || v+16 > len(b) {
				continue
			}
			var c [3]float32
			ok, same := true, true
			for i := range c {
				c[i] = math.Float32frombits(le.Uint32(b[v+4*i:]))
				ok = ok && c[i] >= 0 && c[i] <= 2
				same = same && c[i] == 1
			}
			if ok && !same {
				out[name] = c
			}
		}
	}
	return out
}

// moving: materials whose shader keeps something else under the first colour's name (how leaves sway).
func moving(name string) bool {
	n := strings.ToLower(name)
	for _, w := range []string{"leaf", "leaves", "grass", "flower", "billboard", "water", "bush"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}
