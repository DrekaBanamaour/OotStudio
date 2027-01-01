package phive

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// The game's physics settings, read so that a surface's name ("Material_Soil") becomes the numbers a collision file
// holds: an archive (SARC) of the game's with a table (BYML) in it.

// Member finds a file in one of the game's archives (SARC), decompressed.
func Member(b []byte, name string) ([]byte, error) {
	le := binary.LittleEndian
	bad := fmt.Errorf("not one of the game's archives")
	if len(b) < 32 || string(b[:4]) != "SARC" || le.Uint16(b[6:]) != 0xFEFF {
		return nil, bad
	}
	data, at := int(le.Uint32(b[12:])), int(le.Uint16(b[4:]))
	if at+12 > len(b) || string(b[at:at+4]) != "SFAT" {
		return nil, bad
	}
	n := int(le.Uint16(b[at+6:]))
	nodes := at + int(le.Uint16(b[at+4:]))
	names := nodes + 16*n + 8 // past "SFNT" and its head
	if names > len(b) {
		return nil, bad
	}
	for i := 0; i < n; i++ {
		e := b[nodes+16*i:]
		p := names + int(le.Uint32(e[4:])&0xFFFFFF)*4
		if le.Uint32(e[4:])>>24 == 0 || p >= len(b) {
			continue
		}
		s := b[p:min(len(b), p+512)]
		if k := strings.IndexByte(string(s), 0); k < 0 || string(s[:k]) != name {
			continue
		}
		lo, hi := data+int(le.Uint32(e[8:])), data+int(le.Uint32(e[12:]))
		if lo > hi || hi > len(b) {
			return nil, bad
		}
		return b[lo:hi], nil
	}
	return nil, fmt.Errorf("the archive has no %s", name)
}

type reader struct {
	b          []byte
	keys, strs []string
	nodes      int
}

// Table reads one of the game's tables (BYML, little-endian): dictionaries as map[string]any, arrays as []any, whole
// numbers as uint64 (a negative one in two's complement).
func Table(b []byte) (v any, err error) {
	defer func() {
		if recover() != nil {
			v, err = nil, fmt.Errorf("the table is cut short")
		}
	}()
	if len(b) < 16 || string(b[:2]) != "YB" {
		return nil, fmt.Errorf("not one of the game's tables")
	}
	r := &reader{b: b}
	r.keys, r.strs = r.strings(r.u32(4)), r.strings(r.u32(8))
	root := r.u32(12)
	if root == 0 {
		return nil, nil
	}
	return r.value(b[root], uint32(root), 0), nil
}

func (r *reader) u32(at int) int { return int(binary.LittleEndian.Uint32(r.b[at:])) }
func (r *reader) u24(at int) int { return int(r.b[at]) | int(r.b[at+1])<<8 | int(r.b[at+2])<<16 }
func (r *reader) strings(at int) []string {
	if at == 0 {
		return nil
	}
	n := r.u24(at + 1)
	out := make([]string, n)
	for i := range out {
		s := r.b[at+r.u32(at+4+4*i):]
		out[i] = string(s[:strings.IndexByte(string(s[:min(len(s), 4096)]), 0)])
	}
	return out
}
func (r *reader) value(kind byte, w uint32, depth int) any {
	if r.nodes++; r.nodes > 5000000 || depth > 60 {
		panic("too much")
	}
	at := int(w)
	switch kind {
	case 0xA0:
		return r.strs[w]
	case 0xC0:
		n := r.u24(at + 1)
		vals := at + 4 + (n+3)&^3
		out := make([]any, n)
		for i := range out {
			out[i] = r.value(r.b[at+4+i], uint32(r.u32(vals+4*i)), depth+1)
		}
		return out
	case 0xC1:
		out := map[string]any{}
		for i, n := 0, r.u24(at+1); i < n; i++ {
			e := at + 4 + 8*i
			out[r.keys[r.u24(e)]] = r.value(r.b[e+3], uint32(r.u32(e+4)), depth+1)
		}
		return out
	case 0xD0:
		return w != 0
	case 0xD1:
		return uint64(int64(int32(w)))
	case 0xD3:
		return uint64(w)
	case 0xD2:
		return float64(math.Float32frombits(w))
	case 0xD4, 0xD5:
		return binary.LittleEndian.Uint64(r.b[at:])
	case 0xD6:
		return math.Float64frombits(binary.LittleEndian.Uint64(r.b[at:]))
	}
	return nil
}

// ConfigPack and ConfigFile are where the game keeps its physics settings.
const (
	ConfigPack = "Pack/Bootup.Nin_Ounce_NVN2.pack.zs"
	ConfigFile = "Phive/Config/PhiveConfig.byml"
)

// Preset is the surface one of the game's material presets makes ("Material_Soil"), by its physics settings.
func Preset(config any, name string) (Surface, error) {
	root, _ := config.(map[string]any)
	list := func(k string) []any { l, _ := root[k].([]any); return l }
	called := func(v any) string {
		if s, ok := v.(string); ok {
			return s
		}
		m, _ := v.(map[string]any)
		s, _ := m["ComponentName"].(string)
		return s
	}
	index := func(k, n string) (uint32, error) {
		for i, v := range list(k) {
			if called(v) == n {
				return uint32(i), nil
			}
		}
		return 0, fmt.Errorf("the game's physics settings have no %s in %s", n, k)
	}
	mask := func(k, n string) (uint64, error) {
		for _, v := range list(k) {
			if called(v) == n {
				if u, ok := v.(map[string]any)["MaskValue"].(uint64); ok {
					return u, nil
				}
			}
		}
		return 0, fmt.Errorf("the game's physics settings have no %s in %s", n, k)
	}
	s := Surface{Layers: Ground.Layers, SubLayer: Ground.SubLayer}
	for _, v := range list("MaterialPresetCollection") {
		if called(v) != name {
			continue
		}
		p := v.(map[string]any)
		text := func(k string) string { t, _ := p[k].(string); return t }
		var err error
		if t := text("Material"); t != "" {
			if s.Material, err = index("MaterialCollection", t); err != nil {
				return s, err
			}
		}
		if t := text("SubMaterial"); t != "" {
			if s.Sub, err = index("SubMaterialCollection", t); err != nil {
				return s, err
			}
		}
		if t := text("LayerHitMaskEntity"); t != "" {
			m, err := mask("LayerHitMaskEntityCollection", t)
			if err != nil {
				return s, err
			}
			s.Layers &= m
		}
		if t := text("SubLayerHitMaskEntity"); t != "" {
			m, err := mask("SubLayerHitMaskEntityCollection", t)
			if err != nil {
				return s, err
			}
			s.SubLayer &= m
		}
		tags, _ := p["UserShapeTagMask"].([]any)
		for _, t := range tags {
			n, _ := t.(string)
			m, err := mask("UserShapeTagMaskCollection", n)
			if err != nil {
				return s, err
			}
			s.Tags |= m
		}
		return s, nil
	}
	return s, fmt.Errorf("the game has no surface %s", name)
}

// Frame puts bytes in a zstd frame of raw blocks, its size in its head: what the game reads any `.zs` as.
func Frame(b []byte) []byte {
	le := binary.LittleEndian
	out := le.AppendUint32(nil, 0xFD2FB528)
	out = append(out, 0xA0) // one segment, its size in four bytes
	out = le.AppendUint32(out, uint32(len(b)))
	const most = 128 << 10
	for {
		n := min(len(b), most)
		h := uint32(n) << 3
		if n == len(b) {
			h |= 1
		}
		out = append(out, byte(h), byte(h>>8), byte(h>>16))
		out = append(out, b[:n]...)
		if b = b[n:]; len(b) == 0 {
			return out
		}
	}
}

// Members names an archive's files.
func Members(b []byte) []string {
	le := binary.LittleEndian
	if len(b) < 32 || string(b[:4]) != "SARC" {
		return nil
	}
	at := int(le.Uint16(b[4:]))
	if at+12 > len(b) {
		return nil
	}
	n := int(le.Uint16(b[at+6:]))
	nodes := at + int(le.Uint16(b[at+4:]))
	names := nodes + 16*n + 8
	var out []string
	for i := 0; i < n && nodes+16*i+8 <= len(b); i++ {
		p := names + int(le.Uint32(b[nodes+16*i+4:])&0xFFFFFF)*4
		if p >= len(b) {
			break
		}
		s := string(b[p:min(len(b), p+512)])
		if k := strings.IndexByte(s, 0); k > 0 {
			out = append(out, s[:k])
		}
	}
	return out
}
