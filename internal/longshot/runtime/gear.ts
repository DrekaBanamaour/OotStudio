// Made by OOT Studio: what the project's own equipment does while Link has it on.
import type { Rule } from "longshot";
import game from "longshot/game";
import player from "longshot/player";
import actors from "longshot/actors";
import items from "longshot/items";
import rules from "longshot/rules";
import log from "longshot/log";

/** `item`: the game's name; of an `own` one, the end of it (the engine puts the mod's word before it). */
export interface Gear { item: string; own: boolean; kind: string; attack?: number; defence?: number; speed?: number; regen?: number }

const on = new Map<Gear, Rule[]>();
const is = (g: Gear, name: string | null): boolean => name !== null && (g.own ? new RegExp(`_M[0-9a-f]{8}_${g.item}$`).test(name) : name === g.item);
let all: readonly Gear[] = [];

function speed(): void {
  let k = 1;
  for (const g of on.keys()) k *= g.speed || 1;
  if (k === 1) player.clearSpeedRate(); else player.setSpeedRate(k);
}
function wear(g: Gear, yes: boolean): void {
  if (yes === on.has(g)) return;
  if (!yes) { for (const r of on.get(g)!) r.remove(); on.delete(g); } else {
    const l: Rule[] = [];
    // (a sword makes its own blows stronger, anything else whatever Link does)
    if (g.attack) for (const damageType of g.kind === "sword" ? ["smallWeapon", "largeWeapon", "thrustWeapon"] as const : [undefined]) l.push(rules.damageDealt.add({ scale: g.attack, where: { sourceKind: "player", ...(damageType ? { damageType } : {}) } }));
    if (g.defence) l.push(rules.damageTaken.add({ scale: 1 / g.defence }));
    on.set(g, l);
  }
  if (g.speed) speed();
  log.info(`studio: ${g.item} is ${yes ? "on" : "off"}`);
}

/** Watches what Link puts on and takes off. */
export function equip(list: readonly Gear[]): void {
  if (!list.length) return;
  all = list;
  const told = new Set<string>();
  items.equipmentChanged.on((e) => {
    told.add(e.slot);
    for (const g of all) { if (is(g, e.item)) wear(g, true); else if (is(g, e.was)) wear(g, false); }
  });
  // (what he has on as the game starts is not told: it is there as an actor of its own on him)
  const slot: { [kind: string]: string } = { sword: "weapon", shield: "shield", tunic: "tunic", mask: "accessory", boots: "boots" };
  let next = 0, clock = 0, mend = 0;
  game.update.on((f) => {
    clock += f.dt;
    if (game.state().mode !== "play") return;
    if (clock >= next) {
      next = clock + 1;
      const wait = all.filter((g) => !told.has(slot[g.kind] ?? "")), at = player.state()?.position;
      if (wait.length && at) {
        const near = actors.list({ near: { position: at, within: 2.5 } }).map((a) => a.file || a.type);
        for (const g of wait) wear(g, near.some((n) => is(g, n)));
      }
    }
    let rate = 0;
    for (const g of on.keys()) rate += g.regen || 0;
    mend = rate ? mend + rate * f.dt / 60 : 0;
    if (mend >= 1) {
      const p = player.state(), n = Math.floor(mend);
      mend -= n;
      if (p?.life && p.maxLife && p.life < p.maxLife) player.set({ life: Math.min(p.maxLife, p.life + n) });
    }
  });
}
