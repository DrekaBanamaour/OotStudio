// Made by OOT Studio: words and questions in the game's own text window, and the controller kept for a window of the mod's.
import game from "longshot/game";
import { pad } from "longshot/input";
import log from "longshot/log";

const rest = (s: number): Promise<void> => new Promise((done) => { game.after(s, () => done()); });
/** Says something: `event` is one of the project's own, a text in the game's window. */
export async function say(event: string | undefined): Promise<void> {
  if (!event) return;
  const r = await game.playEvent(event);
  if (!r.played) log.warn(`studio: the text ${event}: ${r.why}`);
  else await rest(0.5);
}
/** Asks a question in the game's window: true for its first answer. */
export async function asked(event: string | undefined): Promise<boolean> {
  if (!event) return false;
  const f = game.flags;
  f.set(":SaidYes", 0); f.set(":SaidNo", 0);
  const r = await game.playEvent(event);
  if (!r.played) { log.warn(`studio: the question ${event}: ${r.why}`); return false; }
  for (let t = 0; t < 1800; t++) {
    await rest(0.1);
    if (f.get(":SaidYes") || f.get(":SaidNo")) { const yes = !!f.get(":SaidYes"); log.info(`studio: the player says ${yes ? "yes" : "no"}`); await rest(0.4); return yes; }
    if (game.state().mode === "title") return false;
  }
  return false;
}

type Buttons = { [b: string]: boolean };
export interface Press { hit(b: string): boolean; x: number; y: number; dt: number }
/** Keeps the controller for a window of the mod's until `step` gives an answer; `x` and `y` are a way pushed anew, or held a while. */
export async function keep<T>(step: (p: Press) => T | undefined, left: T): Promise<T> {
  let was: Buttons = { a: true, b: true, x: true, y: true }, way = "", since = 0, next = 0, stale = true;
  const hold = pad.intercept((e) => { e.cancel(); });
  try {
    return await new Promise<T>((done) => {
      const sub = game.frame.on((f) => {
        const s = pad.state(), b = { ...s.buttons } as unknown as Buttons, of = (v: number): number => Math.abs(v) > .5 ? Math.sign(v) : 0;
        let x = b.dpadRight ? 1 : b.dpadLeft ? -1 : of(s.left.x), y = b.dpadDown ? 1 : b.dpadUp ? -1 : -of(s.left.y);
        if (x) y = 0;
        const now = `${x},${y}`;
        // (a way held from before is none; one held on goes on by itself, faster after a while)
        if (!x && !y) stale = false;
        else if (stale) x = y = 0;
        else if (now !== way) { since = 0; next = .38; }
        else { since += f.dt; if (since < next) x = y = 0; else next = since + (since > 2 ? .035 : .08); }
        way = now;
        const w = was; was = b;
        let r: T | undefined;
        try { r = game.state().mode === "title" ? left : step({ hit: (k) => !!b[k] && !w[k], x, y, dt: f.dt }); } catch (e) { sub.off(); throw e; }
        if (r !== undefined) { sub.off(); done(r); }
      });
    });
  } finally {
    // (not before the button that ended it is up: else the game takes the press)
    for (let i = 0; i < 20 && Object.values(pad.state().buttons).some((x) => x === true); i++) await new Promise<void>((done) => { game.after(.05, () => done()); });
    hold.off();
  }
}
