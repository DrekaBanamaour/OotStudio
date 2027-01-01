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

// The same mesh written here and by Longshot's own writer: PHIVE_ORACLE names a build of it (docs/ARCHITECTURE.md).
func TestSameBytesAsLongshot(t *testing.T) {
	tool := os.Getenv("PHIVE_ORACLE")
	if tool == "" {
		t.Skip("PHIVE_ORACLE is not set")
	}
	r := rand.New(rand.NewSource(7))
	for n := 0; n < 60; n++ {
		surf := []Surface{Ground, {14, 0, 0, 0x3fffff, 1}, {3, 2, 9, 7, 8}}[:1+n%3]
		var qs []Quad
		w := 1 + r.Intn(60)
		cell, far := 0.25+r.Float64()*3, r.Float64()*4000
		h := func(i, j int) [3]float64 {
			return [3]float64{far + float64(i)*cell, 20 * math.Sin(float64(i)*0.13+float64(n)) * math.Cos(float64(j)*0.17), float64(j)*cell - far/2}
		}
		for j := 0; j < w; j++ {
			for i := 0; i < w; i++ {
				q := Quad{[4][3]float64{h(i, j), h(i, j+1), h(i+1, j+1), h(i+1, j)}, r.Intn(len(surf))}
				if r.Intn(4) == 0 {
					q.P[3] = q.P[2]
				}
				qs = append(qs, q)
			}
		}
		if n%5 == 0 { // (a face wider than a piece)
			qs = append(qs, Quad{[4][3]float64{{-90, 0, -70}, {-90, 3, 80}, {110, 3, 80}, {110, 0, -70}}, 0})
		}
		var b []byte
		le := binary.LittleEndian
		b = le.AppendUint32(b, uint32(len(surf)))
		for _, s := range surf {
			b = le.AppendUint64(le.AppendUint64(le.AppendUint64(le.AppendUint32(le.AppendUint32(b, s.Material), s.Sub), s.Tags), s.Layers), s.SubLayer)
		}
		b = le.AppendUint32(b, uint32(len(qs)))
		for _, q := range qs {
			b = le.AppendUint32(b, uint32(q.Surface))
			for _, p := range q.P {
				for _, v := range p {
					b = le.AppendUint64(b, math.Float64bits(v))
				}
			}
		}
		in, out := filepath.Join(t.TempDir(), "in"), filepath.Join(t.TempDir(), "out")
		if err := os.WriteFile(in, b, 0o644); err != nil {
			t.Fatal(err)
		}
		said, err := exec.Command(tool, in, out).CombinedOutput()
		mine, e2 := File(qs, surf)
		if (err != nil) != (e2 != nil) {
			t.Fatalf("mesh %d: Longshot: %s; here: %v", n, said, e2)
		}
		if err != nil {
			continue
		}
		theirs, _ := os.ReadFile(out)
		if !bytes.Equal(mine, theirs) {
			at := 0
			for at < min(len(mine), len(theirs)) && mine[at] == theirs[at] {
				at++
			}
			t.Fatalf("mesh %d of %d quads: %d bytes here, %d there, the first other at %d", n, len(qs), len(mine), len(theirs), at)
		}
	}
}
