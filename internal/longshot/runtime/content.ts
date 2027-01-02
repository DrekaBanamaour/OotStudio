// Made by OOT Studio: declares what the project adds, from data/content.json, as the game starts.
import content from "longshot/content";
import files from "longshot/files";

interface Prop { id: string; mesh?: string; textures?: { basecolor: string; normal?: string; roughness?: string; metallic?: string };
  collision: "box" | "none"; material?: string; worn?: { gltf: string; wears: { [suffix: string]: string } } }
interface Place { id: string; map: string; age: "child" | "adult"; layer: "dynamic" | "static"; actor?: string; prop?: string;
  position: [number, number, number]; rotation: [number, number, number]; scale?: [number, number, number];
  params?: { [key: string]: never }; createRange?: number; bakeable?: boolean }
interface Solids { id: string; from: string; mesh?: { file: string; shape: string }; remove?: string[]; components: { [ref: string]: { [path: string]: never } } }
interface Data { props: Prop[]; solids?: Solids[]; places: Place[]; aliases?: { from: string; to: string }[]; talks?: { event: string; label: string; text: string; yes?: string; no?: string }[]; music?: { replace: string; file: string } | null; tunes?: { replace: string; file: string }[]; items?: Gear[]; notes?: { file: string; label: string; text: string }[] }
interface Gear { model?: { id: string }; item?: { id: string }; change?: { actor: string }; also?: string[]; texts?: [string, string][] }

const data = JSON.parse(files.textSync("data/content.json")) as Data;
const names = new Map<string, string>();
// (items of the project's own)
for (const g of data.items ?? []) {
  const model = g.model && { model: content.model(g.model as unknown as Parameters<typeof content.model>[0]) };
  if (g.item) content.item({ ...g.item, ...model } as unknown as Parameters<typeof content.item>[0]);
  // (one that takes the place of the game's: that one is changed, and every word about it)
  else if (g.change) for (const actor of [g.change.actor, ...(g.also ?? [])]) content.changeActor({ ...g.change, ...model, actor } as Parameters<typeof content.changeActor>[0]);
  for (const [label, text] of g.texts ?? []) content.text({ file: "ActorMsg/PouchContent.msbt", label, text });
}
// (what only shows wears textures the studio packed before, files of the mod's: the game starts without packing them)
const BASE = "Obj_LonLon_Obstacle_A_01", WOOD = "CmnTex_Wood_LonLon_WoodenBox_A_01_";
for (const { worn, ...p } of data.props) {
  if (!worn) { names.set(p.id, content.prop(p as Parameters<typeof content.prop>[0])); continue; }
  const model = content.model({ id: `G${p.id.slice(1)}`, gltf: worn.gltf, from: BASE, wears: `${WOOD}Alb`, gameTextures: Object.fromEntries(Object.entries(worn.wears).map(([k, v]) => [WOOD + k, v])) } as unknown as Parameters<typeof content.model>[0]);
  names.set(p.id, content.actor({ id: p.id, from: BASE, model, remove: ["PhysicsRef", "NavMeshObjectRef"] } as unknown as Parameters<typeof content.actor>[0]));
}
// (sloped ground: the game's own convex solids in a plain object's physics)
for (const s of data.solids ?? [])
  names.set(s.id, content.actor(s as Parameters<typeof content.actor>[0]));
for (const { prop, actor, ...rest } of data.places) {
  const name = prop === undefined ? actor : names.get(prop);
  if (name === undefined) throw new Error(`placement ${rest.id} names no actor`);
  content.place({ ...rest, actor: name });
}
// (files one of the game's small maps lends an area of the project's own, copied on the player's PC)
for (const a of data.aliases ?? []) content.alias(a);
// (a sound of the project's in place of one of the game's streams)
if (data.music) content.sound(data.music);
for (const t of data.tunes ?? []) content.sound(t);
// (the names of the project's own areas, as the map, the arrival and a save file show them)
for (const n of data.notes ?? []) content.text(n);
// (texts in the game's own window: each an event made of one of the game's, that says it)
if (data.talks?.length) {
  const asks = data.talks.filter((t) => t.yes), pick = new Map<string, number>(), labels: { [l: string]: string } = {};
  // (a choice's words are the texts labelled by its numbers, in the same file)
  for (const t of asks) for (const w of [t.yes!, t.no!]) if (!pick.has(w)) { const n = pick.size + 1; pick.set(w, n); labels[String(n).padStart(4, "0")] = w; }
  for (const t of data.talks) labels[t.label] = t.text;
  const file = content.messages({ file: "EventFlowMsg/Talks.msbt", labels }).replace(/\.msbt$/, "");
  const yes = asks.length ? content.flag({ id: "SaidYes", kind: "bool" }) : "", no = asks.length ? content.flag({ id: "SaidNo", kind: "bool" }) : "";
  for (const t of data.talks) {
    const set = (id: string, flag: string) => ({ op: "action", id, actor: "GameDataActor", action: "EventTriggerSetGameDataBool", params: { Index: -1, GameDataName: flag, Value: true } });
    const say = { op: "action", id: "Say", actor: "SystemTextNPC", action: "EventTalk", ...(t.yes ? { next: "Which" } : {}), params: { IsWaitEnd: true, EndDialogOption: t.yes ? 2 : 0, ASName: "", IsAnimeDriven: false, IsPlayASAllSlot: false, ChoiceDefaultNo: 0, ChoiceCancelNo: 0, IsNotBecomeSpeaker: false,
      ChangeMstxtForActor: false, IsAnonymous: false, NotPlayLipSyncAnim: false, IsNotOpenIfSkipedMostRecent: false, ChoiceLabel1: t.yes ? pick.get(t.yes)! : 1, ChoiceLabel2: t.no ? pick.get(t.no)! : 2, ChoiceLabel3: 3, ChoiceLabel4: 4, ChoiceNumber: t.yes ? 2 : 0,
      IsOverrideStyle: !t.yes, IsCloseDialog: true, MessageId: `${file}:${t.label}`, OverrideStyle: t.yes ? 0 : 3, MaintainPerformanceState: 0 } };
    content.patch({ target: `Event/EventFlow/${t.event}.bfevfl.zs`, from: "Event/EventFlow/Dm_SY_BancChangeGo.bfevfl.zs", description: "OOT Studio: a text in the game's own window", flow: [
      // (as the game asks whether to warp: the answer chosen sets one flag or the other)
      ...(t.yes ? [set("Yes", yes), set("No", no), { op: "switch", id: "Which", actor: "GameSystemActor", query: "EventQueryTalkChoice2", params: {}, cases: ["Yes", "No"] }] : []),
      say, { op: "entry", id: "Begin", entry: "EntryPoint0", to: "Say" }] } as Parameters<typeof content.patch>[0]);
  }
}
