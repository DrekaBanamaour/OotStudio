# Draws the pictures of the three days' clock and pages (internal/longshot/runtime/art): thin lines drawn by hand, curls
# and grain on dark violet. Needs skia-python, shapely and numpy. python3 tools/menu-art.py
import math, os, numpy as np, skia
from shapely.geometry import Polygon
OUT = os.path.join(os.path.dirname(__file__), '..', 'internal', 'longshot', 'runtime', 'art'); os.makedirs(OUT, exist_ok=True)
rng = np.random.default_rng(11)
LINE, PALE, DEEP, MID, GLOW = '#d6c3f5', '#f4ecff', '#150b24', '#341d57', '#a968ff'
def C(h, a=1.): h = h.lstrip('#'); return skia.Color4f(int(h[:2], 16)/255, int(h[2:4], 16)/255, int(h[4:6], 16)/255, a)
def new(w, h): s = skia.Surface.MakeRaster(skia.ImageInfo.Make(w, h, skia.kRGBA_8888_ColorType, skia.kUnpremul_AlphaType if False else skia.kPremul_AlphaType)); return s, s.getCanvas()
def arr(s): a = s.makeImageSnapshot().toarray(colorType=skia.kRGBA_8888_ColorType).astype(np.float32); a[..., :3] *= a[..., 3:]/255; return a # (its colours times its cover, all through)
def plain(a): a = a.copy(); a[..., :3] *= 255/np.maximum(a[..., 3:], 1e-3); return np.clip(a, 0, 255).astype(np.uint8)
def save(n, a): skia.Image.fromarray(plain(a), colorType=skia.kRGBA_8888_ColorType).save(os.path.join(OUT, n+'.png'), skia.kPNG)
def smooth(n, k): x = rng.normal(size=n+2*k); w = np.hanning(2*k+1); return np.convolve(x, w/w.sum(), 'same')[k:-k]*math.sqrt(k)*.8
def stroke(c, pts, w, col=LINE, a=1., rough=.55, taper=(0, 0)):
    """A pen's line: its width and way waver a little, and it thins at its ends."""
    p = np.array(pts, float); d = np.r_[0, np.cumsum(np.hypot(*np.diff(p, axis=0).T))]; L = d[-1]; n = max(8, int(L/2.2)); t = np.linspace(0, L, n); q = np.stack([np.interp(t, d, p[:, i]) for i in (0, 1)], 1)
    g = np.gradient(q, axis=0); g /= np.maximum(np.hypot(*g.T), 1e-6)[:, None]; nn = np.stack([-g[:, 1], g[:, 0]], 1); off = smooth(n, 9)*rough*.5; ww = w*(1+.30*smooth(n, 5)*rough); 
    for e, k in ((0, taper[0]), (1, taper[1])):
        if k: ww *= np.clip((t if e == 0 else L-t)/k, .05, 1)**.7
    q = q+nn*off[:, None]; A = q+nn*ww[:, None]/2; B = q-nn*ww[:, None]/2; path = skia.Path(); path.addPoly([skia.Point(*map(float, v)) for v in np.r_[A, B[::-1]]], True)
    c.drawPath(path, skia.Paint(AntiAlias=True, Color4f=C(col, a)))
def arc(x, y, r, a, b, n=90): t = np.linspace(a, b, n); return [(x+r*math.cos(v), y-r*math.sin(v)) for v in t]
def curl(x, y, size, dirx=1, diry=-1, turns=1.35):
    """A flourish that runs out of (x, y) and winds into itself."""
    t = np.linspace(0, 1, 70); ang = turns*2*math.pi*t; r = size*(1-t*.86); cx = x+dirx*0; cy = y+diry*size
    return [(cx+dirx*rr*math.sin(a), cy-diry*rr*math.cos(a)) for a, rr in zip(ang, r)]
def leaf(c, x, y, l, ang, w, col=LINE, a=1.):
    p = skia.Path(); ca, sa = math.cos(ang), math.sin(ang); f = lambda u, v: (x+u*ca-v*sa, y+u*sa+v*ca); p.moveTo(*f(0, 0)); p.quadTo(*f(l*.45, -w), *f(l, 0)); p.quadTo(*f(l*.45, w), *f(0, 0)); c.drawPath(p, skia.Paint(AntiAlias=True, Color4f=C(col, a)))
def dia(c, x, y, r, col=LINE, a=1., k=.62): p = skia.Path(); p.addPoly([skia.Point(x, y-r), skia.Point(x+r*k, y), skia.Point(x, y+r), skia.Point(x-r*k, y)], True); c.drawPath(p, skia.Paint(AntiAlias=True, Color4f=C(col, a)))
def fill(c, pts, col, a): p = skia.Path(); p.addPoly([skia.Point(*map(float, v)) for v in pts], True); c.drawPath(p, skia.Paint(AntiAlias=True, Color4f=C(col, a))); return p
def grain(a, k=.16, edge=None):
    """Grain in what is filled, as the ground of the game's own slots has it."""
    n = rng.normal(size=a.shape[:2]); n = (n+np.roll(n, 1, 0)+np.roll(n, 1, 1))/1.73; a[..., :3] *= np.clip(1+k*n, .3, 1.9)[..., None]; a[..., :3] = np.minimum(a[..., :3], a[..., 3:]); return a
def over(a, b): al = b[..., 3:]/255; return b+a*(1-al)
def blur(draw, w, h, r): s, c = new(w, h); p = skia.Paint(ImageFilter=skia.ImageFilters.Blur(r, r)); c.saveLayer(None, p); draw(c); c.restore(); return arr(s)
def shade(a, cx, cy, R, inner, outer):
    """Darker in the middle, lighter to the rim."""
    h, w = a.shape[:2]; y, x = np.mgrid[:h, :w]; d = np.clip(np.hypot((x-cx)/R[0], (y-cy)/R[1]), 0, 1)[..., None]; i = np.array([int(inner[1+2*k:3+2*k], 16) for k in range(3)], float); o = np.array([int(outer[1+2*k:3+2*k], 16) for k in range(3)], float); d = d*d*(3-2*d); a[..., :3] = (i*(1-d)+o*d)*(a[..., 3:]/255); return a

# ---- outlines: soft runs of curve that meet in points, as thorns, horns and crests
def run(p, n=14):
    """A smooth way through points; its ends are left sharp."""
    p = np.array(p, float)
    if len(p) < 3: return [tuple(v) for v in p]
    q = np.vstack([2*p[0]-p[1], p, 2*p[-1]-p[-2]]); out = []
    for i in range(1, len(q)-2):
        for t in np.linspace(0, 1, n, endpoint=False): out.append(tuple(.5*((2*q[i])+(-q[i-1]+q[i+1])*t+(2*q[i-1]-5*q[i]+4*q[i+1]-q[i+2])*t*t+(-q[i-1]+3*q[i]-3*q[i+1]+q[i+2])*t**3)))
    return out+[tuple(p[-1])]
def runs(*l): return [v for r in l for v in run(r)]
def both(right, x=0., y=0.):
    """The right half, from top to foot, and its mirror."""
    return [(x+a, y+b) for a, b in right]+[(x-a, y+b) for a, b in right[::-1]]
def inset(pts, d):
    g = Polygon(pts).buffer(0).buffer(-d, join_style=2, mitre_limit=3); g = max(g.geoms, key=lambda v: v.area) if g.geom_type != 'Polygon' else g; return list(g.exterior.coords)
def body(pts, W, H, mid, R, rim, al, k=.18, deep=DEEP):
    s, c = new(W, H); fill(c, pts, deep, al); return grain(shade(arr(s), mid[0], mid[1], R, deep, rim), k)
def edge(c, pts, line, w=5, d=11, thin=2.2): stroke(c, list(pts)+[pts[0]], w, line, 1, .6); q = inset(pts, d); stroke(c, q, thin, line, .55, .5)
def glowing(W, H, draw, col, r, k):
    a = blur(draw, W, H, r); rgb = np.array([int(col[1+2*i:3+2*i], 16) for i in range(3)], float); a[..., :3] = rgb*(a[..., 3:]/255); return a*k

# ---- the clock: a dial with a sun's thorns, horns to its sides, the day on a crest before it
def clock(name, line, pale, rim, glow):
    W, H, X, Y, R = 1400, 440, 700, 342, 222
    th = np.linspace(math.pi*1.035, -math.pi*.035, 420); r = R+12+34*(1-np.abs(np.sin(6*th)))**2.3*(np.sin(th).clip(0, 1)**.25); dial = [(X+a*math.cos(t), Y-a*math.sin(t)) for a, t in zip(r, th)]+run([(X+R+12, Y+10), (X+120, Y+34), (X, Y+40), (X-120, Y+34), (X-R-12, Y+10)])
    def horn(k): f = lambda l: [(X+k*a, Y+b) for a, b in l]; return runs(f([(R-16, -78), (R+96, -70), (R+206, -92), (R+306, -176)]), f([(R+306, -176), (R+300, -96), (R+262, -50)]), f([(R+262, -50), (R+300, -48), (R+346, -74)]), f([(R+346, -74), (R+308, -6), (R+190, 30), (R+60, 34), (R-16, 24)]))
    crest = both(runs([(0, -84), (22, -100), (58, -104), (112, -140)], [(112, -140), (108, -98), (122, -66)], [(122, -66), (146, -62), (170, -74)], [(170, -74), (152, -28), (108, 2), (54, 32), (0, 84)]), X, Y)
    a = np.zeros((H, W, 4), np.float32)
    for q in (horn(-1), horn(1)): a = over(a, body(q, W, H, (X, Y), (R+330, 190), rim, .88))
    def sides(c):
        for k in (-1, 1): edge(c, horn(k), line, 5, 10)
        for k in (-1, 1): stroke(c, curl(X+k*(R+120), Y-94, 12, k, -1), 3, line, .9); leaf(c, X+k*(R+64), Y-84, 40, -.55 if k > 0 else math.pi+.55, 5, line, .9); leaf(c, X+k*(R+214), Y-106, 34, -1.3 if k > 0 else math.pi+1.3, 4.5, line, .8)
    def lines(c):
        edge(c, dial, line, 5.4, 12); stroke(c, arc(X, Y, R-58, math.pi*.985, math.pi*.015, 200), 2.6, line, .75)
        for k in range(1, 12):
            t = math.pi*k/12; u, v = math.cos(t), math.sin(t); mid = k % 3 == 0; leaf(c, X+u*(R-52), Y-v*(R-52), 32 if mid else 17, -t, 5.5 if mid else 3.4, pale if mid else line, 1 if mid else .8)
    a = over(glowing(W, H, sides, glow, 9, .55), a); s, c = new(W, H); sides(c); a = over(a, arr(s)); a = over(a, glowing(W, H, lines, glow, 9, .55)); a = over(a, body(dial, W, H, (X, Y+10), (R+50, R+44), rim, 1)); s, c = new(W, H); lines(c); a = over(a, arr(s))
    def plate(c): edge(c, crest, pale, 5.6, 12)
    a = over(a, glowing(W, H, plate, glow, 12, .7)); a = over(a, body(crest, W, H, (X, Y-24), (165, 110), rim, 1)); s, c = new(W, H); plate(c)
    for k in (-1, 1): stroke(c, curl(X+k*96, Y-84, 12, -k, 1), 3, line); leaf(c, X+k*124, Y-46, 24, .3 if k > 0 else math.pi-.3, 5, line)
    dia(c, X, Y+62, 10, pale); save(name, over(a, arr(s)))
clock('clock', LINE, PALE, '#50308a', GLOW); clock('clock-late', '#ffb3b8', '#ffe9e6', '#7a2040', '#ff4060')

def sun():
    W = 168; s, c = new(W, W); X = W/2
    for k in range(12):
        a = k*math.pi/6; l = 76 if k % 2 == 0 else 62; leaf(c, X+40*math.cos(a), X+40*math.sin(a), l-40, a+.16, 11, '#f2a33c'); leaf(c, X+40*math.cos(a), X+40*math.sin(a), l-44, a+.16, 5, '#ffdf8a')
    c.drawCircle(X, X, 44, skia.Paint(AntiAlias=True, Color4f=C('#6b2f12'))); c.drawCircle(X, X, 40, skia.Paint(AntiAlias=True, Shader=skia.GradientShader.MakeRadial((X-12, X-14), 60, [C('#fff3bd').toColor(), C('#ffc44a').toColor(), C('#e07a22').toColor()], [0, .55, 1])))
    stroke(c, arc(X, X, 31, 0, 6.28, 90), 2, '#a5501a', .7); stroke(c, curl(X, X+17, 15, 1, -1, 1.2), 3, '#a5501a', .8); return arr(s)
def moon():
    W = 168; s, c = new(W, W); X = W/2; p = skia.Path(); p.addCircle(X, X, 50); q = skia.Path(); q.addCircle(X+27, X-9, 43); m = skia.Op(p, q, skia.PathOp.kDifference_PathOp)
    c.drawPath(m, skia.Paint(AntiAlias=True, Shader=skia.GradientShader.MakeLinear([(20, 20), (110, 140)], [C('#ffffff').toColor(), C('#b9c6f2').toColor()]))); c.drawPath(m, skia.Paint(AntiAlias=True, Style=skia.Paint.kStroke_Style, StrokeWidth=3, Color4f=C('#3a3566')))
    for x, y, r in ((X+26, X-20, 9), (X+40, X+14, 6), (X+12, X+8, 5)): dia(c, x, y, r, '#f6f2ff', 1, .45); dia(c, x, y, r*.55, '#f6f2ff', 1, 1.8)
    return arr(s)
def halo(a, col, r): s, c = new(a.shape[1], a.shape[0]); im = skia.Image.fromarray(plain(a), colorType=skia.kRGBA_8888_ColorType); c.drawImage(im, 0, 0, skia.SamplingOptions(), skia.Paint(ImageFilter=skia.ImageFilters.Blur(r, r), ColorFilter=skia.ColorFilters.Blend(C(col).toColor(), skia.BlendMode.kSrcIn))); return over(arr(s)*.8, a)
save('sun', halo(sun(), '#ffb347', 9)); save('moon', halo(moon(), '#9db4ff', 9))

# ---- slots: round, and thorned at their corners
W = 320; X = 160
def thorned(r0, tip, small): t = np.linspace(0, 2*math.pi, 480, endpoint=False); q = (np.abs(np.cos(t))**3.1+np.abs(np.sin(t))**3.1)**(-1/3.1); r = r0*q+tip*(1-np.abs(np.cos(2*t)))**5+small*(1-np.abs(np.sin(2*t)))**9; return [(X+a*math.cos(v), X+a*math.sin(v)) for a, v in zip(r, t)]
sl = thorned(104, 21, 9); save('slot', body(sl, W, W, (X, X), (142, 142), '#4a2c7c', .95, .2, '#150b24'))
def slotline(c, col, w=4.6):
    edge(c, sl, col, w, 11, 2)
    for kx, ky in ((-1, -1), (1, 1)): stroke(c, curl(X+kx*72, X+ky*82, 11, kx, -ky), 2.8, col); leaf(c, X+kx*56, X+ky*90, 24, 0 if kx < 0 else math.pi, 4, col, .9)
s, c = new(W, W); slotline(c, LINE); save('slot-line', arr(s))
a = glowing(W, W, lambda c: fill(c, sl, '#ffffff', 1), '#b87bff', 11, 1.); s, c = new(W, W); fill(c, inset(sl, 5), '#000000', 1); a = a*(1-arr(s)[..., 3:]/255); s, c = new(W, W); slotline(c, '#ffffff', 7); save('slot-lit', over(a, arr(s)))
# a mask nobody has found yet
W = 300; s, c = new(W, W); m = skia.Path(); m.moveTo(150, 62); m.cubicTo(208, 62, 228, 100, 222, 142); m.cubicTo(216, 190, 184, 236, 150, 240); m.cubicTo(116, 236, 84, 190, 78, 142); m.cubicTo(72, 100, 92, 62, 150, 62)
c.drawPath(m, skia.Paint(AntiAlias=True, Color4f=C('#5d3f8c', .55)))
for sx in (-1, 1):
    e = skia.Path(); e.moveTo(150+sx*14, 138); e.quadTo(150+sx*36, 112, 150+sx*58, 126); e.quadTo(150+sx*42, 150, 150+sx*14, 138); c.drawPath(e, skia.Paint(AntiAlias=True, Color4f=C(DEEP, .95)))
e = skia.Path(); e.moveTo(122, 194); e.quadTo(150, 212, 178, 194); e.quadTo(150, 202, 122, 194); c.drawPath(e, skia.Paint(AntiAlias=True, Color4f=C(DEEP, .95)))
bz = lambda a, b, d, e: [tuple((1-t)**3*a[i]+3*(1-t)**2*t*b[i]+3*(1-t)*t*t*d[i]+t**3*e[i] for i in (0, 1)) for t in np.linspace(0, 1, 30)]
pts = bz((150, 62), (208, 62), (228, 100), (222, 142))+bz((222, 142), (216, 190), (184, 236), (150, 240)); pts += [(300-x, y) for x, y in pts[::-1]]; stroke(c, pts, 3.4, '#8f6cc4', .9); save('mask', arr(s))

# ---- lines, corners, panels, rows
def rule(n, W, H, col, mid=True):
    s, c = new(W, H); X, Y = W/2, H/2
    for k in (-1, 1):
        stroke(c, [(X+k*(34 if mid else 0), Y), (X+k*(W/2-64), Y)], 4, col, 1, .6, (20, 0)); stroke(c, curl(X+k*(W/2-64), Y, 17, k, -1), 3.6, col); stroke(c, curl(X+k*(W/2-70), Y, 10, k, 1), 3, col, .9); leaf(c, X+k*(W/2-120), Y, 34, -.5 if k > 0 else math.pi+.5, 5, col, .9)
    if mid: dia(c, X, Y, 18, col); dia(c, X-26, Y, 8, col, .9); dia(c, X+26, Y, 8, col, .9)
    save(n, arr(s))
rule('rule', 1200, 80, LINE); rule('rule-short', 620, 72, LINE); rule('rule-late', 1200, 80, '#ff9aa4')
# the plaque the chosen one is told on: a crest at its head and foot, thorns at its shoulders
def plaque(n, W, H):
    w, h = W/2, H/2
    q = runs([(0, 12), (20, 46), (70, 58), (w-150, 48), (w-78, 44), (w-14, 10)], [(w-14, 10), (w-46, 78), (w-50, 140)], [(w-50, 140), (w-34, 146), (w-12, 138)], [(w-12, 138), (w-42, 200), (w-48, h*.72), (w-42, h)]); q = q+[(a, H-b) for a, b in q[::-1]]; pts = both(q, w, 0); a = body(pts, W, H, (w, h*.9), (W*.56, H*.56), '#40256e', .93, .14, '#150b26')
    s, c = new(W, H); edge(c, pts, LINE, 5, 13, 2.2)
    for sx, sy in ((1, 1), (-1, 1), (1, -1), (-1, -1)):
        x, y = (lambda v: w+sx*v), (lambda v: v if sy > 0 else H-v)
        stroke(c, [(x(u), y(v)) for u, v in run([(w-86, 92), (w-170, 84), (w-250, 92)])], 3.2, LINE, .9, .5, (0, 50)); stroke(c, [(x(u), y(v)) for u, v in run([(w-86, 92), (w-92, 170), (w-86, 250)])], 3.2, LINE, .9, .5, (0, 50)); stroke(c, curl(x(w-88), y(94), 20, -sx, sy), 3.6, LINE); leaf(c, x(w-150), y(88), 36, (.5 if sy > 0 else -.5) if sx < 0 else math.pi-(.5 if sy > 0 else -.5), 6, LINE, .9); leaf(c, x(w-90), y(160), 36, (1.15 if sy > 0 else -1.15) if sx < 0 else math.pi-(1.15 if sy > 0 else -1.15), 6, LINE, .9)
    for y, k in ((84, 1), (H-84, -1)): dia(c, w, y, 13, PALE); stroke(c, curl(w-20, y, 12, -1, -k), 3, LINE); stroke(c, curl(w+20, y, 12, 1, -k), 3, LINE)
    save(n, over(a, arr(s)))
plaque('panel', 800, 960)
# a name's ribbon: a thorn at its head, and it runs out to a point
def ribbon(n, W, H, rim, al, line, w, glow):
    m = H/2; q = runs([(8, m), (34, m-22), (62, 16), (150, 10), (W*.45, 15), (W-170, 9), (W-96, 14), (W-10, m-4)], [(W-10, m-4), (W-60, m+4), (W-84, H-14)], [(W-84, H-14), (W-170, H-10), (W*.5, H-15), (150, H-9), (64, H-16), (34, m+22), (8, m)]); a = body(q, W, H, (W/2, m), (W*.52, H*.8), rim, al, .14); s, c = new(W, H); edge(c, q, line, w, 8, 1.6); stroke(c, curl(50, m+2, 11, -1, -1), 2.8, line)
    b = over(a, arr(s)); save(n, over(glowing(W, H, lambda c: fill(c, q, '#ffffff', 1), glow, 6, .9), b) if glow else b)
ribbon('row', 640, 92, '#3a2266', .86, LINE, 2.8, None); ribbon('row-lit', 640, 92, '#8450d0', .96, '#ffffff', 4.4, '#b87bff')
# three days as the sky goes: each day a swell of light, each night a hollow with stars in it
def sky(n, W, H):
    y, x = np.mgrid[:H, :W]; ph = x/W*6*math.pi; top = H*.52-np.sin(ph)*H*.34; d = (np.sin(ph)*.5+.5); al = np.clip((y-top)/3+.5, 0, 1); day = np.array([142, 98, 200.]); nt = np.array([30, 24, 62.]); col = nt+(day-nt)*(d**.8)[..., None]; k = (1-.45*(y/H))[..., None]; f = .80*np.clip((x)/26, 0, 1)*np.clip((W-x)/26, 0, 1); a = np.zeros((H, W, 4), np.float32); back = np.array([22, 14, 42.]); m = al[..., None]; a[..., :3] = back*(1-m)+col*k*m; a[..., 3] = 255; a *= f[..., None]; a = grain(a, .12); s, c = new(W, H)
    stroke(c, [(v, H*.52-math.sin(v/W*6*math.pi)*H*.34) for v in np.linspace(14, W-14, 300)], 2.6, LINE, .8, .5, (30, 30))
    for i in range(34):
        u = (rng.integers(0, 3)*2+1.08+rng.random()*.84)/6; dia(c, u*W, rng.random()*H*.5+5, 2.2+3.2*rng.random(), '#e9defF', .85, .5)
    for i in (1, 2): dia(c, W*i/3, H/2, 9, LINE, .9)
    save(n, over(a, arr(s)))
sky('band', 1240, 88)
print({f: os.path.getsize(os.path.join(OUT, f)) for f in sorted(os.listdir(OUT))})
