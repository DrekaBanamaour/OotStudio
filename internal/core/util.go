package core

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strconv"

	"ootstudio/internal/geom"
)

func itoa(n int) string { return strconv.Itoa(n) }
func plural(n int, s string) string {
	if n == 1 {
		return "1 " + s
	}
	return itoa(n) + " " + s + "s"
}
func clone[T any](v *T) *T {
	b, _ := json.Marshal(v)
	o := new(T)
	_ = json.Unmarshal(b, o)
	return o
}
func readMesh(dir, rel string) (*geom.Mesh, error) {
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return nil, Errf("missing_file", "%v", err)
	}
	m, err := geom.Decode(b)
	if err != nil {
		return nil, Errf("damaged", "%s: %v", rel, err)
	}
	return m, nil
}

// UnmarshalJSON takes exactly three numbers.
func (v *Vec3) UnmarshalJSON(b []byte) error {
	var a []float64
	if err := json.Unmarshal(b, &a); err != nil || len(a) != 3 {
		return Errf("bad_argument", "a point, size or rotation is [x, y, z], not %.60s", b)
	}
	copy(v[:], a)
	return nil
}

func atoi(s string) (int, error) { return strconv.Atoi(s) }

func pngSize(b []byte) (int, int, error) {
	c, err := png.DecodeConfig(bytes.NewReader(b))
	return c.Width, c.Height, err
}

func jsonOf(v any) []byte { b, _ := json.Marshal(v); return b }
