// The bottom panel's map picture and song tabs. Everything they do is an operation of the studio's program.

/** The ocarina's five notes from the lowest, the button of each, and its pitch. */
const NOTES = [["a", "A", 293.66], ["down", "▼", 349.23], ["right", "▶", 440], ["left", "◀", 493.88], ["up", "▲", 587.33]];
const COLORS = { land: ["Ground", "#dcc254"], warm: ["Ground, second tone", "#dba862"], path: ["Paths", "#f1e6ac"], cliff: ["Cliffs", "#b18a34"], water: ["Water", "#4f9096"], tree: ["Trees", "#76841c"], house: ["Buildings", "#daa873"], line: ["Outlines", "#6e3412"] };
const DOES = { none: "Nothing, only recognized", warp: "Takes Link somewhere", heal: "Fills his hearts", event: "Starts a game event" };

let audio = null, playing = 0;
/** Sounds some notes as a plain flute would, one after another; tells `at` which. */
async function sound(notes, at = () => {}) {
  audio ??= new AudioContext();
  await audio.resume();
  const turn = ++playing;
  for (let i = 0; i < notes.length && turn === playing; i++) {
    const hz = NOTES.find((n) => n[0] === notes[i])[2], t = audio.currentTime, long = i === notes.length - 1 ? 0.75 : 0.34;
    const out = audio.createGain();
    out.gain.setValueAtTime(0, t); out.gain.linearRampToValueAtTime(0.16, t + 0.03); out.gain.setValueAtTime(0.15, t + long - 0.08); out.gain.linearRampToValueAtTime(0, t + long);
    out.connect(audio.destination);
    for (const [k, v] of [[1, 1], [2, 0.18], [3, 0.06]]) { const o = audio.createOscillator(), g = audio.createGain(); o.frequency.value = hz * k; g.gain.value = v; o.connect(g); g.connect(out); o.start(t); o.stop(t + long); }
    at(i);
    await new Promise((r) => setTimeout(r, long * 1000));
  }
  if (turn === playing) at(-1);
}

export function extras({ h, field, num, pickOne, op, run, toast, scene, state, redraw, playing, choose }) {
  let shown = null, key = "", busy = false, song = "", lit = -1;

  /** Asks for the picture again when what it is made of has changed. */
  async function picture() {
    const s = scene(), k = s && JSON.stringify([s.id, s.objects, s.chart, s.spawn]);
    if (!s || busy || k === key) return;
    busy = true; key = k;
    const old = shown;
    shown = await op("minimap_draw", { width: 1280 }, true).then((url) => ({ url }), (e) => ({ why: e.message + (e.hint ? ` (${e.hint})` : "") }));
    if (old?.url) URL.revokeObjectURL(old.url);
    busy = false;
    redraw(); // (which asks again, had it changed meanwhile)
  }

  function map() {
    const s = scene();
    if (!s) return h("div.dim", {}, "Open a scene first.");
    picture();
    const c = s.chart ?? {}, set = (a) => run("minimap_update", a);
    const layers = [...new Set(s.objects.flatMap((o) => o.terrain?.layers.map((l) => l.name) ?? []))];
    const check = (t, v, f, title) => h("label.small", { title }, h("input", { type: "checkbox", checked: v, onchange: (e) => f(e.target.checked) }), " " + t);
    const paths = new Set(c.paths ?? []);
    return h("div.mapbox", {},
      h("div.mapview", {}, shown?.url && h("img", { src: shown.url, alt: "The area's map picture", style: busy ? "opacity:.55" : "" }), shown?.why && h("div.dim", {}, shown.why), !shown && h("div.dim", {}, "Drawing…")),
      h("div", {},
        !s.zone && h("div.warn.small", { style: "margin-bottom:6px" }, "The game shows this map only for an area of its own. This scene stands in the game's " + s.map + ", which keeps its map."),
        h("div.checks", {}, check("The area has a map", !c.off, (v) => set({ show: v })), check("Show ground Link cannot walk to", !!c.all, (v) => set({ all: v }), "Off: only what he can reach from the spawn, the arrivals and the doors")),
        layers.length > 1 && field("Paths", h("div.checks", { title: "Ground layers drawn as trodden paths. None ticked: those with a name like path, soil or sand." }, layers.map((l) => check(l, paths.has(l), (v) => { v ? paths.add(l) : paths.delete(l); set({ paths: [...paths] }); })))),
        field("Edge", h("input", { type: "range", min: 0.01, max: 0.4, step: 0.01, value: c.margin || 0.06, title: "The empty edge round the area", onchange: (e) => set({ margin: +e.target.value }) })),
        field("Shows", h("div.small", {}, c.view ? [h("div.v3", {}, num(c.view.x, (x) => set({ view: { ...c.view, x } }), { title: "Middle, x" }), num(c.view.z, (z) => set({ view: { ...c.view, z } }), { title: "Middle, z" }), num(c.view.depth, (depth) => set({ view: { ...c.view, depth } }), { title: "Metres from top to bottom" })), h("button.quiet", { onclick: () => set({ view: { x: 0, z: 0, depth: 0 } }) }, "Fit it to the area")] : h("button", { onclick: () => set({ view: { x: s.spawn.position[0], z: s.spawn.position[2], depth: 120 } }) }, "Fits the area. Choose another part"))),
        h("div.inks", {}, Object.entries(COLORS).map(([k, [t, usual]]) => h("label.small", { title: t }, h("input", { type: "color", value: c.colors?.[k] ?? usual, onchange: (e) => set({ colors: { [k]: e.target.value === usual ? "" : e.target.value } }) }), t))),
        c.colors && Object.keys(c.colors).length > 0 && h("button.quiet.small", { onclick: () => set({ colors: Object.fromEntries(Object.keys(c.colors).map((k) => [k, ""])) }) }, "Back to the usual colours")));
  }

  /** The notes on a staff. */
  function staff(s, drop) {
    const row = (n) => NOTES.findIndex((x) => x[0] === n), svg = document.createElementNS("http://www.w3.org/2000/svg", "svg"), W = 46 * 8 + 24;
    svg.setAttribute("viewBox", `0 0 ${W} 96`); svg.setAttribute("class", "staff"); svg.setAttribute("role", "img"); svg.setAttribute("aria-label", "Notes: " + s.notes.join(", "));
    const add = (t, a, text) => { const e = document.createElementNS(svg.namespaceURI, t); for (const [k, v] of Object.entries(a)) e.setAttribute(k, v); if (text) e.textContent = text; svg.append(e); return e; };
    for (let i = 0; i < 4; i++) add("line", { x1: 4, x2: W - 4, y1: 22 + 17 * i, y2: 22 + 17 * i, stroke: "#5b625e" });
    s.notes.forEach((n, i) => {
      const x = 30 + 46 * i, y = 79 - 15.5 * row(n);
      const g = add("g", { style: "cursor:pointer" }); svg.append(g);
      const c = add("circle", { cx: x, cy: y, r: lit === i ? 13 : 11, fill: s.color, stroke: lit === i ? "#fff" : "#12201f", "stroke-width": 1.5 }), t = add("text", { x, y: y + 4.5, "text-anchor": "middle", "font-size": 12, "font-weight": 700, fill: "#12201f" }, NOTES[row(n)][1]);
      g.append(c, t); const tip = document.createElementNS(svg.namespaceURI, "title"); tip.textContent = "Click to take this note out"; g.append(tip);
      g.addEventListener("click", () => drop(i));
    });
    return svg;
  }

  function songs() {
    const p = state().project;
    if (!p) return h("div.dim", {}, "Open a project first.");
    const list = p.songs ?? [], s = list.find((x) => x.id === song) ?? list[0], set = (a) => run("song_update", { song: s.id, ...a });
    const make = async () => { const r = await run("song_create", { name: "New song", notes: free(list) }); if (r) { song = r.id; redraw(); } };
    const e = s?.effect ?? {}, effect = (a) => set({ effect: { ...e, ...a } });
    const scenes = state().scenes, at = scenes.find((x) => x.id === e.warp?.scene), gates = at?.objects.filter((o) => o.kind === "arrival") ?? [];
    const notes = (l) => l.length < 3 ? toast("A song has at least 3 notes.", "warn") : l.length > 8 ? toast("A song has at most 8 notes.", "warn") : set({ notes: l });
    return h("div.songbox", {},
      h("div", {}, h("div.bar", {}, h("button", { onclick: make }, "New song")),
        list.length ? h("div.tree", {}, list.map((x) => h("div.n" + (x === s ? ".on" : ""), { onclick: () => { song = x.id; redraw(); } }, h("span.dot", { style: `background:${x.color}` }), h("span", {}, x.name), h("span.dim.small", {}, x.notes.length + " notes")))) : h("div.dim.small", {}, "Songs Link can play on the ocarina, with what they do. You choose the notes.")),
      s && h("div", {}, staff(s, (i) => notes(s.notes.filter((_, k) => k !== i))),
        h("div.bar", {}, NOTES.map(([n, t]) => h("button.note", { title: "Add this note", onclick: () => { sound([n]); notes([...s.notes, n]); } }, t)), h("button.go", { onclick: () => sound(s.notes, (i) => { lit = i; redraw(); }) }, "Listen"), h("button.quiet", { onclick: () => run("song_delete", { song: s.id }) }, "Delete")),
        h("div.dim.small", {}, "Click a button to add its note at the end, or a note on the staff to take it out. From the lowest: A, down, right, left, up.")),
      s && h("div", {}, field("Name", h("input", { value: s.name, onchange: (x) => set({ name: x.target.value }) })), field("Colour", h("input", { type: "color", value: s.color, onchange: (x) => set({ color: x.target.value }) })),
        field("Playing it", pickOne(Object.keys(DOES), e.kind, (kind) => effect(kind === "warp" ? { kind, warp: e.warp ?? { scene: scene()?.id ?? scenes[0]?.id } } : kind === "event" ? { kind, event: e.event || "Dm_SY_Ocarina" } : { kind }), DOES)),
        e.kind === "warp" && [field("To", pickOne(scenes.map((x) => x.id), e.warp?.scene, (v) => effect({ warp: { scene: v } }), Object.fromEntries(scenes.map((x) => [x.id, x.name])))), gates.length > 0 && field("Arrives at", pickOne(["", ...gates.map((o) => o.id)], e.warp?.arrival ?? "", (v) => effect({ warp: { scene: e.warp.scene, ...(v ? { arrival: v } : {}) } }), { "": "Its spawn", ...Object.fromEntries(gates.map((o) => [o.id, o.name])) }))],
        e.kind === "event" && field("Event", choose("events", e.event, (v) => effect({ event: v }))),
        h("label.small", {}, h("input", { type: "checkbox", checked: !e.plain, onchange: (x) => effect({ ...e, plain: !x.target.checked }) }), " Lights in its colour rise around Link"),
        field("Works in", pickOne(["", ...scenes.map((x) => x.id)], s.scenes?.[0] ?? "", (v) => set({ scenes: v ? [v] : [] }), { "": "Everywhere", ...Object.fromEntries(scenes.map((x) => [x.id, x.name])) }))));
  }
  /** Three notes no song of the project has, to begin a new one with. */
  function free(list) {
    const has = (l) => list.some((x) => { const a = " " + x.notes.join(" "), b = " " + l.join(" "); return a.endsWith(b) || b.endsWith(a); });
    for (let n = 0; n < 125; n++) { const l = [n % 5, Math.floor(n / 5) % 5, Math.floor(n / 25)].map((i) => NOTES[i][0]); if (new Set(l).size === 3 && !has(l)) return l; }
    return ["a", "up", "a"];
  }
  // ---- scripts: the project's own code ----
  let script = "", draft = null;
  function scripts() {
    const p = state().project;
    if (!p) return h("div.dim", {}, "Open a project first.");
    const list = p.scripts ?? [], s = list.find((x) => x.id === script) ?? list[0];
    if (s && draft?.id !== s.id) draft = { id: s.id, was: s.source, text: s.source };
    if (s && draft.was !== s.source) draft = { id: s.id, was: s.source, text: draft.text === draft.was ? s.source : draft.text }; // (changed by an agent: what is typed here stays)
    const make = async () => { const r = await run("script_write", { name: "New script" }); if (r) { script = r.id; draft = null; redraw(); } };
    const save = async () => { if (draft.text === s.source) return true; return !!await run("script_write", { script: s.id, source: draft.text }); };
    const saveB = h("button.go", { disabled: !s || draft.text === s.source, onclick: async () => { if (await save()) { toast("Saved. Build checks it."); redraw(); } } }, "Save");
    const box = s && h("textarea.mono", { spellcheck: "false", value: draft.text, style: "width:100%;height:100%;min-height:150px;resize:none;tab-size:2;white-space:pre", oninput: (e) => { draft.text = e.target.value; saveB.disabled = draft.text === s.source; },
      onkeydown: (e) => { if (e.key === "Tab") { e.preventDefault(); e.target.setRangeText("  ", e.target.selectionStart, e.target.selectionEnd, "end"); draft.text = e.target.value; saveB.disabled = false; } else if (e.key === "s" && (e.ctrlKey || e.metaKey)) { e.preventDefault(); saveB.click(); } e.stopPropagation(); } });
    return h("div", { style: "display:grid;grid-template-columns:210px minmax(0,1fr) 250px;gap:14px;height:100%" },
      h("div", {}, h("div.bar", {}, h("button", { onclick: make }, "New script")), list.length ? h("div.tree", {}, list.map((x) => h("div.n" + (x === s ? ".on" : ""), { onclick: () => { script = x.id; draft = null; redraw(); } }, h("span", {}, x.name), !x.enabled && h("span.dim.small", {}, "off")))) : h("div.dim.small", {}, "Code of your own that runs in the game. An AI agent can write these too.")),
      box ?? h("div"),
      s && h("div", {}, h("div.bar", {}, saveB, h("button.quiet", { onclick: () => run("script_delete", { script: s.id }) }, "Delete")), field("Name", h("input", { value: s.name, onchange: (e) => run("script_write", { script: s.id, name: e.target.value }) })),
        h("label.small", {}, h("input", { type: "checkbox", checked: s.enabled, onchange: (e) => run("script_write", { script: s.id, enabled: e.target.checked }) }), " Runs in the game"),
        h("p.dim.small", {}, "TypeScript for Longshot. The default function runs once as the mod starts. Build checks the code and shows what is wrong under Problems and log.")));
  }
  // ---- inventory: what Link has in a playtest, and items of the project's own ----
  const G = [
    ["Swords and shields", "Item_Sword_Kokiri:Kokiri Sword,Item_Sword_Giant:Giant's Knife,Item_Sword_Biggoron:Biggoron Sword,Obj_Shield_Deku:Deku Shield,Obj_Shield_Hylian:Hylian Shield,Item_Shield_Mirror:Mirror Shield"],
    ["Items", "Item_Ocarina_Fairy:Fairy Ocarina,Item_Ocarina_Time:Ocarina of Time,Item_Range_SlingShot:Fairy Slingshot,Item_Boomerang:Boomerang,Item_Range_Bow:Fairy Bow,Item_Arrow_Fire:Fire Arrow,Item_Arrow_Ice:Ice Arrow,Item_Arrow_Light:Light Arrow,Item_Hookshot:Hookshot,Item_Longshot:Longshot,Item_Hammer:Megaton Hammer,Item_GlassTruth:Lenses of Truth,Item_DinFire:Din's Fire,Item_FaroreWind:Farore's Wind,Item_NayruLove:Nayru's Love,Item_FishingRod:Fishing Rod"],
    ["Ammunition", "Item_DekuStick:Deku Sticks:10,Item_DekuNut:Deku Nuts:20,Item_DekuSeed:Deku Seeds:30,Item_Arrow_Normal:Arrows:30,Item_Bomb:Bombs:20,Item_Bombchu:Bombchus:20,Item_MagicBean:Magic Beans:10"],
    ["Bags", "Item_BulletBag_Small:Deku-Seed Bag,Item_BulletBag_Medium:Bigger Deku-Seed Bag,Item_BulletBag_Large:Biggest Deku-Seed Bag,Item_Quiver_Small:Quiver,Item_Quiver_Medium:Bigger Quiver,Item_Quiver_Large:Biggest Quiver,Item_BombBag_Small:Bomb Bag,Item_BombBag_Medium:Bigger Bomb Bag,Item_BombBag_Large:Biggest Bomb Bag,Item_StickBag_Medium:Bigger Deku-Stick Bag,Item_StickBag_Large:Biggest Deku-Stick Bag,Item_NutBag_Medium:Bigger Deku-Nut Bag,Item_NutBag_Large:Biggest Deku-Nut Bag,Item_Wallet_Medium:Adult's Wallet,Item_Wallet_Large:Giant's Wallet"],
    ["Bottles", "Item_Bottle:Empty Bottle,Item_Bottle_RedPotion:Red Potion,Item_Bottle_GreenPotion:Green Potion,Item_Bottle_BluePotion:Blue Potion,Item_Bottle_Fairy:Fairy,Item_Bottle_Milk:Lon Lon Milk,Item_Bottle_BlueFire:Blue Fire,Item_Bottle_Bug:Bug,Item_Bottle_Fish:Fish"],
    ["Clothes and strength", "Armor_Adult_Goron:Goron Tunic,Armor_Adult_Zora:Zora Tunic,Item_HeavyBoot:Iron Boots,Item_HoverBoot:Hover Boots,Item_Gauntlet_Goron:Goron Bracelet,Item_Gauntlet_Silver:Silver Gauntlets,Item_Gauntlet_Gold:Golden Gauntlets,Item_Scale_Silver:Silver Scale,Item_Scale_Gold:Golden Scale,Item_FairyBless_MP:Improved Spin,Item_FairyBless_MPDouble:Doubled Magic,Item_FairyBless_DefenseDouble:Halved Damage"],
    ["Masks", "Item_Mask_Keaton:Keaton Mask,Item_Mask_Skull:Skull Mask,Item_Mask_Spooky:Spooky Mask,Item_Mask_Bunny:Bunny Hood,Item_Mask_Goron:Goron Mask,Item_Mask_Zora:Zora Mask,Item_Mask_Gerudo:Gerudo Mask,Item_Mask_Truth:Mask of Truth"],
    ["Songs", "Item_Melody_ZeldaLullaby:Zelda's Lullaby,Item_Melody_EponaSong:Epona's Song,Item_Melody_SariaSong:Saria's Song,Item_Melody_SunSong:Sun's Song,Item_Melody_TimeSong:Song of Time,Item_Melody_StormSong:Song of Storms,Item_Melody_ForestMinuet:Minuet of the Forest,Item_Melody_FireBolero:Bolero of Fire,Item_Melody_WaterSerenade:Serenade of Water,Item_Melody_SpiritRequiem:Requiem of Spirit,Item_Melody_ShadowNocturne:Nocturne of Shadow,Item_Melody_LightPrelude:Prelude of Light"],
    ["Quest", "Item_Stone_Forest:Kokiri Emerald,Item_Stone_Fire:Goron Ruby,Item_Stone_Water:Zora Sapphire,Item_Medal_Forest:Forest Medallion,Item_Medal_Fire:Fire Medallion,Item_Medal_Water:Water Medallion,Item_Medal_Spirit:Spirit Medallion,Item_Medal_Shadow:Shadow Medallion,Item_Medal_Light:Light Medallion,Item_AgonyStone:Echo Gem,Item_Token_Gerudo:Gerudo Pass"],
  ].map(([t, l]) => [t, l.split(",").map((x) => { const [id, name, many] = x.split(":"); return { id, name, many: +many || 0 }; })]);
  let mine = "", now = {}, asking = false, find = "";
  async function askNow() {
    if (asking || !playing()) return;
    asking = true;
    const r = await op("inventory_get", { items: G.flatMap(([, l]) => l.map((x) => x.id)) }, true).catch(() => null);
    asking = false;
    if (r?.now && JSON.stringify(r.now) !== JSON.stringify(now)) { now = r.now; redraw(); }
  }
  function inventory() {
    const p = state().project;
    if (!p) return h("div.dim", {}, "Open a project first.");
    const inv = p.inventory ?? {}, has = inv.items ?? {}, live = playing(), items = p.items ?? [], x = items.find((i) => i.id === mine) ?? items[0];
    if (!live) now = {};
    const set = async (a) => { await run("inventory_set", a); setTimeout(askNow, 1500); };
    const chip = ({ id, name, many }) => {
      const on = has[id], n = now[id];
      return h("div.chip" + (on > 0 ? ".on" : on === 0 ? ".off" : ""), { title: id + (live ? `\nIn the game now: ${n ?? "unknown"}` : "") },
        h("button", { onclick: () => set({ items: { [id]: on > 0 ? (live ? 0 : -1) : many || 1 } }) }, name), many > 0 && on > 0 && h("input", { type: "number", min: 0, max: 99, value: on, onchange: (e) => set({ items: { [id]: Math.max(0, Math.min(99, +e.target.value || 0)) } }) }),
        live && n != null && h("span.dim.small", { title: "In the game now" }, String(n)));
    };
    const change = (a) => run("item_update", { item: x.id, ...a });
    const file = h("input", { type: "file", accept: ".png", style: "display:none", onchange: async () => { const f = file.files[0]; if (!f) return; const u = await (await fetch("/api/upload/" + encodeURIComponent(f.name), { method: "POST", body: f })).json(); await change({ iconFile: u.file }); } });
    const q = find.toLowerCase(), row = (t, l) => { const s = l.filter((i) => !q || (i.name + i.id).toLowerCase().includes(q)); return s.length > 0 && h("div.kit", {}, h("h3", {}, t), h("div.chips", {}, s.map(chip))); };
    return h("div.invbox", {},
      h("div", {}, h("div.bar", {}, h("input", { value: find, placeholder: "Find an item", style: "max-width:190px", onchange: (e) => { find = e.target.value; redraw(); } }),
        h("label.small", {}, "Hearts ", h("input", { type: "number", min: 0, max: 20, style: "width:54px", value: (inv.maxLife ?? 0) / 4 || "", placeholder: "save's", onchange: (e) => set({ maxLife: 4 * Math.max(0, Math.min(20, Math.round(+e.target.value) || 0)) }) })),
        h("label.small", {}, "Rupees ", h("input", { type: "number", min: 0, max: 999, style: "width:64px", value: inv.rupees ?? "", placeholder: "save's", onchange: (e) => set({ rupees: e.target.value === "" ? -1 : Math.max(0, Math.min(999, +e.target.value)) }) })),
        h("span.dim.small", {}, live ? "The game is running: changes happen in it at once." : "What you light up, Link has when a playtest starts."),
        h("button.quiet.small", { style: "margin-left:auto", disabled: live, title: "Your playtests keep their own save. This starts them from a copy of your real save again.", onclick: () => confirm("Forget what you saved in this project's playtests? Your real saves are not touched.") && run("playtest_save_reset", { confirm: true }).then((r) => r && toast("The next playtest starts from your real save.")) }, "Forget the test save")),
        items.length > 0 && row("Your own items", items.map((i) => ({ id: "my:" + i.id, name: i.name, many: 0 }))), G.map(([t, l]) => row(t, l))),
      h("div", {}, h("h3", {}, "Your own"), h("div.bar", { style: "flex-wrap:wrap" }, KINDS.map(([k, t]) => h("button", { title: "New " + t.toLowerCase(), onclick: () => make(k, t) }, "+ " + t))),
        items.length ? h("div.tree", {}, items.map((i) => h("div.n" + (i === x ? ".on" : ""), { onclick: () => { mine = i.id; redraw(); } }, i.icon && h("img", { src: "/project/" + i.icon, alt: "", style: "width:20px;height:20px" }), h("span", {}, i.name), h("span.dim.small", {}, kindOf(i)[1])))) : h("div.dim.small", {}, "Make a sword, a shield, a tunic, a mask, boots or any other item: with your own model, texture or colour, and powers."),
        x && own(x, change, file)));
  }
  const KINDS = [["sword", "Sword"], ["shield", "Shield"], ["tunic", "Tunic"], ["mask", "Mask"], ["boots", "Boots"], ["item", "Item"]];
  const kindOf = (x) => KINDS.find(([k]) => k === (x.kind || "item"));
  const FROM = { sword: { Weapon_Sword_Kokiri: "Kokiri Sword (child)", Weapon_Sword_Master: "Master Sword", Weapon_Sword_Giant: "Giant's Knife", Weapon_Sword_Biggoron: "Biggoron Sword" }, shield: { Weapon_Shield_Deku: "Deku Shield (child)", Weapon_Shield_Hylian: "Hylian Shield", Weapon_Shield_Mirror: "Mirror Shield" },
    tunic: { Armor_Adult_Goron: "Goron Tunic", Armor_Adult_Zora: "Zora Tunic" }, mask: Object.fromEntries(["Keaton", "Skull", "Spooky", "Bunny", "Goron", "Zora", "Gerudo", "Truth"].map((m) => ["Armor_Child_Mask_" + m, { Bunny: "Bunny Hood", Truth: "Mask of Truth" }[m] ?? m + " Mask"])), boots: { Armor_Adult_HeavyBoot: "Iron Boots", Armor_Adult_HoverBoot: "Hover Boots" } };
  const make = async (kind, t) => { const r = await run("item_create", { name: "New " + t.toLowerCase(), ...(kind === "item" ? { from: "Item_Boomerang" } : { kind }) }); if (r) { mine = r.id; redraw(); } };
  /** Everything about one of the project's own things. */
  function own(x, change, file) {
    const k = x.kind || "item", worn = k !== "item", must = k === "mask" || k === "boots", w = x.powers ?? {}, f = x.fit ?? { position: [0, 0, 0], rotation: [0, 0, 0], scale: [1, 1, 1] }, models = state().project.meshes;
    const up = (accept, done) => { const i = h("input", { type: "file", accept, style: "display:none", onchange: async () => { const q = i.files[0]; if (!q) return; const u = await (await fetch("/api/upload/" + encodeURIComponent(q.name), { method: "POST", body: q })).json(); await done(u.file, q.name); } }); return i; };
    const skin = up(".png", (p) => change({ textureFile: p })), glb = up(".glb,.gltf", async (p, n) => { toast("Reading the model…"); const m = await run("asset_import", { file: p, name: n.replace(/\.[^.]+$/, ""), generateCollision: false }); if (m) await change({ mesh: m.id }); });
    const three = (v, done, step) => h("div.v3", {}, [0, 1, 2].map((i) => num(v[i], (n) => { const l = [...v]; l[i] = n; done(l); }, { step })));
    const fit = (a) => change({ fit: { ...f, ...a } }), times = (key, t, tip) => field(t, num(w[key] || (key === "regen" ? 0 : 1), (n) => change({ powers: { ...w, [key]: n === 1 && key !== "regen" ? 0 : n } }), { min: 0, max: key === "regen" ? 600 : 20, step: key === "regen" ? 1 : 0.1, title: tip }));
    return h("div.own", {}, field("Name", h("input", { value: x.name, onchange: (e) => change({ name: e.target.value }) })),
      worn ? field(x.replaces ? "Replaces" : "Made from", pickOne(Object.keys(FROM[k]), x.from, (v) => change({ from: v }), FROM[k])) : field("Works like", choose("items", x.from, (v) => change({ from: v }))),
      worn && (must ? h("div.dim.small", {}, "The game lets Link wear no other " + (k === "mask" ? "masks" : "boots") + " than its own, so yours takes the place of one of them.") : h("label.small", {}, h("input", { type: "checkbox", checked: !!x.replaces, onchange: (e) => change({ replaces: e.target.checked }) }), " Takes the place of the game's own")),
      field("Description", h("textarea", { rows: 2, value: x.description ?? "", onchange: (e) => change({ description: e.target.value }) })), field("When found", h("input", { value: x.getMessage ?? "", placeholder: x.name, onchange: (e) => change({ getMessage: e.target.value }) })),
      field("Picture", h("div.bar", { style: "margin:0" }, x.icon && h("img", { src: "/project/" + x.icon, alt: "", style: "width:34px;height:34px;background:var(--field);border-radius:4px" }), h("button", { onclick: () => file.click() }, x.icon ? "Change" : "Choose a PNG"), x.icon && h("button.quiet", { title: "Take it away", onclick: () => change({ iconFile: "" }) }, "✕"), file)),
      h("h3", { style: "margin-top:10px" }, "Look"),
      k !== "tunic" && field("Model", h("div.bar", { style: "margin:0" }, pickOne(["", ...models.map((m) => m.id)], x.mesh ?? "", (v) => change({ mesh: v }), { "": "The game's", ...Object.fromEntries(models.map((m) => [m.id, m.name])) }), h("button", { title: "A .glb from Blender or another tool", onclick: () => glb.click() }, "Import"), glb)),
      x.mesh && [field("Move, metres", three(f.position, (v) => fit({ position: v }), 0.01)), field("Turn, degrees", three(f.rotation, (v) => fit({ rotation: v }), 5)), field("Size", three(f.scale, (v) => fit({ scale: v }), 0.05)), h("div.bar", {}, h("button", { title: "As large as the game's, its middle in the same place", onclick: () => change({ refit: true }) }, "Fit it again"))],
      field("Texture", h("div.bar", { style: "margin:0" }, x.texture && h("img", { src: "/project/" + x.texture, alt: "", style: "width:34px;height:34px;border-radius:4px" }), h("button", { onclick: () => skin.click() }, x.texture ? "Change" : "Choose a PNG"), x.texture && h("button.quiet", { title: "Take it away", onclick: () => change({ textureFile: "" }) }, "✕"), skin)),
      !x.texture && field("Colour", h("div.bar", { style: "margin:0" }, h("input", { type: "color", value: x.color || "#b8b2a4", onchange: (e) => change({ color: e.target.value }) }), x.color ? h("button.quiet", { title: "As it was", onclick: () => change({ color: "" }) }, "✕") : h("span.dim.small", {}, "as it was"))),
      worn && [h("h3", { style: "margin-top:10px" }, "Powers while it is on"), times("attack", "Attack ×", "How much harder Link hits"), times("defence", "Defence ×", "2 halves the harm done to him"), times("speed", "Speed ×", "How fast he moves"), times("regen", "Healing", "Quarter hearts given back a minute")],
      !worn && h("label.small", {}, h("input", { type: "checkbox", checked: x.ownSlot, onchange: (e) => change({ ownSlot: e.target.checked }) }), " Only in the quick-select list, in its own row"),
      h("div.bar", { style: "margin-top:8px" }, h("button.quiet", { onclick: () => run("item_delete", { item: x.id }) }, "Delete")),
      h("div.dim.small", {}, worn && !x.replaces ? "Light it up on the left to give it to Link, then put it on in the Equipment menu. " : "", "New and changed things are in the game after it starts again."));
  }
  return { map, songs, scripts, inventory, askNow };
}
