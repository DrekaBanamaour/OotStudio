// Made by OOT Studio: three days, and what tells of them: the clock at the foot of the picture, the card at each dawn, and
// two pages of the pause menu, the masks and the notebook.
import { has } from "longshot";
import game from "longshot/game";
import items from "longshot/items";
import log from "longshot/log";
import { Box, Canvas, Icon, Text, createCanvas, h, mount, type Draw, type Mounted, type UiNode } from "longshot/ui";

export interface Mask { name: string; item?: string; says?: string }
export interface Person { name: string; where: string }
/** `maps`: where the days go by. */
export interface Days { maps: string[]; clock?: boolean; cards?: boolean; masks?: Mask[]; people?: Person[] }

const DAWN = 6, NAMES = ["First", "Second", "Final"], SHORT = ["1st", "2nd", "Final"];
const INK = "#1b120a", GOLD = "#e7c877", PALE = "#f6ead0", DIM = "#a8946c", RED = "#e2553a", BLUE = "#8fb4e8";
let today = 0, last: number | null = null;
/** Which of the three days it is, from 0. */
export const day = (): number => today;

const since = (hour: number): number => (hour - DAWN + 24) % 24; // (hours from that day's dawn)
const left = (hour: number): number => (3 - today) * 24 - since(hour);

const canvas = createCanvas();
const W = 620, H = 150, CX = W / 2, CY = 128, R = 104;
type P = [number, number];
const arc = (r: number, a: number, b: number, n = 40): P[] => Array.from({ length: n + 1 }, (_, i) => { const t = a + (b - a) * i / n; return [CX + Math.cos(t) * r, CY - Math.sin(t) * r] as P; });
function sun(d: Draw, x: number, y: number, r: number): void {
  for (let i = 0; i < 8; i++) { const a = i * Math.PI / 4 + .2, c = Math.cos(a), s = Math.sin(a), w = .26; d.path({ points: [[x + c * r * 1.62, y + s * r * 1.62], [x + Math.cos(a + w) * r * 1.08, y + Math.sin(a + w) * r * 1.08], [x + Math.cos(a - w) * r * 1.08, y + Math.sin(a - w) * r * 1.08]], closed: true, fill: "#f0a93a" }); }
  d.circle({ x, y, r, fill: "#ffd766", stroke: "#8a4e12", lineWidth: 1.5 });
}
function crescent(d: Draw, x: number, y: number, r: number): void {
  const p: P[] = [];
  for (let i = 0; i <= 20; i++) { const a = -1.15 + 2.3 * i / 20 + Math.PI; p.push([x + Math.cos(a) * r, y + Math.sin(a) * r]); }
  for (let i = 20; i >= 0; i--) { const a = -1.15 + 2.3 * i / 20 + Math.PI; p.push([x + r * .52 + Math.cos(a) * r * .92, y + Math.sin(a) * r * .84]); }
  d.path({ points: p, closed: true, fill: "#dfe9ff", stroke: "#33415f", lineWidth: 1.5 });
}
function face(d: Draw, hour: number): void {
  const t = since(hour), night = t >= 12, rest = left(hour), late = rest <= 6, mark = late ? RED : night ? BLUE : GOLD;
  // (the plate: dark under a thin gold line, as the remake's own panels are)
  const plate = [...arc(R + 16, Math.PI, 0)] as P[];
  d.path({ points: [[CX - R - 74, CY + 14], [CX - R - 54, CY - 22], [CX - R - 18, CY - 22], ...plate.filter((p) => p[1] < CY - 22), [CX + R + 18, CY - 22], [CX + R + 54, CY - 22], [CX + R + 74, CY + 14]], closed: true, fill: "#0d0a07c4", stroke: "#b8924ccc", lineWidth: 2 });
  // (the hours gone of this half of the day)
  d.path({ points: arc(R, Math.PI, 0), stroke: "#4a3a22", lineWidth: 7 });
  const part = (t % 12) / 12, at = Math.PI * (1 - part);
  if (part > .004) d.path({ points: arc(R, Math.PI, at, Math.max(2, Math.round(40 * part))), stroke: mark, lineWidth: 7 });
  for (let i = 0; i <= 12; i++) { const a = Math.PI * i / 12, big = i % 3 === 0, c = Math.cos(a), s = Math.sin(a); d.line({ x1: CX + c * (R - (big ? 15 : 10)), y1: CY - s * (R - (big ? 15 : 10)), x2: CX + c * (R - 5), y2: CY - s * (R - 5), color: big ? GOLD : "#8d7344", lineWidth: big ? 2.5 : 1.5 }); }
  const x = CX + Math.cos(at) * R, y = CY - Math.sin(at) * R;
  d.circle({ x, y, r: 19, fill: night ? "#1c2540" : "#5b2f0c", stroke: mark, lineWidth: 2 });
  if (night) crescent(d, x + 2, y, 11); else sun(d, x, y, 8.5);
  // (the day)
  d.path({ points: [[CX - 62, CY - 24], [CX - 46, CY - 62], [CX + 46, CY - 62], [CX + 62, CY - 24], [CX + 46, CY + 10], [CX - 46, CY + 10]], closed: true, fill: late ? "#4a130bf0" : night ? "#141c33f0" : "#2a1c0cf0", stroke: mark, lineWidth: 2.5 });
  d.text(SHORT[today] ?? "", { x: CX, y: CY - 56, size: 34, align: "center", font: "game", color: PALE, dropShadow: { color: "#000000c0", y: 2 } });
  d.text("DAY", { x: CX, y: CY - 20, size: 19, align: "center", font: "game", color: mark });
  const m = Math.floor(hour * 60 + .001) % 1440, hh = Math.floor(m / 60), two = (v: number): string => String(v).padStart(2, "0");
  d.text(`${hh % 12 === 0 ? 12 : hh % 12}:${two(m % 60)}`, { x: CX - R - 36, y: CY - 14, size: 21, align: "center", font: "game", color: PALE, tabular: true });
  d.text(hh < 12 ? "AM" : "PM", { x: CX + R + 36, y: CY - 14, size: 21, align: "center", font: "game", color: PALE });
  // (the last hours are counted)
  for (let i = 0; i < 3; i++) d.circle({ x: CX - 16 + 16 * i, y: CY + 3, r: 3.4, fill: i <= today ? mark : "#3a2e1c", stroke: INK, lineWidth: 1 });
}

const Clock = (): UiNode => h(Box, { style: { size: { width: W, height: H } } }, h(Canvas, { canvas, style: { size: { width: W, height: H } } }));
const Card = (p: { n: number; rest: number }): UiNode => h(Box, { style: { position: "absolute", inset: { left: 0, top: 0 }, size: { width: 1920, height: 1080 }, display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: 10, background: "#000000e6", enter: { duration: .6, opacity: 0 }, exit: { duration: 1.2, opacity: 0 } } },
  h(Text, { style: { font: "game", fontSize: 40, color: DIM, enter: { duration: 1, delay: .3, opacity: 0 } } }, "Dawn of"),
  h(Box, { style: { size: { width: 560, height: 2 }, background: "#b8924c", enter: { duration: 1, delay: .5, scale: .1 } } }),
  h(Text, { style: { font: "game", fontSize: 92, color: p.n === 2 ? RED : PALE, enter: { duration: 1.1, delay: .6, opacity: 0 } } }, `The ${NAMES[p.n]} Day`),
  h(Box, { style: { size: { width: 560, height: 2 }, background: "#b8924c", enter: { duration: 1, delay: .5, scale: .1 } } }),
  h(Text, { style: { font: "game", fontSize: 34, color: p.n === 2 ? RED : GOLD, enter: { duration: 1, delay: 1.3, opacity: 0 } } }, `${p.rest} hours left`));

const cell = { size: { width: 148, height: 138 }, display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: 6, borderRadius: 10, border: 2 } as const;
function Masks(p: { list: Mask[]; has: ReadonlySet<string> }): UiNode {
  const n = p.list.filter((m) => m.item && p.has.has(m.item)).length;
  return h(Box, { style: { display: "flex", flexDirection: "column", alignItems: "center", gap: 18, size: { width: "100%", height: "100%" }, justifyContent: "center" } },
    h(Text, { style: { font: "game", fontSize: 30, color: GOLD } }, `Masks   ${n} / ${p.list.length}`),
    h(Box, { style: { display: "flex", flexDirection: "row", flexWrap: "wrap", justifyContent: "center", gap: 12, size: { width: 1290 } } }, p.list.map((m, i) => {
      const mine = !!m.item && p.has.has(m.item);
      return h(Box, { key: i, style: { ...cell, background: mine ? "#3a2a14e0" : "#120d08b0", borderColor: mine ? "#d8b366" : "#4b3b22" } },
        mine ? h(Icon, { item: m.item!, style: { size: { width: 78, height: 78 } } }) : h(Text, { style: { font: "game", fontSize: 46, color: "#55452a" } }, "?"),
        h(Text, { maxLines: 2, style: { font: "game", fontSize: 16, lineHeight: 1.05, color: mine ? PALE : "#8b7a58", textAlign: "center", size: { width: 136 } } }, m.name));
    })));
}
function Notebook(p: { people: Person[]; at: number }): UiNode {
  const line = 900, x = Math.max(0, Math.min(1, p.at / 72));
  return h(Box, { style: { display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: 7, size: { width: "100%", height: "100%" } } },
    h(Box, { style: { display: "flex", flexDirection: "row", size: { width: 300 + line } } }, h(Text, { style: { font: "game", fontSize: 28, color: GOLD, size: { width: 300 } } }, "Notebook"),
      [0, 1, 2].map((i) => h(Box, { key: i, style: { size: { width: line / 3, height: 34 }, display: "flex", alignItems: "center", justifyContent: "center", background: i === today ? "#5b3c14d0" : "#1a130ab0", border: 1, borderColor: "#6e552c" } }, h(Text, { style: { font: "game", fontSize: 20, color: i === today ? PALE : DIM } }, `${SHORT[i]} day`)))),
    p.people.map((q, i) => h(Box, { key: i, style: { display: "flex", flexDirection: "row", alignItems: "center", size: { width: 300 + line, height: 44 } } },
      h(Box, { style: { size: { width: 300 }, display: "flex", flexDirection: "column" } }, h(Text, { style: { font: "game", fontSize: 20, color: PALE } }, q.name), h(Text, { style: { font: "game", fontSize: 14, color: DIM } }, q.where)),
      h(Box, { style: { size: { width: line, height: 30 }, background: i % 2 ? "#17110ab8" : "#20180eb8", border: 1, borderColor: "#4b3b22", display: "flex", alignItems: "center", justifyContent: "center" } },
        h(Text, { style: { font: "game", fontSize: 14, color: "#6f5f40" } }, "not met yet"), h(Box, { style: { position: "absolute", inset: { left: line * x, top: 0 }, size: { width: 3, height: 30 }, background: RED } })))));
}

export function days(d: Days | undefined): void {
  if (!d) return;
  let clock: Mounted | null = null, card: Mounted | null = null, was = "", drawn = -1, seen = false;
  const fail = (what: string, e: unknown): void => { log.warn(`studio: ${what}: ${e}`); };
  const show = (n: number): void => {
    if (!d.cards) return;
    try { card?.unmount(); card = mount(h(Card, { n, rest: (3 - n) * 24 }), { surface: "hud", stack: false, for: 4.5, hideWithGame: false }); } catch (e) { fail("the day's card", e); }
  };
  const page = (id: string, label: string, body: () => UiNode): void => {
    try {
      const p = game.pauseMenu.addPage({ id, label }, { after: "items" }), root = mount(body() as Parameters<typeof mount>[0], { surface: "pause", id });
      p.onEnter.on(() => root.update(body() as Parameters<typeof root.update>[0]));
    } catch (e) { fail(`the page ${label}`, e); }
  };
  const held = (): Set<string> => { const s = new Set<string>(); for (const m of d.masks ?? []) if (m.item) try { if ((items.held(m.item) ?? 0) > 0) s.add(m.item); } catch { /* (no such thing in this build) */ } return s; };
  if (has("game.pauseMenu.addPage")) {
    if (d.masks?.length) page("masks", "Masks", () => h(Masks, { list: d.masks!, has: held() }));
    if (d.people?.length) page("notebook", "Notebook", () => h(Notebook, { people: d.people!, at: today * 24 + since(game.state().timeOfDay ?? DAWN) }));
  }
  game.frame.on(() => {
    const s = game.state(), here = s.mode !== "title" && d.maps.includes(s.map ?? ""), hour = s.timeOfDay ?? null;
    if (here && hour !== null && !s.loading) {
      // (a dawn is the hour passing six by itself; a song that turns the hour back far is none)
      if (last !== null && last < DAWN && hour >= DAWN && hour - last < 4) { today = (today + 1) % 3; show(today); }
      last = hour;
      if (!seen && s.mode === "play") { seen = true; if (today === 0) show(0); }
      if (d.clock !== false) {
        if (!clock) try { clock = mount(h(Clock, {}), { surface: "hud", region: "bottom", id: "three-days", title: "Three-day clock", margin: 14 }); drawn = -1; } catch (e) { d.clock = false; fail("the clock", e); }
        const m = Math.floor(hour * 60);
        if (clock && m !== drawn && canvas.redraw((g) => face(g, hour))) drawn = m;
      }
    } else {
      if (clock) { clock.unmount(); clock = null; }
      if (!here) last = null;
    }
    was = s.map ?? "";
  });
  void was;
}
