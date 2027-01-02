// Made by OOT Studio: three days, and what tells of them: the clock at the foot of the picture, the card at each dawn, and
// two pages of the pause menu, the masks and the notebook. Its pictures (art/) are the studio's own.
import { has } from "longshot";
import game from "longshot/game";
import items from "longshot/items";
import log from "longshot/log";
import { pad } from "longshot/input";
import { Box, Canvas, Icon, Image, PauseMenu, Pressable, Text, createCanvas, createPausePage, h, mount, useState, type Draw, type Mounted, type UiNode } from "longshot/ui";

export interface Mask { name: string; item?: string; says?: string; where?: string }
/** `from` and `to`: hours from the first dawn. */
export interface Meeting { from: number; to: number; what: string }
export interface Person { name: string; where: string; says?: string; meets?: Meeting[] }
/** Pictures of the numerals, `dir` and the numeral (c for the colon), each `wide` times as wide as it is high. */
export interface Numerals { dir: string; wide: { [c: string]: number } }
/** `maps`: where the days go by. */
export interface Days { maps: string[]; numerals?: Numerals; clock?: boolean; cards?: boolean; masks?: Mask[]; people?: Person[]; minutes?: number; turns?: { [hour: string]: string } }

const DAWN = 6, NAMES = ["First", "Second", "Final"], SHORT = ["1st", "2nd", "Final"];
const PALE = "#f6efff", LINE = "#d6c3f5", DIM = "#a48fc9", FAINT = "#7d68a3", GOLD = "#ffd27a", ROSE = "#ff97a2", DEEP = "#150b24";
const art = (n: string): string => `art/${n}.png`;
let today = 0, last: number | null = null;
/** Which of the three days it is, from 0. */
export const day = (): number => today;

// ---- time turned by a song
let minutes = 0, slow = false, turns: { [hour: string]: string } = {}, turning = false, told: ((n: number) => void) | null = null;
/** How many real minutes a day is to take; 0: as the game has it. The studio holds its clock back to that in a playtest. */
export const pace = (): number => slow ? (minutes || 12) * 2 : minutes;

const since = (hour: number): number => (hour - DAWN + 24) % 24; // (hours from that day's dawn)
const left = (hour: number): number => (3 - today) * 24 - since(hour);

// ---- letters: the game's own, its title face for what stands out (the one of its menu fonts whose weight is 500)
const TITLE = { font: "game", fontWeight: 500 } as const, BODY = { font: "game", fontWeight: 400 } as const;
let numerals: Numerals | null = null;
/** Words with the game's ornate numerals in them, where the project has those. */
function Say(p: { text: string; size: number; color: string; drop?: boolean }): UiNode {
  const style = { ...TITLE, fontSize: p.size, lineHeight: 1, color: p.color, textWrapMode: "noWrap" } as const, n = numerals;
  if (!n) return h(Text, { style }, p.text);
  const tall = p.size * .80;
  return h(Box, { style: { display: "flex", flexDirection: "row", alignItems: "center" } }, (p.text.match(/[0-9:]+|[^0-9:]+/g) ?? []).map((w, i) => /[0-9:]/.test(w)
    ? [...w].map((c, k) => h(Image, { key: `${i}-${k}`, src: `${n.dir}${c === ":" ? "c" : c}.png`, fit: "fill", tint: p.color as `#${string}`, style: { size: { width: (n.wide[c] ?? .5) * tall, height: tall } } }))
    : h(Text, { key: i, style: { ...style, margin: { left: /^ /.test(w) ? p.size * .24 : 0, right: / $/.test(w) ? p.size * .24 : 0 } } }, w.trim())));
}

// ---- the clock: the sun goes over the dial by day, the moon by night; the day is on the crest before it
const canvas = createCanvas();
const W = 620, K = W / 1400, H = Math.round(440 * K), CX = 700 * K, CY = 342 * K, R = 222 * K;
function face(d: Draw, hour: number): void {
  const t = since(hour), night = t >= 12, late = left(hour) <= 12, part = (t % 12) / 12, at = Math.PI * (1 - part);
  d.image(art(late ? "clock-late" : "clock"), { x: 0, y: 0, w: W, h: 440 * K });
  // (the hours of this half that are gone: a thread of light the sun draws after it, thin where it began)
  const r = R - 24 * K, col = late ? "#ff5d73" : night ? "#a9bcff" : "#ffcb6b";
  for (let i = 0; i < 24; i++) { const a = Math.PI - (Math.PI - at) * i / 24, b = Math.PI - (Math.PI - at) * (i + 1.1) / 24; d.line({ x1: CX + Math.cos(a) * r, y1: CY - Math.sin(a) * r, x2: CX + Math.cos(b) * r, y2: CY - Math.sin(b) * r, color: `${col}${Math.round(40 + 200 * (i + 1) / 24).toString(16).padStart(2, "0")}` as `#${string}`, lineWidth: 1 + 3.2 * (i + 1) / 24 }); }
  d.image(art(night ? "moon" : "sun"), { x: CX + Math.cos(at) * r - 23, y: CY - Math.sin(at) * r - 23, w: 46, h: 46 });
}
const mid = (x: number, y: number, w: number, k: UiNode): UiNode => h(Box, { style: { position: "absolute", inset: { left: x - w / 2, top: y }, size: { width: w }, display: "flex", flexDirection: "column", alignItems: "center" } }, k);
function Clock(p: { hour: number }): UiNode {
  const rest = Math.ceil(left(p.hour)), late = rest <= 12, m = Math.floor(p.hour * 60 + .001) % 1440, g = Math.floor(m / 60), far = R + 146 * K;
  return h(Box, { style: { size: { width: W, height: H } } }, h(Canvas, { canvas, style: { size: { width: W, height: H } } }),
    mid(CX, CY - 31, 150, h(Say, { text: today === 2 ? "Final" : SHORT[today]!, size: today === 2 ? 26 : 32, color: PALE })),
    mid(CX, CY - 1, 120, h(Text, { style: { ...TITLE, fontSize: 15, lineHeight: 1, color: late ? ROSE : LINE } }, "Day")),
    mid(CX - far, CY - 20, 160, h(Say, { text: `${g % 12 === 0 ? 12 : g % 12}:${String(m % 60).padStart(2, "0")} ${g < 12 ? "AM" : "PM"}`, size: 22, color: PALE })),
    mid(CX + far, CY - 20, 160, h(Say, { text: `${rest} ${rest === 1 ? "hour" : "hours"}`, size: 22, color: late ? "#ffd9dc" : PALE })));
}

// ---- the card at dawn
const fill = { position: "absolute", inset: { left: 0, top: 0 } } as const;
function Card(p: { n: number; rest: number }): UiNode {
  const final = p.n === 2, glow = { enter: { duration: 1.1, delay: .5, opacity: 0 } } as const;
  return h(Box, { style: { ...fill, size: { width: 3840, height: 2160 }, background: "#050209", enter: { duration: .45, opacity: 0 }, exit: { duration: 1.3, opacity: 0 } } }, h(Box, { style: { ...fill, size: { width: 1920, height: 1080 }, display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center" } },
    h(Text, { style: { ...TITLE, fontSize: 46, color: final ? ROSE : LINE, ...glow } }, "Dawn of"),
    h(Image, { src: art(final ? "rule-late" : "rule"), style: { size: { width: 760, height: 51 }, margin: { top: 12, bottom: 2 }, enter: { duration: 1.2, delay: .35, scale: .2, opacity: 0 } } }),
    h(Text, { style: { ...TITLE, fontSize: 108, lineHeight: 1.15, color: PALE, enter: { duration: 1.3, delay: .7, opacity: 0 } } }, `The ${NAMES[p.n]} Day`),
    h(Image, { src: art(final ? "rule-late" : "rule"), style: { size: { width: 760, height: 51 }, margin: { top: 6, bottom: 12 }, rotate: 0, enter: { duration: 1.2, delay: .35, scale: .2, opacity: 0 } } }),
    h(Box, { style: { enter: { duration: 1.1, delay: 1.5, opacity: 0 } } }, h(Say, { text: `- ${p.rest} Hours Remain -`, size: 42, color: final ? ROSE : LINE }))));
}

// ---- what a song of time asks, and does
function Ask(p: { text: string; options: string[]; at: number }): UiNode {
  return h(Box, { style: { ...fill, size: { width: 3840, height: 2160 }, background: "#0502098c", enter: { duration: .2, opacity: 0 } } }, h(Box, { style: { ...fill, size: { width: 1920, height: 1080 }, display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center" } },
    h(Text, { style: { ...TITLE, fontSize: 46, color: PALE, textAlign: "center" } }, p.text),
    h(Image, { src: art("rule"), style: { size: { width: 760, height: 51 }, margin: { top: 8, bottom: 18 } } }),
    p.options.map((o, i) => h(Box, { key: o, style: { size: { width: 620, height: 64 }, display: "flex", alignItems: "center", justifyContent: "center", borderRadius: 32, background: i === p.at ? "#6b3fb0b0" : "transparent" } }, h(Text, { style: { ...TITLE, fontSize: 34, color: i === p.at ? PALE : DIM } }, o)))));
}
/** Which of some answers the player takes; the last of them on B. Link stands still meanwhile. */
async function ask(text: string, options: string[]): Promise<number> {
  let at = 0, was: { [b: string]: boolean } = { a: true, b: true }, leant = true;
  const up = mount(h(Ask, { text, options, at }), { surface: "hud", stack: false, hideWithGame: false });
  const held = pad.intercept((e) => { e.cancel(); });
  try {
    return await new Promise<number>((done) => {
      const sub = game.frame.on(() => {
        const s = pad.state(), b = { ...s.buttons } as unknown as { [b: string]: boolean }, hit = (k: string): boolean => !!b[k] && !was[k];
        const y = Math.abs(s.left.y) > .5 ? -Math.sign(s.left.y) : 0, step = hit("dpadDown") ? 1 : hit("dpadUp") ? -1 : leant ? 0 : y, mode = game.state().mode;
        leant = y !== 0;
        if (step) { at = (at + step + options.length) % options.length; up.update(h(Ask, { text, options, at })); }
        const end = hit("a") ? at : hit("b") || mode === "title" ? options.length - 1 : -1;
        was = b;
        if (end >= 0) { sub.off(); done(end); }
      });
    });
  } finally {
    up.unmount();
    // (not before the button is up: else the game takes the press)
    for (let i = 0; i < 20 && Object.values(pad.state().buttons).some((x) => x === true); i++) await rest(.05);
    held.off();
  }
}
const rest = (s: number): Promise<void> => new Promise((done) => { game.after(s, () => done()); });
/** Sets the clock by an event of the project's own, in the dark; `to` the hour and `n` the day it is then. */
async function go(event: string | undefined, to: number, n: number): Promise<string> {
  if (!event) return "this build has no event for it";
  turning = true;
  const dark = mount(h(Box, { style: { ...fill, size: { width: 3840, height: 2160 }, background: "#050209", enter: { duration: .6, opacity: 0 }, exit: { duration: .8, opacity: 0 } } }), { surface: "hud", stack: false, hideWithGame: false });
  try {
    await rest(.8);
    const r = await game.playEvent(event);
    if (!r.played) return r.why ?? "the game refused it";
    // (it is done once the clock says so, with Link in play again)
    for (let i = 0; i < 80; i++) {
      await rest(.25);
      const s = game.state(), t = s.timeOfDay;
      if (i > 2 && s.mode === "play" && !s.loading && typeof t === "number" && Math.abs((t - to + 36) % 24 - 12) < .6) { today = n; last = t; told?.(n); return `it is ${to}:00 of day ${n + 1}`; }
    }
    return "the clock did not turn";
  } finally { turning = false; last = null; dark.unmount(); }
}
/** What a song of time does: `back`, `slow` or `fast`. */
export async function turn(kind: string): Promise<string> {
  if (turning) return "time is turning already";
  const hour = game.state().timeOfDay;
  if (typeof hour !== "number") return "the game tells no hour now";
  if (kind === "slow") { slow = !slow; return slow ? "time passes at half its pace" : "time passes at its own pace"; }
  if (kind === "back") return await ask("Go back to the dawn of the First Day?", ["Yes", "No"]) === 0 ? await go(turns.back ?? turns["6"], 6, 0) : "the player let it be";
  const now = today * 24 + since(hour), list: { at: number; text: string }[] = [];
  for (let q = Math.floor(now / 6 + 1.05) * 6; q < 72 && list.length < 4; q += 6) {
    const n = Math.floor(q / 24), what = ["Dawn", "Noon", "Nightfall", "Midnight"][q % 24 / 6]!;
    list.push({ at: q, text: `${what} of the ${NAMES[n]} Day` });
  }
  if (!list.length) return "there is no later hour to go to";
  const q = list[await ask("Let time go on until...", [...list.map((x) => x.text), "Not now"])];
  return q ? await go(turns[String((q.at + DAWN) % 24)], (q.at + DAWN) % 24, Math.floor(q.at / 24)) : "the player let it be";
}

// ---- pages
/** One of the pictures, over its place. */
const Pic = (p: { src: string; w: number; h: number; x?: number; y?: number }): UiNode => h(Image, { src: art(p.src), fit: "fill", style: { position: "absolute", inset: { left: p.x ?? 0, top: p.y ?? 0 }, size: { width: p.w, height: p.h } } });
const held = (m: Mask): boolean => { if (!m.item) return false; try { return (items.held(m.item) ?? 0) > 0; } catch { return false; } };
const wears = (m: Mask): string => (m.item ?? "").replace("Item_Mask_", "Armor_Child_Mask_");
/** A mask chosen in the menu is put on once it is closed: the game takes no change of gear while it is paused. */
let chosen: Mask | null = null, on: string | null = null;

const S = 132, GAP = 8;
/** A control in a shape of its own: the kit would draw a square round what has the focus, which is cut away here. */
const Bare = (p: { w: number; h: number; label: string; name: string; first: boolean; pick: () => void; press: () => void; lit: boolean; children?: UiNode }): UiNode => h(Box, { style: { size: { width: p.w, height: p.h }, transition: { scale: .14 }, scale: p.lit ? 1.05 : 1 } },
  h(Box, { style: { ...fill, size: { width: p.w, height: p.h } } }, p.children),
  h(Box, { style: { ...fill, size: { width: p.w, height: p.h }, overflow: "clip" } }, h(Pressable, { label: p.label, focusKey: p.name, autoFocus: p.first, onFocus: p.pick, onPress: p.press, style: { position: "absolute", size: { width: p.w + 12, height: p.h + 12 }, translate: { x: -6, y: -6 } } })));
const Slot = (p: { mask: Mask; mine: boolean; worn: boolean; lit: boolean; first: boolean; pick: () => void; press: () => void }): UiNode => h(Bare, { w: S, h: S, label: p.mask.name, name: "mask-" + p.mask.name, first: p.first, pick: p.pick, press: p.press, lit: p.lit },
  h(Box, { style: { size: { width: S, height: S }, display: "flex", alignItems: "center", justifyContent: "center" } }, h(Pic, { src: "slot", w: S, h: S }),
    p.mine ? h(Icon, { item: p.mask.item!, style: { size: { width: 78, height: 78 } } }) : h(Image, { src: art("mask"), style: { size: { width: 88, height: 88 }, opacity: .8 } }),
    h(Pic, { src: p.lit ? "slot-lit" : "slot-line", w: S, h: S }),
    p.worn ? h(Image, { src: art("moon"), style: { position: "absolute", inset: { left: S - 52, top: S - 54 }, size: { width: 38, height: 38 } } }) : null));
function Masks(p: { list: Mask[]; stamp: number }): UiNode {
  const [at, pick] = useState(0), [, again] = useState(0), m = p.list[at] ?? p.list[0]!, mine = held(m), worn = (x: Mask): boolean => !!x.item && (chosen ? chosen === x : on === x.item);
  const wear = (x: Mask): void => { if (!held(x)) return; chosen = worn(x) ? { name: "" } : x; again((n) => n + 1); };
  const n = p.list.filter(held).length;
  return h(PauseMenu, { actions: mine ? [{ key: "wear", label: worn(m) ? "Take off" : "Put on", button: "x", onPress: () => wear(m) }] : [] } as Parameters<typeof PauseMenu>[0],
    h(Box, { style: { ...fill, size: { width: "100%", height: "100%" }, display: "flex", flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 56 } },
      h(Box, { style: { display: "flex", flexDirection: "column", alignItems: "center", gap: 16 } },
        h(Box, { style: { display: "flex", flexDirection: "row", alignItems: "baseline", justifyContent: "spaceBetween", size: { width: 6 * S + 5 * GAP } } }, h(Text, { style: { ...TITLE, fontSize: 36, color: PALE } }, "Masks"), h(Say, { text: `${n} / ${p.list.length}`, size: 28, color: LINE })),
        h(Box, { style: { display: "flex", flexDirection: "row", flexWrap: "wrap", gap: GAP, size: { width: 6 * S + 5 * GAP } } },
          p.list.map((x, i) => h(Slot, { key: x.name, mask: x, mine: held(x), worn: worn(x), lit: i === at, first: i === at, pick: () => pick(i), press: () => wear(x) })))),
      h(Box, { style: { size: { width: 500, height: 600 }, display: "flex", flexDirection: "column", alignItems: "center", padding: { left: 70, right: 70, top: 62, bottom: 66 } } },
        h(Pic, { src: "panel", w: 500, h: 600 }),
        h(Box, { style: { size: { width: 190, height: 190 }, display: "flex", alignItems: "center", justifyContent: "center" } }, mine ? h(Icon, { item: m.item!, style: { size: { width: 170, height: 170 } } }) : h(Image, { src: art("mask"), style: { size: { width: 180, height: 180 } } })),
        h(Text, { maxLines: 2, style: { ...TITLE, fontSize: 34, color: PALE, textAlign: "center", margin: { top: 10 } } }, m.name),
        h(Image, { src: art("rule-short"), style: { size: { width: 330, height: 38 }, margin: { top: 2, bottom: 8 } } }),
        h(Text, { style: { ...BODY, fontSize: 22, lineHeight: 1.35, color: mine ? LINE : DIM, textAlign: "center" } }, m.says ?? ""),
        h(Box, { style: { flexGrow: 1 } }),
        h(Text, { style: { ...BODY, fontSize: 20, color: worn(m) ? GOLD : mine ? PALE : FAINT, textAlign: "center" } }, worn(m) ? (chosen === m ? "You put it on as the menu closes." : "You are wearing it.") : mine ? "You have this mask." : m.where ? `Not found yet. ${m.where}` : "Not found yet."))));
}

const LW = 300, BW = 610, RH = 44;
/** Where someone can be met: a brush's stroke over those hours, which comes in to a point at both ends. */
function meets(g: Draw, l: Meeting[], now: number, lit: boolean): void {
  for (const m of l) {
    const a = m.from / 72 * BW, b = Math.max(a + 11, m.to / 72 * BW), w = b - a, y = RH / 2, k = Math.min(9, w * .42), t = lit ? 8.5 : 7;
    const top: [number, number][] = [], low: [number, number][] = [];
    for (let i = 0; i <= 12; i++) { const u = i / 12, e = Math.min(1, Math.min(u * w, (1 - u) * w) / k), v = t * Math.sin(e * Math.PI / 2) ** .8 * (1 + .09 * Math.sin(u * 9 + a)); top.push([a + u * w, y - v]); low.push([a + u * w, y + v * .94]); }
    const over = m.to <= now, on = m.from <= now && !over;
    g.path({ points: [...top, ...low.reverse()], closed: true, fill: over ? "#9a82c6a0" : on ? "#ffe0a0" : "#dcc0ff", fillTo: over ? "#6b549480" : on ? "#e99a3c" : "#9a5fe6", stroke: over ? "#cdb6f260" : "#fff8ffd0", lineWidth: lit && !over ? 1.8 : 1.2 } as Parameters<Draw["path"]>[0]);
  }
  const x = Math.max(0, Math.min(1, now / 72)) * BW; // (now)
  g.path({ points: [[x - 5, 0], [x + 5, 0], [x + 1.1, 9], [x + 1.1, RH - 9], [x + 5, RH], [x - 5, RH], [x - 1.1, RH - 9], [x - 1.1, 9]], closed: true, fill: "#ffd27af0" });
}
function Notebook(p: { people: Person[]; now: number }): UiNode {
  const [at, pick] = useState(0), q = p.people[at] ?? p.people[0]!, d = Math.min(2, Math.floor(p.now / 24));
  const clock = (n: number): string => { const v = (n + DAWN) % 24, m = Math.round((v % 1) * 60), g = Math.floor(v); return `${g % 12 === 0 ? 12 : g % 12}:${String(m).padStart(2, "0")} ${g < 12 ? "AM" : "PM"}`; };
  const next = (q.meets ?? []).find((m) => m.to > p.now);
  return h(PauseMenu, null, h(Box, { style: { ...fill, size: { width: "100%", height: "100%" }, display: "flex", flexDirection: "row", alignItems: "center", justifyContent: "center", gap: 44 } },
    h(Box, { style: { display: "flex", flexDirection: "column", gap: 4, size: { width: LW + BW + 12 } } },
      h(Box, { style: { display: "flex", flexDirection: "row", alignItems: "center", gap: 12, margin: { bottom: 6 } } }, h(Text, { style: { ...TITLE, fontSize: 34, color: PALE, size: { width: LW } } }, "Bombers' Notebook"),
        h(Box, { style: { display: "flex", flexDirection: "row", size: { width: BW } } }, [0, 1, 2].map((i) => h(Box, { key: i, style: { size: { width: BW / 3 }, display: "flex", alignItems: "center", justifyContent: "center" } }, h(Text, { style: { ...TITLE, fontSize: 24, color: i === d ? GOLD : DIM } }, `${SHORT[i]} Day`))))),
      p.people.map((w, i) => h(Bare, { key: w.name, w: LW + BW + 12, h: RH, label: w.name, name: "person-" + w.name, first: i === at, pick: () => pick(i), press: () => pick(i), lit: false },
        h(Box, { style: { size: { width: LW + BW + 12, height: RH }, display: "flex", flexDirection: "row", alignItems: "center", gap: 12 } },
          h(Box, { style: { size: { width: LW, height: RH }, display: "flex", alignItems: "center", padding: { left: 40 } } }, h(Pic, { src: i === at ? "row-lit" : "row", w: LW, h: RH }), h(Text, { maxLines: 1, style: { ...TITLE, fontSize: 21, color: i === at ? PALE : LINE } }, w.name)),
          h(Box, { style: { size: { width: BW, height: RH }, opacity: i === at ? 1 : .82 } }, h(Pic, { src: "band", w: BW, h: RH }), h(Canvas, { style: { ...fill, size: { width: BW, height: RH } }, onDraw: (g: Draw) => meets(g, w.meets ?? [], p.now, i === at) })))))),
    h(Box, { style: { size: { width: 440, height: 528 }, display: "flex", flexDirection: "column", alignItems: "center", padding: { left: 62, right: 62, top: 66, bottom: 62 } } },
      h(Pic, { src: "panel", w: 440, h: 528 }),
      h(Text, { maxLines: 2, style: { ...TITLE, fontSize: 33, color: PALE, textAlign: "center" } }, q.name),
      h(Text, { style: { ...BODY, fontSize: 20, color: GOLD, textAlign: "center", margin: { top: 4 } } }, q.where),
      h(Image, { src: art("rule-short"), style: { size: { width: 300, height: 35 }, margin: { top: 6, bottom: 8 } } }),
      h(Text, { style: { ...BODY, fontSize: 20, lineHeight: 1.35, color: LINE, textAlign: "center" } }, q.says ?? ""),
      h(Box, { style: { flexGrow: 1 } }),
      next ? h(Box, { style: { display: "flex", flexDirection: "column", alignItems: "center", gap: 4 } },
        h(Text, { style: { ...BODY, fontSize: 19, color: next.from <= p.now ? GOLD : DIM, textAlign: "center" } }, next.from <= p.now ? `Now, until ${clock(next.to)}` : `${SHORT[Math.min(2, Math.floor(next.from / 24))]} Day, ${clock(next.from)}`),
        h(Text, { style: { ...TITLE, fontSize: 21, lineHeight: 1.25, color: PALE, textAlign: "center" } }, next.what)) : h(Text, { style: { ...BODY, fontSize: 20, color: FAINT, textAlign: "center" } }, "Nothing more these three days."))));
}

export function days(d: Days | undefined): void {
  if (!d) return;
  numerals = d.numerals ?? null; minutes = d.minutes ?? 0; turns = d.turns ?? {};
  let clock: Mounted | null = null, card: Mounted | null = null, drawn = -1, seen = false, stamp = 0;
  const fail = (what: string, e: unknown): void => { log.warn(`studio: ${what}: ${e}`); };
  const show = (n: number): void => {
    if (!d.cards) return;
    try { card?.unmount(); card = mount(h(Card, { n, rest: (3 - n) * 24 }), { surface: "hud", stack: false, for: 5, hideWithGame: false }); } catch (e) { fail("the day's card", e); }
  };
  told = show;
  const page = (id: string, label: string, body: () => UiNode): void => {
    try {
      const p = createPausePage({ id, label }, { after: "items" }), up = p.mount(body() as Parameters<typeof p.mount>[0]);
      p.onEnter.on(() => { stamp++; up.update(body() as Parameters<typeof up.update>[0]); });
    } catch (e) { fail(`the page ${label}`, e); }
  };
  if (has("game.pauseMenu.addPage")) {
    if (d.masks?.length) page("masks", "Masks", () => h(Masks, { list: d.masks!, stamp }));
    if (d.people?.length) page("notebook", "Notebook", () => h(Notebook, { people: d.people!, now: today * 24 + since(game.state().timeOfDay ?? DAWN) }));
  }
  game.frame.on(() => {
    const s = game.state(), here = s.mode !== "title" && s.mode !== "loading" && d.maps.includes(s.map ?? ""), hour = s.timeOfDay ?? null;
    if (chosen && s.mode === "play" && !s.loading) { // (the menu is closed)
      const m = chosen; chosen = null;
      try {
        if (!m.item) { items.setAccessoryWorn(false); on = null; }
        else if (items.setEquipment("accessory", wears(m))) { on = m.item; game.after(.15, () => { try { items.setAccessoryWorn(true); } catch (e) { fail(m.name, e); } }); }
        else fail(m.name, "the game did not take it");
      } catch (e) { fail(m.name || "the mask", e); }
    }
    if (here && hour !== null && !s.loading && !turning) {
      // (a dawn is the hour passing six by itself; a song that turns the hour back far is none)
      if (last !== null && last < DAWN && hour >= DAWN && hour - last < 4) { today = (today + 1) % 3; show(today); }
      last = hour;
      if (!seen && s.mode === "play") { seen = true; if (today === 0) show(0); }
      if (d.clock !== false && s.mode === "play" && !card?.isMounted) {
        if (!clock) try { clock = mount(h(Clock, { hour }), { surface: "hud", region: "bottom", id: "three-days", title: "Three-day clock", margin: 6 }); drawn = -1; } catch (e) { d.clock = false; fail("the clock", e); }
        const m = Math.floor(hour * 60);
        if (clock && m !== drawn) { clock.update(h(Clock, { hour })); if (canvas.redraw((g) => face(g, hour))) drawn = m; }
      } else if (clock) { clock.unmount(); clock = null; }
    } else {
      if (clock) { clock.unmount(); clock = null; }
      if (!here) last = null;
    }
  });
}
