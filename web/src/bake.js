// Puts a logo into the title's background video: the scene is kept clean in the project, so the logo can be moved at any
// time. A short scene is a loop: it is written three times (the logo comes, stays, goes) and the middle is repeated.
import { Muxer, ArrayBufferTarget } from "webm-muxer";
import { CODEC, FINE, sharp, BT709, canFilm, planes, record } from "./cine.js";

const W = 1920, H = 1080, LONG = 176;
/** What a video was made of: when it is not the same any more, the video is out of date. */
export const madeOf = (x) => (x?.scene ? JSON.stringify([x.scene, x.mark?.file ?? "", x.mark?.x, x.mark?.y, x.mark?.width, x.mark?.from]) : "");
export const stale = (x) => !!x?.scene && (x.made || "") !== madeOf(x) && !(x.video === x.scene && !x.mark);

/** The frames of a WebM of one video track: [{ data, key, time }], in milliseconds. */
export function frames(b) {
  const d = new DataView(b.buffer, b.byteOffset, b.byteLength), out = [], HOLDS = new Set([0x18538067, 0x1f43b675, 0xa0]); let at = 0;
  const id = (p) => { const n = Math.clz32(b[p]) - 23; let v = 0; for (let i = 0; i < n; i++) v = v * 256 + b[p + i]; return [v, n]; };
  const size = (p) => { const n = Math.clz32(b[p]) - 23; let v = b[p] & (0xff >> n), all = v === 0xff >> n; for (let i = 1; i < n; i++) { v = v * 256 + b[p + i]; all &&= b[p + i] === 255; } return [all ? Infinity : v, n]; };
  const walk = (p, end) => {
    while (p < end - 1 && b[p]) {
      const [k, a] = id(p), [s, c] = size(p + a), from = p + a + c, to = Math.min(end, from + s);
      if (k === 0xe7) { at = 0; for (let i = from; i < to; i++) at = at * 256 + b[i]; }
      else if (HOLDS.has(k)) walk(from, to);
      else if (k === 0xa3 || k === 0xa1) { const n = Math.clz32(b[from]) - 23; out.push({ time: at + d.getInt16(from + n), key: k === 0xa3 ? !!(b[from + n + 2] & 0x80) : false, data: b.subarray(from + n + 3, to) }); }
      p = to;
    }
  };
  walk(0, b.length);
  if (out.length && !out.some((f) => f.key)) out[0].key = true;
  return out;
}

const ease = (t) => { t = Math.min(1, Math.max(0, t)); return t * t * (3 - 2 * t); };
const canvas = (read) => { const c = new OffscreenCanvas(W, H); return [c, c.getContext("2d", read ? { alpha: false, willReadFrequently: true } : undefined)]; };

/** The logo's layers: itself, the dark about it, its glow. */
function dress(img, m) {
  const w = m.width, h = (w * img.height) / img.width, x = m.x * W - w / 2, y = m.y * H - h / 2, k = w / 980;
  const [logo, g] = canvas(); g.imageSmoothingQuality = "high"; g.drawImage(img, x, y, w, h);
  const [mask, n] = canvas(); n.drawImage(logo, 0, 0); n.globalCompositeOperation = "source-in"; n.fillStyle = "#03020e"; n.fillRect(0, 0, W, H);
  const [dark, s] = canvas(); s.filter = `blur(${38 * k}px)`; s.globalAlpha = 0.85; s.drawImage(mask, 0, 0); s.filter = `blur(${9 * k}px)`; s.globalAlpha = 0.5; s.drawImage(mask, 0, 0);
  const [glow, l] = canvas(); l.globalCompositeOperation = "lighter"; l.filter = `blur(${14 * k}px)`; l.globalAlpha = 0.55; l.drawImage(logo, 0, 0); l.filter = `blur(${46 * k}px)`; l.globalAlpha = 0.75; l.drawImage(logo, 0, 0);
  const [shine, q] = canvas();
  return { logo, dark, glow, shine, q, x, w, h, y };
}
function mark(g, L, f, t) { // f: how far it is there; t: seconds since it began to come (none: it only stays)
  if (f <= 0) return;
  g.globalAlpha = f; g.drawImage(L.dark, 0, 0); g.drawImage(L.logo, 0, 0);
  if (t != null) {
    const b = Math.pow(4 * f * (1 - f), 0.8) * 0.9, s = (t - 2.3) / 1.5;
    g.globalCompositeOperation = "lighter";
    if (b > 0.01) { g.globalAlpha = Math.min(1, b); g.drawImage(L.glow, 0, 0); }
    if (s > 0 && s < 1) { // (a gleam runs over it once it is there)
      const c = L.x - 150 + s * (L.w + 300), q = L.q; q.globalCompositeOperation = "copy"; q.drawImage(L.logo, 0, 0); q.globalCompositeOperation = "destination-in";
      const r = q.createLinearGradient(c - 110, L.y, c + 70, L.y + 80); r.addColorStop(0, "#0000"); r.addColorStop(0.5, "#000c"); r.addColorStop(1, "#0000"); q.fillStyle = r; q.fillRect(0, 0, W, H);
      g.globalAlpha = 1; g.drawImage(L.shine, 0, 0);
    }
    g.globalCompositeOperation = "source-over";
  }
  g.globalAlpha = 1;
}
const black = (g, f) => { if (f < 1) { g.globalAlpha = 1 - f; g.fillStyle = "#000"; g.fillRect(0, 0, W, H); g.globalAlpha = 1; } };

/** The video of a scene and its logo. `tell` hears how far it is; `stop` says whether to end it. */
export async function bake(scene, logo, m, tell, stop) {
  if (!(await canFilm()) || typeof VideoDecoder !== "function") throw new Error("This browser cannot write the video the game wants (AV1). Chrome can: open the studio's address in it.");
  const src = frames(new Uint8Array(await (await fetch(scene)).arrayBuffer()));
  if (src.length < 30) throw new Error("The background's video could not be read.");
  const n = src.length, secs = n / 60, loops = secs <= 30 ? Math.max(1, Math.floor(LONG / secs) - 2) : 0;
  const L = logo && m ? dress(await createImageBitmap(await (await fetch(logo)).blob()), m) : null, from = m?.from ?? 2.4;
  let bad = null; const best = await sharp();
  // the parts: [what is kept of it, its picture's makers]. A long video is one part; a loop is three.
  const IN = (g, t) => { if (L) mark(g, L, ease((t - from) / 2.2), t - from); black(g, ease(t / 2.6)); }, STAY = (g) => L && mark(g, L, 1);
  const OUT = (g, t) => { if (L) mark(g, L, 1 - ease((t - secs + 2.8) / 1.5)); black(g, ease((secs - 0.05 - t) / 1.9)); };
  const parts = (loops ? [IN, STAY, OUT] : [(g, t) => { if (t < secs / 2) IN(g, t); else OUT(g, t); }]).map((draw) => {
    const p = { draw, chunks: [], rec: null }; p.enc = new VideoEncoder({ output: (c) => { p.rec ??= record(c); const b = new Uint8Array(c.byteLength); c.copyTo(b); p.chunks.push([b, c.type]); }, error: (e) => { bad = e; } }); p.enc.configure(best); return p;
  });
  const [cv, g] = canvas(true), yuv = new Uint8Array(W * H * 1.5), got = []; let wake = null;
  const dec = new VideoDecoder({ output: (f) => { got.push(f); wake?.(); }, error: (e) => { bad = e; wake?.(); } });
  const close = () => { for (const f of got) f.close(); for (const p of parts) if (p.enc.state !== "closed") p.enc.close(); if (dec.state !== "closed") dec.close(); };
  try {
    dec.configure({ codec: "av01.0.13M.08" }); g.imageSmoothingQuality = "high"; // (the scene may be larger than the game's video: every point of it counts)
    let fed = 0, flushed = false;
    for (let i = 0; i < n; i++) {
      while (fed < n && fed < i + 12) { const s = src[fed]; dec.decode(new EncodedVideoChunk({ type: s.key ? "key" : "delta", timestamp: Math.round((fed * 1e6) / 60), data: s.data })); fed++; }
      if (fed === n && !flushed) { flushed = true; dec.flush().catch((e) => { bad ??= e; }).then(() => { flushed = "done"; wake?.(); }); }
      while (!got.length) { if (bad) throw bad; if (flushed === "done") throw new Error("The background's video ends too early."); if (dec.decodeQueueSize < 2 && fed < n) { const s = src[fed]; dec.decode(new EncodedVideoChunk({ type: s.key ? "key" : "delta", timestamp: Math.round((fed * 1e6) / 60), data: s.data })); fed++; } await new Promise((r) => { wake = r; setTimeout(r, 50); }); wake = null; }
      const pic = got.shift();
      for (const p of parts) {
        g.drawImage(pic, 0, 0, W, H); p.draw(g, i / 60);
        const v = new VideoFrame(planes(g.getImageData(0, 0, W, H).data, yuv), { format: "I420", codedWidth: W, codedHeight: H, colorSpace: BT709, timestamp: Math.round((i * 1e6) / 60), duration: 16667 });
        p.enc.encode(v, { keyFrame: i % 240 === 0, ...(best.bitrateMode === "quantizer" ? FINE : {}) }); v.close();
      }
      pic.close();
      while (parts.some((p) => p.enc.encodeQueueSize > 6)) { if (bad) throw bad; await new Promise((r) => setTimeout(r, 2)); }
      if (bad) throw bad;
      if (i % 10 === 0) { tell(i / n); await new Promise((r) => setTimeout(r)); if (stop?.()) return null; }
    }
    for (const p of parts) await p.enc.flush();
    if (bad) throw bad;
  } finally { close(); }
  const target = new ArrayBufferTarget(), mux = new Muxer({ target, video: { codec: "V_AV1", width: W, height: H, frameRate: 60 }, firstTimestampBehavior: "offset" }); let f = 0;
  const order = loops ? [parts[0], ...Array(loops).fill(parts[1]), parts[2]] : parts;
  for (const p of order) for (const [b, type] of p.chunks) { mux.addVideoChunkRaw(b, type, Math.round((f * 1e6) / 60), f ? undefined : { decoderConfig: { ...CODEC, codedWidth: W, codedHeight: H, description: p.rec, colorSpace: BT709 } }); f++; }
  mux.finalize();
  return new Blob([target.buffer], { type: "video/webm" });
}
