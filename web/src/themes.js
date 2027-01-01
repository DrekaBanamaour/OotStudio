// The window's looks. Each is a set of CSS variables and a few touches of its own in themes.css.
export const THEMES = [
  { id: "studio", name: "Studio", about: "Dark and quiet", swatch: "linear-gradient(135deg,#1f2322 50%,#d9a441)", sky: 0x7f98a6 },
  { id: "aero", name: "Frutiger Aero", about: "Glass, sky and water", swatch: "linear-gradient(180deg,#e9fbff,#5cc4f0 45%,#1c86c8 50%,#7fd14b)", sky: 0x9fdcf7 },
  { id: "night", name: "Aero Night", about: "Dark glass under an aurora", swatch: "linear-gradient(160deg,#04121f,#0c4a63 45%,#21c28b 70%,#0a1b33)", sky: 0x3d7fa0 },
  { id: "tech", name: "Abstract Tech", about: "Steel, grids and orange", swatch: "repeating-linear-gradient(90deg,#ccd5da 0 6px,#aebac1 6px 7px),#ff5a00", sky: 0xb9c6ce },
];
const KEY = "oot-studio-theme";
let now = "studio";
try { now = localStorage.getItem(KEY) ?? "studio"; } catch { /* (no storage: the usual look) */ }
if (!THEMES.some((t) => t.id === now)) now = "studio";
document.documentElement.dataset.theme = now;
export const theme = () => THEMES.find((t) => t.id === now);
export function setTheme(id) {
  now = id;
  document.documentElement.dataset.theme = id;
  try { localStorage.setItem(KEY, id); } catch { /* (for this window only) */ }
}
