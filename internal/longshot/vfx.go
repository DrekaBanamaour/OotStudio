package longshot

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// The game's effect files (Effect/*.vsetb.byml.zs) hold emitters and, for each, shaders of its own: an emitter's colours
// are numbers in its shaders' code, and the copy among its parameters is read for its light alone. What is in them:
//
//   - a set: its name, a list of its emitters, their count; an emitter: its name (+0), its parameters (+8), its shaders'
//     names (+0x48 to +0x60), each a 64-bit number whose digits are a text of the file;
//   - two archives of programs (BNSH; the first the compute ones), each with a table of those texts in order and, before
//     it, which program each is; a program has its stages' code. An emitter's first stage makes a particle, with its
//     colours; the other moves it, and a colour that changes with time is there.
//
// In the code a colour's base comes from the effect's constants (c[0x5c] to c[0x5e]: white, unless the game tints the
// whole effect) and each channel is multiplied by its number, left out where that is 1.

type vfx struct {
	b    []byte
	base int
	prog map[string]int // the compute programs by their names' digits
	bnsh int
}

func (v *vfx) u32(o int) uint32 {
	if o < 0 || o+4 > len(v.b) {
		return 0
	}
	return binary.LittleEndian.Uint32(v.b[o:])
}

func (v *vfx) u64(o int) uint64 { return uint64(v.u32(o)) | uint64(v.u32(o+4))<<32 }

func (v *vfx) f32(o int) float64 { return float64(math.Float32frombits(v.u32(o))) }

func (v *vfx) ptr(o int) int {
	if p := v.u64(o); p > 0 && p < uint64(len(v.b)-v.base) {
		return v.base + int(p)
	}
	return -1
}

func (v *vfx) text(o int) string {
	if o < 0 {
		return ""
	}
	t, _, ok := bytes.Cut(v.b[o:min(o+80, len(v.b))], []byte{0})
	if !ok {
		return ""
	}
	return string(t)
}

func digits(s string) bool {
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil && len(s) > 9
}

func readVFX(b []byte) (*vfx, error) {
	v := &vfx{b: b, prog: map[string]int{}}
	if v.base = bytes.Index(b, []byte("BFSI")) - 0xa8; v.base < 0 {
		return nil, fmt.Errorf("no effect data")
	}
	if v.bnsh = bytes.Index(b, []byte("BNSH\x00\x00\x00\x00")); v.bnsh < 0 {
		return nil, fmt.Errorf("no shaders")
	}
	n := int(v.u32(v.bnsh + 0x7c))
	from := (v.bnsh + 0x60 + int(v.u32(v.bnsh+0x64)) + 7) &^ 7
	for o, run := from, 0; n > 0 && o < len(b)-8; o += 8 { // (the table: n texts of digits one after another)
		if !digits(v.text(v.ptr(o))) {
			run = 0
			continue
		}
		if run++; run < n {
			continue
		}
		names := o - 8*(n-1)
		for _, at := range []int{names - 4*n, names - 4*n - 4} {
			seen, which := make([]bool, n), make([]int, n)
			ok := true
			for i := range which {
				k := int(v.u32(at + 4*i))
				if ok = ok && k < n && !seen[k]; !ok {
					break
				}
				seen[k], which[i] = true, k
			}
			if ok {
				for i, k := range which {
					v.prog[v.text(v.ptr(names+8*i))] = k
				}
				return v, nil
			}
		}
		run--
	}
	return nil, fmt.Errorf("no table of its shaders")
}

type span struct{ at, n int }

// stages is the code of a compute program: what makes a particle, and what moves it.
func (v *vfx) stages(k int) (s [2]span) {
	p := v.bnsh + int(v.u64(v.bnsh+int(v.u64(v.bnsh+0x80))+0x40*k+0x10))
	for i, o := range []int{8, 0x28} {
		if q := int(v.u64(p + o)); q > 0 {
			q += v.bnsh
			if c := (span{v.bnsh + int(v.u64(q+0x10)), int(v.u32(q + 0x18))}); c.at > 0 && c.at+c.n <= len(v.b) {
				s[i] = c
			}
		}
	}
	return
}

type emitter struct {
	at    int
	name  string
	progs []int
}

// emitters are those of the sets want takes.
func (v *vfx) emitters(want func(set string) bool) (out []emitter) {
	for o := (v.base + 7) &^ 7; o+0x18 <= len(v.b) && o < v.bnsh; o += 8 {
		if v.u32(o+0x14) != 8 || v.u32(o+4) != 0 {
			continue
		}
		n, name, list := int(v.u32(o+0x10)), v.ptr(o), v.ptr(o+8)
		if n < 1 || n > 40 || name < 0 || list < 0 || !want(v.text(name)) {
			continue
		}
		for k := 0; k < n; k++ {
			e := emitter{at: v.ptr(list + 8*k)}
			if e.at < 0 {
				continue
			}
			e.name = v.text(v.ptr(e.at))
			for q, end := v.ptr(e.at+0x48), v.ptr(e.at+0x60)+0x10; q > 0 && q < end; q += 8 {
				if p, ok := v.prog[strconv.FormatUint(v.u64(q), 10)]; ok && !slices.Contains(e.progs, p) {
					e.progs = append(e.progs, p)
				}
			}
			out = append(out, e)
		}
	}
	return
}

const (
	opLoad  = 0xa02 // rd = a constant
	opSet   = 0x802 // rd = the number here
	opMul   = 0x820 // rd = ra * the number here
	opFade  = 0x423 // rd = the number here - ra * rc
	opStore = 0x322 // four registers from the one named
)

type part struct {
	ch        int
	k         float64
	load, mul int // the instructions; mul is -1 where there is none
}

// spawnColors gives the colours a particle is made with others: to says what one becomes. It answers how many it found.
func (v *vfx) spawnColors(c span, to func([3]float64) ([3]float64, bool)) (ed []edit, n int) {
	le := binary.LittleEndian
	type user struct {
		mul  int
		want float64
	}
	regs, uses, loads := map[int]part{}, map[int][]user{}, []int{}
	for o := c.at; o < c.at+c.n && o < c.at+0x900; o += 16 {
		w0, w1 := v.u32(o), v.u32(o+4)
		rd, ra := int(w0>>16&255), int(w0>>24)
		switch w0 & 0xfff {
		case opLoad:
			if delete(regs, rd); w0>>12&15 == 7 && w1&^0x300 == 0x03805c00 {
				regs[rd] = part{int(w1 >> 8 & 3), 1, o, -1}
			}
		case opMul:
			p, ok := regs[ra]
			if delete(regs, rd); ok && w0>>12&15 == 7 && p.mul < 0 {
				regs[rd] = part{p.ch, v.f32(o + 4), p.load, o}
			}
		case opStore:
			q, p, t := int(w1&255), [3]part{}, [3]float64{}
			ok := true
			for i := range p {
				x, has := regs[q+i]
				ok = ok && has && x.ch == i
				p[i], t[i] = x, x.k
			}
			if !ok {
				continue
			}
			r, known := to(t)
			if !known {
				continue
			}
			n++
			for i, x := range p {
				if uses[x.load] == nil {
					loads = append(loads, x.load)
				}
				uses[x.load] = append(uses[x.load], user{x.mul, max(r[i], 0.004)})
			}
		}
	}
	num := func(x float64) []byte { return le.AppendUint32(nil, math.Float32bits(float32(x))) }
	for _, l := range loads {
		base := 1.0
		for _, u := range uses[l] {
			if u.mul < 0 { // (no number to change: what is loaded becomes the number)
				base = u.want
				ed = append(ed, edit{l, append(le.AppendUint32(nil, v.u32(l)&^0xfff|opSet), num(base)...)})
				break
			}
		}
		done := map[int]bool{}
		for _, u := range uses[l] {
			if u.mul >= 0 && !done[u.mul] {
				done[u.mul] = true
				ed = append(ed, edit{u.mul + 4, num(u.want / base)})
			}
		}
	}
	return
}

// fades changes the numbers of a colour that goes from one value to another in time: each pair of them, a channel's
// first and last, as to says; what lies between them is a number of its own, sometimes of two channels at once.
func (v *vfx) fades(c span, to func(first, last float64) (a, b float64, ok bool)) (ed []edit, n int) {
	le := binary.LittleEndian
	type pair struct {
		first, last int
		a, b        float64
	}
	set, by, order := map[int]int{}, map[int][]pair{}, []int{}
	for o := c.at; o < c.at+c.n; o += 16 {
		w0 := v.u32(o)
		rd := int(w0 >> 16 & 255)
		switch w0 & 0xfff {
		case opSet:
			set[rd] = o
		case opFade:
			last, ok := set[rd]
			span, ok2 := set[int(v.u32(o+8)&255)]
			if !ok || !ok2 || math.Abs(v.f32(o+4)-v.f32(last+4)-v.f32(span+4)) > 0.01 {
				continue
			}
			if a, b, ok := to(v.f32(o+4), v.f32(last+4)); ok {
				if by[span] == nil {
					order = append(order, span)
				}
				by[span], n = append(by[span], pair{o, last, a, b}), n+1
			}
		}
	}
	num := func(x float64) []byte { return le.AppendUint32(nil, math.Float32bits(float32(x))) }
	for _, s := range order {
		d := math.Inf(1)
		for _, p := range by[s] {
			d = min(d, p.a-p.b)
		}
		ed = append(ed, edit{s + 4, num(d)})
		for _, p := range by[s] {
			ed = append(ed, edit{p.first + 4, num(p.a)}, edit{p.last + 4, num(p.a - d)})
		}
	}
	return
}
