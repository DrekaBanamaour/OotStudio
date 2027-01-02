// Made by OOT Studio: the scenes' warps, and in a playtest build the studio's live link.
import { has } from "longshot";
import game from "longshot/game";
import player from "longshot/player";
import world from "longshot/world";
import actors from "longshot/actors";
import files from "longshot/files";
import log from "longshot/log";
import { listen, onSong, type Song } from "./songs.ts";
import { film, tell } from "./story.ts";
import { title, type Title } from "./title.ts";
import { music, type AreaMusic } from "./music.ts";
import { equip, type Gear } from "./gear.ts";
import { sky, type SkyThing } from "./sky.ts";
import { days, turn, type Days } from "./days.ts";
import { pass, passing, through } from "./pass.ts";

type V3 = [number, number, number];
interface Spawn { position: V3; yaw: number }
interface Warp { id: string; position: V3; yaw: number; size: V3; scene?: string; map?: string; go?: string }
/** `go`: the event that leads to a zone, a map of the project's own; `low`: below it Link has fallen out of the zone. */
interface Scene { id: string; map: string; age: "child" | "adult" | null; spawn: Spawn | null; warps: Warp[]; go?: string; low?: number }
interface Data { scenes: Scene[]; start: string | null; songs?: Song[]; quiet?: string[]; known?: string[]; kit?: Kit; gear?: Gear[]; own?: { [id: string]: string }; cutscenes?: unknown[]; events?: unknown[]; things?: { [id: string]: unknown }; title?: Title; music?: AreaMusic[]; sky?: SkyThing[]; days?: Days; seen?: string[] }
/** What Link is to have as a playtest starts: a count of each item, 0 takes it from him. */
export interface Kit { items: { item: string; count: number }[]; life?: number; maxLife?: number; rupees?: number }

/** Where the studio has got to: read by the live link. */
export const studio = { phase: "waiting for the game", scene: null as string | null, error: null as string | null, data: { scenes: [], start: null } as Data };

const point = (p: V3) => ({ x: p[0], y: p[1], z: p[2] });
let inside: string | null = null;
/** Where Link is held in the air, for a check of what is solid; null lets go. */
export const held: { at: V3 | null } = { at: null };
/** Puts Link at a point and takes his fall from him: the set keeps his speed, which would grow all the while. */
export function put(at: V3): boolean {
  const moved = player.setPosition(point(at), { exact: true });
  const me = player.actor();
  if (moved && me && has("actors.setVelocity")) actors.setVelocity(me.actor, { x: 0, y: 0, z: 0 });
  return moved;
}

let settling: { at: V3; from: V3 | null; until: number; next: number; busy: boolean; moved: boolean } | null = null;
let going = 0;
/** Seconds of the game's own frames, whatever it is doing. */
let clock = 0;
game.frame.on((f) => { clock += f.dt; });

async function ready(seconds: number): Promise<boolean> {
  const end = clock + seconds;
  while (clock < end) {
    const s = game.state();
    if (s.mode === "play" && !s.loading && player.state()) return true;
    await new Promise<void>((done) => { const off = game.update.on(() => { off.off(); done(); }); });
  }
  return false;
}

/** Marks the places the game wants visited before it shows a minimap anywhere, and before its clock leaves 6:00; the save keeps them. */
let marked = "";
function mark(): void {
  const map = game.state().map ?? "";
  if (marked === map) return;
  marked = map;
  for (const f of studio.data.seen ?? []) try {
    if (game.flags.get(f)) continue;
    if (game.flags.set(f, 1)) log.info(`studio: ${f} is set: without it the game shows no minimap, or holds its clock`); else marked = "";
  } catch (e) { log.warn(`studio: ${f}: ${e}`); }
}

/** Takes Link to another map: by an event of the project's own where it has one, else by the engine's own travel. */
async function travel(map: string, go?: string): Promise<string | null> {
  if (!go) return (await world.travel(map)).why;
  if (!has("game.playEvent")) return "this build of the game starts no events by name";
  return (await game.playEvent(go)).why;
}

/** Takes Link to a scene: its map, its age, its spawn; and keeps him there until there is ground under him. */
export async function goScene(id: string, stay = false): Promise<{ ok: boolean; why?: string }> {
  const scene = studio.data.scenes.find((s) => s.id === id);
  if (!scene) return { ok: false, why: `no scene ${id} in this build` };
  const turn = ++going;
  const fail = (why: string) => { if (turn === going) { studio.phase = "failed"; studio.error = why; } log.warn(`studio: ${why}`); return { ok: false, why }; };
  studio.error = null;
  if (stay && studio.scene === id && game.state().map === scene.map) return { ok: true };
  studio.phase = "waiting for play";
  if (!await ready(180)) return fail("the game was not in play in time");
  if (scene.age && game.state().age !== scene.age) {
    studio.phase = "changing age";
    const r = await player.setAge(scene.age);
    if (!r.done) return fail(`Link's age: ${r.why}`);
    if (!await ready(90)) return fail("the game did not come back after the age change");
  }
  if (game.state().map !== scene.map) {
    studio.phase = "travelling";
    // (the game takes one travel every 8 seconds: asked again while it is refused)
    let why: string | null = null;
    for (let n = 0; n < (scene.go ? 2 : 4) && game.state().map !== scene.map; n++) {
      why = await travel(scene.map, scene.go);
      if (!why) {
        // (an event of the project's own is over once the map has changed: its play goes on a moment in the old one)
        const end = clock + 60;
        while (scene.go && clock < end && game.state().map !== scene.map) await new Promise<void>((done) => { game.after(0.5, () => done()); });
        await ready(90);
      } else await new Promise<void>((done) => { game.after(3, () => done()); });
      if (turn !== going) return { ok: false, why: "another scene was asked for" };
    }
    if (game.state().map !== scene.map) return fail(`${scene.map} was not reached: ${why ?? `the game went to ${game.state().map}`}`);
  }
  if (turn !== going) return { ok: false, why: "another scene was asked for" };
  studio.scene = id;
  if (scene.spawn && !(scene.go && landed(scene.spawn.position))) {
    studio.phase = "settling";
    // (a build that casts no rays holds him two seconds instead, for the map around him to be made)
    const p = player.state()?.position;
    settling = { at: scene.spawn.position, from: p ? [p.x, p.y, p.z] : null, until: clock + (has("world.ray") ? 15 : 2), next: 0, busy: false, moved: false };
  } else studio.phase = "in scene";
  return { ok: true };
}

/** Whether Link stands where he is to arrive: a zone's own start place has put him there. */
function landed(at: V3): boolean {
  const p = player.state()?.position;
  return !!p && Math.hypot(p.x - at[0], p.z - at[2]) < 1 && Math.abs(p.y - at[1]) < 0.6 && player.actor()?.onGround === true;
}

function warpAt(p: { x: number; y: number; z: number }): Warp | null {
  const map = game.state().map;
  for (const s of studio.data.scenes) {
    if (s.map !== map) continue;
    for (const w of s.warps) {
      const a = -w.yaw * Math.PI / 180, dx = p.x - w.position[0], dz = p.z - w.position[2];
      const x = dx * Math.cos(a) + dz * Math.sin(a), z = -dx * Math.sin(a) + dz * Math.cos(a), y = p.y - w.position[1];
      if (Math.abs(x) <= w.size[0] / 2 && Math.abs(z) <= w.size[2] / 2 && y >= -0.2 && y <= w.size[1]) return w;
    }
  }
  return null;
}

game.update.on(() => {
  const p = player.state();
  if (!p?.position || game.state().mode !== "play") return;
  mark();
  if (held.at) { put(held.at); return; }
  if (settling) {
    const s = settling, now = clock;
    if (put(s.at)) s.moved = true;
    if (now > s.until) {
      settling = null;
      studio.error = !s.moved ? "the game would not move Link to the spawn" : has("world.ray") ? "no ground was found under the spawn" : null;
      studio.phase = studio.error ? "failed" : "in scene";
      // (let go there he would fall to his death: he goes back to where he stood)
      if (s.moved && studio.error && s.from) put(s.from);
      if (studio.error) log.warn(`studio: ${studio.error}`);
    } else if (now >= s.next && !s.busy && has("world.ray")) {
      s.busy = true;
      s.next = now + 0.25;
      const [x, y, z] = s.at;
      world.ray({ x, y: y + 1, z }, { x, y: y - 4, z }).then((hit) => {
        s.busy = false;
        if (hit?.hit && s.moved && settling === s) { settling = null; studio.phase = "in scene"; log.info(`studio: in ${studio.scene}`); }
      }, () => { s.busy = false; });
    }
    return;
  }
  const zone = studio.data.scenes.find((s) => s.low !== undefined && s.map === game.state().map);
  if (zone && !settling && studio.phase === "in scene") studio.scene = zone.id;
  if (zone?.spawn && p.position.y < (zone.low ?? 0)) { put(zone.spawn.position); return; }
  if (passing()) { inside = warpAt(p.position)?.id ?? inside; return; }
  const w = warpAt(p.position);
  if (!w) inside = null;
  else if (inside !== w.id) {
    inside = w.id;
    if (w.go || w.map) pass(through(w.yaw, p.position, w.position), () => travel(w.map ?? "", w.go), ready).then((why) => { if (why) log.warn(`studio: warp: ${why}`); }, (e) => log.warn(`studio: warp: ${e}`));
    else if (w.scene) void goScene(w.scene);
  }
});

files.json("data/studio.json").then((d) => {
  studio.data = d as unknown as Data;
  equip(studio.data.gear ?? []);
  const where = (): string | null => studio.data.scenes.find((s) => s.map === game.state().map && (s.map === studio.data.scenes.find((x) => x.id === studio.scene)?.map ? s.id === studio.scene : true))?.id ?? null;
  const take = async (s: { go?: string; map?: string; scene?: string }): Promise<string | null> => {
    if (s.go || s.map) return travel(s.map ?? "", s.go);
    const r = await goScene(s.scene ?? "");
    return r.ok ? null : r.why ?? "refused";
  };
  listen(studio.data.songs ?? [], where, take, turn, studio.data.quiet, studio.data.known);
  title(studio.data.title);
  music(studio.data.music);
  days(studio.data.days, film);
  sky(studio.data.sky);
  tell(studio.data, { where, take, put, settled: () => !settling && !/^(travelling|changing age|settling)$/.test(studio.phase), onSong });
  if (studio.data.start) void goScene(studio.data.start).catch((e) => { studio.phase = "failed"; studio.error = String(e); });
}, (e) => { studio.phase = "failed"; studio.error = String(e); });
