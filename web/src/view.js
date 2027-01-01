// The viewport: the host map's own placements (instanced, one draw a model part), the scene's objects over them, the
// gizmo, picking and flying.
import * as THREE from "three";
import { GLTFLoader } from "three/addons/loaders/GLTFLoader.js";
import { picture } from "./gate.js";
import { Ground, Ring } from "./terrain.js";
import { TransformControls } from "three/addons/controls/TransformControls.js";
import { mergeGeometries } from "three/addons/utils/BufferGeometryUtils.js";

const D = Math.PI / 180;
export const euler = (r) => new THREE.Euler(r[0] * D, r[1] * D, r[2] * D, "ZYX"); // (the game's: Rz * Ry * Rx)
const deg = (e) => [e.x / D, e.y / D, e.z / D].map((v) => +(Math.round(v * 1e4) / 1e4).toFixed(4) + 0);
const r3 = (v) => [v.x, v.y, v.z].map((n) => +n.toFixed(4) + 0);
const vec = (a) => new THREE.Vector3(a[0], a[1], a[2]);

const SIZED = (k) => k === "collision" || k === "warp" || k === "trigger";
export class View {
  constructor(canvas, cb) {
    this.cb = cb;
    this.canvas = canvas;
    canvas.tabIndex = 0;
    this.gl = new THREE.WebGLRenderer({ canvas, antialias: true, powerPreference: "high-performance" });
    this.gl.setPixelRatio(Math.min(devicePixelRatio, 2));
    this.gl.toneMapping = THREE.ACESFilmicToneMapping;
    this.world = new THREE.Scene();
    this.cam = new THREE.PerspectiveCamera(60, 1, 0.1, 6000);
    this.cam.position.set(14, 12, 18);
    this.target = new THREE.Vector3();
    this.cam.lookAt(this.target);
    this.hemi = new THREE.HemisphereLight(0xcfe3f2, 0x5b5446, 1.5);
    this.sun = new THREE.DirectionalLight(0xfff1d6, 2.4);
    this.world.add(this.hemi, this.sun);
    this.grid = new THREE.GridHelper(200, 100, 0x6a746f, 0x3a4341);
    this.grid.material.transparent = true;
    this.grid.material.opacity = 0.55;
    this.host = new THREE.Group();
    this.mine = new THREE.Group();
    this.marks = new THREE.Group();
    this.world.add(this.grid, this.host, this.mine, this.marks);
    this.show = { host: true, collision: false, grid: true, markers: true, standins: false };
    this.snap = 0;
    this.objects = new Map(); // id -> { key, node }
    this.sel = new Set(); // "o:<id>" or "p:<id>"
    this.pivot = new THREE.Object3D();
    this.world.add(this.pivot);
    this.gizmo = new TransformControls(this.cam, canvas);
    this.world.add(this.gizmo.getHelper());
    this.gizmo.addEventListener("dragging-changed", (e) => (e.value ? this.dragStart() : this.dragEnd()));
    this.gizmo.addEventListener("objectChange", () => this.dragMove());
    this.busy = 0;
    this.models = new Map();
    this.tex = new Map();
    this.manager = new THREE.LoadingManager();
    this.manager.setURLModifier((u) => {
      const m = /\/textures\/([^/?]+)$/.exec(u);
      return m ? `/tex/${m[1]}?max=512` : u;
    });
    this.loader = new GLTFLoader(this.manager);
    this.ring = new Ring();
    this.topScene = new THREE.Scene(); // (drawn last, in its own colours whatever the view shows)
    this.topScene.add(this.ring);
    this.line = new THREE.Line(new THREE.BufferGeometry(), new THREE.LineBasicMaterial({ color: 0xf3d9a0, depthTest: false }));
    this.line.renderOrder = 8; this.line.visible = false; this.line.frustumCulled = false;
    this.topScene.add(this.line);
    this.queue = [];
    this.running = 0;
    this.keys = new Set();
    this.input();
    new ResizeObserver(() => this.resize()).observe(canvas.parentElement);
    this.resize();
    this.setHour(12);
    this.last = performance.now();
    const loop = (t) => { requestAnimationFrame(loop); this.tick(Math.min(0.1, (t - this.last) / 1000)); this.last = t; };
    requestAnimationFrame(loop);
  }

  resize() {
    if (this.filming) return;
    const b = this.canvas.parentElement.getBoundingClientRect();
    if (!b.width || !b.height) return;
    this.gl.setSize(b.width, b.height, false);
    this.cam.aspect = b.width / b.height;
    this.cam.updateProjectionMatrix();
  }

  /** The viewport's own light for an hour: a guide, not the game's lighting. */
  setSky(c) { this.sky = c; this.setHour(this.hour ?? 12); }
  setHour(h) {
    this.hour = h;
    const a = ((h - 6) / 12) * Math.PI, up = Math.sin(a), day = THREE.MathUtils.clamp(up * 2 + 0.25, 0.06, 1);
    this.sun.position.set(Math.cos(a) * 80, Math.max(12, Math.abs(up) * 100), 45);
    this.sun.intensity = 2.6 * day;
    this.sun.color.setHSL(0.1, 0.65 * (1 - Math.min(1, Math.max(0, up))) + 0.15, up < 0 ? 0.6 : 0.85);
    this.hemi.intensity = 0.35 + 1.25 * day;
    this.world.background = new THREE.Color(0x0c1118).lerp(new THREE.Color(this.sky ?? 0x7f98a6), day * (this.sky && this.sky !== 0x7f98a6 ? 0.85 : 0.62));
  }

  // ---- loading ----
  later(f) { this.queue.push(f); this.pump(); }
  pump() {
    while (this.running < 6 && this.queue.length) {
      this.running++;
      this.queue.shift()().catch((e) => console.warn(e)).finally(() => { this.running--; this.pump(); this.cb.loading(this.running + this.queue.length); });
    }
    this.cb.loading(this.running + this.queue.length);
  }

  /** An actor's model as parts: a geometry and a material each. */
  model(url, name) {
    if (!this.models.has(url)) {
      this.models.set(url, new Promise((done) => this.later(async () => {
        try {
          const g = await this.loader.loadAsync(url);
          const parts = [];
          g.scene.updateMatrixWorld(true);
          const by = new Map();
          g.scene.traverse((m) => {
            if (!m.isMesh) return;
            const geo = m.geometry.clone().applyMatrix4(m.matrixWorld);
            (by.get(m.material) ?? by.set(m.material, []).get(m.material)).push(geo);
          });
          for (const [mat, geos] of by) {
            if (/tree|leaf|leaves|grass|bush|flower|plant|weed|vine|fern|ivy/i.test(name + mat.name)) { mat.alphaTest = 0.4; mat.side = THREE.DoubleSide; }
            if (mat.map) mat.map.anisotropy = 4;
            const one = geos.length > 1 ? mergeGeometries(geos) : geos[0];
            if (one) parts.push({ geo: one, mat, standin: !mat.map && this.dress(mat, one, name) });
          }
          done(parts);
        } catch (e) { console.warn(url, e); done([]); }
      })));
    }
    return this.models.get(url);
  }

  /** A material whose model names no colour texture: the game colours it some other way (the terrain under it, water, a
   *  light), or never draws it. It is given a plain tone, never white. True: a shape only the game's light baking uses. */
  dress(mat, geo, name) {
    const t = mat.userData.textures ?? [], alb = t.find((n) => /_Alb(\.|$)/.test(n));
    if (alb) { mat.map = this.texture("/tex/" + encodeURIComponent(alb + ".png") + "?max=512"); return false; }
    mat.roughness = 1;
    if (/water/i.test(name + mat.name + t.join())) { mat.color.set(0x3f6f78); mat.transparent = true; mat.opacity = 0.55; mat.depthWrite = false; return false; }
    mat.color.set(0x4d4a38);
    if (t.some((n) => !/^(CmnTex_BakeDefault|Dummy)/.test(n))) return false;
    // (a stand-in that lies flat is most likely the ground: kept, as the terrain itself is not read yet)
    const n = geo.attributes.normal; let up = 0;
    for (let i = 0; i < n.count; i++) up += n.getY(i);
    return up / n.count < 0.6;
  }

  /** Textures that were read since: whatever shows them is drawn again. */
  reread() {
    for (const [u, t] of this.tex) if (u.startsWith("/tex/") && !t.image?.src?.includes("/tex/")) this.tex.delete(u);
    for (const e of this.objects.values()) if (e.ground?.f) e.ground.dress();
    const again = (this.project?.materials ?? []).filter((m) => m.pattern === "game").map((m) => m.id); // (and what wears one of the game's textures)
    this.mats?.clear();
    for (const o of this.scene?.objects ?? []) if (again.includes(o.material)) { const e = this.objects.get(o.id); if (e) e.key = ""; }
    if (this.scene) this.setScene(this.scene, this.project);
  }
  texture(url, instead) {
    if (!this.tex.has(url)) {
      const t = new THREE.Texture(), show = (i) => { t.image = i; t.needsUpdate = true; };
      picture(url).then(show, () => { if (instead) picture(instead).then(show, () => {}); this.cb.unread?.(url); });
      t.wrapS = t.wrapT = THREE.RepeatWrapping;
      t.colorSpace = THREE.SRGBColorSpace;
      t.flipY = false;
      t.anisotropy = 8;
      this.tex.set(url, t);
    }
    return this.tex.get(url);
  }

  /** A picture that is numbers, not colours: relief, roughness. */
  plainTexture(url) { const t = this.texture(url); t.colorSpace = THREE.NoColorSpace; return t; }

  /** (the same model many times over is read and kept once) */
  lsmesh(url) {
    if (!url.startsWith("/project/meshes/")) return this.readMesh(url);
    this.shapes ??= new Map();
    if (!this.shapes.has(url)) { const g = this.readMesh(url); g.catch(() => this.shapes.delete(url)); this.shapes.set(url, g); }
    return this.shapes.get(url);
  }
  async readMesh(url) {
    const b = await (await fetch(url)).arrayBuffer();
    const d = new DataView(b), nv = d.getUint32(8, true), ni = d.getUint32(12, true);
    const f = new THREE.InterleavedBuffer(new Float32Array(b, 16, nv * 12), 12);
    const g = new THREE.BufferGeometry();
    g.setAttribute("position", new THREE.InterleavedBufferAttribute(f, 3, 0));
    g.setAttribute("normal", new THREE.InterleavedBufferAttribute(f, 3, 3));
    g.setAttribute("uv", new THREE.InterleavedBufferAttribute(f, 2, 10));
    g.setIndex(new THREE.BufferAttribute(new Uint32Array(b, 16 + nv * 48, ni), 1));
    g.computeBoundingSphere();
    g.computeBoundingBox();
    return g;
  }

  // ---- the host map ----
  setMap(data, overrides) {
    if (this.mapData !== data) {
      this.mapData = data;
      this.host.clear();
      this.placed = new Map();
      if (data) {
        const by = new Map();
        for (const p of data.placements) (by.get(p.actor) ?? by.set(p.actor, []).get(p.actor)).push(p);
        for (const [actor, list] of by) {
          const g = new THREE.Group();
          this.host.add(g);
          list.forEach((p, i) => this.placed.set(p.id, { p, g, i }));
          g.userData.list = list;
          const info = data.models[actor];
          const make = (parts) => {
            for (const { geo, mat, ghost, standin } of parts) {
              const m = new THREE.InstancedMesh(geo, mat, list.length);
              m.userData = { list, ghost, standin };
              this.showPart(m);
              m.frustumCulled = false;
              g.add(m);
            }
            this.poseGroup(g);
          };
          if (info) this.model(info.url, actor).then((parts) => { if (this.mapData === data) make(parts.length ? parts : [this.ghost()]); });
          else make([this.ghost()]);
        }
      }
    }
    this.over = overrides ?? {};
    for (const g of this.host.children) this.poseGroup(g);
    this.outline();
  }

  ghost() { // (an actor with no model of its own: an area, an event, a sound)
    this.ghostGeo ??= new THREE.OctahedronGeometry(0.18);
    this.ghostMat ??= new THREE.MeshBasicMaterial({ color: 0x6fb3c9, wireframe: true });
    return { geo: this.ghostGeo, mat: this.ghostMat, ghost: true };
  }

  placementNow(p) {
    const o = this.over?.[p.id];
    return { position: o?.position ?? p.position, rotation: o?.rotation ?? p.rotation, scale: o?.scale ?? p.scale, removed: !!o?.removed, changed: !!o };
  }

  poseGroup(g) {
    const m4 = new THREE.Matrix4(), q = new THREE.Quaternion();
    for (const im of g.children) {
      im.userData.list.forEach((p, i) => {
        const n = this.placementNow(p);
        q.setFromEuler(euler(n.rotation));
        m4.compose(vec(n.position), q, n.removed ? new THREE.Vector3(1e-6, 1e-6, 1e-6) : im.userData.ghost ? new THREE.Vector3(1, 1, 1) : vec(n.scale));
        im.setMatrixAt(i, m4);
      });
      im.instanceMatrix.needsUpdate = true;
      im.computeBoundingSphere();
    }
  }

  // ---- the scene's objects ----
  setScene(scene, project) {
    this.scene = scene;
    this.project = project;
    const live = new Set();
    for (const o of scene?.objects ?? []) {
      live.add(o.id);
      const mat = project.materials.find((m) => m.id === o.material), mesh = project.meshes.find((m) => m.id === o.mesh);
      const key = JSON.stringify([o.kind, o.shape, o.kind === "shape" || SIZED(o.kind) ? o.size.map((v, i) => v * o.scale[i]) : 0, mat, o.mesh, mesh?.file, mesh?.colliders, o.actor, o.collision, o.colliders, this.models.has("actor:" + o.actor)]);
      let e = this.objects.get(o.id);
      if (!e || e.key !== key) {
        if (e) this.mine.remove(e.node);
        const node = new THREE.Group();
        node.userData.id = o.id;
        this.mine.add(node);
        e = { key, node };
        this.objects.set(o.id, e);
        this.fill(node, o, mat, mesh);
      }
      this.poseObject(e.node, o);
      if (o.kind === "terrain") (e.ground ??= new Ground(this, e.node)).set(o.terrain).catch((x) => console.warn(x));
    }
    for (const [id, e] of this.objects) if (!live.has(id)) { this.mine.remove(e.node); this.objects.delete(id); }
    this.marks.clear();
    if (scene?.spawn.set) {
      const g = new THREE.Group(), m = new THREE.MeshBasicMaterial({ color: 0x86b56b });
      const body = new THREE.Mesh(new THREE.CapsuleGeometry(0.28, 0.85, 4, 12), new THREE.MeshLambertMaterial({ color: 0x5f8a48 }));
      body.position.y = 0.7;
      const nose = new THREE.Mesh(new THREE.ConeGeometry(0.14, 0.45, 12), m);
      nose.rotation.x = Math.PI / 2;
      nose.position.set(0, 0.8, 0.5);
      const ring = new THREE.Mesh(new THREE.RingGeometry(0.5, 0.58, 32), new THREE.MeshBasicMaterial({ color: 0x86b56b, side: THREE.DoubleSide }));
      ring.rotation.x = -Math.PI / 2;
      ring.position.y = 0.02;
      g.add(body, nose, ring);
      g.position.fromArray(scene.spawn.position);
      g.rotation.y = scene.spawn.yaw * D;
      this.marks.add(g);
      this.linkMark = g;
    } else this.linkMark = null;
    this.outline();
  }

  // ---- the terrain's brush ----
  ground(id) { return this.objects.get(id)?.ground; }
  /** What the left button does on a terrain: {id, tool, radius, strength, hardness, layer...}, or null for picking. */
  setBrush(b) { this.brush = b; if (!b) { this.ring.visible = false; this.setLine([]); } this.canvas.style.cursor = b ? "crosshair" : ""; this.attach(); }
  setLine(points) {
    this.line.visible = points.length > 0;
    this.line.geometry.dispose();
    this.line.geometry = new THREE.BufferGeometry().setFromPoints(points.map((p) => new THREE.Vector3(p[0], p[1] + 0.3, p[2])));
  }
  brushAt(e) {
    const g = this.brush && this.ground(this.brush.id);
    const p = g?.f && g.hit(this.ray(e.clientX, e.clientY).ray);
    if (p) this.ring.lay(g, p, this.brush.radius); else this.ring.visible = false;
    return p ? { g, p, world: [p.x + g.node.position.x, p.y + g.node.position.y, p.z + g.node.position.z] } : null;
  }
  strokeStart(e) {
    const at = this.brushAt(e);
    if (!at) return false;
    const b = { ...this.brush };
    if (b.click) { this.cb.placed(at.world); return true; }
    if (e.shiftKey && b.tool === "raise") b.tool = "lower"; else if (e.shiftKey && b.tool === "lower") b.tool = "raise";
    else if (e.ctrlKey && b.tool !== "paint") b.tool = "smooth", b.strength = 0.5;
    if (b.tool === "flatten") b.target = at.p.y;
    if (b.tool === "set") b.target = b.height - at.g.node.position.y;
    at.g.open++;
    this.stroke = { b, g: at.g, points: [], last: null, at: at.p, due: 0 };
    this.strokeOn(at.p, true);
    return true;
  }
  strokeOn(p, now) {
    const s = this.stroke;
    s.at = p;
    if (!now && s.last && Math.hypot(p.x - s.last.x, p.z - s.last.z) < s.b.radius * 0.22) return;
    s.last = p.clone();
    s.due = performance.now() + 70;
    const o = s.g.node.position;
    s.points.push([+(p.x + o.x).toFixed(3), +(p.z + o.z).toFixed(3)]);
    s.g.dab(s.b, [p.x, p.z]);
  }
  strokeEnd() {
    const s = this.stroke;
    this.stroke = null;
    this.cb.stroked(s.b, s.points, s.last).finally(() => { s.g.open--; s.g.settle(); });
  }

  /** How everything is drawn: its materials, plain grey, or the wires of its triangles. */
  setLook(k) {
    this.lookAs = k;
    this.greyMat ??= new THREE.MeshStandardMaterial({ color: 0xb9bdb6, roughness: 1, side: THREE.DoubleSide });
    this.wireMat ??= new THREE.MeshBasicMaterial({ color: 0x9fb8a8, wireframe: true });
    this.override = k === "grey" ? this.greyMat : k === "wire" ? this.wireMat : null;
  }

  poseObject(node, o) {
    node.position.fromArray(o.position);
    node.rotation.copy(euler(o.rotation));
    const sized = o.kind === "shape" || SIZED(o.kind); // (their mesh is made at its size)
    if (sized) node.scale.set(1, 1, 1); else node.scale.fromArray(o.scale);
    for (const c of node.children) if (c.userData.stand) c.scale.set(1 / (o.scale[0] || 1), 1 / (o.scale[1] || 1), 1 / (o.scale[2] || 1)); // (a mark for what has no shape to show, a fog say, keeps its own size)
    node.visible = !o.hidden && (o.kind !== "collision" || this.show.collision || this.sel.has("o:" + o.id));
    node.userData.locked = o.locked;
  }

  /** A picture with see-through parts painted over one of the game's textures, as the build paints it. */
  painted(under, over, times) {
    const k = over + "|" + under + "|" + times;
    if (this.tex.has(k)) return this.tex.get(k);
    const c = document.createElement("canvas"), t = new THREE.CanvasTexture(c); c.width = c.height = 4; t.colorSpace = THREE.SRGBColorSpace; t.flipY = false; t.anisotropy = 8; this.tex.set(k, t);
    const pic = (u) => picture(u).catch(() => { this.cb.unread?.(u); return null; });
    Promise.all([pic(over), pic(under)]).then(([p, u]) => {
      if (!p) return;
      const W = Math.min(2048, p.width), H = Math.min(2048, p.height), data = (draw) => { const e = document.createElement("canvas"); e.width = W; e.height = H; const g = e.getContext("2d", { willReadFrequently: true }); draw(g); return g.getImageData(0, 0, W, H); };
      const P = data((g) => g.drawImage(p, 0, 0, W, H)), U = u && data((g) => { const w = W / times, h = H / times; for (let y = 0; y < times; y++) for (let x = 0; x < times; x++) g.drawImage(u, x * w, y * h, w, h); }), mean = [0, 0, 0];
      if (U) { for (let i = 0; i < U.data.length; i += 4) for (let j = 0; j < 3; j++) mean[j] += U.data[i + j]; for (let j = 0; j < 3; j++) mean[j] = Math.max(1, mean[j] / (W * H)); }
      for (let i = 0; i < P.data.length; i += 4) { const a = P.data[i + 3] / 255; for (let j = 0; j < 3; j++) { const b = U ? U.data[i + j] : 150; P.data[i + j] = b * (1 - a) + P.data[i + j] * (U ? 0.25 + 0.75 * b / mean[j] : 1) * a; } P.data[i + 3] = 255; }
      c.width = W; c.height = H; c.getContext("2d").putImageData(P, 0, 0); t.dispose(); t.needsUpdate = true; if (!u) this.tex.delete(k);
    });
    return t;
  }

  material(m) {
    const k = JSON.stringify(m);
    this.mats ??= new Map();
    if (!this.mats.has(k)) {
      const url = m.pattern === "image" ? "/project/" + m.image : m.pattern === "game" ? "/tex/" + encodeURIComponent(m.texture + "_Alb.png") + "?max=1024" : `/api/pattern?name=${m.pattern}&color=${encodeURIComponent(m.color)}`;
      const x = new THREE.MeshStandardMaterial({ map: m.over > 0 && m.image ? this.painted(url, "/project/" + m.image, m.over) : this.texture(url), roughness: m.roughness, metalness: m.metallic * 0.6 });
      if (m.pattern === "image" || m.pattern === "game") x.color.set(m.color);
      this.mats.set(k, x);
    }
    return this.mats.get(k);
  }

  boxLines(size, color, y = size[1] / 2) {
    const e = new THREE.LineSegments(new THREE.EdgesGeometry(new THREE.BoxGeometry(...size)), new THREE.LineBasicMaterial({ color }));
    e.position.y = y;
    return e;
  }

  fill(node, o, mat, mesh) {
    const size = (o.size ?? [1, 1, 1]).map((v, i) => v * o.scale[i]);
    const colliders = (list) => {
      const g = new THREE.Group();
      g.userData.collision = true;
      g.visible = this.show.collision;
      for (const c of list) {
        const b = this.boxLines(c.size, 0x5fc2ad, 0);
        b.position.fromArray(c.position);
        b.rotation.copy(euler(c.rotation));
        g.add(b);
      }
      node.add(g);
    };
    if (o.kind === "shape") {
      this.later(async () => {
        const q = `shape=${o.shape}&x=${size[0]}&y=${size[1]}&z=${size[2]}`;
        const g = await this.lsmesh(`/api/shape?${q}&tile=${mat?.tileSize ?? 1}`);
        node.add(new THREE.Mesh(g, mat ? this.material(mat) : new THREE.MeshStandardMaterial({ color: 0x999999 })));
        const box = { position: [0, size[1] / 2, 0], rotation: [0, 0, 0], size };
        if (o.collision === "auto") colliders(await (await fetch(`/api/colliders?${q}`)).json());
        else if (o.collision === "box") colliders([box]);
        else if (o.collision === "custom") colliders(o.colliders ?? []);
        this.outline();
      });
    } else if (o.kind === "mesh" && mesh) {
      this.later(async () => {
        const g = await this.lsmesh("/project/" + mesh.file);
        if (mesh.origin?.solid) { // (never drawn in the game: its faces show with the collision)
          const w = new THREE.Group(), c = mesh.origin.solid === "floor" ? 0x5fc2ad : 0x4a90c2;
          w.userData.collision = true; w.visible = this.show.collision;
          w.add(new THREE.Mesh(g, new THREE.MeshBasicMaterial({ color: c, transparent: true, opacity: 0.22, depthWrite: false, polygonOffset: true, polygonOffsetFactor: -2, polygonOffsetUnits: -2 })), new THREE.LineSegments(new THREE.WireframeGeometry(g), new THREE.LineBasicMaterial({ color: c })));
          node.add(w);
          return this.outline();
        }
        const m = mat ? this.material(mat) : new THREE.MeshStandardMaterial({ map: this.texture("/project/" + mesh.texture), roughness: mesh.rough ? 1 : mesh.origin ? 0.9 : 0.6 });
        if (!mat && mesh.normal) { m.normalMap = this.plainTexture("/project/" + mesh.normal); m.normalScale.set(1, -1); }
        if (!mat && mesh.rough) m.roughnessMap = this.plainTexture("/project/" + mesh.rough);
        node.add(new THREE.Mesh(g, m));
        const s = mesh.size, box = [{ position: [0, s[1] / 2, 0], rotation: [0, 0, 0], size: s }];
        if (o.collision === "auto") colliders(mesh.colliders?.length ? mesh.colliders : box);
        else if (o.collision === "box") colliders(box);
        else if (o.collision === "custom") colliders(o.colliders ?? []);
        this.outline();
      });
    } else if (SIZED(o.kind)) {
      const c = o.kind === "warp" ? 0xd9a441 : o.kind === "trigger" ? 0xb884e8 : 0x5fc2ad;
      const m = new THREE.Mesh(new THREE.BoxGeometry(...size), new THREE.MeshBasicMaterial({ color: c, transparent: true, opacity: 0.16, depthWrite: false }));
      m.position.y = size[1] / 2;
      node.add(m, this.boxLines(size, c));
    } else if (o.kind === "arrival") {
      const m = new THREE.MeshBasicMaterial({ color: 0x8fb7e8, transparent: true, opacity: 0.75 });
      const disc = new THREE.Mesh(new THREE.CylinderGeometry(0.5, 0.5, 0.05, 24), m), nose = new THREE.Mesh(new THREE.ConeGeometry(0.2, 0.7, 12), m);
      disc.position.y = 0.03; nose.rotation.x = Math.PI / 2; nose.position.set(0, 0.12, 0.8);
      node.add(disc, nose, this.boxLines([0.8, 1.7, 0.8], 0x8fb7e8));
    } else if (o.kind === "actor") {
      const info = this.cb.actorModel(o.actor);
      const stand = () => {
        const m = new THREE.Mesh(new THREE.CapsuleGeometry(0.3, 0.9, 4, 12), new THREE.MeshLambertMaterial({ color: 0xd98a6a }));
        const g = new THREE.Group(); m.position.y = 0.75;
        g.userData.stand = true; g.add(m); g.scale.set(1 / (o.scale[0] || 1), 1 / (o.scale[1] || 1), 1 / (o.scale[2] || 1));
        node.add(g);
      };
      if (info) this.model(info.url, o.actor).then((parts) => {
        for (const p of parts) node.add(new THREE.Mesh(p.geo, p.mat));
        if (!parts.length) stand();
        this.outline();
      }); else stand();
    }
  }

  /** An actor's preview came: its objects are drawn again. */
  refreshActors() { for (const e of this.objects.values()) if (e.node.children.some((c) => c.userData.stand)) e.key = ""; this.setScene(this.scene, this.project); }

  setShow(k, v) {
    this.show[k] = v;
    this.grid.visible = this.show.grid;
    this.host.visible = this.show.host;
    for (const g of this.host.children) for (const m of g.children) this.showPart(m);
    this.mine.traverse((n) => { if (n.userData.collision) n.visible = this.show.collision; });
    if (this.scene) this.setScene(this.scene, this.project);
  }

  /** Whether a part of the map is drawn: the markers of what has no model, and shapes the game does not draw, on request. */
  showPart(m) { m.visible = m.userData.ghost ? this.show.markers : m.userData.standin ? this.show.standins : true; }

  // ---- selection ----
  select(keys) {
    this.sel = new Set(keys);
    if (this.scene) for (const o of this.scene.objects) { const e = this.objects.get(o.id); if (e) this.poseObject(e.node, o); }
    this.outline();
    this.attach();
  }

  boxOf(key) {
    const b = new THREE.Box3(), id = key.slice(2);
    if (key[0] === "o") {
      const e = this.objects.get(id);
      if (!e) return b;
      e.node.updateWorldMatrix(true, true);
      for (const c of e.node.children) if (!c.userData.collision) b.expandByObject(c);
      return b.isEmpty() ? b.setFromCenterAndSize(e.node.position, new THREE.Vector3(1, 1, 1)) : b;
    }
    const e = this.placed?.get(id);
    if (!e) return b;
    const m = new THREE.Matrix4(), one = new THREE.Box3();
    for (const im of e.g.children) {
      im.getMatrixAt(e.i, m);
      if (!im.geometry.boundingBox) im.geometry.computeBoundingBox();
      b.union(one.copy(im.geometry.boundingBox).applyMatrix4(m));
    }
    return b.isEmpty() ? b.setFromCenterAndSize(vec(this.placementNow(e.p).position), new THREE.Vector3(0.5, 0.5, 0.5)) : b;
  }

  outline() {
    if (this.boxes) this.world.remove(this.boxes);
    this.boxes = new THREE.Group();
    for (const k of this.sel) {
      const h = new THREE.Box3Helper(this.boxOf(k), k[0] === "o" ? 0xd9a441 : 0x6fb3c9);
      h.material.depthTest = false;
      h.material.transparent = true;
      h.renderOrder = 5;
      this.boxes.add(h);
    }
    this.world.add(this.boxes);
  }

  poseOf(key) {
    const id = key.slice(2);
    if (key[0] === "o") {
      const o = this.scene?.objects.find((x) => x.id === id);
      return o && !o.locked ? { position: o.position, rotation: o.rotation, scale: o.scale } : null;
    }
    const e = this.placed?.get(id);
    return e ? this.placementNow(e.p) : null;
  }

  attach() {
    if (this.brush) { this.gizmo.detach(); return; }
    const ps = [...this.sel].map((k) => [k, this.poseOf(k)]).filter((x) => x[1]);
    if (!ps.length || (ps.some(([k]) => k[0] === "p") && ps.length > 1)) { this.gizmo.detach(); return; }
    const c = new THREE.Vector3();
    for (const [, p] of ps) c.add(vec(p.position));
    this.pivot.position.copy(c.divideScalar(ps.length));
    this.pivot.rotation.set(0, 0, 0);
    this.pivot.rotation.order = "ZYX";
    if (ps.length === 1) this.pivot.rotation.copy(euler(ps[0][1].rotation));
    this.pivot.scale.set(1, 1, 1);
    this.pivot.updateMatrixWorld();
    this.gizmo.attach(this.pivot);
  }

  mode(m) { this.gizmo.setMode(m); this.gizmo.setSpace(m === "scale" ? "local" : this.space ?? "world"); }
  setSpace(s) { this.space = s; if (this.gizmo.mode !== "scale") this.gizmo.setSpace(s); }
  setSnap(on) {
    this.gizmo.setTranslationSnap(on ? 0.25 : null);
    this.gizmo.setRotationSnap(on ? 15 * D : null);
    this.gizmo.setScaleSnap(on ? 0.1 : null);
  }

  dragStart() {
    this.pivot.updateMatrixWorld();
    this.from = this.pivot.matrixWorld.clone().invert();
    this.held = [...this.sel].map((k) => {
      const p = this.poseOf(k);
      return p && { k, m: new THREE.Matrix4().compose(vec(p.position), new THREE.Quaternion().setFromEuler(euler(p.rotation)), vec(p.scale)), s: p.scale };
    }).filter(Boolean);
  }
  dragMove() {
    if (!this.held) return;
    this.pivot.updateMatrixWorld();
    const by = this.pivot.matrixWorld.clone().multiply(this.from);
    this.moved = this.held.map(({ k, m, s }) => {
      const p = new THREE.Vector3(), q = new THREE.Quaternion(), z = new THREE.Vector3();
      by.clone().multiply(m).decompose(p, q, z);
      const e = new THREE.Euler().setFromQuaternion(q, "ZYX");
      const node = k[0] === "o" ? this.objects.get(k.slice(2))?.node : null;
      if (node) {
        const o = this.scene.objects.find((x) => x.id === k.slice(2));
        const sized = o.kind === "shape" || SIZED(o.kind);
        node.position.copy(p);
        node.quaternion.copy(q);
        node.scale.set(...(sized ? r3(z).map((v, i) => v / s[i]) : r3(z)));
      } else {
        const h = this.placed.get(k.slice(2));
        for (const im of h.g.children) { im.setMatrixAt(h.i, new THREE.Matrix4().compose(p, q, im.userData.ghost ? new THREE.Vector3(1, 1, 1) : z)); im.instanceMatrix.needsUpdate = true; }
      }
      return { key: k, position: r3(p), rotation: deg(e), scale: r3(z).map((v) => Math.max(0.01, Math.abs(v))) };
    });
    this.outline();
  }
  dragEnd() {
    const m = this.moved, mode = this.gizmo.mode;
    this.held = this.moved = null;
    if (m) this.cb.moved(m.map((x) => ({ key: x.key, position: x.position, ...(mode === "rotate" ? { rotation: x.rotation } : {}), ...(mode === "scale" ? { scale: x.scale } : {}) })));
  }

  // ---- picking ----
  ray(x, y) {
    const b = this.canvas.getBoundingClientRect(), r = new THREE.Raycaster();
    r.setFromCamera(new THREE.Vector2(((x - b.left) / b.width) * 2 - 1, -((y - b.top) / b.height) * 2 + 1), this.cam);
    r.params.Line.threshold = 0.05;
    return r;
  }
  pick(x, y, surfaces = false) {
    const r = this.ray(x, y), out = [];
    for (const [id, e] of this.objects) if (e.ground?.f && e.node.visible && !e.node.userData.locked) {
      const p = e.ground.hit(r.ray);
      if (p) { p.add(e.node.position); out.push({ d: p.distanceTo(r.ray.origin), key: "o:" + id, h: { point: p } }); }
    }
    for (const h of r.intersectObjects(this.mine.children.filter((n) => !this.objects.get(n.userData.id)?.ground), true)) {
      if (h.object.isLineSegments) continue;
      let n = h.object;
      while (n && !n.userData.id) n = n.parent;
      if (!n || !n.visible || n.userData.locked) continue;
      const kind = this.scene.objects.find((o) => o.id === n.userData.id)?.kind;
      if (surfaces && SIZED(kind)) continue;
      out.push({ d: h.distance, key: "o:" + n.userData.id, h });
      break;
    }
    if (this.show.host) for (const h of r.intersectObjects(this.host.children, true)) {
      if (h.instanceId == null || !h.object.visible || (surfaces && h.object.userData.ghost)) continue;
      const p = h.object.userData.list[h.instanceId];
      if (this.over?.[p.id]?.removed) continue;
      out.push({ d: h.distance, key: "p:" + p.id, h });
      break;
    }
    return out.sort((a, b) => a.d - b.d)[0] ?? null;
  }
  /** Where something dropped at a point of the window lands: on what is there, else on the grid, else ahead. */
  drop(x, y) {
    const hit = this.pick(x, y, true);
    if (hit) return r3(hit.h.point).map((v) => +v.toFixed(2));
    const p = new THREE.Vector3(), r = this.ray(x, y).ray;
    if (r.intersectPlane(new THREE.Plane(new THREE.Vector3(0, 1, 0), -this.grid.position.y), p) && p.distanceTo(this.cam.position) < 300) return r3(p).map((v) => +v.toFixed(2));
    return r3(r.at(10, p)).map((v) => +v.toFixed(2));
  }
  middle() { const b = this.canvas.getBoundingClientRect(); return this.drop(b.left + b.width / 2, b.top + b.height * 0.55); }

  // ---- cutscenes ----
  /** Where the viewport looks from and at. */
  eye() { const d = this.cam.getWorldDirection(new THREE.Vector3()), far = THREE.MathUtils.clamp(this.cam.position.distanceTo(this.target), 2, 40); return { eye: r3(this.cam.position), look: r3(this.cam.position.clone().addScaledVector(d, far)) }; }
  /** Shows a moment of a cutscene: its view, and who stands where; null goes back to the scene as it is. */
  pretend(s) {
    if (!s && !this.acting) return;
    const hide = !!s;
    for (const o of this.scene?.objects ?? []) { const e = this.objects.get(o.id); if (e) { this.poseObject(e.node, o); if (hide && (SIZED(o.kind) || o.kind === "arrival")) e.node.visible = false; } }
    if (this.linkMark && this.scene?.spawn.set) { this.linkMark.position.fromArray(this.scene.spawn.position); this.linkMark.rotation.y = this.scene.spawn.yaw * D; }
    this.gizmo.getHelper().visible = !hide; if (this.boxes) this.boxes.visible = !hide; this.grid.visible = !hide && this.show.grid;
    if (!s) { this.cam.fov = this.acting.fov; this.cam.up.set(0, 1, 0); this.cam.lookAt(this.target); this.cam.updateProjectionMatrix(); this.acting = null; return; }
    this.acting ??= { fov: this.cam.fov };
    for (const [id, w] of Object.entries(s.who)) { const n = this.objects.get(id)?.node; if (!n) continue; if (w.position) n.position.fromArray(w.position); if (w.yaw != null) n.rotation.set(0, w.yaw * D, 0); if (w.visible != null) n.visible = w.visible; }
    if (s.link && this.linkMark) { if (s.link.position) this.linkMark.position.fromArray(s.link.position); if (s.link.yaw != null) this.linkMark.rotation.y = s.link.yaw * D; }
    if (s.view) {
      const j = () => (Math.random() - 0.5) * s.shake, o = new THREE.Vector3(j(), j(), j());
      this.cam.position.fromArray(s.view.eye).add(o); this.target.fromArray(s.view.look).add(o);
      this.cam.fov = s.view.fov; this.cam.up.set(0, 1, 0); this.cam.lookAt(this.target); this.cam.rotateZ(-s.view.roll * D); this.cam.updateProjectionMatrix();
    }
  }
  /** The camera's way through the scene, as a line with a mark at each key. */
  track(keys, at) {
    if (this.way) { this.world.remove(this.way); this.way = null; }
    if (!keys?.length) return;
    this.way = new THREE.Group();
    const m = new THREE.LineBasicMaterial({ color: 0x45d0ff, depthTest: false }), end = keys.at(-1).t, l = [[]];
    for (let i = 0; i <= 160; i++) { const t = keys[0].t + ((end - keys[0].t) * i) / 160, a = l.at(-1); if (i && keys.some((k) => k.cut && k.t <= t && k.t > t - (end - keys[0].t) / 160)) l.push([]); (l.at(-1) ?? a).push(vec(at(t).eye)); }
    for (const p of l) if (p.length > 1) this.way.add(new THREE.Line(new THREE.BufferGeometry().setFromPoints(p), m));
    for (const k of keys) { const c = new THREE.Mesh(new THREE.ConeGeometry(0.18, 0.45, 4), new THREE.MeshBasicMaterial({ color: k.cut ? 0xff8a47 : 0x45d0ff, wireframe: true, depthTest: false })); c.geometry.rotateX(-Math.PI / 2); c.position.fromArray(k.eye); c.lookAt(...k.look); this.way.add(c); }
    this.world.add(this.way);
  }
  async loaded() { const until = performance.now() + 20000; await new Promise((r) => setTimeout(r, 300)); while (this.running + this.queue.length && performance.now() < until) await new Promise((r) => setTimeout(r, 150)); }
  /** Filming: the canvas is a 1920 x 1080 picture of the scene alone until it is over. */
  film(on) {
    this.filming = on;
    for (const n of [this.marks, this.way]) if (n) n.visible = !on;
    for (const g of this.host.children) for (const m of g.children) if (on) { if (m.userData.ghost || m.userData.standin) m.visible = false; } else this.showPart(m);
    if (on) { this.gl.setPixelRatio(1); this.gl.setSize(1920, 1080, false); this.cam.aspect = 16 / 9; this.cam.updateProjectionMatrix(); } else { this.gl.setPixelRatio(Math.min(devicePixelRatio, 2)); this.resize(); }
  }
  frameNow() { this.gl.render(this.world, this.cam); return this.canvas; }

  // ---- the camera ----
  frame(box) {
    if (!box || box.isEmpty()) return;
    const c = box.getCenter(new THREE.Vector3()), r = Math.max(1, box.getSize(new THREE.Vector3()).length() / 2);
    const dir = this.cam.position.clone().sub(this.target);
    if (dir.lengthSq() < 1e-6 || !Number.isFinite(dir.x)) dir.set(1, 0.8, 1);
    this.target.copy(c);
    this.cam.position.copy(c).add(dir.normalize().multiplyScalar(r / Math.sin((this.cam.fov * D) / 2) * 0.95 + 0.5));
    this.cam.lookAt(c);
    this.grid.position.y = Math.round(box.min.y * 4) / 4;
  }
  frameKeys(keys) { const b = new THREE.Box3(); for (const k of keys) b.union(this.boxOf(k)); this.frame(b); }
  /** Looks down across a terrain, from far enough to see most of it. */
  frameGround(o) {
    const c = vec(o.position), t = o.terrain, r = Math.min(160, Math.max(t.cells[0], t.cells[1]) * t.cell);
    c.y += (t.low + t.high) / 2;
    this.target.copy(c);
    this.cam.position.set(c.x + r * 0.2, c.y + r * 0.42, c.z + r * 0.62);
    this.cam.lookAt(c);
    this.grid.position.y = Math.round((o.position[1] + t.low) * 4) / 4;
  }
  frameScene() {
    const b = new THREE.Box3();
    for (const o of this.scene?.objects ?? []) b.union(this.boxOf("o:" + o.id));
    if (this.scene?.spawn.set) b.expandByPoint(vec(this.scene.spawn.position));
    if (b.isEmpty() && this.mapData) {
      // (the middle of the map's placements, not the few far out)
      const at = (k) => this.mapData.placements.map((p) => p.position[k]).sort((x, y) => x - y);
      const q = (a, f) => a[Math.floor((a.length - 1) * f)];
      if (this.mapData.placements.length) for (const f of [0.2, 0.8]) b.expandByPoint(new THREE.Vector3(q(at(0), f), q(at(1), f), q(at(2), f)));
    }
    if (b.isEmpty()) b.set(new THREE.Vector3(-6, 0, -6), new THREE.Vector3(6, 4, 6));
    this.frame(b);
  }

  input() {
    const c = this.canvas;
    let drag = null;
    c.addEventListener("contextmenu", (e) => e.preventDefault());
    c.addEventListener("pointerdown", (e) => {
      c.focus();
      if (this.gizmo.dragging || (e.button === 0 && this.gizmo.axis)) return;
      if (this.brush && e.button === 0 && !e.altKey && this.strokeStart(e)) { c.setPointerCapture(e.pointerId); return; }
      drag = { b: e.button, x: e.clientX, y: e.clientY, far: 0, alt: e.altKey, shift: e.shiftKey };
      c.setPointerCapture(e.pointerId);
    });
    c.addEventListener("pointermove", (e) => {
      if (this.brush && !drag) { const at = this.brushAt(e); if (at && this.stroke) this.strokeOn(at.p); return; }
      if (!drag) return;
      const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      drag.x = e.clientX; drag.y = e.clientY; drag.far += Math.abs(dx) + Math.abs(dy);
      if (drag.far < 4) return;
      const off = this.cam.position.clone().sub(this.target), s = new THREE.Spherical().setFromVector3(off);
      if (drag.b === 2) { // look about, WASD to fly
        const e2 = new THREE.Euler().setFromQuaternion(this.cam.quaternion, "YXZ");
        e2.y -= dx * 0.0032; e2.x = THREE.MathUtils.clamp(e2.x - dy * 0.0032, -1.55, 1.55);
        this.cam.quaternion.setFromEuler(e2);
        this.target.copy(this.cam.position).add(this.cam.getWorldDirection(new THREE.Vector3()).multiplyScalar(s.radius));
      } else if (drag.b === 1 || (drag.b === 0 && drag.shift && drag.alt)) {
        const k = s.radius * 0.0016, m = this.cam.matrix;
        const v = new THREE.Vector3().setFromMatrixColumn(m, 0).multiplyScalar(-dx * k).add(new THREE.Vector3().setFromMatrixColumn(m, 1).multiplyScalar(dy * k));
        this.cam.position.add(v); this.target.add(v);
      } else {
        s.theta -= dx * 0.006; s.phi = THREE.MathUtils.clamp(s.phi - dy * 0.006, 0.02, Math.PI - 0.02);
        this.cam.position.copy(this.target).add(off.setFromSpherical(s));
        this.cam.lookAt(this.target);
      }
    });
    const up = (e) => {
      if (this.stroke) { this.strokeEnd(); return; }
      if (drag && drag.far < 4 && drag.b === 0) this.cb.picked(this.pick(e.clientX, e.clientY)?.key ?? null, e.shiftKey || e.ctrlKey);
      drag = null;
    };
    c.addEventListener("pointerup", up);
    c.addEventListener("pointercancel", () => { drag = null; if (this.stroke) this.strokeEnd(); });
    c.addEventListener("pointerleave", () => { if (!this.stroke) this.ring.visible = false; });
    this.flying = () => drag?.b === 2;
    c.addEventListener("wheel", (e) => {
      e.preventDefault();
      if (this.flying()) { this.speed = THREE.MathUtils.clamp((this.speed ?? 8) * (e.deltaY < 0 ? 1.25 : 0.8), 0.5, 200); return; }
      const off = this.cam.position.clone().sub(this.target), k = Math.exp(Math.sign(e.deltaY) * 0.14);
      this.cam.position.copy(this.target).add(off.multiplyScalar(THREE.MathUtils.clamp(off.length() * k, 0.3, 3000) / off.length()));
    }, { passive: false });
    addEventListener("keydown", (e) => this.keys.add(e.code));
    addEventListener("keyup", (e) => this.keys.delete(e.code));
    addEventListener("blur", () => this.keys.clear());
  }

  tick(dt) {
    if (this.filming) return;
    if (this.flying()) {
      const v = new THREE.Vector3((this.keys.has("KeyD") ? 1 : 0) - (this.keys.has("KeyA") ? 1 : 0), (this.keys.has("KeyE") ? 1 : 0) - (this.keys.has("KeyQ") ? 1 : 0), (this.keys.has("KeyS") ? 1 : 0) - (this.keys.has("KeyW") ? 1 : 0));
      if (v.lengthSq()) {
        v.normalize().applyQuaternion(this.cam.quaternion).multiplyScalar((this.speed ?? 8) * dt * (this.keys.has("ShiftLeft") ? 4 : 1));
        this.cam.position.add(v); this.target.add(v);
      }
    }
    // (held still, a brush that heaps or wears goes on doing so)
    if (this.stroke && performance.now() > this.stroke.due && ["raise", "lower", "smooth", "paint", "noise"].includes(this.stroke.b.tool) && this.stroke.points.length < 4000) this.strokeOn(this.stroke.at, true);
    const grid = this.grid.visible;
    if (this.override) this.grid.visible = false;
    this.world.overrideMaterial = this.override ?? null;
    this.gl.render(this.world, this.cam);
    this.world.overrideMaterial = null;
    this.grid.visible = grid;
    if (this.ring.visible || this.line.visible) { this.gl.autoClear = false; this.gl.render(this.topScene, this.cam); this.gl.autoClear = true; }
  }

  /** A picture for an agent: its own camera, once what is wanted has loaded. */
  async shot(a) {
    const until = performance.now() + 15000;
    await new Promise((r) => setTimeout(r, 200));
    while (this.running + this.queue.length && performance.now() < until) await new Promise((r) => setTimeout(r, 150));
    const keep = { p: this.cam.position.clone(), q: this.cam.quaternion.clone(), t: this.target.clone(), g: this.grid.position.y, host: this.host.visible };
    const hid = [this.gizmo.getHelper(), this.boxes].filter(Boolean).map((n) => [n, n.visible]);
    for (const [n] of hid) n.visible = false;
    if (a.hostMap === false) this.host.visible = false;
    if (a.from) {
      this.cam.position.fromArray(a.from);
      this.cam.lookAt(...(a.to ?? r3(this.target)));
    } else {
      this.cam.position.set(1, 0.85, 1.15).add(this.target);
      this.frameScene();
    }
    const w = 1280, h = 800;
    this.gl.setPixelRatio(1);
    this.gl.setSize(w, h, false);
    this.cam.aspect = w / h;
    this.cam.updateProjectionMatrix();
    this.gl.render(this.world, this.cam);
    const blob = new Promise((r) => this.canvas.toBlob(r, "image/png"));
    this.gl.setPixelRatio(Math.min(devicePixelRatio, 2));
    this.cam.position.copy(keep.p); this.cam.quaternion.copy(keep.q); this.target.copy(keep.t); this.grid.position.y = keep.g; this.host.visible = keep.host;
    for (const [n, v] of hid) n.visible = v;
    const out = await blob;
    this.resize();
    return out;
  }
}
