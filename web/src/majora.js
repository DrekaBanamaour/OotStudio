// Majora's Mask 3D, out of the player's own dump: whole places and models to bring in, and what their textures wear.
import * as THREE from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { OrbitControls } from "three/addons/controls/OrbitControls.js";

const FIND = { wall: "Plaster", "stone wall": "Wall", brick: "Brick", roof: "Roof", wood: "Wood", floor: "Ground", grass: "Grass", moss: "Moss", soil: "Soil", sand: "Sand", rock: "Rock", snow: "Snow", ice: "Ice", metal: "Metal" };
const url = (what, a) => `/api/majora/${what}?` + new URLSearchParams(a);

/** One small drawing place for all the pictures of the list, one at a time. */
function pictures() {
  const kept = new Map(), queue = []; let r = null, busy = false;
  const loader = new GLTFLoader();
  const draw = async (a) => {
    const g = (await loader.loadAsync(url("model", a))).scene;
    r ??= new THREE.WebGLRenderer({ antialias: true, alpha: true, preserveDrawingBuffer: true });
    r.setSize(260, 180, false);
    const s = new THREE.Scene(), cam = new THREE.PerspectiveCamera(32, 260 / 180, 0.001, 5000);
    light(s); s.add(g); aim(cam, g, a.kind === "place" ? 0.75 : 0.25, a.kind === "place" ? 0.95 : 1.25);
    r.render(s, cam);
    const d = r.domElement.toDataURL("image/webp", 0.8);
    drop(g);
    return d;
  };
  const next = async () => {
    if (busy) return; busy = true;
    for (let j; (j = queue.pop());) { if (!j.img.isConnected) { kept.delete(j.key); continue; } try { const d = await draw(j.a); kept.set(j.key, d); j.img.src = d; } catch { j.img.style.opacity = 0.2; } }
    busy = false;
  };
  const seen = new IntersectionObserver((l) => { for (const e of l) if (e.isIntersecting) { seen.unobserve(e.target); const j = e.target.job; if (kept.has(j.key)) e.target.src = kept.get(j.key); else { queue.push(j); next(); } } });
  return (img, a) => { img.job = { img, a, key: a.kind + a.from }; seen.observe(img); return img; };
}
function light(s) {
  s.add(new THREE.HemisphereLight(0xffffff, 0x6b665c, 1.9));
  const d = new THREE.DirectionalLight(0xfff1d8, 1.5); d.position.set(3, 6, 5); s.add(d);
}
function aim(cam, g, up, near) {
  const b = new THREE.Box3().setFromObject(g), m = b.getCenter(new THREE.Vector3()), r = Math.max(0.01, b.getSize(new THREE.Vector3()).length() / 2);
  cam.near = r / 200; cam.far = r * 40; cam.updateProjectionMatrix();
  cam.position.copy(m).add(new THREE.Vector3(0.55, up, 1).normalize().multiplyScalar(r * 2.9 * near)); cam.lookAt(m);
  return { m, r };
}
function drop(g) { g.traverse((o) => { o.geometry?.dispose(); for (const m of [o.material].flat()) if (m) { m.map?.dispose(); m.dispose(); } }); }

export function majora(env) {
  const { h, field, num, pickOne, run, op, toast, state, redraw, put } = env;
  const pic = pictures();
  let src = null, part = "places", places = null, models = null, cats = {}, q = "", cat = "", shown = 60, open = null, info = null, asked = false, busy = "";

  async function load() {
    asked = true;
    src = await op("mm_source", {}, true).catch((e) => ({ ready: false, problem: e.message }));
    if (src.ready) places = (await op("mm_places", {}, true).catch(() => null))?.places ?? [];
    redraw();
  }
  async function list() {
    const r = await op("mm_models", { match: q, category: cat, limit: 2000 }, true).catch((e) => { toast(e.message, "bad"); return { models: [], categories: {} }; });
    if (r.reading) return setTimeout(list, 1500);
    models = r.models; cats = r.categories; redraw();
  }
  async function finish(j, what) { // (a job's end, with its words on the way)
    while (j?.state === "running") { busy = j.log?.at(-1) ?? what; const at = document.querySelector("#majora-busy"); if (at) at.textContent = busy; j = await op("job_status", { id: j.id, wait: 2 }, true).catch((e) => ({ state: "failed", error: { message: e.message } })); }
    busy = "";
    if (j?.state !== "done") { toast(j?.error?.message ?? "It did not finish.", "bad", 12000); return null; }
    return j.result;
  }

  function look(title, sub, a, form, go) {
    const m = document.querySelector("#modal"), c = h("canvas", { style: "width:100%;height:320px;display:block;border-radius:var(--r);background:var(--field)" }), say = h("div.dim.small", { id: "majora-busy", style: "flex:1" }, "Reading it…");
    let r = null, stop = false, g = null, ctl = null;
    const close = () => { stop = true; m.hidden = true; m.replaceChildren(); ctl?.dispose(); if (g) drop(g); r?.dispose(); };
    const yes = h("button.on", { type: "submit" }, "Bring it in");
    put(m, h("form.dlg", { style: "width:min(760px,94vw)", onsubmit: async (e) => { e.preventDefault(); yes.disabled = true; say.textContent = "Starting…"; if (await go()) close(); else { yes.disabled = false; say.textContent = ""; } } }, h("h2", {}, title), h("div.dim", {}, sub), c, form,
      h("div.foot", {}, say, h("button", { type: "button", onclick: async () => { const x = await run("mm_export", a.kind === "place" ? { place: a.from } : { model: a.from }); if (x) toast("Saved as " + x.file, "", 14000); } }, "Save as .glb for Blender"), h("button", { type: "button", onclick: close }, "Close"), yes)));
    m.hidden = false;
    new GLTFLoader().loadAsync(url("model", a)).then((x) => {
      if (stop) return;
      say.textContent = "";
      g = x.scene; r = new THREE.WebGLRenderer({ canvas: c, antialias: true });
      const s = new THREE.Scene(), cam = new THREE.PerspectiveCamera(40, 2, 0.01, 1000); light(s); s.add(g);
      const { m: mid } = aim(cam, g, 0.5, 0.95); ctl = new OrbitControls(cam, c); ctl.target.copy(mid); ctl.autoRotate = a.kind !== "place"; ctl.update(); ctl.addEventListener("start", () => { ctl.autoRotate = false; });
      const loop = () => { if (stop) return; requestAnimationFrame(loop); const w = c.clientWidth, t = c.clientHeight; if (c.width !== w || c.height !== t) { r.setSize(w, t, false); cam.aspect = w / t; cam.updateProjectionMatrix(); } ctl.update(); r.render(s, cam); };
      loop();
    }).catch(() => { say.textContent = "It could not be shown."; });
  }

  function bringPlace(p) {
    const name = h("input", { value: p.name }), dress = pickOne(["yes", "no"], "yes", () => {}, { yes: "The remake's, closest match", no: "Its own, sharpened" }), into = pickOne(["new", "open"], "new", () => {}, { new: "A new area", open: "The scene that is open" });
    look(p.name, `${p.group}, ${p.rooms} ${p.rooms === 1 ? "room" : "rooms"}`, { kind: "place", from: p.id }, h("div", { style: "display:grid;grid-template-columns:1fr 1fr;gap:0 16px;margin-top:8px" }, field("Name", name), field("Textures", dress), field("Goes into", into)), async () => {
      const now = into.value === "open", r = await finish(await run("mm_place_import", { place: p.id, name: name.value, dress: dress.value === "yes", intoOpenScene: now, ...(now ? { position: env.view().middle() } : {}), wait: 1 }), "Building it");
      if (!r) return false;
      toast(`${name.value}: ${r.objects} pieces, ${r.swapped} textures of the remake. Undo takes it away.`, "", 9000);
      open = r.import; part = "mine"; info = null; await env.refresh?.(); redraw(); setTimeout(() => env.view().frameNow?.(), 1500);
      return true;
    });
  }
  function bringModel(x) {
    const name = h("input", { value: x.name }), height = h("input", { type: "number", step: 0.01, min: 0.01, value: x.size[1].toFixed(2) });
    look(x.name, `${x.part}, ${x.triangles} triangles` + (x.bones > 1 ? ". It comes in the pose it was made in, without its movements." : ""), { kind: "model", from: x.id }, h("div", { style: "display:grid;grid-template-columns:1fr 1fr;gap:0 16px;margin-top:8px" }, field("Name", name), field("Metres tall", height)), async () => {
      const r = await finish(await run("mm_model_import", { model: x.id, name: name.value, ...(+height.value > 0 && x.size[1] > 0.001 ? { height: +height.value } : {}), wait: 1 }), "Building it");
      if (!r) return false;
      toast(`${r.name} is under My models: drag it into the scene.`); open = r.origin.import; info = null; redraw();
      return true;
    });
  }

  async function textures(id, quiet) { open = id; info = { for: id, import: {} }; if (!quiet) redraw(); info = await op("mm_imports", { import: id }, true).catch((e) => { toast(e.message, "bad"); return null; }); redraw(); }
  async function change(swaps) { const r = await finish(await run("mm_texture_swap", { import: open, swaps, wait: 1 }), "Changing it"); if (r) await textures(open); }
  function row(t, im) {
    const w = t.swap, img = (s) => h("img", { src: s, loading: "lazy", style: "width:64px;height:64px;object-fit:cover;border-radius:4px;background:var(--field);image-rendering:auto", onerror: (e) => { e.target.style.opacity = 0.15; } });
    const wear = (a) => change([{ key: t.key, match: w?.match ?? 0.85, ...a }]);
    return h("div.card", { style: "cursor:default;display:grid;grid-template-columns:auto 14px auto 1fr;gap:8px;align-items:center" }, img(url("texture", { kind: im.kind, from: im.from, key: t.key })), h("span.dim", {}, "→"),
      w?.texture ? img(`/tex/${encodeURIComponent(w.texture + "_Alb.png")}?max=128`) : w?.image ? img("/project/" + w.image) : h("div.dim.small", { style: "width:64px;text-align:center" }, im.crisp ? "Its own, sharpened" : "Its own"),
      h("div", { style: "min-width:0" }, h("div.t", { title: t.name }, t.name), h("div.dim.small", {}, `${t.repeats ? t.looksLike : "a picture"}, ${t.area} m²`),
        h("div.bar", { style: "margin:4px 0 0;flex-wrap:wrap" }, h("button.small", { disabled: !!busy, onclick: () => env.texturePick(FIND[t.looksLike] ?? "", (a) => a.texture && wear({ texture: a.texture, repeat: 0 })) }, "Remake texture"),
          h("button.small", { disabled: !!busy, onclick: () => { const f = h("input", { type: "file", accept: ".png", onchange: async () => { const u = await (await fetch("/api/upload/" + encodeURIComponent(f.files[0].name), { method: "POST", body: f.files[0] })).json(); if (u.file) wear({ image: u.file, match: 0, repeat: 1 }); else toast(u.error?.message ?? "It could not be read.", "bad"); } }); f.click(); } }, "Picture"),
          w && h("button.small", { disabled: !!busy, onclick: () => change([{ key: t.key, reset: true }]) }, "Its own")),
        w && h("div.small", { style: "display:grid;grid-template-columns:auto 58px auto 58px;gap:6px;margin-top:5px;align-items:center" }, h("span.dim", {}, "Repeats"), num(w.repeat, (v) => wear({ repeat: v }), { min: 0.05, max: 32, step: 0.25 }), h("span.dim", { title: "0: the new texture's own colour. 1: the colour the old one had." }, "Old colour"), num(w.match, (v) => wear({ repeat: w.repeat, match: v }), { min: 0, max: 1, step: 0.05 }))));
  }
  function mine() {
    const l = state().project.imports ?? [];
    if (!l.length) return h("div.dim", {}, "Nothing yet. What you bring in from Places and Models is listed here, with its textures.");
    if (!l.some((x) => x.id === open)) open = l.at(-1).id;
    const im = l.find((x) => x.id === open);
    if (!info || info.import.id !== open) { if (!info || info.for !== open) textures(open, true); return h("div.dim", {}, "Reading its textures…"); }
    const all = async (dress) => { const r = await finish(await run("mm_dress", { import: open, dress, wait: 1 }), "Dressing it"); if (r) textures(open); };
    const sc = env.scene(), ground = im.kind === "place" && (sc?.objects ?? []).some((o) => state().project.meshes.find((m) => m.id === o.mesh)?.origin?.solid === "floor");
    return [h("div.bar", { style: "flex-wrap:wrap" }, pickOne(l.map((x) => x.id), open, (v) => textures(v), Object.fromEntries(l.map((x) => [x.id, x.name]))),
      h("button", { disabled: !!busy, onclick: () => all(true) }, "Dress in the remake's textures"), h("button", { disabled: !!busy, onclick: () => all(false) }, "Back to its own"),
      ground && h("button", { title: "Ground you can sculpt and paint, in the same shape", onclick: async () => { const r = await run("mm_ground", {}); if (r) toast("The ground is terrain now: open the Terrain workspace to sculpt and paint it. Undo takes it back.", "", 9000); } }, "Turn its ground into terrain"),
      h("span.dim.small", { id: "majora-busy" }, busy)),
      h("div.grid", { style: "grid-template-columns:repeat(auto-fill,minmax(330px,1fr))" }, info.textures.map((t) => row(t, im)))];
  }

  function panel() {
    if (!asked) { load(); return h("div.dim", {}, "Looking for Majora's Mask 3D…"); }
    if (!src?.ready) {
      const p = h("input.mono", { placeholder: "C:\\Users\\…\\Majora's Mask 3D.cci", style: "flex:1" });
      return [h("div", {}, "Places and models come out of your own decrypted dump of Majora's Mask 3D."), h("div.dim.small", { style: "margin:4px 0 8px" }, src?.problem ?? ""), h("form.bar", { onsubmit: async (e) => { e.preventDefault(); const r = await run("mm_source", { path: p.value }); if (r) { toast("Found: " + r.game); load(); } } }, p, h("button.on", { type: "submit" }, "Use this file"), h("button", { type: "button", onclick: load }, "Look again"))];
    }
    if (!state().project) return h("div.dim", {}, "Open a project first.");
    const tabs = h("div.bar", {}, [["places", "Places"], ["models", "Models"], ["mine", "In this project"]].map(([k, t]) => h("button" + (part === k ? ".on" : ""), { onclick: () => { part = k; q = ""; redraw(); } }, t)),
      part !== "mine" && h("input", { placeholder: "Search", value: q, style: "width:200px", onchange: (e) => { q = e.target.value; shown = 60; if (part === "models") list(); else redraw(); } }), h("span.dim.small", {}, "For your own playtests: a mod you share cannot hold it."));
    if (part === "mine") return [tabs, mine()];
    const shot = (a) => pic(h("img", { src: "data:image/gif;base64,R0lGODlhAQABAAAAACH5BAEKAAEALAAAAAABAAEAAAICTAEAOw==", alt: "", style: "width:100%;height:110px;object-fit:contain;display:block" }), a);
    if (part === "places") {
      const by = new Map(), order = ["Clock Town", "Termina Field", "Swamp", "Mountain", "Ranch", "Great Bay", "Ikana", "The Moon", "Fishing", "Other"];
      for (const p of places) if ((p.name + p.group + p.id).toLowerCase().includes(q.toLowerCase())) by.set(p.group, [...(by.get(p.group) ?? []), p]);
      return [tabs, [...by].sort((a, b) => order.indexOf(a[0]) - order.indexOf(b[0])).map(([g, l]) => [h("h3", { style: "margin:10px 0 5px" }, g), h("div.grid", {}, l.map((p) => h("button.card", { type: "button", style: "cursor:pointer;text-align:left;font:inherit;color:inherit", onclick: () => bringPlace(p) }, shot({ kind: "place", from: p.id }), h("div.t", {}, p.name), h("div.dim.small", {}, p.rooms === 1 ? "1 room" : p.rooms + " rooms"))))])];
    }
    if (!models) { list(); return [tabs, h("div.dim", {}, "Reading the game's models. The first time takes a little while.")]; }
    return [tabs, h("div.bar", { style: "flex-wrap:wrap" }, ["", ...Object.keys(cats).sort()].map((c) => h("button.small" + (c === cat ? ".on" : ""), { onclick: () => { cat = c; shown = 60; list(); } }, c ? `${c} ${cats[c]}` : "All"))),
      h("div.grid", {}, models.slice(0, shown).map((x) => h("button.card", { type: "button", style: "cursor:pointer;text-align:left;font:inherit;color:inherit", onclick: () => bringModel(x) }, shot({ kind: "model", from: x.id }), h("div.t", {}, x.name), h("div.t.dim.small", {}, x.part)))),
      models.length > shown && h("button", { style: "margin-top:8px", onclick: () => { shown += 120; redraw(); } }, `Show more of ${models.length}`), !models.length && h("div.dim", {}, "Nothing by that name.")];
  }
  return { panel, show(id) { part = "mine"; if (id) { open = id; info = null; } } };
}
