// Made by OOT Studio: plays what was animated in Blender: the camera, things of the project's own and Link's body, all
// from tracks with a value each frame. The engine draws the things over the world by itself, with a light of its own.
import { has, type Model, type WorldShape } from "longshot";
import actors from "longshot/actors";
import files from "longshot/files";
import gfx from "longshot/gfx";
import log from "longshot/log";
import player from "longshot/player";
import rules from "longshot/rules";
import game from "longshot/game";

type V3 = [number, number, number];
/** Link's place and facing as the film's origin stands for them. */
export interface Ground { at: V3; yaw: number }
interface Head { pieces: number; fps: number; frames: number; camera: boolean; link: boolean; bones: string[]; things: string[]; ball?: string; radius: number; high: number }
export interface Shown { eye: V3; look: V3; fov: number; roll: number }

const D = Math.PI / 180, CAM = 8, LINK = 4, BONE = 7, THING = 12;
const models = new Map<string, Promise<Model>>();
function model(f: string): Promise<Model> {
  let m = models.get(f);
  if (!m) { m = gfx.model(f); models.set(f, m); m.catch(() => models.delete(f)); }
  return m;
}
const heads = new Map<string, Promise<{ head: Head; data: Float32Array }>>();
function read(f: string): Promise<{ head: Head; data: Float32Array }> {
  let r = heads.get(f);
  if (!r) { r = (async () => { // (the engine reads 4 MB at once: the tracks are in pieces)
    const head = await files.json(`${f}.json`) as unknown as Head, l: Float32Array[] = [];
    for (let i = 0; i < head.pieces; i++) l.push(new Float32Array(await files.bytes(`${f}-${i}.dat`)));
    const data = new Float32Array(l.reduce((n, x) => n + x.length, 0)); let at = 0;
    for (const x of l) { data.set(x, at); at += x.length; }
    return { head, data };
  })(); heads.set(f, r); r.catch(() => heads.delete(f)); }
  return r;
}
/** Yaw, pitch and roll of a turn, as the engine makes one of them (yaw about y, then up, then about its front). */
function angles(x: number, y: number, z: number, w: number): { yaw: number; pitch: number; roll: number } {
  const n = 2 / (x * x + y * y + z * z + w * w), up = Math.max(-1, Math.min(1, n * (y * z - w * x)));
  const a = { yaw: 0, pitch: Math.asin(up) / D, roll: 0 };
  if (Math.abs(up) > .99999) { a.yaw = Math.atan2(-n * (x * z - w * y), 1 - n * (y * y + z * z)) / D; return a; }
  a.yaw = Math.atan2(n * (x * z + w * y), 1 - n * (x * x + y * y)) / D;
  a.roll = Math.atan2(n * (x * y + w * z), 1 - n * (x * x + z * z)) / D;
  return a;
}
const hex = (v: number): string => Math.max(0, Math.min(255, Math.round(v * 255))).toString(16).padStart(2, "0");

/** One film under way. */
export class Reel {
  #h: Head; #d: Float32Array; #g: Ground; #home: V3 | null; #turn: number; #shapes: (WorldShape | null)[] = []; #ball: WorldShape | null = null; #tint: string[] = []; #size: number; #sin: number; #cos: number; #ended = false; #down = false; #safe: { remove(): void } | null = null; #put: (at: V3) => boolean; #warned = false;
  private constructor(h: Head, d: Float32Array, g: Ground, put: (at: V3) => boolean) {
    this.#h = h; this.#d = d; this.#put = put;
    const p = player.state()?.position;
    if (h.link && has("rules.damageTaken.add")) this.#safe = rules.damageTaken.add({ max: 0, last: true }); // (nothing hurts him in a film)
    this.#home = p ? [p.x, p.y, p.z] : null; this.#turn = player.actor()?.rotation?.yaw ?? g.yaw;
    this.#g = { at: [g.at[0], g.at[1] + h.high, g.at[2]], yaw: g.yaw };
    this.#sin = Math.sin(g.yaw * D); this.#cos = Math.cos(g.yaw * D);
    this.#size = (h.camera ? CAM : 0) + (h.link ? LINK : 0) + BONE * h.bones.length + THING * h.things.length;
  }
  /** Reads it and sets it up, unseen until the first `step`. */
  static async open(file: string, g: () => Ground, put: (at: V3) => boolean): Promise<Reel> {
    const { head, data } = await read(file), made = new Map<string, Model>();
    for (const f of new Set([...head.things, ...(head.ball ? [head.ball] : [])])) { // (a few at once: the engine reads no more)
      try { made.set(f, await model(f)); } catch (e) { log.warn(`studio: the film's ${f}: ${e}`); }
    }
    const r = new Reel(head, data, g(), put), far = { maxDistance: 2000, fade: 1 };
    if (head.ball && made.get(head.ball)) r.#ball = gfx.world.model(made.get(head.ball)!, point(r.#world([0, 0, 0])), { ...far, scale: head.radius });
    r.#shapes = head.things.map((f) => { const m = made.get(f); return m ? gfx.world.model(m, point(r.#world([0, 0, 0])), { ...far, scale: .001, color: "#ffffff00" }) : null; });
    return r;
  }
  get length(): number { return (this.#h.frames - 1) / this.#h.fps; }
  get camera(): boolean { return this.#h.camera; }
  #world(p: V3): V3 { const g = this.#g.at; return [g[0] + p[0] * this.#cos + p[2] * this.#sin, g[1] + p[1], g[2] - p[0] * this.#sin + p[2] * this.#cos]; }
  /** Shows a time of it, and gives the view. */
  step(t: number): Shown | null {
    const h = this.#h, d = this.#d, f = Math.max(0, Math.min(h.frames - 1, t * h.fps)), i = Math.min(h.frames - 2, Math.floor(f)), u = f - i, a = i * this.#size, b = a + this.#size;
    const v = (k: number): number => d[a + k]! + (d[b + k]! - d[a + k]!) * u;
    const q = (k: number): [number, number, number, number] => {
      const s = d[a + k]! * d[b + k]! + d[a + k + 1]! * d[b + k + 1]! + d[a + k + 2]! * d[b + k + 2]! + d[a + k + 3]! * d[b + k + 3]! < 0 ? -1 : 1, o: number[] = [];
      for (let j = 0; j < 4; j++) o.push(d[a + k + j]! * (1 - u) + d[b + k + j]! * s * u);
      return o as [number, number, number, number];
    };
    let k = 0, view: Shown | null = null;
    if (h.camera) {
      // (a cut is a leap of the view between two frames: it is not glided over)
      const leap = Math.hypot(d[b]! - d[a]!, d[b + 1]! - d[a + 1]!, d[b + 2]! - d[a + 2]!) * h.fps > 250 || Math.abs(d[b + 6]! - d[a + 6]!) > 8, c = leap ? (j: number): number => d[(u < .5 ? a : b) + j]! : v;
      let roll = d[a + 7]!; if (!leap) { const e = ((d[b + 7]! - roll + 540) % 360) - 180; roll += e * u; } else if (u >= .5) roll = d[b + 7]!;
      view = { eye: this.#world([c(0), c(1), c(2)]), look: this.#world([c(3), c(4), c(5)]), fov: c(6), roll: ((roll + 540) % 360) - 180 };
      k = CAM;
    }
    if (h.link && !this.#down) {
      const turn = ((d[b + k + 3]! - d[a + k + 3]! + 540) % 360) - 180, me = player.actor()?.actor;
      this.#put(this.#world([v(k), v(k + 1), v(k + 2)]));
      if (me) {
        actors.setRotation(me, { yaw: this.#g.yaw + d[a + k + 3]! + turn * u, pitch: 0, roll: 0 });
        if (h.bones.length && has("actors.setPose")) {
          const l = h.bones.map((bone, j) => { const o = k + LINK + j * BONE, r = q(o); return { bone, mode: "set" as const, rotation: angles(...r), translation: { x: v(o + 4), y: v(o + 5), z: v(o + 6) } }; });
          try { actors.setPose(me, l); } catch (e) { if (!this.#warned) { this.#warned = true; log.warn(`studio: Link's pose: ${e}`); } }
        }
      }
      if (has("player.resetAirPeak")) player.resetAirPeak();
    }
    if (h.link) k += LINK + BONE * h.bones.length;
    this.#shapes.forEach((s, j) => {
      if (!s) return;
      const o = k + j * THING, size = v(o + 7), seen = v(o + 11), off = size < .0015 || seen < .004;
      const tint = off ? "#ffffff00" : `#${hex(v(o + 8))}${hex(v(o + 9))}${hex(v(o + 10))}${hex(seen)}`;
      if (tint !== this.#tint[j]) { this.#tint[j] = tint; s.setStyle({ color: tint }); if (off) s.setScale(.001); }
      if (off) return;
      const [x, y, z, w] = q(o + 3), c = Math.cos(this.#g.yaw * D / 2), n = Math.sin(this.#g.yaw * D / 2); // (and the film's own facing)
      s.moveTo(point(this.#world([v(o), v(o + 1), v(o + 2)])));
      s.setRotation(angles(c * x + n * z, c * y + n * w, c * z - n * x, c * w - n * y));
      s.setScale(Math.max(.001, Math.min(1000, size)));
    });
    if (this.#ball && view) this.#ball.moveTo(point(view.eye));
    return view;
  }
  /** He is where he stood again, and stays there while `hold` is called: a fall is measured from where he last was high. */
  land(): void { this.#down = true; this.hold(); }
  hold(): void {
    const me = player.actor()?.actor;
    if (!this.#h.link || !me || !this.#down) return;
    if (this.#home) this.#put(this.#home);
    actors.setRotation(me, { yaw: this.#turn, pitch: 0, roll: 0 });
    if (has("player.resetAirPeak")) player.resetAirPeak();
  }
  /** Everything given back: what was drawn, Link's bones, and he himself where he was. */
  end(): void {
    if (this.#ended) return;
    this.#ended = true;
    for (const s of [...this.#shapes, this.#ball]) try { s?.release(); } catch { /* (gone) */ }
    this.#shapes = []; this.#ball = null;
    const me = player.actor()?.actor, safe = this.#safe;
    if (safe) { this.#safe = null; game.after(3, () => { try { safe.remove(); } catch { /* (gone) */ } }); }
    if (this.#h.link && me) {
      try { if (has("actors.clearPose")) actors.clearPose(me); } catch { /* (gone) */ }
      this.land();
    }
  }
}
const point = (p: V3) => ({ x: p[0], y: p[1], z: p[2] });
