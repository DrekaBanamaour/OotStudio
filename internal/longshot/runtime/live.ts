// Made by OOT Studio, in playtest builds alone: what the editor and its MCP tools ask of the running game, called
// through the engine's own development bridge (mod_eval).
import { has } from "longshot";
import game from "longshot/game";
import player from "longshot/player";
import world from "longshot/world";
import actors from "longshot/actors";
import camera from "longshot/camera";
import { goScene, held, put, studio } from "./main.ts";
import { pace } from "./days.ts";
import { glow, holding, lights, played } from "./songs.ts";
import { playNow, runNow, state as storyNow } from "./story.ts";
import { press } from "longshot/input";
import items from "longshot/items";
import log from "longshot/log";

type V3 = [number, number, number];
const arr = (v: { x: number; y: number; z: number } | null | undefined): V3 | null => v ? [v.x, v.y, v.z] : null;
const point = (p: V3) => ({ x: p[0], y: p[1], z: p[2] });
const spawned = new Set<string>();
/** The game's own word on the songs it recognized. */
const heard: string[] = [];
game.songPlayed.on((e) => { heard.push(`${e.song} (${e.source})`); if (heard.length > 20) heard.shift(); });

// ---- what Link has ----
/** An item's name for the engine: `my:<id>` is one of the project's own. */
const named = (n: string): string => n.startsWith("my:") ? studio.data.own?.[n.slice(3)] ?? n.slice(2) : n;
const count = (n: string): number | null => { try { return items.held(named(n)); } catch { return null; } };
async function have(list: { item: string; count: number }[]): Promise<{ [item: string]: unknown }> {
  const out: { [item: string]: unknown } = {};
  for (const { item, count: want } of list) {
    try {
      const has = count(item) ?? 0;
      if (want > has) void items.grant(named(item), { count: want - has }).then((r) => { if (r === "dropped") log.warn(`studio: the game takes no ${item}`); }, (e) => log.warn(`studio: ${item}: ${e}`));
      else if (want < has) items.remove(named(item), { count: has - want });
      out[item] = want > has ? `giving ${want - has}` : want < has ? `took ${has - want}` : "has it";
    } catch (e) { out[item] = String(e).slice(0, 120); }
  }
  return out;
}
function body(k: { life?: number | null; maxLife?: number | null; rupees?: number | null }): void {
  const c: { life?: number; maxLife?: number; rupees?: number } = {};
  if (k.maxLife) { c.maxLife = k.maxLife; c.life = k.life || k.maxLife; }
  else if (k.life) c.life = k.life;
  if (k.rupees != null && k.rupees >= 0) c.rupees = k.rupees;
  if (Object.keys(c).length) player.set(c);
}
let kitted = false;
game.update.on(() => {
  if (kitted || studio.phase !== "in scene" || game.state().mode !== "play" || !player.state()) return;
  kitted = true;
  const k = studio.data.kit;
  if (!k) return;
  body(k);
  void have([...k.items].filter((i) => i.count === 0 || (count(i.item) ?? 0) < i.count)).then((r) => { log.info(`studio: inventory: ${JSON.stringify(r)}`); });
});

const calls: { [name: string]: (a: any) => unknown } = {
  /** `pace`: real minutes a day is to take (0: the game's own); `hour` while time goes by. */
  phase: () => { const g = game.state(); return { phase: studio.phase, scene: studio.scene, error: studio.error, pace: pace(), hour: g.mode === "play" && !g.loading ? g.timeOfDay : null }; },
  state: () => {
    const g = game.state(), p = player.state(), me = player.actor(), c = camera.state();
    return { phase: studio.phase, scene: studio.scene, error: studio.error, mode: g.mode, map: g.map, age: g.age, hour: g.timeOfDay,
      player: p ? { position: arr(p.position), velocity: arr(p.velocity), life: p.life, maxLife: p.maxLife, onGround: me?.onGround ?? null,
        yaw: me?.rotation?.yaw ?? null } : null,
      camera: c ? { position: arr(c.position), target: arr(c.target) } : null, spawned: [...spawned] };
  },
  actors: (a: { match?: string; within?: number; limit?: number }) => {
    const p = player.state()?.position;
    if (!p) return { actors: [], note: "Link is not in play" };
    const within = a.within || 30, m = (a.match ?? "").toLowerCase().replaceAll("*", "");
    const d = (q: { x: number; y: number; z: number }) => Math.hypot(q.x - p.x, q.y - p.y, q.z - p.z);
    const near = actors.list({ near: { position: p, within } }).flatMap((i) => i.position && (i.file || i.type).toLowerCase().includes(m)
      ? [{ key: i.key, actor: i.file || i.type, position: arr(i.position), distance: Math.round(d(i.position) * 100) / 100, life: i.life, maxLife: i.maxLife }] : []);
    near.sort((x, y) => x.distance - y.distance);
    return { total: near.length, actors: near.slice(0, a.limit || 50) };
  },
  goScene: (a: { scene: string; stay?: boolean }) => { void goScene(a.scene, a.stay); return { going: a.scene }; },
  movePlayer: (a: { position: V3; yaw?: number | null }) => {
    held.at = null;
    const moved = put(a.position);
    const me = player.actor();
    if (moved && me && typeof a.yaw === "number") actors.setRotation(me.actor, { yaw: a.yaw, pitch: 0, roll: 0 });
    return { moved };
  },
  /** What a check of the songs asks: Link's animations and flags now, a button pressed, an event started, what was heard. */
  songs: (a: { flags?: string[] }) => {
    const me = player.actor(), flags: { [k: string]: unknown } = {};
    for (const f of a.flags ?? []) { try { flags[f] = game.flags.get(f); } catch (e) { flags[f] = String(e).slice(0, 80); } }
    let layout: string | null = null;
    try { layout = game.flags.enumValue("OptionData.OcarinaKeyAssign"); } catch { /* (not in this build) */ }
    return { mode: game.state().mode, layout, holding, played, heard, flags, animations: me && has("actors.animation") ? (actors.animation(me.actor) ?? []).map((s) => s.name) : null };
  },
  press: (a: { button: string; seconds?: number }) => { press(a.button as Parameters<typeof press>[0], { seconds: a.seconds ?? 0.12 }); return { pressed: a.button }; },
  /** Gives Link something, for a check: a playtest's save is a copy that is thrown away. */
  give: async (a: { item: string }) => { const had = items.held(a.item); return { had, result: had ? null : await Promise.race([items.grant(a.item), new Promise((r) => { game.after(12, () => r("waiting")); })]) }; },
  event: (a: { name: string }) => game.playEvent(a.name),
  changePlayer: async (a: { life?: number | null; maxLife?: number | null; rupees?: number | null; refillMagic?: boolean; speed?: number | null; age?: string }) => {
    const out: { [k: string]: unknown } = {}, c: { life?: number; maxLife?: number; rupees?: number } = {};
    if (a.maxLife != null) c.maxLife = a.maxLife;
    if (a.life != null) c.life = a.life;
    if (a.rupees != null) c.rupees = a.rupees;
    if (Object.keys(c).length) out.set = player.set(c);
    if (a.refillMagic) out.magic = player.refillMagic();
    if (a.speed != null) out.speed = a.speed === 1 ? player.clearSpeedRate() : player.setSpeedRate(a.speed);
    if (a.age === "child" || a.age === "adult") out.age = await player.setAge(a.age);
    const p = player.state();
    return { ...out, life: p?.life ?? null, maxLife: p?.maxLife ?? null };
  },
  item: async (a: { item: string; do: string; count: number }) => {
    const had = count(a.item);
    if (a.do === "take") return { had, taken: items.remove(named(a.item), { count: a.count }), has: count(a.item) };
    if (a.do !== "give") return { has: had };
    const result = await Promise.race([items.grant(named(a.item), { count: a.count }), new Promise((r) => { game.after(12, () => r("waiting: given when the game can take one")); })]);
    return { had, result, has: count(a.item) };
  },
  flags: (a: { names: string[]; value?: number | null }) => {
    const set = a.value == null ? undefined : game.flags.set(a.names[0]!, a.value), flags: { [k: string]: unknown } = {};
    for (const f of a.names) { try { flags[f] = game.flags.exists(f) ? game.flags.enumValue(f) ?? game.flags.get(f) : null; } catch (e) { flags[f] = String(e).slice(0, 80); } }
    return { set, flags, note: Object.values(flags).includes(null) ? "null: the game has no flag of that name" : undefined };
  },
  held: (a: { items: string[] }) => Object.fromEntries(a.items.map((n) => [n, count(n)])),
  inventory: async (a: { items?: { [item: string]: number } | null; life?: number | null; maxLife?: number | null; rupees?: number | null }) => {
    body(a);
    return await have(Object.entries(a.items ?? {}).filter(([, n]) => n >= 0).map(([item, n]) => ({ item, count: n })));
  },
  cutscene: (a: { cutscene: Parameters<typeof playNow>[0]; from: number }) => playNow(a.cutscene, a.from || 0),
  ownEvent: (a: { event: string; events: unknown[]; cutscenes: unknown[] }) => runNow(a.event, { events: a.events ?? [], cutscenes: a.cutscenes ?? [] }),
  story: (a: { forget?: boolean }) => storyNow(!!a.forget),
  /** The lights of a song, without it: for a look at them. */
  glow: (a: { color: string }) => { glow(a.color); return { lights: lights() }; },
  travel: (a: { map: string }) => world.travel(a.map),
  /** Many rays at once: for each, how high it was stopped, or null. */
  rays: async (a: { from: V3[]; down: number }) => {
    if (!has("world.ray")) return { note: "this build of the game casts no rays" };
    const r = await Promise.all(a.from.map((p) => world.ray(point(p), point([p[0], p[1] - a.down, p[2]]))));
    return { y: r.map((h) => h?.hit && h.position ? h.position.y : null), asked: r.filter((h) => h !== null).length };
  },
  heal: () => { const p = player.state(); return { done: p && p.maxLife ? player.set({ life: p.maxLife }) : false }; },
  hold: (a: { position: V3 | null }) => { held.at = a.position; return { held: a.position }; },
  spawn: async (a: { actor: string; position: V3; yaw?: number }) => {
    if (!has("actors.spawn")) return { key: null, note: "this build of the game spawns no actors" };
    const key = await actors.spawn({ type: a.actor, position: point(a.position), rotation: { yaw: a.yaw ?? 0, pitch: 0, roll: 0 } });
    if (key) spawned.add(key);
    return { key, note: key ? undefined : "the game did not make it" };
  },
  clearSpawned: () => { let n = 0; for (const k of spawned) { if (actors.remove(k)) n++; } spawned.clear(); return { removed: n }; },
  ray: async (a: { from: V3; to: V3 }) => {
    if (!has("world.ray")) return { hit: null, note: "this build of the game casts no rays" };
    const r = await world.ray(point(a.from), point(a.to));
    return r ? { hit: r.hit, position: arr(r.position), normal: arr(r.normal), distance: r.distance, kind: r.kind, actor: r.actorKey } : { hit: null, note: "the ray could not be cast now" };
  },
};

/** One call by name, for the bridge. */
export async function call(name: string, args: unknown): Promise<unknown> {
  const f = calls[name];
  if (!f) throw new Error(`no live call ${name}`);
  return await f(args ?? {}) ?? null;
}
