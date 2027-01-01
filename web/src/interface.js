// The Interface tab: the game's menus, windows and HUD in other colours, part by part.
const PARTS = [["menus", "Menus", "Pause menu, equipment, items, options, save files, the title's menu"], ["messages", "Messages", "Message windows, hints, the shop's card"], ["hud", "HUD", "Buttons, counters, timers, places' names"], ["ocarina", "Ocarina", "The sheet and its parchment"], ["maps", "Maps", "Frames and paper"]];
const PRESETS = [["Dark purple", "#4b1d80"], ["Midnight blue", "#1d3a80"], ["Deep green", "#1d6b3a"], ["Blood red", "#80201d"], ["Teal", "#1d6b75"], ["Rose", "#80205c"]];
const LOOK = { menus: ["#2c1c09", "#49300e", "#0a0604", "#fffcc6"], messages: ["#0f0905", "#36250d", "#050200", "#fffcc6"], hud: ["#170f0a", "#33240c", "#0a0604", "#fffcc6"], ocarina: ["#e0d3a6", "#9a8044", "#b79f60", "#36250d"], maps: ["#cdb183", "#784311", "#a4571f", "#36250d"] };

const rgb = (s) => [1, 3, 5].map((i) => parseInt(s.slice(i, i + 2), 16) / 255);
const hsl = ([r, g, b]) => { const a = Math.max(r, g, b), z = Math.min(r, g, b), d = a - z, l = (a + z) / 2; if (d < 1e-6) return [0, 0, l]; const h = a === r ? ((g - b) / d + 6) % 6 : a === g ? (b - r) / d + 2 : (r - g) / d + 4; return [h * 60, Math.min(1, d / Math.max(1e-6, 1 - Math.abs(2 * l - 1))), l]; };
/** What the build does to a colour (internal/longshot/uilook.go: dye). */
function dye(c, to, u) {
  if (!to || u.off) return c;
  const [h, s, l] = hsl(rgb(c)); const red = h < 12 || h > 345; if (s < 0.08 || (h > 70 && !red) || (red && l > 0.25)) return c;
  const [H, S] = hsl(rgb(to)); if (l > 0.75 && u.text) return u.text;
  return l > 0.75 ? `hsl(${H} ${Math.min(1, 0.35 + 0.5 * S) * 100}% ${Math.min(0.96, l) * 100}%)` : `hsl(${H} ${Math.min(1, 0.35 * s + 0.65 * S) * 100}% ${Math.min(1, (l + 0.045 * Math.max(0, 1 - l / 0.25)) * (1 + (u.light || 0))) * 100}%)`;
}

export function interfaceTab(env) {
  const { h, field, run, state, toast } = env;
  return function panel() {
    const p = state().project; if (!p) return h("div.dim", {}, "Open a project first.");
    const u = p.ui ?? {}, set = (a) => run("ui_look_update", a), C = (k, i) => dye(LOOK[k][i], u[k], u);
    const card = (k, name) => h("div.uic", { style: `background:linear-gradient(${C(k, 0)},${C(k, 2)});border-color:${C(k, 1)};color:${C(k, 3)}` }, h("b", {}, name), h("span", { style: `background:${C(k, 1)}` }, k === "menus" ? "Options" : k === "messages" ? "Hello there." : k === "hud" ? "Ⓐ Open" : k === "ocarina" ? "♪ ♫ ♪" : "Hyrule Field"));
    return h("div.cinebox", { style: "grid-template-columns:minmax(260px,1fr) minmax(300px,1.1fr) minmax(200px,.8fr)" },
      h("div.scrolls", {}, h("h3", {}, "About how it will look"), h("div.uics", {}, PARTS.map(([k, n]) => card(k, n))), h("div.dim.small", { style: "margin-top:6px" }, "The shapes, carvings and pictures stay the game's. Hearts, magic, items, icons and warnings keep their colours.")),
      h("div.scrolls", {}, h("h3", {}, "Parts"), PARTS.map(([k, n, what]) => field(n, h("div.bar", { style: "margin:0", title: what }, h("input", { type: "checkbox", checked: !!u[k], onchange: (e) => set({ [k]: e.target.checked ? u.menus || "#4b1d80" : "" }) }), u[k] ? h("input", { type: "color", value: u[k], onchange: (e) => set({ [k]: e.target.value }) }) : h("span.dim.small", {}, "the game's own")))),
        h("h3", { style: "margin-top:10px" }, "Navi"), field("Her glow", h("div.bar", { style: "margin:0;flex-wrap:wrap", title: "Her light, halo and dust. The red she turns on a lock-on stays." }, h("input", { type: "checkbox", checked: !!u.navi, onchange: (e) => set({ navi: e.target.checked ? "#ffe070" : "" }) }), u.navi ? h("input", { type: "color", value: u.navi, onchange: (e) => set({ navi: e.target.value }) }) : h("span.dim.small", {}, "her own blue"), [["Tatl", "#ffe070"], ["Tael", "#8a4dff"]].map(([n, c]) => h("button", { onclick: () => set({ navi: c, off: false }) }, h("i.sw", { style: `background:${c}` }), n)))),
        h("h3", { style: "margin-top:10px" }, "Ready colours for the menus"), h("div.bar", { style: "flex-wrap:wrap" }, PRESETS.map(([n, c]) => h("button", { onclick: () => set({ menus: c, off: false }) }, h("i.sw", { style: `background:${c}` }), n)))),
      h("div.scrolls", {}, h("h3", {}, "All coloured parts"), field("Words", h("div.bar", { style: "margin:0" }, h("input", { type: "checkbox", checked: !!u.text, title: "A colour of their own", onchange: (e) => set({ text: e.target.checked ? "#efe4ff" : "" }) }), u.text ? h("input", { type: "color", value: u.text, onchange: (e) => set({ text: e.target.value }) }) : h("span.dim.small", {}, "a pale shade"))),
        field("Brightness", h("input", { type: "range", min: -0.6, max: 1.5, step: 0.05, value: u.light ?? 0, onchange: (e) => set({ light: +e.target.value }) })),
        h("div.bar", { style: "margin-top:12px" }, h("button.go", { disabled: env.running(), onclick: () => run("playtest_start", {}).then((r) => r && toast("The game is starting: press + for its menu.")) }, "See it in the game"), h("button.quiet", { onclick: () => set({ off: !u.off }) }, u.off ? "Turn on" : "Turn off")),
        h("div.dim.small", {}, "Seen from the next start of the game. Wood and parchment take the nearest of six hues.")));
  };
}
