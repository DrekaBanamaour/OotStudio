package longshot

import (
	"encoding/json"
	"testing"
)

func TestAllow(t *testing.T) {
	p := map[string]any{}
	if err := allow(p, "oot-studio/a", []byte("id = \"x\"\npermissions = [\"content.add\",\"state.read\"]\n")); err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(p); string(b) != `{"mods":[{"granted":["content.add","state.read"],"id":"oot-studio/a","on":true}]}` {
		t.Errorf("%s", b)
	}
	if err := allow(p, "oot-studio/a", []byte("permissions = [\"memory.write\"]\n")); err == nil {
		t.Error("an unsafe permission was allowed")
	}
}

// TestShaders: Longshot's long shader rebuild is told, and is over when its log says so.
func TestShaders(t *testing.T) {
	p := &playState{}
	p.say("[hos host] vk: start-up: pipelines 21031 of 42374, 50% of all, about 6 min left")
	if p.boot != "preparing your graphics card's shaders, 49%, about 6 min left. Once after a driver update: leave the game's window open" {
		t.Error(p.boot)
	}
	if p.say("[hos host] vk: start-up: the shaders took 300 s"); p.boot != "" {
		t.Error(p.boot)
	}
}
