package longshot

import (
	"os"
	"testing"
)

// The player's own index, when one is named: OOT_INDEX=path go test -run RealIndex -v
func TestRealIndex(t *testing.T) {
	p := os.Getenv("OOT_INDEX")
	if p == "" {
		t.Skip("OOT_INDEX is not set")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	x, err := parseIndex(b)
	if err != nil {
		t.Fatal(err)
	}
	var n uint64
	for _, f := range x.Files {
		n += f.Size
		if f.Name == "Banc/KokiriForest/KokiriForest_Child_Static.bcett.byml.zs" || f.Name == "Pack/Actor/Land_Kokiri_Basket_A_01.pack.zs" {
			t.Logf("%+v", f)
		}
	}
	t.Logf("%s (%d bytes): %d files, %d bytes", x.Source, x.SourceSize, len(x.Files), n)
	if _, err := parseIndex(b[:len(b)-1]); err == nil {
		t.Error("a cut index was read")
	}
}
