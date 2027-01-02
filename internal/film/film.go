// Package film reads what the Blender add-on bakes: a scene's camera, its moving things and Link's body, frame by frame,
// for a cutscene the game plays.
//
// An .ootfilm is a zip of film.json (Head), data.bin (little-endian floats, Head's tracks one after the other), and the
// things' models. Metres, Y up, as the game has it; the origin is where Link stands, and he faces +z.
package film

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"strings"
)

// The numbers a frame has: the camera's eye, the point it looks at, its field of view and its roll; where Link stands and
// his yaw; for each bone a turn (x, y, z, w) and a move, from its rest to its pose, about the body's origin; for each
// thing its place, its turn, its size and its colour with alpha.
const (
	CamN   = 8
	LinkN  = 4
	BoneN  = 7
	ThingN = 12
)

// Head is film.json.
type Head struct {
	Format string   `json:"format"`
	Name   string   `json:"name"`
	Fps    float64  `json:"fps"`
	Frames int      `json:"frames"`
	Camera bool     `json:"camera"`
	Link   bool     `json:"link"`
	Bones  []string `json:"bones"`
	Parts  []Part   `json:"parts"`  // the models, each once
	Things []Thing  `json:"things"` // what is drawn of them
	Void   string   `json:"void"`   // "#rrggbb": the world is out of sight behind this
	Sound  string   `json:"sound"`
	OfGame bool     `json:"ofGame"`
	Cues   []Cue    `json:"cues"`
	Notes  []string `json:"notes"`
}

// Part is a model in the file.
type Part struct {
	File string `json:"file"`
}

// Thing is one of a part's drawings.
type Thing struct {
	Name string `json:"name"`
	Part int    `json:"part"`
}

// Cue is something at a time: shake, fade.
type Cue struct {
	T        float64 `json:"t"`
	Kind     string  `json:"kind"`
	For      float64 `json:"for,omitempty"`
	Strength float64 `json:"strength,omitempty"`
	Color    string  `json:"color,omitempty"`
	In       bool    `json:"in,omitempty"`
}

// Film is an .ootfilm read and checked.
type Film struct {
	Head
	Data  []float32
	Files map[string][]byte
}

// What one may have: the engine draws no more of a mod's triangles at once, and a film has to fit in its memory.
const (
	MostFrames    = 60 * 300
	MostThings    = 2000
	MostParts     = 256
	MostTriangles = 200000
	MostBytes     = 256 << 20
	MostHeld      = 64 << 20 // the models, their pictures unpacked
)

var (
	nameRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// Size is how many numbers a frame has.
func (h *Head) Size() int {
	n := ThingN * len(h.Things)
	if h.Camera {
		n += CamN
	}
	if h.Link {
		n += LinkN + BoneN*len(h.Bones)
	}
	return n
}

// Length is how long it runs, seconds.
func (h *Head) Length() float64 { return float64(h.Frames-1) / h.Fps }

// Read opens one and checks that the engine can play it; what is wrong is said in plain words.
func Read(b []byte) (*Film, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, fmt.Errorf("not a film of the Blender add-on's")
	}
	f, total := &Film{Files: map[string][]byte{}}, 0
	for _, e := range z.File {
		if !nameRe.MatchString(e.Name) || path.Clean(e.Name) != e.Name {
			return nil, fmt.Errorf("a file in it has no usable name: %.60q", e.Name)
		}
		r, err := e.Open()
		if err != nil {
			return nil, err
		}
		d, err := io.ReadAll(io.LimitReader(r, int64(MostBytes-total)+1))
		r.Close()
		if err != nil {
			return nil, fmt.Errorf("it is damaged: %v", err)
		}
		if total += len(d); total > MostBytes {
			return nil, fmt.Errorf("it holds more than %d MB", MostBytes>>20)
		}
		f.Files[e.Name] = d
	}
	if err := json.Unmarshal(f.Files["film.json"], &f.Head); err != nil || f.Format != "oot-film/1" {
		return nil, fmt.Errorf("it is not a film this studio reads: update the studio and the Blender add-on")
	}
	if f.Frames < 2 || f.Frames > MostFrames || f.Fps < 1 || f.Fps > 120 || math.IsNaN(f.Fps) {
		return nil, fmt.Errorf("a film has 2 to %d frames, 1 to 120 a second", MostFrames)
	}
	if len(f.Things) > MostThings || len(f.Parts) > MostParts || len(f.Bones) > 1024 {
		return nil, fmt.Errorf("at most %d things of %d models", MostThings, MostParts)
	}
	if f.Void != "" && !colorRe.MatchString(f.Void) {
		return nil, fmt.Errorf("the void's colour is #rrggbb")
	}
	d := f.Files["data.bin"]
	if len(d) != 4*f.Size()*f.Frames {
		return nil, fmt.Errorf("its tracks are not as long as they should be")
	}
	f.Data = make([]float32, len(d)/4)
	for i := range f.Data {
		v := math.Float32frombits(binary.LittleEndian.Uint32(d[4*i:]))
		if x := float64(v); math.IsNaN(x) || math.Abs(x) > 1e5 {
			return nil, fmt.Errorf("a number in its tracks is none")
		}
		f.Data[i] = v
	}
	tris, held := make([]int, len(f.Parts)), 0
	for i, p := range f.Parts {
		var n int
		if tris[i], n, err = weigh(f.Files[p.File]); err != nil {
			return nil, fmt.Errorf("the model %s: %w", p.File, err)
		}
		held += n
	}
	if held > MostHeld {
		return nil, fmt.Errorf("its models and their pictures take %d MB in the game's memory, and the engine holds %d: use smaller pictures, or fewer models", held>>20, MostHeld>>20)
	}
	all := 0
	for _, t := range f.Things {
		if t.Part < 0 || t.Part >= len(f.Parts) {
			return nil, fmt.Errorf("the thing %s is made of no model", t.Name)
		}
		all += tris[t.Part]
	}
	if all > MostTriangles {
		return nil, fmt.Errorf("its things have %d triangles together, and the engine draws %d: simplify some of them (Decimate), or use fewer", all, MostTriangles)
	}
	for _, c := range f.Cues {
		if (c.Kind != "shake" && c.Kind != "fade") || c.T < 0 || c.T > f.Length() {
			return nil, fmt.Errorf("a marker at %.2f seconds says nothing known", c.T)
		}
	}
	if f.Sound != "" && !bytes.HasPrefix(f.Files[f.Sound], []byte("OggS")) && !bytes.HasPrefix(f.Files[f.Sound], []byte("RIFF")) {
		return nil, fmt.Errorf("its sound is no .ogg or .wav")
	}
	return f, nil
}

// weigh counts a .glb's triangles and the bytes it takes once read, and sees that the engine reads its pictures.
func weigh(b []byte) (int, int, error) {
	if len(b) < 20 || string(b[:4]) != "glTF" {
		return 0, 0, fmt.Errorf("it is missing")
	}
	n := binary.LittleEndian.Uint32(b[12:])
	if uint64(n)+20 > uint64(len(b)) {
		return 0, 0, fmt.Errorf("it is cut")
	}
	var d struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int
				Indices    *int
			}
		}
		Accessors []struct{ Count int }
		Images    []struct {
			MimeType   string
			BufferView int
		}
		BufferViews []struct{ ByteOffset, ByteLength int }
	}
	if err := json.Unmarshal(b[20:20+n], &d); err != nil {
		return 0, 0, err
	}
	bin := b[min(len(b), 28+int(n)):]
	held := len(bin)
	for _, i := range d.Images {
		if !strings.EqualFold(i.MimeType, "image/png") {
			return 0, 0, fmt.Errorf("a picture of it is not a PNG")
		}
		if i.BufferView < 0 || i.BufferView >= len(d.BufferViews) || d.BufferViews[i.BufferView].ByteOffset < 0 || d.BufferViews[i.BufferView].ByteOffset+24 > len(bin) {
			return 0, 0, fmt.Errorf("a picture of it is missing")
		}
		v := d.BufferViews[i.BufferView]
		p := bin[v.ByteOffset:]
		x, y := int(binary.BigEndian.Uint32(p[16:])), int(binary.BigEndian.Uint32(p[20:]))
		if x < 1 || y < 1 || x > 2048 || y > 2048 {
			return 0, 0, fmt.Errorf("a picture of it is over 2048 pixels a side")
		}
		held += 4*x*y - v.ByteLength
	}
	t := 0
	for _, m := range d.Meshes {
		for _, p := range m.Primitives {
			a, ok := p.Attributes["POSITION"]
			if p.Indices != nil {
				a, ok = *p.Indices, true
			}
			if ok && a >= 0 && a < len(d.Accessors) {
				t += d.Accessors[a].Count / 3
			}
		}
	}
	return t, held, nil
}

// Bytes writes numbers as the engine's side reads them.
func Bytes(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}
