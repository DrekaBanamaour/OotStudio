// A box for one of a long list of the game's names: type it, open the short list under it, or open the whole list.
export function picker({ h, put, toast }) {
  const lists = new Map(); // name -> promise of [{ id, name?, group? }]
  /** What a kind of thing can be, read once. */
  const all = (key, load) => { if (!lists.has(key)) lists.set(key, load().catch((e) => { lists.delete(key); toast(e.message ?? String(e), "bad"); return []; })); return lists.get(key); };
  const hit = (x, q) => q.every((w) => (x.id + " " + (x.name ?? "")).toLowerCase().includes(w));
  const words = (s) => s.toLowerCase().split(/[\s_]+/).filter(Boolean);
  const row = (x, on, go) => h("div" + (on ? ".on" : ""), { role: "option", onmousedown: (e) => { e.preventDefault(); go(x); } }, h("span", {}, x.name ?? x.id), x.name && h("span.dim.mono", {}, x.id));

  /** The whole list in a window: groups on the left, a search over it. */
  async function whole({ title, key, load, value, done }) {
    const m = document.querySelector("#modal"), close = () => { m.hidden = true; m.replaceChildren(); };
    const find = h("input", { placeholder: "Search", autofocus: true }), groups = h("div.picks-groups"), box = h("div.picks-list", { role: "listbox" }), count = h("span.dim.small"), foot = h("span.mono.small", {}, value || "");
    let group = "", chosen = value, list = null, shown = 400;
    const pick = (x) => { chosen = x.id; foot.textContent = x.id; draw(); };
    const use = () => { if (chosen) { close(); done(chosen); } };
    const draw = () => {
      if (!list) return;
      const q = words(find.value), by = new Map(), match = list.filter((x) => hit(x, q));
      for (const x of match) by.set(x.group ?? "Other", (by.get(x.group ?? "Other") ?? 0) + 1);
      if (group && !by.has(group)) group = "";
      put(groups, h("button" + (group ? "" : ".on"), { type: "button", onclick: () => { group = ""; shown = 400; draw(); } }, `All  ${match.length}`), [...by].sort((a, b) => b[1] - a[1]).map(([g, n]) => h("button" + (g === group ? ".on" : ""), { type: "button", onclick: () => { group = g; shown = 400; draw(); } }, g, h("span.dim", {}, " " + n))));
      const l = match.filter((x) => !group || (x.group ?? "Other") === group);
      put(box, l.slice(0, shown).map((x) => { const r = row(x, x.id === chosen, pick); r.addEventListener("dblclick", use); return r; }), l.length > shown && h("button", { type: "button", onclick: () => { shown += 1000; draw(); } }, `Show more of ${l.length}`));
      count.textContent = `${l.length} of ${list.length}`;
    };
    find.addEventListener("input", () => { shown = 400; draw(); });
    put(m, h("form.dlg.picks", { onsubmit: (e) => { e.preventDefault(); use(); }, onkeydown: (e) => { if (e.key === "Escape") close(); } }, h("h2", {}, title), h("div.bar", {}, find, count), h("div.picks-body", {}, groups, box),
      h("div.foot", {}, foot, h("span", { style: "flex:1" }), h("button", { type: "button", onclick: close }, "Cancel"), h("button.on", { type: "submit" }, "Use this"))));
    m.hidden = false;
    put(box, h("div.dim", {}, "Reading the game's list…"));
    find.focus();
    list = await all(key, load);
    draw();
    box.querySelector(".on")?.scrollIntoView({ block: "center" });
  }

  /** The box itself. `done` gets the name chosen or typed. */
  return function pick({ title, key, load, value = "", placeholder = "", done, names }) {
    const input = h("input", { value: names?.[value] ?? value, placeholder, title: value, autocomplete: "off", spellcheck: "false" }), drop = h("div.combo-list", { hidden: true, role: "listbox" });
    let list = null, typed = false;
    const shut = () => { drop.hidden = true; drop.remove(); };
    const take = (x) => { shut(); typed = false; input.value = x.name ?? x.id; input.blur(); if (x.id !== value) done(x.id); };
    const draw = () => {
      if (!list) return put(drop, h("div.dim", {}, "Reading the game's list…"));
      const q = typed ? words(input.value) : [], l = list.filter((x) => hit(x, q));
      put(drop, l.slice(0, 80).map((x) => row(x, x.id === value, take)), !l.length ? h("div.dim", {}, "Nothing by that name.") : l.length > 80 && h("div.dim", { onmousedown: (e) => { e.preventDefault(); shut(); whole({ title, key, load, value, done }); } }, `${l.length - 80} more: open the full list`));
    };
    const open = async () => {
      const r = input.getBoundingClientRect(), below = innerHeight - r.bottom;
      drop.style.cssText = `left:${r.left}px;width:${Math.max(r.width + 52, 380)}px;` + (below > 240 ? `top:${r.bottom + 2}px;max-height:${Math.min(320, below - 10)}px` : `bottom:${innerHeight - r.top + 2}px;max-height:${Math.min(320, r.top - 10)}px`);
      if (drop.style.width && r.left + parseFloat(drop.style.width) > innerWidth - 6) { drop.style.left = "auto"; drop.style.right = "6px"; }
      document.body.append(drop); drop.hidden = false; draw();
      if (!list) { list = await all(key, load); if (!drop.hidden) draw(); }
      drop.querySelector(".on")?.scrollIntoView({ block: "nearest" });
    };
    input.addEventListener("focus", () => { input.select(); open(); });
    input.addEventListener("input", () => { typed = true; if (drop.hidden) open(); else draw(); });
    input.addEventListener("blur", () => { shut(); if (typed) { typed = false; const v = input.value.trim(), x = list?.find((i) => i.id.toLowerCase() === v.toLowerCase() || i.name?.toLowerCase() === v.toLowerCase()); if (v && (x?.id ?? v) !== value) done(x?.id ?? v); else input.value = names?.[value] ?? value; } });
    input.addEventListener("keydown", (e) => { if (e.key === "Enter") { e.preventDefault(); const first = typed && list?.find((x) => hit(x, words(input.value))); if (first) take(first); else input.blur(); } else if (e.key === "Escape") { typed = false; input.blur(); } e.stopPropagation(); });
    return h("div.combo", {}, input, h("button", { type: "button", title: "Short list", "aria-label": "Short list", onmousedown: (e) => { e.preventDefault(); drop.hidden ? input.focus() : input.blur(); } }, "▾"), h("button", { type: "button", title: "The full list", "aria-label": "The full list", onclick: () => whole({ title, key, load, value, done }) }, "⤢"));
  };
}
