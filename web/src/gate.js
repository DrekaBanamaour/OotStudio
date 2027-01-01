// A browser asks one address for six things at a time at most. Models and textures, by the hundred in a large area, get
// three of those between them, so that a change and the word of it never wait behind them.
const MOST = 3, wait = [];
let busy = 0;
export async function gate(f) {
  if (busy >= MOST) await new Promise((go) => wait.push(go)); else busy++;
  try { return await f(); } finally { const next = wait.shift(); if (next) next(); else busy--; }
}
const HEAVY = /^\/(catalog|tex|project\/(meshes|textures|terrain|files)|api\/(shape|colliders|pattern))[/?]/, real = window.fetch.bind(window);
window.fetch = (u, o) => {
  const a = new URL(u instanceof Request ? u.url : u, location.href);
  if (a.origin !== location.origin || !HEAVY.test(a.pathname + (a.search || "/")) || (o?.method ?? "GET") !== "GET") return real(u, o);
  return gate(async () => { const r = await real(u, o), b = await r.arrayBuffer(); return new Response(b, { status: r.status, statusText: r.statusText, headers: r.headers }); });
};
/** A picture, in its turn. */
export const picture = (u) => gate(() => new Promise((ok, no) => { const i = new Image(); i.onload = () => ok(i); i.onerror = () => no(new Error(u)); i.src = u; }));
