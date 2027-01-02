package longshot

import (
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
)

const myScript = `import game from "longshot/game";
import camera from "longshot/camera";
import navi from "longshot/navi";
import log from "longshot/log";

export default function start() {
  log.info("my script started");
  game.mapLoaded.on(() => { camera.setFovScale(1.1); navi.lines(); log.info("landed"); });
}
`

// theReal is the adapter over the player's own Longshot program: LONGSHOT_EXE names one (docs/ARCHITECTURE.md).
func theReal(t *testing.T) *Adapter {
	exe := os.Getenv("LONGSHOT_EXE")
	if exe == "" {
		t.Skip("no LONGSHOT_EXE")
	}
	return &Adapter{data: t.TempDir(), exe: exe, version: "x", profile: os.Getenv("LONGSHOT_PROFILE"), mapCache: map[string]*core.MapData{}}
}

// TestLongshotTakesOurBuilds has Longshot's own checker read playtest and release builds with songs, scripts and full
// access, and its own test run start them over a fake game.
func TestLongshotTakesOurBuilds(t *testing.T) {
	a := theReal(t)
	for _, x := range []struct {
		name                         string
		songs, scripts, release, all bool
	}{{"days", false, false, false, false}, {"time in days", false, false, false, false}, {"film", false, false, false, false}, {"plain", false, false, false, false}, {"songs", true, false, false, false}, {"scripts", false, true, false, false}, {"all", true, true, false, true},
		{"release scripts", false, true, true, false}, {"items", false, false, false, false}, {"release items", false, false, true, false}, {"release days", false, false, true, false}, {"release", false, false, true, false}, {"release songs", true, false, true, false}} {
		if only := os.Getenv("ONLY"); only != "" && only != x.name {
			continue
		}
		p, sc, maps := sample()
		if x.songs {
			p.Songs = []*core.Song{{ID: "s", Name: "S", Notes: []string{"a", "up", "a"}, Effect: core.SongEffect{Kind: "heal"}}}
			if x.name == "songs" {
				p.Scripts = []*core.Script{{ID: "look", Name: "Look", Enabled: true, Source: `import game from "longshot/game";
import log from "longshot/log";
import { glow, lights } from "../songs.ts";
export default () => { game.after(0.5, () => { glow("#ff4d00"); log.info("lights " + lights()); }); game.after(12, () => log.info("lights after " + lights())); };
`}}
			}
		}
		if x.scripts {
			p.Scripts = []*core.Script{{ID: "bad", Name: "Bad", Enabled: true, Source: "export default () => { throw new Error(\"boom\"); };\n"},
				{ID: "mine", Name: "Mine", Enabled: true, Source: myScript}, {ID: "off", Name: "Off", Source: "syntax error ("}}
		}
		pdir := t.TempDir()
		if strings.Contains(x.name, "days") {
			p.Days = &core.Days{Clock: true, Cards: true, Masks: []core.Mask{{Name: "Bunny Hood", Item: "Item_Mask_Bunny"}, {Name: "Stone Mask"}}, People: []core.Person{{Name: "Anju", Where: "Inn", Meets: []core.Meeting{{From: 3, To: 9, What: "She is in."}}}}}
			sc[0].Zone = &core.Zone{Like: "HyruleField_Child", Reach: 100}
			sc[0].Objects = append(sc[0].Objects, &core.Object{ID: "out", Name: "Out", Kind: "warp", Size: core.Vec3{6, 6, 2}, Scale: core.Vec3{1, 1, 1}, Position: core.Vec3{0, 199, -60}, Warp: &core.Warp{Map: "Field_Child"}})
			sc[0].Sky = []*core.SkyThing{{Name: "Moon", File: "media/moon.glb", Ring: "media/moon.glb", At: core.Vec3{0, 900, 0}, Scale: 7, Nears: .1, Shake: .5}}
			_ = os.MkdirAll(filepath.Join(pdir, "files", "media"), 0o755)
			moon, err := os.ReadFile(os.Getenv("SKY_GLB")) // (one of ours that is not in the repository, if there is one)
			if err != nil {
				moon = geom.Bounds(geom.V3{1, 1, 1}).GLB()
			}
			_ = os.WriteFile(filepath.Join(pdir, "files", "media", "moon.glb"), moon, 0o644)
		}
		if x.name == "time in days" {
			p.Days.Minutes, p.Days.Home = 18, sc[0].ID
			p.Quiet = []string{"SunSong"}
			p.Cutscenes = []*core.Cutscene{{ID: "film", Name: "Film", Scene: sc[0].ID, Length: 3, Around: true, Keys: []core.CamKey{{T: 0, Eye: core.Vec3{0, 202, 4}, Look: core.Vec3{0, 201, 0}, Fov: 50}, {T: 3, Eye: core.Vec3{0, 203, 9}, Look: core.Vec3{0, 201, 0}, Fov: 50}}, Cues: []*core.Step{{T: 1, Kind: "title", Text: "Time", For: 1}}}}
			p.Songs = []*core.Song{{ID: "back", Name: "Back", Notes: []string{"a", "up", "a"}, Effect: core.SongEffect{Kind: "time", Time: "back", Text: "Words."}}}
			p.Scripts = []*core.Script{{ID: "turns", Name: "Turns", Enabled: true, Source: `import game from "longshot/game";
import log from "longshot/log";
import { turn, pace } from "../days.ts";
export default () => { game.after(1, async () => {
  log.info("pace " + pace()); log.info("slow: " + await turn("slow")); log.info("pace " + pace());
  log.info("fast: " + await turn("fast")); log.info("back: " + await turn("back", "film"));
}); };
`}}
		}
		if x.name == "film" {
			if os.Getenv("LINK_MODEL") == "" { // (the game's own, not in the repository)
				continue
			}
			b, _ := os.ReadFile("../film/testdata/shapes.ootfilm")
			_ = os.MkdirAll(filepath.Join(pdir, "files", "media"), 0o755)
			_ = os.WriteFile(filepath.Join(pdir, "files", "media", "shapes.ootfilm"), b, 0o644)
			p.Cutscenes = []*core.Cutscene{{ID: "film", Name: "Film", Scene: sc[0].ID, Length: 1, Around: true, Film: "media/shapes.ootfilm", Keys: []core.CamKey{}, Cues: []*core.Step{{T: .5, Kind: "title", Text: "Time", For: .2}}}}
			p.Scripts = []*core.Script{{ID: "plays", Name: "Plays", Enabled: true, Source: `import game from "longshot/game";
import { film } from "../story.ts";
export default () => { game.after(1, () => film("film")); };
`}}
		}
		if strings.Contains(x.name, "items") {
			im := image.NewNRGBA(image.Rect(0, 0, 64, 64))
			f, _ := os.Create(filepath.Join(pdir, "i.png"))
			_ = png.Encode(f, im)
			f.Close()
			n := 7
			sc[0].Spawn = core.Spawn{}
			p.Items = []*core.Item{{ID: "Lantern", Name: "Lantern", Description: "It glows.", From: "Item_Boomerang", Icon: "i.png", OwnSlot: true}, {ID: "Wand", Name: "Wand", From: "Item_DinFire"}}
			mesh := geom.Bounds(geom.V3{0.1, 1, 0.1})
			_ = os.WriteFile(filepath.Join(pdir, "m.lsmesh"), mesh.Encode(), 0o644)
			p.Meshes = []*core.MeshAsset{{ID: "blade", Name: "Blade", File: "m.lsmesh", Texture: "i.png"}}
			p.Items = append(p.Items, &core.Item{ID: "FlameSword", Name: "Flame Sword", Kind: "sword", From: "Weapon_Sword_Kokiri", Mesh: "blade", Fit: &core.Fit{Scale: core.Vec3{1, 1, 1}, Rotation: core.Vec3{90, 0, 0}}, Powers: &core.Powers{Attack: 3}},
				&core.Item{ID: "RedTunic", Name: "Red Tunic", Kind: "tunic", From: "Armor_Adult_Goron", Color: "#aa2211", Powers: &core.Powers{Defence: 2, Regen: 60}},
				&core.Item{ID: "FoxMask", Name: "Fox Mask", Kind: "mask", From: "Armor_Child_Mask_Skull", Replaces: true, Mesh: "blade", Icon: "i.png", Powers: &core.Powers{Speed: 1.5}})
			p.Inventory = core.Inventory{Items: map[string]int{"Item_Ocarina_Time": 1, "my:Lantern": 1, "Item_DekuNut": 0}, MaxLife: 40, Rupees: &n}
		}
		ask := nothing
		ask.worn = func(n string) (*wornLook, error) {
			return &wornLook{Model: n + "." + n, Shapes: []shape{{Name: "Body__Mt_Body_" + n, Material: "Mt_Body_" + n, Vertices: 900}, {Name: "Grip__Mt_Grip", Material: "Mt_Grip", Vertices: 20}}, Textures: map[string]bool{"Mt_Body_" + n + "_Alb": true, "Mt_Body_" + n + "_Nrm": true}}, nil
		}
		ask.raw = func(string) ([]byte, error) { return os.ReadFile(os.Getenv("LINK_MODEL")) }
		ask.slots = func() (map[string]string, error) {
			return map[string]string{"Item_Boomerang": "ItemArray", "Item_DinFire": "ItemArray", "Weapon_Sword_Kokiri": "EquipmentArray", "Armor_Adult_Goron": "EquipmentArray"}, nil
		}
		files, rep := compile(p, sc, pdir, maps, "attic", x.release, ask)
		if tool := os.Getenv("CONTENT_ORACLE"); tool != "" && files["data/content.json"] != nil { // (Longshot's own reader of what a mod declares)
			f := filepath.Join(pdir, "content.json")
			_ = os.WriteFile(f, files["data/content.json"], 0o644)
			if o, err := exec.Command(tool, f).CombinedOutput(); err != nil {
				t.Errorf("%s: %s", x.name, o)
			} else {
				t.Logf("%s: declared: %s", x.name, o)
			}
		}
		if x.name == "songs" {
			files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "lights": { fake: true, run: async (game, assert) => {
  game.enterMap("f").setPlayer({ life: 12, maxLife: 12, position: { x: 0, y: 0, z: 0 } }); await game.frames(5);
  await game.frames(1500); const b = game.faults.map((f) => f.message).join("|") + game.logs.map((l) => l.text).join("|");
  assert.match(b, /lights 56/, b); assert.match(b, /lights after 0/, b); assert.equal(game.faults.length, 0, b);
} } } satisfies Tests;
`)
		}
		if x.name == "film" {
			files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "film": { fake: true, timeout: 30000, run: async (game, assert) => {
  const map: string = MAP;
  game.enterMap(map, { age: "child" }).setPlayer({ life: 12, maxLife: 12, position: { x: 10, y: 200, z: 5 } });
  const l = () => game.logs.map((x) => x.text).join("|") + game.faults.map((f) => f.message).join("|");
  let most = 0, high = 0, seen = "", view = "";
  for (let i = 0; i < 900 && !/Film ends/.test(l()); i++) {
    await game.frames(1);
    const s = game.gfx.world.shapes.filter((x) => x.kind === "model");
    if (s.length > most) most = s.length;
    const y = Math.max(0, ...s.map((x) => x.a.y)); if (y > high) { high = y; seen = JSON.stringify(s.map((x) => [x.a, x.rotation, x.scale, x.color.toString(16)])); }
  }
  assert.match(l(), /Film starts.*Film ends/, l());
  assert.equal(most, 6, l() + seen);
  assert.ok(high > 500 && high < 510, high + seen); // (a void has the film high over the land)
  assert.ok(Math.abs((game.player()?.position?.y ?? 0) - 200) < 1, "back at " + game.player()?.position?.y);
  await game.frames(5);
  assert.equal(game.gfx.world.shapes.filter((x) => x.kind === "model").length, 0);
  assert.equal(game.faults.length, 0, l()); assert.ok(!/warn|failed|could not/.test(l()), l() + seen);
  if (SEEN) assert.ok(false, seen + l() + JSON.stringify(Object.keys(game)));
} } } satisfies Tests;
const SEEN = false, MAP = ` + js(sc[0].Map) + `;
`)
		}
		if x.name == "time in days" {
			for _, f := range []string{"patches/go-OotStudio_Time_18.json", "patches/go-OotStudio_Time_Back.json", "patches/songs-quiet.json"} {
				if files[f] == nil {
					t.Errorf("no %s", f)
				}
			}
			files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "time": { fake: true, timeout: 30000, run: async (game, assert) => {
  const map: string = MAP;
  game.setHeld("Item_Melody_SunSong", 1);
  game.enterMap(map, { age: "child", timeOfDay: 9 }).setPlayer({ life: 12, maxLife: 12, position: { x: 0, y: 200, z: 0 } });
  const l = () => game.logs.map((x) => x.text).join("|") + game.faults.map((f) => f.message).join("|");
  const tap = async (k: "a" | "b" | "dpadRight") => { game.input.setPad({ buttons: { [k]: true } }); await game.frames(8); game.input.setPad({ buttons: { [k]: false } }); await game.frames(30); };
  // (the game's own window: the event is asked for, and its flow sets the flag of the answer)
  for (const f of ["SaidYes", "SaidNo"]) game.setFlag(FLAG + f, 0, { kind: "bool" });
  const window = async (flag?: string) => {
    assert.match(game.events.map((e) => e.name).join(), /^Dm_SY_StudioTalk_/, l()); game.playEvents(true); await game.frames(30);
    if (flag) { game.setFlag(FLAG + flag, 1, { kind: "bool" }); } await game.frames(120);
  };
  await game.frames(300); await window("SaidYes"); await window();
  assert.match(l(), /pace 18.*the player says yes.*slow: time passes at half.*pace 36/, l());
  await tap("dpadRight"); await tap("a"); await game.frames(120);
  assert.equal(game.events.map((e) => e.name).join(), "OotStudio_Time_11", l());
  game.playEvents(true); game.setState({ timeOfDay: 11 }); await game.frames(400);
  assert.match(l(), /fast: it is 11:00 of day 1/, l());
  await window("SaidYes");
  assert.match(l(), /the cutscene Film starts/, l());
  await game.frames(400);
  assert.match(l(), /the cutscene Film ends/, l());
  assert.equal(game.events.map((e) => e.name).join(), "OotStudio_Time_Back", l());
  game.playEvents(true); game.setState({ timeOfDay: 6 }); await game.frames(900);
  assert.match(l(), /back: it is 6:00 of day 1/, l());
  assert.equal(game.faults.length, 0, l());
} } } satisfies Tests;
const FLAG = "M2c33dbd8.", MAP = ` + js(sc[0].Map) + `;
`)
		}
		if x.name == "days" {
			files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "days": { fake: true, timeout: 30000, run: async (game, assert) => {
  const map: string = MAP;
  game.enterMap(map, { age: "child" }).setPlayer({ life: 12, maxLife: 12, position: { x: 0, y: 200, z: 0 } }); await game.frames(200);
  const l = () => game.logs.map((x) => x.text).join("|") + game.faults.map((f) => f.message).join("|");
  assert.equal(game.faults.length, 0, l());
  for (let i = 0; i < 60 && !/hangs over|moon.glb:/.test(l()); i++) await game.frames(200); // (the model is read beside the game's own time)
  await game.frames(120);
  assert.equal(game.faults.length, 0, l());
  // (through an exit: on the way he was going, in the dark, and the controller given back when nothing comes of it)
  game.setPlayer({ position: { x: 0, y: 200, z: -60 }, velocity: { x: 0, y: 0, z: -4 } }); await game.frames(12);
  await game.frames(2400);
  assert.equal(game.faults.length, 0, l());
  assert.ok(/hangs over/.test(l()), "nothing hangs: " + l());
  assert.ok(!/studio: (the clock|the page|the day)/.test(l()), l());
} } } satisfies Tests;
const FLAG = "M2c33dbd8.", MAP = ` + js(sc[0].Map) + `;
`)
		}
		if x.name == "items" {
			files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "gives": { fake: true, run: async (game, assert) => {
  game.setHeld("Item_DekuNut", 5); try { game.allowRay((from) => ({ position: { x: from.x, y: from.y - 1, z: from.z }, normal: { x: 0, y: 1, z: 0 } })); } catch {}
  await game.frames(5); game.enterMap("Field_Child", { age: "child" }).setPlayer({ life: 12, maxLife: 12, rupees: 0, position: { x: 0, y: 200, z: 0 } }); await game.frames(1500);
  const l = game.logs.map((x) => x.text).join("|") + game.faults.map((f) => f.message).join("|");
  assert.match(l, /inventory: .*Item_Ocarina_Time.*giving 1/, l); assert.match(l, /my:Lantern/, l); assert.match(l, /took 5/, l);
  game.setHeld("Armor_Child_Mask_Skull", 1); await game.frames(5); game.setEquipment("accessory", "Armor_Child_Mask_Skull"); await game.frames(20); game.setEquipment("accessory", null); await game.frames(20);
  const g = game.logs.map((x) => x.text).join("|") + game.faults.map((f) => f.message).join("|");
  assert.match(g, /Mask_Skull is on.*Mask_Skull is off/, g); assert.equal(game.faults.length, 0, g);
} } } satisfies Tests;
`)
		}
		if x.all {
			grant(files, liveAsk)
		}
		if x.scripts && !x.release {
			files["test/t.test.ts"] = []byte(`import type { Tests } from "longshot/testing";
export default { "starts": { fake: true, run: async (game, assert) => {
  game.enterMap("test-field").setPlayer({ life: 12, maxLife: 12 }); await game.frames(30); game.enterMap("other-field"); await game.frames(30);
  const l = game.logs.map((x) => x.text).join("|");
  assert.match(l, /my script started/); assert.match(l, /script bad: Error: boom/); assert.match(l, /landed/);
  assert.equal(game.faults.map((f) => f.message).join("|"), "");
} } } satisfies Tests;
`)
		}
		dir := filepath.Join(t.TempDir(), "mod")
		rep, err := a.checked(context.Background(), files, rep, dir)
		if err != nil || !rep.OK {
			t.Errorf("%s: %v %+v", x.name, err, rep)
			continue
		}
		for _, q := range rep.Problems {
			if q.Severity == "error" {
				t.Errorf("%s: %s", x.name, q.Message)
			}
		}
		if x.scripts && !slices.Contains(rep.Permissions, "camera.write") {
			t.Errorf("%s: %v", x.name, rep.Permissions)
		}
		if err := allow(map[string]any{}, p.ID, files["mod.toml"]); err != nil {
			t.Errorf("%s: a playtest is refused: %v", x.name, err)
		}
		t.Logf("%s: %v", x.name, rep.Permissions)
		if files["test/t.test.ts"] != nil {
			c := exec.Command("wine", a.exe, "--profile", arg(a.profile), "mod", "test", arg(dir))
			c.Dir = filepath.Dir(a.exe)
			o, err := c.CombinedOutput()
			if err != nil || !strings.Contains(string(o), "1 passed, 0 failed") {
				t.Errorf("%s: %v\n%s", x.name, err, o)
			}
		}
	}
}

// TestRunModule: pieces of code are made modules Longshot compiles.
func TestRunModule(t *testing.T) {
	codes := map[string]string{"one": "1 + 1", "life": "player.state()?.life", "body": "const p = player.state();\nif (!p) return null;\nreturn { life: p.life, map: game.state().map };",
		"wait": "await new Promise<void>((r) => { game.after(1, () => r()); });\nreturn actors.list().length", "whole": "import game from \"longshot/game\";\nexport default game.state().mode;", "no": "log.info(\"x\");"}
	files := map[string][]byte{"mod.toml": []byte("id = \"oot-studio/run\"\nname = \"Run\"\nversion = \"0.1.0\"\napi = \"0.1\"\nruntime = \"js\"\nentry = \"src/main.ts\"\nmultiplayer = \"all\"\npermissions = [\"state.read\",\"actors.read\"]\n\n[game]\nbuilds = [\"*\"]\n")}
	all := ""
	for n, c := range codes {
		m := runModule(c)
		files["src/"+n+".ts"] = []byte(m)
		all += "import " + n + "_ from \"./" + n + ".ts\";\nlog.info(\"" + n + "=\" + JSON.stringify(" + n + "_));\n"
	}
	files["src/main.ts"] = []byte("import log from \"longshot/log\";\n" + all)
	files["test/t.test.ts"] = []byte("import type { Tests } from \"longshot/testing\";\nexport default { \"runs\": { fake: true, run: async (game, assert) => { game.enterMap(\"f\").setPlayer({ life: 12, maxLife: 12 }); await game.frames(120); const l = game.logs.map((x) => x.text).join(\"|\") + game.faults.map((f) => f.message).join(\"|\"); assert.match(l, /one=2/, l); } } } satisfies Tests;\n")
	a := theReal(t)
	dir := filepath.Join(t.TempDir(), "mod")
	rep, err := a.checked(context.Background(), files, &core.BuildReport{OK: true}, dir)
	if err != nil || !rep.OK {
		t.Fatalf("%v %+v", err, rep)
	}
	c := exec.Command("wine", a.exe, "--profile", arg(a.profile), "mod", "test", arg(dir), "--echo")
	c.Dir = filepath.Dir(a.exe)
	o, err := c.CombinedOutput()
	t.Logf("%v\n%s", err, o)
	if err != nil {
		t.Error(err)
	}
}

func TestAPISearch(t *testing.T) {
	a := theReal(t)
	for _, q := range []string{"damage", "PlayerState", "flags set", "minimap marker", "playEvent", "spawn"} {
		v, err := a.APISearch(context.Background(), q, 4)
		if err != nil {
			t.Fatal(err)
		}
		m := v.(map[string]any)
		l := []string{}
		for _, e := range m["entries"].([]apiEntry) {
			l = append(l, e.Module+" "+e.Name+" ["+e.Permission+"] "+cut(strings.ReplaceAll(e.Signature, "\n", " "), 90))
		}
		t.Logf("%s: %v\n  %s", q, m["total"], strings.Join(l, "\n  "))
	}
}
