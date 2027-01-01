package longshot

import (
	"os"
	"strings"
	"testing"
)

func TestNameHash(t *testing.T) {
	if NameHash("Action1") != 4013411249 || NameHash("Action2") != 3610578669 {
		t.Fatal(NameHash("Action1"), NameHash("Action2"))
	}
}

// testdata/made.bfevfl is Longshot's own made-up flow (its content crate's testkit): nothing of the game.
func TestFlowText(t *testing.T) {
	b, err := os.ReadFile("testdata/made.bfevfl")
	if err != nil {
		t.Fatal(err)
	}
	l, err := FlowText(b)
	s := strings.Join(l, "\n")
	if err != nil {
		t.Fatal(err, "\n", s)
	}
	for _, w := range []string{`ask GameDataActor.EventQueryIsGameDataBool {GameDataName="Test.Flag", Index=-1} 0->6 1->7`,
		`Frames=30, IsWaitEnd=false, Rate=1, Note="old"`, `subflow Other<Give>`, `Who=<argument Giver>`, "fork 2 3 join 4", "entry Talk -> 0"} {
		if !strings.Contains(s, w) {
			t.Errorf("no %q in\n%s", w, s)
		}
	}
	if _, err := FlowText(b[:200]); err == nil {
		t.Error("a cut flow read")
	}
}
