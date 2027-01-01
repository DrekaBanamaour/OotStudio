# How OOT Studio is built

One Windows program, `OOT Studio.exe`, with no installer and no dependencies: a Go server on this PC only, the editor's
page inside it, and an MCP server on the same operations. A project compiles to an ordinary Longshot mod.

    page (three.js)  ─┐                      ┌─ store: project, scenes, undo, files
    MCP client       ─┼─ operations (core) ──┤
    command line     ─┘                      └─ Engine ── Longshot adapter ── Longshot.exe mod … / the running game

## Parts

| Folder | What it knows | Knows of Longshot |
|---|---|---|
| `internal/core` | The project model, undo, jobs, and every operation, once, with its arguments' schema | No |
| `internal/server` | Serves the page and turns the same operations into MCP tools | No |
| `internal/terrain` | Height fields, brushes, painting, land forms, making meshes of ground | `game.go` only: the shape of the game's ground |
| `internal/geom` | Meshes, the pictures the studio paints, cutting collision | No |
| `internal/phive` | The game's collision files and data tables, as bytes | It writes what this game reads |
| `internal/longshot` | Everything of Longshot: its tool, its index, its mod format, playtests, the live link | Yes, and nothing else is |
| `web/src` | The editor's page. It has no operation of its own: what a button does, an MCP tool does | No |

`core.Engine` is the line between the reusable half and Longshot. An adapter for another engine or game answers its
methods (maps, assets, build, play, live link) and says in `Capabilities` what the editor may not assume.

## From a project to the game

1. `compile.go` turns scenes into a mod's files: props, solids and placements in `data/content.json`, meshes and
   collision in `romfs/`, changes of the game's objects in `patches/`, and scenes in `data/studio.json`.
2. `runtime/content.ts` declares them when Longshot builds the mod. `runtime/main.ts` runs in the game: it takes Link to
   the scene, watches the doors and answers the studio.
3. A playtest runs Longshot with a copy of the player's profile and save in `data/playtest-profile`. The mod is linked in
   there, never in the player's own profile.
4. `bridge.go` talks to the running game over Longshot's control pipe.

What is read of the game goes in `data/cache` on this PC. No model, texture or map of the game's goes in a project or a
mod made to share; changes to the game's files are written as patches that hold the change alone.

## Scenes and zones

A scene is either built inside one of the game's maps, which *hosts* it, or is a **zone**: a map of the project's own,
under a name none of the game's has (`Zn<project>_<name>_Child`). `core.Zone` says which of the game's maps it takes its sky, light and
rendering from (`Like`), and how far it reaches.

A map, for the game, is a set of files and rows that name each other. `zone.go` writes them:

| What | Where |
|---|---|
| Its settings | `Banc/GameBancParam/<map>.game__banc__GameBancParam.bgyml` |
| Its placements | `Banc/<folder>/<map>_Dynamic` and `_Static.bcett.byml.zs`. The studio's own go in through Longshot's `content.place` |
| Its solid ground | `Phive/StaticCompoundBody/<folder>/<map>.Nin_Ounce_NVN2.bphsc.zs` |
| Its row among the maps | `RSDB/GameBancInfo` (a patch) |
| Where Link arrives in it | `StartPos` placements, and `Banc/BancBasedResource/StartPos`, in the game's base and add-on copies (patches) |
| Its place names | `Banc/BancBasedResource/LocationArea`, both copies (patches) |
| The way there | An event for each destination that calls the game's own `Dm_SY_BancChangeGo` with the map and the start place |

`ZoneWays` are different ways of writing the settings; the one the running game took is kept for that game version.
`ZoneParts` leaves parts out, for the test that finds what the game does not take.

## What counts as working

A feature works when its result was seen in the running game. The program's `--...-test` switches run those checks and write reports in
`data/`; the README's table says what they found and when.

Most of the formats were learned from Longshot's source, so the unit tests can also compare with Longshot's own code.
They skip that unless these variables name builds of small programs over Longshot's `content` crate:

| Variable | The program |
|---|---|
| `STUDIO_JUDGE` | Reads a built mod as Longshot does, and gives its props, placements and collision back |
| `PHIVE_ORACLE`, `COMPOUND_ORACLE`, `BYML_ORACLE` | Write a collision mesh, a map's solids, a data table: the studio's must be the same bytes |
| `PATCH_ORACLE` | Applies a patch to a table or an event |
| `STUDIO_OUT`, `STUDIO_PACK` | A folder for the mods the tests build, and a made-up actor pack |

## Scripts, live code and the rest of what agents can do

- `internal/core/ops_code.go`: `batch`, `api_search`, `script_*`, `mod_file_*`, `game_run`, `game_player`, `game_item`, `game_flag`, `game_event`, `game_travel`. All are in the one registry, so the window has them too (the Scripts tab).
- `internal/longshot/scripts.go`: a project's scripts become `src/user/<id>.ts`, started by a made `src/entry.ts`. Longshot takes static imports alone (no `import()`), so each script's default export is called in a `try`: one that throws is logged and stops none of the others. An error at a module's top level still stops the mod.
- Permissions: `play.go`'s `checked` builds, has Longshot's own checker read the mod, adds what the code turns out to use, and checks again. `mayAsk` is the most a project may have: never the game's memory or code, never the network.
- `game_run` makes a module of a piece of code (`runModule`) and runs it over the bridge's `mod_eval`, with the mod's own permissions. `playtest_start` with `fullAccess` adds `liveAsk`.
- `connect.go`: `--connect-claude` adds a copy of the program (`data/mcp/`) to the Claude desktop app's settings.

## Tests over the real Longshot program

`LONGSHOT_EXE` (and `LONGSHOT_PROFILE`, any profile folder) names a Longshot.exe; off Windows it runs under Wine. `TestLongshotTakesOurBuilds` has its checker read every kind of build and its `mod test` start them in its script engine over a fake game. **Run it before each delivery**: a build it refuses starts no playtest.

`BNTX_ORACLE` names Longshot's own texture writer, which `internal/bntx` is compared with byte for byte. `internal/chart` draws an area's map picture; `songbook.go` adds songs to the game's book.

## Inventory, own items, test saves

- `internal/core/ops_item.go`: `inventory_get/set` (what Link has as a playtest starts; changed at once in a running one), `item_*` (items of the project's own), `playtest_save_reset`.
- `internal/longshot/items.go`: an own item is `content.item`, a copy of one of the game's. `save.flags` is asked for, or the bag would not keep it. `my:<id>` names one in the studio, `:<id>` in Longshot.
- `internal/longshot/saves.go`: each playtest makes its profile anew, so what the last one saved is put by in `data/playtest-saves/<project>` and that project goes on from it. The player's own saves are only read.
- A driver update makes Longshot rebuild every shader once, about 8 minutes in which the bridge says `boot`, frame 0. `play.go` reads the progress off its log. This was once mistaken for an area that hangs the game.

## Equipment, pickers, themes (0.7.0)

`internal/core/ops_item.go` holds what an item is (kind, model, fit, colour, powers); `internal/longshot/gear.go` turns it into Longshot content (a new item, or a change to one of the game's) and `runtime/gear.ts` applies powers while it is worn. `web/src/pick.js` is the one list box; its lists are named in `LISTS` in `app.js`. A theme is a block of CSS variables in `themes.css` and a line in `themes.js`.

## Cutscenes, events, title screen (0.8.0)

`internal/core/ops_story.go` holds cutscenes, events and their checks; a `Step` is both an event's step and a cutscene's cue. `internal/longshot/story.go` compiles them: objects that events name become `things` with the actors they are made of, and in a zone such an object carries its own solid instead of being part of the zone's ground. `runtime/story.ts` plays them. It keeps flags, done events and vanished things in the save's own store under `studio-story`. `web/src/cine.js` has the timeline, the preview (the same curve as `viewAt` in `story.ts`: change both) and the AV1 film; `web/src/steps.js` the form of a step; `web/src/story.js` the Events and Title tabs. `ops_title.go` and `runtime/title.ts` are the title screen.

## Majora's Mask 3D (0.9.0)

`internal/n3ds` reads the dump and knows nothing of the studio: `rom.go` (NCSD, NCCH, RomFS, LzS, GAR/ZAR), `texture.go`, `model.go` (CMB 6 and 10), `scene.go` (ZSI: starts, solid faces, water; names of places), `build.go` (a model to meshes the engine takes), `glb.go`.
`build.go` assumes nothing of the engine's sampler or of see-through textures: faces are cut where a picture repeats (pictures that repeat often are put side by side first), mirrored ones are mirrored into the picture, holes are cut out of the faces, faces seen from both sides are there twice.
`internal/core/mm.go` and `ops_mm.go` hold the rest. An `Import` is the recipe (what, scale, swaps); each mesh of it has an `Origin` with its room, key and place, so that a swap builds the same meshes again in new files, named by what is in them, and undo finds the old ones. Meshes whose `Origin.Solid` is set are solid in a zone and never drawn. A release with a mesh that has an `Origin` is refused in `compile.go` and `gear.go`.
Units: 0.03 m for a place's; models are sized by the game's code, so `mmScale` guesses. Tests: `build_test.go` (wrapping, holes, area), `import_test.go`; STUDIO_PROJECT names a project folder for Longshot's checker to read.
