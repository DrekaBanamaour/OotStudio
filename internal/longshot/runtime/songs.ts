// Made by OOT Studio: the project's own ocarina songs. The game's own songs are the game's to recognize; these are
// known by the notes the player plays while Link holds the ocarina, read off the controller.
import { has } from "longshot";
import game from "longshot/game";
import player from "longshot/player";
import actors from "longshot/actors";
import log from "longshot/log";
import { pad, press } from "longshot/input";
import gfx from "longshot/gfx";
import items from "longshot/items";
import { Box, Text, h, mount } from "longshot/ui";
import { hush } from "./hush.ts";
import { say } from "./ask.ts";

/** `notes`: by the buttons that play them in the usual layout, `l r a y x` from the lowest. */
export interface Song { id: string; name: string; notes: string[]; scenes: string[]; does: string; scene?: string; map?: string; go?: string; event?: string; glow?: string; text?: string; time?: string; film?: string; seat?: string }

const NOTES = ["l", "r", "a", "y", "x"] as const;
/** The game's other layout for playing (its option Swap Ocarina-Playing Controls, "Classic") has the two low notes on
 *  other buttons: this is which button plays each note there. */
const CLASSIC: { readonly [note: string]: string } = { l: "r", r: "b", a: "a", y: "y", x: "x" };
/** The option's value for that layout. The game's list names its two values Game and Performance and does not say which
 *  is which: Game is taken for the usual one until a run of the game has shown it. */
const classic = () => { try { return game.flags.enumValue("OptionData.OcarinaKeyAssign") === "Performance"; } catch { return false; } };
/** Seconds without a note after which a new tune begins. */
const PAUSE = 4;

/** Hears notes and says when the last of them are a song's: the longest, should two end alike. */
export class Ear {
  private heard: string[] = [];
  private last = -99;
  constructor(private songs: readonly Song[]) {}
  note(n: string, at: number): Song | null {
    if (at - this.last > PAUSE) this.heard = [];
    this.last = at;
    this.heard.push(n);
    if (this.heard.length > 8) this.heard.shift();
    let best: Song | null = null;
    for (const s of this.songs) {
      const from = this.heard.length - s.notes.length;
      if (from >= 0 && s.notes.every((x, i) => x === this.heard[from + i]) && (!best || s.notes.length > best.notes.length)) best = s;
    }
    if (best) this.heard = [];
    return best;
  }
  forget(): void { this.heard = []; }
}

/** What was heard and done lately, for the studio. */
export const played: { song: string; at: number; done: string }[] = [];
export let holding = false;

/** Whether Link holds the ocarina to his lips: his animations say so. */
function ocarina(): boolean {
  const me = player.actor();
  if (!me || !has("actors.animation")) return false;
  return (actors.animation(me.actor) ?? []).some((s) => s.name !== null && /ocarina|melody/i.test(s.name));
}

// ---- particles ----
interface Mote { shape: ReturnType<typeof gfx.world.billboard>; born: number; life: number; turn: number; out: number; speed: number; spin: number; white: boolean }
/** Told each time one of the project's songs has been played and done what it does. */
const told: ((id: string) => void)[] = [];
export const onSong = (f: (id: string) => void): void => { told.push(f); };

let motes: Mote[] = [], around = { x: 0, y: 0, z: 0 }, lit = 0, drifted = 0;
let shade = ["#ffffff", "#ffffff"];
/** How many lights are out now. */
export const lights = (): number => motes.length;
/** Lights in the song's colour that rise and turn around Link, for some seconds. */
export function glow(color: string, now = drifted): void {
  shade = ["#ffffff", color.slice(0, 7)];
  const p = player.state()?.position;
  if (!p || !has("gfx.world.billboard")) return;
  around = { x: p.x, y: p.y, z: p.z };
  for (const m of motes) m.shape.release();
  motes = [];
  for (let i = 0; i < 56; i++) {
    const out = 0.35 + Math.random() * 1.1, turn = Math.random() * Math.PI * 2;
    motes.push({ shape: gfx.world.billboard(around, { image: "media/studio-glow.png", size: 0.06 + Math.random() * 0.2, color: (i % 4 ? color.slice(0, 7) : "#ffffff") + "00", maxDistance: 80 }),
      born: now + Math.random() * 2.2, life: 1.6 + Math.random() * 1.6, turn, out, speed: 0.5 + Math.random() * 0.8, spin: 0.6 + Math.random() * 1.2, white: i % 4 === 0 });
  }
}
function drift(now: number): void {
  drifted = now;
  if (!motes.length || now < lit) return;
  lit = now + 1 / 40;
  motes = motes.filter((m) => {
    const t = (now - m.born) / m.life;
    if (t >= 1) { m.shape.release(); return false; }
    if (t < 0) return true;
    const a = m.turn + m.spin * (now - m.born), r = m.out * (1 - 0.35 * t);
    m.shape.moveTo({ x: around.x + Math.cos(a) * r, y: around.y + 0.05 + m.speed * (now - m.born), z: around.z + Math.sin(a) * r });
    const light = Math.min(1, t * 5, (1 - t) * 2.5) * (0.75 + 0.25 * Math.sin(now * 9 + m.turn * 3));
    m.shape.setStyle({ color: shade[m.white ? 0 : 1]! + Math.round(255 * light).toString(16).padStart(2, "0") });
    return true;
  });
}

/** Says over the picture which song it was. */
function named(s: Song): void {
  const ink = { font: "game", color: "#f6efff", textAlign: "center" } as const;
  try {
    mount(h(Box, { style: { size: { width: 1100 }, display: "flex", flexDirection: "column", alignItems: "center", gap: 6, enter: { duration: .5, opacity: 0 }, exit: { duration: .6, opacity: 0 } } },
      h(Text, { style: { ...ink, fontWeight: 500, fontSize: 44 } }, s.name)), { surface: "hud", region: "top", stack: false, for: 3.5, margin: 90 });
  } catch (e) { log.warn(`studio: the song's name: ${e}`); }
}

/** The songs of the game's own the project does without are forgotten, and those whose places its own have are known: in
 *  each save once it is played. */
let forgot = "";
const given = new Set<string>();
function forget(quiet: readonly string[], known: readonly string[]): void {
  const map = game.state().map ?? "";
  if (forgot === map || !map) return;
  forgot = map;
  for (const k of known) try { if (items.held(k) === 0 && !given.has(k)) { given.add(k); void items.grant(k).finally(() => given.delete(k)); } } catch (e) { log.warn(`studio: ${k}: ${e}`); }
  for (const q of quiet) try { if ((items.held(q) ?? 0) > 0 && !items.remove(q)) forgot = ""; } catch (e) { log.warn(`studio: ${q}: ${e}`); }
}

/** Listens for the songs; `take` leads to a scene or a map. */
export function listen(songs: readonly Song[], where: () => string | null, take: (s: Song) => Promise<string | null>, turn: (kind: string, show?: string) => Promise<string>, quiet: readonly string[] = [], known: readonly string[] = []): void {
  if (!songs.length || !has("input.pad.state")) return;
  const ear = new Ear(songs);
  let clock = 0, next = 0, down = new Set<string>(), waiting: { song: Song; until: number; away: number; name: number; game: boolean } | null = null;
  // (the game knows it: one of its own, or one of the project's in the place of one. It has Link play it back and says its
  // name by itself, and ends the tune)
  game.songPlayed.on((p) => {
    ear.forget();
    const s = songs.find((x) => x.seat === p.song);
    if (s && !waiting && (!s.scenes.length || s.scenes.includes(where() ?? ""))) waiting = { song: s, until: 0, away: 0, name: 0, game: true };
    if (!waiting) return;
    log.info(`studio: the game plays ${waiting.song.name} back`);
    waiting.game = true; waiting.away = clock + 22; waiting.until = clock + 50;
  });
  game.frame.on((f) => {
    clock += f.dt;
    drift(clock);
    if ((quiet.length || known.length) && game.state().mode === "play" && !game.state().loading && player.state()) forget(quiet, known);
    if (clock >= next) { next = clock + 0.1; const now = ocarina(); if (now !== holding) { holding = now; ear.forget(); } }
    const b = pad.state().buttons as unknown as Record<string, boolean>, other = holding && classic(), now = new Set<string>(NOTES.filter((k) => b[other ? CLASSIC[k]! : k]));
    if (holding && !waiting) {
      for (const k of now) {
        if (down.has(k)) continue;
        const s = ear.note(k, clock);
        if (s && (!s.scenes.length || s.scenes.includes(where() ?? ""))) {
          log.info(`studio: the song ${s.name} was played`);
          if (s.glow) { try { glow(s.glow, clock); } catch (e) { log.warn(`studio: particles: ${e}`); } }
          waiting = { song: s, until: clock + 30, away: clock + 3.5, name: clock + 1, game: false };
        }
      }
    }
    down = now;
    if (!waiting) return;
    const w = waiting;
    if (w.name && clock >= w.name) { w.name = 0; if (!w.game) named(w.song); } // (the game does not know it: the studio says which it was)
    if (holding && clock >= w.away) { press("b"); w.away = clock + 1.5; } // (he puts the ocarina away, then it happens)
    const g = game.state();
    if (!holding && g.mode === "play" && !g.loading && player.state()) {
      waiting = null;
      hush.on++;
      void act(w.game && /^you played/i.test(w.song.text ?? "") ? { ...w.song, text: undefined } as unknown as Song : w.song, take, turn).finally(() => { game.after(0.5, () => { hush.on--; }); }).then((done) => { played.push({ song: w.song.id, at: clock, done }); if (played.length > 20) played.shift(); for (const f of told) f(w.song.id); });
    } else if (clock > w.until) {
      waiting = null;
      played.push({ song: w.song.id, at: clock, done: "Link did not put the ocarina away in time" });
    }
  });
}

async function act(s: Song, take: (s: Song) => Promise<string | null>, turn: (kind: string, show?: string) => Promise<string>): Promise<string> {
  if (s.text) await say(s.text);
  if (s.does === "time") return await turn(s.time ?? "", s.film);
  if (s.does === "warp") return await take(s) ?? "warped";
  if (s.does === "event" && s.event) { const r = await game.playEvent(s.event); return r.played ? "started " + s.event : r.why ?? "refused"; }
  if (s.does === "heal") { const p = player.state(); return p?.maxLife && player.set({ life: p.maxLife }) ? "healed" : "not healed"; }
  return "nothing to do";
}
