package longshot

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"image"
	"image/draw"
	_ "image/jpeg" // (the kinds a map comes as)
	_ "image/png"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"

	"ootstudio/internal/bntx"
	"ootstudio/internal/core"
)

// The project's map of the world in the place of the game's. The game draws one picture (MapTexWorldAll_00) and, by a
// layout (PaMapWorld_00), the names of its thirty places over it. Both are changed in place: the picture's pixels, and
// where the names stand. The names of the places the project's areas took go to the areas' own; the rest is set down past
// the sheet's corner and drawn at no size, as is what moves on the game's own picture (flags, water, the clouds over
// where Link has not been).

const (
	worldFile    = "Common."
	worldPicture = "MapTexWorldAll_00"
	worldClouds  = "MapTexWorldCloud_"
	worldCastle  = "MapTexWorldGanonCastle_00"
	worldLayout  = "PaMapWorld_00.buil"
	worldAcross  = 7680 // the layout's own measure of the sheet
	worldDown    = 5600
)

type world struct {
	file    string // the picture
	sum     [32]byte
	at      map[string][2]float64 // by scene
	panes   map[string][2]float64 // by the layout's name for a place
	compass *[2]float64
}

// worldOf is the project's map, nil when it has none.
func (c *compiler) worldOf(p *core.Project, release bool) *world {
	w := p.World
	if w == nil || w.Picture == "" {
		return nil
	}
	if w.OfGame && release {
		c.problem("error", "", "the map of the world has parts of the game's own in it, which stay on this PC: a mod others can install needs a picture that is all your own")
		return nil
	}
	f := filepath.Join(c.dir, "files", filepath.FromSlash(path.Clean(w.Picture)))
	b, err := os.ReadFile(f)
	if err != nil {
		c.problem("error", "", "the map of the world: %v", err)
		return nil
	}
	return &world{file: f, sum: sha256.Sum256(b), at: w.Places, panes: map[string][2]float64{}, compass: w.Compass}
}

// key tells this map's changes from another's.
func (w *world) key(pic bool) []byte {
	if pic {
		return append([]byte("world4"), w.sum[:]...)
	}
	return []byte("world2" + js(map[string]any{"panes": w.panes, "compass": w.compass}))
}

// picture is the change of the game's pictures: the map's pixels, with the other changes before or after them.
func (w *world) picture(b []byte, ed []edit) ([]edit, error) {
	odd := func() ([]edit, error) {
		return nil, core.Errf("engine_failed", "the game's map of the world is not as the studio knows it")
	}
	le, n := binary.LittleEndian, uint64(len(b))
	if n < 0x48 || string(b[:4]) != "BNTX" {
		return odd()
	}
	tab := le.Uint64(b[0x28:])
	var out []edit
	for i := uint64(0); i < uint64(le.Uint32(b[0x24:])) && tab+8*i+8 <= n; i++ {
		t := le.Uint64(b[tab+8*i:])
		if n < 0xA0 || t > n-0xA0 {
			return odd()
		}
		nm := le.Uint64(b[t+0x60:])
		if nm > n-2 || nm+2+uint64(le.Uint16(b[nm:])) > n {
			return odd()
		}
		s := string(b[nm+2 : nm+2+uint64(le.Uint16(b[nm:]))])
		if strings.HasPrefix(s, worldClouds) { // (white is paper laid over the map, a place's until Link has been there: read as black, nothing is hidden)
			out = append(out, edit{int(t + 0x58), []byte{0, 0, 0, 1}})
			continue
		}
		switch s {
		case worldPicture:
		case worldCastle: // (Ganon's castle, laid over Hyrule's: read as clear)
			out = append(out, edit{int(t + 0x58), []byte{1, 1, 1, 0}})
			continue
		default:
			continue
		}
		at := le.Uint64(b[t+0x70:])
		if at > n-8 || le.Uint32(b[t+0x1C:]) != bntx.ASTC4SRGB || le.Uint16(b[t+0x16:]) != 1 {
			return odd()
		}
		at = le.Uint64(b[at:])
		f, err := os.ReadFile(w.file)
		if err != nil {
			return nil, err
		}
		im, _, err := image.Decode(bytes.NewReader(f))
		if err != nil {
			return nil, core.Errf("bad_argument", "the picture of the map: %v", err)
		}
		W, H := int(le.Uint32(b[t+0x24:])), int(le.Uint32(b[t+0x28:]))
		if W < 1 || H < 1 || W > 8192 || H > 8192 {
			return odd()
		}
		px, err := bntx.ASTC4(W, H, int(le.Uint32(b[t+0x34:])&7), fit(im, W, H))
		if err != nil {
			return nil, err
		}
		if size := uint64(le.Uint32(b[t+0x50:])); uint64(len(px)) > size || at > n-size || size > n {
			return odd()
		}
		out = append(out, edit{int(at), px})
		for _, e := range ed {
			if e.at != int(t+0x58) { // (it has its own colours: they are not turned)
				out = append(out, e)
			}
		}
	}
	if len(out) < 20 {
		return odd()
	}
	sortEdits(out)
	return out, nil
}

// fit is a picture's pixels at a size, each the mean of what it covers.
func fit(im image.Image, w, h int) []byte {
	r := im.Bounds()
	s := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(s, s.Rect, im, r.Min, draw.Src)
	if r.Dx() == w && r.Dy() == h {
		return s.Pix
	}
	out := make([]byte, w*h*4)
	for y := 0; y < h; y++ {
		y0 := y * r.Dy() / h
		y1 := max(y0+1, (y+1)*r.Dy()/h)
		for x := 0; x < w; x++ {
			x0 := x * r.Dx() / w
			x1 := max(x0+1, (x+1)*r.Dx()/w)
			var v [4]int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					for i := range v {
						v[i] += int(s.Pix[yy*s.Stride+4*xx+i])
					}
				}
			}
			for i := range v {
				out[4*(y*w+x)+i] = byte(v[i] / ((y1 - y0) * (x1 - x0)))
			}
		}
	}
	return out
}

// places moves the names in the layout archive b.
func (w *world) places(b []byte) error {
	le, found := binary.LittleEndian, 0
	odd := core.Errf("engine_failed", "the layout of the game's map of the world is not as the studio knows it")
	if len(b) < 0x20 || string(b[:4]) != "SARC" {
		return odd
	}
	at, data := int(le.Uint16(b[4:])), int(le.Uint32(b[12:]))
	if at+12 > len(b) || data > len(b) {
		return odd
	}
	count := int(le.Uint16(b[at+6:]))
	names := at + 12 + 16*count + 8
	for i := 0; i < count && at+28+16*i <= len(b); i++ {
		e := b[at+12+16*i:]
		from, to, nm := data+int(le.Uint32(e[8:])), data+int(le.Uint32(e[12:])), names+int(le.Uint32(e[4:])&0xffffff)*4
		if from > to || to > len(b) || to-from < 0x400 || nm >= len(b) {
			continue
		}
		if s, _, _ := bytes.Cut(b[nm:min(nm+80, len(b))], []byte{0}); string(s) != worldLayout {
			continue
		}
		// the panes: their names by pointers, and for each 17 numbers, of which 4 and 5 are its scale, 7 and 8 where it
		// is, 11 and 12 its size
		d := b[from:to]
		n := uint64(len(d))
		np, rp := le.Uint64(d[0x118:]), le.Uint64(d[0x320:])
		const stride = 0x44
		if string(d[:4]) != "BFFH" || np > n-8 || rp > n-stride {
			return odd
		}
		have := map[string]bool{}
		for k := uint64(0); np+8*k+8 <= n && np+8*k < le.Uint64(d[np:]) && rp+stride*(k+1) <= n; k++ {
			p := le.Uint64(d[np+8*k:])
			if p >= n {
				break
			}
			s, _, ok := bytes.Cut(d[p:min(p+64, n)], []byte{0})
			if !ok {
				break
			}
			name, r := string(s), d[rp+stride*k:]
			set := func(at int, v float64) { le.PutUint32(r[4*at:], math.Float32bits(float32(v))) }
			put := func(p [2]float64) { set(7, (p[0]-.5)*worldAcross); set(8, (.5-p[1])*worldDown) }
			have[name] = true
			switch {
			case strings.HasPrefix(name, "Pa_"):
				if p, ok := w.panes[name]; ok {
					put(p)
				} else {
					put([2]float64{1.05, 1.05})
					set(4, 0)
					set(5, 0)
				}
			case strings.HasPrefix(name, "P_") && strings.HasSuffix(name, "Anim_00"), strings.HasPrefix(name, "P_CloudTex_"):
				set(4, 0)
				set(5, 0)
				set(11, 0)
				set(12, 0)
			case name == "N_CloudTex_00":
				set(4, 0)
				set(5, 0)
			case name == "P_Deco_00" && w.compass != nil:
				put(*w.compass)
			}
		}
		for p := range w.panes {
			if !have[p] {
				return odd
			}
		}
		if !have["N_CloudTex_00"] || !have["Pa_Field_00"] {
			return odd
		}
		found++
	}
	if found == 0 {
		return odd
	}
	return nil
}
