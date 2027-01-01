package longshot

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// FlowText writes out one of the game's event flows (BFEVFL 0x300 or 0x400) as lines: its actors with what they can do
// and be asked, its entry points, and each event with its params and where it goes.
func FlowText(b []byte) (lines []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the flow is not laid out as expected: %v", r)
		}
	}()
	le := binary.LittleEndian
	if len(b) < 0x48 || string(b[:6]) != "BFEVFL" {
		return nil, fmt.Errorf("not an event flow")
	}
	p := func(o uint64) uint64 { return le.Uint64(b[o:]) }
	h := func(o uint64) int { return int(le.Uint16(b[o:])) }
	text := func(o uint64) string {
		if o == 0 {
			return ""
		}
		n := uint64(h(o))
		return string(b[o+2 : o+2+n])
	}
	size := uint64(0x28)
	if le.Uint32(b[8:]) >= 0x400 {
		size = 0x30
	}
	say := func(s string, a ...any) { lines = append(lines, fmt.Sprintf(s, a...)) }
	fc := p(p(0x28))
	na, ne, np := h(fc+0x10), h(fc+0x16), h(fc+0x18)
	say("flow %s: %d actors, %d events, %d entry points", text(p(fc+0x20)), na, ne, np)

	var params func(o uint64) string
	params = func(o uint64) string {
		if o == 0 {
			return ""
		}
		n, dic := h(o+2), p(o+8)
		s := []string{}
		for i := 0; i < n; i++ {
			name := text(p(dic + 8 + 16*uint64(i+1) + 8))
			v := p(o + 0x10 + 8*uint64(i))
			kind, count := b[v], h(v+2)
			w := ""
			switch kind {
			case 0:
				w = "<argument " + text(p(v+0x10)) + ">"
			case 1:
				w = "{" + params(v) + "}"
			case 2:
				w = fmt.Sprint(int32(le.Uint32(b[v+0x10:])))
			case 3:
				w = fmt.Sprint(le.Uint32(b[v+0x10:]) != 0)
			case 4:
				w = fmt.Sprint(math.Float32frombits(le.Uint32(b[v+0x10:])))
			case 5:
				w = fmt.Sprintf("%q", text(p(v+0x10)))
			case 9:
				for k := 0; k < count; k++ {
					w += fmt.Sprint(math.Float32frombits(le.Uint32(b[v+0x10+4*uint64(k):])), " ")
				}
			case 12:
				w = "actor " + text(p(v+0x10)) + "/" + text(p(v+0x18))
			default:
				w = fmt.Sprintf("(kind %d, %d)", kind, count)
			}
			s = append(s, name+"="+w)
		}
		return strings.Join(s, ", ")
	}

	actors, acts, asks := p(fc+0x28), map[[2]int]string{}, map[[2]int]string{}
	names := make([]string, na)
	for i := 0; i < na; i++ {
		o := actors + 0x38*uint64(i)
		names[i] = text(p(o))
		say("actor %d %s sub %q as %q {%s}", i, names[i], text(p(o+8)), text(p(o+16)), params(p(o+0x28)))
		for k := 0; k < h(o+0x30); k++ {
			acts[[2]int{i, k}] = text(p(p(o+0x18) + 8*uint64(k)))
		}
		for k := 0; k < h(o+0x32); k++ {
			asks[[2]int{i, k}] = text(p(p(o+0x20) + 8*uint64(k)))
		}
	}
	who := func(i int) string {
		if i < na {
			return names[i]
		}
		return fmt.Sprint("?", i)
	}
	dic, entries := p(fc+0x38), p(fc+0x40)
	for i := 0; i < np; i++ {
		say("entry %s -> %d", text(p(dic+8+16*uint64(i+1)+8)), h(entries+0x20*uint64(i)+0x1c))
	}
	events := p(fc + 0x30)
	cases := func(o uint64, n int) string {
		s := ""
		for i := 0; i < n; i++ {
			s += fmt.Sprintf(" %d->%d", le.Uint32(b[o+8*uint64(i):]), h(o+8*uint64(i)+4))
		}
		return s
	}
	for i := 0; i < ne; i++ {
		o := events + size*uint64(i)
		t, x, y, z := b[o+8], h(o+0xa), h(o+0xc), h(o+0xe)
		head := fmt.Sprintf("%d %s: ", i, text(p(o)))
		switch t {
		case 0:
			say(head+"do %s.%s {%s} next %d", who(y), acts[[2]int{y, z}], params(p(o+0x10)), x)
		case 1:
			say(head+"ask %s.%s {%s}%s", who(y), asks[[2]int{y, z}], params(p(o+0x10)), cases(p(o+0x18), x))
		case 2:
			w := ""
			for k := 0; k < x; k++ {
				w += fmt.Sprint(" ", h(p(o+0x10)+2*uint64(k)))
			}
			say(head+"fork%s join %d", w, y)
		case 3:
			say(head+"join next %d", x)
		case 4:
			say(head+"subflow %s<%s> {%s} next %d", text(p(o+0x18)), text(p(o+0x20)), params(p(o+0x10)), x)
		default:
			say(head+"kind %d (%d %d %d) {%s}", t, x, y, z, params(p(o+0x10)))
		}
	}
	return lines, nil
}
