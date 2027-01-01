// Made by OOT Studio: the music of the project's own areas. The game's own is silent there by a placement of the game's.
import { has, type Sound, type Voice } from "longshot";
import audio from "longshot/audio";
import game from "longshot/game";
import log from "longshot/log";

export interface AreaMusic { map: string; out: string; loop?: string; at?: number; volume: number; fade: number; morning?: string }

const load = (f: string): Sound => audio.load(f, { stream: f.endsWith(".ogg") });
const DAWN = 5.75, LATE = 8; // (the hours the game's own field sings its morning in)

/** One playing of a track. Its first sound has the start and then the loop over and over, minutes of it; when that is over
 *  the loop's own sound goes on, round and round. (One made before has `at`: its loop plays along unheard until then.) */
class Playing {
  #a: Voice; #b: Voice | null = null; #loop: Sound | null; #t = 0; #m: AreaMusic; #gain = 0; #going = false; #rate: number;
  constructor(m: AreaMusic, a: Sound, b: Sound | null, fade: number) {
    this.#m = m; this.#loop = b;
    this.#rate = 1 / Math.max(0.05, fade);
    this.#a = a.play({ volume: 0 });
    if (b && m.at !== undefined) this.#b = b.play({ loop: true, volume: 0 });
  }
  end(fade: number): void { this.#going = true; this.#rate = 1 / Math.max(0.05, fade); }
  /** False once it is over. */
  step(dt: number): boolean {
    this.#t += dt;
    this.#gain = Math.max(0, Math.min(1, this.#gain + (this.#going ? -dt : dt) * this.#rate));
    const v = this.#gain * this.#m.volume;
    if (this.#m.at !== undefined) {
      const over = this.#b ? Math.max(0, Math.min(1, (this.#t - this.#m.at - 0.5) / 0.4)) : 0;
      this.#a.setVolume(v * (1 - over));
      this.#b?.setVolume(v * over);
    } else if (this.#b) this.#b.setVolume(v);
    else if (!this.#going && this.#loop && !this.#a.playing()) this.#b = this.#loop.play({ loop: true, volume: v });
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
      now = want; wait = 0.3; hour = h;
      if (!now) return;
      get(now.out); get(now.loop); get(now.morning);
      if (now.morning && h !== null && h >= DAWN && h < LATE) dawn();
      return;
    }
    if (!now) return;
    if (now.morning && h !== null && hour !== null && hour < DAWN && h >= DAWN && h < LATE && !tune) { // (the sun comes up on him)
      if (song) { song.end(2.5); leaving.push(song); song = null; }
      wait = 2; dawn();
    }
    hour = h;
    if (tune) {
      if (wait > 0) { wait -= dt; return; }
      loud = Math.min(1, loud + dt * 2);
      tune.setVolume(loud * Math.min(1, now.volume));
      if (tune.playing()) return;
      tune = null; wait = 0.6;
    }
    if (wait > 0) { wait -= dt; return; }
    if (!song) {
      const a = get(now.out), b = get(now.loop);
      if (!a || a.state() === "loading" || b?.state() === "loading") return;
      song = new Playing(now, a, b, now.fade);
      log.info(`studio: ${now.map}'s music plays`);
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
