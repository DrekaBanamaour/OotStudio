package phive

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWriteTable(t *testing.T) {
	v := map[string]any{"Actors": []any{map[string]any{"Gyaml": "StartPos", "Hash": uint64(16453771437033702653), "SRTHash": uint32(3000000000), "Translate": []any{1.5, -0.25, 3.0}, "Bakeable": true}, map[string]any{}, []any{}},
		"Count": -3, "Name": "コキリ", "Nothing": nil, "Z": []any{true, "StartPos", 1, 2, 3}}
	b, err := WriteTable(v)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Table(b)
	if err != nil {
		t.Fatal(err)
	}
	a := r.(map[string]any)["Actors"].([]any)[0].(map[string]any)
	if a["Gyaml"] != "StartPos" || a["Hash"] != uint64(16453771437033702653) || !reflect.DeepEqual(r.(map[string]any)["Name"], "コキリ") {
		t.Fatalf("%v", r)
	}
	if _, err := WriteTable("x"); err == nil {
		t.Error("a string alone was written")
	}
	if _, err := WriteTable([]any{int64(1)}); err == nil {
		t.Error("a number of no known kind was written")
	}
	if tool := os.Getenv("BYML_ORACLE"); tool != "" { // (Longshot's own reader and writer of the same)
		f := filepath.Join(t.TempDir(), "t")
		_ = os.WriteFile(f, b, 0o644)
		out, err := exec.Command(tool, f).CombinedOutput()
		if err != nil || !strings.Contains(string(out), "UInt64(16453771437033702653)") || !strings.Contains(string(out), "Float(-0.25)") {
			t.Fatalf("%s", out)
		}
	}
}
