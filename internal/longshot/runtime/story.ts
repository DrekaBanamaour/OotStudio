// Made by OOT Studio: the project's own events and cutscenes. An event waits for what sets it off and does its steps
// in turn; a cutscene moves the camera along its keys and does its cues at their times.
import type { Actor, CameraOverride, Handle, Subscription } from "longshot";
import { has } from "longshot";
import game from "longshot/game";
import player from "longshot/player";
import actors, { animSlots } from "longshot/actors";
import items from "longshot/items";
import camera from "longshot/camera";
import audio from "longshot/audio";
import storage from "longshot/storage";
import log from "longshot/log";
import { pad } from "longshot/input";
import { Reel } from "./film.ts";
import { hush } from "./hush.ts";
import { Box, Text, h, hideGameHud, mount, notify, showActionPrompt, type Mounted, type UiNode } from "longshot/ui";

type V3 = readonly [number, number, number];
interface Option { text: string; event?: string; flag?: string }
export interface Step { t?: number; kind: string; for?: number; text?: string; speaker?: string; box?: string; options?: Option[]; who?: string; at?: V3; face?: number; play?: string;
  color?: string; in?: boolean; file?: string; volume?: number; strength?: number; flag?: string; value?: number; item?: string; count?: number; actor?: string;
  warp?: { scene?: string; map?: string }; event?: string; cutscene?: string; go?: string; talk?: string; own?: boolean }
export interface Key { t: number; eye: V3; look: V3; fov: number; roll?: number; cut?: boolean }
export interface Cutscene { id: string; name: string; scene: string; length: number; keys: Key[]; cues: Step[]; noBars?: boolean; noSkip?: boolean; film?: string; reel?: string; from?: { at: V3; yaw: number } }
interface On { kind: string; object?: string; objects?: string[]; actor?: string; count?: number; flag?: string; item?: string; song?: string; range?: number; prompt?: string; delay?: number }
interface If { kind: string; flag?: string; item?: string; value?: number; age?: string; from?: number; to?: number; not?: boolean }
export interface StoryEvent { id: string; name: string; scene?: string; on: On; if?: If[]; repeat: string; free?: boolean; do: Step[] }
interface Part { actor: string; position: V3; rotation: V3 }
interface Thing { map: string; at: V3; yaw: number; size?: V3; parts?: Part[]; hidden?: boolean }
interface Data { cutscenes?: unknown[]; events?: unknown[]; things?: { [id: string]: unknown }; own?: { [id: string]: string }; scenes: { id: string; map: string }[] }
interface Host {
  /** The scene Link is in. */
  where(): string | null;
  take(to: { go?: string; map?: string; scene?: string }): Promise<string | null>;
  put(at: [number, number, number]): boolean;
  /** Whether nothing is moving Link about just now. */
  settled(): boolean;
  onSong(f: (id: string) => void): void;
}

let cutscenes: Cutscene[] = [], events: StoryEvent[] = [], things: { [id: string]: Thing } = {}, own: { [id: string]: string } = {};
let scenesOf: Data["scenes"] = [], host: Host | null = null;
const point = (p: V3) => ({ x: p[0], y: p[1], z: p[2] });
const D = Math.PI / 180;
const wrap = (a: number): number => ((a + 180) % 360 + 360) % 360 - 180;

// ---- time: the frames the game is in play ----
type Task = (dt: number) => boolean; // true once it is done
let tasks: { run: Task; done: () => void }[] = [], clock = 0;
/** Something done over frames. */
const during = (run: Task): Promise<void> => new Promise((done) => { tasks.push({ run, done }); });
const wait = (s: number): Promise<void> => { let t = 0; return during((dt) => (t += dt) >= s); };

// ---- what is remembered with the save ----
interface Kept { flags: { [n: string]: number }; done: { [id: string]: 1 }; things: { [id: string]: 0 | 1 } }
const KEY = "studio-story";
let kept: Kept | null = null;
function memory(): Kept {
  if (kept) return kept;
  let v: Partial<Kept> | null = null;
  try { v = storage.save.get(KEY) as unknown as Partial<Kept> | null; } catch { /* (no save is open) */ }
  return kept = { flags: { ...v?.flags }, done: { ...v?.done }, things: { ...v?.things } };
}
function keep(): void { try { storage.save.set(KEY, memory() as never); } catch (e) { log.warn(`studio: the events' memory was not kept: ${e}`); } }
function flag(n: string): number {
  if (!n.startsWith("game:")) return memory().flags[n] ?? 0;
  try { return Number(game.flags.get(n.slice(5))) || 0; } catch { return 0; }
}
function setFlag(n: string, v: number): void {
  if (n.startsWith("game:")) { try { game.flags.set(n.slice(5), v); } catch (e) { log.warn(`studio: the flag ${n}: ${e}`); } } else { memory().flags[n] = v; keep(); }
  log.info(`studio: flag ${n} = ${v}`);
}
const named = (n: string): string => n.startsWith("my:") ? own[n.slice(3)] ?? n.slice(2) : n;

// ---- what is drawn over the picture ----
interface Say { speaker?: string; text: string; shown: number; more: boolean; options?: string[]; at: number }
const ui = { bars: false, fade: { color: "#000000", on: false, over: 0 }, say: null as Say | null, title: null as { text: string; on: boolean } | null };
let root: Mounted | null = null, drawn = "";
const full = { position: "absolute", inset: { left: 0, top: 0 }, size: { width: 1920, height: 1080 } } as const;
function Picture(p: { now: typeof ui }): UiNode {
  const { bars, fade, say, title } = p.now, c = fade.color as `#${string}`;
  const bar = (y: number): UiNode => h(Box, { style: { position: "absolute", inset: { left: 0, top: y }, size: { width: 3840, height: 124 }, background: "#000000", translate: { y: bars ? 0 : y ? 130 : -130 }, transition: { translate: 0.5 } } });
  return h(Box, { style: full }, bar(0), bar(956),
    h(Box, { style: { ...full, size: { width: 3840, height: 2160 }, background: c, opacity: fade.on ? 1 : 0, transition: { opacity: Math.max(0.01, fade.over) } } }),
    h(Box, { style: { ...full, display: "flex", alignItems: "center", justifyContent: "center", opacity: title?.on ? 1 : 0, transition: { opacity: 0.7 } } },
      title ? h(Text, { style: { font: "game", fontSize: 76, color: "#fff6da", textAlign: "center", maxSize: { width: 1500 } } }, title.text) : null),
    say ? h(Box, { style: { position: "absolute", inset: { left: 390, top: say.options ? 700 - 52 * say.options.length : 768 }, size: { width: 1140 }, minSize: { height: 190 }, padding: { left: 54, right: 54, top: 30, bottom: 30 }, background: "#0b1420d9", border: 2, borderColor: "#c9b06a99",
      borderRadius: 26, display: "flex", flexDirection: "column", gap: 8, enter: { duration: 0.18, opacity: 0, translate: { y: 18 } } } },
      say.speaker ? h(Text, { style: { font: "game", fontSize: 32, color: "#f2cf7a" } }, say.speaker) : null,
      h(Text, { style: { font: "game", fontSize: 36, lineHeight: 1.35, color: "#ffffff", textWrapMode: "wrap" } }, say.text.slice(0, say.shown) || " "),
      say.options && say.more ? h(Box, { style: { display: "flex", flexDirection: "column", gap: 4, margin: { top: 10 } } }, say.options.map((o, i) =>
        h(Box, { key: i, style: { padding: { left: 20, right: 20, top: 5, bottom: 5 }, borderRadius: 12, background: i === say.at ? "#c9b06a55" : "transparent" } }, h(Text, { style: { font: "game", fontSize: 34, color: i === say.at ? "#fff3cc" : "#b9c3cc" } }, o)))) : null,
      say.more && !say.options ? h(Text, { style: { font: "game", fontSize: 24, color: "#f2cf7a", alignSelf: "end" } }, "▼") : null) : null);
}
/** Draws what has changed; nothing is mounted while there is nothing to show. */
function draw(): void {
  const now = JSON.stringify(ui);
  if (now === drawn) return;
  drawn = now;
  const some = ui.bars || ui.fade.on || ui.say || ui.title;
  if (!root && !some) return;
  try {
    const el = h(Picture, { now: JSON.parse(now) as typeof ui });
    if (root) root.update(el); else root = mount(el, { surface: "hud", stack: false, hideWithGame: false });
  } catch (e) { log.warn(`studio: the picture over the game: ${e}`); }
}
function wipe(): void { ui.bars = false; ui.say = null; ui.title = null; ui.fade = { color: ui.fade.color, on: false, over: 0.3 }; }

// ---- the controller, while Link stands still ----
type Buttons = { [b: string]: boolean };
let holds = 0, hold: Subscription | null = null, now: Buttons = {}, was: Buttons = {}, walk: { x: number; y: number } | null = null, lean = 0, leant = 0;
const hit = (b: string): boolean => now[b] === true && was[b] !== true;
/** Takes the controller from the game, or gives it back: as many times as it was taken. */
function still(on: boolean): void {
  holds = Math.max(0, holds + (on ? 1 : -1));
  if (holds && !hold) {
    const f: Parameters<typeof pad.intercept>[0] = (d) => {
      if (!walk) { d.cancel(); return; }
      for (const b of Object.keys(d.buttons) as (keyof typeof d.buttons)[]) d.buttons[b] = false;
      d.left.x = walk.x; d.left.y = walk.y; d.right.x = 0; d.right.y = 0;
    };
    try { hold = pad.intercept(f, { exclusive: true }); } catch { hold = pad.intercept(f); } // (another mod has it alone: together then)
  } else if (!holds && hold) {
    // (not before the button that ended it is up: else the game takes the press)
    const h0 = hold; let n = 0; hold = null;
    void during(() => holds > 0 || ++n > 60 || !Object.values(now).some(Boolean)).then(() => h0.off());
  }
}

// ---- who ----
const found = new Map<string, string>(); // an object's or a character's name -> its actor's key, in this map
const link = (): Actor | null => player.actor()?.actor ?? null;
function actorOf(who: string): Actor | null {
  const k = found.get(who), known = k ? actors.list({ key: k, limit: 1 })[0] : undefined;
  if (known) return known.actor;
  const t = things[who], part = t?.parts?.[0], me = player.state()?.position;
  const near = t ? { position: point(part?.position ?? t.at), within: 12 } : me ? { position: me, within: 80 } : null;
  if (!near || (t && !part)) return null;
  const taken = new Set(found.values());
  const a = actors.list({ file: t ? part!.actor : who, near }).filter((i) => !taken.has(i.key)).sort((x, y) => away(x.position, near.position) - away(y.position, near.position))[0];
  if (a) found.set(who, a.key);
  return a?.actor ?? null;
}
const away = (a: { x: number; y: number; z: number } | null, b: { x: number; y: number; z: number }): number => a ? Math.hypot(a.x - b.x, a.y - b.y, a.z - b.z) : 1e9;

/** What actors are held at: where, and what they play. All let go as the cutscene or the event ends. */
const pinned = new Map<string, { actor: Actor; at?: V3; yaw?: number; play?: string }>();
function rule(): void {
  const l = [...pinned.entries()].filter(([, p]) => p.play).map(([k]) => k === "link" ? { type: "Player", slot: animSlots.body, cancel: true } : { key: found.get(k)!, slot: animSlots.body, cancel: true });
  try { if (l.length) actors.setAnimationRules(l, { set: "studio-story" }); else actors.clearAnimationRules({ set: "studio-story" }); } catch (e) { log.warn(`studio: animations: ${e}`); }
}
function letGo(): void {
  for (const [k, p] of pinned) if (k !== "link") { try { actors.letGo(p.actor); } catch { /* (gone) */ } }
  pinned.clear(); walk = null; rule();
}
function pose(key: string, actor: Actor, play: string): void {
  const p = pinned.get(key) ?? { actor };
  p.play = play; pinned.set(key, p); rule();
  try { if (!actors.play(actor, animSlots.body, play)) log.warn(`studio: ${key} does not play ${play} now`); } catch (e) { log.warn(`studio: ${key}: ${play}: ${e}`); }
}

/** Link taken somewhere: he walks there on his own legs, by the stick; put there should he not come in time. */
async function goLink(s: Step, quick: boolean): Promise<void> {
  const me = link();
  if (!me) return;
  if (s.at && s.for && !quick) {
    const to = s.at, end = s.for + 1.5;
    let t = 0, last = player.state()?.position ?? null, there = false;
    still(true);
    const c = camera.state();
    if (c && !leant) lean = -Math.atan2(c.target.x - c.position.x, c.target.z - c.position.z) / D;
    await during((dt) => {
      t += dt;
      const p = player.state()?.position;
      if (!p || t > end || holds === 0) return true;
      const dx = to[0] - p.x, dz = to[2] - p.z, d = Math.hypot(dx, dz);
      if (d < 0.3) { there = true; return true; }
      const want = Math.atan2(dx, dz) / D;
      if (last && dt > 0) { // (which way the stick leads him is the game's camera's affair: learnt from how he moves)
        const mx = p.x - last.x, mz = p.z - last.z;
        if (Math.hypot(mx, mz) / dt > 0.4) { const off = wrap(want - Math.atan2(mx, mz) / D); lean = wrap(lean + off * Math.min(1, dt * 7)); }
      }
      last = p;
      const a = (want + lean) * D, k = Math.max(0.4, Math.min(1, d / Math.max(0.2, s.for! - t) / 5));
      walk = { x: -Math.sin(a) * k, y: Math.cos(a) * k };
      return false;
    });
    walk = null; leant = clock;
    still(false);
    if (!there) host?.put([to[0], to[1], to[2]]);
  } else if (s.at) host?.put([s.at[0], s.at[1], s.at[2]]);
  if (s.face != null) actors.setRotation(me, { yaw: s.face, pitch: 0, roll: 0 });
  if (s.play) { pose("link", me, s.play); if (!quick && s.for && !s.at) { await wait(s.for); pinned.delete("link"); rule(); } }
}

/** An actor moved in a straight line, and held there until the end. */
async function goActor(s: Step, quick: boolean): Promise<void> {
  const who = s.who ?? "", a = actorOf(who);
  if (!a) { log.warn(`studio: ${who} is not here`); return; }
  try { actors.direct(a); } catch { /* (only a notice to other mods) */ }
  if (s.play) pose(who, a, s.play);
  const p = pinned.get(who) ?? { actor: a }, from = actors.info(a)?.position;
  pinned.set(who, p);
  if (s.at && from) {
    const to = s.at, yaw = s.face ?? (Math.hypot(to[0] - from.x, to[2] - from.z) > 0.05 ? Math.atan2(to[0] - from.x, to[2] - from.z) / D : undefined);
    if (s.for && !quick) {
      let t = 0;
      const on = Math.hypot(to[0] - from.x, to[2] - from.z) > 0.05 ? Math.atan2(to[0] - from.x, to[2] - from.z) / D : yaw;
      await during((dt) => { t += dt; const k = Math.min(1, t / s.for!); p.at = [from.x + (to[0] - from.x) * k, from.y + (to[1] - from.y) * k, from.z + (to[2] - from.z) * k]; p.yaw = on; return k >= 1 || !pinned.has(who); });
    }
    p.at = to; p.yaw = yaw;
  } else if (s.face != null) p.yaw = s.face;
}

// ---- things that vanish and appear ----
const taken = new Set<string>(); // those this script took away in this map
let map: string | null = null;
const shown = (id: string): boolean => (memory().things[id] ?? (things[id]?.hidden ? 0 : 1)) === 1;
const partsOf = (t: Thing): string[] => (t.parts ?? []).flatMap((p) => actors.list({ file: p.actor, near: { position: point(p.position), within: t.parts!.length > 1 || p.actor.startsWith(":") ? 0.3 : 6 }, nearest: true, limit: 1 }).map((i) => i.key));
function setThing(id: string, on: boolean): void { memory().things[id] = on ? 1 : 0; keep(); arrange(id); }
/** Brings the map to what is remembered: takes away what is gone, makes again what has come back. */
function arrange(only?: string): void {
  const m = game.state().map;
  for (const id of only ? [only] : Object.keys(things)) {
    const t = things[id];
    if (!t || t.map !== m || !t.parts?.length || (!t.hidden && memory().things[id] === undefined)) continue;
    if (!shown(id)) {
      const k = found.get(id), l = k ? [...new Set([k, ...partsOf(t)])] : partsOf(t);
      for (const key of l) { const a = actors.list({ key, limit: 1 })[0]; if (a && actors.despawn(a.actor, { fade: !!only })) taken.add(id); }
      if (l.length) found.delete(id);
    } else if (taken.delete(id)) for (const p of t.parts) void actors.spawn({ type: p.actor, position: point(p.position), rotation: { yaw: p.rotation[1], pitch: p.rotation[0], roll: p.rotation[2] } })
      .then((key) => { if (!key) log.warn(`studio: the game did not bring ${id} back`); else if (p === t.parts![0]) found.set(id, key); }, (e) => log.warn(`studio: ${id}: ${e}`));
  }
}

// ---- text ----
let skipping = false;
const press = (): boolean => hit("a") || hit("b") || skipping;
/** A text typed out; with no time of its own it waits for the button. */
async function say(s: Step): Promise<number> {
  const me: Say = { ...(s.speaker ? { speaker: s.speaker } : {}), text: s.text ?? "", shown: 0, more: false, at: 0, ...(s.options ? { options: s.options.map((o) => o.text) } : {}) };
  ui.say = me;
  let t = 0, moved = 0;
  await during((dt) => {
    t += dt;
    if (ui.say !== me) return true;
    if (me.shown < me.text.length) { me.shown = press() ? me.text.length : Math.min(me.text.length, Math.floor(t * 42)); return false; }
    if (s.for && !me.options) return t >= s.for || skipping;
    if (!me.more) { me.more = true; return false; }
    if (me.options) {
      const st = pad.state(), y = Math.abs(st.left.y) > 0.5 ? -Math.sign(st.left.y) : 0;
      if (!y) moved = 0;
      const step = hit("dpadDown") ? 1 : hit("dpadUp") ? -1 : y && t > moved ? y : 0;
      if (step) { me.at = (me.at + step + me.options.length) % me.options.length; moved = t + 0.25; }
      return hit("a");
    }
    return press();
  });
  if (ui.say === me) ui.say = null;
  return me.at;
}

const sounds = new Map<string, ReturnType<typeof audio.load>>();
let shake: { power: number; left: number; all: number } | null = null;

/** One step done; settled once it is over. */
async function act(s: Step, quick: boolean): Promise<void> {
  switch (s.kind) {
    case "text":
      if (s.talk) { await theirs(s.talk); return; }
      if (!quick) { still(true); try { await say(s); } finally { still(false); } }
      return;
    case "choice": {
      still(true);
      let n = 0;
      try { n = await say(s); } finally { still(false); }
      const o = s.options?.[n];
      if (o?.flag) setFlag(o.flag, 1);
      const e = o?.event ? events.find((x) => x.id === o.event) : undefined;
      if (e) await steps(e.do);
      return;
    }
    case "title": if (!quick) { const me = { text: s.text ?? "", on: true }; ui.title = me; await wait(s.for || 3); me.on = false; await wait(0.7); if (ui.title === me) ui.title = null; } return;
    case "notice": try { notify((s.text ?? "").slice(0, 200), { seconds: Math.max(1, Math.min(10, s.for || 4)) }); } catch (e) { log.warn(`studio: ${e}`); } return;
    case "fade": { const over = quick ? 0 : s.for ?? 1; ui.fade = { color: s.color ?? "#000000", on: !s.in, over }; await wait(over); return; }
    case "shake": if (!quick) { shake = { power: s.strength || 0.5, left: s.for || 0.6, all: s.for || 0.6 }; await wait(s.for || 0.6); } return;
    case "sound": if (!quick && s.file) { let x = sounds.get(s.file); if (!x) sounds.set(s.file, x = audio.load(s.file)); audio.play(x, { volume: s.volume || 1 }); } return;
    case "link": return goLink(s, quick);
    case "actor": return goActor(s, quick);
    case "vanish": setThing(s.who ?? "", false); return;
    case "appear": setThing(s.who ?? "", true); return;
    case "spawn": { const k = await actors.spawn({ type: s.actor!, position: point(s.at!), rotation: { yaw: s.face ?? 0, pitch: 0, roll: 0 } }); if (!k) log.warn(`studio: the game did not make ${s.actor}`); return; }
    case "flag": setFlag(s.flag!, s.value ?? 1); return;
    case "cutscene": { const c = cutscenes.find((x) => x.id === s.cutscene); if (c) await play(c); return; }
    case "event": { const e = events.find((x) => x.id === s.event); if (e) await steps(e.do); return; }
    case "game": await theirs(s.event!); return;
    case "give": { const r = await Promise.race([items.grant(named(s.item!), { count: s.count || 1 }), wait(15).then(() => "waiting")]); if (r === "dropped") log.warn(`studio: the game takes no ${s.item}`); return; }
    case "take": items.remove(named(s.item!), { count: s.count || 1 }); return;
    case "warp": { const why = await host!.take({ ...(s.go ? { go: s.go } : {}), ...s.warp }); if (why) log.warn(`studio: warp: ${why}`); await wait(0.5); return; }
    case "wait": await wait(s.for || 1); return;
    case "heal": case "hurt": {
      const p = player.state();
      if (p?.life != null && p.maxLife != null) player.set({ life: s.kind === "hurt" ? Math.max(1, p.life - (s.value ?? 4)) : Math.min(p.maxLife, p.life + (s.value ?? p.maxLife)) });
      return;
    }
  }
}
/** One of the game's own events: Link's controller is the game's meanwhile. */
async function theirs(name: string): Promise<void> {
  const had = holds;
  while (holds) still(false);
  try {
    const r = await game.playEvent(name);
    log.info(`studio: the game's event ${name}: ${r.played ? "started" : r.why}`);
    if (r.played) await wait(1);
  } finally { for (let i = 0; i < had; i++) still(true); }
}
async function steps(l: readonly Step[], deep = 0): Promise<void> {
  for (const s of l) {
    if (deep > 8 || stopped) return;
    try { await act(s, false); } catch (e) { log.warn(`studio: a step (${s.kind}) failed: ${e}`); }
  }
}

// ---- the camera's way ----
/** The view at a time: a smooth curve through the keys between two cuts, at rest at both its ends. The studio's own
 *  preview (web/src/cine.js) does the same sum. */
export function viewAt(keys: readonly Key[], t: number): { eye: V3; look: V3; fov: number; roll: number } | null {
  if (!keys.length) return null;
  let i = 0;
  while (i < keys.length - 1 && keys[i + 1]!.t <= t) i++;
  const a = keys[i]!, b = keys[i + 1], flat = (k: Key) => [...k.eye, ...k.look, k.fov, k.roll ?? 0];
  const out = (v: number[]) => ({ eye: [v[0], v[1], v[2]] as unknown as V3, look: [v[3], v[4], v[5]] as unknown as V3, fov: v[6]!, roll: v[7]! });
  if (!b || b.cut || t <= a.t) return out(flat(a));
  const p = i > 0 && !a.cut ? keys[i - 1]! : null, n = keys[i + 2] && !keys[i + 2]!.cut ? keys[i + 2]! : null;
  const d = b.t - a.t, u = (t - a.t) / d, A = flat(a), B = flat(b), P = p && flat(p), N = n && flat(n);
  const u2 = u * u, u3 = u2 * u;
  return out(A.map((x, k) => {
    const y = B[k]!, m0 = P ? (y - P[k]!) / (b.t - p!.t) * d : 0, m1 = N ? (N[k]! - x) / (n!.t - a.t) * d : 0;
    return (2 * u3 - 3 * u2 + 1) * x + (u3 - 2 * u2 + u) * m0 + (3 * u2 - 2 * u3) * y + (u3 - u2) * m1;
  }));
}

let showing: { id: string; t: number } | null = null, stopped = false;
/** A cutscene that plays wherever Link stands, turned from where its points have him to where he is. */
function around(c: Cutscene): Cutscene {
  const p = player.state()?.position, yaw = player.actor()?.rotation?.yaw;
  if (!c.from || !p) return c;
  const f = c.from, by = (yaw ?? f.yaw) - f.yaw, a = by * D, to = (q: V3): V3 => { const x = q[0] - f.at[0], z = q[2] - f.at[2]; return [p.x + x * Math.cos(a) + z * Math.sin(a), p.y + q[1] - f.at[1], p.z - x * Math.sin(a) + z * Math.cos(a)]; };
  return { ...c, keys: c.keys.map((k) => ({ ...k, eye: to(k.eye), look: to(k.look) })), cues: c.cues.map((s) => ({ ...s, ...(s.at ? { at: to(s.at) } : {}), ...(s.face !== undefined ? { face: wrap(s.face + by) } : {}) })) };
}
/** Plays one of the project's cutscenes by its id; `soon` is told a moment before its end, or as it is skipped. */
export async function film(id: string, soon?: () => void): Promise<void> {
  const c = cutscenes.find((x) => x.id === id);
  if (!c) { log.warn(`studio: no cutscene ${id} in this build`); return; }
  stopped = false;
  await play(c, 0, soon);
}
/** Plays a cutscene to its end. */
export async function play(c0: Cutscene, from = 0, soon?: () => void): Promise<void> {
  const c = around(c0);
  const where = scenesOf.find((s) => s.id === c.scene);
  if (!c.from && where && game.state().map !== where.map) { const why = await host!.take({ scene: c.scene }); if (why) { log.warn(`studio: ${c.name}: ${why}`); return; } }
  log.info(`studio: the cutscene ${c.name} starts`);
  let view: CameraOverride | null = null, hud: Handle | null = null, skip: ReturnType<typeof game.skipPrompt> | null = null, skipped = false;
  let t = from, next = 0, held = 0, open = 0;
  still(true);
  let reel: Reel | null = null;
  if (c.reel) {
    hush.on++;
    // (the film's origin is where Link stands, and its front is his)
    const p = player.state()?.position, here = (): { at: [number, number, number]; yaw: number } => ({ at: p ? [p.x, p.y, p.z] : [0, 0, 0], yaw: player.actor()?.rotation?.yaw ?? 0 });
    try { reel = await Reel.open(c.reel, here, host!.put); } catch (e) { log.warn(`studio: ${c.name}: its film could not be read: ${e}`); hush.on--; still(false); return; }
  }
  const filmed = (at: number): ReturnType<typeof viewAt> => { const v = reel?.step(at); return v ?? viewAt(c.keys, at); };
  const me = { id: c.id, t };
  showing = me; skipping = false;
  while (next < c.cues.length && (c.cues[next]!.t ?? 0) < from) next++;
  try {
    if (c.keys.length || reel?.camera) { const k = filmed(t)!; view = camera.override({ fov: k.fov, blendSeconds: from || reel || c.keys[0]!.cut ? 0 : 0.7 }); view.setPosition(point(k.eye)); view.setTarget(point(k.look)); }
    try { hud = hideGameHud(); } catch { /* (this build keeps it) */ }
    if (!c.noBars) ui.bars = true;
    if (!c.noSkip && has("game.skipPrompt")) { try { skip = game.skipPrompt(); skip.skipped.on(() => { skipped = true; }); } catch { skip = null; } }
    const cue = (s: Step, quick: boolean): void => {
      const holdsIt = !quick && s.kind === "text" && !s.for;
      if (holdsIt) held++;
      open++;
      act(s, quick).catch((e) => log.warn(`studio: a cue (${s.kind}) failed: ${e}`)).finally(() => { open--; if (holdsIt) held--; });
    };
    await during((dt) => {
      if (skipped || stopped) return true;
      if (!held) t += dt;
      me.t = t;
      if (soon && t >= c.length - 0.65) { soon(); soon = undefined; }
      while (next < c.cues.length && (c.cues[next]!.t ?? 0) <= t && !held) cue(c.cues[next++]!, false);
      const k = filmed(Math.min(t, c.length));
      if (k && view) {
        let { eye, look } = k;
        if (shake && shake.left > 0) { const p = shake.power * 0.12 * shake.left / shake.all, j = () => (Math.random() - 0.5) * p; const o: V3 = [j(), j(), j()]; eye = [eye[0] + o[0], eye[1] + o[1], eye[2] + o[2]]; look = [look[0] + o[0], look[1] + o[1], look[2] + o[2]]; }
        if (Math.hypot(eye[0] - look[0], eye[1] - look[1], eye[2] - look[2]) < 0.02) look = [look[0], look[1], look[2] + 0.05];
        view.setPosition(point(eye)); view.setTarget(point(look)); view.setFov(Math.max(5, Math.min(140, k.fov)));
        if (has("camera.override.roll")) view.setRoll(k.roll);
      }
      return t >= c.length && !held;
    });
    if (skipped) {
      soon?.();
      // (what stays after it is done all the same: who stands where, what is gone, what is remembered)
      log.info(`studio: ${c.name} was skipped`);
      skipping = true;
      await during(() => open === 0);
      for (const s of c.cues.slice(next)) if (["flag", "vanish", "appear", "link", "spawn"].includes(s.kind)) await act({ ...s, play: undefined } as Step, true).catch(() => {});
    }
    // (he is put down where he stood while the picture is still the film's last, and the height is forgotten)
    if (reel) { reel.land(); let down = 0; await during((dt) => { reel!.hold(); filmed(c.length); down += dt; return down > 0.5; }); }
  } finally {
    if (reel) hush.on--;
    skipping = false; shake = null; showing = null;
    reel?.end(); wipe(); letGo();
    for (const x of [view, hud, skip]) { try { x?.release(); } catch { /* (given back already) */ } }
    still(false);
    log.info(`studio: the cutscene ${c.name} ends`);
  }
}

// ---- events ----
const queue: StoryEvent[] = [], visited = new Set<string>(), armed = new Set<string>(), beaten = new Map<string, Set<string>>();
let busy: string | null = null, prompt: { e: StoryEvent; show: Handle | null; off: Subscription; hit: boolean } | null = null;
function may(e: StoryEvent): boolean {
  if (e.repeat === "once" && memory().done[e.id]) return false;
  if (e.repeat === "visit" && visited.has(e.id)) return false;
  return (e.if ?? []).every((c) => {
    let yes = false;
    if (c.kind === "flag") yes = flag(c.flag!) >= (c.value || 1);
    else if (c.kind === "item") { try { yes = (items.held(named(c.item!)) ?? 0) >= (c.value || 1); } catch { yes = false; } }
    else if (c.kind === "age") yes = game.state().age === c.age;
    else if (c.kind === "hour") { const n = game.state().timeOfDay, a = c.from ?? 0, b = c.to ?? 24; yes = typeof n === "number" && (a <= b ? n >= a && n < b : n >= a || n < b); }
    return yes !== !!c.not;
  });
}
const here = (e: StoryEvent): boolean => !e.scene || (scenesOf.find((s) => s.id === e.scene)?.map === game.state().map && host!.where() === e.scene);
/** An event set off: done now, or after the one that is under way. */
function fire(e: StoryEvent): void {
  if (queue.includes(e) || busy === e.id || queue.length > 15 || !may(e)) return;
  visited.add(e.id);
  if (e.on.delay) { void wait(e.on.delay).then(() => { if (may({ ...e, repeat: e.repeat === "visit" ? "always" : e.repeat })) queue.push(e); }); return; }
  queue.push(e);
}
async function run(e: StoryEvent): Promise<void> {
  busy = e.id; stopped = false;
  log.info(`studio: the event ${e.name} starts`);
  if (e.repeat === "once") { memory().done[e.id] = 1; keep(); }
  if (!e.free) still(true);
  try { await steps(e.do); } finally {
    if (!e.free) still(false);
    letGo(); ui.say = null;
    if (ui.fade.on) ui.fade = { ...ui.fade, on: false, over: 0.6 };
    busy = null;
    log.info(`studio: the event ${e.name} ends`);
  }
}
const inBox = (p: { x: number; y: number; z: number }, t: Thing): boolean => {
  const s = t.size!, a = -t.yaw * D, dx = p.x - t.at[0], dz = p.z - t.at[2], y = p.y - t.at[1];
  return Math.abs(dx * Math.cos(a) + dz * Math.sin(a)) <= s[0] / 2 && Math.abs(-dx * Math.sin(a) + dz * Math.cos(a)) <= s[2] / 2 && y >= -0.3 && y <= s[1];
};
/** A trigger that holds: it sets its event off as it begins, and is ready again once it is over. */
function edge(e: StoryEvent, on: boolean): void {
  if (!on) armed.delete(e.id);
  else if (!armed.has(e.id) && may(e)) { armed.add(e.id); fire(e); }
}
function ask(e: StoryEvent | null): void {
  if (prompt?.e === e) return;
  if (prompt) { prompt.off.off(); try { prompt.show?.release(); } catch { /* (gone) */ } prompt = null; }
  if (!e) return;
  let show: Handle | null = null;
  try { show = showActionPrompt("A", e.on.prompt || "Check"); } catch { /* (this build's ring shows none) */ }
  const me = { e, show, hit: false, off: pad.intercept((d) => { if (d.buttons.a) { if (!was.a) me.hit = true; d.buttons.a = false; } }) };
  prompt = me;
}
let look = 0, since = 0, arrived = false;
function watch(): void {
  const p = player.state()?.position;
  if (!p) return;
  let near: StoryEvent | null = null, best = 1e9;
  for (const e of events) {
    if (!here(e)) { armed.delete(e.id); continue; }
    const o = e.on, t = o.object ? things[o.object] : undefined;
    if (o.kind === "enter") { if (!arrived) fire(e); }
    else if (o.kind === "area") { if (t?.size) edge(e, inBox(p, t)); }
    else if (o.kind === "check") { if (t && shown(o.object!) && may(e)) { const at = found.has(o.object!) ? actors.info(actorOf(o.object!)!)?.position ?? point(t.at) : point(t.at), d = Math.hypot(at.x - p.x, at.z - p.z); if (d < (o.range || 2) && Math.abs(at.y - p.y) < 2.5 && d < best) { best = d; near = e; } } }
    else if (o.kind === "flag") edge(e, !!o.flag && flag(o.flag) >= 1);
    else if (o.kind === "defeat") for (const id of o.objects ?? []) if (!found.has(id) && !beaten.get(e.id)?.has(id)) actorOf(id);
  }
  arrived = true;
  ask(busy || queue.length ? null : near);
}

/** The project's events and cutscenes, from now on. */
export function tell(d: Data, h0: Host): void {
  load(d); scenesOf = d.scenes; host = h0;
  actors.died.on((a) => {
    for (const e of events) {
      if (e.on.kind !== "defeat" || !here(e)) continue;
      const got = beaten.get(e.id) ?? new Set<string>();
      beaten.set(e.id, got);
      if (e.on.objects?.length) { for (const id of e.on.objects) if (found.get(id) === a.key) got.add(id); if (e.on.objects.every((id) => got.has(id))) { beaten.delete(e.id); fire(e); } }
      else if (e.on.actor && (a.file === e.on.actor || a.type === e.on.actor)) { got.add(a.key); if (got.size >= (e.on.count || 1)) { beaten.delete(e.id); fire(e); } }
    }
  });
  items.granted.on((g) => { for (const e of events) if (e.on.kind === "item" && e.on.item && here(e) && (named(e.on.item) === g.item || (e.on.item.startsWith("my:") && g.item.endsWith("_" + e.on.item.slice(3))))) fire(e); });
  h0.onSong((id) => { for (const e of events) if (e.on.kind === "song" && e.on.song === id && here(e)) fire(e); });
  storage.save.loaded.on(() => { kept = null; visited.clear(); armed.clear(); });
  game.frame.on((f) => {
    const s = game.state();
    was = now; now = { ...pad.state().buttons } as unknown as Buttons;
    if (s.mode === "title" || (s.loading && showing)) { if (busy || showing) { stopped = true; ui.say = null; } } else if (!showing && !busy) stopped = false;
    // (a pause menu holds everything as it is; a load lets what is under way go on after it)
    if (s.mode !== "play" || s.loading) { since = 0; if (stopped) step(f.dt); draw(); return; }
    clock += f.dt;
    if (s.map !== map) { map = s.map ?? null; found.clear(); taken.clear(); visited.clear(); armed.clear(); beaten.clear(); arrived = false; since = 0; ask(null); }
    if (leant && clock - leant > 20) { lean = 0; leant = 0; }
    step(f.dt);
    if (player.state() && h0.settled()) since += f.dt; else since = 0;
    if (since > 0.4 && clock >= look) { look = clock + 0.15; arrange(); if (!busy) watch(); }
    if (prompt?.hit) { const e = prompt.e; ask(null); fire(e); }
    if (since > 0.4 && !busy && queue.length) { ask(null); void run(queue.shift()!).catch((e) => log.warn(`studio: ${e}`)); }
    draw();
  });
}
function step(dt: number): void {
  if (shake) shake.left = Math.max(0, shake.left - dt);
  for (const p of pinned.values()) { if (p.at) actors.setPosition(p.actor, point(p.at)); if (p.yaw !== undefined) actors.setRotation(p.actor, { yaw: p.yaw, pitch: 0, roll: 0 }); }
  const l = tasks; tasks = [];
  for (const t of l) { let over = true; try { over = t.run(dt); } catch (e) { log.warn(`studio: ${e}`); } if (over || stopped) t.done(); else tasks.push(t); }
}
function load(d: Partial<Data>): void {
  if (d.cutscenes) cutscenes = d.cutscenes as Cutscene[];
  if (d.events) events = d.events as StoryEvent[];
  if (d.things) things = d.things as { [id: string]: Thing };
  if (d.own) own = d.own;
}

// ---- what the studio asks of it while it plays ----
export function playNow(c: Cutscene, from: number): { playing: string } {
  if (busy || showing) throw new Error(`${showing ? "a cutscene" : "an event"} is under way: wait for its end`);
  if (c.film) { // (its tracks and models are files of the build)
    const built = cutscenes.find((x) => x.id === c.id && x.film === c.film && x.reel);
    if (!built) throw new Error("its film from Blender is newer than the running game: apply the changes to the playtest first");
    c = { ...c, reel: built.reel!, cues: [...c.cues, ...built.cues.filter((s) => s.own)].sort((a, b) => (a.t ?? 0) - (b.t ?? 0)) };
  }
  busy = "studio";
  void play(c, from).catch((e) => log.warn(`studio: ${e}`)).finally(() => { busy = null; });
  return { playing: c.id };
}
export function runNow(id: string, d: Partial<Data>): { started: string } {
  const keepTalk = new Map(events.flatMap((e) => e.do.map((s) => [s.text, s.talk] as const)));
  load(d);
  for (const e of events) for (const s of e.do) if (s.box === "game") { const t = keepTalk.get(s.text); if (t) s.talk = t; }
  const e = events.find((x) => x.id === id);
  if (!e) throw new Error(`no event ${id}`);
  if (!queue.includes(e)) queue.push(e);
  return { started: e.name };
}
export function state(forget: boolean): unknown {
  if (forget) { kept = { flags: {}, done: {}, things: {} }; keep(); visited.clear(); armed.clear(); beaten.clear(); arrived = false; arrange(); }
  return { ...memory(), under: busy, cutscene: showing, waiting: queue.map((e) => e.id), here: host?.where() ?? null };
}
