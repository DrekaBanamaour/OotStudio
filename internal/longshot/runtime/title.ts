// Made by OOT Studio: the project's own title screen: its logo and video in place of the game's, what lies over them,
// and one more line in the menu with a page of its own.
import { has, type Sound, type Voice } from "longshot";
import audio from "longshot/audio";
import game from "longshot/game";
import log from "longshot/log";
import { Box, Image, Text, h, mount, type Mounted, type UiNode } from "longshot/ui";

interface Layer { kind: string; text?: string; file?: string; x: number; y: number; size: number; color?: string }
export interface Title { logo?: string; video?: string; music?: string; entry?: { label: string; head?: string; text?: string }; layers: Layer[] }

const full = { position: "absolute", inset: { left: 0, top: 0 }, size: { width: 1920, height: 1080 } } as const;
function Over(p: { t: Title; page: boolean }): UiNode {
  const e = p.t.entry;
  // (each in a row as wide as the screen about its middle, which keeps a text of any length where it belongs)
  return h(Box, { style: full }, p.t.layers.map((l, i) => h(Box, { key: i, style: { position: "absolute", inset: { left: l.x * 1920 - 960, top: l.y * 1080 - 540 }, size: { width: 1920, height: 1080 }, display: "flex", alignItems: "center", justifyContent: "center", enter: { duration: 0.8, opacity: 0 } } },
    l.kind === "image" ? h(Image, { src: l.file ?? "", fit: "contain", style: { size: { width: l.size, height: "auto" } } }) : h(Text, { style: { font: "game", fontSize: l.size, color: (l.color ?? "#ffffff") as `#${string}`, textAlign: "center" } }, l.text ?? ""))),
    p.page && e ? h(Box, { style: { ...full, background: "#04080ecc", display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", gap: 26, enter: { duration: 0.25, opacity: 0 } } },
      h(Text, { style: { font: "game", fontSize: 60, color: "#f2cf7a" } }, e.head || e.label),
      h(Text, { style: { font: "game", fontSize: 32, lineHeight: 1.45, color: "#ffffff", textAlign: "center", textWrapMode: "wrap", maxSize: { width: 1400 } } }, e.text ?? "")) : null);
}

export function title(t: Title | undefined): void {
  if (!t || !has("game.titleMenu")) return;
  let root: Mounted | null = null, page = false, was = "", listed = false, known = false, logo = !t.logo;
  const tries = (what: string, f: () => boolean): boolean => { try { const ok = f(); log.info(`studio: the title's ${what}: ${ok ? "set" : "not now"}`); return ok; } catch (e) { log.warn(`studio: the title's ${what}: ${e}`); return true; } };
  if (t.video) tries("video", () => game.titleMenu.setVideo(t.video!));
  if (t.logo) logo = tries("logo", () => game.titleMenu.setLogo(t.logo!));
  const draw = (): void => { const el = h(Over, { t, page }); if (root) root.update(el); else root = mount(el, { surface: "hud", stack: false, hideWithGame: false }); };
  const turn = (on: boolean): void => { page = on; try { game.titleMenu.setCapture(on); } catch { /* (the focus has left it) */ } if (root) draw(); };
  if (t.entry) {
    game.titleMenu.entryPressed.on((e) => { if (e.button === "a") turn(!page); else if (page && e.button === "b") turn(false); });
    game.titleMenu.entryFocusChanged.on(() => { if (page) turn(false); });
  }
  // (the game's own title music is kept still by content.ts; this one plays as long as the title is there)
  let tune: Sound | null = null, voice: Voice | null = null, loud = 0;
  if (t.music) { try { tune = audio.load(t.music, { stream: t.music.endsWith(".ogg") }); } catch (e) { log.warn(`studio: the title's music: ${e}`); } }
  const music = (here: boolean, dt: number): void => {
    if (!tune) return;
    if (here && !voice) {
      if (tune.state() === "failed") { log.warn(`studio: the title's music: ${tune.failure()}`); tune = null; return; }
      voice = tune.play({ loop: true }); loud = 1; log.info("studio: the title's music plays");
    } else if (!here && voice) {
      loud -= dt / 0.8;
      if (loud > 0) voice.setVolume(loud); else { voice.stop(); voice = null; }
    } else if (here && voice && loud < 1) { loud = 1; voice.setVolume(1); }
  };
  let next = 0, clock = 0;
  game.frame.on((f) => {
    clock += f.dt;
    const mode = game.state().mode, here = mode === "title";
    music(here, f.dt);
    if (here && was !== "title") { listed = false; next = 0; }
    was = mode;
    if (here && clock >= next) {
      next = clock + 1;
      if (t.entry && !listed) { try { listed = game.titleMenu.setEntry(t.entry.label); } catch (e) { listed = true; log.warn(`studio: the title's entry: ${e}`); } }
      if (!logo) logo = tries("logo", () => game.titleMenu.setLogo(t.logo!));
    }
    // (the file list is the title's too: with an entry of the project's own, the studio knows when the menu shows)
    const e = here && t.entry ? game.titleMenu.entry() : null;
    if (e?.shown) known = true;
    const show = here && (t.layers.length > 0 || page) && (!known || !!e?.shown || page);
    if (show && !root) draw(); else if (!show && root) { root.unmount(); root = null; page = false; }
  });
}
