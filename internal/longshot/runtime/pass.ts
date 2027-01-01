// Made by OOT Studio: how Link goes through an exit. He walks on the way he was going while the picture goes dark, the map
// changes behind the dark, and he walks in on the other side as it clears. (The game's own exits have him walk to a marker of
// theirs; an area of the project's has none, and he would turn back for one.)
import type { Subscription } from "longshot";
import { has } from "longshot";
import camera from "longshot/camera";
import game from "longshot/game";
import { pad } from "longshot/input";
import log from "longshot/log";
import player from "longshot/player";
import { Box, h, mount, type Mounted } from "longshot/ui";

export type Way = { x: number; z: number };
let hold: Subscription | null = null, way: Way | null = null, dark: Mounted | null = null, turn = 0;
const wait = (s: number): Promise<void> => new Promise((done) => { game.after(s, () => done()); });
const DARK = .5, CLEAR = .65, IN = .85, STRIDE = .82;

/** Has Link walk a way, whatever the player holds; null gives the controller back. */
function walk(w: Way | null): void {
  way = w;
  if (!w) { hold?.off(); hold = null; return; }
  if (hold || !has("input.pad.intercept")) return;
  hold = pad.intercept((d) => {
    for (const b of Object.keys(d.buttons) as (keyof typeof d.buttons)[]) d.buttons[b] = false;
    d.right.x = 0; d.right.y = 0;
    const c = camera.state(), fx = c ? c.target.x - c.position.x : 0, fz = c ? c.target.z - c.position.z : 0, n = Math.hypot(fx, fz);
    if (!way || n < 1e-3) { d.left.x = 0; d.left.y = 0; return; }
    // (the stick goes by the camera: up is away from it)
    d.left.y = (way.x * fx + way.z * fz) / n * STRIDE;
    d.left.x = (way.z * fx - way.x * fz) / n * STRIDE;
  });
}
function curtain(on: boolean): void {
  if (on && !dark) {
    dark = mount(h(Box, { style: { position: "absolute", inset: { left: -960, top: -540 }, size: { width: 3840, height: 2160 }, background: "#000000", enter: { duration: DARK, opacity: 0, easing: "ease-in" }, exit: { duration: CLEAR, opacity: 0, easing: "ease-out" } } }), { surface: "hud", stack: false, hideWithGame: false });
  } else if (!on && dark) { const d = dark; dark = null; d.unmount(); }
}

/** Which way through a door he goes: the one he is moving, along the door's own line. */
export function through(yaw: number, at: { x: number; z: number }, middle: readonly number[]): Way {
  const a = yaw * Math.PI / 180, n = { x: Math.sin(a), z: Math.cos(a) }, v = player.state()?.velocity;
  let d = v ? v.x * n.x + v.z * n.z : 0;
  if (Math.abs(d) < .3) d = (middle[0]! - at.x) * n.x + (middle[2]! - at.z) * n.z; // (standing: on towards its middle)
  return d < 0 ? { x: -n.x, z: -n.z } : n;
}

/** Link goes out by `out`; `go` changes the map; he comes in the way he faces there. */
export async function pass(out: Way, go: () => Promise<string | null>, ready: (seconds: number) => Promise<boolean>): Promise<string | null> {
  const mine = ++turn, from = game.state().map;
  const end = (why: string | null): string | null => { if (mine === turn) { walk(null); curtain(false); } return why; };
  try {
    walk(out);
    curtain(true);
    await wait(DARK + .12);
    let why: string | null = null;
    for (let i = 0; i < 4; i++) { why = await go(); if (!why) break; await wait(.7); } // (an event still on refuses the next)
    if (why) return end(why);
    walk(null);
    for (let i = 0; i < 90 && mine === turn && game.state().map === from; i++) await wait(.25);
    if (mine !== turn) return null;
    if (game.state().map === from) return end("the map did not change");
    await ready(40);
    await wait(.15);
    const yaw = player.actor()?.rotation?.yaw;
    if (yaw !== undefined && mine === turn) walk({ x: Math.sin(yaw * Math.PI / 180), z: Math.cos(yaw * Math.PI / 180) });
    curtain(false);
    await wait(IN);
    return end(null);
  } catch (e) { log.warn(`studio: the way through: ${e}`); return end(String(e)); }
}
/** Whether Link is on his way through an exit. */
export const passing = (): boolean => dark !== null || hold !== null;
