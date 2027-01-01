package phive

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A map's solids written here and by Longshot's own writer: COMPOUND_ORACLE names a build of it (docs/ARCHITECTURE.md).
func TestCompoundSameBytesAsLongshot(t *testing.T) {
	tool := os.Getenv("COMPOUND_ORACLE")
	if tool == "" {
		t.Skip("COMPOUND_ORACLE is not set")
	}
	r := rand.New(rand.NewSource(5))
	le := binary.LittleEndian
	surf := []Surface{Ground, {14, 0, 0, 0x3fffff, 1}, {3, 2, 9, 7, 8}}
	for n := 0; n < 40; n++ {
		var placed []Placed
		b := le.AppendUint32(nil, uint32(1+n%4))
		for p := 0; p < 1+n%4; p++ {
			x := Placed{Hash: r.Uint64()}
			nb := 1 + r.Intn(3)
			b = le.AppendUint32(le.AppendUint64(b, x.Hash), uint32(nb))
			for i := 0; i < nb; i++ {
				y := Body{Surface: surf[r.Intn(3)], Layer: []uint8{6, 6, 2}[r.Intn(3)]}
				w, cell, far := 1+r.Intn(70), 0.5+r.Float64()*2, r.Float64()*900
				h := func(i, j int) [3]float64 {
					return [3]float64{far + float64(i)*cell, 30 * math.Sin(float64(i)*0.13+float64(n)) * math.Cos(float64(j)*0.17), float64(j)*cell - far/2}
				}
				for j := 0; j < w; j++ {
					for i := 0; i < w; i++ {
						q := Quad{P: [4][3]float64{h(i, j), h(i, j+1), h(i+1, j+1), h(i+1, j)}}
						if r.Intn(3) == 0 {
							q.P[3] = q.P[2]
						}
						y.Quads = append(y.Quads, q)
					}
				}
				s := y.Surface
				b = append(b, y.Layer)
				b = le.AppendUint64(le.AppendUint64(le.AppendUint64(le.AppendUint32(le.AppendUint32(b, s.Material), s.Sub), s.Tags), s.Layers), s.SubLayer)
				b = le.AppendUint32(b, uint32(len(y.Quads)))
				for _, q := range y.Quads {
					for _, p := range q.P {
						for _, v := range p {
							b = le.AppendUint64(b, math.Float64bits(v))
						}
					}
				}
				x.Bodies = append(x.Bodies, y)
			}
			placed = append(placed, x)
		}
		var waters []Water
		b = le.AppendUint32(b, uint32(n%3))
		for i := 0; i < n%3; i++ {
			w := Water{At: [3]float64{1, 2, float64(i)}, Size: [3]float64{8, 4, 9}, Turn: 0.5, Hash: placed[0].Hash + uint64(i)}
			waters = append(waters, w)
			for _, v := range []float64{w.At[0], w.At[1], w.At[2], w.Size[0], w.Size[1], w.Size[2], w.Turn} {
				b = le.AppendUint64(b, math.Float64bits(v))
			}
			b = le.AppendUint64(b, w.Hash)
		}
		d := t.TempDir()
		in, out := filepath.Join(d, "in"), filepath.Join(d, "out")
		if err := os.WriteFile(in, b, 0o644); err != nil {
			t.Fatal(err)
		}
		said, err := exec.Command(tool, in, out).CombinedOutput()
		mine, e2 := Compound("OS_Zone_Child", 0x123456789abc, placed, waters)
		if err != nil || e2 != nil {
			t.Fatalf("map %d: Longshot: %s; here: %v", n, said, e2)
		}
		theirs, _ := os.ReadFile(out)
		if !bytes.Equal(mine, theirs) {
			at := 0
			for at < min(len(mine), len(theirs)) && mine[at] == theirs[at] {
				at++
			}
			t.Fatalf("map %d: %d bytes here, %d there, the first other at %d", n, len(mine), len(theirs), at)
		}
	}
}
