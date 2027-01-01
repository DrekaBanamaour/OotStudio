package longshot

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ootstudio/internal/core"
)

func v3(x, y, z float64) *core.Vec3 { return &core.Vec3{x, y, z} }

// TestStory has Longshot run a project's events and a cutscene over its fake game.
func TestStory(t *testing.T) {
	a := theReal(t)
	for _, release := range []bool{false, true} {
		p, sc, maps := sample()
		s := sc[0]
		s.Spawn = core.Spawn{}
		pdir := t.TempDir()
		_ = os.MkdirAll(filepath.Join(pdir, "files", "media"), 0o755)
		s.Objects = append(s.Objects, &core.Object{ID: "o0000000001", Name: "Box", Kind: core.KindTrigger, Position: core.Vec3{50, 0, 50}, Scale: core.Vec3{1, 1, 1}, Size: core.Vec3{4, 3, 4}},
			&core.Object{ID: "o0000000002", Name: "Gate", Kind: core.KindShape, Shape: "box", Material: p.Materials[0].ID, Position: core.Vec3{60, 0, 50}, Scale: core.Vec3{1, 1, 1}, Size: core.Vec3{4, 3, 1}, Collision: "auto", Physics: "Stone"},
			&core.Object{ID: "o0000000003", Name: "Bridge", Kind: core.KindShape, Shape: "box", Material: p.Materials[0].ID, Position: core.Vec3{70, 0, 50}, Scale: core.Vec3{1, 1, 1}, Size: core.Vec3{4, 1, 1}, Collision: "auto", Physics: "Stone"})
		p.Cutscenes = []*core.Cutscene{{ID: "gate", Name: "Gate", Scene: s.ID, Length: 3, Keys: []core.CamKey{{T: 0, Eye: core.Vec3{40, 5, 40}, Look: core.Vec3{60, 1, 50}, Fov: 50}, {T: 2, Eye: core.Vec3{50, 5, 40}, Look: core.Vec3{60, 1, 50}, Fov: 35, Roll: 5}},
			Cues: []*core.Step{{T: 0.2, Kind: "text", Speaker: "Navi", Text: "Look, the gate!"}, {T: 0.5, Kind: "fade", For: 0.3}, {T: 0.8, Kind: "fade", In: true, For: 0.3}, {T: 1, Kind: "vanish", Who: "o0000000002"}, {T: 1, Kind: "shake", Strength: 1, For: 0.5}, {T: 1.2, Kind: "title", Text: "The Gate", For: 1}, {T: 1.5, Kind: "link", At: v3(52, 0, 52), For: 0.5}}}}
		one := 1.0
		p.Events = []*core.Happening{{ID: "arrive", Name: "Arrive", Scene: s.ID, On: core.EventOn{Kind: "area", Object: "o0000000001"}, Repeat: "once",
			If: []core.EventIf{{Kind: "flag", Flag: "NotYet", Not: true}}, Do: []*core.Step{{Kind: "text", Speaker: "Sign", Text: "Hello there."}, {Kind: "cutscene", Cutscene: "gate"}, {Kind: "flag", Flag: "GateOpen", Value: &one},
				{Kind: "choice", Text: "Well?", Options: []core.Option{{Text: "No", Flag: "SaidNo"}, {Text: "Yes", Flag: "SaidYes", Event: "gift"}}}, {Kind: "text", Box: "game", Text: "In the game's {own} window."}}},
			{ID: "gift", Name: "Gift", On: core.EventOn{Kind: "call"}, Repeat: "always", Do: []*core.Step{{Kind: "give", Item: "Item_DekuNut", Count: 5}, {Kind: "heal"}}},
			{ID: "opened", Name: "Opened", Scene: s.ID, On: core.EventOn{Kind: "flag", Flag: "GateOpen"}, Repeat: "once", Do: []*core.Step{{Kind: "appear", Who: "o0000000003"}, {Kind: "flag", Flag: "Chained"}}}}
		p.Title = &core.Title{Entry: &core.TitleEntry{Label: "About", Text: "Made with love."}, Layers: []core.TitleLayer{{Kind: "text", Text: "My Quest", X: 0.5, Y: 0.9, Size: 40, Color: "#ffffff"}}}
		video := os.Getenv("TITLE_VIDEO") // (one the editor made: Longshot reads its start)
		if b, err := os.ReadFile(video); err == nil {
			_ = os.WriteFile(filepath.Join(pdir, "files", "media", "v.webm"), b, 0o644)
			p.Title.Video = "media/v.webm"
			if g, err := os.ReadFile(os.Getenv("TITLE_LOGO")); err == nil {
				_ = os.WriteFile(filepath.Join(pdir, "files", "media", "l.png"), g, 0o644)
				p.Title.Logo = "media/l.png"
			}
		}
		tune := false
		if b, err := os.ReadFile(os.Getenv("TITLE_MUSIC")); err == nil {
			_ = os.WriteFile(filepath.Join(pdir, "files", "media", "m.ogg"), b, 0o644)
			p.Title.Music, p.Title.MusicFor, tune = "media/m.ogg", "Dm_Title_0005", true
		}
		ask := nothing
		ask.table = func(n string) (string, error) { return "RSDB/" + n + ".Product.100.rstbl.byml.zs", nil }
		files, rep := compile(p, sc, pdir, maps, "", release, ask)
		for _, q := range rep.Problems {
			t.Logf("%s: %s", q.Severity, q.Message)
		}
		files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "story": { fake: true, run: async (game, assert) => {
  const at = (x: number, y: number, z: number) => game.setPlayer({ life: 4, maxLife: 12, position: { x, y, z } });
   const logs = () =>  game.logs.map((l) => l.text).join("|") + game.faults.map((f) => f.message + f.stack).join("|");
  const tap = async (b: "a" | "b" | "dpadDown") => { game.input.setPad({ buttons: { [b]: true } }); await game.frames(3); game.input.setPad({ buttons: { [b]: false } }); await game.frames(3); };
  game.toTitle(); await game.frames(100); assert.match(game.ui.text(), /My Quest/, logs());VIDEO assert.equal(game.titleMenu.label, "About");
  game.enterMap("` + s.Map + `", { age: "child" }); at(0, 0, 0); await game.frames(120);
  assert.match(logs(), /^((?!Arrive starts).)*$/, logs());
  at(50, 0, 50); await game.frames(40);
  assert.match(logs(), /event Arrive starts/, logs()); await game.frames(60);
  assert.match(game.ui.text(), /Hello there\./, game.ui.text()); assert.match(game.ui.text(), /Sign/);
  game.input.setPad({ buttons: { a: true } }); await game.frames(2); assert.equal(game.input.gameReads.buttons.a, false, "the game reads A"); game.input.setPad({ buttons: { a: false } }); await game.frames(5);
  await game.frames(10); assert.match(logs(), /cutscene Gate starts/, logs());
  assert.equal(!!(game.camera.view?.overridden), true, "no camera"); assert.equal(!!(game.hudHidden), true, "the HUD");
  await game.frames(120); assert.match(game.ui.text(), /the gate!/, game.ui.text()); await tap("a");
  await game.frames(400); const l = logs();
  assert.match(l, /cutscene Gate ends/, l); assert.equal(!!(!game.camera.view?.overridden), true, "the camera is kept"); assert.equal(!game.hudHidden, true);
  assert.match(l, /flag GateOpen = 1/, l); await game.frames(60); assert.match(game.ui.text(), /Well\?/, game.ui.text()); assert.match(game.ui.text(), /Yes/);
  await tap("dpadDown"); await tap("a"); await game.frames(30);
  assert.match(logs(), /SaidYes = 1/, logs()); game.allowEvents?.(); assert.equal(game.playEvents(true), 1, "no event asked"); await game.frames(300); const e = logs();
  assert.match(e, /Dm_SY_StudioTalk_/, e); assert.match(e, /event Arrive ends/, e); assert.match(e, /event Opened starts.*Chained = 1/, e); assert.equal(game.faults.length, 0, e);
  at(0, 0, 0); await game.frames(30); at(50, 0, 50); await game.frames(60); assert.equal(logs().split("event Arrive starts").length, 2, "twice");
  game.input.setPad({ buttons: {} }); game.input.setPad({ buttons: { b: true } }); await game.frames(2); assert.equal(game.input.gameReads.buttons.b, true, "the controller is kept");
} } } satisfies Tests;
`)
		look := ""
		if p.Title.Video != "" {
			look = ` assert.match(String(game.titleMenu.video), /v\.webm/, logs());`
		}
		if tune {
			look += ` assert.match(logs(), /the title's music plays/, logs());`
		}
		files["test/t.test.ts"] = []byte(strings.ReplaceAll(string(files["test/t.test.ts"]), "VIDEO", look))
		dir := filepath.Join(t.TempDir(), "mod")
		rep, err := a.checked(context.Background(), files, rep, dir)
		if err != nil || !rep.OK {
			t.Fatalf("release %v: %v %+v", release, err, rep)
		}
		if tool := os.Getenv("CONTENT_ORACLE"); tool != "" {
			f := filepath.Join(pdir, "content.json")
			_ = os.WriteFile(f, files["data/content.json"], 0o644)
			o, err := exec.Command(tool, f).CombinedOutput()
			t.Logf("declared %v %s", err, o)
		}
		t.Log(rep.Permissions)
		c := exec.Command("wine", a.exe, "--profile", arg(a.profile), "mod", "test", arg(dir))
		c.Dir = filepath.Dir(a.exe)
		o, err := c.CombinedOutput()
		if err != nil || !strings.Contains(string(o), "1 passed, 0 failed") {
			t.Errorf("release %v: %v\n%.6000s", release, err, o)
		}
	}
}
