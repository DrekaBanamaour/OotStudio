import "./gate.js";
// The editor's window. It holds no state of its own but the selection: what it shows is /api/state, and every change is an
// operation of the studio's registry, the same ones the MCP server gives agents.
import * as THREE from "three";
import { majora } from "./majora.js";
import { FEEL } from "./terrain.js";
import { extras } from "./extras.js";
import { cinema } from "./cine.js";
import { interfaceTab } from "./interface.js";
import { musicTab } from "./music.js";
import { story } from "./story.js";
import { picker } from "./pick.js";
import { THEMES, theme, setTheme } from "./themes.js";
import { View } from "./view.js";

const $ = (s) => document.querySelector(s);
function h(tag, props, ...kids) {
  const [name, id] = tag.split("#"), [t, ...cls] = name.split("."), e = document.createElement(t || "div");
  if (id) e.id = id;
  if (cls.length) e.className = cls.join(" ");
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (k in e && k !== "list" && k !== "style") e[k] = v;
    else e.setAttribute(k, v === true ? "" : v);
  }
  e.append(...kids.flat(9).filter((k) => k != null && k !== false));
  return e;
}
const put = (e, ...kids) => e.replaceChildren(...kids.flat(9).filter((k) => k != null && k !== false));

let st = { scenes: [], project: null }, sel = [], view, tab = "assets", engine = null, caps = null, projects = [], tool = "translate", snap = false, space = "world", online = true;
let mapNote = "", loadingN = 0, agents = [], jobs = new Map(), previews = {}, play = {};
const scene = () => st.scenes.find((s) => s.id === st.active) ?? null;
const obj = (id) => scene()?.objects.find((o) => o.id === id);
const only = (p) => sel.filter((k) => k[0] === p).map((k) => k.slice(2));

// ---- lists of the game's names, for the boxes that take one ----
const begins = (n) => /^(Dm_[A-Z]+|SubEvent|[A-Za-z]+)_/.exec(n)?.[1] ?? "Other";
const LISTS = {
  maps: { title: "The game's maps", load: async () => ((await op("map_list", {}, true)).maps ?? []).map((m) => ({ id: m.name, name: m.displayName ? m.displayName + (/_Adult/.test(m.name) ? ", adult" : /_Child/.test(m.name) ? ", child" : "") : undefined, group: m.folder || "Other" })) },
  events: { title: "The game's events", load: async () => (await op("event_list", { limit: 20000 }, true)).events.map((n) => ({ id: n, group: begins(n) })) },
  actors: { title: "The game's actors", load: async () => { const out = []; for (let offset = 0; ; offset += 500) { const r = await op("asset_search", { type: "actors", limit: 500, offset }, true); out.push(...r.items.map((a) => ({ id: a.name, name: a.displayName, group: a.category }))); if (!r.items.length || out.length >= r.total) return out; } } },
  items: { title: "The game's items", load: async () => (await op("asset_search", { type: "items", limit: 500 }, true)).items.map((a) => ({ id: a.name, name: a.displayName, group: a.pouch || "Other" })) },
};
LISTS.have = { title: "Items", load: async () => [...(st.project?.items ?? []).map((i) => ({ id: "my:" + i.id, name: i.name, group: "Your own" })), ...await LISTS.items.load()] };
const choose = (list, value, done, more = {}) => pickBox({ key: list === "have" ? "have " + (st.project?.items ?? []).map((i) => i.id + i.name) : list, ...LISTS[list], value: value ?? "", done, ...more });

function toast(text, kind = "", ms = 6000) {
  const t = h("div.toast" + (kind ? "." + kind : ""), { role: kind === "bad" ? "alert" : "status" }, text);
  $("#toasts").append(t);
  setTimeout(() => t.remove(), ms);
}
async function op(name, args = {}, quiet = false) {
  const r = await fetch("/api/op/" + name, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(args) });
  behind(+r.headers.get("X-Rev"));
  if (r.headers.get("Content-Type") === "image/png") return URL.createObjectURL(await r.blob());
  const d = await r.json();
  if (d.error) {
    if (!quiet) toast(d.error.message + (d.error.hint ? " " + "(" + d.error.hint + ")" : ""), "bad", 9000);
    throw Object.assign(new Error(d.error.message), d.error);
  }
  return d.result;
}
const run = (name, args) => op(name, args).catch(() => null);

// ---- state ----
let fetching = null, again = false, catching = 0;
/** A change this window has not heard of: it is read anew, whether or not the studio's own word of it arrives. */
function behind(rev) { if (!rev || !st || st.rev === rev) return; clearTimeout(catching); catching = setTimeout(() => st.rev < rev && refresh().catch(() => {}), 60); }
async function refresh() {
  if (fetching) { again = true; return fetching; }
  fetching = (async () => {
    do { again = false; st = await (await fetch("/api/state", { signal: AbortSignal.timeout(20000) })).json(); st.scenes ??= []; } while (again);
  })();
  try { await fetching; } finally { fetching = null; }
  sel = sel.filter((k) => k[0] === "p" || obj(k.slice(2)));
  draw();
}
async function poll() {
  try {
    const s = await op("studio_status", {}, true);
    online = true; engine = s.engine; caps = s.capabilities; projects = s.projects ?? [];
    play = s.engine;
  } catch { online = false; }
  drawTop(); drawStatus();
}

let shownScene, shownMap;
function draw() {
  drawTop(); drawLeft(); drawRight(); drawStatus();
  if (tab === "materials" || tab === "music" || tab === "map" || tab === "songs" || tab === "scripts" || tab === "inventory" || tab === "cutscenes" || tab === "events" || tab === "title" || tab === "interface") drawPanel();
  const s = scene();
  view.setScene(s, st.project ?? { materials: [], meshes: [] });
  view.setHour(s?.environment?.hour ?? 12);
  if (s?.map !== shownMap) { shownMap = s?.map; loadMap(); }
  else view.setMap(view.mapData, s?.overrides);
  view.select(sel);
  if (space3 === "terrain") { const o = land(); if (view.brush?.id !== o?.id || (o && T.layer >= o.terrain.layers.length)) { T.layer = 0; armBrush(); } }
  if (st.active !== shownScene) { shownScene = st.active; sel = []; view.select([]); setTimeout(() => view.frameScene(), 350); }
  wantPreviews();
}

async function loadMap() {
  const s = scene();
  view.setMap(null, {});
  mapNote = "";
  if (!s) return drawOverlay();
  const r = await fetch("/api/map/" + encodeURIComponent(s.map));
  if (scene()?.map !== s.map) return;
  if (r.ok) { view.setMap(await r.json(), scene().overrides); if (!scene().objects.length) view.frameScene(); drawLeft(); drawStatus(); }
  else mapNote = "none";
  drawOverlay();
}
async function exportMap() {
  const m = scene().map;
  mapNote = "busy"; drawOverlay();
  const id = "map:" + m;
  await run("map_export", { map: m });
  for (;;) {
    const j = await op("job_status", { id, wait: 5 }, true).catch(() => null);
    if (!j || j.state !== "running") { if (j?.error) toast(`${m}: ${j.error.message}`, "bad", 12000); break; }
  }
  loadMap();
}

const asked = new Set();
async function wantPreviews() {
  const need = [...new Set((scene()?.objects ?? []).filter((o) => o.kind === "actor" && !previews[o.actor] && !asked.has(o.actor)).map((o) => o.actor))].slice(0, 200);
  if (!need.length || !engine?.ready) return;
  need.forEach((n) => asked.add(n));
  let j = await op("asset_preview", { actors: need, wait: 1 }, true).catch(() => null);
  while (j?.state === "running") j = await op("job_status", { id: j.id, wait: 5 }, true).catch(() => null);
  if (j?.result) { Object.assign(previews, j.result); view.refreshActors(); }
}

let myBuild = "";
/** The studio's version, shown beside its name; a page left open from an older one loads the new one's. */
async function whichBuild() {
  const v = (await fetch("/api/ping").then((r) => r.json()).catch(() => null))?.version;
  if (!v || v === myBuild) return;
  if (myBuild) { location.reload(); return; }
  myBuild = v; document.title = "OOT Studio " + v; if (st) drawTop();
}

function connect() {
  const es = new EventSource("/api/events"); let heard = Date.now();
  // (the link can die without a word, or for good: it is made anew, and what was missed read)
  const watch = setInterval(() => { if (es.readyState === 2 || Date.now() - heard > 30000) { clearInterval(watch); es.close(); online = false; drawStatus(); setTimeout(connect, 500); } }, 2000);
  es.onopen = () => { heard = Date.now(); online = true; whichBuild(); refresh().catch(() => {}); poll(); };
  es.onerror = () => { online = false; drawStatus(); };
  es.onmessage = async (m) => {
    heard = Date.now(); const e = JSON.parse(m.data);
    if (e.type === "beat") return behind(e.rev);
    if (e.type === "changed" || e.type === "scene" || e.type === "project") {
      if (e.type === "project") { asked.clear(); poll(); }
      if (e.by && e.by !== "editor" && e.data?.label) logAgent(e.by, e.data.label, true, true);
      refresh();
    } else if (e.type === "viewshot") {
      const a = e.data.args;
      if (a.scene && a.scene !== st.active) await op("scene_open", { scene: a.scene }, true).then(refresh);
      const b = await view.shot(a);
      await fetch("/api/viewshot/" + e.data.id, { method: "POST", body: b });
    } else if (e.type === "agent") {
      if (e.data.state) logAgent(e.by, "connected", true);
      else logAgent(e.by, e.data.tool, e.data.ok);
    } else if (e.type === "job") {
      jobs.set(e.data.id, { ...jobs.get(e.data.id), ...e.data });
      if (e.data.state !== "running") setTimeout(() => { jobs.delete(e.data.id); drawStatus(); }, 4000);
      drawStatus(); drawOverlay();
    }
  };
}
function logAgent(by, text, ok, change) {
  agents.push({ by, text, ok, change, at: new Date() });
  if (agents.length > 300) agents.shift();
  if (tab === "agents") drawPanel();
  drawStatus();
}

// ---- the top bar ----
function drawTop() {
  const p = st.project, playing = play.playing;
  const m = (id, key, label, title) => h("button" + (tool === id ? ".on" : ""), { title: `${title} (${key})`, onclick: () => setTool(id) }, label);
  put($("#top"),
    h("div.brand", {}, h("img", { src: "/icon.svg", alt: "" }), "OOT Studio", h("span.dim.small", { style: "margin-left:6px;font-weight:400" }, myBuild)),
    h("button", { onclick: projectDialog, title: "Projects" }, p ? p.name : "Open a project"),
    h("div.sep"),
    h("button.quiet", { onclick: () => run("undo"), disabled: !st.undo, title: "Undo (Ctrl+Z)" }, "Undo"),
    h("button.quiet", { onclick: () => run("redo"), disabled: !st.redo, title: "Redo (Ctrl+Y)" }, "Redo"),
    h("div.sep"),
    h("div.group", {}, h("button" + (space3 === "scene" ? ".on" : ""), { onclick: () => setSpace3("scene"), title: "Place and arrange" }, "Scene"), h("button" + (space3 === "terrain" ? ".on" : ""), { onclick: () => setSpace3("terrain"), title: "Shape and paint the ground" }, "Terrain")),
    h("div.sep"),
    h("div.group", {}, m("translate", "W", "Move", "Move"), m("rotate", "E", "Turn", "Turn"), m("scale", "R", "Size", "Size")),
    h("button" + (snap ? ".on" : ""), { title: "Snap to 0.25 m, 15 degrees", onclick: () => { snap = !snap; view.setSnap(snap); drawTop(); } }, "Snap"),
    h("button", { title: "The gizmo's axes", onclick: () => { space = space === "world" ? "local" : "world"; view.setSpace(space); drawTop(); } }, space === "world" ? "World axes" : "Own axes"),
    h("div.sep"),
    h("button", { disabled: !scene(), onclick: (e) => addMenu(e.currentTarget) }, "Add"),
    h("div.grow"),
    h("button.quiet", { onclick: looksDialog, title: "How the studio looks: " + theme().name }, "Themes"),
    playing ? [
      h("span.dim", {}, play.phase),
      h("button", { onclick: applyPlay, disabled: !play.live, title: "Build again and bring the changes into the running game" }, "Apply changes"),
      h("button.stop", { onclick: () => run("playtest_stop").then(poll) }, "Stop"),
    ] : h("button.go", { disabled: !scene() || !engine?.ready || play.phase === "building", onclick: startPlay, title: "Start the game in this scene (F5)" }, play.phase === "building" ? "Building…" : "Playtest"),
    h("button", { disabled: !p || !engine?.ready, onclick: build }, "Build"),
    h("button", { disabled: !p || !engine?.ready, onclick: exportMod, title: "Pack a mod others can install" }, "Export"));
}
function setTool(t) { tool = t; view.mode(t); drawTop(); }
async function startPlay() {
  play = { ...play, phase: "building" }; drawTop();
  await op("playtest_start", {}).then(() => toast("The game is starting. It plays from a copy of your save.")).catch((e) => { if (Array.isArray(e.details)) showProblems(e.details); });
  poll();
}
async function applyPlay() {
  const r = await run("playtest_apply", {});
  if (!r) return;
  if (r.ok === false) return showProblems(r.problems);
  if (r.needsRestart && confirm("Objects or solids changed. The game reads those only as it starts. Restart it in this scene now?")) await run("playtest_apply", { restart: true });
}
function showProblems(list) { problems = list; tab = "output"; drawTabs(); drawPanel(); }
let problems = [], report = null;
async function build() {
  toast("Building and checking…");
  report = await run("project_build");
  if (report) { showProblems(report.problems); toast(report.ok ? `Built: ${report.placed} placements, ${report.props} solids, ${report.changes} of the game's changed.` : "The build has problems.", report.ok ? "" : "bad"); }
}
async function exportMod() {
  toast("Packing…");
  report = await run("project_export");
  if (report) { showProblems(report.problems); toast(report.ok ? "Packed: " + report.output : "The build has problems.", report.ok ? "" : "bad", 15000); }
}

// ---- menus and dialogs ----
function menu(at, items) {
  document.querySelector(".menu")?.remove();
  const b = at.getBoundingClientRect(), m = h("div.menu", { style: `left:${b.left}px;top:${b.bottom + 3}px` }, items.map(([t, f]) => h("button", { onclick: () => { m.remove(); f(); } }, t)));
  document.body.append(m);
  if (m.offsetHeight > innerHeight - b.bottom - 8) { const up = b.top > innerHeight - b.bottom; m.style.top = up ? "auto" : m.style.top; if (up) m.style.bottom = innerHeight - b.top + 3 + "px"; m.style.maxHeight = (up ? b.top : innerHeight - b.bottom) - 12 + "px"; m.style.overflow = "auto"; }
  if (b.left + m.offsetWidth > innerWidth - 6) { m.style.left = "auto"; m.style.right = "6px"; }
  const off = (e) => { if (!m.contains(e.target)) { m.remove(); removeEventListener("pointerdown", off, true); } };
  setTimeout(() => addEventListener("pointerdown", off, true));
}
function addMenu(at) {
  const add = (args) => async () => { const o = await run("object_create", { position: view.middle(), ...args }); if (o) pick(["o:" + o.id]); };
  menu(at, [
    ["Box", add({ kind: "shape", shape: "box", size: [2, 2, 2] })], ["Floor", add({ kind: "shape", shape: "plane", size: [10, 0.4, 10], name: "Floor" })],
    ["Ramp", add({ kind: "shape", shape: "wedge", size: [2, 1.5, 4] })], ["Stairs", add({ kind: "shape", shape: "stairs", size: [2, 1.8, 3.6] })],
    ["Cylinder", add({ kind: "shape", shape: "cylinder", size: [1, 3, 1] })], ["Cone", add({ kind: "shape", shape: "cone", size: [2, 2, 2] })], ["Sphere", add({ kind: "shape", shape: "sphere", size: [2, 2, 2] })],
    ["Invisible wall", async () => { view.setShow("collision", true); drawOverlay(); await add({ kind: "collision", size: [4, 3, 0.3] })(); }],
    ["Terrain…", () => setSpace3("terrain")], ["Warp…", warpDialog], ["Trigger box, for an event", add({ kind: "trigger", size: [3, 2.5, 3] })], ["Arrival, where a door can lead", add({ kind: "arrival" })], ["Room…", roomDialog], ["Spawn point here", () => run("scene_update", { spawn: view.middle(), yaw: 0 })],
  ]);
}
function dialog(title, sub, body, ok, done) {
  const m = $("#modal"), close = () => { m.hidden = true; m.replaceChildren(); };
  put(m, h("form.dlg", { onsubmit: async (e) => { e.preventDefault(); if (await done() !== false) close(); } }, h("h2", {}, title), sub && h("div.dim", {}, sub), body,
    h("div.foot", {}, h("button", { type: "button", onclick: close }, "Cancel"), ok && h("button.on", { type: "submit" }, ok))));
  m.hidden = false;
  m.querySelector("input,select")?.focus();
  return close;
}
const pickBox = picker({ h, put, toast });
const field = (label, e) => h("div.f", {}, h("label", {}, label), e);

function looksDialog() {
  const was = theme().id, box = h("div.looks");
  const draw = () => put(box, THEMES.map((t) => h("button" + (t.id === theme().id ? ".on" : ""), { type: "button", onclick: () => { setTheme(t.id); view.setSky(t.sky); draw(); } }, h("i", { style: "background:" + t.swatch }), h("b", {}, t.name), h("small", {}, t.about))));
  draw();
  const close = dialog("Themes", "How the studio looks. It is remembered on this PC.", [box], "Keep it", async () => true);
  document.querySelector("#modal .foot button").addEventListener("click", () => { setTheme(was); view.setSky(theme().sky); });
  return close;
}
async function projectDialog() {
  await poll();
  const name = h("input", { placeholder: "A new project's name" });
  const close = dialog("Projects", "Each is saved as you work.", [
    h("div.list", {}, projects.length ? projects.map((p) => h("div" + (p.folder === st.folder ? ".on" : ""), { onclick: () => { close(); run("project_open", { folder: p.folder }); } }, h("span", {}, p.name), h("span.dim", {}, `${p.scenes} scenes`))) : h("div.dim", {}, "No projects yet.")),
    field("New", name),
  ], "Create", async () => { if (!name.value.trim()) return false; return !!(await run("project_create", { name: name.value })); });
}

async function sceneDialog() {
  let maps = null, chosen = "", own = true;
  const name = h("input", { placeholder: "Such as Hidden Valley", required: true }), find = h("input", { placeholder: "Search the game's maps", oninput: () => list() }), box = h("div.list", { style: "max-height:220px" }, h("div.dim", {}, "Reading the game's maps…"));
  const kinds = h("div.bar", { style: "margin:0 0 6px" }), about = h("div.dim.small", { style: "margin-bottom:8px" }), what = h("label");
  const start = h("select", {}, h("option", { value: "ground" }, "Flat ground to sculpt, 96 × 96 m"), h("option", { value: "floor" }, "A floor, 16 × 16 m"), h("option", { value: "" }, "Nothing"));
  const startField = field("Start with", start);
  const list = () => {
    put(kinds, [[true, "An area of its own"], [false, "Inside one of the game's maps"]].map(([v, l]) => h("button" + (own === v ? ".on" : ""), { type: "button", onclick: () => { own = v; list(); } }, l)));
    about.textContent = own ? "A new map that the game loads by itself, with nothing of the game's in it. Doors lead to it and out of it." : "Adds to one of the game's maps and changes what is in it.";
    what.textContent = own ? "Sky, light and sounds like" : "The map";
    startField.hidden = !own;
    if (!maps) return;
    const w = find.value.toLowerCase();
    put(box, maps.filter((m) => (m.name + " " + (m.displayName ?? "")).toLowerCase().includes(w)).slice(0, 200).map((m) =>
      h("div" + (m.name === chosen ? ".on" : ""), { onclick: () => { chosen = m.name; list(); } }, h("span", {}, m.displayName ? `${m.displayName}` : m.name), h("span.dim.mono", {}, m.name))));
  };
  dialog("New scene", null, [kinds, about, field("Name", name), h("div.f", {}, what, find), box, startField], "Create", async () => {
    if (!own) {
      if (!chosen) { toast("Choose one of the game's maps.", "warn"); return false; }
      return !!await run("scene_create", { name: name.value, map: chosen });
    }
    const s = await run("zone_create", { name: name.value, ...(chosen ? { like: chosen } : {}) });
    if (!s) return false;
    if (start.value === "ground") { if (await run("terrain_create", { scene: s.id, name: "Ground", position: [0, 0, 0], size: [96, 96], cell: 1 })) { await run("terrain_settle", { scene: s.id }); setSpace3("terrain"); } }
    if (start.value === "floor") await run("object_create", { scene: s.id, kind: "shape", shape: "plane", name: "Floor", size: [16, 0.4, 16], position: [0, -0.4, 0], physics: "Stone" });
    return true;
  });
  list();
  const r = await run("map_list", {});
  maps = r?.maps ?? []; chosen = maps.some((m) => m.name === "HyruleField_Child") ? "HyruleField_Child" : ""; list();
  box.querySelector(".on")?.scrollIntoView({ block: "center" });
}
const arrivals = (id) => (st.scenes.find((s) => s.id === id)?.objects ?? []).filter((o) => o.kind === "arrival");
function warpDialog() {
  const others = st.scenes.filter((s) => s.id !== st.active), to = h("select", {}, others.map((s) => h("option", { value: "s:" + s.id }, s.name)), h("option", { value: "m" }, "A map of the game…")), pickMap = { value: "" }, map = choose("maps", "", (v) => { pickMap.value = v; }, { placeholder: "Choose a map" });
  dialog("Warp", "A volume that takes Link somewhere when he steps in.", [field("To", to), field("Map's name", map)], "Add", async () => {
    const o = await run("object_create", { kind: "warp", position: view.middle(), size: [2, 2.5, 2], warp: to.value === "m" ? { map: pickMap.value } : { scene: to.value.slice(2) } });
    if (o) pick(["o:" + o.id]);
    return !!o;
  });
}
function roomDialog() {
  const at = view.middle(), n = (v) => h("input.num", { type: "number", step: "0.1", value: v }), name = h("input", { value: "Room" }), x = n(10), y = n(4), z = n(10), ceil = h("input", { type: "checkbox" });
  const doors = ["north", "south", "east", "west"].map((w) => [w, h("input", { type: "checkbox", checked: w === "south" })]);
  const mat = (v) => h("select", {}, st.project.materials.map((m) => h("option", { value: m.id, selected: m.id === v }, m.name))), fl = mat("tiles"), wl = mat("stone-brick");
  dialog("Room", "A floor and four walls, each its own solid.", [field("Name", name), field("Inside, metres", h("div.v3", {}, x, y, z)), field("Floor", fl), field("Walls", wl), field("Doorways", h("div", {}, doors.map(([w, c]) => h("label.small", { style: "margin-right:10px" }, c, " " + w)))), field("Ceiling", ceil)], "Build", async () => {
    const r = await run("room_build", { name: name.value, position: at, size: [+x.value, +y.value, +z.value], ceiling: ceil.checked, floorMaterial: fl.value, wallMaterial: wl.value, doors: doors.filter(([, c]) => c.checked).map(([wall]) => ({ wall })) });
    if (r) pick(r.objects.map((o) => "o:" + o.id));
    return !!r;
  });
}

// ---- left: scenes and hierarchy ----
const tag = (k) => h("span.tag.t-" + k, { title: k }, { actor: "A", shape: "S", mesh: "M", collision: "C", warp: "W", placement: "G", terrain: "T", trigger: "E", arrival: "▸" }[k]);
let filter = "";
// The game's own objects by what they are, from how the game names its actors.
const KINDS = [["Characters", /^Npc_/], ["Enemies", /^Enemy_/], ["Animals", /^(Animal|EnviromentalAnimal|EnvironmentalAnimal)_/], ["Items", /^(Item|Weapon|Pouch|Armor|Shop)_/], ["Objects", /^Obj_/], ["Scenery", /^(Land|FldObj|Dm_Land)_/], ["Effects", /^(EftLoc|Effect)/], ["Sound", /^(BGM|Sound|SE_)/], ["Areas and events", /./]];
const kindOf = (a) => KINDS.find(([, r]) => r.test(a))[0];
const opened = new Set();
let treeOf, treeData;
function gameTree() {
  if (treeOf !== view.mapData) {
    treeOf = view.mapData; treeData = new Map(KINDS.map(([k]) => [k, new Map()]));
    for (const p of treeOf?.placements ?? []) { const m = treeData.get(kindOf(p.actor)); (m.get(p.actor) ?? m.set(p.actor, []).get(p.actor)).push(p); }
    for (const [k, m] of treeData) treeData.set(k, new Map([...m].sort(([a], [b]) => a.localeCompare(b))));
  }
  return treeData;
}
function gameRows(s) {
  if (!view?.mapData) return null;
  const out = [], flip = (k) => () => { opened.has(k) ? opened.delete(k) : opened.add(k); drawLeft(); };
  const off = (p) => (s.overrides[p.id]?.removed ? ".off" : ""), MOST = 300;
  const one = (p, name, cls) => h("div.n" + cls + (sel.includes("p:" + p.id) ? ".on" : "") + off(p), { "data-key": "p:" + p.id, title: `${p.actor}\n${p.position.map((v) => v.toFixed(1)).join(", ")}`, onclick: (e) => pick(["p:" + p.id], e.ctrlKey || e.shiftKey), ondblclick: () => view.frameKeys(["p:" + p.id]) }, tag("placement"), h("span", {}, name + (s.overrides[p.id] ? (s.overrides[p.id].removed ? " (removed)" : " (changed)") : "")));
  for (const [k, actors] of gameTree()) {
    const some = [...actors].filter(([a]) => !filter || a.toLowerCase().includes(filter));
    if (!some.length) continue;
    const open = !!filter || opened.has(k);
    out.push(h("div.n", { onclick: flip(k) }, h("span", {}, open ? "▾" : "▸"), h("span", {}, k), h("span.dim.small", {}, some.reduce((n, [, l]) => n + l.length, 0))));
    if (!open) continue;
    for (const [a, l] of some.slice(0, MOST)) {
      if (l.length === 1) { out.push(one(l[0], a, ".kid")); continue; }
      const at = opened.has(a);
      out.push(h("div.n.kid", { title: a, onclick: flip(a) }, h("span", {}, at ? "▾" : "▸"), h("span", {}, a), h("span.dim.small", {}, l.length), h("button.quiet.small", { title: "Select them all", onclick: (e) => { e.stopPropagation(); pick(l.map((p) => "p:" + p.id)); } }, "all")));
      if (at) l.slice(0, MOST).forEach((p, i) => out.push(one(p, `${i + 1}  at ${p.position.map((v) => v.toFixed(0)).join(", ")}`, ".kid.deep")));
      if (at && l.length > MOST) out.push(h("div.n.kid.deep.dim", {}, h("span"), h("span", {}, `${l.length - MOST} more: pick them in the view`)));
    }
    if (some.length > MOST) out.push(h("div.n.kid.dim", {}, h("span"), h("span", {}, `${some.length - MOST} more kinds: filter by name`)));
  }
  return out;
}
/** Opens the tree at one of the game's objects picked in the view. */
function reveal(id) {
  const p = view.placed?.get(id)?.p;
  if (!p) return;
  opened.add(kindOf(p.actor));
  if (gameTree().get(kindOf(p.actor)).get(p.actor).length > 1) opened.add(p.actor);
}
function pick(keys, add) {
  if (keys.length === 1 && keys[0].startsWith("p:")) reveal(keys[0].slice(2));
  sel = add ? (keys.every((k) => sel.includes(k)) ? sel.filter((k) => !keys.includes(k)) : [...new Set([...sel, ...keys])]) : keys;
  view.select(sel); drawLeft(); drawRight(); drawStatus();
  if (sel.length === 1) $(`#tree [data-key="${sel[0]}"]`)?.scrollIntoView({ block: "nearest" });
}
function drawLeft() {
  const s = scene(), p = st.project;
  if (!p) return put($("#left"), h("div.sect", {}, h("div", { style: "margin-bottom:8px" }, "Open or create a project to begin."), h("button.on", { onclick: projectDialog }, "Projects")));
  const row = (o, kid) => h("div.n" + (sel.includes("o:" + o.id) ? ".on" : "") + (kid ? ".kid" : "") + (o.hidden ? ".off" : ""), { onclick: (e) => pick(["o:" + o.id], e.ctrlKey || e.shiftKey), ondblclick: () => view.frameKeys(["o:" + o.id]) }, tag(o.kind), h("span", { title: o.name }, o.name),
    h("button.quiet.small", { title: o.hidden ? "Show in the editor" : "Hide in the editor", onclick: (e) => { e.stopPropagation(); run("object_update", { ids: [o.id], hidden: !o.hidden }); } }, o.hidden ? "show" : "hide"));
  const ok = (o) => !filter || (o.name + " " + (o.actor ?? "")).toLowerCase().includes(filter);
  const keep = $("#tree")?.scrollTop, focused = document.activeElement?.id === "filter";
  put($("#left"),
    h("div.sect", {}, h("div.head", {}, h("h3", {}, "Scenes"), h("button.quiet", { onclick: sceneDialog }, "New")),
      h("div.tree", {}, st.scenes.length ? st.scenes.map((c) => h("div.n" + (c.id === st.active ? ".on" : "") + (c.enabled ? "" : ".off"), { onclick: () => c.id !== st.active && run("scene_open", { scene: c.id }), title: (c.zone ? "An area of its own: " : "Inside the game's ") + c.map + (c.enabled ? "" : " (not built)") },
        h("span", {}, p.startScene === c.id ? "▸" : " "), h("span", {}, c.name), h("span.dim.small", {}, (c.zone ? "own area · " : "") + c.objects.length))) : h("div.dim", {}, "No scenes yet. New makes an area of its own, or adds to one of the game's maps."))),
    s && h("div.sect", { style: "border:0" }, h("div.head", {}, h("h3", {}, "Hierarchy"), h("button.quiet", { onclick: async () => { const n = prompt("The room's name"); if (n) { const r = await run("room_create", { name: n }); if (r && only("o").length) run("object_update", { ids: only("o"), room: r.id }); } }, title: "Group the selection as a room" }, "Group")),
      h("input", { id: "filter", placeholder: "Filter", value: filter, oninput: (e) => { filter = e.target.value.toLowerCase(); drawLeft(); } }),
      h("div.tree", { id: "tree" },
        s.rooms.map((r) => { const l = s.objects.filter((o) => o.room === r.id); return [h("div.n", { onclick: (e) => pick(l.map((o) => "o:" + o.id), e.ctrlKey || e.shiftKey) }, h("span", {}, "▾"), h("span", {}, r.name), h("span.dim.small", {}, l.length), h("button.quiet.small", { title: "Delete the room", onclick: (e) => { e.stopPropagation(); if (confirm(`Delete ${r.name} and its ${l.length} objects?`)) run("room_delete", { room: r.id, confirm: true }); } }, "✕")), l.filter(ok).map((o) => row(o, true))]; }),
        s.objects.filter((o) => !o.room && ok(o)).map((o) => row(o)),
        s.objects.length && !s.zone ? h("div.n.dim.small", {}, h("span"), h("span", {}, "In the game's map")) : null,
        gameRows(s))));
  if (focused) { const f = $("#filter"); f.focus(); f.setSelectionRange(filter.length, filter.length); }
  if (keep) $("#left").scrollTop = keep;
}

// ---- right: the inspector ----
const num = (v, f, p = {}) => h("input.num", { type: "number", step: "any", value: +(+v).toFixed(4), onchange: (e) => e.target.value !== "" && f(+e.target.value), ...p });
const v3 = (v, f) => h("div.v3", {}, [0, 1, 2].map((i) => num(v[i], (n) => { const x = [...v]; x[i] = n; f(x); }, { "aria-label": "xyz"[i] })));
const pickOne = (list, v, f, names = {}) => h("select", { onchange: (e) => f(e.target.value) }, (list.includes(v) || v == null ? list : [v, ...list]).map((x) => h("option", { value: x, selected: x === v }, names[x] ?? x)));
const sect = (t, ...k) => h("div.sect", {}, t && h("div.head", {}, h("h3", {}, t)), k);
function json(v, f) {
  const t = h("textarea.mono", { rows: 5, value: JSON.stringify(v ?? {}, null, 1), onchange: () => { try { f(JSON.parse(t.value)); } catch (e) { toast("Not JSON: " + e.message, "bad"); } } });
  return t;
}
// ---- the terrain workspace ----
// Its tools use the same operations an agent does; the brush in the view only shows a stroke before its answer is back.
let space3 = "scene";
const T = { tool: "raise", radius: 8, strength: 0.5, hardness: 0.2, height: null, step: 2, layer: 0, form: null, points: [], fh: 10, fr: 20, rough: 0.5, seed: 1, slope: [35, 90], plants: "Land_Kakariko_Tree_GenericBroadleaf_A_01, Land_Kokiri_Rock_A_01", count: 30, gap: 4, busy: false };
const FORMS = { hills: "all", erode: "all", mountain: "at", plateau: "at", crater: "at", lake: "at", valley: "line", ridge: "line", river: "line", cliff: "line" };
const TOOLS = [["raise", "Raise", "Shift lowers, Ctrl smooths"], ["lower", "Lower", "Shift raises"], ["smooth", "Smooth", ""], ["flatten", "Flatten", "To the height where the stroke begins"], ["set", "Set height", "To the height given"], ["noise", "Roughen", ""], ["terrace", "Terrace", "Into steps"], ["paint", "Paint", "The layer chosen below"]];
const terrains = () => (scene()?.objects ?? []).filter((o) => o.kind === "terrain");
let ground = null;
const land = () => terrains().find((o) => o.id === ground) ?? terrains()[0] ?? null;
function setSpace3(k) { space3 = k; T.form = null; T.points = []; armBrush(); drawTop(); drawRight(); drawOverlay(); if (k === "terrain" && land()) view.frameGround(land()); }
function armBrush() {
  const o = land();
  if (space3 !== "terrain" || !o) return view.setBrush(null);
  const dab = { raise: 0.03, lower: 0.03, noise: 0.05 }[T.tool];
  view.setBrush({ id: o.id, tool: T.tool, radius: T.form ? T.fr : T.radius, strength: dab ? T.strength * T.radius * dab : T.strength * 0.5, hardness: T.hardness, height: T.height ?? o.position[1], step: T.step, layer: Math.min(T.layer, o.terrain.layers.length - 1), click: !!T.form });
  view.setLine(T.points);
}
const busy = async (f) => { if (T.busy) return; T.busy = true; drawRight(); try { return await f(); } finally { T.busy = false; drawRight(); } };
async function stroked(b, points, last) {
  const o = land(), at = { terrain: b.id, points, radius: b.radius, hardness: b.hardness, strength: b.strength };
  if (b.tool === "paint") return run("terrain_paint", { ...at, layer: b.layer });
  const y = o.position[1];
  return run("terrain_sculpt", { ...at, tool: b.tool, ...(b.tool === "flatten" || b.tool === "set" ? { height: +(b.target + y).toFixed(3) } : b.tool === "terrace" ? { height: b.step } : {}) });
}
const form = (args) => busy(() => run("terrain_form", { terrain: land().id, kind: T.form, radius: T.fr, height: T.fh, roughness: T.rough, seed: T.seed, ...args }).then((r) => { if (r) T.seed++; }));
function placed(p) {
  if (FORMS[T.form] === "at") return form({ at: [p[0], p[2]] });
  T.points.push(p); view.setLine(T.points); drawRight();
}
const slide = (label, v, lo, hi, step, f, tip) => { const out = h("span.mono.dim", {}, v); return field(label, h("div", { style: "display:grid;grid-template-columns:1fr 46px;gap:6px;align-items:center", title: tip ?? "" }, h("input", { type: "range", min: lo, max: hi, step, value: v, oninput: (e) => { out.textContent = e.target.value; f(+e.target.value); armBrush(); } }), out)); };
// Ground textures the viewport misses are read out of the game once each; until then the ground shows plain colours.
const sought = new Set(); let missing = new Set(), later = 0;
function unread(url) {
  const n = decodeURIComponent(url.split("?")[0].replace(/^\/tex\//, "").replace(/\.png$/, ""));
  if (!url.startsWith("/tex/") || sought.has(n)) return;
  sought.add(n); missing.add(n); clearTimeout(later);
  later = setTimeout(() => { const names = [...missing]; missing = new Set(); if (engine?.ready) readTextures(names).then((ok) => { if (ok) { view.reread(); drawRight(); } }); }, 300);
}
async function readTextures(names) {
  let j = await op("texture_read", { names, wait: 40 }, true).catch((e) => ({ state: "failed", error: e.message }));
  while (j?.state === "running") j = await op("job_status", { id: j.id, wait: 40 }, true).catch(() => null);
  if (j?.state !== "done") toast("The ground's textures could not be read: " + (j?.error?.message ?? j?.error ?? "the studio did not answer"), "bad", 9000);
  return j?.state === "done";
}
function texturePick(name, done, games) {
  const list = h("div.grid", { style: "max-height:340px;overflow:auto;grid-template-columns:repeat(auto-fill,minmax(120px,1fr))" }), q = h("input", { placeholder: "Grass, Sand, Rock, Kokiri…", value: name ?? "", oninput: () => look() });
  const tile = h("div.small.dim", {}, "The game's own textures play here; a mod you share needs materials of your own.");
  let n = 0, close, names = [];
  const pics = h("button", { onclick: async () => { pics.disabled = true; pics.textContent = "Reading…"; await readTextures(names.slice(0, 60)); pics.disabled = false; pics.textContent = "Read their pictures"; look(); } }, "Read their pictures");
  const look = async () => {
    const at = ++n, w = q.value.trim(), r = await op("asset_search", { type: "textures", match: w ? `*${w}*_Alb` : "*Ground*_Alb", limit: 60 }, true).catch(() => null);
    if (at !== n) return;
    names = (r?.items ?? []).map((t) => t.name);
    const mats = games ? [] : (st.project?.materials ?? []).filter((m) => !w || m.name.toLowerCase().includes(w.toLowerCase()));
    put(list, mats.map((m) => h("div.card", { onclick: () => { close(); done({ material: m.id, name: m.name }); } }, h("img", { src: m.pattern === "image" ? "/project/" + m.image : m.pattern === "game" ? "/tex/" + encodeURIComponent(m.texture + "_Alb.png") + "?max=256" : `/api/pattern?name=${m.pattern}&color=${encodeURIComponent(m.color)}`, style: "width:100%;height:56px;object-fit:cover" }), h("div.t.small", {}, m.name), h("div.dim.small", {}, "Yours"))),
      (r?.items ?? []).map((t) => { const b = t.name.replace(/_Alb$/, ""); return h("div.card", { title: t.name, onclick: () => { close(); done({ texture: b, name: b.replace(/^CmnTex_(Map_)?/, "") }); } }, h("img", { src: "/tex/" + encodeURIComponent(t.name + ".png") + "?max=128", style: "width:100%;height:56px;object-fit:cover;background:var(--field)", onerror: (e) => { e.target.style.opacity = 0.15; } }), h("div.t.small", {}, b)); }));
  };
  close = dialog(games ? "A texture of the remake" : "A ground", "Dark ones have not been read out of the game yet; choosing one reads it.", [field("Find", q), list, h("div.bar", {}, pics), tile], "Close", () => true);
  look();
}
function terrainPanel() {
  const s = scene(), o = land();
  if (!s) return sect("Terrain", h("div.dim", {}, "Open a scene first."));
  if (!o) {
    const w = h("input", { type: "number", value: 128 }), d = h("input", { type: "number", value: 128 }), up = h("input", { type: "number", value: 250 });
    return sect("Terrain", h("div.dim", { style: "margin-bottom:8px" }, "This scene has no ground of its own yet. It is made above the game's map, and Link starts on it."), field("Width, m", w), field("Length, m", d), field("Above the map", up),
      h("button.go", { disabled: T.busy, style: "margin-top:8px", onclick: () => busy(async () => {
        const ps = view.mapData?.placements ?? [], mid = (k) => { const a = ps.map((p) => p.position[k]).sort((x, y) => x - y); return a.length ? Math.round(a[a.length >> 1]) : 0; };
        const at = [mid(0), mid(1) + +up.value, mid(2)], r = await run("terrain_create", { position: at, size: [+w.value, +d.value] });
        if (!r) return;
        ground = r.terrain;
        if (!scene().spawn.set) await run("scene_update", { spawn: [at[0], at[1] + 0.1, at[2]], yaw: 0 });
        setTimeout(() => { armBrush(); if (land()) view.frameGround(land()); }, 400);
      }) }, "Create terrain"));
  }
  const t = o.terrain, k = t.check, now = k && k.file === t.file && k.solid === t.solid, upd = (a) => busy(() => run("terrain_resize", { terrain: o.id, ...a })), lay = (a) => busy(() => run("terrain_layer", { terrain: o.id, ...a }));
  const all = terrains();
  return [
    h("div.sect", {}, h("div.head", {}, h("h3", {}, all.length > 1 ? pickOne(all.map((x) => x.id), o.id, (v) => { ground = v; armBrush(); drawRight(); }, Object.fromEntries(all.map((x) => [x.id, x.name]))) : o.name), T.busy && h("span.dim.small", {}, "Working…")),
      h("div.small." + (now ? (k.ok ? "ok" : "bad") : "dim"), {}, now ? (k.ok ? `Proved solid in the game${k.rays ? `: it stopped ${k.stopped} of ${k.rays} rays, and Link stood` : ": Link stood"} at most ${(k.worst * 100).toFixed(1)} cm off` : `In the game Link stood on only ${k.landed} of ${k.points} points`) : k ? "Changed since it was last checked in the game" : "Not checked in the game yet"),
      play.live && h("button", { style: "margin-top:6px", disabled: T.busy, onclick: () => busy(async () => { toast("Setting Link down across the ground…"); const r = await run("terrain_check", { terrain: o.id }); if (r) toast(r.result.ok ? "The ground is solid in the game." : "Link fell through in places.", r.result.ok ? "" : "bad"); }) }, "Check in the game")),
    now && k.taken?.length > 0 && h("div.sect.small.bad", {}, `The host map takes Link away at ${k.taken.length} of the ${k.points} places tried, such as ${k.taken.slice(0, 2).map((p) => `(${p[0].toFixed(0)}, ${p[2].toFixed(0)})`).join(" and ")}: they are outside its bounds.`),
    sect("Brush", h("div", { style: "display:grid;grid-template-columns:repeat(4,1fr);gap:4px;margin-bottom:7px" }, TOOLS.map(([id, l, tip]) => h("button" + (T.tool === id && !T.form ? ".on" : ""), { title: tip, style: "padding:4px 2px", onclick: () => { T.tool = id; T.form = null; T.points = []; armBrush(); drawRight(); } }, l))),
      slide("Size, m", T.radius, 1, 60, 0.5, (v) => { T.radius = v; }), slide("Strength", T.strength, 0.05, 1, 0.05, (v) => { T.strength = v; }), slide("Hard edge", T.hardness, 0, 1, 0.05, (v) => { T.hardness = v; }),
      T.tool === "set" && field("Height", num(T.height ?? o.position[1], (v) => { T.height = v; armBrush(); })), T.tool === "terrace" && field("Step, m", num(T.step, (v) => { T.step = v; armBrush(); })),
      h("div.dim.small", {}, "Hold the left button on the ground. Alt orbits.")),
    sect("Ground layers", h("div", {}, t.layers.map((l, i) => h("div", { style: `display:flex;gap:7px;align-items:center;padding:3px;border-radius:4px;cursor:pointer;${i === T.layer ? "background:#3a3323;box-shadow:inset 2px 0 var(--gold)" : ""}`, onclick: () => { T.layer = i; T.tool = "paint"; T.form = null; armBrush(); drawRight(); } },
      h("img", { src: l.texture ? `/tex/${encodeURIComponent(l.texture + "_Alb.png")}?max=128` : (() => { const m = st.project.materials.find((x) => x.id === l.material); return m?.pattern === "image" ? "/project/" + m.image : `/api/pattern?name=${m?.pattern ?? "flat"}&color=${encodeURIComponent(m?.color ?? "#777")}`; })(), style: "width:34px;height:34px;object-fit:cover;border-radius:3px;background:var(--field)", onerror: (e) => { e.target.onerror = null; e.target.title = "Not read out of the game yet"; e.target.src = "/api/pattern?name=flat&color=" + encodeURIComponent(FEEL[l.physics] ?? "#77776a"); } }),
      h("div", { style: "flex:1;min-width:0" }, h("div.t", { style: "overflow:hidden;text-overflow:ellipsis;white-space:nowrap" }, l.name), h("div.dim.small", {}, `${l.physics}, repeats every ${l.tile} m`)),
      h("button.quiet.small", { onclick: (e) => { e.stopPropagation(); texturePick("", (a) => lay({ index: i, ...a })); } }, "Change"))),
      h("div.bar", { style: "margin:6px 0 0" }, h("button", { disabled: t.layers.length >= 8 || T.busy, onclick: () => texturePick("", (a) => lay(a)) }, "Add a layer"), t.layers.length > 1 && h("button", { disabled: T.busy, onclick: () => { lay({ index: T.layer, remove: true }); T.layer = 0; } }, "Remove"))),
      t.layers[T.layer] && [field("Feels like", pickOne(caps?.physicsMaterials ?? [], t.layers[T.layer].physics, (v) => lay({ index: T.layer, physics: v }))), field("Repeats, m", num(t.layers[T.layer].tile, (v) => lay({ index: T.layer, tile: v }))), field("Plants", pickOne(["none", "meadow", "flowers", "woods", "canyon", "desert", "snow"], t.layers[T.layer].plants || "none", (v) => lay({ index: T.layer, plants: v }))), field("Small stones", pickOne(["none", "field", "path", "canyon", "sand", "snow"], t.layers[T.layer].stones || "none", (v) => lay({ index: T.layer, stones: v }))), field("Grass", pickOne(["none", "green", "fresh", "half-fresh", "half-withered", "mostly-withered", "withered", "icy", "desert", "mountain"], t.layers[T.layer].grass || "none", (v) => lay({ index: T.layer, grass: v }))), t.layers[T.layer].grass && field("Grass length, m", num(t.layers[T.layer].grassLength || 0.28, (v) => lay({ index: T.layer, grassLength: v })))],
      h("div.dim.small", { style: "margin:8px 0 3px" }, "Cover all ground between two slopes, in degrees"),
      h("div", { style: "display:grid;grid-template-columns:1fr 1fr auto;gap:5px" }, num(T.slope[0], (v) => { T.slope[0] = v; }), num(T.slope[1], (v) => { T.slope[1] = v; }), h("button", { disabled: T.busy, onclick: () => busy(() => run("terrain_fill", { terrain: o.id, layer: T.layer, minSlope: T.slope[0], maxSlope: T.slope[1] })) }, "Cover"))),
    sect("Land forms", h("div", { style: "display:grid;grid-template-columns:repeat(4,1fr);gap:4px;margin-bottom:7px" }, Object.keys(FORMS).map((f) => h("button" + (T.form === f ? ".on" : ""), { style: "padding:4px 2px", onclick: () => { T.form = T.form === f ? null : f; T.points = []; armBrush(); drawRight(); } }, f[0].toUpperCase() + f.slice(1)))),
      T.form && [T.form !== "erode" && slide(["crater", "lake", "valley", "river"].includes(T.form) ? "Depth, m" : "Height, m", T.fh, 0.5, 60, 0.5, (v) => { T.fh = v; }), T.form !== "erode" && slide(FORMS[T.form] === "line" ? "Half width" : "Reach, m", T.fr, 2, 120, 1, (v) => { T.fr = v; }), slide("Rugged", T.rough, 0, 1, 0.05, (v) => { T.rough = v; }), field("Variation", num(T.seed, (v) => { T.seed = v; })),
        FORMS[T.form] === "all" ? h("button", { disabled: T.busy, onclick: () => form({}) }, "Apply to all the ground") : FORMS[T.form] === "at" ? h("div.dim.small", {}, "Click the ground where it goes.") : [h("div.dim.small", {}, T.points.length < 2 ? "Click points along its way." : `${T.points.length} points`), h("div.bar", { style: "margin:5px 0 0" }, h("button", { disabled: T.points.length < 2 || T.busy, onclick: () => form({ points: T.points.map((p) => [p[0], p[2]]) }).then(() => { T.points = []; armBrush(); drawRight(); }) }, "Make it"), T.points.length > 0 && h("button.quiet", { onclick: () => { T.points = []; armBrush(); drawRight(); } }, "Start again"))]]),
    sect("Plants and rocks", field("Actors", h("input", { value: T.plants, title: "The game's actors, by name, with commas between", onchange: (e) => { T.plants = e.target.value; } })), field("How many", num(T.count, (v) => { T.count = v; })), field("Apart, m", num(T.gap, (v) => { T.gap = v; })),
      h("button", { disabled: T.busy, onclick: () => busy(async () => { const actors = T.plants.split(",").map((x) => x.trim()).filter(Boolean); const r = await run("terrain_scatter", { terrain: o.id, actors, count: T.count, spacing: T.gap, maxSlope: 30, trunk: 0.8, seed: T.seed++ }); if (r) { toast(`${r.planted} planted.`); op("asset_preview", { actors, wait: 1 }, true).catch(() => {}); } }) }, "Plant on gentle ground"),
      h("button", { style: "margin-left:6px", disabled: T.busy, title: "After reshaping: every object over the terrain stands on it again", onclick: () => busy(() => run("terrain_settle", { terrain: o.id })) }, "Set all down")),
    sect("Water", field("Height", num(+(o.position[1] + (T.water ?? 0)).toFixed(2), (v) => { T.water = v - o.position[1]; })), h("button", { disabled: T.busy, onclick: () => busy(() => run("terrain_water", { position: [o.position[0], o.position[1] + (T.water ?? 0), o.position[2]], size: [t.cells[0] * t.cell - 1, t.cells[1] * t.cell - 1] })) }, "Lay water at that height"), h("div.dim.small", { style: "margin-top:4px" }, "The game's own water surface. Link wades: swimming is not possible in it yet.")),
    sect("Size and quality", field("Width, m", num(t.cells[0] * t.cell, (v) => upd({ size: [v, t.cells[1] * t.cell] }))), field("Length, m", num(t.cells[1] * t.cell, (v) => upd({ size: [t.cells[0] * t.cell, v] }))), field("Grid, m", num(t.cell, (v) => upd({ cell: v }))),
      field("Textures", pickOne(["512", "1024", "2048"], String(t.detail), (v) => upd({ detail: +v }), { 512: "Light", 1024: "Good", 2048: "Fine" })), field("Collision", pickOne(["mesh", "solids", "boxes", "none"], t.solid, (v) => upd({ solid: v }), { mesh: "Exact mesh", solids: "Sloped solids", boxes: "Boxes", none: "None" })),
      h("div.bar", { style: "margin:7px 0 0" }, h("button", { onclick: () => heightsIn(o) }, "Import heights…"), h("button", { onclick: () => run("terrain_export", { terrain: o.id }).then((r) => r && toast("Saved as " + r.file, "", 12000)) }, "Export heights"))),
  ];
}
function heightsIn(o) {
  const f = h("input", { type: "file", accept: ".png" }), lo = h("input", { type: "number", value: 0 }), hi = h("input", { type: "number", value: 30 });
  dialog("Import heights", "A greyscale picture: black is the lowest ground, white the highest.", [field("Picture", f), field("Black, m", lo), field("White, m", hi)], "Import", async () => {
    if (!f.files[0]) return false;
    const r = await (await fetch("/api/upload/" + encodeURIComponent(f.files[0].name), { method: "POST", body: f.files[0] })).json();
    return r.file ? !!(await run("terrain_import", { terrain: o.id, file: r.file, low: +lo.value, high: +hi.value })) : false;
  });
}

function drawRight() {
  const r = $("#right"), s = scene();
  if (space3 === "terrain") {
    if (r.contains(document.activeElement) && document.activeElement.matches("input[type=range]")) return;
    const top = r.scrollTop;
    put(r, terrainPanel()); r.scrollTop = top;
    return;
  }
  if (r.contains(document.activeElement) && document.activeElement.matches("input:not([type=checkbox]):not([type=range]),textarea") && document.activeElement.dataset.dirty) return;
  if (!s) return put(r, sect(null, h("div.dim", {}, "Nothing is open.")));
  const os = only("o").map(obj).filter(Boolean), ps = only("p");
  if (os.length === 1 && os[0].kind === "terrain") return put(r, h("div.sect", {}, h("div.head", {}, tag("terrain"), h("input", { value: os[0].name, onchange: (e) => run("object_update", { ids: [os[0].id], name: e.target.value }) }))), sect("Position", v3(os[0].position, (v) => run("object_update", { ids: [os[0].id], position: v }))), sect(null, h("button.go", { onclick: () => { ground = os[0].id; setSpace3("terrain"); } }, "Shape and paint it"), " ", h("button", { onclick: remove }, "Delete")));
  if (os.length === 1) return put(r, objectPanel(os[0]));
  if (sel.length > 1) {
    const ids = os.map((o) => o.id);
    return put(r, sect(`${sel.length} selected`, h("div.dim", {}, "Drag the gizmo to move them together."), ids.length ? [
      field("Material", pickOne(["", ...st.project.materials.map((m) => m.id)], "", (v) => v && run("object_update", { ids: os.filter((o) => o.kind === "shape" || o.kind === "mesh").map((o) => o.id), material: v }), { "": "—" })),
      h("div.bar", { style: "margin-top:8px" }, h("button", { onclick: duplicate }, "Duplicate"), h("button", { onclick: remove }, "Delete"))] : ps.length ? h("div.bar", { style: "margin-top:8px" }, h("button", { onclick: duplicate }, "Place others like them"), h("button", { onclick: remove }, "Take them away")) : null));
  }
  if (ps.length === 1) return put(r, placementPanel(ps[0]));
  put(r, scenePanel(s));
}
function objectPanel(o) {
  const set = (a) => run("object_update", { ids: [o.id], ...a }), P = caps?.physicsMaterials ?? [];
  const solid = o.kind === "shape" || o.kind === "mesh";
  return [
    h("div.sect", {}, h("div.head", {}, tag(o.kind), h("input", { value: o.name, onchange: (e) => set({ name: e.target.value }) })),
      field("Room", pickOne(["", ...scene().rooms.map((r) => r.id)], o.room ?? "", (v) => set({ room: v }), { "": "None", ...Object.fromEntries(scene().rooms.map((r) => [r.id, r.name])) })),
      h("div.small", {}, h("label", {}, h("input", { type: "checkbox", checked: o.locked, onchange: (e) => set({ locked: e.target.checked }) }), " Locked"))),
    sect("Transform", field("Position", v3(o.position, (v) => set({ position: v }))), field("Rotation", v3(o.rotation, (v) => set({ rotation: v }))), field("Scale", v3(o.scale, (v) => set({ scale: v }))),
      o.kind !== "actor" && o.kind !== "mesh" && field("Size, metres", v3(o.size, (v) => set({ size: v })))),
    o.kind === "actor" && sect("Actor", h("div.mono", {}, o.actor),
      field("Layer", pickOne(["dynamic", "static"], o.layer, (v) => set({ layer: v }))), field("Seen farther", num(o.createRange ?? 0, (v) => set({ createRange: v }), { min: 0, max: 2000, title: "Metres farther than usual that it is made" })),
      h("div.dim.small", { style: "margin:6px 0 3px" }, "Parameters: the placement's own, by the game's keys"), json(o.params, (v) => set({ params: v }))),
    solid && sect("Surface", o.kind === "shape" && field("Shape", pickOne(["box", "plane", "wedge", "stairs", "cylinder", "cone", "sphere"], o.shape, (v) => set({ shape: v }))),
      field("Material", pickOne([...(o.kind === "mesh" ? [""] : []), ...st.project.materials.map((m) => m.id)], o.material ?? "", (v) => set({ material: v }), { "": "The model's own", ...Object.fromEntries(st.project.materials.map((m) => [m.id, m.name])) }))),
    o.kind === "mesh" && (() => { const m = st.project.meshes.find((x) => x.id === o.mesh); return m?.origin && !m.origin.solid && sect("From " + m.source, h("button", { onclick: () => { mm3.show(m.origin.import); tab = "majora"; drawTabs(); drawPanel(); } }, "Change its textures")); })(),
    (solid || o.kind === "collision") && sect("Collision", solid && field("Solid", pickOne(["auto", "box", "custom", "none"], o.collision, (v) => { view.setShow("collision", true); drawOverlay(); set({ collision: v, ...(v === "custom" && !o.colliders ? { colliders: [{ position: [0, 0.5, 0], rotation: [0, 0, 0], size: [1, 1, 1] }] } : {}) }); }, { auto: "Follows its shape", box: "One box", custom: "Boxes of my own", none: "None" })),
      o.collision !== "none" && field("Feels like", pickOne(P, o.physics, (v) => set({ physics: v }))),
      o.kind === "mesh" && o.collision === "auto" && h("button", { onclick: () => run("collision_generate", { mesh: o.mesh }).then((r) => { if (r) { view.setShow("collision", true); drawOverlay(); toast(`${r.boxes} boxes follow the model.`); } }) }, "Work out boxes from the model"),
      o.collision === "custom" && [(o.colliders ?? []).map((c, i) => { const ch = (k) => (v) => { const l = structuredClone(o.colliders); l[i][k] = v; set({ colliders: l }); }; return h("div", { style: "border-top:1px solid var(--line);padding-top:5px;margin-top:6px" }, h("div.head", { style: "display:flex;justify-content:space-between" }, h("span.dim.small", {}, `Box ${i + 1}`), h("button.quiet.small", { onclick: () => set({ colliders: o.colliders.filter((_, k) => k !== i) }) }, "Remove")), field("Centre", v3(c.position, ch("position"))), field("Rotation", v3(c.rotation, ch("rotation"))), field("Size", v3(c.size, ch("size")))); }),
        h("button", { style: "margin-top:7px", onclick: () => set({ colliders: [...(o.colliders ?? []), { position: [0, 0.5, 0], rotation: [0, 0, 0], size: [1, 1, 1] }] }) }, "Add a box")]),
    o.kind === "warp" && sect("Leads to", field("Scene", pickOne(["", ...st.scenes.map((c) => c.id)], o.warp.scene ?? "", (v) => v && set({ warp: { scene: v } }), { "": "—", ...Object.fromEntries(st.scenes.map((c) => [c.id, c.name])) })), field("Or a map", choose("maps", o.warp.map, (v) => set({ warp: { map: v } }))),
      o.warp.scene ? field("Arrives at", pickOne(["", ...arrivals(o.warp.scene).map((x) => x.id)], o.warp.arrival ?? "", (v) => set({ warp: { scene: o.warp.scene, ...(v ? { arrival: v } : {}) } }), { "": "Its spawn", ...Object.fromEntries(arrivals(o.warp.scene).map((x) => [x.id, x.name])) }))
        : field("Arrives at", startPick(o, set))),
    o.kind === "arrival" && sect("Arrival", h("div.dim.small", {}, scene().zone ? "A door in another scene can lead here. Link faces the way its arrow does." : "Doors lead to arrivals only in an area of its own.")),
    sect(null, h("div.bar", { style: "margin:0" }, h("button", { onclick: () => view.frameKeys(sel) }, "Look at it"), h("button", { onclick: duplicate }, "Duplicate"), h("button", { onclick: remove }, "Delete"))),
  ];
}
function placementPanel(id) {
  const e = view.placed?.get(id), o = scene().overrides[id];
  if (!e) return sect("The game's placement", h("div.mono", {}, id), h("button", { onclick: () => run("placement_restore", { ids: [id] }) }, "Give it back"));
  const n = view.placementNow(e.p), set = (a) => run("placement_change", { ids: [id], ...a });
  return [
    h("div.sect", {}, h("div.head", {}, tag("placement"), h("h3.sel", {}, e.p.actor)), h("div.dim.small", {}, "Placed by the game. A change here is made by your mod; the game's files stay as they are."), h("div.mono.dim", {}, id + " · " + e.p.layer)),
    sect("Transform", field("Position", v3(n.position, (v) => set({ position: v }))), field("Rotation", v3(n.rotation, (v) => set({ rotation: v }))), field("Scale", v3(n.scale, (v) => set({ scale: v })))),
    sect("Changes", field("Replace with", choose("actors", o?.replace, (v) => set({ replace: v }), { placeholder: "An actor" })),
      h("div.dim.small", { style: "margin:6px 0 3px" }, "Parameters to change (keys it has)"), json(o?.params, (v) => set({ params: v })),
      h("div.bar", { style: "margin:8px 0 0" }, h("button", { onclick: () => set({ remove: !o?.removed }) }, o?.removed ? "Put it back" : "Take it away"), o && h("button", { onclick: () => run("placement_restore", { ids: [id] }) }, "As the game has it"))),
    sect(null, h("button", { onclick: () => run("object_create", { kind: "actor", actor: e.p.actor, position: [n.position[0] + 1, n.position[1], n.position[2]], rotation: n.rotation, layer: e.p.layer }).then((x) => x && pick(["o:" + x.id])) }, "Place another like it")),
  ];
}
const starts = new Map();
/** The start places of one of the game's maps, read once. */
function startPick(o, set) {
  const m = o.warp.map;
  if (!m) return h("span");
  if (!starts.has(m)) { starts.set(m, []); run("map_arrivals", { map: m }, true).then((r) => { starts.set(m, (r?.arrivals ?? []).map((a) => a.name).filter(Boolean)); drawRight(); }); }
  return pickOne(["", ...starts.get(m)], o.warp.arrival ?? "", (v) => set({ warp: { map: m, ...(v ? { arrival: v } : {}) } }), { "": "The map's own entrance" });
}
const FOG = [["fog_preset", "Preset", 0, 5, 1, "0 the game's, 4 clear, 5 custom"], ["fog_ground_near_density", "Ground, near", -10, 2000, 10], ["fog_ground_far_density", "Ground, far", -10, 2000, 10], ["fog_ground_scattering_percent", "Ground, glow", -10, 500, 10], ["fog_sky_near_density", "Sky, near", -10, 2000, 10], ["fog_sky_far_density", "Sky, far", -10, 2000, 10], ["picture_brightness", "Brightness", -100, 100, 1], ["picture_saturation", "Saturation", 0, 200, 1]];
function scenePanel(s) {
  const set = (a) => run("scene_update", a), e = s.environment ?? {}, env = (a) => run("environment_set", a);
  const slider = ([k, t, lo, hi, step, tip]) => {
    const v = e.settings?.[k], out = h("span.mono.dim", {}, v ?? "—");
    return field(t, h("div", { style: "display:grid;grid-template-columns:1fr 42px 18px;gap:5px;align-items:center", title: tip }, h("input", { type: "range", min: lo, max: hi, step, value: v ?? lo, oninput: (x) => { out.textContent = x.target.value; }, onchange: (x) => env({ settings: { [k]: +x.target.value } }) }), out, v != null ? h("button.quiet.small", { title: "Leave it to the game", onclick: () => env({ clear: [k] }) }, "✕") : h("span")));
  };
  return [
    h("div.sect", {}, h("div.head", {}, h("h3", {}, "Scene")), field("Name", h("input", { value: s.name, onchange: (x) => set({ name: x.target.value }) })), s.zone ? [field("Its own map", h("div.mono.small", {}, s.map)), field("Looks like", choose("maps", s.zone.like, (v) => run("zone_update", { like: v }))), field("Reaches, metres", num(s.zone.reach, (v) => run("zone_update", { reach: v })))]
        : [field("Host map", h("div.mono", {}, s.map)), caps?.newMaps && h("button", { style: "margin:2px 0 7px", title: "Moves everything this scene adds into a new map, out of the game's", onclick: async () => { const n = Object.keys(s.overrides ?? {}).length; if (!n || confirm(`${n} changes to the game's own objects are let go. Undo brings them back.`)) run("zone_from_scene", { dropChanges: n > 0 }); } }, "Give it a map of its own")],
      h("div.small", {}, h("label", {}, h("input", { type: "checkbox", checked: s.enabled, onchange: (x) => set({ enabled: x.target.checked }) }), " Built into the mod")),
      field("Notes", h("textarea", { rows: 2, value: s.notes ?? "", onchange: (x) => set({ notes: x.target.value }) })),
      h("div.bar", { style: "margin:8px 0 0" }, h("button", { onclick: () => { const n = prompt("The copy's name", s.name + " copy"); if (n) run("scene_duplicate", { name: n }).then((r) => r && toast(r.note)); } }, "Duplicate"), h("button", { onclick: () => confirm(`Delete the scene ${s.name}? Undo brings it back.`) && run("scene_delete", { scene: s.id, confirm: true }) }, "Delete"), st.project.startScene !== s.id && h("button", { onclick: () => set({ start: true }) }, "Make it the start"))),
    sect("Spawn", h("div.dim.small", {}, "Where a playtest and a warp put Link."), s.spawn.set ? [field("Position", v3(s.spawn.position, (v) => set({ spawn: v }))), field("Facing", num(s.spawn.yaw, (v) => set({ yaw: v }))), h("button", { onclick: () => set({ clearSpawn: true }) }, "Use the map's entrance")] : h("button", { style: "margin-top:6px", onclick: () => set({ spawn: view.middle(), yaw: 0 }) }, "Set it at the view's middle")),
    sect("Atmosphere", h("div.dim.small", {}, "Applied to the running game in playtests, not part of an exported mod. Lighting a mod ships is changed under Game data."),
      field("Hour", h("div", { style: "display:grid;grid-template-columns:1fr 42px 18px;gap:5px;align-items:center" }, h("input", { type: "range", min: 0, max: 23, value: e.hour ?? 12, oninput: (x) => view.setHour(+x.target.value), onchange: (x) => env({ hour: +x.target.value }) }), h("span.mono.dim", {}, e.hour != null ? e.hour + ":00" : "—"), e.hour != null ? h("button.quiet.small", { onclick: () => env({ hour: -1 }) }, "✕") : h("span"))),
      h("div.small", {}, h("label", {}, h("input", { type: "checkbox", checked: e.freezeTime, onchange: (x) => env({ freezeTime: x.target.checked }) }), " Time stands still")), FOG.map(slider)),
  ];
}

async function duplicate() {
  const ids = only("o"), ps = only("p").slice(0, 50), made = [];
  for (const id of ps) { // (another of the game's own, beside it)
    const p = view.placed.get(id).p, n = view.placementNow(p);
    const r = await run("object_create", { kind: "actor", actor: p.actor, position: [n.position[0] + 1, n.position[1], n.position[2]], rotation: n.rotation, scale: n.scale, layer: p.layer });
    if (r) made.push("o:" + r.id);
  }
  if (made.length) pick(made);
  if (!ids.length) return;
  const r = await run("object_duplicate", { ids, offset: [1, 0, 0] }); if (r) pick(r.made.map((o) => "o:" + o.id)); }
async function remove() {
  const ids = only("o"), ps = only("p");
  if (ids.length > 10 && !confirm(`Delete ${ids.length} objects?`)) return;
  if (ids.length) await run("object_delete", { ids, confirm: true });
  if (ps.length) await run("placement_change", { ids: ps, remove: true });
  pick([]);
}

// ---- the viewport's own ----
function drawOverlay() {
  const s = scene(), j = s && jobs.get("map:" + s.map), t = (k, l) => h("button" + (view.show[k] ? ".on" : ""), { onclick: () => { view.setShow(k, !view.show[k]); drawOverlay(); } }, l);
  put($("#overlay"), s && h("div.row", {}, t("host", "Game map"), t("markers", "Markers"), t("standins", "Hidden shapes"), t("collision", "Collision"), t("grid", "Grid"), space3 === "terrain" && h("button" + (T.steep ? ".on" : ""), { title: "Marks ground steeper than 45 degrees red", onclick: () => { T.steep = !T.steep; for (const o of terrains()) { const g = view.ground(o.id); if (g) g.steep.value = T.steep ? 0.7071 : 0; } drawOverlay(); } }, "Steep"), h("button", { title: "Textures, plain grey or wires", onclick: () => { const l = ["material", "grey", "wire"]; view.setLook(l[(l.indexOf(view.lookAs ?? "material") + 1) % 3]); drawOverlay(); } }, { material: "Textured", grey: "Grey", wire: "Wires" }[view.lookAs ?? "material"]), h("button", { onclick: () => view.frameScene(), title: "Frame the scene (Home)" }, "Frame")),
    s && mapNote === "none" && engine?.ready && h("div.chip", {}, h("b", {}, s.map), " is not read out of your game yet. ", h("button", { onclick: exportMap }, "Read it"), h("div.small", {}, "Once for each map. A large one takes minutes.")),
    s && mapNote === "busy" && h("div.chip", {}, h("b", {}, "Reading " + s.map), " ", j?.line ?? ""),
    loadingN > 0 && h("div.chip", {}, `Loading ${loadingN} models`));
}

// ---- the bottom panel ----
const TABS = [["assets", "Game assets"], ["models", "My models"], ["majora", "Majora 3D"], ["materials", "Materials"], ["map", "Map"], ["inventory", "Inventory"], ["songs", "Songs"], ["music", "Music"], ["cutscenes", "Cutscenes"], ["events", "Events"], ["title", "Title"], ["interface", "Interface"], ["scripts", "Scripts"], ["data", "Game data"], ["output", "Problems"], ["agents", "AI agents"]];
function drawTabs() { put($("#tabs"), TABS.map(([k, t]) => h("button" + (tab === k ? ".on" : ""), { onclick: () => { if (k !== "cutscenes") cine.off(); if (k !== "music") tunes.stop(); tab = k; drawTabs(); drawPanel(); } }, t))); }
const q = { type: "actors", match: "", category: "", offset: 0 };
let page = null, searching = 0;
async function search() {
  const n = ++searching;
  page = null; drawPanel();
  const r = await op("asset_search", { ...q, limit: 120 }, true).catch((e) => ({ error: e.message, items: [] }));
  if (n === searching) { page = r; if (tab === "assets") drawPanel(); }
}
async function place(actor, at) { if (!scene()) return toast("Open a scene first.", "warn"); const o = await run("object_create", { kind: "actor", actor, position: at ?? view.middle() }); if (o) pick(["o:" + o.id]); }
const panels = {
  assets() {
    if (!engine?.ready) return h("div.bad.sel", {}, engine?.problem ?? "Looking for Longshot…");
    const t = h("select", { onchange: (e) => { q.type = e.target.value; q.category = ""; q.offset = 0; search(); } }, ["actors", "models", "textures", "maps", "sounds", "items", "messages", "tables"].map((x) => h("option", { value: x, selected: x === q.type }, x[0].toUpperCase() + x.slice(1))));
    let wait;
    const f = h("input", { id: "assetq", placeholder: "Search by name, or a pattern: Enemy_*", value: q.match, oninput: (e) => { q.match = e.target.value; q.offset = 0; clearTimeout(wait); wait = setTimeout(search, 250); } });
    const cats = Object.entries(page?.categories ?? {}).sort((a, b) => b[1] - a[1]);
    return [h("div.bar", {}, t, f, cats.length > 1 || q.category ? h("select", { onchange: (e) => { q.category = e.target.value; q.offset = 0; search(); } }, h("option", { value: "" }, "All kinds"), cats.map(([c, n]) => h("option", { value: c, selected: c === q.category }, `${c} (${n})`))) : null,
      page && h("span.dim", {}, `${page.total ?? 0} found`), page && page.offset > 0 && h("button", { onclick: () => { q.offset -= 120; search(); } }, "Back"), page && page.offset + page.items.length < page.total && h("button", { onclick: () => { q.offset += 120; search(); } }, "More")),
      !page ? h("div.dim", {}, "Reading your game. The first time takes a while.") : page.error ? h("div.bad.sel", {}, page.error) : h("div.grid", {}, page.items.map((i) => h("div.card", { draggable: q.type === "actors", title: i.name, ondragstart: (e) => e.dataTransfer.setData("text/actor", i.name), ondblclick: () => q.type === "actors" && place(i.name) },
        h("div.t", {}, i.displayName ?? i.name), h("div.t.dim.small", {}, i.displayName ? i.name : i.model ?? i.folder ?? i.file ?? "\u00a0"))))];
  },
  models() {
    if (!st.project) return h("div.dim", {}, "Open a project first.");
    const f = h("input", { type: "file", accept: ".glb,.gltf", hidden: true, onchange: async () => {
      const x = f.files[0]; if (!x) return;
      const u = await (await fetch("/api/upload/" + encodeURIComponent(x.name), { method: "POST", body: x })).json();
      if (u.error) return toast(u.error.message, "bad");
      toast("Importing " + x.name);
      const m = await run("asset_import", { file: u.file, name: x.name.replace(/\.[^.]+$/, ""), generateCollision: true });
      if (m) { toast(`${m.name}: ${m.triangles} triangles, ${m.size.map((v) => v.toFixed(1)).join(" × ")} m`); drawPanel(); }
    } });
    return [h("div.bar", {}, h("button.on", { onclick: () => f.click(), disabled: !engine?.ready }, "Import a .glb"), f, h("span.dim", {}, "From Blender or any tool that writes glTF. Drag one into the scene.")),
      h("div.grid", {}, st.project.meshes.filter((m) => !m.origin || st.project.imports?.find((x) => x.id === m.origin.import)?.kind === "model").map((m) => h("div.card", { draggable: true, ondragstart: (e) => e.dataTransfer.setData("text/mesh", m.id), ondblclick: async () => { const o = await run("object_create", { kind: "mesh", mesh: m.id, position: view.middle() }); if (o) pick(["o:" + o.id]); } }, h("div.t", {}, m.name), h("div.t.dim.small", {}, `${m.triangles} triangles · ${m.colliders?.length ?? 1} boxes`))))];
  },
  materials() {
    if (!st.project) return h("div.dim", {}, "Open a project first.");
    const m = st.project.materials.find((x) => x.id === chosenMat) ?? st.project.materials[0], set = (a) => run("material_update", { id: m.id, ...a });
    const ids = only("o").map(obj).filter((o) => o && (o.kind === "shape" || o.kind === "mesh")).map((o) => o.id);
    const img = (x) => x.pattern === "image" ? "/project/" + x.image : x.pattern === "game" ? "/tex/" + encodeURIComponent(x.texture + "_Alb.png") + "?max=256" : `/api/pattern?name=${x.pattern}&color=${encodeURIComponent(x.color)}`;
    return h("div", { style: "display:grid;grid-template-columns:minmax(0,1fr) 270px;gap:14px" }, h("div", {}, h("div.bar", {}, h("button", { onclick: async () => { const x = await run("material_create", { name: "New material", pattern: "plaster", color: "#c8c0b0" }); if (x) { chosenMat = x.id; drawPanel(); } } }, "New"), ids.length > 0 && m && h("button.on", { onclick: () => run("object_update", { ids, material: m.id }) }, `Give ${m.name} to the selection`)),
      h("div.mats", {}, st.project.materials.map((x) => h("div.mat" + (x === m ? ".on" : ""), { onclick: () => { chosenMat = x.id; drawPanel(); } }, h("img", { src: img(x), alt: "" }), h("div", {}, x.name))))),
      m && h("div", {}, field("Name", h("input", { value: m.name, onchange: (e) => set({ name: e.target.value }) })), field("Pattern", pickOne(["flat", "brick", "cobble", "planks", "grass", "dirt", "sand", "plaster", "tiles", "metal", ...(m.image ? ["image"] : [])], m.pattern, (v) => set({ pattern: v }))), field("Colour", h("input", { type: "color", value: m.color, onchange: (e) => set({ color: e.target.value }) })), field("Roughness", num(m.roughness, (v) => set({ roughness: v }), { min: 0, max: 1, step: 0.05 })), field("Metal", num(m.metallic, (v) => set({ metallic: v }), { min: 0, max: 1, step: 0.05 })), field("Repeats every", num(m.tileSize, (v) => set({ tileSize: v }), { min: 0.1, max: 100, title: "Metres" })), h("button", { onclick: () => run("material_delete", { id: m.id }) }, "Delete")));
  },
  data() {
    if (!engine?.ready) return h("div.bad.sel", {}, engine?.problem ?? "");
    const f = h("input", { value: dataQ, placeholder: "Part of a path: Light, Fog, Env, Banc/…", onkeydown: async (e) => { if (e.key !== "Enter") return; dataQ = f.value; dataL = null; drawPanel(); dataL = await run("data_files", { contains: dataQ, limit: 400 }) ?? { files: [], total: 0 }; drawPanel(); } });
    return h("div", { style: "display:grid;grid-template-columns:330px minmax(0,1fr);gap:12px;height:100%" }, h("div", { style: "overflow:auto" }, h("div.bar", {}, f), dataL ? h("div.list", { style: "max-height:none" }, dataL.files.map((x) => h("div.mono" + (x === dataF ? ".on" : ""), { onclick: async () => { dataF = x; dataV = "Reading…"; drawPanel(); const r = await op("data_read", { file: x }, true).catch((e) => ({ value: e.message })); dataV = JSON.stringify(r.value, null, 1); drawPanel(); } }, x)), dataL.total > dataL.files.length && h("div.dim", {}, `${dataL.total - dataL.files.length} more`)) : h("div.dim", {}, "Search the game's own data files, then change values in your mod. Press Enter to search."),
      st.project?.dataPatches.length ? h("div", {}, h("h3", {}, "Your changes"), st.project.dataPatches.map((d) => h("div.small", {}, h("span.mono", {}, d.target.split("/").pop()), ` ${d.ops.length} `, h("button.quiet.small", { onclick: () => run("data_patch_remove", { id: d.id }).then(() => setTimeout(drawPanel, 200)) }, "✕")))) : null),
      h("div", { style: "overflow:auto" }, dataF && [h("div.bar", {}, h("span.mono", {}, dataF), st.project && h("button", { onclick: patchDialog }, "Change a value")), h("pre", {}, dataV.slice(0, 60000))]));
  },
  output() {
    const l = h("pre", {}, "…");
    op("game_log", { lines: 200 }, true).then((r) => { l.textContent = r.lines.join("\n") || "No playtest has run yet."; $("#panel").scrollTop = 1e6; }).catch(() => { l.textContent = ""; });
    return [problems.length ? h("div", { style: "margin-bottom:10px" }, problems.map((p) => h("div.sel." + (p.severity === "error" ? "bad" : "warn"), { onclick: () => p.object && obj(p.object) && pick(["o:" + p.object]) }, (p.severity === "error" ? "Error: " : "Warning: ") + p.message))) : report ? h("div.ok", { style: "margin-bottom:8px" }, "The last build has no problems.") : null, h("div.bar", {}, h("h3", {}, "Game log"), h("button.quiet", { onclick: drawPanel }, "Refresh"), h("button.quiet", { disabled: !scene(), onclick: async () => { const r = await run("scene_validate", {}); if (r) { problems = r.problems; report = r; drawPanel(); } } }, "Check this scene")), l];
  },
  agents() {
    const url = location.origin + "/mcp", exe = (engine?.paths?.studio ?? "C:\\…\\OOT Studio.exe"), conf = JSON.stringify({ mcpServers: { "oot-studio": { command: exe, args: ["--mcp"] } } }, null, 2);
    const copy = (t) => h("button", { onclick: () => navigator.clipboard.writeText(t).then(() => toast("Copied.")) }, "Copy");
    return h("div", { style: "display:grid;grid-template-columns:minmax(0,1fr) minmax(0,1fr);gap:18px" }, h("div", {}, h("h3", {}, "Connect an agent"), h("p.dim", { style: "margin:4px 0" }, "Agents use the same operations as this window, on the same open project. Their changes show here as they are made, and undo takes them back."), h("div.bar", {}, h("span.mono", {}, url), copy(url)), h("div.dim.small", {}, "For Claude Desktop, in claude_desktop_config.json:"), h("pre", { style: "background:var(--field);padding:7px;border-radius:5px;margin:5px 0" }, conf), copy(conf)),
      h("div", {}, h("h3", {}, "Activity"), agents.length ? [...agents].reverse().slice(0, 120).map((a) => h("div.small", {}, h("span.dim.mono", {}, a.at.toLocaleTimeString() + " "), a.by + ": ", h("span" + (a.ok ? a.change ? ".ok" : "" : ".bad"), {}, a.text))) : h("div.dim", {}, "No agent has called yet.")));
  },
};
Object.assign(panels, extras({ h, field, num, pickOne, op, run, toast, scene, state: () => st, redraw: () => (tab === "map" || tab === "songs" || tab === "scripts" || tab === "inventory") && drawPanel(), choose, playing: () => !!play.live && String(play.phase).startsWith("in scene") }))
const env = { h, field, num, v3, pickOne, choose, menu, op, run, toast, scene, refresh, state: () => st, view: () => view, tab: () => tab, redraw: () => drawPanel(), pick: (l) => pick(l), selected: () => only("o"), chosen: () => obj(only("o")[0]), playing: () => !!play.live && String(play.phase).startsWith("in scene"), running: () => !!play.playing };
const cine = cinema(env); env.cine = cine;
const tale = story(env);
const tunes = musicTab(env);
const mm3 = majora({ ...env, put, texturePick: (q, done) => texturePick(q, done, true) });
Object.assign(panels, { cutscenes: cine.panel, events: tale.events, title: tale.title, interface: interfaceTab(env), majora: mm3.panel, music: tunes.panel });
setInterval(() => { if (tab === "inventory" && !document.hidden && !["INPUT", "TEXTAREA"].includes(document.activeElement?.tagName)) panels.askNow(); }, 4000);
let chosenMat = "", dataQ = "", dataL = null, dataF = "", dataV = "";
function patchDialog() {
  const p = h("input.mono", { placeholder: "Key/0/Key" }), v = h("input.mono", { placeholder: "0.5, true, \"text\" or [1.0, 2.0]" }), o = pickOne(["set", "add", "remove"], "set", () => {});
  dialog("Change a value", dataF, [field("Do", o), field("Path", p), field("Value", v)], "Add to the mod", async () => {
    let x; if (o.value !== "remove") { try { x = JSON.parse(v.value); } catch { toast("The value is JSON: text goes in quotes.", "bad"); return false; } }
    const r = await run("data_patch_add", { target: dataF, ops: [{ op: o.value, path: p.value, ...(o.value === "remove" ? {} : { value: x }) }] });
    if (r) setTimeout(drawPanel, 200);
    return !!r;
  });
}
function drawPanel() {
  const a = document.activeElement?.id === "assetq" ? document.activeElement.selectionStart : null;
  const keep = [...document.querySelectorAll("#panel .scrolls")].map((e) => e.scrollTop), was = drawPanel.tab === tab;
  put($("#panel"), panels[tab]());
  if (was) document.querySelectorAll("#panel .scrolls").forEach((e, i) => { e.scrollTop = keep[i] ?? 0; });
  drawPanel.tab = tab;
  if (a != null) { const f = $("#assetq"); f?.focus(); f?.setSelectionRange(a, a); }
}

function drawStatus() {
  const run = [...jobs.values()].filter((j) => j.state === "running"), last = agents.at(-1), s = scene();
  put($("#status"), h("span", {}, h("span.dot." + (online ? "ok" : "bad")), online ? "Saved" : "The studio's program does not answer"),
    engine && h("span", { title: engine.problem ?? "" }, h("span.dot." + (engine.ready ? "ok" : "bad")), engine.ready ? "Longshot " + (engine.version ?? "") : "Longshot not found"),
    play.playing && h("span", {}, h("span.dot." + (play.live ? "ok" : "busy")), !play.live ? "Game starting" : play.phase && !play.phase.startsWith("in scene") ? "Game: " + play.phase : "Game connected"),
    s && h("span", {}, `${(view.mapData?.placements.length ?? 0).toLocaleString("en")} of the game's objects, ${s.objects.length} added, ${Object.keys(s.overrides).length} changed`), sel.length > 0 && h("span", {}, `${sel.length} selected`),
    run.length > 0 && h("span", {}, h("span.dot.busy"), `${run[0].kind}: ${run[0].line ?? "working"}`),
    last && Date.now() - last.at < 60000 && h("span", { style: "color:var(--sky)" }, `${last.by}: ${last.text}`),
    h("span", { style: "margin-left:auto" }, space3 === "terrain" ? "Left button works the ground · Alt-drag to orbit · right-drag and WASD to fly · [ and ] brush size" : "Drag to orbit · right-drag and WASD to fly · F to look at the selection"));
}

// ---- keys, drops, start ----
addEventListener("keydown", (e) => {
  if (e.target.matches("input,textarea,select") || !$("#modal").hidden) { if (e.key === "Escape") { $("#modal").hidden = true; e.target.blur?.(); } return; }
  const c = e.ctrlKey || e.metaKey, k = e.key.toLowerCase();
  if (c && k === "z") { e.preventDefault(); run(e.shiftKey ? "redo" : "undo"); }
  else if (c && k === "y") { e.preventDefault(); run("redo"); }
  else if (c && k === "d") { e.preventDefault(); duplicate(); }
  else if (c && k === "s") { e.preventDefault(); toast("Saved: every change is, as you make it."); }
  else if (c && k === "a") { e.preventDefault(); pick((scene()?.objects ?? []).filter((o) => !o.locked && !o.hidden).map((o) => "o:" + o.id)); }
  else if (k === "f5") { e.preventDefault(); if (scene() && !play.playing) startPlay(); }
  else if (c || view.flying()) return;
  else if (k === "w") setTool("translate");
  else if (k === "e") setTool("rotate");
  else if (k === "r") setTool("scale");
  else if (k === "f") view.frameKeys(sel);
  else if (k === "home") view.frameScene();
  else if (k === "[" || k === "]") { if (space3 === "terrain") { T.radius = Math.max(1, Math.min(60, +(T.radius * (k === "]" ? 1.2 : 0.83)).toFixed(1))); armBrush(); drawRight(); } }
  else if (k === "escape") { if (space3 === "terrain" && T.form) { T.form = null; T.points = []; armBrush(); drawRight(); } else pick([]); }
  else if (k === "delete" || k === "backspace") remove();
});
addEventListener("input", (e) => { if (e.target.dataset) e.target.dataset.dirty = "1"; });
addEventListener("change", (e) => { if (e.target.dataset) delete e.target.dataset.dirty; }, true);

view = new View($("#gl"), {
  picked: (k, add) => pick(k ? [k] : [], add),
  moved: async (l) => {
    const os = l.filter((x) => x.key[0] === "o").map(({ key, ...r }) => ({ id: key.slice(2), ...r })), p = l.find((x) => x.key[0] === "p");
    if (os.length) await op("object_place", { items: os }).catch(refresh);
    if (p) { const { key, ...r } = p; await op("placement_change", { ids: [key.slice(2)], ...r }).catch(refresh); }
  },
  loading: (n) => { if (n !== loadingN) { loadingN = n; drawOverlay(); } },
  stroked, placed, unread,
  actorModel: (a) => previews[a] ?? view?.mapData?.models[a],
});
view.setSky(theme().sky);
$("#gl").addEventListener("pointerdown", () => cine.leave(), true);
$("#gl").addEventListener("wheel", () => cine.leave(), { capture: true, passive: true });
{ // (the lower panel's height, drawn by its edge)
  const g = $("#grip"), low = (n) => $("#mid").style.setProperty("--low", Math.max(140, Math.min(innerHeight - 260, n)) + "px");
  try { const n = +localStorage.getItem("oot-studio-low"); if (n) low(n); } catch { /* (as it comes) */ }
  g.addEventListener("pointerdown", (e) => { e.preventDefault(); const b = $("#bottom").getBoundingClientRect().bottom; const mv = (m) => low(b - m.clientY), up = (m) => { removeEventListener("pointermove", mv); removeEventListener("pointerup", up); try { localStorage.setItem("oot-studio-low", String(Math.round(b - m.clientY))); } catch { /* (this time only) */ } }; addEventListener("pointermove", mv); addEventListener("pointerup", up); });
}
const vw = $("#view");
vw.addEventListener("dragover", (e) => e.preventDefault());
vw.addEventListener("drop", async (e) => {
  e.preventDefault();
  const at = view.drop(e.clientX, e.clientY), a = e.dataTransfer.getData("text/actor"), m = e.dataTransfer.getData("text/mesh");
  if (a) place(a, at);
  else if (m && scene()) { const o = await run("object_create", { kind: "mesh", mesh: m, position: at }); if (o) pick(["o:" + o.id]); }
});
Object.assign(window, { studio: { view, THREE, state: () => st, op } });
drawTabs(); drawPanel(); connect();
poll().then(() => { drawPanel(); if (engine?.ready) search(); });
setInterval(() => { if (!document.hidden) poll(); }, 2500);
