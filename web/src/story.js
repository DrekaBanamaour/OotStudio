// The Events tab and the Title screen tab.
import { KIND, fresh, line, stepForm, upload } from "./steps.js";
import { canFilm, film } from "./cine.js";
import { bake, madeOf, stale } from "./bake.js";

const ON = { enter: "Link arrives in the scene", area: "Link walks into a trigger box", check: "Link presses A at something", defeat: "Enemies are beaten", flag: "A flag is set", item: "Link gets an item", song: "One of my songs is played", call: "Only when something starts it" };
const REPEAT = { once: "Once in a save", visit: "Once each visit", always: "Every time" };

export function story(env) {
  const { h, field, num, pickOne, run, op, toast, state, redraw, scene, choose, playing } = env;
  let mine = "", open = -1;
  const sceneOf = (id) => state().scenes.find((s) => s.id === id);
  function when(e, set) {
    const o = e.on, on = (a) => set({ on: { ...o, ...a } }), s = sceneOf(e.scene), boxes = (s?.objects ?? []).filter((x) => x.kind === "trigger"), all = (s?.objects ?? []).filter((x) => x.kind !== "terrain"), foes = (s?.objects ?? []).filter((x) => x.kind === "actor");
    const names = (l) => Object.fromEntries([["", "Choose"], ...l.map((x) => [x.id, x.name])]);
    return [field("Happens when", pickOne(Object.keys(ON), o.kind, (kind) => set({ on: { kind, ...(kind === "area" && boxes[0] ? { object: boxes[0].id } : {}), ...(kind === "check" ? { prompt: "Check" } : {}) } }), ON)),
      o.kind === "area" && field("Box", h("div.bar", { style: "margin:0" }, boxes.length > 0 && pickOne(["", ...boxes.map((x) => x.id)], o.object ?? "", (v) => on({ object: v }), names(boxes)), h("button", { title: "A box in the scene, to move and size like anything else", onclick: async () => { const b = await run("object_create", { kind: "trigger", scene: e.scene, name: e.name, position: env.view().middle(), size: [3, 2.5, 3] }); if (b) { await on({ object: b.id }); env.pick(["o:" + b.id]); } } }, "New box"))),
      o.kind === "check" && [field("At", h("div.bar", { style: "margin:0" }, pickOne(["", ...all.map((x) => x.id)], o.object ?? "", (v) => on({ object: v }), names(all)), env.chosen() && h("button", { onclick: () => on({ object: env.chosen().id }) }, "The selected"))), field("Button says", pickOne(["Check", "Talk", "Open"], o.prompt || "Check", (v) => on({ prompt: v }))), field("Within, metres", num(o.range || 2, (v) => on({ range: v }), { min: 0.5, max: 50, step: 0.5 }))],
      o.kind === "defeat" && [foes.length > 0 && field("All of", h("div.checks", {}, foes.map((x) => h("label.small", {}, h("input", { type: "checkbox", checked: o.objects?.includes(x.id), onchange: (ev) => on({ objects: ev.target.checked ? [...(o.objects ?? []), x.id] : (o.objects ?? []).filter((i) => i !== x.id) }) }), " " + x.name)))), !o.objects?.length && field("Or any", choose("actors", o.actor, (v) => on({ actor: v }), { placeholder: "An enemy of the game's" })), !o.objects?.length && o.actor && field("How many", num(o.count || 1, (v) => on({ count: Math.round(v) }), { min: 1, max: 200, step: 1 }))],
      o.kind === "flag" && field("Flag", h("input", { value: o.flag ?? "", list: "flags", title: "game: before one of the game's own", onchange: (x) => on({ flag: x.target.value }) })),
      o.kind === "item" && field("Item", choose("have", o.item, (v) => on({ item: v }))),
      o.kind === "song" && field("Song", pickOne(["", ...(state().project.songs ?? []).map((x) => x.id)], o.song ?? "", (v) => on({ song: v }), names(state().project.songs ?? []))),
      field("After, seconds", num(o.delay || 0, (v) => on({ delay: v }), { min: 0, max: 600, step: 0.5 }))];
  }
  function ifs(e, set) {
    const l = e.if ?? [], one = (i, a) => set({ if: l.map((x, j) => (j === i ? { ...x, ...a } : x)) }), start = { flag: { kind: "flag", flag: "Flag1" }, item: { kind: "item", item: "Item_Ocarina_Time" }, age: { kind: "age", age: "child" }, hour: { kind: "hour", from: 18, to: 6 } };
    return [l.map((x, i) => h("div.cond", {}, pickOne(["is", "not"], x.not ? "not" : "is", (v) => one(i, { not: v === "not" }), { is: "If", not: "Unless" }),
      x.kind === "flag" ? h("input", { value: x.flag, list: "flags", title: "The flag", onchange: (ev) => one(i, { flag: ev.target.value }) }) : x.kind === "item" ? choose("have", x.item, (v) => one(i, { item: v })) : x.kind === "age" ? pickOne(["child", "adult"], x.age, (v) => one(i, { age: v }), { child: "Link is a child", adult: "Link is grown" }) : h("span.bar", { style: "margin:0" }, num(x.from ?? 0, (v) => one(i, { from: v }), { min: 0, max: 24 }), "to", num(x.to ?? 24, (v) => one(i, { to: v }), { min: 0, max: 24 }), "o'clock"),
      (x.kind === "flag" || x.kind === "item") && num(x.value || 1, (v) => one(i, { value: v }), { min: 1, step: 1, title: "At least" }), h("button.quiet", { title: "Take it away", onclick: () => set({ if: l.filter((_, j) => j !== i) }) }, "✕"))),
      h("button", { onclick: (ev) => env.menu(ev.currentTarget, [["A flag", "flag"], ["An item Link has", "item"], ["Link's age", "age"], ["The time of day", "hour"]].map(([t, k]) => [t, () => set({ if: [...l, start[k]] })])) }, "Add a condition")];
  }
  function does(e, set) {
    const l = e.do, move = (i, d) => { const n = [...l]; [n[i], n[i + d]] = [n[i + d], n[i]]; open = i + d; set({ do: n }); };
    return [l.map((x, i) => h("div.step" + (i === open ? ".on" : ""), {}, h("div.sh", { onclick: () => { open = open === i ? -1 : i; redraw(); } }, h("span.num", {}, i + 1), h("b", {}, KIND[x.kind]), h("span.dim", {}, line(x, state(), sceneOf(e.scene))),
      h("span.acts", {}, h("button.quiet", { title: "Earlier", disabled: !i, onclick: (ev) => { ev.stopPropagation(); move(i, -1); } }, "▲"), h("button.quiet", { title: "Later", disabled: i === l.length - 1, onclick: (ev) => { ev.stopPropagation(); move(i, 1); } }, "▼"), h("button.quiet", { title: "Take it away", onclick: (ev) => { ev.stopPropagation(); open = -1; set({ do: l.filter((_, j) => j !== i) }); } }, "✕"))),
      i === open && h("div.sb", {}, stepForm(env, x, (a) => set({ do: l.map((y, j) => (j === i ? { ...y, ...a } : y)) }), e.scene)))),
      h("button.on", { onclick: (ev) => env.menu(ev.currentTarget, Object.keys(KIND).map((k) => [KIND[k], async () => { const x = await fresh(env, k, e.scene || scene()?.id); if (x) { open = l.length; set({ do: [...l, x] }); } }])) }, "Add a step")];
  }
  function events() {
    const p = state().project;
    if (!p) return h("div.dim", {}, "Open a project first.");
    const l = p.events ?? [], e = l.find((x) => x.id === mine) ?? l[0], set = (a) => run("event_update", { event: e.id, ...a });
    const make = async () => { const r = await run("event_create", { name: "New event", on: { kind: "area" }, do: [{ kind: "text", text: "Hey! Listen!", speaker: "Navi" }] }); if (r) { mine = r.id; open = 0; redraw(); } };
    return h("div.storybox", {}, h("div.scrolls", {}, h("div.bar", {}, h("button", { onclick: make }, "New event"), playing() && h("button.quiet", { title: "In the running game: every event can happen again, flags are cleared, things are back", onclick: () => run("event_state", { forget: true }).then((r) => r && toast("Forgotten: all events can happen again.")) }, "Forget")), l.length ? h("div.tree", {}, l.map((x) => h("div.n" + (x === e ? ".on" : ""), { style: x.off ? "opacity:.5" : "", onclick: () => { mine = x.id; open = -1; redraw(); } }, h("span", {}, x.name), h("span.dim.small", {}, sceneOf(x.scene)?.name ?? "anywhere")))) : h("div.dim.small", {}, "What happens in your game: Link walks in, opens, beats or gets something, and then people speak, a cutscene plays, a door vanishes.")),
      e && h("div.scrolls", {}, h("h3", {}, "When"), field("Name", h("input", { value: e.name, onchange: (x) => set({ name: x.target.value }) })), field("Where", pickOne(["", ...state().scenes.map((s) => s.id)], e.scene ?? "", (v) => set({ scene: v, ...(["area", "check", "defeat"].includes(e.on.kind) ? { on: { kind: e.on.kind } } : {}) }), { "": "Anywhere", ...Object.fromEntries(state().scenes.map((s) => [s.id, s.name])) })), when(e, set),
        field("How often", pickOne(Object.keys(REPEAT), e.repeat, (v) => set({ repeat: v }), REPEAT)), h("label.small", {}, h("input", { type: "checkbox", checked: !e.free, onchange: (x) => set({ free: !x.target.checked }) }), " Link stands still meanwhile"), h("h3", { style: "margin-top:10px" }, "Conditions"), ifs(e, set),
        h("div.bar", { style: "margin-top:12px" }, h("button", { disabled: !playing(), title: playing() ? "Now, in the running game, as it is now" : "Start a playtest first", onclick: () => run("event_run", { event: e.id }).then((r) => r && toast("It happens in the game.")) }, "Try it in the game"), h("button.quiet", { onclick: () => set({ off: !e.off }) }, e.off ? "Turn on" : "Turn off"), h("button.quiet", { onclick: () => run("event_delete", { event: e.id }) }, "Delete"))),
      e && h("div.scrolls", {}, h("h3", {}, "Then"), does(e, set)),
      h("datalist", { id: "flags" }, [...new Set([...l.flatMap((x) => [...x.do.flatMap((d) => [d.flag, ...(d.options ?? []).map((o) => o.flag)]), x.on.flag, ...(x.if ?? []).map((c) => c.flag)]), ...(p.cutscenes ?? []).flatMap((c) => c.cues.map((d) => d.flag))].filter(Boolean))].map((f) => h("option", { value: f }))));
  }

  // ---- the title screen ----
  let layer = -1, busy = null;
  const file = (f) => "/project/files/" + f;
  async function use(blob, of) {
    const r = await (await fetch("/api/upload/title.webm", { method: "POST", body: blob })).json();
    // (the scene is kept clean beside the video, for a logo to be put in and moved)
    const x = await run("title_update", { scene: r.file, videoOf: of });
    if (x && x.mark) { redraw(); await put(); } else if (x && await run("title_update", { video: x.scene, made: "" })) toast(`The title's background is ready: ${(blob.size / 1e6).toFixed(0)} MB.`);
  }
  async function make(what, f) {
    if (busy) return;
    busy = { what, at: 0, stop: false }; redraw();
    const tell = (k) => { busy.at = k; const e = document.querySelector("#filming"); if (e) e.value = k; };
    try { const b = await f(tell, () => busy.stop); if (b) await use(b, what); } catch (e) { toast(e.message ?? String(e), "bad", 12000); }
    busy = null; redraw();
  }
  /** Makes the video of the scene and the logo as it lies now. */
  async function put() {
    const x = state().project?.title; if (busy || !x?.scene) return false;
    const made = madeOf(x); let ok = false;
    busy = { what: "the scene with its logo", at: 0, stop: false }; redraw();
    const tell = (k) => { busy.at = k; const e = document.querySelector("#filming"); if (e) e.value = k; };
    try {
      const b = await bake(file(x.scene), x.mark && file(x.mark.file), x.mark, tell, () => busy.stop);
      if (b) { const r = await (await fetch("/api/upload/title.webm", { method: "POST", body: b })).json(); ok = !!(await run("title_update", { video: r.file, made })); if (ok) toast("The logo is in the video."); }
    } catch (e) { toast(e.message ?? String(e), "bad", 12000); }
    busy = null; redraw(); return ok;
  }
  const fromFile = async () => {
    const i = document.createElement("input"); i.type = "file"; i.accept = "video/*";
    i.onchange = () => i.files[0] && make(i.files[0].name, async (tell, stop) => {
      const v = document.createElement("video"); v.muted = true; v.preload = "auto"; v.src = URL.createObjectURL(i.files[0]);
      await new Promise((ok, no) => { v.onloadeddata = ok; v.onerror = () => no(new Error("This browser cannot play that video.")); });
      if (v.duration > 180) toast("Only its first 3 minutes are taken.", "warn");
      return film((t) => new Promise((ok) => { const x = Math.min(t, v.duration - 0.001); if (Math.abs(v.currentTime - x) < 1e-4) return ok(v); v.onseeked = () => ok(v); v.currentTime = x; }), Math.min(180, v.duration), 0.8, tell, stop);
    });
    i.click();
  };
  function title() {
    const p = state().project;
    if (!p) return h("div.dim", {}, "Open a project first.");
    const x = p.title ?? { layers: [] }, set = (a) => run("title_update", a), L = x.layers ?? [], one = (i, a) => set({ layers: L.map((y, j) => (j === i ? { ...y, ...a } : y)) }), cs = p.cutscenes ?? [];
    const png = async (f) => { const u = await upload(".png"); if (u) f(u.path); };
    const m = x.mark, move = (a) => set({ mark: { ...x.mark, ...a } }), own = x.scene || x.video;
    const stage = h("div.stage", {}, own ? h("video", { src: file(own), muted: true, autoplay: true, loop: true }) : h("div.dim", {}, "The game's own video"), m ? null : x.logo ? h("img.logo", { src: file(x.logo), alt: "Logo" }) : h("div.logo.dim", {}, "The game's logo"),
      h("div.list", {}, ["Continue", x.entry?.label, "Options"].filter(Boolean).map((t) => h("span", {}, t))));
    if (m) {
      const e = h("div.mark", { title: "Drag to move it; the corner sizes it" }, h("img", { src: file(m.file), alt: "Logo", draggable: false }), h("i")), lie = (q) => { e.style.left = q.x * 100 + "%"; e.style.top = q.y * 100 + "%"; e.style.width = (q.width / 1920) * 100 + "%"; };
      lie(m);
      e.addEventListener("pointerdown", (d) => {
        d.preventDefault(); if (busy) return;
        const b = stage.getBoundingClientRect(), x0 = (d.clientX - b.left) / b.width, y0 = (d.clientY - b.top) / b.height, big = d.target.tagName === "I"; let q = null;
        const mv = (v) => {
          const px = (v.clientX - b.left) / b.width, py = (v.clientY - b.top) / b.height;
          if (big) q = { ...m, width: Math.round(Math.max(80, Math.min(1920, Math.abs(px - m.x) * 2 * 1920))) };
          else { q = { ...m, x: +(m.x + px - x0).toFixed(4), y: +(m.y + py - y0).toFixed(4) }; if (!v.altKey) { if (Math.abs(q.x - 0.5) < 0.008) q.x = 0.5; if (Math.abs(q.y - 0.5) < 0.012) q.y = 0.5; } stage.classList.toggle("midx", q.x === 0.5); stage.classList.toggle("midy", q.y === 0.5); }
          lie(q);
        }, up = () => { removeEventListener("pointermove", mv); removeEventListener("pointerup", up); stage.classList.remove("midx", "midy"); if (q) move({ x: q.x, y: q.y, width: q.width }); };
        addEventListener("pointermove", mv); addEventListener("pointerup", up);
      });
      stage.append(e);
    }
    L.forEach((y, i) => {
      const e = y.kind === "image" ? h("img.lay", { src: file(y.file), alt: "", draggable: false, style: `width:${(y.size / 1920) * 100}%` }) : h("span.lay", { style: `font-size:${(y.size / 1920) * 100}cqw;color:${y.color}` }, y.text);
      e.style.left = y.x * 100 + "%"; e.style.top = y.y * 100 + "%"; if (i === layer) e.classList.add("on");
      e.addEventListener("pointerdown", (d) => { d.preventDefault(); const b = stage.getBoundingClientRect(); let at = null; const mv = (m) => { at = { x: +((m.clientX - b.left) / b.width).toFixed(3), y: +((m.clientY - b.top) / b.height).toFixed(3) }; e.style.left = at.x * 100 + "%"; e.style.top = at.y * 100 + "%"; }, up = () => { removeEventListener("pointermove", mv); removeEventListener("pointerup", up); layer = i; if (at) one(i, at); else redraw(); }; addEventListener("pointermove", mv); addEventListener("pointerup", up); });
      stage.append(e);
    });
    const y = L[layer];
    return h("div.titlebox", {}, h("div", {}, stage, h("div.dim.small", { style: "margin-top:5px" }, "Roughly as it will look: drag the logo, texts and pictures. The game places its own menu."),
        x.scene && h("div.bar", { style: "margin:6px 0" }, h("button" + (stale(x) ? ".go" : ""), { disabled: !!busy || !stale(x), title: "Takes a few minutes: every picture is made again", onclick: put }, stale(x) ? "Put it in the video" : "The video is up to date"))),
      h("div.scrolls", {}, h("h3", {}, "Background"), busy ? h("div", {}, h("div.small", {}, `Making the video of ${busy.what}. Leave this window open.`), h("progress#filming", { value: busy.at, max: 1, style: "width:100%" }), h("button", { onclick: () => { busy.stop = true; } }, "Stop"))
        : [h("div.bar", { style: "flex-wrap:wrap" }, h("button", { disabled: !cs.length, title: cs.length ? "Films it as the viewport shows it" : "Make a cutscene first", onclick: (ev) => env.menu(ev.currentTarget, cs.map((c) => [c.name, () => make(c.name, (tell, stop) => env.cine.shoot(c.id, 0.8, tell, stop))])) }, "Film a cutscene"), h("button", { title: "Any video this browser plays: it is made the kind the game takes", onclick: fromFile }, "Use a video"), x.video && h("button.quiet", { title: "The game's own video again", onclick: () => set({ video: "", scene: "", made: "" }) }, "✕")), h("div.dim.small", {}, x.video ? `Now: ${x.videoOf || "a video"}. ` : "", "The game's title plays a video, not a live scene. For the game's own lighting, play the cutscene in a playtest, record the screen, and use that video.")],
        h("h3", { style: "margin-top:10px" }, "Logo and music"), field("Logo", h("div.bar", { style: "margin:0" }, h("button", { onclick: () => png((f) => (x.scene ? set({ mark: { x: 0.5, y: 0.465, width: 800, from: 2.4, ...m, file: f } }) : set({ logo: f }))) }, m || x.logo ? "Change" : "Choose a PNG"), (m || x.logo) && h("button.quiet", { title: "Take it away", onclick: () => set({ mark: { file: "" }, logo: "" }) }, "✕"))),
        m && [field("Across, %", h("div.bar", { style: "margin:0" }, num(+(m.x * 100).toFixed(2), (v) => move({ x: v / 100 }), { step: 0.5 }), h("button.quiet", { onclick: () => move({ x: 0.5 }) }, "Centre"))), field("Down, %", h("div.bar", { style: "margin:0" }, num(+(m.y * 100).toFixed(2), (v) => move({ y: v / 100 }), { step: 0.5 }), h("button.quiet", { onclick: () => move({ y: 0.5 }) }, "Centre"))),
          field("Width", num(m.width, (v) => move({ width: v }), { min: 40, max: 3840, step: 10 })), field("Comes after, s", num(m.from, (v) => move({ from: v }), { min: 0, max: 20, step: 0.1 }))],
        field("Music", h("div.bar", { style: "margin:0" }, x.music && h("button", { onclick: () => new Audio(file(x.music)).play() }, "▶"), h("button", { onclick: async () => { const u = await upload(".wav,.ogg"); if (u) set({ music: u.path }); } }, x.music ? "Change" : "Choose a .wav or .ogg"), x.music && h("button.quiet", { onclick: () => set({ music: "" }) }, "✕"))),
        x.music && h("div.dim.small", {}, "Plays over and over while the title is there; the game's own title music is kept still.")),
      h("div.scrolls", {}, h("h3", {}, "Over it"), h("div.bar", {}, h("button", { onclick: () => { layer = L.length; set({ layers: [...L, { kind: "text", text: "A new adventure", x: 0.5, y: 0.6, size: 44, color: "#ffffff" }] }); } }, "+ Text"), h("button", { onclick: () => png((f) => { layer = L.length; set({ layers: [...L, { kind: "image", file: f, x: 0.5, y: 0.5, size: 500 }] }); }) }, "+ Picture")),
        y && [y.kind === "text" ? [field("Text", h("textarea", { rows: 2, value: y.text, onchange: (e) => one(layer, { text: e.target.value }) })), field("Colour", h("input", { type: "color", value: y.color, onchange: (e) => one(layer, { color: e.target.value }) }))] : null, field(y.kind === "text" ? "Height" : "Width", num(y.size, (v) => one(layer, { size: v }), { min: 8, step: 2 })), h("button.quiet", { onclick: () => { const i = layer; layer = -1; set({ layers: L.filter((_, j) => j !== i) }); } }, "Delete")],
        h("h3", { style: "margin-top:10px" }, "One more line in the menu"), field("Line", h("input", { value: x.entry?.label ?? "", placeholder: "none", onchange: (e) => set({ entry: { ...x.entry, label: e.target.value } }) })), x.entry && field("Its page", h("textarea", { rows: 4, value: x.entry.text ?? "", placeholder: "Credits, a story so far…", onchange: (e) => set({ entry: { ...x.entry, text: e.target.value } }) })),
        h("div.bar", { style: "margin-top:12px" }, h("button.go", { disabled: env.running(), title: stale(x) ? "Makes the video first, then starts the game at its title screen" : "Starts the game and stops at its title screen", onclick: async () => (stale(state().project?.title) && !(await put()) ? null : run("playtest_start", { title: true })).then((r) => r && toast("The game is starting, at its title screen.")) }, "See it in the game"), h("button.quiet", { onclick: () => set({ off: !x.off }) }, x.off ? "Turn on" : "Turn off"))));
  }
  return { events, title };
}
