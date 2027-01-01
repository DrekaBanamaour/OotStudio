package phive

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
)

// WriteTable writes one of the game's tables (BYML 7): the settings and placements of a map of the project's own. A
// value is a map[string]any, []any, string, bool, int (32 bits), uint32, uint64, float64 (written with 32 bits) or nil.
// Longshot's writer (`byml`) in Go: the same bytes for the same table.
func WriteTable(root any) ([]byte, error) { return writeTable(root, binary.LittleEndian) }

// WriteTableBig is WriteTable with the larger byte first, as the game's baked light has its tables.
func WriteTableBig(root any) ([]byte, error) { return writeTable(root, binary.BigEndian) }

func writeTable(root any, le binary.ByteOrder) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out, err = nil, fmt.Errorf("a table cannot hold %v", r)
		}
	}()
	keys, strs := map[string]uint32{}, map[string]uint32{}
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case string:
			strs[t] = 0
		case []any:
			for _, w := range t {
				walk(w)
			}
		case map[string]any:
			for k, w := range t {
				keys[k] = 0
				walk(w)
			}
		}
	}
	walk(root)
	big := le == binary.ByteOrder(binary.BigEndian)
	b := make([]byte, 16)
	copy(b, "YB\x07\x00")
	if big {
		copy(b, "BY\x00\x07")
	}
	reserve := func(n, align int) int {
		at := (len(b) + align - 1) / align * align
		b = append(b, make([]byte, at+n-len(b))...)
		return at
	}
	count := func(at, n int) {
		if n > 0xffffff {
			panic("so much")
		}
		b[at], b[at+1], b[at+2] = byte(n), byte(n>>8), byte(n>>16)
		if big {
			b[at], b[at+2] = b[at+2], b[at]
		}
	}
	table := func(m map[string]uint32) int {
		if len(m) == 0 {
			return 0
		}
		l := make([]string, 0, len(m))
		for k := range m {
			l = append(l, k)
		}
		sort.Strings(l)
		at := reserve(4+4*(len(l)+1), 4)
		b[at] = 0xC2
		count(at+1, len(l))
		for i, s := range l {
			m[s] = uint32(i)
			le.PutUint32(b[at+4+4*i:], uint32(len(b)-at))
			b = append(append(b, s...), 0)
		}
		le.PutUint32(b[at+4+4*len(l):], uint32(len(b)-at))
		reserve(0, 4)
		return at
	}
	k := table(keys)
	s := table(strs)
	var value func(v any) (kind byte, word uint32)
	value = func(v any) (byte, uint32) {
		switch t := v.(type) {
		case nil:
			return 0xFF, 0
		case string:
			return 0xA0, strs[t]
		case bool:
			if t {
				return 0xD0, 1
			}
			return 0xD0, 0
		case int:
			if t != int(int32(t)) {
				panic(t)
			}
			return 0xD1, uint32(int32(t))
		case uint32:
			return 0xD3, t
		case uint64:
			at := reserve(8, 8)
			le.PutUint64(b[at:], t)
			return 0xD5, uint32(at)
		case float64:
			return 0xD2, math.Float32bits(float32(t))
		case []any:
			at, n := reserve(4+(len(t)+3)&^3+4*len(t), 4), 4+(len(t)+3)&^3
			b[at] = 0xC0
			count(at+1, len(t))
			for i, w := range t {
				kind, word := value(w)
				b[at+4+i] = kind
				le.PutUint32(b[at+n+4*i:], word)
			}
			return 0xC0, uint32(at)
		case map[string]any:
			l := make([]string, 0, len(t))
			for w := range t {
				l = append(l, w)
			}
			sort.Strings(l)
			at := reserve(4+8*len(l), 4)
			b[at] = 0xC1
			count(at+1, len(l))
			for i, w := range l {
				kind, word := value(t[w])
				count(at+4+8*i, int(keys[w]))
				b[at+4+8*i+3] = kind
				le.PutUint32(b[at+8+8*i:], word)
			}
			return 0xC1, uint32(at)
		}
		panic(fmt.Sprintf("a %T", v))
	}
	kind, word := value(root)
	if kind != 0xC0 && kind != 0xC1 {
		return nil, fmt.Errorf("a table is a list or a dictionary")
	}
	le.PutUint32(b[4:], uint32(k))
	le.PutUint32(b[8:], uint32(s))
	le.PutUint32(b[12:], word)
	return b, nil
}
