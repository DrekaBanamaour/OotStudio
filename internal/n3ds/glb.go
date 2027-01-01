package n3ds

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/png"
	"math"

	"ootstudio/internal/geom"
)

// GLB writes a model with its textures as they are, for looking at and for Blender. Faces keep their own repeats.
func (m *Model) GLB(scale float64) ([]byte, error) { return GLB(m.Name, []*Model{m}, scale) }

// GLB writes several models, a place's rooms, as one.
func GLB(name string, ms []*Model, scale float64) ([]byte, error) {
	type o = map[string]any
	var bin []byte
	views, accs, images, textures, samplers, mats, meshes, nodes := []o{}, []o{}, []o{}, []o{}, []o{}, []o{}, []o{}, []o{}
	view := func(b []byte, target int) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		v := o{"buffer": 0, "byteOffset": len(bin), "byteLength": len(b)}
		if target > 0 {
			v["target"] = target
		}
		bin = append(bin, b...)
		views = append(views, v)
		return len(views) - 1
	}
	imgs := map[string]int{}
	wrap := func(mirror, clamp bool) int {
		if clamp {
			return 33071
		}
		if mirror {
			return 33648
		}
		return 10497
	}
	for _, m := range ms {
		prims := []o{}
		for _, p := range m.Parts {
			n := len(p.Mesh.V)
			if n == 0 || len(p.Mesh.I) == 0 {
				continue
			}
			pbr := o{"metallicFactor": 0, "roughnessFactor": 0.9}
			mat := o{"name": "plain", "pbrMetallicRoughness": pbr, "doubleSided": p.Both}
			if p.Cut {
				mat["alphaMode"], mat["alphaCutoff"] = "MASK", 0.43
			} else if p.Glass {
				mat["alphaMode"] = "BLEND"
			}
			if p.Tex >= 0 {
				t := m.Tex[p.Tex]
				k := t.Key()
				if _, ok := imgs[k]; !ok {
					im, err := t.Image()
					if err != nil {
						return nil, err
					}
					var b bytes.Buffer
					if err := png.Encode(&b, im); err != nil {
						return nil, err
					}
					imgs[k] = len(images)
					images = append(images, o{"name": t.Name, "mimeType": "image/png", "bufferView": view(b.Bytes(), 0)})
				}
				samplers = append(samplers, o{"wrapS": wrap(p.MirrorU, p.ClampU), "wrapT": wrap(p.MirrorV, p.ClampV), "magFilter": 9729, "minFilter": 9987})
				textures = append(textures, o{"source": imgs[k], "sampler": len(samplers) - 1})
				mat["name"], pbr["baseColorTexture"] = t.Name, o{"index": len(textures) - 1}
			}
			mats = append(mats, mat)
			var pos, nor, uv, idx []byte
			f := func(b []byte, v float64) []byte {
				return binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
			}
			lo, hi := geom.V3{1e30, 1e30, 1e30}, geom.V3{-1e30, -1e30, -1e30}
			for _, v := range p.Mesh.V {
				for k := 0; k < 3; k++ {
					q := float64(float32(v.P[k] * scale))
					lo[k], hi[k] = min(lo[k], q), max(hi[k], q)
					pos, nor = f(pos, q), f(nor, v.N[k])
				}
				uv = f(f(uv, v.UV[0]), v.UV[1])
			}
			for _, i := range p.Mesh.I {
				idx = binary.LittleEndian.AppendUint32(idx, i)
			}
			a := len(accs)
			accs = append(accs, o{"bufferView": view(pos, 34962), "componentType": 5126, "count": n, "type": "VEC3", "min": lo, "max": hi},
				o{"bufferView": view(nor, 34962), "componentType": 5126, "count": n, "type": "VEC3"},
				o{"bufferView": view(uv, 34962), "componentType": 5126, "count": n, "type": "VEC2"},
				o{"bufferView": view(idx, 34963), "componentType": 5125, "count": len(p.Mesh.I), "type": "SCALAR"})
			prims = append(prims, o{"attributes": o{"POSITION": a, "NORMAL": a + 1, "TEXCOORD_0": a + 2}, "indices": a + 3, "material": len(mats) - 1})
		}
		if len(prims) > 0 {
			nodes = append(nodes, o{"mesh": len(meshes), "name": m.Name})
			meshes = append(meshes, o{"name": m.Name, "primitives": prims})
		}
	}
	ids := make([]int, len(nodes))
	for i := range ids {
		ids[i] = i
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	g := o{"asset": o{"version": "2.0", "generator": "OOT Studio"}, "scene": 0, "scenes": []o{{"name": name, "nodes": ids}}}
	for k, v := range map[string][]o{"nodes": nodes, "meshes": meshes, "materials": mats, "accessors": accs, "bufferViews": views, "images": images, "textures": textures, "samplers": samplers} {
		if len(v) > 0 {
			g[k] = v
		}
	}
	if len(bin) > 0 {
		g["buffers"] = []o{{"byteLength": len(bin)}}
	}
	j, err := json.Marshal(g)
	if err != nil {
		return nil, err
	}
	for len(j)%4 != 0 {
		j = append(j, ' ')
	}
	var b bytes.Buffer
	w := func(v ...uint32) {
		for _, x := range v {
			_ = binary.Write(&b, le, x)
		}
	}
	w(0x46546c67, 2, uint32(12+8+len(j)+8+len(bin)), uint32(len(j)), 0x4e4f534a)
	b.Write(j)
	w(uint32(len(bin)), 0x004e4942)
	b.Write(bin)
	return b.Bytes(), nil
}
