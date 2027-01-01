// Made by OOT Studio: what hangs in the sky of the project's own areas, a falling moon for one. The engine draws it over
// the world by itself: the game's sun does not light it, it throws no shadow and lights nothing.
import { has, type Model, type WorldShape } from "longshot";
import game from "longshot/game";
import gfx from "longshot/gfx";
import log from "longshot/log";
import player from "longshot/player";
import { day } from "./days.ts";

type V3 = [number, number, number];
/** `ring`: a model about the same middle whose front (+z) is kept to whoever looks: a shell round it, which swells from it in waves. */
export interface SkyThing { map: string; file: string; at: V3; yaw: number; pitch: number; roll?: number; scale: number; ring?: string; every?: number; reach?: number; color?: string; shake?: number; nears?: number }

const FAR = 2000, WAVES = 3;
const hex = (v: number): string => Math.max(0, Math.min(255, Math.round(v * 255))).toString(16).padStart(2, "0");

/** How the hour tints it: pale by day, warm as the sun goes, cold at night. */
function tint(hour: number): string {
  const keys: [number, number, number, number][] = [[0, .52, .60, .86], [4.5, .52, .60, .86], [6, 1, .80, .68], [8, 1, 1, 1], [16, 1, 1, 1], [18.5, 1, .70, .52], [20.5, .56, .62, .88], [24, .52, .60, .86]];
  for (let i = 1; i < keys.length; i++) {
    const a = keys[i - 1]!, b = keys[i]!;
    if (hour <= b[0]) { const t = (hour - a[0]) / (b[0] - a[0]); return "#" + [1, 2, 3].map((k) => hex(a[k]! + (b[k]! - a[k]!) * t)).join(""); }
  }
  return "#ffffff";
}

class Hung {
  #t: SkyThing; #body: WorldShape | null = null; #rings: WorldShape[] = []; #clock = 0; #tint = ""; #going = false;
  constructor(t: SkyThing, body: Model, ring: Model | null) {
    this.#t = t;
    const at = { x: t.at[0], y: t.at[1], z: t.at[2] }, o = { yaw: t.yaw, pitch: t.pitch, roll: t.roll ?? 0, maxDistance: FAR, fade: 1 };
    this.#body = gfx.world.model(body, at, { ...o, scale: t.scale });
    if (ring) for (let i = 0; i < WAVES; i++) this.#rings.push(gfx.world.model(ring, at, { ...o, scale: t.scale, color: "#ffffff00" }));
  }
  step(dt: number, hour: number): void {
    const t = this.#t, d = day(); // (it is nearer each day, and its waves come faster)
    this.#clock += dt;
    const near = 1 + (t.nears ?? 0) * d, every = (t.every ?? 4) / (1 + .45 * d), c = this.#clock, size = t.scale * near;
    const s = (t.shake ?? 0) * (1 + d), at = { x: t.at[0] + Math.sin(c * 23) * s, y: t.at[1] + Math.sin(c * 31 + 1) * s, z: t.at[2] + Math.sin(c * 27 + 2) * s };
    const beat = .5 + .5 * Math.sin(c / every * 2 * Math.PI);
    this.#body?.moveTo(at);
    this.#body?.setScale(size * (1 + .006 * beat));
    const now = tint(hour);
    if (now !== this.#tint) { this.#tint = now; this.#body?.setStyle({ color: now as `#${string}` }); }
    // (the waves face whoever looks, wherever he stands)
    const eye = player.state()?.position, turn = eye ? { yaw: Math.atan2(eye.x - at.x, eye.z - at.z) * 180 / Math.PI, pitch: Math.atan2(eye.y - at.y, Math.hypot(eye.x - at.x, eye.z - at.z)) * 180 / Math.PI, roll: 0 } : null;
    this.#rings.forEach((r, i) => {
      if (turn) r.setRotation(turn);
      // (a shell about it that swells and thins away: it starts on its skin, so it goes out as round as it is)
      const p = (c / every + i / WAVES) % 1, a = Math.sin(Math.min(1, p * 4) * Math.PI / 2) * (1 - p) ** 1.6;
      r.moveTo(at);
      r.setScale(size * (1 + ((t.reach ?? 1.4) - 1) * (1 - (1 - p) ** 1.7)));
      r.setStyle({ color: ((t.color ?? "#ffffff").slice(0, 7) + hex(a * (.62 + .19 * d))) as `#${string}` });
    });
  }
  end(): void { if (this.#going) return; this.#going = true; this.#body?.release(); for (const r of this.#rings) r.release(); this.#rings = []; this.#body = null; }
}

export function sky(l: SkyThing[] | undefined): void {
  if (!l?.length || !has("gfx.world.model")) return;
  const kept = new Map<string, Model>();
  const load = async (f: string): Promise<Model> => { let m = kept.get(f); if (!m) { m = await gfx.model(f); kept.set(f, m); } return m; };
  let map = "", up: Hung[] = [], turn = 0;
  game.frame.on((f) => {
    const s = game.state(), here = s.mode === "title" ? "" : s.map ?? "";
    if (here !== map) {
      map = here;
      const mine = ++turn;
      for (const h of up) h.end();
      up = [];
      for (const t of l) if (t.map === here) void (async () => {
        try { const [a, b] = [await load(t.file), t.ring ? await load(t.ring) : null]; if (mine === turn) { up.push(new Hung(t, a, b)); log.info(`studio: ${t.file} hangs over ${here}`); } } catch (e) { log.warn(`studio: ${t.file}: ${e}`); }
      })();
    }
    for (const h of up) h.step(f.dt, s.timeOfDay ?? 12);
  });
}
