// Package gltf reads glTF 2.0 models (.glb, .gltf), as Blender and other tools export them, into plain meshes and
// images. It knows nothing of any game.
package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"ootstudio/internal/geom"
)

// Model is a file's default scene, in metres, Y up. Skinned meshes are in their rest pose.
type Model struct {
	Parts      []*Part  // one for each material
	Deps       []string // the other files it reads
	Bones      int
	Animations []string
	Notes      []string // what of it was left out, in plain words
}

// Part is all the triangles of one material.
type Part struct {
	Name string // the material's
	Mesh *geom.Mesh
	Mat  Material
	NoUV bool // some of it has no texture coordinates
}

// Material is a metallic-roughness material: its images as they are in the file, nil where it has none.
type Material struct {
	Base, Normal, MetalRough []byte
	Color                    [4]float64 // linear
	Metallic, Roughness      float64
	Clear                    bool // it asks to be see-through
}

type doc struct {
	Asset              struct{ Version string }
	ExtensionsRequired []string
	Scene              *int
	Scenes             []struct{ Nodes []int }
	Nodes              []struct {
		Name                         string
		Children                     []int
		Matrix                       []float64
		Translation, Rotation, Scale []float64
		Mesh, Skin                   *int
	}
	Meshes []struct {
		Name       string
		Primitives []struct {
			Attributes map[string]int
			Indices    *int
			Material   *int
			Mode       *int
			Targets    []json.RawMessage
		}
	}
	Accessors []struct {
		BufferView    *int
		ByteOffset    int
		ComponentType int
		Normalized    bool
		Count         int
		Type          string
		Sparse        json.RawMessage
	}
	BufferViews []struct{ Buffer, ByteOffset, ByteLength, ByteStride int }
	Buffers     []struct {
		URI        string
		ByteLength int
	}
	Images []struct {
		URI        string
		BufferView *int
	}
	Textures []struct {
		Source     *int
		Extensions map[string]struct{ Source *int }
	}
	Materials []struct {
		Name                 string
		PbrMetallicRoughness struct {
			BaseColorFactor                            []float64
			MetallicFactor, RoughnessFactor            *float64
			BaseColorTexture, MetallicRoughnessTexture *texRef
		}
		NormalTexture *texRef
		AlphaMode     string
	}
	Skins      []struct{ Joints []int }
	Animations []struct{ Name string }
}

type texRef struct {
	Index, TexCoord int
	Extensions      struct {
		KHRTextureTransform *struct {
			Offset, Scale []float64
			Rotation      float64
			TexCoord      *int
		} `json:"KHR_texture_transform"`
	}
}

type reader struct {
	doc
	dir  string
	bufs [][]byte
	m    *Model
	said map[string]bool
}

func (r *reader) note(f string, a ...any) {
	if s := fmt.Sprintf(f, a...); !r.said[s] {
		r.said[s] = true
		r.m.Notes = append(r.m.Notes, s)
	}
}

type mat [16]float64 // by columns

var one = mat{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

func (a mat) times(b mat) (c mat) {
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			for k := 0; k < 4; k++ {
				c[i*4+j] += a[k*4+j] * b[i*4+k]
			}
		}
	}
	return
}
func (a mat) point(p geom.V3) geom.V3 {
	return geom.V3{a[0]*p[0] + a[4]*p[1] + a[8]*p[2] + a[12], a[1]*p[0] + a[5]*p[1] + a[9]*p[2] + a[13], a[2]*p[0] + a[6]*p[1] + a[10]*p[2] + a[14]}
}

// cofactor turns normals by the matrix's upper left's cofactors, right under uneven sizes too.
func (a mat) normal(n geom.V3) geom.V3 {
	x, y, z := geom.V3{a[0], a[1], a[2]}, geom.V3{a[4], a[5], a[6]}, geom.V3{a[8], a[9], a[10]}
	p, q, r := cross(y, z), cross(z, x), cross(x, y)
	k := 1.0
	if a.det() < 0 {
		k = -1
	}
	return unit(geom.V3{k * (p[0]*n[0] + q[0]*n[1] + r[0]*n[2]), k * (p[1]*n[0] + q[1]*n[1] + r[1]*n[2]), k * (p[2]*n[0] + q[2]*n[1] + r[2]*n[2])})
}
func (a mat) det() float64 {
	c := cross(geom.V3{a[0], a[1], a[2]}, geom.V3{a[4], a[5], a[6]})
	return c[0]*a[8] + c[1]*a[9] + c[2]*a[10]
}
func cross(a, b geom.V3) geom.V3 {
	return geom.V3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func unit(a geom.V3) geom.V3 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if !(l > 1e-20) {
		return geom.V3{0, 1, 0}
	}
	return geom.V3{a[0] / l, a[1] / l, a[2] / l}
}

// Load reads a model file.
func Load(file string) (*Model, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	r := &reader{dir: filepath.Dir(file), m: &Model{}, said: map[string]bool{}}
	js, bin := b, []byte(nil)
	if len(b) >= 12 && string(b[:4]) == "glTF" {
		if v := binary.LittleEndian.Uint32(b[4:]); v != 2 {
			return nil, fmt.Errorf("a glTF of version %d; version 2 is read", v)
		}
		js = nil
		for at := 12; at+8 <= len(b); {
			n, kind := int(binary.LittleEndian.Uint32(b[at:])), string(b[at+4:at+8])
			if n < 0 || at+8+n > len(b) {
				return nil, fmt.Errorf("the file is cut short")
			}
			switch c := b[at+8 : at+8+n]; {
			case kind == "JSON" && js == nil:
				js = c
			case kind == "BIN\x00" && bin == nil:
				bin = c
			}
			at += 8 + n
		}
	}
	if err := json.Unmarshal(js, &r.doc); err != nil {
		return nil, fmt.Errorf("no glTF: %v", err)
	}
	for _, x := range r.ExtensionsRequired {
		switch x {
		case "KHR_texture_transform", "KHR_mesh_quantization", "KHR_materials_unlit", "KHR_materials_emissive_strength":
		case "KHR_draco_mesh_compression", "EXT_meshopt_compression":
			return nil, fmt.Errorf("its meshes are compressed (%s): export it again without compression", x)
		default:
			return nil, fmt.Errorf("it needs %s, which is not read here", x)
		}
	}
	for i, x := range r.Buffers {
		d := bin
		if x.URI != "" || i > 0 {
			if d, err = r.uri(x.URI); err != nil {
				return nil, err
			}
		}
		if len(d) < x.ByteLength {
			return nil, fmt.Errorf("the file is cut short")
		}
		r.bufs = append(r.bufs, d)
	}
	for _, s := range r.Skins {
		r.m.Bones += len(s.Joints)
	}
	for i, a := range r.Animations {
		if a.Name == "" {
			a.Name = fmt.Sprintf("animation %d", i+1)
		}
		r.m.Animations = append(r.m.Animations, a.Name)
	}
	var roots []int
	if len(r.Scenes) > 0 {
		k := 0
		if r.Scene != nil {
			k = *r.Scene
		}
		if k < 0 || k >= len(r.Scenes) {
			return nil, fmt.Errorf("it names a scene it does not have")
		}
		roots = r.Scenes[k].Nodes
	} else {
		child := map[int]bool{}
		for _, n := range r.Nodes {
			for _, c := range n.Children {
				child[c] = true
			}
		}
		for i := range r.Nodes {
			if !child[i] {
				roots = append(roots, i)
			}
		}
	}
	by := map[int]*Part{}
	for _, n := range roots {
		if err := r.node(n, one, by, 0); err != nil {
			return nil, err
		}
	}
	if len(r.m.Parts) == 0 {
		return nil, fmt.Errorf("it has no mesh")
	}
	return r.m, nil
}

func (r *reader) uri(u string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(u, "data:"); ok {
		i := strings.Index(rest, ";base64,")
		if i < 0 {
			return nil, fmt.Errorf("data in it that is not base64")
		}
		return base64.StdEncoding.DecodeString(rest[i+8:])
	}
	n, err := url.PathUnescape(u)
	if err != nil || n == "" || strings.Contains(n, "://") {
		return nil, fmt.Errorf("it names a file that is not beside it: %.80q", u)
	}
	f := filepath.Join(r.dir, filepath.FromSlash(n))
	r.m.Deps = append(r.m.Deps, f)
	b, err := os.ReadFile(f)
	if err != nil {
		return nil, fmt.Errorf("a file it needs is missing: %s", n)
	}
	return b, nil
}

func (r *reader) view(i, off, need int) ([]byte, int, error) {
	if i < 0 || i >= len(r.BufferViews) {
		return nil, 0, fmt.Errorf("it names data it does not have")
	}
	v := r.BufferViews[i]
	if v.Buffer < 0 || v.Buffer >= len(r.bufs) || v.ByteOffset < 0 || v.ByteLength < 0 || v.ByteOffset+v.ByteLength > len(r.bufs[v.Buffer]) || off < 0 || off+need > v.ByteLength {
		return nil, 0, fmt.Errorf("it names data past its end")
	}
	return r.bufs[v.Buffer][v.ByteOffset+off : v.ByteOffset+v.ByteLength], v.ByteStride, nil
}

// read gives an accessor's numbers, n for each element.
func (r *reader) read(i int) ([]float64, int, error) {
	if i < 0 || i >= len(r.Accessors) {
		return nil, 0, fmt.Errorf("it names data it does not have")
	}
	a := r.Accessors[i]
	n := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[a.Type]
	size := map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}[a.ComponentType]
	if n == 0 || size == 0 || a.Count < 0 || a.Count > 1<<26 {
		return nil, 0, fmt.Errorf("data of a kind that is not read")
	}
	if len(a.Sparse) > 0 {
		return nil, 0, fmt.Errorf("it uses sparse data: export it again without")
	}
	out := make([]float64, a.Count*n)
	if a.BufferView == nil || a.Count == 0 {
		return out, n, nil
	}
	b, stride, err := r.view(*a.BufferView, a.ByteOffset, 0)
	if err != nil {
		return nil, 0, err
	}
	if stride == 0 {
		stride = n * size
	}
	if (a.Count-1)*stride+n*size > len(b) {
		return nil, 0, fmt.Errorf("it names data past its end")
	}
	for e := 0; e < a.Count; e++ {
		for k := 0; k < n; k++ {
			p := b[e*stride+k*size:]
			var v, most float64
			switch a.ComponentType {
			case 5120:
				v, most = float64(int8(p[0])), 127
			case 5121:
				v, most = float64(p[0]), 255
			case 5122:
				v, most = float64(int16(binary.LittleEndian.Uint16(p))), 32767
			case 5123:
				v, most = float64(binary.LittleEndian.Uint16(p)), 65535
			case 5125:
				v = float64(binary.LittleEndian.Uint32(p))
			case 5126:
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(p)))
			}
			if a.Normalized && most > 0 {
				v = math.Max(v/most, -1)
			}
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, 0, fmt.Errorf("a number in it is none")
			}
			out[e*n+k] = v
		}
	}
	return out, n, nil
}

func (r *reader) image(t *texRef) []byte {
	if t == nil || t.Index < 0 || t.Index >= len(r.Textures) {
		return nil
	}
	x := r.Textures[t.Index]
	src := x.Source
	if src == nil {
		r.note("a texture in a format other than PNG or JPEG was left out")
		return nil
	}
	if *src < 0 || *src >= len(r.Images) {
		return nil
	}
	i := r.Images[*src]
	var b []byte
	var err error
	if i.BufferView != nil {
		b, _, err = r.view(*i.BufferView, 0, 0)
	} else {
		b, err = r.uri(i.URI)
	}
	if err != nil {
		r.note("a texture was left out: %v", err)
		return nil
	}
	if !bytes.HasPrefix(b, []byte("\x89PNG")) && !bytes.HasPrefix(b, []byte{0xff, 0xd8}) {
		r.note("a texture in a format other than PNG or JPEG was left out")
		return nil
	}
	return b
}

func (r *reader) part(by map[int]*Part, id int) *Part {
	if p := by[id]; p != nil {
		return p
	}
	p := &Part{Name: "No material", Mesh: &geom.Mesh{}, Mat: Material{Color: [4]float64{0.6, 0.6, 0.6, 1}, Roughness: 0.8}}
	if id >= 0 {
		m := r.Materials[id]
		q := m.PbrMetallicRoughness
		p.Name = m.Name
		if p.Name == "" {
			p.Name = fmt.Sprintf("Material %d", id+1)
		}
		for _, o := range by { // (a slot is known by its name: two of one name are told apart)
			if o.Name == p.Name {
				p.Name = fmt.Sprintf("%s (%d)", p.Name, id+1)
			}
		}
		p.Mat = Material{Base: r.image(q.BaseColorTexture), Normal: r.image(m.NormalTexture), MetalRough: r.image(q.MetallicRoughnessTexture),
			Color: [4]float64{1, 1, 1, 1}, Metallic: 1, Roughness: 1, Clear: m.AlphaMode == "BLEND" || m.AlphaMode == "MASK"}
		copy(p.Mat.Color[:], q.BaseColorFactor)
		if q.MetallicFactor != nil {
			p.Mat.Metallic = *q.MetallicFactor
		}
		if q.RoughnessFactor != nil {
			p.Mat.Roughness = *q.RoughnessFactor
		}
	}
	by[id] = p
	r.m.Parts = append(r.m.Parts, p)
	return p
}

func (r *reader) node(i int, up mat, by map[int]*Part, deep int) error {
	if i < 0 || i >= len(r.Nodes) || deep > 200 {
		return fmt.Errorf("its nodes are not a tree")
	}
	n := r.Nodes[i]
	m := one
	if len(n.Matrix) == 16 {
		copy(m[:], n.Matrix)
	} else {
		t, q, s := [3]float64{}, [4]float64{0, 0, 0, 1}, [3]float64{1, 1, 1}
		copy(t[:], n.Translation)
		copy(q[:], n.Rotation)
		copy(s[:], n.Scale)
		x, y, z, w := q[0], q[1], q[2], q[3]
		m = mat{(1 - 2*(y*y+z*z)) * s[0], 2 * (x*y + z*w) * s[0], 2 * (x*z - y*w) * s[0], 0,
			2 * (x*y - z*w) * s[1], (1 - 2*(x*x+z*z)) * s[1], 2 * (y*z + x*w) * s[1], 0,
			2 * (x*z + y*w) * s[2], 2 * (y*z - x*w) * s[2], (1 - 2*(x*x+y*y)) * s[2], 0, t[0], t[1], t[2], 1}
	}
	m = up.times(m)
	if n.Mesh != nil {
		if *n.Mesh < 0 || *n.Mesh >= len(r.Meshes) {
			return fmt.Errorf("it names a mesh it does not have")
		}
		at := m
		if n.Skin != nil {
			at = one // (a skinned mesh stands where its bones have it, not its node)
		}
		x := r.Meshes[*n.Mesh]
		for k := range x.Primitives {
			if err := r.prim(*n.Mesh, k, at, by); err != nil {
				return fmt.Errorf("%s: %w", x.Name, err)
			}
		}
	}
	for _, c := range n.Children {
		if err := r.node(c, m, by, deep+1); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) prim(mesh, k int, at mat, by map[int]*Part) error {
	p := r.Meshes[mesh].Primitives[k]
	mode := 4
	if p.Mode != nil {
		mode = *p.Mode
	}
	if mode < 4 {
		r.note("loose points or edges in %s were left out", r.Meshes[mesh].Name)
		return nil
	}
	if len(p.Targets) > 0 {
		r.note("shape keys were left out: the model has its basic shape")
	}
	get := func(name string, want int) ([]float64, error) {
		i, ok := p.Attributes[name]
		if !ok {
			return nil, nil
		}
		v, n, err := r.read(i)
		if err == nil && n != want {
			err = fmt.Errorf("%s of a kind that is not read", name)
		}
		return v, err
	}
	pos, err := get("POSITION", 3)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return nil
	}
	nrm, err := get("NORMAL", 3)
	if err != nil {
		return err
	}
	id := -1
	if p.Material != nil {
		if id = *p.Material; id < 0 || id >= len(r.Materials) {
			return fmt.Errorf("it names a material it does not have")
		}
	}
	part := r.part(by, id)
	var ref *texRef
	if id >= 0 {
		m := r.Materials[id]
		for _, t := range []*texRef{m.PbrMetallicRoughness.BaseColorTexture, m.NormalTexture, m.PbrMetallicRoughness.MetallicRoughnessTexture} {
			if t == nil {
				continue
			}
			if ref == nil {
				ref = t
			} else if t.TexCoord != ref.TexCoord {
				r.note("%s uses more than one UV map: its first texture's is used for all", part.Name)
			}
		}
	}
	set := 0
	uvAt := func(u, v float64) [2]float64 { return [2]float64{u, v} }
	if ref != nil {
		set = ref.TexCoord
		if t := ref.Extensions.KHRTextureTransform; t != nil {
			if t.TexCoord != nil {
				set = *t.TexCoord
			}
			o, s := [2]float64{}, [2]float64{1, 1}
			copy(o[:], t.Offset)
			copy(s[:], t.Scale)
			sin, cos := math.Sincos(t.Rotation)
			uvAt = func(u, v float64) [2]float64 {
				u, v = u*s[0], v*s[1]
				return [2]float64{o[0] + cos*u + sin*v, o[1] - sin*u + cos*v}
			}
		}
	}
	uv, err := get(fmt.Sprintf("TEXCOORD_%d", set), 2)
	if err != nil {
		return err
	}
	count := len(pos) / 3
	part.NoUV = part.NoUV || uv == nil
	if nrm != nil && len(nrm) != len(pos) || uv != nil && len(uv) != count*2 {
		return fmt.Errorf("its corners do not have one normal and one UV each")
	}
	var ix []uint32
	if p.Indices != nil {
		v, _, err := r.read(*p.Indices)
		if err != nil {
			return err
		}
		ix = make([]uint32, len(v))
		for i, x := range v {
			if x < 0 || int(x) >= count {
				return fmt.Errorf("a triangle names a corner it does not have")
			}
			ix[i] = uint32(x)
		}
	} else {
		ix = make([]uint32, count)
		for i := range ix {
			ix[i] = uint32(i)
		}
	}
	var tris [][3]uint32
	switch mode {
	case 4:
		for i := 0; i+2 < len(ix); i += 3 {
			tris = append(tris, [3]uint32{ix[i], ix[i+1], ix[i+2]})
		}
	case 5:
		for i := 0; i+2 < len(ix); i++ {
			t := [3]uint32{ix[i], ix[i+1], ix[i+2]}
			if i%2 == 1 {
				t[0], t[1] = t[1], t[0]
			}
			tris = append(tris, t)
		}
	default:
		for i := 1; i+1 < len(ix); i++ {
			tris = append(tris, [3]uint32{ix[0], ix[i], ix[i+1]})
		}
	}
	flip := at.det() < 0
	g := part.Mesh
	corner := func(i uint32, n geom.V3) geom.Vertex {
		v := geom.Vertex{P: at.point(geom.V3{pos[i*3], pos[i*3+1], pos[i*3+2]}), N: n}
		if uv != nil {
			v.UV = uvAt(uv[i*2], uv[i*2+1])
		}
		return v
	}
	base := uint32(len(g.V))
	if nrm != nil {
		for i := 0; i < count; i++ {
			g.V = append(g.V, corner(uint32(i), at.normal(geom.V3{nrm[i*3], nrm[i*3+1], nrm[i*3+2]})))
		}
	}
	for _, t := range tris {
		if flip {
			t[1], t[2] = t[2], t[1]
		}
		if t[0] == t[1] || t[1] == t[2] || t[0] == t[2] {
			continue
		}
		if nrm == nil { // (no normals: flat faces, as glTF says)
			a, b, c := corner(t[0], geom.V3{}), corner(t[1], geom.V3{}), corner(t[2], geom.V3{})
			u, v := geom.V3{}, geom.V3{}
			for k := range u {
				u[k], v[k] = b.P[k]-a.P[k], c.P[k]-a.P[k]
			}
			n := unit(cross(u, v))
			a.N, b.N, c.N = n, n, n
			q := uint32(len(g.V))
			g.V, g.I = append(g.V, a, b, c), append(g.I, q, q+1, q+2)
			continue
		}
		g.I = append(g.I, base+t[0], base+t[1], base+t[2])
	}
	return nil
}
