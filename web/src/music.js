// The Music tab: pieces of music brought in, cut on their waveform, given a loop, and given to the project's areas. The
// file brought in is never changed: what the game plays is made here of the cut, and made again whenever that changes.
import { createEncoder } from "wasm-media-encoders/esnext";
import oggWasm from "../vendor/ogg.wasm";

const RATE = 48000, KINDS = ".mp3,.ogg,.wav,.flac,.m4a,.aac,.opus,.webm";
const clock = (t, d = 2) => `${Math.floor(t / 60)}:${(t % 60).toFixed(d).padStart(d ? 3 + d : 2, "0")}`;
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));
/** What a cut is made of; the program's own words for it. */
const sound = (t) => JSON.stringify([t.source, t.parts ?? null, t.fadeIn ?? 0, t.fadeOut ?? 0, t.gain, t.loops, t.loopStart ?? 0, t.loopEnd ?? 0]);

let ctx = null;
const context = () => (ctx ??= new AudioContext({ sampleRate: RATE }));
const pieces = new Map(); // (a source's sound, read once)
function read(t) {
  if (!pieces.has(t.source)) pieces.set(t.source, (async () => {
    const r = await fetch("/project/" + t.source);
    if (!r.ok) throw new Error("the project's copy of it is gone");
    const a = await context().decodeAudioData(await r.arrayBuffer());
    const ch = [a.getChannelData(0), a.getChannelData(a.numberOfChannels > 1 ? 1 : 0)], n = Math.ceil(a.length / 256), lo = new Float32Array(n), hi = new Float32Array(n);
    for (let i = 0; i < n; i++) {
      let p = 1, q = -1;
      for (let j = i * 256, e = Math.min(a.length, j + 256); j < e; j++) { const v = (ch[0][j] + ch[1][j]) / 2; if (v < p) p = v; if (v > q) q = v; }
      lo[i] = p; hi[i] = q;
    }
    return { ch, length: a.length / RATE, lo, hi };
  })());
  return pieces.get(t.source);
}

const parts = (t, n) => (t.parts?.length ? t.parts : [[0, n]]);
/** The cut piece, joined without clicks. */
function joined(p, t) {
  const l = parts(t, p.length).map(([a, b]) => [Math.round(a * RATE), Math.min(p.ch[0].length, Math.round(b * RATE))]), n = l.reduce((s, [a, b]) => s + b - a, 0), soft = 240;
  return [0, 1].map((c) => {
    const o = new Float32Array(n); let at = 0;
    l.forEach(([a, b], k) => {
      o.set(p.ch[c].subarray(a, b), at);
      if (k) for (let i = 0; i < soft && i < b - a; i++) { const w = i / soft, old = l[k - 1][1] + i; o[at + i] = o[at + i] * w + (p.ch[c][old] ?? 0) * (1 - w); }
      at += b - a;
    });
    const fi = Math.round((t.fadeIn ?? 0) * RATE), fo = t.loops ? 0 : Math.round((t.fadeOut ?? 0) * RATE), g = t.gain;
    for (let i = 0; i < n; i++) { let v = o[i] * g; if (i < fi) v *= i / fi; if (n - i < fo) v *= (n - i) / fo; o[i] = v > 0.98 || v < -0.98 ? Math.sign(v) * (0.98 + 0.02 * Math.tanh((Math.abs(v) - 0.98) / 0.02)) : v; }
    return o;
  });
}
/** The loop's two ends as samples of the cut piece, its seam blended into what leads up to where it goes back to. */
function looped(ch, t) {
  const n = ch[0].length, a = Math.round((t.loopStart ?? 0) * RATE), b = t.loopEnd ? Math.min(n, Math.round(t.loopEnd * RATE)) : n, soft = Math.min(480, a, (b - a) >> 2);
  for (const c of ch) for (let i = 0; i < soft; i++) { const w = (i + 1) / soft; c[b - soft + i] = c[b - soft + i] * (1 - w) + c[a - soft + i] * w; }
  return [a, b];
}

async function ogg(ch) {
  const e = await createEncoder("audio/ogg", oggWasm), out = [];
  e.configure({ sampleRate: RATE, channels: 2, vbrQuality: 6 });
  for (let i = 0; i < ch[0].length; i += RATE) { out.push(e.encode([ch[0].subarray(i, i + RATE), ch[1].subarray(i, i + RATE)]).slice()); if (i % (RATE * 20) === 0) await new Promise((r) => setTimeout(r)); }
  out.push(e.finalize().slice());
  return new Blob(out, { type: "audio/ogg" });
}
const send = async (blob) => (await (await fetch("/api/upload/music.ogg", { method: "POST", body: blob })).json()).file;

/** Looks for two places of the piece that go on alike, as far apart as may be: where it repeats itself. */
async function findLoop(ch) {
  const hop = 2400, n = Math.floor(ch[0].length / hop) - 1, B = 20, F = new Float32Array(n * B), size = 2048, step = 4, re = new Float32Array(size), im = new Float32Array(size);
  const edge = Array.from({ length: B + 1 }, (_, i) => Math.round(3 * (size / 2 / 3.2) ** (i / B)) + i);
  for (let i = 0; i < n; i++) {
    for (let j = 0; j < size; j++) { const k = i * hop + j * step; re[j] = ((ch[0][k] ?? 0) + (ch[1][k] ?? 0)) * (0.5 - 0.5 * Math.cos(2 * Math.PI * j / size)); im[j] = 0; }
    fft(re, im);
    let m = 0;
    for (let b = 0; b < B; b++) { let s = 0; for (let k = edge[b]; k < edge[b + 1]; k++) s += re[k] * re[k] + im[k] * im[k]; F[i * B + b] = Math.log(1e-6 + s); m += F[i * B + b] / B; }
    let q = 0; for (let b = 0; b < B; b++) { F[i * B + b] -= m; q += F[i * B + b] ** 2; }
    q = Math.sqrt(q) || 1; for (let b = 0; b < B; b++) F[i * B + b] /= q;
    if (i % 400 === 0) await new Promise((r) => setTimeout(r));
  }
  const win = Math.min(90, Math.floor(n / 6)), least = Math.max(win + 20, Math.floor(n * 0.2));
  let best = { score: -1 };
  for (let lag = least; lag < n - win; lag++) {
    let run = 0; const d = new Float32Array(n - lag);
    for (let i = 0; i < n - lag; i++) {
      let s = 0; for (let b = 0; b < B; b++) s += F[i * B + b] * F[(i + lag) * B + b];
      d[i] = s; run += s; if (i >= win) run -= d[i - win];
      if (i >= win - 1) { const v = run / win + 0.06 * lag / n; if (v > best.score) best = { score: v, a: i - win + 1, lag, alike: run / win }; }
    }
    if (lag % 200 === 0) await new Promise((r) => setTimeout(r));
  }
  if (best.score < 0) return null;
  // (to the sample: where the two sound the same, a little way into what they share)
  const A = (best.a + (win >> 1)) * hop, L = best.lag * hop, W = 4096; let top = -Infinity, off = 0;
  for (let o = -hop; o <= hop; o += 1) { let s = 0; for (let i = 0; i < W; i += 4) s += ch[0][A + i] * (ch[0][A + L + o + i] ?? 0); if (s > top) { top = s; off = o; } }
  return { start: A / RATE, end: (A + L + off) / RATE, alike: best.alike };
}
function fft(re, im) {
  const n = re.length;
  for (let i = 1, j = 0; i < n; i++) { let b = n >> 1; for (; j & b; b >>= 1) j ^= b; j ^= b; if (i < j) { [re[i], re[j]] = [re[j], re[i]]; [im[i], im[j]] = [im[j], im[i]]; } }
  for (let l = 2; l <= n; l <<= 1) { const a = -2 * Math.PI / l, wr = Math.cos(a), wi = Math.sin(a), h = l >> 1; for (let i = 0; i < n; i += l) { let cr = 1, ci = 0; for (let j = 0; j < h; j++) { const x = i + j + h, y = i + j, tr = re[x] * cr - im[x] * ci, ti = re[x] * ci + im[x] * cr; re[x] = re[y] - tr; im[x] = im[y] - ti; re[y] += tr; im[y] += ti; const q = cr * wr - ci * wi; ci = cr * wi + ci * wr; cr = q; } } }
}

export function musicTab(env) {
  const { h, field, num, run, op, toast, state, redraw, menu } = env;
  let mine = "", sel = null, view = null, cursor = 0, play = null, making = null, hunting = false, grab = null, live = null;
  const track = () => { const l = state().project?.tracks ?? []; return l.find((t) => t.id === mine) ?? l[0]; };
  const canvas = h("canvas.wave"), time = h("span.mono.small"), piece = () => (live && live.source === track()?.source ? live.p : null);

  // ---- what the game plays, made of the cut as soon as it rests ----
  const made = new Map();
  async function make() {
    if (making || !state().project) return;
    const t = (state().project.tracks ?? []).find((x) => made.get(x.id) !== sound(x) && !fresh(x));
    if (!t) return;
    const key = sound(t); making = t.id; redrawIf();
    try {
      const p = await read(t);
      if (Math.abs((t.length ?? 0) - p.length) > 0.01) { await op("music_update", { track: t.id, length: p.length }, true); }
      const keyOf = (await op("music_list", {}, true)).tracks.find((x) => x.track.id === t.id);
      const ch = joined(p, t); let out, loop = null, at = 0;
      if (t.loops) {
        const [a, b] = looped(ch, t), L = b - a, more = Math.round(2.5 * RATE);
        // (the two files say the same from the loop's end on: the script crosses from one to the other there)
        out = ch.map((c) => { const o = new Float32Array(b + more); o.set(c.subarray(0, b)); for (let i = 0; i < more; i++) o[b + i] = c[a + i % L]; return o; });
        loop = ch.map((c) => { const o = new Float32Array(L); for (let i = 0; i < L; i++) o[i] = c[a + (((i - b) % L) + L) % L]; return o; });
        at = b / RATE;
      } else out = ch;
      const A = await send(await ogg(out)), B = loop && await send(await ogg(loop));
      const r = await op("music_made", { track: t.id, key: keyOf.key, cut: key, out: A, ...(B ? { loop: B, at } : {}), length: ch[0].length / RATE }, true);
      if (!r.late) made.set(t.id, key);
    } catch (e) { made.set(t.id, key); toast(`${t.name}: ${e.message}`, "bad"); }
    making = null; redrawIf(); setTimeout(make, 50);
  }
  const fresh = (t) => t.made && t.made.cut === sound(t);
  const redrawIf = () => env.tab() === "music" && redraw();
  let rest;
  setInterval(() => { // (edits come in runs: it is made once they stop)
    const w = JSON.stringify((state().project?.tracks ?? []).map((t) => [t.id, sound(t)]));
    if (w !== rest?.w) rest = { w, at: Date.now() }; else if (Date.now() - rest.at > 1500) make();
  }, 700);

  // ---- the waveform ----
  const length = () => piece()?.length ?? 1;
  const toX = (t) => (t - view.a) / (view.b - view.a) * canvas.clientWidth, toT = (x) => view.a + x / canvas.clientWidth * (view.b - view.a);
  /** From the cut piece's time to the file's, and back; null for what was cut out. */
  const outOf = (t, s) => { let n = 0; for (const [a, b] of parts(t, length())) { if (s <= n + b - a + 1e-6) return a + s - n; n += b - a; } return parts(t, length()).at(-1)[1]; };
  const into = (t, s) => { let n = 0; for (const [a, b] of parts(t, length())) { if (s >= a - 1e-6 && s <= b + 1e-6) return n + s - a; n += b - a; } return null; };
  const near = (t, s) => { let n = 0, best = 0, d = Infinity; for (const [a, b] of parts(t, length())) { const q = clamp(s, a, b); if (Math.abs(q - s) < d) { d = Math.abs(q - s); best = n + q - a; } n += b - a; } return best; };
  const cutLen = (t) => parts(t, length()).reduce((s, [a, b]) => s + b - a, 0);
  function draw() {
    const t = track(), p = piece(), w = canvas.clientWidth, H = canvas.clientHeight;
    if (!t || !p || !w) return;
    const r = devicePixelRatio || 1; if (canvas.width !== Math.round(w * r) || canvas.height !== Math.round(H * r)) { canvas.width = Math.round(w * r); canvas.height = Math.round(H * r); }
    const g = canvas.getContext("2d"), css = getComputedStyle(canvas), c = (n, d) => css.getPropertyValue(n).trim() || d;
    g.setTransform(r, 0, 0, r, 0, 0); g.clearRect(0, 0, w, H);
    const keep = parts(t, p.length), mid = (H + 16) / 2, tall = (H - 26) / 2, per = (view.b - view.a) / w;
    // the ruler
    g.fillStyle = c("--dim", "#888"); g.font = "11px " + css.fontFamily; const st = [0.01, 0.05, 0.1, 0.5, 1, 2, 5, 10, 15, 30, 60, 120].find((x) => x / per > 62) ?? 300;
    for (let s = Math.ceil(view.a / st) * st; s < view.b; s += st) { const x = toX(s); g.fillRect(x, 0, 1, 5); g.fillText(clock(s, st < 1 ? 2 : 0), x + 3, 11); }
    // what is kept, and the loop under it
    for (const [a, b] of keep) { g.fillStyle = c("--raise", "#2a2f35"); g.fillRect(toX(a), 16, toX(b) - toX(a), H - 16); }
    const A = t.loops ? outOf(t, t.loopStart ?? 0) : null, B = t.loops ? outOf(t, t.loopEnd || cutLen(t)) : null;
    if (t.loops) for (const [a, b] of keep) { const x0 = Math.max(a, A), x1 = Math.min(b, B); if (x1 > x0) { g.fillStyle = "#48b07a26"; g.fillRect(toX(x0), 16, toX(x1) - toX(x0), H - 16); } }
    if (sel) { g.fillStyle = "#e0a84a44"; g.fillRect(toX(sel[0]), 16, toX(sel[1]) - toX(sel[0]), H - 16); }
    const on = c("--sky", "#6cb4e0"), off = c("--line", "#555");
    for (let x = 0; x < w; x++) {
      const s0 = toT(x), s1 = toT(x + 1); if (s0 > p.length) break;
      let lo = 1, hi = -1;
      if (per * RATE > 300) for (let i = Math.floor(s0 * RATE / 256), e = Math.max(i + 1, Math.ceil(s1 * RATE / 256)); i < e && i < p.lo.length; i++) { if (p.lo[i] < lo) lo = p.lo[i]; if (p.hi[i] > hi) hi = p.hi[i]; }
      else for (let i = Math.floor(s0 * RATE), e = Math.max(i + 2, Math.ceil(s1 * RATE)); i < e && i < p.ch[0].length; i++) { const v = (p.ch[0][i] + p.ch[1][i]) / 2; if (v < lo) lo = v; if (v > hi) hi = v; }
      const k = keep.some(([a, b]) => s0 >= a && s0 <= b); g.globalAlpha = k ? 1 : 0.45; g.fillStyle = k ? on : off; const y0 = mid - Math.min(1, hi) * tall, y1 = mid - Math.max(-1, lo) * tall; g.fillRect(x, y0, 1, Math.max(1, y1 - y0));
    }
    g.globalAlpha = 1;
    if (t.loops) for (const [s, k, word] of [[A, "#48b07a", "Loop starts"], [B, "#e07a4a", "Loop ends"]]) { const x = toX(s); g.fillStyle = k; g.fillRect(x - 1, 16, 2, H - 16); const left = k === "#e07a4a"; g.beginPath(); g.moveTo(x, 16); g.lineTo(x + (left ? -11 : 11), 16); g.lineTo(x, 30); g.fill(); g.textAlign = left ? "right" : "left"; g.fillText(word, x + (left ? -14 : 14), 27); g.textAlign = "left"; }
    g.fillStyle = c("--bad", "#e05555"); g.fillRect(toX(cursor) - 0.5, 0, 1.5, H);
    time.textContent = `${clock(cursor)} of ${clock(p.length)}${sel ? `   selected ${clock(sel[1] - sel[0])}` : ""}`;
  }
  new ResizeObserver(() => draw()).observe(canvas);
  const zero = (s) => { const p = piece(), i = Math.round(s * RATE); for (let d = 0; d < 1200; d++) for (const j of [i + d, i - d]) if (p.ch[0][j - 1] <= 0 && p.ch[0][j] > 0) return j / RATE; return s; };
  canvas.onpointerdown = (e) => {
    const t = track(); if (!piece()) return;
    canvas.setPointerCapture(e.pointerId); const x = e.offsetX, s = clamp(toT(x), 0, length());
    if (e.button === 1 || e.altKey) { grab = { pan: x, a: view.a, b: view.b }; return; }
    if (t.loops) { const A = toX(outOf(t, t.loopStart ?? 0)), B = toX(outOf(t, t.loopEnd || cutLen(t))); if (Math.abs(x - B) < 8) { grab = { end: true }; return; } if (Math.abs(x - A) < 8) { grab = { start: true }; return; } }
    grab = { from: s }; sel = null; cursor = s; if (play) start(s); draw();
  };
  canvas.onpointermove = (e) => {
    const t = track(); if (!t || !piece()) return;
    const x = e.offsetX, s = clamp(toT(x), 0, length());
    if (!grab) { const hot = t.loops && [outOf(t, t.loopStart ?? 0), outOf(t, t.loopEnd || cutLen(t))].some((q) => Math.abs(toX(q) - x) < 8); canvas.style.cursor = hot ? "ew-resize" : "text"; return; }
    if (grab.pan !== undefined) { const d = (grab.pan - x) / canvas.clientWidth * (grab.b - grab.a), a = clamp(grab.a + d, 0, Math.max(0, length() - (grab.b - grab.a))); view = { a, b: a + grab.b - grab.a }; }
    else if (grab.from !== undefined) { if (Math.abs(toX(grab.from) - x) > 3) sel = [Math.min(grab.from, s), Math.max(grab.from, s)]; }
    else { const q = near(t, s); grab.at = q; if (grab.start) t.loopStart = Math.min(q, (t.loopEnd || cutLen(t)) - 0.5); else t.loopEnd = Math.max(q, (t.loopStart ?? 0) + 0.5); }
    draw();
  };
  canvas.onpointerup = async () => {
    const g = grab, t = track(); grab = null;
    if (g?.at === undefined) return redraw();
    const v = clamp(near(t, zero(outOf(t, g.at))), 0, cutLen(t));
    await run("music_update", { track: t.id, ...(g.start ? { loopStart: v } : { loopEnd: v >= cutLen(t) - 0.02 ? 0 : v }) });
  };
  canvas.ondblclick = () => { view = { a: 0, b: length() }; draw(); };
  canvas.addEventListener("wheel", (e) => {
    if (!piece()) return; e.preventDefault(); const n = length(), d = view.b - view.a;
    if (e.shiftKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) { const a = clamp(view.a + (e.deltaX || e.deltaY) / 600 * d, 0, n - d); view = { a, b: a + d }; }
    else { const s = toT(e.offsetX), k = clamp(d * 1.0018 ** e.deltaY, 0.02, n), a = clamp(s - (s - view.a) * k / d, 0, n - k); view = { a, b: a + k }; }
    draw();
  }, { passive: false });

  // ---- hearing it: as the game will, cut and looped ----
  function stop() { if (play) { play.node.onended = null; try { play.node.stop(); } catch { /* over */ } cancelAnimationFrame(play.tick); play = null; } }
  async function start(from) {
    const t = track(), p = piece(); if (!t || !p) return;
    stop(); const c = context(); await c.resume();
    const ch = joined(p, t), [a, b] = t.loops ? looped(ch, t) : [0, ch[0].length], buf = c.createBuffer(2, ch[0].length, RATE); ch.forEach((x, i) => buf.copyToChannel(x, i));
    const node = c.createBufferSource(); node.buffer = buf; if (t.loops) { node.loop = true; node.loopStart = a / RATE; node.loopEnd = b / RATE; }
    node.connect(c.destination); const at = clamp(near(t, from), 0, buf.length / RATE - 0.01); node.start(0, at);
    const t0 = c.currentTime, me = (play = { node, tick: 0 });
    node.onended = () => { if (play === me) { stop(); redraw(); } };
    const tick = () => { if (play !== me) return; let s = at + c.currentTime - t0; if (t.loops && s > b / RATE) s = a / RATE + (s - a / RATE) % ((b - a) / RATE); cursor = outOf(t, s); draw(); me.tick = requestAnimationFrame(tick); };
    tick(); redraw();
  }

  // ---- cutting ----
  const save = (t, l) => { // (the loop keeps its place in the file)
    const A = t.loops ? outOf(t, t.loopStart ?? 0) : 0, B = t.loops && t.loopEnd ? outOf(t, t.loopEnd) : 0, x = { ...t, parts: l }, n = l.reduce((s, [a, b]) => s + b - a, 0) || length();
    let ls = near(x, A), le = B ? near(x, B) : 0; if ((le || n) - ls < 0.5) { ls = 0; le = 0; }
    sel = null; return run("music_update", { track: t.id, parts: l, ...(t.loops ? { loopStart: ls, loopEnd: le } : {}) });
  };
  const without = (t, [a, b]) => parts(t, length()).flatMap(([x, y]) => [[x, Math.min(y, a)], [Math.max(x, b), y]]).filter(([x, y]) => y - x > 0.03);
  const within = (t, [a, b]) => parts(t, length()).map(([x, y]) => [Math.max(x, a), Math.min(y, b)]).filter(([x, y]) => y - x > 0.03);
  const back = (t, [a, b]) => { const l = [...parts(t, length()), [a, b]].sort((p, q) => p[0] - q[0]), o = [l[0].slice()]; for (const [x, y] of l.slice(1)) { const e = o.at(-1); if (x <= e[1] + 0.001) e[1] = Math.max(e[1], y); else o.push([x, y]); } return o; };

  async function bring(f) {
    if (!f) return;
    const r = await (await fetch("/api/upload/" + encodeURIComponent(f.name), { method: "POST", body: f })).json().catch(() => null);
    if (!r?.file) return toast(r?.error?.message ?? "It could not be read.", "bad");
    const x = await run("music_add", { file: r.file, name: f.name.replace(/\.[^.]+$/, "") });
    if (x) { mine = x.id; sel = null; view = null; cursor = 0; redraw(); }
  }
  const choose = () => { const i = document.createElement("input"); i.type = "file"; i.accept = KINDS; i.onchange = () => bring(i.files[0]); i.click(); };

  function panel() {
    const p0 = state().project; if (!p0) return h("div.dim", {}, "Open a project first.");
    const l = p0.tracks ?? [], t = track(), set = (a) => run("music_update", { track: t.id, ...a });
    if (t && live?.source !== t.source) { live = { source: t.source, p: null }; view = null; stop(); read(t).then((p) => { if (live?.source === t.source) { live.p = p; view = { a: 0, b: p.length }; redrawIf(); } }, (e) => { live = { source: t.source, p: null, why: e.message }; redrawIf(); }); }
    const p = piece(); if (p && !view) view = { a: 0, b: p.length };
    const zones = state().scenes.filter((s) => s.zone), ready = t && (making === t.id ? "Making what the game plays…" : fresh(t) ? "Ready for the game" : "Made a moment after your last change");
    requestAnimationFrame(draw);
    return h("div.musicbox", { ondragover: (e) => e.preventDefault(), ondrop: (e) => { e.preventDefault(); bring(e.dataTransfer.files[0]); } },
      h("div.scrolls", {}, h("div.bar", {}, h("button" + (l.length ? "" : ".on"), { onclick: choose }, "Add music")), l.length === 0 && h("p.dim.small", {}, "An mp3, ogg, wav, flac or m4a. Or drop one here."),
        l.map((x) => h("button.item" + (x === t ? ".on" : ""), { onclick: () => { if (mine !== x.id) { stop(); mine = x.id; sel = null; cursor = 0; redraw(); } } }, h("span", {}, x.name), h("span.dim.small", {}, state().scenes.filter((s) => s.music?.track === x.id).map((s) => s.name).join(", "))))),
      t && h("div.scrolls.cutter", {}, h("div.bar", {}, h("button.on", { disabled: !p, onclick: () => (play ? (stop(), redraw()) : start(cursor)) }, play ? "Stop" : "Play"),
          t.loops && h("button", { disabled: !p, title: "From three seconds before its end, to hear it go round", onclick: () => start(outOf(t, Math.max(0, (t.loopEnd || cutLen(t)) - 3))) }, "Hear the loop"),
          h("button", { disabled: !p || !sel, title: "Drag over the waveform to select", onclick: () => save(t, without(t, sel)) }, "Cut out"), h("button", { disabled: !p || !sel, onclick: () => save(t, within(t, sel)) }, "Keep only this"), h("button", { disabled: !p || !sel || !t.parts?.length, onclick: () => save(t, back(t, sel)) }, "Bring back"),
          t.loops && h("button", { disabled: !p || !sel, title: "The loop is the selection", onclick: () => { const a = near(t, zero(sel[0])), b = near(t, zero(sel[1])); if (b - a < 0.5) return toast("A loop is at least half a second.", "warn"); set({ loopStart: a, loopEnd: b >= cutLen(t) - 0.02 ? 0 : b }); } }, "Loop this"),
          t.loops && h("button", { disabled: !p || hunting, title: "Listens for where the piece repeats itself", onclick: async () => { hunting = true; redraw(); const r = await findLoop(joined(p, t)).catch(() => null); hunting = false; if (!r || r.alike < 0.45) { toast("It does not repeat itself plainly enough. Set the two handles by ear.", "warn"); redraw(); } else { await set({ loopStart: r.start, loopEnd: r.end }); toast(`Loops from ${clock(r.start)} to ${clock(r.end)}. Hear the loop to check it.`); } } }, hunting ? "Listening…" : "Find a loop"), time),
        p ? canvas : h("div.wave.dim", { style: "display:grid;place-items:center" }, live?.why ?? "Reading it…"),
        h("div.small.dim", {}, "Drag to select · wheel zooms, Shift and wheel moves · drag the flags to set the loop")),
      t && h("div.scrolls", {}, field("Name", h("input", { value: t.name, onchange: (e) => set({ name: e.target.value }) })), field("Loudness", num(t.gain, (v) => set({ gain: clamp(v, 0, 3) }), { min: 0, max: 3, step: 0.05 })), field("Fade in, s", num(t.fadeIn ?? 0, (v) => set({ fadeIn: v }), { min: 0, max: 60, step: 0.1 })),
        h("label.small", {}, h("input", { type: "checkbox", checked: t.loops, onchange: (e) => set({ loops: e.target.checked }) }), " It loops"),
        t.loops ? [field("Loop starts, s", num(t.loopStart ?? 0, (v) => set({ loopStart: v }), { min: 0, step: 0.01 })), field("Loop ends, s", num(t.loopEnd || (p ? cutLen(t) : 0), (v) => set({ loopEnd: v }), { min: 0, step: 0.01 }))] : field("Fade out, s", num(t.fadeOut ?? 0, (v) => set({ fadeOut: v }), { min: 0, max: 60, step: 0.1 })),
        h("div.small.dim", { style: "margin:4px 0 10px" }, ready),
        h("h3", {}, "Plays in"), zones.length === 0 && h("div.dim.small", {}, "Areas of your own have music of their own: make one with New area."),
        zones.map((s) => { const on = s.music?.track === t.id, m = (a) => run("scene_music", { scene: s.id, ...a }); return h("div.sect", {}, h("label", {}, h("input", { type: "checkbox", checked: on, onchange: (e) => m({ track: e.target.checked ? t.id : "" }) }), " " + s.name), !on && s.music && h("div.dim.small", {}, "has " + (l.find((x) => x.id === s.music.track)?.name ?? "another")),
          on && [h("label.small", { title: "As the sun comes up, and when Link arrives in the early morning" }, h("input", { type: "checkbox", checked: !!s.music.morning, onchange: (e) => m({ morning: e.target.checked }) }), " The game's morning tune first, at dawn"), field("Volume", num(s.music.volume, (v) => m({ volume: clamp(v, 0, 2) }), { min: 0, max: 2, step: 0.05 })), field("Comes and goes, s", num(s.music.fade || 1.5, (v) => m({ fade: v }), { min: 0, max: 20, step: 0.1 }))]); }),
        h("div.bar", { style: "margin-top:14px" }, h("button.quiet", { onclick: () => { if (confirm(`Delete ${t.name}?`)) { stop(); run("music_delete", { track: t.id, confirm: true }); } } }, "Delete"))));
  }
  return { panel, stop: () => stop() };
}
