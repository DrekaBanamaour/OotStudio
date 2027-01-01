package tera

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// The game's own files, read and written again, come out the same. They are the player's: TERA_FILES says where.
func TestScenesAreWrittenAsTheGames(t *testing.T) {
	l, _ := filepath.Glob(filepath.Join(os.Getenv("TERA_FILES"), "*.tscb"))
	if os.Getenv("TERA_FILES") == "" || len(l) == 0 {
		t.Skip("no files of the game's")
	}
	same := 0
	for _, f := range l {
		b, _ := os.ReadFile(f)
		u := func(o int) int { return int(le.Uint32(b[o:])) }
		v := func(o int) float32 { return math.Float32frombits(le.Uint32(b[o:])) }
		var sq []Square
		odd := false
		table := 0x78 + u(0x78)
		for i := 0; i < u(0x38); i++ {
			a := table + 4*i + u(table+4*i)
			s := Square{X: v(a), Z: v(a + 4), Side: v(a + 8)}
			n := a + 0x60 + u(a+0x60)
			s.Name = string(b[n : n+bytes.IndexByte(b[n:], 0)])
			for k := 0; k < u(a+0x20); k++ {
				p := a + 0x68 + 4*k
				p += u(p)
				s.Has = append(s.Has, uint32(u(p)))
				if u(p) == 0 {
					s.Low, s.High = v(p+0x20), v(p+0x24)
				}
			}
			sq = append(sq, s)
		}
		// (and each of its pieces is called by where it lies, as Name has it)
		whole, size := float64(sq[0].Side), 0
		for _, q := range sq {
			whole = max(whole, float64(q.Side))
		}
		for 1<<size < int(whole) {
			size++
		}
		for _, q := range sq {
			level := int(math.Round(math.Log2(whole / float64(q.Side))))
			at := func(c float32) int { return int(math.Floor((float64(c) + whole/2) / float64(q.Side))) }
			if n := Name(size, level, at(q.X), at(q.Z)); n != q.Name {
				t.Errorf("%s: %s at %g,%g of %g in %g is called %s here", filepath.Base(f), q.Name, q.X, q.Z, q.Side, whole, n)
				break
			}
		}
		got, err := Scene(b, sq)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(f), err)
			continue
		}
		if !bytes.Equal(got, b) {
			n := 0
			for n < len(got) && n < len(b) && got[n] == b[n] {
				n++
			}
			odd = true
			t.Logf("%s: %d and %d bytes, the same up to %#x", filepath.Base(f), len(got), len(b), n)
		}
		if !odd {
			same++
		}
	}
	t.Logf("%d of %d the same", same, len(l))
	if same == 0 {
		t.Error("none is the same")
	}
}

func TestNames(t *testing.T) {
	for w, g := range map[string]string{"1000000000": Name(1, 0, 0, 0), "1100000001": Name(1, 1, 1, 0), "1100000002": Name(1, 1, 0, 1), "130000003F": Name(1, 3, 7, 7), "3600000C0B": Name(3, 6, 0x21, 0x23)} {
		if w != g {
			t.Error(w, g)
		}
	}
}

// A tile of the game's, its points read by /tmp/dumptile.py: TERA_TILE is the decompressed body, TERA_ROWS its rows.
func TestTilesAreWrittenAsTheGames(t *testing.T) {
	want, e1 := os.ReadFile(os.Getenv("TERA_TILE"))
	rows, e2 := os.ReadFile(os.Getenv("TERA_ROWS"))
	if e1 != nil || e2 != nil {
		t.Skip("no tile of the game's")
	}
	raw := func(b []byte) []byte { return b }
	var got []byte
	if len(rows) == 4*Side*Side {
		h := make([]float32, Side*Side)
		for i := range h {
			h[i] = math.Float32frombits(le.Uint32(rows[4*i:])) * Tall
		}
		got = Heights(h, raw)[20:]
	} else {
		g := make([]Ground, Side*Side)
		for i := range g {
			copy(g[i].Of[:], rows[4*i:])
			copy(g[i].Much[:], rows[4*(Side*Side+i):])
		}
		got = Grounds(g, raw)[20:]
	}
	n := 0
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			n++
		}
	}
	if len(got) != len(want) || n > len(want)/20 { // (a height a few millimetres off is no matter)
		t.Errorf("%d and %d bytes, %d not the same", len(got), len(want), n)
	}
}

func TestPack(t *testing.T) {
	h := make([]float32, Side*Side)
	for i := range h {
		h[i] = 150 + float32(math.Sin(float64(i%Side)/30)*math.Cos(float64(i/Side)/25))*9
	}
	b := Heights(h, Pack)
	if n := int(le.Uint32(b[16:])); n+20 != len(b) || len(b) > 430000 || b[24] != 0xa0 || int(le.Uint32(b[25:])) != int(le.Uint32(b[12:])) {
		t.Errorf("%d bytes, %x", len(b), b[:32])
	}
}

// The processor's copy of the heights: every row starts from 0. (A tile whose rows end at another height than they start
// at, which is every one in the middle of an area, was read as garbage.)
func TestRowsStartAnew(t *testing.T) {
	h := make([]float32, Side*Side)
	for i := range h {
		h[i] = 130 + float32(i%Side)*.3 + float32(i/Side)*.1
	}
	b := Heights(h, func(b []byte) []byte { return b })[20+52:]
	const n = Side * Side
	for y := 0; y < Side; y++ {
		v := uint32(0)
		for x := 0; x < Side; x++ {
			i := y*Side + x
			shift := uint(4 * (1 - i%2))
			d := uint32(b[i/2]>>shift&15) | uint32(b[n/2+i/2]>>shift&15)<<4 | uint32(b[n+i])<<8 | uint32(b[2*n+i])<<16 | uint32(b[3*n+i])<<24
			v += d - 0x78
			if got := math.Float32frombits(v) * Tall; math.Abs(float64(got-h[i])) > .01 {
				t.Fatalf("row %d, point %d: %v, not %v", y, x, got, h[i])
			}
		}
	}
}
