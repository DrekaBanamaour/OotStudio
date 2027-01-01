package longshot

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"math"
	"os"
	"strings"
)

// seeThrough says whether a picture shows nothing at all: a project's way to leave the game's logo out.
func seeThrough(file string) bool {
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return false
	}
	r := m.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if _, _, _, a := m.At(x, y).RGBA(); a != 0 {
				return false
			}
		}
	}
	return true
}

// hideLogo takes the logo, with its glow and smoke, out of the title screen's layouts, in place: each of its panes is
// made of no size and far above the screen. (Its pictures are in two of the game's files, one of them shared with the
// button icons, so they are let be.) It says how many layouts it did.
func hideLogo(b []byte) int {
	le, n := binary.LittleEndian, uint64(len(b))
	if n < 0x20 || string(b[:4]) != "SARC" {
		return 0
	}
	at, data := uint64(le.Uint16(b[4:])), uint64(le.Uint32(b[12:]))
	if at+12 > n || data > n {
		return 0
	}
	done := 0
	for i := uint64(0); i < uint64(le.Uint16(b[at+6:])); i++ {
		e := at + 12 + 16*i
		if e+16 > n {
			return 0
		}
		from, to := data+uint64(le.Uint32(b[e+8:])), data+uint64(le.Uint32(b[e+12:]))
		if from > to || to > n || to-from < 0x400 {
			return 0
		}
		d := b[from:to]
		m := uint64(len(d))
		panes, names := le.Uint64(d[0x120:]), le.Uint64(d[0x110+8:])
		count := uint64(le.Uint32(d[0x130:]))
		if string(d[:4]) != "BFFH" || count > 500 || panes > m-8*count || names > m-8*count {
			continue
		}
		hid := 0
		for k := uint64(0); k < count; k++ {
			p, o := le.Uint64(d[panes+8*k:]), le.Uint64(d[names+8*k:])
			if p > m-0x44 || o >= m {
				return 0
			}
			name, _, _ := bytes.Cut(d[o:min(o+64, m)], []byte{0})
			switch s := string(name); {
			case s == "N_LogoAll_00":
				le.PutUint32(d[p+8*4:], math.Float32bits(20000))
			case !strings.HasPrefix(s, "N_Logo") && !strings.HasPrefix(s, "P_Logo"):
				continue
			}
			le.PutUint64(d[p+4*4:], 0) // (its scale)
			hid++
		}
		if hid == 12 {
			done++
		}
	}
	return done
}
