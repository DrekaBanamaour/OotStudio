// The form of one step of an event or cue of a cutscene, shared by both.
export const KIND = { text: "Someone speaks", choice: "A question", title: "Big title", notice: "Short notice", fade: "Fade", shake: "Camera shakes", sound: "Sound", link: "Link goes or does", actor: "Someone goes or does", spawn: "An actor comes", vanish: "Something vanishes", appear: "Something appears", flag: "Remember", cutscene: "Cutscene plays", event: "Another event", game: "The game's event", give: "Link gets", take: "Link loses", warp: "Link is taken to", wait: "Wait", heal: "Hearts filled", hurt: "Hearts lost" };
const THINGS = ["actor", "shape", "mesh", "collision"];
const sceneOf = (env, id) => env.state().scenes.find((s) => s.id === id);

/** A file the person picks, brought to the studio's program; its path there, or null. */
export const upload = (accept) => new Promise((done) => {
  const i = document.createElement("input"); i.type = "file"; i.accept = accept;
  i.onchange = async () => { const f = i.files[0]; if (!f) return done(null); const r = await (await fetch("/api/upload/" + encodeURIComponent(f.name), { method: "POST", body: f })).json().catch(() => null); done(r?.file ? { path: r.file, name: f.name } : null); };
  i.addEventListener("cancel", () => done(null));
  i.click();
});
export async function addSound(env) { const f = await upload(".wav,.ogg"); if (!f) return null; return (await env.run("sound_add", { file: f.path, name: f.name.replace(/\.[^.]+$/, "") }))?.file ?? null; }

/** A new step of a kind, good as it is; null when what it needs is not there. */
export async function fresh(env, kind, sceneId) {
  const p = env.state().project, s = sceneOf(env, sceneId), sel = env.selected(), things = (s?.objects ?? []).filter((o) => THINGS.includes(o.kind)), thing = things.find((o) => sel.includes(o.id)) ?? things[0];
  const need = (x, why) => { if (!x) env.toast(why, "warn"); return x; };
  const at = env.view().middle();
  switch (kind) {
    case "text": return { kind, text: "Hey! Listen!", speaker: "" };
    case "choice": return { kind, text: "Well?", options: [{ text: "Yes" }, { text: "No" }] };
    case "title": return { kind, text: "A New Place", for: 3 };
    case "notice": return { kind, text: "Something has changed." };
    case "fade": return { kind, color: "#000000", for: 1 };
    case "shake": return { kind, strength: 0.6, for: 0.8 };
    case "sound": { const file = await addSound(env); return file && { kind, file, volume: 1 }; }
    case "link": return { kind, at, for: 2 };
    case "actor": { const o = things.find((x) => sel.includes(x.id) && x.kind === "actor") ?? things.find((x) => x.kind === "actor"); return need(o, "Place an actor in the scene first.") && { kind, who: o.id, at, for: 2 }; }
    case "vanish": case "appear": return need(thing, "Put something in the scene first.") && { kind, who: thing.id };
    case "spawn": return { kind, actor: "Obj_Pot_A_01", at };
    case "flag": return { kind, flag: "Flag1", value: 1 };
    case "cutscene": { const c = p.cutscenes?.[0]; return need(c, "Make a cutscene first, in the Cutscenes tab.") && { kind, cutscene: c.id }; }
    case "event": { const e = p.events?.find((x) => x.on.kind === "call") ?? p.events?.[0]; return need(e, "There is no other event yet.") && { kind, event: e.id }; }
    case "game": return { kind, event: "Dm_SY_Ocarina" };
    case "give": case "take": return { kind, item: "Item_DekuNut", count: 5 };
    case "warp": return { kind, warp: { scene: (env.state().scenes.find((x) => x.id !== sceneId) ?? env.state().scenes[0]).id } };
    case "wait": return { kind, for: 1 };
    case "hurt": return { kind, value: 4 };
    default: return { kind };
  }
}
const cut = (s, n = 34) => (s.length > n ? s.slice(0, n - 1) + "…" : s);
const near = (p) => p?.map((v) => +v.toFixed(1)).join(", ");
/** A step in a few words. */
export function line(x, st, s) {
  const o = s?.objects.find((i) => i.id === x.who)?.name ?? x.who;
  switch (x.kind) {
    case "text": return (x.speaker ? x.speaker + ": " : "") + cut(x.text);
    case "choice": case "title": case "notice": return cut(x.text);
    case "fade": return x.in ? "Fade in" : "Fade out";
    case "shake": return "Shake";
    case "sound": return cut(x.file.replace(/^media\//, ""), 24);
    case "link": return x.at ? (x.for ? "Link walks" : "Link is put") : x.play ? "Link: " + x.play : "Link turns";
    case "actor": return `${o}${x.at ? " goes" : x.play ? ": " + x.play : " turns"}`;
    case "vanish": return `${o} vanishes`; case "appear": return `${o} appears`; case "spawn": return `${x.actor} comes`;
    case "flag": return `${x.flag} = ${x.value ?? 1}`;
    case "cutscene": return st.project.cutscenes?.find((c) => c.id === x.cutscene)?.name ?? x.cutscene;
    case "event": return st.project.events?.find((c) => c.id === x.event)?.name ?? x.event;
    case "game": return x.event; case "give": case "take": return `${x.count || 1} × ${x.item}`;
    case "warp": return st.scenes.find((c) => c.id === x.warp?.scene)?.name ?? x.warp?.map ?? "";
    case "wait": return `${x.for || 1} s`; case "hurt": return `${(x.value ?? 4) / 4} hearts`; case "heal": return x.value ? `${x.value / 4} hearts` : "all of them";
  }
  return "";
}

/** The fields of a step; `put` takes what changes of it. */
export function stepForm(env, x, put, sceneId, cue = false) {
  const { h, field, num, v3, pickOne, choose } = env, p = env.state().project, s = sceneOf(env, sceneId), none = (v) => (v === "" || v == null ? undefined : v);
  const text = (t, k, rows, hint) => field(t, rows ? h("textarea", { rows, value: x[k] ?? "", placeholder: hint ?? "", onchange: (e) => put({ [k]: e.target.value }) }) : h("input", { value: x[k] ?? "", placeholder: hint ?? "", onchange: (e) => put({ [k]: none(e.target.value) }) }));
  const secs = (t, d, tip) => field(t, num(x.for ?? d, (v) => put({ for: v }), { min: 0, max: 120, step: 0.1, title: tip }));
  const place = (t, must) => field(t, h("div", {}, x.at ? v3(x.at, (at) => put({ at })) : h("span.dim.small", {}, "stays where it is "), h("div.bar", { style: "margin:4px 0 0" }, h("button", { title: "The point in the middle of the viewport", onclick: () => put({ at: env.view().middle() }) }, "Where I look"),
    env.chosen() && h("button", { title: "Where the selected object stands", onclick: () => put({ at: env.chosen().position }) }, "At the selected"), !must && x.at && h("button.quiet", { onclick: () => put({ at: undefined }) }, "✕"))));
  const face = () => field("Faces", h("div.bar", { style: "margin:0" }, h("input", { type: "number", step: 5, value: x.face ?? "", placeholder: "as it comes", onchange: (e) => put({ face: e.target.value === "" ? undefined : +e.target.value }) })));
  const act = () => field("Animation", h("input.mono", { value: x.play ?? "", placeholder: "the game's name of it", onchange: (e) => put({ play: none(e.target.value) }) }));
  const objects = (kinds) => (s?.objects ?? []).filter((o) => kinds.includes(o.kind)), who = (kinds) => field("What", pickOne(objects(kinds).map((o) => o.id), x.who, (v) => put({ who: v }), Object.fromEntries(objects(kinds).map((o) => [o.id, o.name]))));
  const flag = (v, f) => h("input", { value: v ?? "", placeholder: "A name of your own", title: "A name of your own. game: before one of the game's own flags", list: "flags", onchange: (e) => f(e.target.value) });
  const item = () => field("Item", choose("have", x.item, (v) => put({ item: v })));
  switch (x.kind) {
    case "text": return [text("Says", "text", 3), text("Name over it", "speaker", 0, "none"), secs("Seconds", 0, "0: until A is pressed"), !cue && field("Window", pickOne(["studio", "game"], x.box || "studio", (v) => put({ box: v }), { studio: "The studio's", game: "The game's own (unproven)" }))];
    case "choice": { const o = x.options, one = (i, a) => put({ options: o.map((y, j) => (j === i ? { ...y, ...a } : y)) });
      return [text("Asks", "text", 2), text("Name over it", "speaker", 0, "none"), o.map((y, i) => h("div.opt", {}, field("Answer " + (i + 1), h("input", { value: y.text, onchange: (e) => one(i, { text: e.target.value }) })), field("Then", pickOne(["", ...(p.events ?? []).map((e) => e.id)], y.event ?? "", (v) => one(i, { event: none(v) }), { "": "goes on", ...Object.fromEntries((p.events ?? []).map((e) => [e.id, e.name])) })), field("Remembers", flag(y.flag, (v) => one(i, { flag: none(v) }))), o.length > 2 && h("button.quiet.small", { onclick: () => put({ options: o.filter((_, j) => j !== i) }) }, "Take it away"))), o.length < 4 && h("button", { onclick: () => put({ options: [...o, { text: "Maybe" }] }) }, "Another answer")]; }
    case "title": return [text("Title", "text", 2), secs("Seconds", 3)];
    case "notice": return [text("Says", "text", 2), secs("Seconds", 4)];
    case "fade": return [field("Goes", pickOne(["out", "in"], x.in ? "in" : "out", (v) => put({ in: v === "in" }), { out: "To the colour", in: "Back to the picture" })), field("Colour", h("input", { type: "color", value: x.color || "#000000", onchange: (e) => put({ color: e.target.value }) })), secs("Seconds", 1)];
    case "shake": return [field("Strength", num(x.strength ?? 0.5, (v) => put({ strength: v }), { min: 0.1, max: 3, step: 0.1 })), secs("Seconds", 0.6)];
    case "sound": return [field("Sound", h("div.bar", { style: "margin:0" }, h("span.mono.small", {}, x.file.replace(/^media\//, "")), h("button", { onclick: () => new Audio("/project/files/" + x.file).play() }, "▶"), h("button", { onclick: async () => { const f = await addSound(env); if (f) put({ file: f }); } }, "Change"))), field("Loudness", num(x.volume || 1, (v) => put({ volume: v }), { min: 0.05, max: 2, step: 0.1 }))];
    case "link": return [place("To"), secs("Seconds", 0, "Time to walk there; 0 puts him there at once"), face(), act()];
    case "actor": return [field("Who", h("div", {}, pickOne([...objects(["actor"]).map((o) => o.id), "?"], objects(["actor"]).some((o) => o.id === x.who) ? x.who : "?", (v) => v !== "?" && put({ who: v }), { "?": "One of the game's characters", ...Object.fromEntries(objects(["actor"]).map((o) => [o.id, o.name])) }), !objects(["actor"]).some((o) => o.id === x.who) && choose("actors", x.who, (v) => put({ who: v })))), place("To"), secs("Seconds", 0, "Time to get there; 0 at once"), face(), act()];
    case "spawn": return [field("Actor", choose("actors", x.actor, (v) => put({ actor: v }))), place("At", true), face()];
    case "vanish": return [who(THINGS), h("div.dim.small", {}, "It stays away in this save, until something brings it back.")];
    case "appear": return [who(THINGS), h("div.dim.small", {}, "It is not in the game until this happens, and stays from then on.")];
    case "flag": return [field("Flag", flag(x.flag, (v) => put({ flag: v }))), field("Is now", num(x.value ?? 1, (v) => put({ value: v }), { step: 1, title: "1 set, 0 cleared, or any number" }))];
    case "cutscene": return field("Cutscene", pickOne((p.cutscenes ?? []).map((c) => c.id), x.cutscene, (v) => put({ cutscene: v }), Object.fromEntries((p.cutscenes ?? []).map((c) => [c.id, c.name]))));
    case "event": return field("Event", pickOne((p.events ?? []).map((c) => c.id), x.event, (v) => put({ event: v }), Object.fromEntries((p.events ?? []).map((c) => [c.id, c.name]))));
    case "game": return field("Event", choose("events", x.event, (v) => put({ event: v })));
    case "give": case "take": return [item(), field("How many", num(x.count || 1, (v) => put({ count: Math.round(v) }), { min: 1, max: 99, step: 1 }))];
    case "warp": { const l = env.state().scenes, to = l.find((c) => c.id === x.warp?.scene), gates = to?.objects.filter((o) => o.kind === "arrival") ?? [];
      return [field("Scene", pickOne(["", ...l.map((c) => c.id)], x.warp?.scene ?? "", (v) => v && put({ warp: { scene: v } }), { "": "—", ...Object.fromEntries(l.map((c) => [c.id, c.name])) })), gates.length > 0 && field("Arrives at", pickOne(["", ...gates.map((o) => o.id)], x.warp.arrival ?? "", (v) => put({ warp: { scene: to.id, ...(v ? { arrival: v } : {}) } }), { "": "Its spawn", ...Object.fromEntries(gates.map((o) => [o.id, o.name])) })), field("Or a map", choose("maps", x.warp?.map, (v) => put({ warp: { map: v } })))]; }
    case "wait": return secs("Seconds", 1);
    case "heal": return field("Hearts", num((x.value ?? 0) / 4, (v) => put({ value: v ? Math.round(v * 4) : undefined }), { min: 0, max: 20, step: 0.25, title: "0: all of them" }));
    case "hurt": return field("Hearts", num((x.value ?? 4) / 4, (v) => put({ value: Math.round(v * 4) }), { min: 0.25, max: 20, step: 0.25, title: "Never his last" }));
  }
  return null;
}
