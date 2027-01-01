package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAddServer(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "claude_desktop_config.json")
	_ = os.WriteFile(f, []byte("\xef\xbb\xbf{\"mcpServers\":{\"blender\":{\"command\":\"uvx\",\"n\":12345678901234567890}},\"preferences\":{\"x\":true}}"), 0o644)
	if ch, err := addServer(f, `C:\a b\OOT Studio.exe`); !ch || err != nil {
		t.Fatal(ch, err)
	}
	if ch, err := addServer(f, `C:\a b\OOT Studio.exe`); ch || err != nil {
		t.Fatal("again", ch, err)
	}
	b, _ := os.ReadFile(f)
	var v struct {
		McpServers map[string]struct {
			Command string
			Args    []string
			N       json.Number
		}
		Preferences map[string]bool
	}
	if err := json.Unmarshal(b, &v); err != nil || v.McpServers["blender"].N != "12345678901234567890" || v.McpServers["oot-studio"].Command != `C:\a b\OOT Studio.exe` || !v.Preferences["x"] {
		t.Fatalf("%v %s", err, b)
	}
	if l, _ := filepath.Glob(f + ".before*"); len(l) != 1 {
		t.Error("the old file is not kept")
	}
	_ = os.WriteFile(f, []byte("{ broken"), 0o644)
	if _, err := addServer(f, "x"); err == nil {
		t.Error("a file that does not read was written over")
	}
}
