package longshot

import (
	"encoding/binary"
	"fmt"
	"math"
)

// A mod's sound cannot be paused, nor begun in its middle. So that an area's music can go on where it was (Link took out
// his ocarina), the build has it again from points along its way: each a file of the same packets, from there to where
// the music comes round. Nothing is decoded or packed anew.

// musicCuts are the points of a track it can go on from, in seconds: file i, <Name><i>.ogg, begins at At[i].
type musicCuts struct {
	Name  string    `json:"name"`
	At    []float64 `json:"at"`
	Start float64   `json:"start"` // where it comes round to
	End   float64   `json:"end"`   // from where
}

type oggPage struct {
	packets [][]byte // those that end in it
	granule int64    // the samples heard by the end of the last
}

// oggPages reads an Ogg file of one stream.
func oggPages(b []byte) (pages []oggPage, serial uint32, err error) {
	le := binary.LittleEndian
	var open []byte
	for at := 0; at < len(b); {
		if len(b)-at < 27 || string(b[at:at+4]) != "OggS" {
			return nil, 0, fmt.Errorf("no page at %d", at)
		}
		n := int(b[at+26])
		if len(b)-at < 27+n {
			return nil, 0, fmt.Errorf("it is cut short")
		}
		p := oggPage{granule: int64(le.Uint64(b[at+6:]))}
		serial = le.Uint32(b[at+14:])
		seg, q := b[at+27:at+27+n], at+27+n
		if b[at+5]&1 == 0 {
			open = nil
		}
		for _, s := range seg {
			if len(b)-q < int(s) {
				return nil, 0, fmt.Errorf("it is cut short")
			}
			open = append(open, b[q:q+int(s)]...)
			q += int(s)
			if s < 255 {
				p.packets, open = append(p.packets, open), nil
			}
		}
		if len(p.packets) > 0 {
			pages = append(pages, p)
		}
		at = q
	}
	return
}

var oggTable = func() (t [256]uint32) {
	for i := range t {
		r := uint32(i) << 24
		for range 8 {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return
}()

// put writes a page; packets too many for one go over several.
func (p oggPage) put(out []byte, serial uint32, seq *uint32, flags byte) []byte {
	le := binary.LittleEndian
	for first := true; first || len(p.packets) > 0; first = false {
		var lace, body []byte
		for len(p.packets) > 0 && len(lace)+len(p.packets[0])/255+1 <= 255 {
			k := p.packets[0]
			for n := len(k); ; n -= 255 {
				if n < 255 {
					lace = append(lace, byte(n))
					break
				}
				lace = append(lace, 255)
			}
			body, p.packets = append(body, k...), p.packets[1:]
		}
		if len(lace) == 0 {
			break // (one of 64 KB: no sound has that)
		}
		f, g := flags, p.granule
		if len(p.packets) > 0 {
			f, g = flags&^4, -1
		}
		at := len(out)
		out = append(out, "OggS\x00"...)
		out = append(out, f)
		out = le.AppendUint64(out, uint64(g))
		out = le.AppendUint32(out, serial)
		out = le.AppendUint32(out, *seq)
		out = append(out, 0, 0, 0, 0, byte(len(lace)))
		out = append(append(out, lace...), body...)
		crc := uint32(0)
		for _, x := range out[at:] {
			crc = crc<<8 ^ oggTable[byte(crc>>24)^x]
		}
		le.PutUint32(out[at+22:], crc)
		*seq++
	}
	return out
}

// cutMusic has an Ogg Vorbis file from points along it to end (seconds), at most 40 and a second apart or more.
func cutMusic(b []byte, end float64) (files [][]byte, at []float64, err error) {
	pages, serial, err := oggPages(b)
	if err != nil {
		return nil, nil, err
	}
	var head [][]byte
	for len(head) < 3 && len(pages) > 0 {
		head, pages = append(head, pages[0].packets...), pages[1:]
	}
	if len(head) != 3 || len(head[0]) < 30 || string(head[0][1:7]) != "vorbis" || len(pages) == 0 {
		return nil, nil, fmt.Errorf("it is not as the studio makes them")
	}
	rate := float64(binary.LittleEndian.Uint32(head[0][12:]))
	last := int64(end * rate)
	if last <= 0 || last > pages[len(pages)-1].granule {
		last = pages[len(pages)-1].granule
	}
	end = float64(last) / rate
	step := math.Max(1, end/40)
	for i := 0; float64(i)*step < end-.5; i++ {
		want, from := int64(float64(i)*step*rate), 0
		for from < len(pages)-1 && pages[from].granule <= want { // (the page the point is in)
			from++
		}
		// (the page before it goes along: the first packet is only heard with the one after it)
		base, k := int64(0), from
		if i == 0 {
			from, k = 0, 0
		}
		if k > 0 {
			k--
			base = pages[k].granule
		}
		seq := uint32(0)
		out := oggPage{packets: head[:1]}.put(nil, serial, &seq, 2)
		out = oggPage{packets: head[1:]}.put(out, serial, &seq, 0)
		if k < from { // (of that page only its last packet, which begins at the point and is not heard)
			p := pages[k].packets
			out = oggPage{packets: p[len(p)-1:]}.put(out, serial, &seq, 0)
		}
		for j := from; j < len(pages); j++ {
			p, f := pages[j], byte(0)
			if p.granule >= last || j == len(pages)-1 {
				p.granule, f = min(p.granule, last), 4
			}
			p.granule -= base
			out = p.put(out, serial, &seq, f)
			if f != 0 {
				break
			}
		}
		files, at = append(files, out), append(at, math.Round(float64(base)/rate*1e6)/1e6)
	}
	return files, at, nil
}
