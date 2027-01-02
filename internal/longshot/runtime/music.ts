// Made by OOT Studio: the music of the project's own areas. The game's own is silent there by a placement of the game's.
import { has, type Sound, type Voice } from "longshot";
import audio from "longshot/audio";
import game from "longshot/game";
import log from "longshot/log";
import { holding } from "./songs.ts";
import { dawning } from "./days.ts";
import { hush } from "./hush.ts";

export interface AreaMusic { map: string; out: string; loop?: string; at?: number; volume: number; fade: number; morning?: string; cuts?: Cuts }
/** Files it can go on from, `name` and its number, each beginning at `at`; it comes round from `end` to `start`. */
interface Cuts { name: string; at: number[]; start: number; end: number }

const load = (f: string): Sound => audio.load(f, { stream: f.endsWith(".ogg") });
const DAWN = 5.75, LATE = 8, NIGHT = 18; // (the hours the game's own field sings its morning in)

/** One playing of a track. Its first sound has the start and then the loop over and over, minutes of it; when that is over
 *  the loop's own sound goes on, round and round. (One made before has `at`: its loop plays along unheard until then.)
 *  With `from` it goes on from there: `a` is the cut that begins next before it, run through unheard and fast up to there. */
class Playing {
  #a: Voice; #b: Voice | null = null; #loop: Sound | null; #t = 0; #m: AreaMusic; #gain = 0; #going = false; #rate: number; #run = 0; #cut = false; #turned = 0;
  constructor(m: AreaMusic, a: Sound, b: Sound | null, fade: number, from?: { at: number; cut: number }) {
    this.#m = m; this.#loop = b;
    this.#rate = 1 / Math.max(0.05, fade);
    this.#a = a.play({ volume: 0 });
    if (from) { this.#cut = true; this.#t = from.cut; this.#run = from.at; this.#a.setPitch(4); }
    else if (b && m.at !== undefined) this.#b = b.play({ loop: true, volume: 0 });
  }
  end(fade: number): void { this.#going = true; this.#rate = 1 / Math.max(0.05, fade); }
  /** Where in the track it is: seconds from its start, before it comes round. */
  where(): number {
    const c = this.#m.cuts, t = this.#b ? this.#t - this.#turned + (c?.start ?? 0) : this.#t;
    return !c || t < c.end ? t : c.start + (t - c.start) % (c.end - c.start);
  }
  /** False once it is over. */
  step(dt: number): boolean {
    if (this.#run) {
      this.#t += dt * 4;
      if (this.#t < this.#run) return this.#a.playing() || this.#t < this.#run;
      this.#run = 0; this.#a.setPitch(1);
    } else this.#t += dt;
    this.#gain = Math.max(0, Math.min(1, this.#gain + (this.#going ? -dt : dt) * this.#rate));
    const v = this.#gain * this.#m.volume, c = this.#m.cuts;
    if (this.#m.at !== undefined) {
      const over = this.#b ? Math.max(0, Math.min(1, (this.#t - this.#m.at - 0.5) / 0.4)) : 0;
      this.#a.setVolume(v * (1 - over));
      this.#b?.setVolume(v * over);
    } else if (this.#b) this.#b.setVolume(v);
    else if (!this.#going && this.#loop && (!this.#a.playing() || this.#cut && c && this.#t >= c.end)) { this.#b = this.#loop.play({ loop: true, volume: v }); this.#turned = this.#t; if (this.#cut) this.#a.stop(); }
    else this.#a.setVolume(v);
    if (this.#going && this.#gain <= 0) { this.#a.stop(); this.#b?.stop(); return false; }
    return this.#b !== null || this.#a.playing();
  }
}

export function music(l: AreaMusic[] | undefined): void {
  if (!l?.length || !has("audio.play")) return;
  const sounds = new Map<string, Sound | null>();
  const get = (f: string | undefined): Sound | null => {
    if (!f) return null;
    if (!sounds.has(f)) try { sounds.set(f, load(f)); } catch (e) { log.warn(`studio: ${f}: ${e}`); sounds.set(f, null); }
    const s = sounds.get(f) ?? null;
    if (s?.state() === "failed") { log.warn(`studio: ${f}: ${s.failure()}`); sounds.set(f, null); return null; }
    return s;
  };
  let now: AreaMusic | null = null, song: Playing | null = null, tune: Voice | null = null, loud = 0, hour: number | null = null, wait = 0, away = 0;
  // (it rests while Link has the ocarina out, and goes on from where it was; and while the card of a dawn is up, and begins after it)
  let cutWas = "", rested: { at: number; cut: number; file: string } | null = null, still = false, carded = false, sang = false, fade: number | null = null;
  const leaving: Playing[] = [];
  const stopTune = (): void => { tune?.stop(); tune = null; };
  game.frame.on((f) => {
    const s = game.state(), dt = Math.min(f.dt, 0.25), h = has("game.state.timeOfDay") ? s.timeOfDay as number | null : null;
    for (let i = leaving.length - 1; i >= 0; i--) if (!leaving[i]!.step(dt)) leaving.splice(i, 1);
    // (it goes on under a menu, a text or a cutscene in the area: only another place ends it, or the title. A door's short while
    // of loading does not)
    const here = s.mode !== "title" && s.mode !== "loading" && !s.loading ? l.find((m) => m.map === s.map) ?? null : null;
    away = here ? 0 : away + dt;
    const want = here ?? (away < 1.2 ? now : null);
    if (want !== now) {
      if (song) { song.end(now!.fade); leaving.push(song); song = null; }
      stopTune();
      now = want; wait = 0.3; hour = h; rested = null; sang = false; fade = null;
      if (!now) return;
      get(now.out); get(now.loop); get(now.morning);
      if (now.morning && h !== null && h >= DAWN && h < LATE) dawn();
      return;
    }
    if (!now) return;
    if (dawning()) {
      if (!carded) { carded = true; rested = null; if (song) { song.end(0.12); leaving.push(song); song = null; } if (tune) sang = true; stopTune(); }
      if (now.morning && h !== null && h >= DAWN && h < LATE) sang = true; // (a new day, however it came)
      hour = h;
      return;
    }
    if (carded) { // (the card is gone: the morning tune where the sun has just come up, else the track from its start)
      carded = false; wait = 0; fade = 0.2;
      if (sang) { sang = false; dawn(); return; }
    }
    if (holding || hush.on > 0) {
      if (song) {
        const c = now.cuts, at = song.where();
        song.end(0.25); leaving.push(song); song = null;
        if (c) {
          let i = 0;
          while (i < c.at.length - 1 && c.at[i + 1]! <= at) i++;
          if (cutWas && cutWas !== `${c.name}${i}.ogg`) { sounds.get(cutWas)?.release(); sounds.delete(cutWas); }
          cutWas = `${c.name}${i}.ogg`;
          rested = { at, cut: c.at[i]!, file: `${c.name}${i}.ogg` };
          get(rested.file);
          log.info(`studio: the music rests at ${at.toFixed(1)} s`);
        }
      }
      tune?.setVolume(0);
      hour = h; still = true;
      return;
    }
    const back = still; still = false;
    if (back) { wait = Math.min(wait, 0.05); fade = 0.35; }
    if (now.morning && h !== null && hour !== null && hour < DAWN && h >= DAWN && h < LATE && !tune) { // (the sun comes up on him)
      if (song) { song.end(2.5); leaving.push(song); song = null; }
      wait = 2; dawn();
    }
    hour = h;
    if (tune) {
      if (wait > 0) { wait -= dt; return; }
      loud = Math.min(1, loud + dt * (fade === null ? 2 : 5));
      tune.setVolume(loud * Math.min(1, now.volume));
      if (tune.playing()) return;
      tune = null; wait = 0.6;
    }
    // (a field that greets the sun is still at night, as the game's own is: its music ends at dusk and comes after the morning's tune)
    if (now.morning && h !== null && (h >= NIGHT || h < DAWN)) {
      if (song) { song.end(5); leaving.push(song); song = null; log.info("studio: night: the music ends"); }
      rested = null; fade = null;
      return;
    }
    if (wait > 0) { wait -= dt; return; }
    if (!song) {
      const from = rested, a = (from ? get(from.file) : null) ?? get(now.out), b = get(now.loop);
      if (!a || a.state() === "loading" || b?.state() === "loading") return;
      const cut = from && a === sounds.get(from.file) ? from : null;
      song = new Playing(now, a, b, fade ?? now.fade, cut ?? undefined);
      log.info(cut ? `studio: the music goes on from ${cut.at.toFixed(1)} s` : `studio: ${now.map}'s music plays`);
      rested = null; fade = null;
    } else if (!song.step(dt)) { song = null; wait = 8; } // (one that does not loop comes again after a rest)
  });
  function dawn(): void {
    const t = get(now!.morning);
    if (!t) return;
    loud = 0;
    tune = t.play({ volume: 0 });
    log.info("studio: the morning tune");
  }
}
