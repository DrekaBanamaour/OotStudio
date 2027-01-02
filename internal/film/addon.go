package film

import (
	_ "embed"
	"strings"
)

// Addon is the Blender add-on that writes films.
//
//go:embed oot_film.py
var Addon []byte

// Guide is what the add-on says of how a scene is set out: its opening text.
func Guide() string {
	s := strings.SplitN(string(Addon), `"""`, 3)
	if len(s) < 3 {
		return ""
	}
	return strings.TrimSpace(s[1])
}
