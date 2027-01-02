package film

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func open(t *testing.T, name string) *Film {
	b, err := os.ReadFile(name)
	if err != nil {
		t.Skip(err)
	}
	f, err := Read(b)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// where plays a body's pose as the engine does and gives where its bones are in the film's space at a frame.
func where(f *Film, game []Bone, fr int) map[string][3]float64 {
	names, pose, _ := f.Body(game)
	local := map[string][]float32{}
	for i, n := range names {
		local[n] = pose[(fr*len(names)+i)*BoneN:][:BoneN]
	}
	at := f.Data[fr*f.Size()+CamN:]
	yaw := float64(at[3]) * math.Pi / 180
	q0, t0 := [4]float64{0, math.Sin(yaw / 2), 0, math.Cos(yaw / 2)}, [3]float64{float64(at[0]), float64(at[1]), float64(at[2])}
	q, p, out := make([][4]float64, len(game)), make([][3]float64, len(game)), map[string][3]float64{}
	for i, b := range game {
		lq, lt := b.Q, b.T
		if v := local[b.Name]; v != nil {
			lq, lt = [4]float64{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}, [3]float64{float64(v[4]), float64(v[5]), float64(v[6])}
		}
		pq, pt := q0, t0
		if b.Parent >= 0 {
			pq, pt = q[b.Parent], p[b.Parent]
		}
		q[i], p[i] = mul(pq, lq), add(pt, turn(pq, lt))
		out[b.Name] = p[i]
	}
	return out
}

func TestShapes(t *testing.T) {
	f := open(t, "testdata/shapes.ootfilm")
	if f.Frames != 31 || !f.Camera || !f.Link || len(f.Things) != 5 || len(f.Cues) != 2 || f.Void != "#101830" {
		t.Fatalf("%+v", f.Head)
	}
	r := math.Sqrt2 / 2
	// (the game's own bones, turned otherwise than Blender's)
	game := []Bone{{Name: "Root", Parent: -1, Q: [4]float64{0, 0, 0, 1}}, {Name: "Skl_Root", Q: [4]float64{0, 0, r, r}, T: [3]float64{0, .5, 0}},
		{Name: "Spine_1", Parent: 1, Q: [4]float64{0, 0, 0, 1}, T: [3]float64{.1, 0, 0}}, {Name: "Arm_1_L", Parent: 2, Q: [4]float64{0, r, 0, r}, T: [3]float64{.2, -.1, 0}}, {Name: "Ph_Hat", Parent: 2, Q: [4]float64{0, 0, 0, 1}, T: [3]float64{.4, 0, -.1}}}
	w := where(f, game, 19)
	for n, v := range map[string][3]float64{"Skl_Root": {0.8453, 2.5429, 1.5266}, "Arm_1_L": {1.0026, 2.8172, 1.5341}, "Ph_Hat": {0.9277, 3.0405, 1.6013}} {
		d := sub(w[n], v)
		if math.Abs(d[0])+math.Abs(d[1])+math.Abs(d[2]) > .001 {
			t.Errorf("%s is at %v", n, w[n])
		}
	}
	if g := Ball([3]float64{.1, .2, .3}); g[0] != 'g' {
		t.Error("no ball")
	} else if n, _, err := weigh(g); err != nil || n != 2304 {
		t.Error(n, err)
	}
	if _, err := Read([]byte("PK")); err == nil {
		t.Error("read nothing")
	}
}

// TestReal holds a film of the game's own Link against where Blender had his bones: FILM, FILM_MODEL and FILM_TRUTH name them.
func TestReal(t *testing.T) {
	if os.Getenv("FILM") == "" {
		t.Skip("no FILM")
	}
	b, _ := os.ReadFile(os.Getenv("FILM_MODEL"))
	game, err := Skeleton(b)
	if err != nil {
		t.Fatal(err)
	}
	f := open(t, os.Getenv("FILM"))
	names, _, notes := f.Body(game)
	t.Log(len(game), names, notes)
	var truth map[string][3]float64
	j, _ := os.ReadFile(os.Getenv("FILM_TRUTH"))
	if err := json.Unmarshal(j, &truth); err != nil {
		t.Fatal(err)
	}
	w, far, who := where(f, game, 19), 0.0, ""
	for n, v := range truth {
		d := sub(w[n], v)
		if e := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]); e > far {
			far, who = e, n
		}
	}
	if t.Logf("farthest: %s, %.5f m of %d", who, far, len(truth)); far > .002 {
		t.Error("not where Blender has them")
	}
}
