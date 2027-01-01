// The studio's video writer, out of sight: it asks the studio what to do, does it, and sends the file back.
import { film, stateAt, paint } from "./cine.js";
import { bake } from "./bake.js";
const tell = (k) => { fetch("/api/codec/tell", { method: "POST", body: String(k) }).catch(() => {}); };
const done = (b, name) => fetch("/api/codec/done?name=" + name, { method: "POST", body: b });
async function video(url) { const v = document.createElement("video"); v.muted = true; v.preload = "auto"; v.src = url; await new Promise((ok, no) => { v.onloadeddata = ok; v.onerror = () => no(new Error("That video could not be played.")); }); return v; }
const at = (v, t) => new Promise((ok) => { const x = Math.min(t, v.duration - 0.001); if (Math.abs(v.currentTime - x) < 1e-4) return ok(v); v.onseeked = () => ok(v); v.currentTime = x; });
(async () => {
  const beat = setInterval(() => fetch("/api/codec/job").catch(() => {}), 20000);
  try {
    const j = await (await fetch("/api/codec/job")).json(), cv = new OffscreenCanvas(1920, 1080), g = cv.getContext("2d", { alpha: false });
    if (j.what === "bake") await done(await bake(j.scene, j.logo, j.mark, tell), "a.webm");
    else if (j.what === "film") await done(await film(async (t) => { const r = await fetch("/api/codec/frame?t=" + t); if (!r.ok) throw new Error("The window gave no picture."); g.putImageData(new ImageData(new Uint8ClampedArray(await r.arrayBuffer()), 1920, 1080), 0, 0); const s = stateAt(j.cutscene, t, null); s.say = null; s.bars = 0; paint(g, 1920, 1080, s); return cv; }, j.seconds, 0.8, tell), "a.webm");
    else if (j.what === "video") { const v = await video("/api/codec/file"); await done(await film((t) => at(v, t), Math.min(180, v.duration), 0.8, tell), "a.webm"); }
    else if (j.what === "poster") { const v = await video(j.scene); await at(v, Math.min(v.duration / 2, 8)); const c = new OffscreenCanvas(1280, 720); c.getContext("2d").drawImage(v, 0, 0, 1280, 720); await done(await c.convertToBlob({ type: "image/png" }), "a.png"); }
    else throw new Error("Nothing to do.");
  } catch (e) { await fetch("/api/codec/done?error=" + encodeURIComponent(e.message ?? String(e)), { method: "POST" }); }
  clearInterval(beat);
})();
