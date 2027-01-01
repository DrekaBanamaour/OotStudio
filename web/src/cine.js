// Cutscenes in the editor: the camera's way, what a cutscene shows at a time, the timeline, and the film of one as a
// video. The game's own player of them is internal/longshot/runtime/story.ts.
import { Muxer, ArrayBufferTarget } from "webm-muxer";
import { stepForm, KIND, fresh, line } from "./steps.js";

/** The view at a time: a smooth curve through the keys between two cuts, at rest at its ends (as story.ts has it). */
export function viewAt(keys, t) {
  if (!keys.length) return null;
  let i = 0;
  while (i < keys.length - 1 && keys[i + 1].t <= t) i++;
  const flat = (k) => [...k.eye, ...k.look, k.fov, k.roll ?? 0], out = (v) => ({ eye: v.slice(0, 3), look: v.slice(3, 6), fov: v[6], roll: v[7] });
  const a = keys[i], b = keys[i + 1];
  if (!b || b.cut || t <= a.t) return out(flat(a));
  const p = i > 0 && !a.cut ? keys[i - 1] : null, n = keys[i + 2] && !keys[i + 2].cut ? keys[i + 2] : null;
  const d = b.t - a.t, u = (t - a.t) / d, u2 = u * u, u3 = u2 * u, A = flat(a), B = flat(b), P = p && flat(p), N = n && flat(n);
  return out(A.map((x, k) => {
    const m0 = P ? ((B[k] - P[k]) / (b.t - p.t)) * d : 0, m1 = N ? ((N[k] - x) / (n.t - a.t)) * d : 0;
    return (2 * u3 - 3 * u2 + 1) * x + (u3 - 2 * u2 + u) * m0 + (3 * u2 - 2 * u3) * B[k] + (u3 - u2) * m1;
  }));
}
const ease = (k) => Math.max(0, Math.min(1, k));
/** How long a text that waits for the button is shown in the preview. */
const reading = (s) => 1.5 + s.text.length / 22;
/** All a cutscene shows at a time. */
export function stateAt(c, t, scene) {
  const s = { view: viewAt(c.keys, t), bars: c.noBars ? 0 : ease(t / 0.5), fade: 0, color: "#000000", say: null, title: null, who: {}, link: null, shake: 0 };
  for (const x of c.cues) {
    const at = x.t ?? 0, k = t - at, on = x.for || 0;
    if (k < 0) break;
    if (x.kind === "fade") { const f = ease(k / Math.max(0.01, x.for ?? 1)); s.fade = x.in ? Math.min(s.fade, 1 - f) : Math.max(s.fade, f); s.color = x.color || "#000000"; }
    else if (x.kind === "text") { if (k < (on || 0.05) || (!on && k < 0.05)) s.say = { ...x, shown: Math.floor((on ? k : 99) * 42) }; }
    else if (x.kind === "title") { const l = x.for || 3; if (k < l + 0.7) s.title = { text: x.text, a: Math.min(ease(k / 0.7), ease((l + 0.7 - k) / 0.7)) }; }
    else if (x.kind === "shake") { if (k < (on || 0.6)) s.shake = (x.strength || 0.5) * 0.12 * (1 - k / (on || 0.6)); }
    else if (x.kind === "vanish" || x.kind === "appear") (s.who[x.who] ??= {}).visible = x.kind === "appear";
    else if (x.kind === "actor" || x.kind === "link") {
      const w = x.kind === "link" ? (s.link ??= {}) : (s.who[x.who] ??= {}), o = x.kind === "link" ? scene?.spawn : scene?.objects.find((i) => i.id === x.who), from = w.position ?? o?.position;
      if (x.at && from) { const f = on ? ease(k / on) : 1, dx = x.at[0] - from[0], dz = x.at[2] - from[2]; w.position = from.map((v, i) => v + (x.at[i] - v) * f); if (Math.hypot(dx, dz) > 0.05 && f < 1) w.yaw = (Math.atan2(dx, dz) * 180) / Math.PI; else if (x.face != null) w.yaw = x.face; else if (Math.hypot(dx, dz) > 0.05) w.yaw = (Math.atan2(dx, dz) * 180) / Math.PI; }
      else if (x.face != null) w.yaw = x.face;
    }
  }
  // (what an "appear" brings is not there before it)
  for (const x of c.cues) if (x.kind === "appear" && (x.t ?? 0) > t) (s.who[x.who] ??= {}).visible ??= false;
  return s;
}
function wrapped(g, text, w) {
  const out = [];
  for (const l of text.split("\n")) { let a = ""; for (const x of l.split(" ")) { if (a && g.measureText(a + " " + x).width > w) { out.push(a); a = x; } else a = a ? a + " " + x : x; } out.push(a); }
  return out;
}
/** Draws what lies over the picture: bars, fade, title, speech. */
export function paint(g, w, h, s) {
  const k = h / 1080, x0 = (w - 1920 * k) / 2;
  g.save();
  if (s.bars) { g.fillStyle = "#000"; g.fillRect(0, 0, w, 124 * k * s.bars); g.fillRect(0, h - 124 * k * s.bars, w, 124 * k * s.bars + 1); }
  if (s.fade) { g.globalAlpha = s.fade; g.fillStyle = s.color; g.fillRect(0, 0, w, h); g.globalAlpha = 1; }
  if (s.title) { g.globalAlpha = s.title.a; g.fillStyle = "#fff6da"; g.textAlign = "center"; g.font = `600 ${76 * k}px Georgia, serif`; g.shadowColor = "#000"; g.shadowBlur = 14 * k; const l = wrapped(g, s.title.text, 1500 * k); l.forEach((t, i) => g.fillText(t, w / 2, h / 2 + (i - (l.length - 1) / 2) * 92 * k + 24 * k)); g.globalAlpha = 1; g.shadowBlur = 0; }
  if (s.say) {
    g.font = `${36 * k}px "Segoe UI", sans-serif`; g.textAlign = "left";
    const l = wrapped(g, s.say.text.slice(0, s.say.shown), 1030 * k), H = Math.max(190, 60 + (s.say.speaker ? 48 : 0) + l.length * 49) * k, x = x0 + 390 * k, y = 768 * k;
    g.fillStyle = "#0b1420d9"; g.strokeStyle = "#c9b06a99"; g.lineWidth = 2 * k; g.beginPath(); g.roundRect(x, y, 1140 * k, H, 26 * k); g.fill(); g.stroke();
    let yy = y + 62 * k;
    if (s.say.speaker) { g.fillStyle = "#f2cf7a"; g.font = `600 ${32 * k}px "Segoe UI", sans-serif`; g.fillText(s.say.speaker, x + 54 * k, yy); yy += 50 * k; g.font = `${36 * k}px "Segoe UI", sans-serif`; }
    g.fillStyle = "#fff"; for (const t of l) { g.fillText(t, x + 54 * k, yy); yy += 49 * k; }
  }
  g.restore();
}

// ---- a video the game's title plays: AV1, 1920 x 1080, 60 a second, no sound ----
export const CODEC = { codec: "av01.0.09M.08", width: 1920, height: 1080, framerate: 60, bitrate: 14e6, latencyMode: "realtime" };
/** How finely a picture is kept: always the same, whatever that takes, where the browser can. A rate alone left a dark sky in blocks. */
export const FINE = { av1: { quantizer: 42 } };
export const sharp = async () => { const { bitrate, ...c } = { ...CODEC, bitrateMode: "quantizer" }; return (await VideoEncoder.isConfigSupported(c).catch(() => null))?.supported ? c : CODEC; };
export const canFilm = async () => typeof VideoEncoder === "function" && (await VideoEncoder.isConfigSupported(CODEC).catch(() => null))?.supported === true;
export const BT709 = { primaries: "bt709", transfer: "bt709", matrix: "bt709", fullRange: false };
/** A 1920 x 1080 picture as video has it (BT.709, limited range, 4:2:0): given as it is, the browser would write full range. */
export function planes(p, out) {
  const W = 1920, H = 1080, U = W * H, V = U + U / 4;
  for (let i = 0, j = 0; i < U; i++, j += 4) out[i] = (11966 * p[j] + 40254 * p[j + 1] + 4064 * p[j + 2] + 1081344) >> 16;
  for (let y = 0, k = 0; y < H; y += 2) for (let x = 0; x < W; x += 2, k++) {
    const a = (y * W + x) * 4, b = a + W * 4, R = p[a] + p[a + 4] + p[b] + p[b + 4], G = p[a + 1] + p[a + 5] + p[b + 1] + p[b + 5], B = p[a + 2] + p[a + 6] + p[b + 2] + p[b + 6];
    out[U + k] = (-6596 * R - 22189 * G + 28784 * B + 33685504) >> 18; out[V + k] = (28784 * R - 26145 * G - 2639 * B + 33685504) >> 18;
  }
  return out;
}
/** The AV1 configuration record (av1C) of a stream, with the sequence header out of its first frame. */
export function record(chunk) {
  const b = new Uint8Array(chunk.byteLength); chunk.copyTo(b);
  for (let i = 0; i < b.length;) {
    const type = (b[i] >> 3) & 15, head = 1 + ((b[i] >> 2) & 1); let n = 0, k = 0, j = i + head;
    if (!((b[i] >> 1) & 1)) break;
    do { n |= (b[j] & 127) << (7 * k++); } while (b[j++] & 128);
    if (type === 1) return new Uint8Array([0x81, b[j] & 0xe0 | 9, 0x0c, 0, ...b.slice(i, j + n)]); // (main profile, level 4.1, 8 bits, 4:2:0)
    i = j + n;
  }
  throw new Error("The browser's AV1 video has no sequence header.");
}
/** Makes one of frames: `frame(t)` answers with something to draw. Its end runs into its start over `blend` seconds. */
export async function film(frame, seconds, blend, tell, stop) {
  if (!(await canFilm())) throw new Error("This browser cannot write the video the game wants (AV1). Chrome can: open the studio's address in it.");
  const target = new ArrayBufferTarget(), mux = new Muxer({ target, video: { codec: "V_AV1", width: 1920, height: 1080, frameRate: 60 }, firstTimestampBehavior: "offset" });
  let bad = null;
  let first = true;
  const enc = new VideoEncoder({ output: (c, m) => {
    // (the browser gives no configuration record: the game reads the colours and the format from it)
    if (first) { first = false; m = { ...m, decoderConfig: { ...CODEC, codedWidth: 1920, codedHeight: 1080, ...m?.decoderConfig, description: record(c), colorSpace: BT709 } }; }
    mux.addVideoChunk(c, m);
  }, error: (e) => { bad = e; } });
  enc.configure(CODEC);
  const cv = new OffscreenCanvas(1920, 1080), g = cv.getContext("2d", { alpha: false });
  const draw = async (t, a) => { const i = await frame(t); const iw = i.videoWidth || i.width, ih = i.videoHeight || i.height, k = Math.max(1920 / iw, 1080 / ih); g.globalAlpha = a; g.drawImage(i, (1920 - iw * k) / 2, (1080 - ih * k) / 2, iw * k, ih * k); };
  const yuv = new Uint8Array(1920 * 1080 * 1.5);
  blend = Math.min(blend, seconds / 3);
  const n = Math.max(30, Math.round((seconds - blend) * 60));
  for (let f = 0; f < n; f++) {
    if (stop?.()) { enc.close(); return null; }
    if (bad) throw bad;
    const t = f / 60;
    if (t < blend) { await draw(seconds - blend + t, 1); await draw(t, t / blend); } else await draw(t, 1);
    const v = new VideoFrame(planes(g.getImageData(0, 0, 1920, 1080).data, yuv), { format: "I420", codedWidth: 1920, codedHeight: 1080, colorSpace: BT709, timestamp: Math.round((f * 1e6) / 60), duration: 16667 });
    enc.encode(v, { keyFrame: f % 120 === 0 });
    v.close();
    while (enc.encodeQueueSize > 6) await new Promise((r) => setTimeout(r, 2));
    if (f % 15 === 0) { tell(f / n); await new Promise((r) => setTimeout(r)); }
  }
  await enc.flush(); enc.close();
  if (bad) throw bad;
  mux.finalize();
  return new Blob([target.buffer], { type: "video/webm" });
}

export function cinema(env) {
  const { h, field, num, v3, run, op, toast, state, redraw, view, scene, playing } = env;
  let mine = "", t = 0, pick = null, going = false, held = 0, through = false, last = 0;
  const lay = document.querySelector("#cine");
  const now = () => { const l = state().project?.cutscenes ?? []; return l.find((x) => x.id === mine) ?? l[0]; };
  const set = (a) => run("cutscene_update", { cutscene: now().id, ...a });

  // ---- the preview in the viewport ----
  function show() {
    const c = now(), s = c && scene()?.id === c.scene && through ? stateAt(c, t, scene()) : null;
    lay.hidden = !s;
    view().pretend(s);
    if (!s) return;
    const b = lay.parentElement.getBoundingClientRect();
    if (lay.width !== Math.round(b.width) || lay.height !== Math.round(b.height)) { lay.width = b.width; lay.height = b.height; }
    const g = lay.getContext("2d"); g.clearRect(0, 0, lay.width, lay.height);
    if (held > 0) { const x = [...c.cues].reverse().find((x) => x.kind === "text" && !x.for && (x.t ?? 0) <= t + 0.001); if (x) s.say = { ...x, shown: 999 }; }
    paint(g, lay.width, lay.height, s);
  }
  function path() { const c = now(); view().track(env.tab() === "cutscenes" && c && scene()?.id === c.scene && !through ? c.keys : null, (x) => viewAt(c.keys, x)); }
  const leave = () => { if (!through && !going) return; going = false; through = false; show(); path(); tick(); };
  const at = (v, go = false) => { const c = now(); if (!c) return; t = Math.max(0, Math.min(c.length, v)); through = true; if (!go) { going = false; held = 0; } show(); path(); tick(); };
  /** The playhead and the clock alone: the rest of the panel stays as it is. */
  function tick() { const c = now(), p = document.querySelector("#head"); if (p && c) p.style.left = (t / c.length) * 100 + "%"; const k = document.querySelector("#clock"); if (k && c) k.textContent = `${t.toFixed(2)} s`; const b = document.querySelector("#roll"); if (b) b.textContent = going ? "Pause" : "Play"; }
  function roll(ms) {
    if (!going) return;
    const c = now(), dt = Math.min(0.1, (ms - last) / 1000); last = ms;
    if (!c) { going = false; return; }
    if (held > 0) held -= dt;
    else {
      const was = t, n = t + dt, x = c.cues.find((x) => x.kind === "text" && !x.for && (x.t ?? 0) >= was && (x.t ?? 0) < n);
      if (x) { t = x.t ?? 0; t += 1e-4; held = reading(x); } else t = n;
      if (t >= c.length) { t = c.length; going = false; }
    }
    show(); tick();
    requestAnimationFrame(roll);
  }
  const play = () => { const c = now(); if (going) { going = false; tick(); return; } if (t >= c.length - 0.01) t = 0; through = true; going = true; held = 0; last = performance.now(); path(); requestAnimationFrame(roll); };

  // ---- the timeline ----
  const ROWS = [["Speech", ["text"]], ["Picture", ["title", "fade", "shake"]], ["People, things", ["link", "actor", "spawn", "vanish", "appear"]], ["Sound, flags", ["sound", "flag"]]];
  const snap = (v) => Math.round(v * 20) / 20;
  function dragged(el, c, from, done) {
    el.addEventListener("pointerdown", (e) => {
      e.stopPropagation(); e.preventDefault();
      const w = el.parentElement.getBoundingClientRect().width, x0 = e.clientX; let v = from, far = false;
      const move = (m) => { if (Math.abs(m.clientX - x0) > 3) far = true; if (far) { v = snap(Math.max(0, Math.min(c.length, from + ((m.clientX - x0) / w) * c.length))); el.style.left = (v / c.length) * 100 + "%"; } };
      const up = () => { removeEventListener("pointermove", move); removeEventListener("pointerup", up); done(far ? v : null); };
      addEventListener("pointermove", move); addEventListener("pointerup", up);
    });
    return el;
  }
  const same = (k, i) => pick?.kind === k && pick.i === i;
  function timeline(c) {
    const P = (v) => `left:${(v / c.length) * 100}%`, every = [0.5, 1, 2, 5, 10, 30, 60].find((e) => c.length / e <= 14) ?? 120;
    const ruler = h("div.ruler", {}, Array.from({ length: Math.floor(c.length / every) + 1 }, (_, i) => h("span", { style: P(i * every) }, +(i * every).toFixed(1) + "s")));
    const scrub = (e) => { const b = ruler.getBoundingClientRect(); at(((e.clientX - b.left) / b.width) * c.length); };
    ruler.addEventListener("pointerdown", (e) => { scrub(e); const up = () => { removeEventListener("pointermove", scrub); removeEventListener("pointerup", up); }; addEventListener("pointermove", scrub); addEventListener("pointerup", up); });
    const key = (k, i) => dragged(h("b.key" + (k.cut ? ".cut" : "") + (same("key", i) ? ".on" : ""), { style: P(k.t), title: `Camera at ${k.t} s${k.cut ? ", a cut" : ""}` }), c, k.t, (v) => {
      if (v == null) { pick = { kind: "key", i }; at(k.t); redraw(); } else { const keys = c.keys.map((x, j) => (j === i ? { ...x, t: v } : x)).sort((a, b) => a.t - b.t); pick = { kind: "key", i: keys.findIndex((x) => x.t === v) }; set({ keys }); }
    });
    const cue = (x, i) => dragged(h("b.cue" + (same("cue", i) ? ".on" : ""), { style: P(x.t ?? 0) + (x.for ? `;min-width:${(Math.min(x.for, c.length - (x.t ?? 0)) / c.length) * 100}%` : ""), title: KIND[x.kind] }, line(x, state(), scene())), c, x.t ?? 0, (v) => {
      if (v == null) { pick = { kind: "cue", i }; at((x.t ?? 0) + 0.001); redraw(); } else { const me = { ...x, t: v }, cues = c.cues.map((y, j) => (j === i ? me : y)).sort((a, b) => (a.t ?? 0) - (b.t ?? 0)); pick = { kind: "cue", i: cues.indexOf(me) }; set({ cues }); }
    });
    return h("div.tl", {}, h("div.names", {}, h("span", {}, ""), h("span", {}, "Camera"), ROWS.map(([n]) => h("span", {}, n))),
      h("div.lanes", {}, ruler, h("div.lane", {}, c.keys.map(key)), ROWS.map(([, kinds]) => h("div.lane", {}, c.cues.map((x, i) => kinds.includes(x.kind) && cue(x, i)))), h("i#head", { style: P(t) })));
  }
  const keyHere = (c) => { const v = view().eye(), k = { t: snap(t), eye: v.eye, look: v.look, fov: through ? viewAt(c.keys, t)?.fov ?? 50 : 50 }, keys = [...c.keys.filter((x) => Math.abs(x.t - k.t) > 0.02), k].sort((a, b) => a.t - b.t); pick = { kind: "key", i: keys.indexOf(k) }; set({ keys }); };
  function inspector(c) {
    if (pick?.kind === "key" && c.keys[pick.i]) {
      const i = pick.i, k = c.keys[i], put = (a) => set({ keys: c.keys.map((x, j) => (j === i ? { ...x, ...a } : x)) });
      return h("div", {}, h("h3", {}, "Camera key"), field("At, seconds", num(k.t, (v) => put({ t: v }), { min: 0, max: c.length, step: 0.05 })), field("Eye", v3(k.eye, (eye) => put({ eye }))), field("Looks at", v3(k.look, (look) => put({ look }))),
        field("Lens, degrees", num(k.fov, (fov) => put({ fov }), { min: 5, max: 140, step: 1, title: "Small: a close-up from afar" })), field("Tilt", num(k.roll ?? 0, (roll) => put({ roll }), { min: -180, max: 180, step: 1 })),
        i > 0 && h("label.small", {}, h("input", { type: "checkbox", checked: !!k.cut, onchange: (e) => put({ cut: e.target.checked }) }), " Cuts here instead of gliding"),
        h("div.bar", { style: "margin-top:8px" }, h("button", { title: "This key takes the viewport's view", onclick: () => { const v = view().eye(); put({ eye: v.eye, look: v.look }); } }, "Take this view"), h("button.quiet", { onclick: () => { pick = null; set({ keys: c.keys.filter((_, j) => j !== i) }); } }, "Delete")));
    }
    if (pick?.kind === "cue" && c.cues[pick.i]) {
      const i = pick.i, x = c.cues[i], put = (a) => set({ cues: c.cues.map((y, j) => (j === i ? { ...y, ...a } : y)) });
      return h("div", {}, h("h3", {}, KIND[x.kind]), field("At, seconds", num(x.t ?? 0, (v) => put({ t: v }), { min: 0, max: c.length, step: 0.05 })), stepForm(env, x, put, c.scene, true), h("div.bar", { style: "margin-top:8px" }, h("button.quiet", { onclick: () => { pick = null; set({ cues: c.cues.filter((_, j) => j !== i) }); } }, "Delete")));
    }
    return h("div", {}, h("h3", {}, "Cutscene"), field("Name", h("input", { value: c.name, onchange: (e) => set({ name: e.target.value }) })), field("Length, seconds", num(c.length, (length) => set({ length }), { min: 0.5, max: 600, step: 0.5 })),
      h("label.small", {}, h("input", { type: "checkbox", checked: !c.noBars, onchange: (e) => set({ bars: e.target.checked }) }), " Black bars"), h("label.small", {}, h("input", { type: "checkbox", checked: !c.noSkip, onchange: (e) => set({ skippable: e.target.checked }) }), " The player may skip it"),
      h("div.dim.small", { style: "margin-top:6px" }, "Fly the viewport to a view and press Camera key. Drag things on the timeline to move them in time. An event with the step Cutscene plays starts it in the game."),
      h("div.bar", { style: "margin-top:8px" }, h("button.quiet", { onclick: () => { leave(); pick = null; run("cutscene_delete", { cutscene: c.id }); } }, "Delete")));
  }
  const addCue = (c, at0) => env.menu(at0, ["text", "title", "fade", "shake", "sound", "link", "actor", "spawn", "vanish", "appear", "flag"].map((k) => [KIND[k], async () => {
    const x = await fresh(env, k, c.scene); if (!x) return;
    x.t = snap(t); if (k === "link" && x.for == null) x.for = 2;
    const cues = [...c.cues, x].sort((a, b) => (a.t ?? 0) - (b.t ?? 0)); pick = { kind: "cue", i: cues.indexOf(x) }; set({ cues });
  }]));
  function panel() {
    const p = state().project;
    if (!p) return h("div.dim", {}, "Open a project first.");
    const l = p.cutscenes ?? [], c = now();
    const make = async () => { const s = scene(); if (!s) return toast("Open a scene first."); const v = view().eye(); const r = await run("cutscene_create", { name: "New cutscene", scene: s.id, keys: [{ t: 0, eye: v.eye, look: v.look, fov: 50 }] }); if (r) { mine = r.id; t = 0; pick = null; redraw(); } };
    setTimeout(path);
    return h("div.cinebox", {}, h("div", {}, h("div.bar", {}, h("button", { onclick: make }, "New cutscene")), l.length ? h("div.tree", {}, l.map((x) => h("div.n" + (x === c ? ".on" : ""), { onclick: async () => { leave(); mine = x.id; t = 0; pick = null; if (scene()?.id !== x.scene) await run("scene_open", { scene: x.scene }); redraw(); } }, h("span", {}, x.name), h("span.dim.small", {}, x.length + " s")))) : h("div.dim.small", {}, "A camera that moves through your scene, with speech, titles, fades, sounds, and Link and others doing things.")),
      c && h("div", { style: "min-width:0" }, h("div.bar", { style: "flex-wrap:wrap" }, h("button.go#roll", { onclick: play }, going ? "Pause" : "Play"), h("button", { title: "To the start", onclick: () => at(0) }, "⏮"), h("span.mono#clock", { style: "min-width:58px" }, t.toFixed(2) + " s"), h("button.on", { title: "The viewport's view, at the time shown", onclick: () => keyHere(c) }, "Camera key"), h("button", { onclick: (e) => addCue(c, e.currentTarget) }, "Add…"),
        through && h("button", { onclick: () => { leave(); redraw(); } }, "Leave the camera"), h("button", { style: "margin-left:auto", disabled: !playing(), title: playing() ? "Shows it in the running game as it is now" : "Start a playtest first", onclick: () => run("cutscene_play", { cutscene: c.id }).then((r) => r && toast("Playing in the game.")) }, "Play in the game")), timeline(c)),
      c && h("div.scrolls", {}, inspector(c)));
  }
  /** A cutscene as a video for the title. */
  async function shoot(id, blend, tell, stop) {
    const c = state().project.cutscenes.find((x) => x.id === id);
    if (!c.keys.length) throw new Error("It has no camera key.");
    if (scene()?.id !== c.scene) { await op("scene_open", { scene: c.scene }); await env.refresh(); await new Promise((r) => setTimeout(r, 600)); }
    await view().loaded();
    const cv = new OffscreenCanvas(1920, 1080), g = cv.getContext("2d", { alpha: false }), v = view(), s = scene();
    v.film(true);
    try { return await film(async (x) => { const st = stateAt(c, x, s); st.say = null; st.bars = 0; v.pretend(st); g.globalAlpha = 1; g.drawImage(v.frameNow(), 0, 0); paint(g, 1920, 1080, st); return cv; }, c.length, blend, tell, stop); } finally { v.film(false); v.pretend(null); }
  }
  return { panel, leave, shoot, off: () => { leave(); view().track(null); } };
}
