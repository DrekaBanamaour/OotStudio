package film

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
)

// Most bones the engine poses at once.
const MostBones = 64

// Bone is one of a model's: its rest pose in its parent's space.
type Bone struct {
	Name   string
	Parent int // -1: a root
	Q      [4]float64
	T, S   [3]float64
}

// Skeleton reads a game model's bones (BFRES 10: FMDL at the header's +0x28, its FSKL at +0x18, 0x58 bytes a bone).
func Skeleton(b []byte) (l []Bone, err error) {
	defer func() {
		if recover() != nil {
			l, err = nil, fmt.Errorf("the game's model is not as expected")
		}
	}()
	le := binary.LittleEndian
	u64 := func(o uint64) uint64 { return le.Uint64(b[o:]) }
	f32 := func(o uint64) float64 { return float64(math.Float32frombits(le.Uint32(b[o:]))) }
	if string(b[:4]) != "FRES" || b[0x0A] != 10 {
		return nil, fmt.Errorf("not a game model this reads")
	}
	sk := u64(u64(0x28) + 0x18)
	if string(b[sk:sk+4]) != "FSKL" {
		return nil, fmt.Errorf("the model has no bones")
	}
	at, n := u64(sk+0x10), int(le.Uint16(b[sk+0x38:]))
	for i := range n {
		p := at + 0x58*uint64(i)
		s := u64(p)
		x := Bone{Name: string(b[s+2 : s+2+uint64(le.Uint16(b[s:]))]), Parent: int(le.Uint16(b[p+0x22:]))}
		if x.Parent >= n {
			x.Parent = -1
		}
		if x.Parent >= i {
			return nil, fmt.Errorf("the model's bones are in no order")
		}
		for k := range uint64(3) {
			x.S[k], x.T[k] = f32(p+0x30+4*k), f32(p+0x4C+4*k)
		}
		if le.Uint32(b[p+0x2C:])>>12&1 == 1 {
			x.Q = euler(f32(p+0x3C), f32(p+0x40), f32(p+0x44))
		} else {
			x.Q = unit([4]float64{f32(p + 0x3C), f32(p + 0x40), f32(p + 0x44), f32(p + 0x48)})
		}
		l = append(l, x)
	}
	return l, nil
}

func euler(x, y, z float64) [4]float64 {
	sx, cx := math.Sincos(x / 2)
	sy, cy := math.Sincos(y / 2)
	sz, cz := math.Sincos(z / 2)
	return [4]float64{sx*cy*cz - cx*sy*sz, cx*sy*cz + sx*cy*sz, cx*cy*sz - sx*sy*cz, cx*cy*cz + sx*sy*sz}
}
func unit(q [4]float64) [4]float64 {
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if n < 1e-9 {
		return [4]float64{0, 0, 0, 1}
	}
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}
func mul(a, b [4]float64) [4]float64 {
	return [4]float64{a[3]*b[0] + a[0]*b[3] + a[1]*b[2] - a[2]*b[1], a[3]*b[1] - a[0]*b[2] + a[1]*b[3] + a[2]*b[0], a[3]*b[2] + a[0]*b[1] - a[1]*b[0] + a[2]*b[3], a[3]*b[3] - a[0]*b[0] - a[1]*b[1] - a[2]*b[2]}
}
func inv(q [4]float64) [4]float64 { return [4]float64{-q[0], -q[1], -q[2], q[3]} }
func turn(q [4]float64, v [3]float64) [3]float64 {
	r := mul(mul(q, [4]float64{v[0], v[1], v[2], 0}), inv(q))
	return [3]float64{r[0], r[1], r[2]}
}
func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

// rank is which bones come first when more move than the engine poses: the body, then the face, the fingers, and last the
// ones the game itself sways (hair, hat, skirt).
func rank(n string, face bool) int {
	switch {
	case strings.HasPrefix(n, "Ph_"):
		return 3
	case strings.Contains(n, "Finger"):
		return 2
	case face:
		return 1
	}
	return 0
}

// Body is Link's pose in the game's own terms: for each bone and frame a turn and a place in its parent's space. The
// film says how far each bone is from its rest about the body's origin, so it does not matter which way Blender or its
// importer has turned the bones.
func (f *Film) Body(game []Bone) (names []string, pose []float32, notes []string) {
	if !f.Link || len(f.Bones) == 0 {
		return nil, nil, nil
	}
	in, of := map[string]int{}, f.Size()
	for i, n := range f.Bones {
		in[n] = i
	}
	head := 0
	if f.Camera {
		head = CamN
	}
	head += LinkN
	n := len(game)
	restQ, restT, face := make([][4]float64, n), make([][3]float64, n), make([]bool, n)
	for i, b := range game {
		restQ[i], restT[i] = b.Q, b.T
		if p := b.Parent; p >= 0 {
			restQ[i], restT[i], face[i] = mul(restQ[p], b.Q), add(restT[p], turn(restQ[p], b.T)), face[p]
		}
		face[i] = face[i] || b.Name == "Face_Root" || b.Name == "Hair_Root"
	}
	type key struct {
		q [4]float64
		t [3]float64
	}
	local, most := make([][]key, n), make([]float64, n)
	for i := range local {
		local[i] = make([]key, f.Frames)
	}
	gq, gt, dq, dt := make([][4]float64, n), make([][3]float64, n), make([][4]float64, n), make([][3]float64, n)
	for fr := range f.Frames {
		for i, b := range game {
			if k, ok := in[b.Name]; ok {
				v := f.Data[fr*of+head+k*BoneN:]
				dq[i], dt[i] = unit([4]float64{float64(v[0]), float64(v[1]), float64(v[2]), float64(v[3])}), [3]float64{float64(v[4]), float64(v[5]), float64(v[6])}
			} else if b.Parent >= 0 {
				dq[i], dt[i] = dq[b.Parent], dt[b.Parent]
			} else {
				dq[i], dt[i] = [4]float64{0, 0, 0, 1}, [3]float64{}
			}
			gq[i], gt[i] = mul(dq[i], restQ[i]), add(turn(dq[i], restT[i]), dt[i])
			k := key{gq[i], gt[i]}
			if p := b.Parent; p >= 0 {
				k = key{mul(inv(gq[p]), gq[i]), turn(inv(gq[p]), sub(gt[i], gt[p]))}
			}
			local[i][fr] = k
			d := k.q[0]*b.Q[0] + k.q[1]*b.Q[1] + k.q[2]*b.Q[2] + k.q[3]*b.Q[3]
			e := sub(k.t, b.T)
			most[i] = math.Max(most[i], 2*math.Acos(math.Min(1, math.Abs(d)))+4*math.Sqrt(e[0]*e[0]+e[1]*e[1]+e[2]*e[2]))
		}
	}
	var pick []int
	for i, b := range game {
		r := rank(b.Name, face[i])
		if r == 0 && i > 0 || most[i] > 0.004 { // (the body is the film's whole, also where it keeps still)
			pick = append(pick, i)
		}
	}
	sort.SliceStable(pick, func(a, b int) bool {
		x, y := rank(game[pick[a]].Name, face[pick[a]]), rank(game[pick[b]].Name, face[pick[b]])
		return x < y || x == y && most[pick[a]] > most[pick[b]]
	})
	if len(pick) > MostBones {
		moving := 0
		for _, i := range pick[MostBones:] {
			if most[i] > 0.02 {
				moving++
			}
		}
		if moving > 0 {
			notes = append(notes, fmt.Sprintf("Link: the engine poses %d bones at once. %d more that move in the film (%s first) are left to the game", MostBones, moving, game[pick[MostBones]].Name))
		}
		pick = pick[:MostBones]
	}
	slices.Sort(pick)
	for _, i := range pick {
		names = append(names, game[i].Name)
	}
	for fr := range f.Frames {
		for _, i := range pick {
			k := local[i][fr]
			if fr > 0 { // (the nearer way round, so that what is between two frames is)
				if o := local[i][fr-1].q; k.q[0]*o[0]+k.q[1]*o[1]+k.q[2]*o[2]+k.q[3]*o[3] < 0 {
					k.q = [4]float64{-k.q[0], -k.q[1], -k.q[2], -k.q[3]}
					local[i][fr].q = k.q
				}
			}
			for _, x := range k.q {
				pose = append(pose, float32(x))
			}
			for _, x := range k.t {
				pose = append(pose, float32(x))
			}
		}
	}
	return names, pose, notes
}

// Reach is how far the film's things and its camera get from where Link stands.
func (f *Film) Reach() float64 {
	far, of := 0.0, f.Size()
	see := func(v []float32) {
		far = math.Max(far, math.Sqrt(float64(v[0]*v[0]+v[1]*v[1]+v[2]*v[2])))
	}
	for fr := range f.Frames {
		v := f.Data[fr*of : (fr+1)*of]
		if f.Camera {
			see(v)
		}
		for i := range f.Things {
			see(v[of-ThingN*(len(f.Things)-i):])
		}
	}
	return far
}

// Ball is a .glb of a ball seen from inside, in one colour that no light changes.
func Ball(color [3]float64) []byte {
	const rings, sides = 24, 48
	var pos, nor []float32
	var idx []uint32
	for r := 0; r <= rings; r++ {
		for s := 0; s <= sides; s++ {
			sa, ca := math.Sincos(math.Pi * float64(r) / rings)
			sb, cb := math.Sincos(2 * math.Pi * float64(s) / sides)
			x, y, z := float32(sa*cb), float32(ca), float32(sa*sb)
			pos, nor = append(pos, x, y, z), append(nor, -x, -y, -z)
			if r < rings && s < sides {
				a := uint32(r*(sides+1) + s)
				b := a + sides + 1
				idx = append(idx, a, b, a+1, a+1, b, b+1)
			}
		}
	}
	bin := append(Bytes(pos), Bytes(nor)...)
	for _, i := range idx {
		bin = binary.LittleEndian.AppendUint32(bin, i)
	}
	n := len(pos) / 3
	js := fmt.Sprintf(`{"asset":{"version":"2.0","generator":"OOT Studio"},"scene":0,"scenes":[{"nodes":[0]}],"nodes":[{"mesh":0}],"meshes":[{"primitives":[{"attributes":{"POSITION":0,"NORMAL":1},"indices":2,"material":0}]}],"materials":[{"doubleSided":true,"emissiveFactor":[%g,%g,%g],"pbrMetallicRoughness":{"baseColorFactor":[0,0,0,1],"metallicFactor":0,"roughnessFactor":1}}],"accessors":[{"bufferView":0,"componentType":5126,"count":%d,"type":"VEC3","min":[-1,-1,-1],"max":[1,1,1]},{"bufferView":1,"componentType":5126,"count":%d,"type":"VEC3"},{"bufferView":2,"componentType":5125,"count":%d,"type":"SCALAR"}],"bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":%d},{"buffer":0,"byteOffset":%d,"byteLength":%d},{"buffer":0,"byteOffset":%d,"byteLength":%d}],"buffers":[{"byteLength":%d}]}`,
		color[0], color[1], color[2], n, n, len(idx), 12*n, 12*n, 12*n, 24*n, 4*len(idx), len(bin))
	for len(js)%4 != 0 {
		js += " "
	}
	o := []byte("glTF")
	for _, v := range []uint32{2, uint32(28 + len(js) + len(bin)), uint32(len(js)), 0x4E4F534A} {
		o = binary.LittleEndian.AppendUint32(o, v)
	}
	o = append(o, js...)
	o = binary.LittleEndian.AppendUint32(o, uint32(len(bin)))
	o = binary.LittleEndian.AppendUint32(o, 0x004E4942)
	return append(o, bin...)
}
