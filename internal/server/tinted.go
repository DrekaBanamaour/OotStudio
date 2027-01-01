package server

import (
	"encoding/binary"
	"encoding/json"
	"os"
)

// tinted is one of the catalog's models with its materials' colours put in; nil: it has none, or is not read.
func tinted(model, tints string) []byte {
	t, err := os.ReadFile(tints)
	if err != nil {
		return nil
	}
	var c map[string][3]float32
	if json.Unmarshal(t, &c) != nil || len(c) == 0 {
		return nil
	}
	b, err := os.ReadFile(model)
	if err != nil || len(b) < 20 || string(b[:4]) != "glTF" {
		return nil
	}
	le := binary.LittleEndian
	n := int(le.Uint32(b[12:]))
	if n < 0 || 20+n > len(b) {
		return nil
	}
	var g map[string]any
	if json.Unmarshal(b[20:20+n], &g) != nil {
		return nil
	}
	l, _ := g["materials"].([]any)
	for _, x := range l {
		m, _ := x.(map[string]any)
		name, _ := m["name"].(string)
		if v, ok := c[name]; ok {
			p, _ := m["pbrMetallicRoughness"].(map[string]any)
			if p == nil {
				p = map[string]any{}
				m["pbrMetallicRoughness"] = p
			}
			p["baseColorFactor"] = []float32{v[0], v[1], v[2], 1}
		}
	}
	j, err := json.Marshal(g)
	if err != nil {
		return nil
	}
	for len(j)%4 != 0 {
		j = append(j, ' ')
	}
	o := append([]byte{}, b[:12]...)
	o = le.AppendUint32(o, uint32(len(j)))
	o = append(append(append(o, "JSON"...), j...), b[20+n:]...)
	le.PutUint32(o[8:], uint32(len(o)))
	return o
}
