package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.1.0", "1.0.0", true}, {"v1.10.0", "1.9.2", true}, {"1.0.0", "1.0.0", false}, {"0.9.18", "1.0.0", false}, {"", "1.0.0", false}} {
		if Newer(c.a, c.b) != c.want {
			t.Error(c)
		}
	}
}

func TestSwap(t *testing.T) {
	for _, running := range []string{"OOT Studio.exe", "OOT Studio 1.0.0.exe"} {
		d := t.TempDir()
		exe, root := filepath.Join(d, running), filepath.Join(d, "data")
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		must(os.MkdirAll(root, 0o755))
		must(os.WriteFile(exe, []byte("old"), 0o644))
		must(os.WriteFile(filepath.Join(d, "fresh"), []byte("new"), 0o644))
		started := ""
		u := New(exe, root, "1.0.0", func(p string) error { started = p; return nil })
		must(u.Swap(filepath.Join(d, "fresh")))
		to := filepath.Join(d, "OOT Studio.exe")
		if b, _ := os.ReadFile(to); string(b) != "new" || started != to {
			t.Error(running, string(b), started)
		}
		if b, _ := os.ReadFile(filepath.Join(root, "previous", "OOT Studio 1.0.0.exe")); string(b) != "old" {
			t.Error(running, "the one before is not kept")
		}
		u.Tidy()
		if l, _ := filepath.Glob(filepath.Join(root, "previous", "*")); len(l) != 1 {
			t.Error(running, l)
		}
	}
}
