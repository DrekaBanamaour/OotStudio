# OOT Studio

A modding editor for the Ocarina of Time remake running on Longshot. **Early: read "State" before trusting it.**

## State (31 December 2026)

| Part | State |
|---|---|
| Reading Longshot's index of the game's files | Works on the real index: 186,583 files, 26,236,422,768 bytes |
| Reading real actors, maps, models, textures and data files | **Works on the real game**: the connection test passed on 31 December 2026. Kokiri Forest: 4,197 objects of 482 kinds, 397 models, 1,328 textures |
| Showing a real map in the editor | Works. Surfaces the game colours in some other way (blended with the terrain, water) have a plain tone, and `data/diagnostics` lists them |
| Placing and changing the game's objects, building a mod | Longshot's `mod check` accepts generated mods; **not yet seen in the game** |
| Making terrain: sculpting, painting, land forms, water, plants, importing and exporting heights | Works in the editor, and the ground, its painted textures and its trees are drawn in the game. **Its collision holds Link**: measured on 31 December 2026, he stood within 4 mm of the ground drawn |
| Playtests and the live link | The game starts from the studio, answers it, and Link is taken to the spawn (seen on 31 December 2026). A project is allowed what it asks for in the studio's own playtest profile, never in yours |
| The game's own foliage, terrain, fog, baked light, effects | Not read: a map looks emptier and flatter than in the game |
| Animations, sounds | Listed by name only |
| Replacing the game's own models and textures | Not written |
| New areas of their own (zones) | **Seen in the game** (31 Dec 2026): a 16 x 16 m test area loaded as its own map, its floor solid, Link walking on it. Its doors and its map picture are not tried there yet |
| Inventory and items of the project's own | In Longshot's own script engine over its fake game; **not yet seen in the game** |

The box, stair and wall shapes and the starting materials are the studio's own, not the game's.
Earlier pictures of a "FakeGrove" map were of made-up test data. None of it is in this folder.

### Terrain, as it is

- Up to 512 by 512 cells and 8 painted layers, in pieces of 32 cells. Its layers may wear the game's textures in a playtest; a mod to share needs materials of its own, and the export says so.
- Terrain stands in one of the game's maps (high above it, as it is made), or in a zone, once the game loads those.
- Water is the game's water surface to look at. Link does not swim in it.
- The game's scenery, newly placed, has no collision of its own; planted trees get a solid trunk from the studio.
- Collision is a mesh, the kind the game's own ground has, in a file the mod adds. In some places above Kokiri Forest the
  game takes Link for out of bounds and sends him back: that is the forest's limit, not the ground's.

## Where the game's data comes from

    your .nup  <-  longshot_romfs.idx (names, sizes, places)  <-  Longshot.exe mod data | mod catalog | mod asset  <-  OOT Studio

- `internal/longshot/tool.go` finds and runs Longshot.exe
- `internal/longshot/romfs.go` reads the index
- `internal/longshot/catalog.go` reads lists, maps, models, textures and data files
- `connecttest.go` checks all of it and writes `data/connection/report.txt`

The studio never writes to Longshot's folder or the game file. What it reads of the game goes in `data/`, stays on this
PC, and must not be shared or put in a mod.

## If Longshot says it closed unexpectedly

On some PCs a library of the NVIDIA driver crashes while the game closes. Longshot then shows a window about it, and starts
no game until you press Close there. The studio says so when that is what it waits for.

How the program is built is in `docs/ARCHITECTURE.md`.

## Licence

`internal/phive` is a port of collision code from Longshot, which is under the GNU GPL, version 3 or later. OOT Studio as
a whole is therefore under the GPL too, should you give it to others.

## Building

**On your PC**: open `Build OOT Studio.exe` (in the [releases](https://github.com/DrekaBanamaour/OotStudio/releases)) in the studio's folder. The first time it also fetches Go and a C++ compiler, about 145 MB, into `%LOCALAPPDATA%\OOTStudioBuild`; after that only what changed is built. `"Build OOT Studio.exe" -source <folder>` builds a copy of the source you changed yourself.

`build.sh`, on Linux, builds the studio with its native window; it says what it needs. GitHub runs it on every push to `main`, and publishes the program when `version` in `main.go` is a new one.

## New in 1.9.1

- **The project's songs are played back as the game's own are.** Each takes the place of one of the game's songs that is turned off:
  Link plays it again in his light, its notes come over the staff, "You played ...!" ends it, and it is in the songbook by its name. The
  tune is made from its notes.
- A film no longer ends in a fall: Link is put down before the picture goes, and nothing hurts him in one.
- The black bars and the fades of cutscenes reach the right edge of a window that is wider than the picture.
- An area's music rests from the end of a song until what the song does is over, and in films. One with the game's morning tune is still
  from dusk, and begins after that tune.
- State: built and run over Longshot's fake game. **The songs' playback is not yet seen in the game.**

## New in 1.9.0

- **Films from Blender.** Animate the camera, Link's whole body and anything else in Blender, export one `.ootfilm` with the studio's
  add-on, and it is a cutscene: Link may fly and take any pose, models of your own move, turn, grow and fade, and a *void* puts the
  world out of sight. `cutscene_addon` writes the add-on and says how to set a scene out, `cutscene_import` takes the film, and
  the Cutscenes tab has a button for it.
- A cutscene may have 5000 camera keys (200 before).
- State: the poses were held against Blender's for all 309 of Link's bones, and a film ran in Longshot's own script engine over its
  fake game. **Not yet seen in the game.**

## New in 1.8.0

- **Songs ask in the game's own text window**, in the look's colours, with its own Yes and No. A song's `text` is said there too; `{red:word}` is in the colour the game gives the words that matter.
- **Song of Double Time**: the hour is picked on a painted timeline of the three days.
- **Cutscenes for songs of time** (`song_update`, `effect.cutscene`), and cutscenes that play wherever Link stands (`around`). How to make them: [docs/SONG-OF-TIME-CUTSCENES.md](docs/SONG-OF-TIME-CUTSCENES.md).
- **An area's music rests while the ocarina is out** and goes on from where it was. It is silent while the card of a new day is up, and begins after it.
- `days_set sound`: a sound as the card of a new day comes up.
- Masks Link does not have are shown as "???".
- The world map: the paper that hides places not yet visited is taken off.

## New in 1.7.0

- **How long a day takes** (`days_set minutes`, or under Atmosphere): 12 minutes is the game's own pace. In playtests only: the studio holds the game's clock back.
- **Songs of time**: a song can begin the three days again, let them pass at half the pace until it is played once more, or go on to a later hour the player picks.
- **The game's own songs can be left out** (`song_game`, or in the Songs tab): the ocarina does not know them and Link forgets them.
- The name of a song of the project's is shown as it is played.
- The clock no longer stops at 15:00 in a project that begins in an area of its own, and a scene's hour and "Time stands still" work in playtests.

## New in 1.6.2

- The project's interface colours and its map of the world are in the game again: the game's loader had refused the file that carries both. The whole map is shown, with nothing of Hyrule's under it.
- Time passes in a project that begins in an area of its own. (The game's story holds the clock at 6:00 until Link first comes to Hyrule Field.)
- No more grey, flat stretches of land: in areas with hills all round them the sun stays above the hills, and clouds cast no shadow over them.
- Time stopped in one scene goes on in the next.

## New in 1.6.1

- The game no longer stops at the title screen in a project with its own map of the world.
- The viewport keeps up: every few seconds it is held against the project, and files changed from outside (models, pictures, terrain) are read again. **Refresh** (F5) does it at once.

## New in 1.6.0

- **The three days, redrawn.** The clock, the cards at dawn, the page of masks and the Bombers' Notebook have drawn, thorned frames in the place of plain boxes, and are written in the game's own title face. The project can bring pictures of numerals for them (`days_set numerals`).
- **The pages answer.** A mask you have is put on or taken off from its page (A or X; it goes on as the menu closes). Masks say what they do or where to look; the notebook has each person's hours over the three days, and what is next.
- **A map of the world of the project's own** (`world_map_set`): a picture in the place of the game's map, with the names of the project's areas where you put them. The game's places, its moving flags and water and its clouds are taken off it. Your game's files are not touched: the mod carries the change.

## New in 1.5.0
- **Link walks through an exit.** He goes on the way he was going while the picture darkens, the map changes behind the dark, and he walks in on the other side. (The game's own exits walk him to a marker of theirs; an area of the project's has none, and he turned back for one.)
- **Changes can wait for the studio.** What Claude changes in a project while the studio is open, or too old for it, waits in the project's folder (incoming/) and is taken in as the project opens: one change, which can be undone, and what you changed meanwhile stays.
- What swells from a thing in the sky (sky_set `ring`) is a shell about it, kept to whoever looks.
- data_read reads the game's events too (.bfevfl.zs), and `find` picks out of a list.

## New in 1.4.0
- **Far woods stand where they are put.** The game's far trees are counted in squares of 32 metres, not of 8 as its grass is: the studio laid them out four times too far and too high, in the sky.
- **Land to look at.** A terrain with solid `none` is the country round an area: part of the same ground, as far as 2 km out, drawn coarser the farther it is, and it comes to meet the area's own edge. Link does not walk there and nothing grows on it by itself.
- **sky_set** hangs a model in an area's sky: drawn by itself over the world, so the sun does not light it and it throws no shadow. It can tremble, send waves out from it and be larger each day.
- **days_set** is a story of three days: a clock at the foot of the picture, a card at each dawn, and pages of the pause menu for masks and for people.
- **Houses of the game's keep all their parts** (up to 28; it was 12, and walls were missing).
- Three of the game's trees that turn into a flat picture a little way off, and flickered between the two, keep their shape.

## New in 1.3.1
- **A model that takes the place of one of the game's things** keeps its own relief and sheen (name-normal.png and name-rough.png beside a .lsmesh), and is seen in the shop, in the chest and on the ground too.
- asset_import `ofGame`: a model made of a game's own plays here, and no mod is exported with it.

## New in 1.3.0
- **The game's own kind of ground is drawn.** A piece of it holds its heights twice, once packed for the processor, each as the difference from the one before. Every row of that starts anew from 0; the studio's went on from the row before, so the game read heights that are none and left the ground out wherever it is not at 0. Held against 32 of the game's own pieces.

## New in 1.2.9
- **The ground's pieces are packed as the game's are**, a tenth of the size, and each has its light.

## New in 1.2.8
- **An area's ground is the game's own kind of ground.** The studio wrote one picture for each 40 metres of it, soft close up. It writes a terrain scene now, as Hyrule Field is one (TerrainArc): heights, and which of the game's ninety grounds lie where, up to four mixed at a place. Grass, sand, snow, soil and rock are the game's, as sharp as in its own fields. terrain_drawn goes back to the studio's.
- **Link swims.** Water of Hyrule Field's kind (Obj_WaterPlane_Field_A_01) laid in an area of yours has a body of water under it.
- **scene_raise** lifts a whole scene at once: the game's ground ends at height 0, and its air is as thick as it should be at about 150.

## New in 1.2.7
- **The game's rocks, stumps, fallen trees and houses in an area of yours are objects of the studio's in a playtest**, of the same shape and textures, lit as the rest of the studio's are. Baked light made for an area is not taken by the game, and they stayed black in the shade. A rock's stone, grass and hollows are painted into one picture the first time, which takes a while once. A mod to share keeps the game's own objects.
- **No more playtests without music.** One started while a track was still being made again named files that were gone. It waits for them now.
- **The title's video keeps its detail.** It is written at an even quality in place of an even size, its scene may be 4K, and it is made again by itself when the scene or the logo changes.

## New in 1.2.6
- **The game's rocks, stumps and houses are no longer black in the shade.** The game was never told of the light made for an area: each of its maps has a list of the cells to load (Game/BakeSceneLayerConfig), and areas have one now.
- **An area's music loops where its loop is set.** The loop is in the sound itself now, not timed while it plays. Tracks are made again once, by themselves, a few seconds after the project opens.
- **It plays on under the pause menu, texts and cutscenes.** It ended there, and began again from the start.
- **Playtests reach the title sooner.** Shaders load as the game wants them, out of the driver's cache, in place of all forty thousand before each title.

## New in 1.2.5
- **The game's own rocks, stumps, houses and cliffs are lit in an area of yours.** They take their light from pictures baked for their map, and were black where there are none. Each area gets its own now: an open sky.
- **They are solid too**, in the exact shape of their models: trunks, not leaves. A model of yours set to collide does the same. Very detailed ones are made a little plainer first.
- **Shaders are kept between playtests.** NVIDIA's driver empties the folder it keeps compiled shaders in once they pass a gigabyte, which this game's do alone, so each start could compile them all again. Playtests have a folder of their own now.
- **Maps of areas with far scenery are drawn right.** Hills, mountains and a moon beyond an area's land were drawn as roofs over all of it. They are left out, rocks are drawn as rocks, and a town behind its walls is on the map.
- The Map tab says plainly whether the map shows the whole area or a part of it.

## New in 1.2.2
- **Fixed: the game crashed on entering a large area of your own.** The light the studio makes for an area was laid over everything in it, far hills included: 25,456 cells for Termina Field, where the game's own largest map has 330. It is laid over the land now, and never past what the game's own maps use.

## New in 1.2.1
- Building is much faster too: each material's pictures are made once a build, on all cores, not again for every object that wears it. A field of 950 objects went from over three minutes to 13 seconds.

## New in 1.2.0
- **Playtests start much faster.** The studio packs the textures of your ground, buildings and models itself, on all of the PC's cores, each one once, and keeps them for the next time. Longshot used to do it as the game started, one after another: more than a second a piece, minutes for a large area. Options has a switch for it, should something of yours look wrong in the game.
- **Build OOT Studio.exe** builds the studio on your own PC: open it, and it fetches the newest source from here, builds it, puts it in place and opens it.

## New in 1.1.2
- The memory a build or a playtest's start needs (a whole mod, hundreds of megabytes) goes back to the PC as soon as it is done, instead of staying with the studio.

## New in 1.1.1
- Files left over from adding music and models are cleared away by themselves after two days. They had grown to hundreds of megabytes.

## New in 1.1.0
- **A main menu**: continue, projects with their pictures, playtest, options and updates, over your own scene turning slowly. Click the OOT Studio name at the top left to come back to it.
- **The studio updates itself.** It looks here on GitHub for a newer version, and one button fetches it, checks it, puts it in place and opens again with your project. It is always called "OOT Studio.exe" from now on; the version before is kept in data\previous.
- Houses, roofs and painted wood have the game's own colours in the view.
- Trees no longer show the flat card they turn into far away.
- Models from Majora's Mask 3D keep the dark parts and eyes of their textures (the moon's).

## New in 1.0.0
- **The studio is a Windows program of its own.** Its window, panels and 3D view are drawn by the program itself with the graphics card; no browser and no page. Same layout, tabs, themes, projects and agent tools. It draws only when something changes, and things out of sight or too small to see are left out.
- Edge is used for one thing: writing and reading the title screen's video (AV1). It runs out of sight while that is done, and closes by itself.
- If the window cannot be opened (a graphics driver without OpenGL 3.3), the window of before opens in its place. `--web` opens it on purpose.
- Libraries in it: Dear ImGui, ImGuizmo, cgltf, nlohmann json (MIT), GLFW (zlib), stb, miniaudio (public domain), libogg, libvorbis (BSD, Xiph.Org).

## New in 0.7.0

- **Swords, shields, tunics, masks and boots** of your own (Inventory tab, or `item_create` with `kind`): your own model, texture or colour, a picture, and powers while worn. Masks and boots always take the place of one of the game's, because the game lets Link wear no others.
- **Lists of the game's names**: every box that takes a map, event, actor or item has a short list (▾) and the full list with search and groups (⤢). For tools: `event_list`.
- **Themes**: Studio, Frutiger Aero, Aero Night, Abstract Tech.

Checked with Longshot's own checker and script tests, not yet seen in the running game: the new equipment and its powers.

## New in 0.8.0

- **Cutscenes** (tab, or `cutscene_create`): camera keys on a timeline with a live preview, and cues for speech, titles, fades, shakes, sounds, Link and others moving, things vanishing and appearing.
- **Events** (tab, or `event_create`): what sets them off (a trigger box, pressing A, beaten enemies, a flag, an item, a song), conditions, and steps in order.
- **Title screen** (tab, or `title_update`): logo, background video (a filmed cutscene or any video), music, texts and pictures, one more menu line with a page.

Checked with Longshot's own checker and its script runner over a made-up game. Not yet seen in the running game.

## New in 0.9.0

**Majora 3D** tab: places and models out of your own decrypted dump of Majora's Mask 3D (`.cci` or `.3ds`; looked for in Downloads and Documents, or named there).

- *Places*: choose one (Clock Town's squares, Termina Field, temples, shops), look round it, and bring it in as an area of its own, or into the open scene. Its rooms come as models, one for each texture; its solid faces are the original's own, kept as separate pieces that show with Collision; Link starts at its first entrance and the others are arrivals for doors.
- *Models*: characters, bosses, masks, items, things, in the pose they were made in, without animations. Sizes are a guess: set the height.
- *In this project*: each texture, and what it wears: a remake texture with its relief, a picture of yours, or its own made sharper. Places are dressed in the closest remake textures when they come in, tinted to the old colours.
- *Turn its ground into terrain*: the walkable ground becomes terrain to sculpt and paint; walls and ledges stay.
- *Save as .glb for Blender*.

It plays in your own playtests. A build to export or share is refused while a scene holds any of it: it is Nintendo's work, and stays on your PC. Seen so far: Longshot's own checker takes a build with South Clock Town in it. Not seen yet: the real game with one.
Doors, people, water and what moves (the clock's face) are actors in Majora's Mask, not part of a place: they do not come with it.

## New in 0.9.1

- **Title music** plays as its own track while the title shows, over and over, and fades out when a file is started. The game's own title music, which the engine cannot replace (six channels), is kept still instead.

## New in 0.9.3

- **No logo**: with a see-through PNG as the title's logo, a playtest gets the title's layout with the game's logo taken out, where Longshot's own swap showed it once A was pressed. A mod to share still relies on that swap.

## New in 0.9.4

- **The logo's place** (Title screen tab): drag the logo on the picture, size it by its corner, or type its place, width and when it comes. *Put it in the video* makes the title's video again with it, in the studio's window; *See it in the game* does that first when it is needed. The scene is kept clean in the project, so the logo can be moved any time.
- Old title videos are left out of builds.

## New in 0.9.5

- **Interface** (tab, or `ui_look_update`): the game's interface in other colours, its design kept, part by part: menus, messages, HUD, ocarina, maps. A part with no colour stays the game's. Hearts, magic, items, map marks and warnings keep theirs. Shipped as asset patches, which hold no file of the game.
- The title screen's hidden logo goes the same way, so it works in a shared mod too.

## New in 0.9.8

- **Navi's glow** (Interface tab, or `ui_look_update`'s `navi`): her body, wings, halo, light and dust in any colour, with Tatl's gold and Tael's purple ready. The red she turns on a lock-on stays.

## New in 0.9.9

- **An area's name and map in the game**: an area of the project's own is a place to the game, by its name in the studio, on arrival, on the pause map and on a save file; the map the studio draws of it is on the pause map and the minimap.

## New in 0.9.18

- The window keeps up by itself: after every change it checks that it shows the newest, and a dropped link to the studio is
  made anew. Before, an edit could be saved and the window go on showing the old state.
- Pictures painted over the game's textures show in the viewport. What has no shape to show, such as fog, has a small mark
  however large it is made.

## New in 0.9.17

- **Music tab.** Add an mp3, ogg, wav, flac or m4a, cut it on its waveform, set where its loop starts and ends, or have the loop found. Give it to an area, with the game's own morning tune first at dawn if you like.
- **Areas are lit like the game's own.** Scenery of the game's that stood pitch black in an area of your own now gets its light from the sky.
- **Undergrowth, small stones and far woods.** A terrain layer can grow flowers, ferns and shrubs beside its grass, and carry small stones. Far woods are the game's own.
- **Materials over the game's textures.** A picture of yours with see-through parts can be painted over one of the game's textures, keeping its relief.
- New in the MCP server: `music_list`, `music_add`, `music_update`, `music_delete`, `scene_music`, `zone_woods`, and `plants`, `plantsDense`, `stones` and `stonesDense` in `terrain_layer`.

## New in 0.9.16

- Grass stands on the ground: it was planted one cell (8 m) too high and to the side. Its places are now measured
  against the things that lie on the ground of the game's own Hyrule Field.

## New in 0.9.15

- **Real grass**: a terrain layer can grow the game's own grass (Terrain, a layer's Grass and Grass length), in an area of
  your own: green, fresh, half-withered, withered, icy, desert, mountain. Written in the game's own format.
- **Shapes wear the game's textures**: a material can take one by name (`material_create` texture). For playtests: a mod
  made to share is refused with one, like a terrain's layers.
- Cliffs of a terrain no longer smear: steep ground takes its picture from the side.
- `terrain_import` takes paint too, a greyscale picture for each layer.
- An area's loose solids near each other count as one thing to the game, so a wood costs half as much.

## New in 0.9.14

- **Minimaps show in playtests**: the game shows none anywhere until the Kokiri Forest was visited, which a playtest that
  starts elsewhere never does. The mod marks it visited once Link is in the game (in the playtest's save).
- An area is on the game's own list of visited places, which its map goes by.

## New in 0.9.13

- An area's map pictures are written in the game's own format and size (ASTC), a quarter of what they were.

## New in 0.9.12

- **The map of an area of your own** (pause map and minimap): the game's map screen knows exactly thirty places and looks
  at no more, so an area's map now takes the place of one of them, in your mod only. The first area takes the Haunted
  Wasteland's (child Link never goes there), the second Gerudo's Fortress; from the third on the build says whose it is.
- (0.9.11 was a test build.)

## New in 0.9.10

- **Navi's halo and dust** take her colour too. Their colours are numbers in her effects' own shaders, which the patch changes; the copies among the effects' settings, changed before, are read for her light alone.
- An area's name and map are shown: the game keeps both as "???" until its flag for the place is set, which an area of the project's own now has.
