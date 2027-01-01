// Package n3ds reads models, textures and rooms out of the player's own decrypted dump of Majora's Mask 3D (and of
// Ocarina of Time 3D, which keeps them the same way). It only reads, and holds nothing of either game.
package n3ds

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode/utf16"
)

var le = binary.LittleEndian

// File is one of the game's files: where it is in the dump.
type File struct {
	Name string
	at   int64
	Size int64
}

// ROM is an open dump.
type ROM struct {
	f     *os.File
	Title uint64
	Files []File // by name
}

// Games are the titles whose files this reads.
var Games = map[uint64]string{0x0004000000125500: "Majora's Mask 3D (USA)", 0x0004000000125600: "Majora's Mask 3D (Europe)", 0x00040000000D6E00: "Majora's Mask 3D (Japan)",
	0x0004000000033500: "Ocarina of Time 3D (USA)", 0x0004000000033600: "Ocarina of Time 3D (Europe)", 0x0004000000033400: "Ocarina of Time 3D (Japan)"}

// Open reads a .cci or .3ds dump's list of files.
func Open(path string) (r *ROM, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if x := recover(); x != nil {
			err = fmt.Errorf("the dump is cut short or damaged")
		}
		if err != nil {
			f.Close()
		}
	}()
	get := func(at, n int64) []byte {
		if n < 0 || n > 64<<20 {
			panic("size")
		}
		b := make([]byte, n)
		if _, err := f.ReadAt(b, at); err != nil {
			panic(err)
		}
		return b
	}
	h := get(0, 512)
	part := int64(0)
	switch string(h[0x100:0x104]) {
	case "NCSD":
		part = int64(le.Uint32(h[0x120:])) * 512
	case "NCCH":
	default:
		return nil, fmt.Errorf("not a .cci or .3ds dump of a cartridge")
	}
	n := get(part, 512)
	if string(n[0x100:0x104]) != "NCCH" {
		return nil, fmt.Errorf("not a .cci or .3ds dump of a cartridge")
	}
	if n[0x18f]&4 == 0 {
		return nil, fmt.Errorf("the dump is encrypted: the studio reads decrypted ones alone")
	}
	r = &ROM{f: f, Title: le.Uint64(n[0x118:])}
	if Games[r.Title] == "" {
		return nil, fmt.Errorf("this is another game (title %016X)", r.Title)
	}
	l3 := part + int64(le.Uint32(n[0x1b0:]))*512 + 0x1000
	t := get(l3, 40)
	dirs, files := get(l3+int64(le.Uint32(t[12:])), int64(le.Uint32(t[16:]))), get(l3+int64(le.Uint32(t[28:])), int64(le.Uint32(t[32:])))
	base := l3 + int64(le.Uint32(t[36:]))
	name := func(b []byte) string {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = le.Uint16(b[2*i:])
		}
		return string(utf16.Decode(u))
	}
	const none = 0xffffffff
	seen := 0
	var walk func(o uint32, path string)
	walk = func(o uint32, path string) {
		for ; o != none; o = le.Uint32(dirs[o+4:]) {
			if seen++; seen > 100000 {
				panic("loop")
			}
			p := path + name(dirs[o+24:o+24+le.Uint32(dirs[o+20:])])
			if p != "" {
				p += "/"
			}
			for e := le.Uint32(dirs[o+12:]); e != none; e = le.Uint32(files[e+4:]) {
				if seen++; seen > 100000 {
					panic("loop")
				}
				r.Files = append(r.Files, File{p + name(files[e+32:e+32+le.Uint32(files[e+28:])]), base + int64(le.Uint64(files[e+8:])), int64(le.Uint64(files[e+16:]))})
			}
			walk(le.Uint32(dirs[o+8:]), p)
		}
	}
	walk(0, "")
	sort.Slice(r.Files, func(i, j int) bool { return r.Files[i].Name < r.Files[j].Name })
	return r, nil
}

// Close lets go of the dump.
func (r *ROM) Close() { r.f.Close() }

// Read gives a file's bytes, unpacked when it is packed.
func (r *ROM) Read(name string) ([]byte, error) {
	i := sort.Search(len(r.Files), func(i int) bool { return r.Files[i].Name >= name })
	if i == len(r.Files) || r.Files[i].Name != name {
		return nil, fmt.Errorf("the dump has no file %s", name)
	}
	f := r.Files[i]
	if f.Size > 256<<20 {
		return nil, fmt.Errorf("%s is too large", name)
	}
	b := make([]byte, f.Size)
	if _, err := r.f.ReadAt(b, f.at); err != nil {
		return nil, err
	}
	return Unpack(b)
}

// Unpack undoes the games' own LzS packing; what is not packed stays as it is.
func Unpack(d []byte) (out []byte, err error) {
	if len(d) < 16 || string(d[:4]) != "LzS\x01" {
		return d, nil
	}
	n := int(le.Uint32(d[8:]))
	if n > 256<<20 {
		return nil, fmt.Errorf("a packed file claims %d bytes", n)
	}
	defer func() {
		if recover() != nil {
			out, err = nil, fmt.Errorf("a packed file is damaged")
		}
	}()
	out = make([]byte, 0, n)
	var ring [4096]byte
	w, at := 0xfee, 16
	put := func(v byte) { out = append(out, v); ring[w] = v; w = (w + 1) & 4095 }
	for len(out) < n {
		flags := d[at]
		at++
		for bit := 0; bit < 8 && len(out) < n; bit++ {
			if flags>>bit&1 == 1 {
				put(d[at])
				at++
				continue
			}
			a, b := int(d[at]), int(d[at+1])
			at += 2
			from := a | b&0xf0<<4
			for k := 0; k < b&15+3 && len(out) < n; k++ {
				put(ring[from])
				from = (from + 1) & 4095
			}
		}
	}
	return out, nil
}

// Entry is a file in one of the games' archives.
type Entry struct {
	Name string
	Data []byte
}

// Entries lists an archive (GAR, or the older ZAR).
func Entries(d []byte) (out []Entry, err error) {
	defer func() {
		if recover() != nil {
			out, err = nil, fmt.Errorf("an archive is damaged")
		}
	}()
	step, nameAt := 12, 8
	switch {
	case bytes.HasPrefix(d, []byte("GAR\x02")):
	case bytes.HasPrefix(d, []byte("ZAR\x01")):
		step, nameAt = 8, 4
	default:
		return nil, fmt.Errorf("not an archive")
	}
	meta, offs := int(le.Uint32(d[16:])), int(le.Uint32(d[20:]))
	for i := 0; i < int(le.Uint16(d[10:])); i++ {
		a := meta + i*step
		size, n, at := int(le.Uint32(d[a:])), int(le.Uint32(d[a+nameAt:])), int(le.Uint32(d[offs+4*i:]))
		end := n + bytes.IndexByte(d[n:], 0)
		out = append(out, Entry{strings.ReplaceAll(string(d[n:end]), "\\", "/"), d[at : at+size]})
	}
	return out, nil
}

// Models finds every model in a file: an archive's, or a room's.
func Models(name string, d []byte) []Entry {
	if l, err := Entries(d); err == nil {
		out := []Entry{}
		for _, e := range l {
			if bytes.HasPrefix(e.Data, []byte("cmb ")) {
				e.Name = e.Name[strings.LastIndex(e.Name, "/")+1:]
				out = append(out, Entry{strings.TrimSuffix(e.Name, ".cmb"), e.Data})
			}
		}
		return out
	}
	out := []Entry{}
	if !bytes.HasPrefix(d, []byte("ZSI")) {
		return out
	}
	for at := 0; ; {
		i := bytes.Index(d[at:], []byte("cmb "))
		if i < 0 || at+i+0x50 > len(d) {
			return out
		}
		at += i
		n := int(le.Uint32(d[at+4:]))
		if v := le.Uint32(d[at+8:]); n < 0x50 || at+n > len(d) || v != 10 && v != 6 {
			at += 4
			continue
		}
		out = append(out, Entry{fmt.Sprintf("room%d", len(out)), d[at : at+n]})
		at += n
	}
}
