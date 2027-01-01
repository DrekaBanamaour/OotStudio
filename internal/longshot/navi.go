package longshot

import (
	"bytes"
	"encoding/binary"
	"math"
)

// Navi's glow in another colour. Two things shine: her light, halo and dust, whose emitters keep their colours as plain
// floats in the game's effect files, and her body and wings, by two colours of their materials (modelEdits); by day the
// body is most of what is seen. Only the sets of her own, calm look are changed: the
// red she turns on a lock-on is a sign and stays.

// naviFiles are the effect files that hold them: the one always loaded and the cutscenes' own.
var naviFiles = map[string]bool{"static": true, "Dm_Npc_Navi": true, "Dm_Kokiri_0030": true, "Dm_TimeTemple_0040": true}

// shine is a colour as light: linear, its brightest channel full.
func shine(color string) [3]float64 {
	c := tone(color)
	top := math.Max(c[0], math.Max(c[1], c[2]))
	for i := range c {
		c[i] = math.Pow(c[i]/math.Max(top, 0.01), 2.2)
	}
	return c
}

// naviModels are her two models and the animation that gives her calm colours back after a lock-on's red.
var naviModels = map[string]bool{"Npc_Navi.Npc_Navi": true, "Npc_Navi.Dm_Npc_Navi": true, "Npc_Navi.anim": true}

// The materials' two colours she shines with, by their names' hashes.
var naviShine = [2]uint64{0xe647277d46e8c1d8, 0x68e131e72bcd91ad}

// modelEdits gives her materials their colour (a .bfres): each material has its values in one block and, by the name's
// hash, where in it each value is; an animation has (place, value) pairs under the same hashes.
func modelEdits(b []byte, color string, anim bool) (ed []edit) {
	le, c := binary.LittleEndian, shine(color)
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
	put := func(at, step int, white float64) {
		if at < 0 || at+2*step+4 > len(b) {
			return
		}
		top := 0.0 // as bright as it was
		for i := range c {
			top = max(top, float64(math.Float32frombits(le.Uint32(b[at+i*step:]))))
		}
		for i := range c {
			ed = append(ed, edit{at + i*step, le.AppendUint32(nil, math.Float32bits(float32(top*(white+(1-white)*c[i]))))})
		}
	}
	if anim {
		// Four constants one after another: 0 r, 4 g, 8 b, 12 a. Her calm body's colour and the one before it.
		for o := 0; o+32 <= len(b); o += 8 {
			if le.Uint32(b[o:]) != 0 || le.Uint32(b[o+8:]) != 4 || le.Uint32(b[o+16:]) != 8 || le.Uint32(b[o+24:]) != 12 {
				continue
			}
			var v [3]float32
			for i := range v {
				v[i] = math.Float32frombits(le.Uint32(b[o+8*i+4:]))
			}
			if near(v, [3]float32{0.73, 0.68, 0.6}) || v == [3]float32{1, 0, 1} {
				put(o+4, 8, 0)
			}
		}
		return
	}
	fm := u64(0x28)
	first, n := u64(fm+0x38), u16(fm+0x6c)
	for k := 0; k < n && first > 0; k++ {
		m := first + 0xb0*k
		vals, name := u64(m+0x58), u64(m+8)
		white := 0.0
		if name > 0 && name+10 < len(b) && bytes.HasPrefix(b[name+2:], []byte("Mt_Wings")) {
			white = 0.25
		}
		for r := u64(u64(u64(m+0x10))+0x20) + 8; vals > 0 && r >= 8 && r+16 <= len(b) && le.Uint64(b[r-8:]) == 0 && le.Uint64(b[r:]) != 0; r += 24 {
			h := le.Uint64(b[r:])
			if (h == naviShine[0] || h == naviShine[1]) && b[r+10] == 15 {
				put(vals+u16(r+8), 4, white)
			}
		}
	}
	sortEdits(ed)
	return
}

func near(a, b [3]float32) bool {
	for i := range a {
		if d := a[i]/b[i] - 1; !(d < 0.002 && d > -0.002) {
			return false
		}
	}
	return true
}

// naviGlow are the colours she is made of, each with how much white is mixed in the new one.
var naviGlow = []struct {
	c     [3]float64
	white float64
}{
	{[3]float64{0.65, 0.61961, 1}, 0}, // the halo's violet
	{[3]float64{1, 0.9, 0.7}, 0.35},   // its heart
	{[3]float64{0.6, 1, 0.75}, 0.1},   // the far halo
	{[3]float64{1, 1, 1}, 0.1},        // the soft ring, white
	{[3]float64{0.75, 0.95, 1}, 0.25}, // the light she casts
}

// naviDust are her dust's blues: each channel's first and last brightness.
var naviDust = [2][3][2]float64{{{180, 10}, {240, 20}, {360, 60}}, {{40, 5}, {70, 10}, {90, 30}}}

// naviEdits gives her own, calm effects in a file a colour: in their shaders, and in the settings of her light.
func naviEdits(b []byte, color string) (ed []edit, err error) {
	v, err := readVFX(b)
	if err != nil {
		return nil, err
	}
	c := shine(color)
	glow := func(t [3]float64) (r [3]float64, ok bool) {
		top := max(t[0], t[1], t[2])
		for _, x := range naviGlow {
			if math.Abs(t[0]/top-x.c[0]) < 0.004 && math.Abs(t[1]/top-x.c[1]) < 0.004 && math.Abs(t[2]/top-x.c[2]) < 0.004 {
				for i := range r {
					r[i] = top * (x.white + (1-x.white)*c[i])
				}
				return r, true
			}
		}
		return
	}
	dust := func(first, last float64) (a, z float64, ok bool) {
		for _, d := range naviDust {
			for i, p := range d {
				if math.Abs(first-p[0]) < 0.01 && math.Abs(last-p[1]) < 0.01 {
					return d[2][0] * (0.1 + 0.9*c[i]), d[2][1] * c[i], true
				}
			}
		}
		return
	}
	mine, done := map[int]bool{}, map[int]bool{}
	l := v.emitters(func(s string) bool { return naviSet([]byte(s)) })
	for _, e := range l {
		for _, p := range e.progs {
			mine[p] = true
		}
	}
	// (code another effect runs too is left alone)
	shared := map[int]bool{}
	for _, p := range v.prog {
		if !mine[p] {
			for _, s := range v.stages(p) {
				shared[s.at] = true
			}
		}
	}
	for _, e := range l {
		if e.name == "PointLight" {
			for p := e.at + 0x400; p < e.at+0x800; p += 4 {
				if r, ok := glow([3]float64{v.f32(p), v.f32(p + 4), v.f32(p + 8)}); ok && near([3]float32{float32(v.f32(p)), float32(v.f32(p + 4)), float32(v.f32(p + 8))}, [3]float32{0.75, 0.95, 1}) && !done[p] {
					done[p] = true
					to := []byte{}
					for _, x := range r {
						to = binary.LittleEndian.AppendUint32(to, math.Float32bits(float32(x)))
					}
					ed = append(ed, edit{p, to})
				}
			}
			continue
		}
		for _, p := range e.progs {
			for i, s := range v.stages(p) {
				if s.n == 0 || done[s.at] || shared[s.at] {
					continue
				}
				done[s.at] = true
				var more []edit
				if i == 0 {
					more, _ = v.spawnColors(s, glow)
				} else {
					var n int
					if more, n = v.fades(s, dust); n%6 != 0 { // (white dust: one number for all its channels)
						more = nil
					}
				}
				ed = append(ed, more...)
			}
		}
	}
	sortEdits(ed)
	return ed, nil
}

// naviSet says whether the text names a set of her calm look: not a lock-on's red, nor her alarm's.
func naviSet(b []byte) bool {
	t, ok := bytes.CutPrefix(b, []byte("Npc_Navi_"))
	return ok && !bytes.HasPrefix(t, []byte("LockOn")) && !bytes.Contains(t, []byte("Miasma")) && !bytes.Equal(t, []byte("Talk_01")) && !bytes.Equal(t, []byte("Trail_01"))
}
