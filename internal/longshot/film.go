package longshot

import (
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"ootstudio/internal/core"
	"ootstudio/internal/film"
)

// linkModel is young Link's, whose bones a film poses.
const linkModel = "Model/Player_Child.Player_Child.bfres.zs"

// piece is how much of a film's tracks is in one file: the engine reads at most 4 MB at once.
const piece = 3 << 20

// withOwn are a cutscene's cues with its film's.
func withOwn(a []rtStep, b []*core.Step) []rtStep {
	l := slices.Clone(a)
	for _, x := range b {
		l = append(l, rtStep{Step: x, Own: true})
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].T < l[j].T })
	return l
}

// reel puts a cutscene's film in the mod as the runtime reads it, and gives its name there and the cues it brings.
func (c *compiler) reel(x *core.Cutscene) (string, []*core.Step, error) {
	b, err := os.ReadFile(filepath.Join(c.dir, "files", filepath.FromSlash(x.Film)))
	if err != nil {
		return "", nil, err
	}
	f, err := film.Read(b)
	if err != nil {
		return "", nil, err
	}
	if c.release && f.OfGame {
		return "", nil, fmt.Errorf("it holds the game's own models, which stay on this PC: a mod others can install needs ones of your own")
	}
	at := "films/" + x.ID
	head := map[string]any{"fps": f.Fps, "frames": f.Frames, "camera": f.Camera, "link": f.Link, "high": 0, "radius": 0}
	var names []string
	var pose []float32
	if f.Link && len(f.Bones) > 0 {
		if c.look.raw == nil {
			return "", nil, fmt.Errorf("Link's bones could not be read from the game")
		}
		m, err := c.look.raw(linkModel)
		if err != nil {
			return "", nil, fmt.Errorf("Link's bones could not be read from the game: %v", err)
		}
		bones, err := film.Skeleton(m)
		if err != nil {
			return "", nil, err
		}
		var notes []string
		names, pose, notes = f.Body(bones)
		for _, n := range notes {
			c.problem("warning", "", "the cutscene %s: %s", x.Name, n)
		}
	}
	// (the same frames with Link's pose in the game's terms)
	size, lead := f.Size(), 0
	if f.Camera {
		lead += film.CamN
	}
	if f.Link {
		lead += film.LinkN
	}
	n, things := film.BoneN*len(names), film.ThingN*len(f.Things)
	out := make([]float32, 0, f.Frames*(lead+n+things))
	for i := range f.Frames {
		v := f.Data[i*size : (i+1)*size]
		out = append(append(append(out, v[:lead]...), pose[i*n:(i+1)*n]...), v[size-things:]...)
	}
	data, pieces := film.Bytes(out), 0
	for ; len(data) > 0; pieces++ {
		k := min(piece, len(data))
		c.files[fmt.Sprintf("%s-%d.dat", at, pieces)], data = data[:k], data[k:]
	}
	l := make([]string, len(f.Things))
	for i, t := range f.Things {
		l[i] = at + "/" + f.Parts[t.Part].File
		c.files[l[i]] = f.Files[f.Parts[t.Part].File]
	}
	if names == nil {
		names = []string{}
	}
	head["bones"], head["things"], head["pieces"] = names, l, pieces
	if f.Void != "" {
		v, _ := hex.DecodeString(f.Void[1:])
		var k [3]float64
		for i := range k { // (the engine lights in linear colours)
			s := float64(v[i]) / 255
			if k[i] = s / 12.92; s > 0.04045 {
				k[i] = math.Pow((s+0.055)/1.055, 2.4)
			}
		}
		r := math.Min(950, math.Max(60, 2.2*f.Reach()+20))
		head["ball"], head["radius"], head["high"] = at+"/void.glb", r, math.Max(300, r+100)
		c.files[at+"/void.glb"] = film.Ball(k)
	}
	c.files[at+".json"] = []byte(js(head))
	var own []*core.Step
	for _, q := range f.Cues {
		own = append(own, &core.Step{T: q.T, Kind: q.Kind, For: q.For, Strength: q.Strength, Color: q.Color, In: q.In})
	}
	if f.Sound != "" {
		s := at + strings.ToLower(path.Ext(f.Sound))
		c.files[s] = f.Files[f.Sound]
		own = append(own, &core.Step{Kind: "sound", File: s})
	}
	return at, own, nil
}
