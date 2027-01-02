package longshot

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"ootstudio/internal/core"
)

// needs is the permission of each call the scripts make, from Longshot's own type file (its @permission lines).
var needs = map[string]string{
	"game.playEvent": "state.write", "game.songPlayed": "state.read", "game.state": "state.read", "game.after": "state.read", "game.update": "state.read",
	"player.refillMagic": "state.write", "player.setSpeedRate": "state.write", "player.clearSpeedRate": "state.write", "items.remove": "items.grant", "player.actor": "actors.read", "player.set": "state.write", "player.setAge": "state.write", "player.setPosition": "state.write", "player.state": "state.read",
	"world.ray": "state.read", "world.travel": "state.write", "camera.state": "state.read",
	"actors.animation": "actors.read", "actors.list": "actors.read", "actors.remove": "actors.spawn", "actors.setRotation": "actors.write", "actors.setVelocity": "actors.write", "actors.spawn": "actors.spawn",
	"items.grant": "items.grant", "items.held": "items.read", "pad.state": "input.read", "press": "input.write", "items.equipmentChanged": "items.read", "content.model": "content.add", "content.changeActor": "content.add", "content.text": "content.add", "rules.damageDealt": "state.write", "rules.damageTaken": "state.write", "gfx.world": "gfx.world",
	"content.actor": "content.add", "content.alias": "content.add", "content.place": "content.add", "content.prop": "content.add", "content.item": "content.add",
	"content.sound": "content.add", "content.messages": "content.add", "content.patch": "content.patch", "pad.intercept": "input.write", "actors.setAnimationRules": "actors.animate", "actors.clearAnimationRules": "", "actors.letGo": "", "actors.play": "actors.animate", "actors.direct": "actors.animate", "actors.info": "actors.read", "actors.despawn": "actors.remove", "game.skipPrompt": "camera.write", "camera.override": "camera.write", "actors.died": "actors.read", "items.granted": "items.read", "actors.setPosition": "actors.write",
	"gfx.model": "gfx.world", "files.bytes": "", "actors.setPose": "actors.pose", "actors.clearPose": "", "player.resetAirPeak": "state.write",
	"files.json": "", "files.textSync": "", "game.frame": "", "game.flags": "state.read", "log.info": "", "log.warn": "",
}

// TestPermissions: the mod's paper asks for what its scripts use. Longshot refuses a mod that leaves one out.
func TestPermissions(t *testing.T) {
	call := regexp.MustCompile(`(?:^|[^.\w])(game|player|world|camera|actors|items|pad|gfx|rules|content|files|log)\.(\w+)|\bpress\(`)
	p, sc, maps := sample()
	for _, songs := range []bool{false, true} {
		p.Songs = nil
		if songs {
			p.Songs = []*core.Song{{ID: "s", Name: "S", Notes: []string{"a", "up", "a"}, Effect: core.SongEffect{Kind: "heal"}}}
		}
		for _, release := range []bool{false, true} {
			files, rep := compile(p, sc, t.TempDir(), maps, "attic", release, nothing)
			if !rep.OK {
				t.Fatal(rep.Problems)
			}
			var has []string
			_, l, _ := strings.Cut(string(files["mod.toml"]), "permissions = ")
			l, _, _ = strings.Cut(l, "\n")
			if err := json.Unmarshal([]byte(l), &has); err != nil {
				t.Fatal(err)
			}
			for f, b := range files {
				if !strings.HasSuffix(f, ".ts") {
					continue
				}
				code := regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"[^"\n]*"`).ReplaceAllString(string(b), "")
				for _, m := range call.FindAllString(code, -1) {
					n, ok := needs[strings.TrimSuffix(strings.TrimLeft(m, " \n\t(!,;:{[=?&|>"), "(")]
					if !ok {
						t.Errorf("%s uses %s: its permission is not in the list here", f, m)
					} else if n != "" && !strings.Contains(" "+strings.Join(has, " ")+" ", " "+n+" ") {
						t.Errorf("songs %v, release %v: %s uses %s, which needs %s", songs, release, f, m, n)
					}
				}
			}
			if err := allow(map[string]any{}, p.ID, files["mod.toml"]); err != nil {
				t.Errorf("songs %v, release %v: a playtest of it is refused: %v", songs, release, err)
			}
			seen := map[string]bool{}
			for _, x := range has {
				if seen[x] {
					t.Errorf("%s twice", x)
				}
				seen[x] = true
			}
		}
	}
}
