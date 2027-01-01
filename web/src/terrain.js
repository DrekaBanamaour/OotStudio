// Sculpted ground in the viewport: its real heights and painted layers, and the brushes. The brushes here only show a
// stroke at once; what counts is terrain_sculpt and terrain_paint in the studio's program, whose result is loaded back.
import * as THREE from "three";

/** A plain colour for a ground whose texture could not be read out of the game. */
export const FEEL = { Grass: "#5f7d3a", Soil: "#7a5f41", Stone: "#7d7f7a", Sand: "#b59d6b", Snow: "#e4e9ec", Ice: "#a8cbd8", Wood: "#7d5d3a" };
const PS = 2; // paint samples a cell
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));

export function decode(buf) {
  const d = new DataView(buf);
  if (d.byteLength < 32 || new TextDecoder().decode(new Uint8Array(buf, 0, 8)) !== "OOTTERR1") throw new Error("not a terrain");
  const W = d.getUint32(8, true), D = d.getUint32(12, true), L = d.getUint32(16, true), cell = d.getFloat64(24, true), n = (W + 1) * (D + 1);
  const H = new Float32Array(buf.slice(32, 32 + 4 * n)), P = new Uint8Array(buf.slice(32 + 4 * n));
  return { W, D, L, cell, H, P, PW: W * PS + 1, PD: D * PS + 1, SX: W * cell, SZ: D * cell };
}

// the same edge as the program's brush (internal/terrain/brush.go)
const falloff = (t, hard) => { if (t >= 1) return 0; const h = clamp(hard, 0, 0.999); if (t <= h) return 1; const u = 1 - (t - h) / (1 - h); return u * u * (3 - 2 * u); };

export class Ground {
  constructor(view, node) {
    this.view = view; this.node = node; this.file = null; this.f = null; this.open = 0; this.want = null;
    this.steep = { value: 0 };
  }

  /** Shows a terrain; while strokes are on their way to the program, its older answers are left out. */
  async set(t) {
    this.t = t;
    this.want = t.file;
    if (this.open > 0) return;
    const key = JSON.stringify(t.layers);
    if (t.file !== this.file) {
      const r = await fetch("/project/" + t.file);
      if (!r.ok) return;
      const f = decode(await r.arrayBuffer());
      if (this.want !== t.file || this.open > 0) return;
      this.file = t.file;
      const same = this.f && this.f.W === f.W && this.f.D === f.D && this.f.cell === f.cell && this.f.L === f.L;
      this.f = f;
      if (!same) this.build(); else { this.heights(0, 0, f.W, f.D); this.paint(0, 0, f.PW - 1, f.PD - 1); }
    }
    if (key !== this.key) { this.key = key; this.dress(); }
    if (this.view.brush) this.view.grid.position.y = Math.min(this.view.grid.position.y, Math.floor((this.node.position.y + t.low) * 4) / 4);
    this.view.outline();
  }
  settle() { if (this.open === 0 && this.t && this.t.file !== this.file) this.set(this.t); }

  build() {
    const f = this.f, n = (f.W + 1) * (f.D + 1);
    this.mesh?.geometry.dispose();
    if (this.mesh) this.node.remove(this.mesh);
    const g = new THREE.BufferGeometry(), idx = new Uint32Array(f.W * f.D * 6);
    this.pos = new Float32Array(n * 3); this.nrm = new Float32Array(n * 3);
    for (let j = 0, k = 0; j <= f.D; j++) for (let i = 0; i <= f.W; i++, k++) { this.pos[k * 3] = i * f.cell - f.SX / 2; this.pos[k * 3 + 2] = j * f.cell - f.SZ / 2; }
    g.setAttribute("position", new THREE.BufferAttribute(this.pos, 3));
    g.setAttribute("normal", new THREE.BufferAttribute(this.nrm, 3));
    g.setIndex(new THREE.BufferAttribute(idx, 1));
    this.idx = idx;
    this.w = [0, 1].map(() => { const t = new THREE.DataTexture(new Uint8Array(f.PW * f.PD * 4), f.PW, f.PD, THREE.RGBAFormat); t.minFilter = t.magFilter = THREE.LinearFilter; return t; });
    this.mesh = new THREE.Mesh(g, new THREE.MeshStandardMaterial({ color: 0x777766, roughness: 1 }));
    this.mesh.userData.ground = this;
    this.node.add(this.mesh);
    this.key = null;
    this.heights(0, 0, f.W, f.D);
    this.paint(0, 0, f.PW - 1, f.PD - 1);
  }

  at(i, j) { const f = this.f; return f.H[clamp(j, 0, f.D) * (f.W + 1) + clamp(i, 0, f.W)]; }
  flip(i, j) { return this.at(i, j) + this.at(i + 1, j + 1) < this.at(i + 1, j) + this.at(i, j + 1); }

  heights(i0, j0, i1, j1) {
    const f = this.f, w = f.W + 1, p = this.pos, n = this.nrm;
    i0 = clamp(i0 - 1, 0, f.W); i1 = clamp(i1 + 1, 0, f.W); j0 = clamp(j0 - 1, 0, f.D); j1 = clamp(j1 + 1, 0, f.D);
    for (let j = j0; j <= j1; j++) for (let i = i0; i <= i1; i++) {
      const k = j * w + i, x0 = Math.max(i - 1, 0), x1 = Math.min(i + 1, f.W), z0 = Math.max(j - 1, 0), z1 = Math.min(j + 1, f.D);
      p[k * 3 + 1] = f.H[k];
      const nx = (this.at(x0, j) - this.at(x1, j)) / ((x1 - x0) * f.cell), nz = (this.at(i, z0) - this.at(i, z1)) / ((z1 - z0) * f.cell), l = Math.hypot(nx, 1, nz);
      n[k * 3] = nx / l; n[k * 3 + 1] = 1 / l; n[k * 3 + 2] = nz / l;
    }
    for (let j = j0; j < Math.min(j1 + 1, f.D); j++) for (let i = i0; i < Math.min(i1 + 1, f.W); i++) {
      const a = j * w + i, b = a + 1, e = a + w, g = e + 1, q = (j * f.W + i) * 6;
      this.idx.set(this.flip(i, j) ? [a, e, b, b, e, g] : [a, g, b, a, e, g], q);
    }
    const g = this.mesh.geometry;
    g.attributes.position.needsUpdate = g.attributes.normal.needsUpdate = g.index.needsUpdate = true;
    g.boundingBox = g.boundingSphere = null;
    g.computeBoundingSphere(); g.computeBoundingBox();
  }

  paint(i0, j0, i1, j1) {
    const f = this.f, n = f.PW * f.PD;
    for (let j = j0; j <= j1; j++) for (let i = i0; i <= i1; i++) {
      const k = j * f.PW + i;
      for (let l = 0; l < f.L; l++) this.w[l >> 2].image.data[k * 4 + (l & 3)] = f.P[l * n + k];
    }
    for (const t of this.w) t.needsUpdate = true;
  }

  /** The ground's material: its layers' own textures, mixed by the paint as the program bakes them for the game. */
  dress() {
    const f = this.f, ls = this.t.layers;
    const tex = ls.map((l) => {
      if (l.texture) return this.view.texture("/tex/" + encodeURIComponent(l.texture + "_Alb.png") + "?max=1024", "/api/pattern?name=flat&color=" + encodeURIComponent(FEEL[l.physics] ?? "#77776a"));
      const m = this.view.project?.materials.find((x) => x.id === l.material);
      if (!m) return this.view.texture("/api/pattern?name=flat&color=%23777766");
      return this.view.texture(m.pattern === "image" ? "/project/" + m.image : `/api/pattern?name=${m.pattern}&color=${encodeURIComponent(m.color)}`);
    });
    const mat = new THREE.MeshStandardMaterial({ roughness: 0.95, metalness: 0 });
    mat.onBeforeCompile = (s) => {
      tex.forEach((t, i) => { s.uniforms["uT" + i] = { value: t }; });
      s.uniforms.uTile = { value: ls.map((l) => l.tile) };
      s.uniforms.uW0 = { value: this.w[0] }; s.uniforms.uW1 = { value: this.w[1] };
      s.uniforms.uSteep = this.steep;
      s.uniforms.uSize = { value: new THREE.Vector4(f.SX, f.SZ, f.PW, f.PD) };
      s.vertexShader = s.vertexShader.replace("#include <common>", "#include <common>\nvarying vec3 vAt; varying float vUp;").replace("#include <begin_vertex>", "#include <begin_vertex>\nvAt = position; vUp = normal.y;");
      s.fragmentShader = s.fragmentShader.replace("#include <common>", `#include <common>\nvarying vec3 vAt; varying float vUp;\n${tex.map((_, i) => `uniform sampler2D uT${i};`).join("")}\nuniform float uTile[${ls.length}]; uniform sampler2D uW0, uW1; uniform float uSteep; uniform vec4 uSize;`)
        .replace("#include <map_fragment>", `vec2 wuv = ((vAt.xz / uSize.xy + 0.5) * (uSize.zw - 1.0) + 0.5) / uSize.zw; vec4 wa = texture2D(uW0, wuv), wb = texture2D(uW1, wuv); vec3 col = vec3(0.0); float sum = 0.0;
          ${ls.map((_, i) => `{ float w = ${i < 4 ? "wa" : "wb"}.${"rgba"[i & 3]}; vec3 t = texture2D(uT${i}, vAt.xz / uTile[${i}]).rgb; w *= 0.55 + 0.9 * dot(pow(t, vec3(0.4545)), vec3(0.3333)); col += t * w; sum += w; }`).join("\n")}
          diffuseColor.rgb = col / max(sum, 1e-4);
          if (uSteep > 0.0 && vUp < uSteep) diffuseColor.rgb = mix(diffuseColor.rgb, vec3(0.85, 0.12, 0.06), 0.6);`);
    };
    mat.customProgramCacheKey = () => "ground" + ls.length;
    this.mesh.material.dispose();
    this.mesh.material = mat;
  }

  // ---- measuring ----
  height(x, z) {
    const f = this.f, u = (x + f.SX / 2) / f.cell, v = (z + f.SZ / 2) / f.cell;
    if (u < 0 || v < 0 || u > f.W || v > f.D) return null;
    const i = clamp(Math.floor(u), 0, f.W - 1), j = clamp(Math.floor(v), 0, f.D - 1), a = u - i, b = v - j;
    const h00 = this.at(i, j), h10 = this.at(i + 1, j), h01 = this.at(i, j + 1), h11 = this.at(i + 1, j + 1);
    if (this.flip(i, j)) return a + b <= 1 ? h00 + (h10 - h00) * a + (h01 - h00) * b : h11 + (h01 - h11) * (1 - a) + (h10 - h11) * (1 - b);
    return a >= b ? h00 + (h10 - h00) * a + (h11 - h10) * b : h00 + (h11 - h01) * a + (h01 - h00) * b;
  }
  /** Where a ray of the world's meets the ground, in the ground's own space. */
  hit(ray) {
    if (!this.f) return null;
    const o = ray.origin.clone().sub(this.node.position), d = ray.direction, f = this.f, bb = this.mesh.geometry.boundingBox.clone().expandByScalar(0.01);
    const into = new THREE.Ray(o, d).intersectBox(bb, new THREE.Vector3());
    if (!into) return null;
    let t = bb.containsPoint(o) ? 0 : into.distanceTo(o), last = t;
    const step = Math.max(0.05, f.cell * 0.4), end = t + bb.getSize(new THREE.Vector3()).length() + 1, p = new THREE.Vector3();
    const under = (t) => { p.copy(d).multiplyScalar(t).add(o); const h = this.height(p.x, p.z); return h == null ? null : p.y - h; };
    let was = under(t + 1e-4);
    for (t += step; t < end; last = t, t += step) {
      const now = under(t);
      if (now != null && now <= 0 && (was == null || was > 0)) {
        let a = last, b = t;
        for (let k = 0; k < 18; k++) { const m = (a + b) / 2, v = under(m); if (v != null && v <= 0) b = m; else a = m; }
        under(b);
        return p.clone();
      }
      was = now;
    }
    return null;
  }

  // ---- brushes ----
  dab(b, at) {
    const f = this.f, n = b.tool === "paint" ? PS : 1, step = f.cell / n, cx = (at[0] + f.SX / 2) / step, cz = (at[1] + f.SZ / 2) / step, k = b.radius / step;
    const W = f.W * n, i0 = Math.max(0, Math.ceil(cx - k)), i1 = Math.min(W, Math.floor(cx + k)), j0 = Math.max(0, Math.ceil(cz - k)), j1 = Math.min(f.D * n, Math.floor(cz + k));
    if (i0 > i1 || j0 > j1) return;
    const old = b.tool === "smooth" ? f.H.slice() : f.H, unit = clamp(b.strength, 0, 1), N = f.PW * f.PD;
    for (let j = j0; j <= j1; j++) for (let i = i0; i <= i1; i++) {
      const w = falloff(Math.hypot(i - cx, j - cz) / k, b.hardness);
      if (w <= 0) continue;
      if (b.tool === "paint") {
        const q = j * f.PW + i, have = f.P[b.layer * N + q], now = Math.min(255, Math.round(have + (255 - have) * w * unit) || 0), rest = 255 - have;
        for (let l = 0; l < f.L; l++) if (l !== b.layer) f.P[l * N + q] = rest > 0 ? Math.floor((f.P[l * N + q] * (255 - now)) / rest) : 0;
        f.P[b.layer * N + q] = now;
        continue;
      }
      const q = j * (f.W + 1) + i;
      let h = f.H[q];
      if (b.tool === "raise") h += b.strength * w;
      else if (b.tool === "lower") h -= b.strength * w;
      else if (b.tool === "flatten" || b.tool === "set") h += (b.target - h) * unit * w;
      else if (b.tool === "noise") h += b.strength * w * (Math.sin(i * 12.9898 + j * 78.233) * 0.5);
      else if (b.tool === "terrace") { const s = Math.max(0.1, b.step), z = h / s, m = Math.floor(z); let u = z - m; u = u ** 4 * (5 - 4 * u); h += ((m + u) * s - h) * unit * w; }
      else if (b.tool === "smooth") {
        let s = 0, m = 0;
        for (let y = -1; y <= 1; y++) for (let x = -1; x <= 1; x++) if (i + x >= 0 && j + y >= 0 && i + x <= f.W && j + y <= f.D) { s += old[(j + y) * (f.W + 1) + i + x]; m++; }
        h += (s / m - h) * unit * w;
      }
      f.H[q] = h;
    }
    if (b.tool === "paint") this.paint(i0, j0, i1, j1); else this.heights(i0, j0, i1, j1);
  }
}

/** The ring that shows where the brush is, lying on the ground. */
export class Ring extends THREE.LineLoop {
  constructor() {
    const g = new THREE.BufferGeometry();
    g.setAttribute("position", new THREE.BufferAttribute(new Float32Array(97 * 3), 3));
    super(g, new THREE.LineBasicMaterial({ color: 0xf3d9a0, depthTest: false, transparent: true }));
    this.renderOrder = 8; this.frustumCulled = false; this.visible = false;
  }
  lay(ground, at, r) {
    const a = this.geometry.attributes.position, o = ground.node.position;
    for (let i = 0; i < 97; i++) {
      const t = (i / 97) * Math.PI * 2, x = at.x + Math.cos(t) * r, z = at.z + Math.sin(t) * r;
      a.setXYZ(i, o.x + x, o.y + (ground.height(x, z) ?? at.y) + 0.05, o.z + z);
    }
    a.needsUpdate = true;
    this.visible = true;
  }
}
