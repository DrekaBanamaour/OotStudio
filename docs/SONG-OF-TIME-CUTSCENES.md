# Cutscenes for the songs of time: a brief for Codex

You are going to make three short cutscenes, one for each song that bends time, in a project that is open in **OOT Studio**. You do it through the studio's own tools. You write no code for this, and you change nothing about the studio itself.

| Song | What it does | The cutscene shows |
| --- | --- | --- |
| Song of Time | Back to 6:00 on the First Day | Time pulls Link backwards |
| Inverted Song of Time | Time runs at half its pace, or at its usual pace again | The world grows heavy and slow |
| Song of Double Time | On to an hour the player picks | The hours race past him |

Read this whole file before the first change. The parts marked **Rule** are not open to taste.

---

## 1. What you are working with

- **OOT Studio** is an editor for the Ocarina of Time remake on Longshot. The project is called **Majora's Mask** (folder `kokiri-forest`); its first area is **Termina Field** (scene `termina-field`).
- It needs **OOT Studio 1.9.0 or later**: films from Blender (section 5a) are new in it.
- The studio has an MCP server. Everything in the editor can be done through its tools, and everything you do can be undone there.
- The cutscene is played by the project's mod in the running game: a camera on a timeline, and cues. It is not one of the game's own event films.

### What exists already, and is not yours to remake

- The songs, the ocarina, the question "Would you like to slow the flow of time?" and its Yes and No. That is the game's own text window.
- The timeline on which the player picks an hour for the Song of Double Time.
- The change of the hour itself, the dark screen it happens under, and the "Dawn of the First Day" card with its sound.

You make only what is between the answer and the dark screen.

---

## 2. Connecting

The studio must be open, with the project loaded.

- **Over HTTP**: the MCP server is at `http://127.0.0.1:47820/mcp` while the studio runs.
- **As a program Codex starts**: `OOT Studio.exe --mcp`. In `~/.codex/config.toml`:

```toml
[mcp_servers.oot-studio]
command = 'C:\Users\Cesar\Documents\majoras mask\OOT Studio\OOT Studio.exe'
args = ["--mcp"]
```

Check the path of the program first, and correct it if the file is somewhere else.

Then, in this order:

1. `studio_status`. It tells the version, the open project and whether a playtest runs. Stop if the version is below 1.9.0 and say so.
2. `scene_get` with `{"scene": "termina-field"}`. Note its `spawn`: the position, and `yaw`.
3. `cutscene_list`. It shows what exists, and the kinds of cue.
4. `song_list`. Note the ids and the `effect` of the three songs.

The tools describe their own arguments. Where this file and a tool's description differ, the tool is right.

---

## 3. When each cutscene plays

```
ocarina played
  -> the game's text window asks (Song of Time, Inverted Song of Time)
     or the timeline opens (Song of Double Time)
  -> Yes, or an hour picked
  -> YOUR CUTSCENE
  -> the hour changes
```

| Song | What comes after your last frame |
| --- | --- |
| Song of Time | The screen goes dark over the **last 0.65 seconds of your cutscene**. Link is then at the start of Termina Field, 6:00, First Day, and the dawn card comes up. |
| Song of Double Time | The same dark cover, also from 0.65 seconds before your end. Link stays where he stood, at the hour picked. The dawn card comes only when the hour is a new day's dawn. |
| Inverted Song of Time | **No dark cover.** The game's view comes back at once, then the text window says that time has slowed. End close to the game's normal view of Link so the cut is not harsh. The same cutscene plays when the player returns time to normal. |

What follows from this:

- **Do not put your own fade to black at the end** of the first two. The cover is there already, and two of them look like a flicker.
- The last 0.65 seconds of those two are seen only in part. Put nothing that matters there.
- If the player skips, the cover starts at once. Nothing in your cues may be needed for the song to work.
- No to the question, or B on the timeline: the cutscene does not play.

---

## 4. The one thing that is different: `around`

A song can be played anywhere, in any area, facing any way. So these three are made with **`around: true`**:

- You write every point **as if Link stood at the scene's spawn, facing as the spawn faces**.
- In the game all points are moved and turned to where he really stands.

For `termina-field` the spawn was `[2.6, 143.8824, 112]` with `yaw` 0 when this was written. Read it again with `scene_get`; it may have been moved.

**Directions at yaw 0**, in metres, y up:

| From Link | Add to the spawn position |
| --- | --- |
| 1 m in front of him | `[0, 0, 1]` |
| 1 m behind him | `[0, 0, -1]` |
| up | `[0, 1, 0]` |
| to his sides | `[1, 0, 0]` and `[-1, 0, 0]` |

The child Link is about 1.1 m tall. Useful heights above his feet: knees 0.3, hands with the ocarina 0.75, face 0.95.

So a close view of his face from the front is:

```json
{ "t": 0, "eye": [2.6, 144.85, 113.5], "look": [2.6, 144.83, 112], "fov": 38 }
```

What `around` rules out:

- **No object of a scene as an actor in it.** In another area it is not there. That means no `actor`, `vanish` or `appear` cue, and no Clock Town, tower or moon you count on being in a certain place.
- **No view far from Link.** Keep the camera within about 6 m of him and above his knees. He may be beside a wall, in a hollow or under a tree, and the camera does not avoid them.
- The sky is always safe to look at. A look straight up from low beside him works anywhere outdoors.

---

## 5. The parts of a cutscene

`cutscene_create` makes one, `cutscene_update` changes one. **`keys` and `cues` are always given whole**: what you leave out is gone.

```json
{
  "name": "Song of Time",
  "scene": "termina-field",
  "length": 7,
  "around": true,
  "bars": true,
  "skippable": true,
  "keys": [],
  "cues": []
}
```

### Camera keys

| Field | |
| --- | --- |
| `t` | Seconds from the start. No two keys at the same time. |
| `eye` | Where the camera is |
| `look` | The point it looks at. Never the same as `eye`. |
| `fov` | 5 to 140 degrees; 50 when left out. 30 to 40 flatters a face, 65 to 80 feels wide and uneasy. |
| `roll` | Degrees, -180 to 180 |
| `cut` | `true`: the view jumps here. Else it glides here from the key before. |

The camera glides smoothly **through** the keys. Three things to know:

- To hold a view still, use two keys with the same `eye` and `look`. A tiny push of 0.1 to 0.2 m looks better than a dead hold.
- After a `cut`, give at least one more key, or the shot is frozen until the next.
- A sharp change of direction at one key swings wide. Add a key before it or use a cut.

### Cues

Each has `t` and `kind`.

| `kind` | Fields | Use here |
| --- | --- | --- |
| `fade` | `color`, `for`, `in` | A flash: a fade to white with `for` 0.15, then one with `in: true`, `for` 0.6 |
| `shake` | `strength` 0.1 to 3, `for` | A low rumble is 0.2 to 0.4 |
| `sound` | `file`, `volume` | A file from `sound_add` |
| `link` | `at`, `face`, `play`, `for` | Turn him, or play one of his animations |
| `spawn` | `actor`, `at` | Avoid it: what it spawns stays behind |
| `title`, `text`, `flag` | | **Do not use them.** Words in these scenes belong to the game's own window |

Limits: 0.5 to 600 seconds, 5000 camera keys. A cue must be within the length.

---

## 5a. Films from Blender: when keys and cues are not enough

Camera keys and cues cannot lift Link off the ground, bend his body, or show things that are not in the game's area. A **film** can. It is animated in Blender, and the game plays it frame by frame.

| In a film | How |
| --- | --- |
| The camera | The scene's camera, with its lens and tilt. Cameras bound to timeline markers are cuts |
| Link | The armature of `Young_Link.glb`. Its bones and its object may do anything: float, spin, reach, curl up. The game shows its own Link in that pose |
| Any other object | Each mesh, text, curve or instance moves, turns, grows or shrinks evenly, and fades |
| The world out of sight | `scene["oot_void"] = "#101830"`: everything is in front of one colour, and a wall or a hill near Link is no matter |
| Sound | `scene["oot_sound"] = "C:/.../sound.ogg"` |
| Shakes and flashes | Timeline markers: `shake 0.5 1.2`, `fade out 0.15 #d8c8ff`, `fade in 0.6` |

The way:

1. `cutscene_addon` writes the add-on, one Python file, and answers with where it is and a guide. **Read the guide.** In Blender, run that file, or install it from disk.
2. Set the scene out. Metres; **the world's origin is the ground under Link's feet, and he faces -Y**. Put everything of the film in a collection named `Film`, or all that renders is taken along. The frame range and rate are the film's; 30 a second is plenty.
3. `oot_film.bake("C:/.../name.ootfilm")`, or the *OOT Studio* page beside the 3D view. Read the notes it answers with.
4. `cutscene_import` with that file. It makes a cutscene that plays wherever Link stands. Give `cutscene` with an id to put a newer film in the place of an older one; the song that names it stays as it is.
5. Link the song (section 8).

What to keep in mind:

- All things together have at most **200,000 triangles, and every instance counts**. 60 rupees of 1,500 triangles are 90,000. Decimate what is small in the picture.
- Materials need picture textures. A procedural one (a swirl, a glow) has to be baked to a picture, up to 2048 pixels a side. Something that glows needs **emission**: the game's lights do not reach these things, they get one light from above.
- A swirling tunnel is a mesh seen from inside with an emission picture on it, turned about its own axis. Two of them, one in the other, turned at different speeds, with a little transparency, give depth.
- At most 64 of Link's bones are posed at once: body, then face, then fingers, then hair and cloth. His sword and shield are the game's and follow him: do not put them in the film again.
- All pictures have to fit in 64 MB of memory together, unpacked; the add-on makes them smaller until they do and says so. Take only what is seen, and share materials.
- Shape keys do not play. A mesh on an armature is cut in stiff parts.
- If any of it is one of the game's own models or textures, set `scene["oot_of_game"] = True`.
- **Rule: the game's own models stay on this PC**: not in the repository, not in an answer.
- The studio's viewport does not show a film. Judge it in Blender; the user judges it in the game.

With a void, section 4's rule to stay within 6 m of Link does not hold. Without one, it does.

---

## 6. Shot lists

These are a starting point. Keep the lengths: the player sees these scenes often, and a long one becomes a wall. All offsets are from the spawn, at yaw 0.

### 6.1 Song of Time: 7 seconds

The feeling: everything he did is being pulled away from him.

| Time | Picture | Cues |
| --- | --- | --- |
| 0.0 to 1.8 | Close on his face, from the front and a little low. A slow push in from 1.6 m to 1.3 m, `fov` 38 | A deep sound begins. Shake 0.15 for 1.8 |
| 1.8 to 3.4 | **Cut.** Low behind him at knee height, looking up past him into the sky, `fov` 70. The camera sinks and tips up | The sound grows |
| 3.4 to 5.6 | **Cut.** High over him, looking down. It climbs from 3 m to 6 m while it rolls **the wrong way round** (`roll` 0 to -140) and `fov` opens from 55 to 85 | Shake from 0.3 up. White flash at 5.4 |
| 5.6 to 7.0 | The same view, still climbing and turning | The dark cover comes from 6.35 |

Turn against the clock in every shot of this one. In the third cutscene everything turns with it. It is what ties the two together.

### 6.2 Inverted Song of Time: 5 seconds

The feeling: the air becomes thick. It is the quietest of the three.

| Time | Picture | Cues |
| --- | --- | --- |
| 0.0 to 2.6 | At his side, 2.2 m away, at chest height. A quarter orbit towards his front that starts quickly and has almost stopped at the end | One long low note |
| 2.6 to 4.2 | **Cut.** Close on his hands and the ocarina, `fov` 32, barely moving | One soft shake, 0.15 for 0.5, as on a heartbeat |
| 4.2 to 5.0 | **Cut** to behind and above him, 3.2 m back and 1.9 m up, looking at his head, `fov` 50. This is close to the game's own view | The sound dies away |

To make the orbit slow down, place its keys at even distances in space and at growing distances in time, for example at 0, 0.4, 1.1 and 2.6 seconds.

It also plays when time goes back to normal, so show nothing that only means "slower". Heavy and still fits both.

### 6.3 Song of Double Time: 4 seconds

The feeling: hours rush past while he stands still. It is the shortest, since the player has just been through the timeline.

| Time | Picture | Cues |
| --- | --- | --- |
| 0.0 to 1.0 | Close on his face, three quarters from the front, `fov` 40 | A rising sound |
| 1.0 to 3.0 | **Cut.** A full turn round him, **with the clock**, from 2.5 m, at chest height. It starts slowly and gets faster, `fov` 50 to 70 | Shake 0.2 for 2.0. Short light flashes at 1.8, 2.3 and 2.7, each weaker than the one before |
| 3.0 to 4.0 | The same movement, pulling up and out to 5 m over him, looking down | The dark cover comes from 3.35 |

A full turn needs at least 8 keys on the circle. With 4 the path cuts the corners and he grows and shrinks in the picture.

**Rule: gentle flashes.** At most three in any one second, colour `#d8c8ff` and not pure white, and never a flash of red. Some players are sensitive to flashing light.

---

## 7. Sounds

- `sound_add` brings a `.wav` or `.ogg` file of at most 32 MB into the project and answers with the name to use as `file`.
- **Rule: use only sounds the user gives you, or that you make yourself from nothing** (synthesised tones, noise, rumbles). Take nothing from the web and nothing from any game.
- Level: peaks at about -6 dB. End every sound with a fade of its own. A sound longer than the cutscene plays on into what follows, so keep it inside the length for 6.2, and no more than 1 second over for the other two, or it runs into the boom of the dawn card.
- No melody. The song has just been played, and the area's music comes back after the scene.

---

## 8. Giving a song its cutscene

Once a cutscene exists, the song has to name it. `effect` is given whole: keep `kind` and `time` as they are and add `cutscene`.

```json
{ "song": "song-of-time",          "effect": { "kind": "time", "time": "back", "cutscene": "<id>" } }
{ "song": "inverted-song-of-time", "effect": { "kind": "time", "time": "slow", "cutscene": "<id>" } }
{ "song": "song-of-double-time",   "effect": { "kind": "time", "time": "fast", "cutscene": "<id>" } }
```

These are three calls of `song_update`. Take the ids from `song_list` and the answers of `cutscene_create`. If a song's effect has other fields, keep them too.

---

## 9. How to work

1. Do sections 2 and 4 first. Write down the spawn and work out all points from it.
2. Make **Inverted Song of Time first**. It is the simplest, and shows whether your directions are right.
3. Work out the keys with a small script rather than by hand, above all the circles. Round to 3 decimals.
4. Check the framing before you call it done. The Cutscenes tab has a live preview you can scrub through. `viewport_screenshot` takes a picture from a point, without the game: use it with the `eye` and `look` of each important key.
   Link himself is **not** in those pictures. Judge the height and distance against the numbers in section 4.
5. Look at each cut. If the view barely changes across it, it looks like a mistake: change the angle by at least 30 degrees, or the size of the picture clearly.
6. Link the song, then read it back with `song_list` and `cutscene_list`.
7. Go on to the next one. Tell the user after each that it is ready to try.

### Trying it in the game

- **Rule: the user does the playtests.** Do not start, stop or control the game unless he asks.
- If he has a playtest running and asks for it, `cutscene_play` shows a cutscene there without a new build. It plays at the points as written, so Link should be at the spawn of Termina Field. A sound that is new since the game started is missing until it starts again.
- To see it through the song, with the turning of `around`, a new build is needed.

---

## 10. Rules

1. **Never say that something works in the game unless the user has seen it there.** Say what you checked, and how: "framing checked in the editor; not seen in the game yet".
2. **The game's files are not touched, and never copied** into the project, the repository or an answer. The repository is public.
3. **No redesign.** The studio's look, its tabs, the songs, the text window, the timeline and the dawn card stay as they are. If one of them is in your way, tell the user.
4. Change only the three cutscenes, their sounds and the `effect` of the three songs. Leave scenes, terrain, lighting and the other songs alone.
5. Write no notes of a song into an answer, a file or the repository.
6. If a tool refuses something, read its message: it says what is wrong. Do not write to the project's files around it.
7. Do not delete a cutscene you did not make.

---

## 11. Done means

- [ ] Three cutscenes exist, each with `around: true`, bars on, and skippable
- [ ] Lengths are about 7, 5 and 4 seconds
- [ ] No `text`, `title`, `flag`, `actor`, `vanish`, `appear` or `spawn` cue
- [ ] No fade to black of your own at the end of 6.1 and 6.3
- [ ] The camera is never more than about 6 m from Link, and never below 0.3 m over his feet
- [ ] No more than three flashes in any second, none pure white or red
- [ ] Each song's `effect` still has its `time`, and names its cutscene
- [ ] You have read all three back with `cutscene_list` and looked at the key views in the editor

Then report to the user in a few lines: what each one shows, which sounds are in it and where they came from, and that it is waiting for his test in the game. Ask him to look at three things:

1. Does it turn correctly when Link faces another way, or plays in another area?
2. Is the step from the last frame to what follows smooth?
3. Is it still good the third time in a row?

---

## Appendix: a circle round Link

For the keys of an orbit, with the spawn at yaw 0. A positive `turn` goes with the clock as seen from above.

```python
import math, json

SPAWN = (2.6, 143.8824, 112.0)   # read it from scene_get

def orbit(t0, t1, radius, height, start, turn, n=10, look=0.8, fov=(50, 50), ease=1.0):
    """start: 0 in front of Link, 180 behind him. ease > 1 starts slowly, < 1 ends slowly."""
    keys = []
    for i in range(n + 1):
        k = i / n
        a = math.radians(start - turn * k ** ease)
        keys.append({
            "t": round(t0 + (t1 - t0) * k, 3),
            "eye": [round(SPAWN[0] + radius * math.sin(a), 3),
                    round(SPAWN[1] + height, 3),
                    round(SPAWN[2] + radius * math.cos(a), 3)],
            "look": [SPAWN[0], round(SPAWN[1] + look, 3), SPAWN[2]],
            "fov": round(fov[0] + (fov[1] - fov[0]) * k, 1),
        })
    keys[0]["cut"] = t0 > 0
    return keys

print(json.dumps(orbit(1.0, 3.0, 2.5, 0.9, 20, 360, n=12, fov=(50, 70), ease=1.6), indent=1))
```
