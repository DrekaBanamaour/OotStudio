package longshot

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"ootstudio/internal/core"
)

// An area's own music. The game's is held silent there by its own actor for it, whose sounds of wind and birds go on; the
// mod's script plays the project's track (runtime/music.ts). The morning tune is the game's, read from the player's copy
// as a playtest is built.

const (
	silencer    = "AreaBgmOverrideActor_BgmSilence"
	morningTune = "Sound/Resource/Stream/BGM_SEQ_FIELDRM0.bwav"
)

type areaMusic struct {
	Map     string     `json:"map"`
	Out     string     `json:"out"`
	Loop    string     `json:"loop,omitempty"`
	At      float64    `json:"at,omitempty"`
	Volume  float64    `json:"volume"`
	Fade    float64    `json:"fade"`
	Morning string     `json:"morning,omitempty"`
	Cuts    *musicCuts `json:"cuts,omitempty"`
}

func (c *compiler) areaMusic(s *core.Scene) {
	m := s.Music
	if m == nil || s.Zone == nil {
		return
	}
	t := c.p.Track(m.Track)
	if t == nil {
		c.problem("warning", s.ID, "%s: its track is gone from the project: the game's music plays", s.Name)
		return
	}
	if t.Made == nil || t.Made.Key != t.Key() {
		c.problem("warning", s.ID, "%s: what the game plays of %s is not made yet: open the Music tab and build again", s.Name, t.Name)
		if t.Made == nil {
			return
		}
	}
	for _, f := range []string{t.Made.Out, t.Made.Loop} {
		if f != "" && !isFile(filepath.Join(c.dir, "files", filepath.FromSlash(f))) {
			c.problem("error", s.ID, "%s: the file the game plays of %s is missing: open the Music tab, wait until it is made, and play again", s.Name, t.Name)
			return
		}
	}
	a := areaMusic{Map: s.Map, Out: t.Made.Out, Loop: t.Made.Loop, At: t.Made.At, Volume: m.Volume, Fade: m.Fade}
	if a.Fade == 0 {
		a.Fade = 1.5
	}
	if len(c.p.Songs) > 0 && t.Made.At == 0 && t.Made.Length > 1 { // (it rests while Link plays the ocarina, and goes on from there)
		end := t.Made.Length
		if t.LoopB > 0 {
			end = t.LoopB
		}
		if b, err := os.ReadFile(filepath.Join(c.dir, "files", filepath.FromSlash(t.Made.Out))); err == nil {
			if l, at, err := cutMusic(b, end); err != nil {
				c.problem("warning", s.ID, "%s: its music begins anew after the ocarina: %v", s.Name, err)
			} else {
				a.Cuts = &musicCuts{Name: strings.TrimSuffix(t.Made.Out, ".ogg") + "-from-", At: at, Start: t.LoopA, End: end}
				for i, x := range l {
					c.files[fmt.Sprintf("%s%d.ogg", a.Cuts.Name, i)] = x
				}
			}
		}
	}
	if m.Morning {
		switch {
		case c.release:
			c.problem("warning", s.ID, "%s: the morning tune is the game's and stays on this PC: a mod others install goes without it", s.Name)
		case c.look.raw == nil:
		default:
			b, err := c.look.raw(morningTune)
			if err == nil {
				b, err = bwavToWav(b)
			}
			if err != nil {
				c.problem("warning", s.ID, "%s: the game's morning tune: %v", s.Name, err)
			} else {
				a.Morning = "media/morning.wav"
				c.files[a.Morning] = b
			}
		}
	}
	c.put(s, s.ID, "silence", place{Actor: silencer, Layer: "dynamic", Position: s.Spawn.Position, CreateRange: 2000})
	c.areas = append(c.areas, a)
}

// bwavToWav reads one of the game's streams (BWAV, DSP-ADPCM) into a 16-bit WAV.
func bwavToWav(b []byte) (out []byte, err error) {
	defer func() {
		if recover() != nil {
			out, err = nil, fmt.Errorf("it is cut short")
		}
	}()
	le := binary.LittleEndian
	if string(b[:4]) != "BWAV" || le.Uint16(b[4:]) != 0xfeff {
		return nil, fmt.Errorf("not one of the game's streams")
	}
	n := int(le.Uint16(b[14:]))
	if n < 1 || n > 2 {
		return nil, fmt.Errorf("it has %d channels", n)
	}
	rate, samples := 0, 0
	ch := make([][]int16, n)
	for c := range ch {
		h := b[0x10+0x4c*c:]
		if le.Uint16(h) != 1 {
			return nil, fmt.Errorf("it is packed another way (%d)", le.Uint16(h))
		}
		rate, samples = int(le.Uint32(h[4:])), int(le.Uint32(h[8:]))
		var co [16]int
		for i := range co {
			co[i] = int(int16(le.Uint16(h[0x10+2*i:])))
		}
		at := int(le.Uint32(h[0x30:]))
		o := make([]int16, 0, samples)
		h1, h2 := 0, 0
		for len(o) < samples {
			p := int(b[at])
			scale, k := 1<<(p&15), p>>4&7*2
			for i := 0; i < 14 && len(o) < samples; i++ {
				v := int(b[at+1+i/2])
				if i%2 == 0 {
					v >>= 4
				}
				v &= 15
				if v > 7 {
					v -= 16
				}
				x := (v*scale<<11 + 1024 + co[k]*h1 + co[k+1]*h2) >> 11
				x = max(math.MinInt16, min(math.MaxInt16, x))
				h2, h1 = h1, x
				o = append(o, int16(x))
			}
			at += 8
		}
		ch[c] = o
	}
	size := samples * n * 2
	out = append(out, "RIFF"...)
	out = le.AppendUint32(out, uint32(36+size))
	out = append(out, "WAVEfmt "...)
	out = le.AppendUint32(out, 16)
	out = le.AppendUint16(out, 1)
	out = le.AppendUint16(out, uint16(n))
	out = le.AppendUint32(out, uint32(rate))
	out = le.AppendUint32(out, uint32(rate*n*2))
	out = le.AppendUint16(out, uint16(n*2))
	out = le.AppendUint16(out, 16)
	out = append(out, "data"...)
	out = le.AppendUint32(out, uint32(size))
	for i := 0; i < samples; i++ {
		for c := range ch {
			out = le.AppendUint16(out, uint16(ch[c][i]))
		}
	}
	return out, nil
}
