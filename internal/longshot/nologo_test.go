package longshot

import (
	"os"
	"testing"
)

func TestHideLogo(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("TITLE_LAYOUT"))
	if err != nil {
		t.Skip("TITLE_LAYOUT: the title's layout file")
	}
	old := string(b)
	if n := hideLogo(b); n != 4 {
		t.Fatalf("%d layouts", n)
	}
	n := 0
	for i := range b {
		if b[i] != old[i] {
			n++
		}
	}
	t.Log(n, "bytes changed")
}
