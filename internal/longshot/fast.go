package longshot

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"ootstudio/internal/bc7"
	"ootstudio/internal/bntx"
	"ootstudio/internal/geom"
	"ootstudio/internal/phive"
)

// Longshot packs each prop's pictures as the game starts, one after another and for each prop anew: more than a second
// a prop, minutes for a large area. The studio can pack them itself before, on all of the PC's cores and each once
// however many props wear it. Those go in the mod as texture files of their own, and the props are models that name
// them, which takes Longshot no time. It is for playtests: a mod to share keeps its plain pictures.

// slots are the textures of the game's model that carries a prop, by what the studio calls them: where the game reads
// each channel, whether it is a colour, and what is worn when a prop has none.
var slots = []struct {
	key, suffix string
	channels    [4]byte
	colour      bool
	flat        [4]byte
}{
	{"basecolor", "Alb", [4]byte{2, 3, 4, 5}, true, [4]byte{128, 128, 128, 255}},
	{"normal", "Nrm", [4]byte{2, 3, 0, 1}, false, [4]byte{128, 128, 255, 255}},
	{"roughness", "Rgh", [4]byte{2, 2, 2, 2}, false, [4]byte{153, 153, 153, 255}},
	{"metallic", "Mtl", [4]byte{2, 2, 2, 2}, false, [4]byte{0, 0, 0, 255}},
}

// worn is a prop that is a model wearing packed textures.
type worn struct {
	GLTF  string            `json:"gltf"`
	Wears map[string]string `json:"wears"` // the game's texture's suffix: the texture's name
}

// slow: the window's option "Fast playtest starts" is off.
func (a *Adapter) slow() bool {
	b, err := os.ReadFile(filepath.Join(a.data, "window.json"))
	var s struct{ Quick string }
	return err == nil && json.Unmarshal(b, &s) == nil && s.Quick == "no"
}

// quick gives the props with no box of their own packed textures in place of pictures.
func (c *compiler) quick() {
	if !bc7.Ready || c.release || c.slow {
		return
	}
	type work struct {
		name, file string // file: among the mod's, or "" for a flat one
		slot       int
		flip       bool // its green turned round
		out        []byte
	}
	jobs := map[string]*work{}
	for i := range c.props {
		p := &c.props[i]
		if p.Collision != "none" {
			continue
		}
		m, err := geom.Decode(c.files[p.Mesh])
		if err != nil {
			continue
		}
		flip, ok := turned(m)
		if !ok {
			continue
		}
		w := &worn{GLTF: strings.TrimSuffix(p.Mesh, ".lsmesh") + ".glb", Wears: map[string]string{}}
		for k, s := range slots {
			f := p.Textures[s.key]
			b := s.flat[:]
			if f != "" {
				b = c.files[f]
			}
			turn := flip && s.key == "normal" && f != ""
			n := "OotS_" + short([]byte("packed 1"), b, []byte{byte(k)}, []byte{map[bool]byte{true: 1}[turn]})
			if jobs[n] == nil {
				jobs[n] = &work{name: n, file: f, slot: k, flip: turn}
			}
			w.Wears[s.suffix] = n
		}
		if c.files[w.GLTF] == nil {
			c.files[w.GLTF] = glb(m)
		}
		p.Worn, p.Textures, p.Mesh = w, nil, ""
	}
	if len(jobs) == 0 {
		return
	}
	dir := filepath.Join(c.dir, "build", "cache", "packed")
	_ = os.MkdirAll(dir, 0o755)
	todo := make(chan *work)
	var wg sync.WaitGroup
	for range max(1, runtime.NumCPU()-1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range todo {
				at := filepath.Join(dir, j.name+".bntx")
				if b, err := os.ReadFile(at); err == nil && len(b) > 0x1000 && string(b[:4]) == "BNTX" {
					j.out = b
					continue
				}
				s := slots[j.slot]
				img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
				for k := range img.Pix {
					img.Pix[k] = s.flat[k%4]
				}
				if j.file != "" {
					d, err := png.Decode(bytes.NewReader(c.files[j.file]))
					if err != nil {
						continue
					}
					img = image.NewNRGBA(image.Rect(0, 0, d.Bounds().Dx(), d.Bounds().Dy()))
					draw.Draw(img, img.Rect, d, d.Bounds().Min, draw.Src)
				}
				if j.flip {
					for k := 1; k < len(img.Pix); k += 4 {
						img.Pix[k] = 255 - img.Pix[k]
					}
				}
				b, err := bntx.WritePacked(j.name, s.colour, s.channels, img.Rect.Dx(), img.Rect.Dy(), img.Pix, func(px []byte, w, h int) []byte { return bc7.Pack(px, w, h, s.colour) })
				if err != nil {
					continue
				}
				j.out = b
				if os.WriteFile(at+".tmp", b, 0o644) == nil {
					_ = os.Rename(at+".tmp", at)
				}
			}
		}()
	}
	for _, j := range jobs {
		todo <- j
	}
	close(todo)
	wg.Wait()
	for _, j := range jobs {
		if j.out == nil {
			c.problem("error", "", "a picture could not be packed: %s", j.file)
			continue
		}
		c.files["romfs/Tex/"+j.name+".bntx.zs"] = phive.Frame(j.out)
	}
	// (the pictures and meshes nothing names any more)
	rest, _ := json.Marshal([]any{c.props, c.solids, c.gears})
	for f := range c.files {
		if (strings.HasPrefix(f, "surfaces/") || strings.HasPrefix(f, "meshes/") && strings.HasSuffix(f, ".lsmesh")) && !bytes.Contains(rest, []byte(f)) {
			delete(c.files, f)
		}
	}
	c.sweep(dir, jobs2names(jobs))
}

func jobs2names[T any](m map[string]T) map[string]bool {
	o := map[string]bool{}
	for k := range m {
		o[k+".bntx"] = true
	}
	return o
}

// sweep keeps what this build used and a while's worth of what others did.
func (c *compiler) sweep(dir string, used map[string]bool) {
	l, _ := os.ReadDir(dir)
	if len(l) < 3*len(used)+200 {
		return
	}
	for _, e := range l {
		if !used[e.Name()] {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// turned: Longshot works out a model's tangents from its texture's directions, where a prop's are its file's own. It
// says whether they come out the other way round, for the relief to be turned with them; false: partly so, and the
// prop stays as it was.
func turned(m *geom.Mesh) (flip, ok bool) {
	yes, no := 0.0, 0.0
	for i := 0; i+2 < len(m.I); i += 3 {
		a, b, c := m.V[m.I[i]], m.V[m.I[i+1]], m.V[m.I[i+2]]
		var e1, e2 geom.V3
		for k := range e1 {
			e1[k], e2[k] = b.P[k]-a.P[k], c.P[k]-a.P[k]
		}
		u1, v1, u2, v2 := b.UV[0]-a.UV[0], b.UV[1]-a.UV[1], c.UV[0]-a.UV[0], c.UV[1]-a.UV[1]
		r := u1*v2 - u2*v1
		if math.Abs(r) < 1e-12 {
			continue
		}
		var t, bi geom.V3
		for k := range t {
			t[k], bi[k] = (e1[k]*v2-e2[k]*v1)/r, (e2[k]*u1-e1[k]*u2)/r
		}
		x := geom.V3{a.N[1]*t[2] - a.N[2]*t[1], a.N[2]*t[0] - a.N[0]*t[2], a.N[0]*t[1] - a.N[1]*t[0]}
		w := x[0]*bi[0] + x[1]*bi[1] + x[2]*bi[2]
		n := geom.V3{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
		area := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		if (w < 0) != (a.T[3] < 0) {
			yes += area
		} else {
			no += area
		}
	}
	switch {
	case yes <= 0.02*no:
		return false, true
	case no <= 0.02*yes:
		return true, true
	}
	return false, false
}

// glb writes a mesh as the model file Longshot reads: one part, its places, normals and texture places.
func glb(m *geom.Mesh) []byte {
	le := binary.LittleEndian
	nv, ni := len(m.V), len(m.I)
	bin := make([]byte, 0, 32*nv+4*ni)
	f := func(v float64) { bin = le.AppendUint32(bin, math.Float32bits(float32(v))) }
	lo, hi := geom.V3{math.Inf(1), math.Inf(1), math.Inf(1)}, geom.V3{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range m.V {
		for k, x := range v.P {
			lo[k], hi[k] = min(lo[k], x), max(hi[k], x)
			f(x)
		}
	}
	for _, v := range m.V {
		for _, x := range v.N {
			f(x)
		}
	}
	for _, v := range m.V {
		f(v.UV[0])
		f(v.UV[1])
	}
	for _, i := range m.I {
		bin = le.AppendUint32(bin, i)
	}
	type o = map[string]any
	j, _ := json.Marshal(o{"asset": o{"version": "2.0", "generator": "OOT Studio"}, "scene": 0, "scenes": []o{{"nodes": []int{0}}}, "nodes": []o{{"mesh": 0}},
		"meshes":  []o{{"primitives": []o{{"attributes": o{"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2}, "indices": 3}}}},
		"buffers": []o{{"byteLength": len(bin)}},
		"bufferViews": []o{{"buffer": 0, "byteOffset": 0, "byteLength": 12 * nv}, {"buffer": 0, "byteOffset": 12 * nv, "byteLength": 12 * nv},
			{"buffer": 0, "byteOffset": 24 * nv, "byteLength": 8 * nv}, {"buffer": 0, "byteOffset": 32 * nv, "byteLength": 4 * ni}},
		"accessors": []o{{"bufferView": 0, "componentType": 5126, "count": nv, "type": "VEC3", "min": lo, "max": hi}, {"bufferView": 1, "componentType": 5126, "count": nv, "type": "VEC3"},
			{"bufferView": 2, "componentType": 5126, "count": nv, "type": "VEC2"}, {"bufferView": 3, "componentType": 5125, "count": ni, "type": "SCALAR"}}})
	for len(j)%4 != 0 {
		j = append(j, ' ')
	}
	out := append([]byte("glTF"), 2, 0, 0, 0)
	out = le.AppendUint32(out, uint32(28+len(j)+len(bin)))
	out = le.AppendUint32(out, uint32(len(j)))
	out = append(append(out, "JSON"...), j...)
	out = le.AppendUint32(out, uint32(len(bin)))
	return append(append(out, "BIN\x00"...), bin...)
}
