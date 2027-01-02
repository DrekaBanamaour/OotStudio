"""
OOT Studio film: bakes a Blender animation into an .ootfilm, which OOT Studio turns into a cutscene the game plays.

How a scene is set out:
- Units are metres. The world's origin is the ground where Link stands as the cutscene starts; he faces -Y (Blender's front).
- The scene's camera is the film's. Cameras bound to timeline markers give cuts.
- The frame range and the frame rate of the scene are the film's: 2 frames to 5 minutes.
- Link: animate the armature of the exported Young_Link.glb (it has the bones Skl_Root and Spine_1), by its bones, its
  object, or both: he may fly, turn over and leave the ground. Only his bones go to the game; his model and what it wears
  are the game's own. At most 64 bones are posed: the body first, then the face, the fingers, and hair and cloth last.
- Everything else the camera sees in a render is a thing of its own: meshes, text, curves, and instances from geometry
  nodes or collections. Each may move, turn, grow or shrink (evenly) and fade. Hidden in renders means out of the film.
- To keep other things in the file out of it, put what belongs to the film in a collection named "Film" (the camera and
  Link are found anyway).
- Fading and tinting: animate the object's colour (Object properties > Viewport Display > Color; its alpha is how much it is
  seen), or the Alpha of a material whose Alpha has no texture.
- Materials: Principled BSDF or Emission with picture textures (base colour, normal, metallic and roughness, emission).
  Procedural textures have to be baked to a picture first. Something that glows by itself needs emission: the game draws
  these things with one light from above, not with its own lights.
- Meshes that bend: one with an armature is cut in stiff parts, one to a bone. Shape keys and other bending keep the
  shape they have when first seen.
- Void: a colour the whole world is hidden behind, as scene["oot_void"] = "#101830". Without it the film plays in the world.
- Sound: scene["oot_sound"] = path of one .ogg or .wav (at most 16 MB) that starts with the film.
- Timeline markers named "shake 0.5 1.2" (strength 0 to 1, seconds), "fade out 0.5 #ffffff" and "fade in 0.5".
- If any of it is one of the game's own models or textures, set scene["oot_of_game"] = True: the film then plays in your own
  builds, and not in a mod made for others.
Limits of the engine: 200,000 triangles for all things together (each instance counts), 256 different models, 2000 things,
pictures of 2048 pixels a side. All pictures together are made smaller where they do not fit in the 64 MB the engine holds: let
things share models and materials, and keep only what the camera sees, and they stay sharp.

From a script: import this file and call oot_film.bake("C:/path/name.ootfilm"); it answers with what is in the film and notes on
what could not be kept.
"""

bl_info = {"name": "OOT Studio film", "author": "OOT Studio", "version": (1, 0, 0), "blender": (4, 2, 0),
           "location": "3D View > Sidebar > OOT Studio", "category": "Import-Export",
           "description": "Writes an animation as a film that OOT Studio plays in the game"}

import json, math, os, struct, zipfile, zlib
import bpy
import numpy as np
from mathutils import Matrix, Quaternion, Vector

UP = Matrix(((1, 0, 0, 0), (0, 0, 1, 0), (0, -1, 0, 0), (0, 0, 0, 1)))  # Blender's z up to the game's y up
DOWN = UP.inverted()
SHAPES = {"MESH", "CURVE", "SURFACE", "FONT", "META"}
MOST_SIDE = 2048
MOST_PICTURES = 40 << 20  # bytes of them unpacked, in all models together: the engine holds 64 MB, and the project has others


# ---- pictures ----
def _png(px):
    h, w = px.shape[:2]
    raw = np.concatenate([np.zeros((h, 1), np.uint8), px.reshape(h, w * 4)], axis=1).tobytes()
    chunk = lambda k, d: struct.pack(">I", len(d)) + k + d + struct.pack(">I", zlib.crc32(k + d))
    return b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0)) + chunk(b"IDAT", zlib.compress(raw, 6)) + chunk(b"IEND", b"")


def _picture(img, notes):
    w, h = img.size
    if not w or not h:
        notes.add(f"the picture {img.name} could not be read: left out")
        return None
    a = np.empty(w * h * 4, np.float32)
    img.pixels.foreach_get(a)
    a = a.reshape(h, w, 4)[::-1]
    if img.is_float and img.colorspace_settings.name != "Non-Color":  # (kept linear in Blender, and sRGB in a PNG)
        c = np.clip(a[..., :3], 0, 1)
        a = np.concatenate([np.where(c <= 0.0031308, c * 12.92, 1.055 * c ** (1 / 2.4) - 0.055), a[..., 3:]], axis=2)
    while max(a.shape[:2]) > MOST_SIDE:
        a = a[: a.shape[0] // 2 * 2 or 1, : a.shape[1] // 2 * 2 or 1]
        if a.shape[0] > 1:
            a = (a[0::2] + a[1::2]) / 2
        if a.shape[1] > 1:
            a = (a[:, 0::2] + a[:, 1::2]) / 2
    return np.round(np.clip(a, 0, 1) * 255).astype(np.uint8)


def _half(px):
    h, w = px.shape[:2]
    a = px[: max(1, h // 2 * 2), : max(1, w // 2 * 2)].astype(np.uint16)
    a = (a[0::2] + a[1::2]) // 2 if h > 1 else a
    return ((a[:, 0::2] + a[:, 1::2]) // 2 if w > 1 else a).astype(np.uint8)


class _Pictures:
    """The pictures, and how often each is in a model: every model has its own copies in the game's memory."""

    def __init__(self, notes):
        self.px, self.png, self.uses, self.notes = {}, {}, {}, notes

    def get(self, img):
        k = img.name_full
        if k not in self.px:
            self.px[k] = _picture(img, self.notes)
        return self.px[k]

    def file(self, img):
        k = img.name_full
        if k not in self.png:
            self.png[k] = _png(self.px[k])
        return self.png[k]

    def fit(self):
        """Makes the greatest smaller until all fit."""
        size = lambda k: self.px[k].size * self.uses[k]
        less = set()
        while self.uses and sum(size(k) for k in self.uses) > MOST_PICTURES:
            k = max(self.uses, key=size)
            if max(self.px[k].shape[:2]) <= 32:
                break
            self.px[k] = _half(self.px[k])
            less.add(k)
        if less:
            self.notes.add(f"{len(less)} pictures were made smaller, so that all fit in the game's memory: " + ", ".join(f"{k} ({self.px[k].shape[1]})" for k in sorted(less)[:8]) + (" ..." if len(less) > 8 else ""))


# ---- materials ----
def _upstream(socket):
    """The first picture that feeds a socket."""
    todo, seen = [l.from_node for l in socket.links], set()
    while todo:
        n = todo.pop(0)
        if n in seen:
            continue
        seen.add(n)
        if n.type == "TEX_IMAGE" and n.image:
            return n.image
        for i in n.inputs:
            todo += [l.from_node for l in i.links]
    return None


def _shader(mat):
    """The material's shader node: the one its output gets, through mixes."""
    if not mat or not mat.node_tree:
        return None
    outs = [n for n in mat.node_tree.nodes if n.type == "OUTPUT_MATERIAL"]
    todo = [l.from_node for o in sorted(outs, key=lambda o: not o.is_active_output) for l in o.inputs["Surface"].links]
    seen, glow = set(), None
    while todo:
        n = todo.pop(0)
        if n in seen:
            continue
        seen.add(n)
        if n.type == "BSDF_PRINCIPLED":
            return n
        if n.type == "EMISSION":
            glow = glow or n
        for i in n.inputs:
            if i.type == "SHADER":
                todo += [l.from_node for l in i.links]
    return glow


def _alpha(mat):
    """A material's own opacity where no picture gives it."""
    n = _shader(mat)
    if n and n.type == "BSDF_PRINCIPLED" and not n.inputs["Alpha"].is_linked:
        return float(n.inputs["Alpha"].default_value)
    return 1.0


class _Glb:
    def __init__(self, pictures, notes, count=False):
        self.count = count
        self.bin, self.views, self.acc, self.mats, self.imgs, self.texs, self.prims = bytearray(), [], [], [], [], {}, []
        self.pictures, self.notes = pictures, notes

    def view(self, b):
        while len(self.bin) % 4:
            self.bin.append(0)
        self.views.append({"buffer": 0, "byteOffset": len(self.bin), "byteLength": len(b)})
        self.bin += b
        return len(self.views) - 1

    def put(self, a, kind, **k):
        a = np.ascontiguousarray(a)
        self.acc.append({"bufferView": self.view(a.tobytes()), "componentType": 5125 if a.dtype == np.uint32 else 5126, "count": len(a), "type": kind, **k})
        return len(self.acc) - 1

    def tex(self, img):
        if img is None:
            return None
        if img.name_full not in self.texs:
            if self.pictures.get(img) is None:
                return None
            if self.count:
                self.pictures.uses[img.name_full] = self.pictures.uses.get(img.name_full, 0) + 1
                self.imgs.append({})
            else:
                self.imgs.append({"bufferView": self.view(self.pictures.file(img)), "mimeType": "image/png"})
            self.texs[img.name_full] = len(self.imgs) - 1
        return {"index": self.texs[img.name_full]}

    def material(self, mat, fades):
        name = mat.name if mat else "plain"
        pbr = {"baseColorFactor": [0.8, 0.8, 0.8, 1], "metallicFactor": 0, "roughnessFactor": 0.8}
        m = {"name": name, "pbrMetallicRoughness": pbr, "doubleSided": not (mat and mat.use_backface_culling)}
        n = _shader(mat)
        if n is None:
            if mat:
                pbr["baseColorFactor"] = [*mat.diffuse_color[:3], 1]
                if mat.node_tree:
                    self.notes.add(f"the material {name} has no Principled or Emission shader: its viewport colour is used")
        elif n.type == "EMISSION":
            col, s = n.inputs["Color"], float(n.inputs["Strength"].default_value)
            img = _upstream(col)
            pbr["baseColorFactor"] = [0, 0, 0, 1]
            m["emissiveFactor"] = [min(1, s * c) for c in ((1, 1, 1) if img else col.default_value[:3])]
            if img:
                m["emissiveTexture"] = self.tex(img)
            elif col.is_linked:
                self.notes.add(f"the material {name} is procedural: bake it to a picture. Its plain colour is used")
        else:
            i = n.inputs
            img = _upstream(i["Base Color"])
            if img:
                pbr["baseColorTexture"], pbr["baseColorFactor"] = self.tex(img), [1, 1, 1, 1]
            else:
                pbr["baseColorFactor"] = [*i["Base Color"].default_value[:3], 1]
                if i["Base Color"].is_linked:
                    self.notes.add(f"the material {name} is procedural: bake it to a picture. Its plain colour is used")
            a = _upstream(i["Alpha"]) if i["Alpha"].is_linked else None
            if a is not None:
                if a == img:
                    m["alphaMode"] = "BLEND" if getattr(mat, "surface_render_method", "") == "BLENDED" else "MASK"
                else:
                    self.notes.add(f"the material {name}: its alpha has to be in the same picture as its base colour")
            mr = _upstream(i["Roughness"]) or _upstream(i["Metallic"])
            if mr and mr != img:
                pbr["metallicRoughnessTexture"] = self.tex(mr)
                pbr["roughnessFactor"], pbr["metallicFactor"] = 1, 1 if i["Metallic"].is_linked else float(i["Metallic"].default_value)
            else:
                pbr["roughnessFactor"], pbr["metallicFactor"] = float(i["Roughness"].default_value), float(i["Metallic"].default_value)
            nm = _upstream(i["Normal"]) if i["Normal"].is_linked else None
            if nm:
                m["normalTexture"] = self.tex(nm)
            s = float(i["Emission Strength"].default_value)
            e = _upstream(i["Emission Color"])
            if s > 0:
                m["emissiveFactor"] = [min(1, s * c) for c in ((1, 1, 1) if e else i["Emission Color"].default_value[:3])]
                if e:
                    m["emissiveTexture"] = self.tex(e)
        if fades:
            m["alphaMode"] = "BLEND"
        for k in [k for k, v in m.items() if v is None]:
            del m[k]
        if pbr.get("baseColorTexture", 1) is None:
            del pbr["baseColorTexture"]
        if pbr.get("metallicRoughnessTexture", 1) is None:
            del pbr["metallicRoughnessTexture"]
        self.mats.append(m)
        return len(self.mats) - 1

    def bytes(self):
        n = len(self.imgs)
        d = {"asset": {"version": "2.0", "generator": "OOT Studio film"}, "scene": 0, "scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}], "meshes": [{"primitives": self.prims}],
             "materials": self.mats, "accessors": self.acc, "bufferViews": self.views}
        if n:
            d["images"], d["textures"], d["samplers"] = self.imgs, [{"source": i, "sampler": 0} for i in range(n)], [{"wrapS": 10497, "wrapT": 10497}]
        while len(self.bin) % 4:
            self.bin.append(0)
        d["buffers"] = [{"byteLength": len(self.bin)}]
        j = json.dumps(d, separators=(",", ":")).encode()
        j += b" " * (-len(j) % 4)
        return b"glTF" + struct.pack("<III", 2, 28 + len(j) + len(self.bin), len(j)) + b"JSON" + j + struct.pack("<I", len(self.bin)) + b"BIN\0" + bytes(self.bin)


# ---- shapes ----
class _Shape:
    """A mesh's corners, as they are at one frame: in the object's own space, y up; `only` keeps one bone's faces."""

    def __init__(self, me, bake, only=None):
        me.calc_loop_triangles()
        nt, nl = len(me.loop_triangles), len(me.loops)
        get = lambda col, key, n, t=np.float32: (lambda a: (col.foreach_get(key, a), a)[1])(np.empty(n, t))
        loops = get(me.loop_triangles, "loops", nt * 3, np.int32)
        verts = get(me.loops, "vertex_index", nl, np.int32)
        co = get(me.vertices, "co", len(me.vertices) * 3).reshape(-1, 3)
        no = get(me.corner_normals, "vector", nl * 3).reshape(-1, 3) if nl else np.zeros((0, 3), np.float32)
        self.mat = get(me.loop_triangles, "material_index", nt, np.int32)
        if only is not None:
            keep = only[verts[loops].reshape(-1, 3)[:, 0]] if nt else np.zeros(0, bool)
            loops, self.mat = loops.reshape(-1, 3)[keep].ravel(), self.mat[keep]
        m = np.array((UP @ bake).to_3x3(), np.float32)
        t = np.array((UP @ bake).translation, np.float32)
        self.p = co[verts[loops]] @ m.T + t
        try:
            nm = np.linalg.inv(m).T
        except np.linalg.LinAlgError:
            nm = np.array(UP.to_3x3(), np.float32)
        n = no[loops] @ nm.T
        self.n = (n / np.maximum(np.linalg.norm(n, axis=1, keepdims=True), 1e-9)).astype(np.float32)
        if np.linalg.det(m) < 0:  # (mirrored: its faces are turned back)
            k = np.arange(len(loops)).reshape(-1, 3)[:, ::-1].ravel()
            self.p, self.n, loops = self.p[k], self.n[k], loops[k]
        uv = me.uv_layers.active
        self.uv = None
        if uv:
            u = get(uv.data, "uv", nl * 2).reshape(-1, 2)[loops]
            self.uv = np.stack([u[:, 0], 1 - u[:, 1]], 1).astype(np.float32)
        self.color = None
        c = me.color_attributes.active_color if len(me.color_attributes) else None
        if c:
            v = get(c.data, "color", len(c.data) * 4).reshape(-1, 4)
            self.color = np.clip(v[loops if c.domain == "CORNER" else verts[loops]], 0, 1).astype(np.float32)

    def count(self, mats, fades, pictures, notes):
        g = _Glb(pictures, notes, True)
        for s in sorted(set(self.mat.tolist())):
            g.material(mats[s] if s < len(mats) else None, fades)

    def glb(self, mats, fades, pictures, notes):
        g = _Glb(pictures, notes)
        for s in sorted(set(self.mat.tolist())):
            k = np.repeat(self.mat == s, 3)
            mat = mats[s] if s < len(mats) else None
            cols = [self.p[k], self.n[k]] + ([self.uv[k]] if self.uv is not None else [])
            uses = self.color is not None and mat and mat.node_tree and any(n.type in ("VERTEX_COLOR", "ATTRIBUTE") for n in mat.node_tree.nodes)
            if uses:
                cols.append(self.color[k])
            a = np.concatenate(cols, 1).astype(np.float32) + 0.0
            u, inv = np.unique(np.round(a, 6), axis=0, return_inverse=True)
            p = u[:, :3]
            at = {"POSITION": g.put(p.astype(np.float32), "VEC3", min=[float(x) for x in p.min(0)], max=[float(x) for x in p.max(0)]), "NORMAL": g.put(u[:, 3:6].astype(np.float32), "VEC3")}
            if self.uv is not None:
                at["TEXCOORD_0"] = g.put(u[:, 6:8].astype(np.float32), "VEC2")
            if uses:
                at["COLOR_0"] = g.put(u[:, -4:].astype(np.float32), "VEC4")
            g.prims.append({"attributes": at, "indices": g.put(inv.ravel().astype(np.uint32), "SCALAR"), "material": g.material(mat, fades)})
        return g.bytes() if g.prims else None


def _rig(o):
    """The armature that bends an object."""
    for m in o.modifiers:
        if m.type == "ARMATURE" and m.object and m.show_render:
            return m.object
    return o.parent if o.parent and o.parent.type == "ARMATURE" and o.parent_type == "ARMATURE" else None


def is_link(o):
    return o.type == "ARMATURE" and "Skl_Root" in o.data.bones and "Spine_1" in o.data.bones


class _Thing:
    def __init__(self, name):
        self.name, self.rows, self.src = name, {}, None


def _quat(q):
    return (q.x, q.y, q.z, q.w)


def _turned(m):
    """A turn of Blender's in the game's axes."""
    return (UP @ m.to_4x4() @ DOWN).to_quaternion()


def _view(scene, cam, dg):
    m = cam.matrix_world
    e = m.translation.copy()
    r = m.to_quaternion()
    f, u = r @ Vector((0, 0, -1)), r @ Vector((0, 1, 0))
    p = cam.calc_matrix_camera(dg, x=1920, y=1080)
    fov = math.degrees(2 * math.atan(1 / p[1][1])) if cam.data.type == "PERSP" else 40
    z = Vector((0, 0, 1))
    u0 = z - f * z.dot(f)
    roll = 0.0
    if u0.length > 1e-3:
        u0.normalize()
        roll = math.degrees(math.atan2(u.dot(f.cross(u0)), u.dot(u0)))
    g = lambda v: (v.x, v.z, -v.y)
    return (*g(e), *g(e + f * 10), max(5, min(140, fov)), roll)


def bake(path, scene=None, progress=None):
    """Writes the scene's animation to `path` (.ootfilm)."""
    scene = scene or bpy.context.scene
    vl = bpy.context.view_layer if bpy.context.scene == scene else scene.view_layers[0]
    notes, cues = set(), []
    first, last, fps = scene.frame_start, scene.frame_end, scene.render.fps / scene.render.fps_base
    frames = list(range(first, last + 1))
    if len(frames) < 2:
        raise ValueError("a film has at least 2 frames")
    if len(frames) > 18000 or fps > 120:
        raise ValueError("a film has at most 18000 frames, 120 a second")
    group = bpy.data.collections.get("Film")
    inside = {o.name_full for o in group.all_objects} if group else None
    links = [o for o in scene.objects if is_link(o) and not o.hide_render]
    chosen = [o for o in links if inside and o.name_full in inside]
    link = (chosen or links or [None])[0]
    if len(links) > 1:
        notes.add(f"there is more than one Link: {link.name} is the film's")
    bones = [b.name for b in link.data.bones] if link else []
    cams, body, things = [], [], {}
    was = scene.frame_current, scene.frame_subframe

    rigs = {}  # mesh object -> [(bone, which vertices)]

    def split(o, rig):
        names = {g.index: g.name for g in o.vertex_groups}
        best = np.full(len(o.data.vertices), -1)
        order = [b.name for b in rig.data.bones]
        at = {n: i for i, n in enumerate(order)}
        for v in o.data.vertices:
            w = [(g.weight, at[names[g.group]]) for g in v.groups if names.get(g.group) in at]
            if w:
                best[v.index] = max(w)[1]
        # (a face goes with its first corner's bone)
        return [(order[i] if i >= 0 else None, best == i) for i in sorted(set(best.tolist()))]

    def note_row(key, name, i, m, color, src):
        t = things.get(key)
        if t is None:
            if len(things) >= 2000:
                raise ValueError("over 2000 things: use fewer instances")
            t = things[key] = _Thing(name)
            t.src = src
        t.rows[i] = (m, color)

    try:
        for i, fr in enumerate(frames):
            scene.frame_set(fr)
            dg = vl.depsgraph
            if progress:
                progress(i / len(frames))
            if scene.camera:
                cams.append(_view(scene, scene.camera.evaluated_get(dg), dg))
            if link:
                l = link.evaluated_get(dg)
                w = l.matrix_world
                size = sum(w.to_scale()) / 3 or 1
                f = w.to_quaternion() @ Vector((0, -1, 0))
                flat = Vector((f.x, f.y))
                yaw = math.atan2(f.x, -f.y) if flat.length > 1e-4 else 0.0  # about z, from Blender's front
                base = Matrix.Translation(w.translation) @ Matrix.Rotation(yaw, 4, "Z")
                back = base.inverted()
                row = [*(UP @ w.translation), math.degrees(yaw)]
                for n in bones:
                    b = l.pose.bones[n]
                    m, r = back @ w @ b.matrix, b.bone.matrix_local
                    d = m.to_quaternion() @ r.to_quaternion().inverted()
                    t = m.translation / size - d @ r.translation
                    row += [*_quat(_turned(d.to_matrix())), *(UP @ t)]
                body.append(row)
            for x in dg.object_instances:
                o = x.object
                src = o.original
                if o.type not in SHAPES or src.type not in SHAPES:
                    continue
                root = (x.parent.original if x.is_instance and x.parent else src)
                if src.hide_render and not x.is_instance or root.hide_render or not x.show_self:
                    continue
                if inside is not None and root.name_full not in inside:
                    continue
                if x.is_instance and x.parent and link and x.parent.original == link:
                    continue  # (the shapes his bones are drawn with)
                rig = None if x.is_instance else _rig(src)
                if rig and is_link(rig):
                    continue
                color = list(src.color)
                own = {round(_alpha(s.material.evaluated_get(dg)), 4) for s in o.material_slots if s.material}
                if len(own) == 1:
                    color[3] *= own.pop()
                elif own:
                    notes.add(f"{src.name}: its materials' alphas differ: only one that is the same for all fades it")
                if rig:
                    if src.name_full not in rigs:
                        rigs[src.name_full] = split(src, rig) if src.type == "MESH" else [(None, None)]
                    r = rig.evaluated_get(dg)
                    for bone, _ in rigs[src.name_full]:
                        m = r.matrix_world @ r.pose.bones[bone].matrix @ r.data.bones[bone].matrix_local.inverted() if bone else r.matrix_world
                        note_row((src.name_full, bone), f"{src.name}.{bone}" if bone else src.name, i, m.copy(), color, ("rig", src, rig, bone))
                else:
                    key = (root.name_full, src.name_full, tuple(x.persistent_id)) if x.is_instance else (src.name_full,)
                    data = o.data.name_full if x.is_instance else src.name_full
                    note_row(key, src.name, i, x.matrix_world.copy(), color, ("own", src, data, fr, key if x.is_instance else None))

        # ---- the models: each once for the things that share it ----
        parts, files, tracks, pictures = [], {}, [], _Pictures(notes)
        # (bones of a mesh that go the same way all along are one stiff part)
        for name, l in rigs.items():
            groups = []
            for bone, which in l:
                rows = things[name, bone].rows
                for g in groups:
                    o = things[name, g[0][0]].rows
                    if o.keys() == rows.keys() and all(max(abs(a - b) for x, y in zip(o[i][0], rows[i][0]) for a, b in zip(x, y)) < 1e-4 for i in rows):
                        g[0][1] = g[0][1] | which if which is not None else None
                        del things[name, bone]
                        break
                else:
                    groups.append([[bone, which]])
            rigs[name] = [tuple(g[0]) for g in groups]
            if len(groups) == 1:
                things[name, groups[0][0][0]].name = name
        todo, built = {}, []
        for key, t in things.items():
            best, size = None, 0.0
            for m, _ in t.rows.values():
                s = m.to_scale()
                b = max(abs(s.x), abs(s.y), abs(s.z))
                if b > size:
                    best, size = m, b
            if best is None or size < 1e-5:
                continue
            # what is uneven or mirrored of its size is in the model; what the frames give is a move, a turn and one size
            q = best.to_quaternion()
            shape = q.to_matrix().to_4x4().inverted() @ best.to_3x3().to_4x4()
            shape = Matrix([[v / size for v in r] for r in shape.to_3x3()]).to_4x4()
            undo = shape.to_3x3().inverted() if abs(shape.to_3x3().determinant()) > 1e-9 else None
            rows, seen = [], False
            for i in range(len(frames)):
                r = t.rows.get(i)
                if r is None:
                    rows.append(None)
                    continue
                m, c = r
                s = m.to_scale()
                k = max(abs(s.x), abs(s.y), abs(s.z))
                rot = (m.to_3x3() @ undo) if undo and k > 1e-5 else m.to_3x3()
                if k > 1e-5 and max(abs(a / k - b / size) for a, b in zip(s, best.to_scale())) > 0.03:
                    notes.add(f"{t.name} is stretched in the film: the game sizes a thing evenly")
                rows.append((*(UP @ m.translation), *_quat(_turned(rot.normalized())), k, *[max(0.0, min(1.0, v)) for v in c]))
                seen = seen or (c[3] > 0.004 and k > 0.0015)
            if not seen:
                continue
            fades = any(r is not None and 0.004 < r[11] < 0.996 for r in rows)
            look = tuple(round(v, 3) for r in shape.to_3x3() for v in r)
            src = t.src
            part = (src[0], src[1].name_full if src[0] == "rig" else src[2], src[3] if src[0] == "rig" else None, look, fades)
            todo.setdefault(part, []).append((t, rows, shape))
            t.fades = fades
        if len(todo) > 256:
            raise ValueError(f"{len(todo)} different models: at most 256. Let things share their mesh data")
        bends = set()
        for n, (part, l) in enumerate(todo.items()):
            t, _, shape = l[0]
            src = t.src
            if src[0] == "rig":
                _, o, rig, bone = src
                own = dict(rigs[o.name_full]).get(bone) if o.type == "MESH" else None
                me = o.data if o.type == "MESH" else o.evaluated_get(vl.depsgraph).to_mesh()
                # (the mesh as it is at rest, in its armature's space)
                rest = rig.evaluated_get(vl.depsgraph).matrix_world.inverted() @ o.evaluated_get(vl.depsgraph).matrix_world
                g = _Shape(me, shape @ rest, own)
                mats = [s.material for s in o.material_slots]
                if o.type != "MESH":
                    o.evaluated_get(vl.depsgraph).to_mesh_clear()
                elif any(m.type not in ("ARMATURE", "SUBSURF", "TRIANGULATE", "WEIGHTED_NORMAL") and m.show_render for m in o.modifiers):
                    notes.add(f"{o.name}: its other modifiers are left out")
                if len(rigs[o.name_full]) > 1:
                    bends.add(o.name)
            else:
                _, o, data, fr, inst = src
                scene.frame_set(next(frames[i] for i in range(len(frames)) if i in t.rows))
                dg = vl.depsgraph
                ev = None
                if inst is None:
                    ev = o.evaluated_get(dg)
                else:
                    for x in dg.object_instances:
                        if x.is_instance and x.parent and (x.parent.original.name_full, x.object.original.name_full, tuple(x.persistent_id)) == inst:
                            ev = x.object
                            break
                if ev is None:
                    notes.add(f"{t.name} could not be read: left out")
                    continue
                me = ev.to_mesh()
                if me is None:
                    continue
                g = _Shape(me, shape)
                mats = list(me.materials) if len(me.materials) else [s.material for s in ev.material_slots]
                mats = [m.original if m else None for m in mats]
                ev.to_mesh_clear()
                if o.type == "MESH" and o.data.shape_keys and o.data.shape_keys.animation_data:
                    notes.add(f"{o.name}: its shape keys are not played")
            if not len(g.mat):
                continue
            g.count(mats, part[4], pictures, notes)
            built.append((g, mats, part[4], l))
        pictures.fit()
        for g, mats, fades, l in built:
            b = g.glb(mats, fades, pictures, notes)
            name = f"part{len(parts):03d}.glb"
            files[name] = b
            parts.append({"file": name})
            for t, rows, _ in l:
                # (a thing that is not there is where it was, with no size)
                near = next(r for r in rows if r)
                out, q0 = [], None
                for r in rows:
                    near = r or near
                    q = near[3:7]
                    if q0 and sum(a * b for a, b in zip(q, q0)) < 0:
                        q = tuple(-v for v in q)
                    q0 = q
                    out.append((*near[:3], *q, *((near[7], *near[8:]) if r else (0.0, *near[8:11], 0.0))))
                tracks.append(({"name": t.name, "part": len(parts) - 1}, out))
        if bends:
            notes.add("cut in stiff parts, one to a bone: " + ", ".join(sorted(bends)))
    finally:
        scene.frame_set(was[0], subframe=was[1])

    for m in scene.timeline_markers:
        w = m.name.lower().split()
        if not w or w[0] not in ("shake", "fade") or not first <= m.frame <= last:
            continue
        nums = [float(x) for x in w if x.replace(".", "", 1).isdigit()]
        c = {"t": (m.frame - first) / fps, "kind": w[0]}
        if w[0] == "shake":
            c["strength"], c["for"] = (nums + [0.5])[0], nums[1] if len(nums) > 1 else 0.6
        else:
            c["in"], c["for"] = "in" in w, (nums + [1.0])[0]
            c["color"] = next((x for x in w if len(x) == 7 and x[0] == "#"), "#000000")
        cues.append(c)
    data = []
    if cams:
        data.append(np.array(cams, np.float32))
    if body:
        data.append(np.array(body, np.float32))
    data += [np.array(r, np.float32) for _, r in tracks]
    if not data:
        raise ValueError("there is nothing in the film: no camera, no Link, and no thing seen in renders")
    head = {"format": "oot-film/1", "name": os.path.splitext(os.path.basename(path))[0], "fps": fps, "frames": len(frames), "camera": bool(cams), "link": bool(body), "bones": bones,
            "parts": parts, "things": [t for t, _ in tracks], "void": str(scene.get("oot_void") or ""), "sound": "", "ofGame": bool(scene.get("oot_of_game")), "cues": cues, "notes": sorted(notes)}
    snd = str(scene.get("oot_sound") or "")
    if snd:
        snd = bpy.path.abspath(snd)
        ext = os.path.splitext(snd)[1].lower()
        if ext not in (".ogg", ".wav"):
            raise ValueError("the film's sound is an .ogg or a .wav")
        if os.path.getsize(snd) > 16 << 20:
            raise ValueError("the film's sound is over 16 MB: save it as .ogg")
        head["sound"] = "sound" + ext
        with open(snd, "rb") as f:
            files[head["sound"]] = f.read()
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        z.writestr("film.json", json.dumps(head))
        z.writestr("data.bin", np.concatenate(data, 1).astype("<f4").tobytes())
        for n, b in files.items():
            z.writestr(n, b)
    return {"file": path, "seconds": (len(frames) - 1) / fps, "things": len(tracks), "models": len(parts), "link": bool(link), "camera": bool(cams), "notes": sorted(notes)}


# ---- the page beside the 3D view ----
class OOT_OT_film(bpy.types.Operator):
    bl_idname = "oot.film"
    bl_label = "Export film"
    bl_description = "Write this scene's animation as a film for OOT Studio"
    filepath: bpy.props.StringProperty(subtype="FILE_PATH")
    filter_glob: bpy.props.StringProperty(default="*.ootfilm", options={"HIDDEN"})

    def invoke(self, context, event):
        if not self.filepath:
            self.filepath = os.path.splitext(bpy.data.filepath or "film")[0] + ".ootfilm"
        context.window_manager.fileselect_add(self)
        return {"RUNNING_MODAL"}

    def execute(self, context):
        p = self.filepath if self.filepath.lower().endswith(".ootfilm") else self.filepath + ".ootfilm"
        wm = context.window_manager
        wm.progress_begin(0, 1)
        try:
            r = bake(p, context.scene, wm.progress_update)
        except ValueError as e:
            self.report({"ERROR"}, str(e))
            return {"CANCELLED"}
        finally:
            wm.progress_end()
        for n in r["notes"]:
            self.report({"WARNING"}, n)
        self.report({"INFO"}, f"{r['seconds']:.1f} seconds, {r['things']} things: {p}")
        return {"FINISHED"}


class OOT_OT_film_set(bpy.types.Operator):
    bl_idname = "oot.film_set"
    bl_label = "Set"
    bl_description = "Turn this on or off for the film"
    key: bpy.props.StringProperty()

    def execute(self, context):
        s = context.scene
        if self.key in s:
            del s[self.key]
        else:
            s[self.key] = {"oot_void": "#101020", "oot_sound": "//sound.ogg"}.get(self.key, True)
        return {"FINISHED"}


class OOT_PT_film(bpy.types.Panel):
    bl_label = "Film for the game"
    bl_space_type = "VIEW_3D"
    bl_region_type = "UI"
    bl_category = "OOT Studio"

    def draw(self, context):
        s, l = context.scene, self.layout
        for key, name in (("oot_void", "Void"), ("oot_sound", "Sound"), ("oot_of_game", "Uses the game's models")):
            r = l.row()
            r.operator("oot.film_set", text="", icon="CHECKBOX_HLT" if key in s else "CHECKBOX_DEHLT", emboss=False).key = key
            if key in s and key != "oot_of_game":
                r.prop(s, f'["{key}"]', text=name)
            else:
                r.label(text=name)
        l.label(text="Camera: " + (s.camera.name if s.camera else "none"))
        l.label(text=f"Frames {s.frame_start} to {s.frame_end}")
        l.operator("oot.film", icon="RENDER_ANIMATION")


CLASSES = (OOT_OT_film, OOT_OT_film_set, OOT_PT_film)


def register():
    for c in CLASSES:
        old = getattr(bpy.types, c.__name__, None)
        if old:
            bpy.utils.unregister_class(old)
        bpy.utils.register_class(c)


def unregister():
    for c in reversed(CLASSES):
        bpy.utils.unregister_class(c)


if __name__ == "__main__":
    register()
