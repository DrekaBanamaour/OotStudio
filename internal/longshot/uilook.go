package longshot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
)

// The game's menus and HUD in other colours. Each layout (.buil) keeps its colours in one list of four floats each; most
// of its pictures are plain masks those colours are put on. The few pictures that have colours of their own (wood,
// parchment) have their colours' order changed in the texture's head, which turns their hue and touches no pixel.
// A mod carries the changes as asset patches: the places and the new bytes, nothing of the game's.

// edits are the changes of a file in place: where, and the new bytes, in the file's order.
type edit struct {
	at int
	to []byte
}

func varint(b []byte, n uint64) []byte {
	for n >= 0x80 {
		b, n = append(b, byte(n)|0x80), n>>7
	}
	return append(b, byte(n))
}

// assetPatch writes Longshot's LSPATCH of edits in place: the file's own bytes are copied, the new ones added. (The
// format: game/crates/content/src/binpatch.rs.)
func assetPatch(orig []byte, ed []edit) []byte {
	res := bytes.Clone(orig)
	var ops, added []byte
	pos, last, pending := 0, 0, 0
	same := func(to int) {
		if to > pos {
			ops = varint(varint(varint(ops, uint64(pending)), uint64(to-pos)), uint64(pos-last)*2)
			last, pending, pos = to, 0, to
		}
	}
	for _, e := range ed {
		if e.at < pos || e.at+len(e.to) > len(orig) {
			continue
		}
		same(e.at)
		copy(res[e.at:], e.to)
		added = append(added, e.to...)
		pending += len(e.to)
		pos = e.at + len(e.to)
	}
	same(len(orig))
	if pending > 0 {
		ops = varint(varint(ops, uint64(pending)), 0)
	}
	frame, le := windowed(append(append(varint(nil, uint64(len(ops))), ops...), added...)), binary.LittleEndian
	out := le.AppendUint32([]byte("LSPATCH\x00"), 1)
	out = le.AppendUint64(le.AppendUint64(out, uint64(len(orig))), uint64(len(res)))
	a, b := sha256.Sum256(orig), sha256.Sum256(res)
	out = append(append(out, a[:]...), b[:]...)
	return append(le.AppendUint64(out, uint64(len(frame))), frame...)
}

// windowed is a zstd frame of raw blocks that asks its reader to keep 8 MiB, the most Longshot's does for a patch: one of
// a single segment (phive.Frame) asks for all it holds, and a patch with a large picture in it would be refused.
func windowed(b []byte) []byte {
	le := binary.LittleEndian
	out := append(le.AppendUint32(nil, 0xFD2FB528), 0x80, 13<<3) // (its size in four bytes; a window of 2^(10+13))
	out = le.AppendUint32(out, uint32(len(b)))
	for {
		n := min(len(b), 128<<10)
		h := uint32(n) << 3
		if n == len(b) {
			h |= 1
		}
		out = append(append(out, byte(h), byte(h>>8), byte(h>>16)), b[:n]...)
		if b = b[n:]; len(b) == 0 {
			return out
		}
	}
}

// keeps are the layouts whose colours mean something: hearts, magic, air, the map's marks.
var keeps = []string{"PaHeart", "PaMpGauge", "PaDiveGauge", "PaDataFileHeart", "PaCollectHeart", "HorseGauge", "PaHorse", "GameOver", "PaAgonyStone", "PaMapIcon", "PaNumDisplayBottle"}

// partOf is the colour of the part a layout or a picture belongs to, "" when it stays as it is.
func partOf(s string, u *core.UILook) string {
	for _, g := range []struct {
		color string
		names []string
	}{
		{"", []string{"PaShortCutSlide", "PaMapIcon", "PaSystemController", "PaController"}},
		{u.Maps, []string{"MapMenu_", "PaMap", "PaDungeonMap", "LocalMapPaper_", "LocalMapPic_", "MapTexWorldAll_", "FacilityIconNoise_"}},
		{u.Ocarina, []string{"Ocarina", "PaOcarina", "PaGuideKeyOcarina"}},
		{u.Messages, []string{"Message", "PaMessage", "Balloon", "PaBalloon", "ActionGuide", "PaActionGuide", "PaShopBuy", "ShopBuy", "PaActorInfo", "PaTutorial", "SimpleInfo", "PickUpWin", "PaEnemyTips", "SystemActionGuide"}},
		{u.Menus, []string{"PlusMenu_", "Menu", "PaMenu", "PaItemMenu", "PaItemBtn", "PaEquipment", "PaCollect", "System", "PaSystem", "PaOption", "PaCommonBtn", "PaDataFile", "PaScrollBar", "PaSlideList", "PaNumberArrow", "ImportantMenu", "PaImportant", "ChallengeMenu", "PaChallenge", "PaReplaceIcon", "PaSortPage", "AmiiboWindow", "Title", "PaNextAction", "CtrlGuide_", "PaRole", "PaStaff_", "ZeldaNotes", "PaZeldaNotes"}},
	} {
		if starts(s, g.names) {
			return g.color
		}
	}
	return u.HUD
}

// painted are the pictures with colours of their own that are a part's ground: wood, parchment.
var painted = []string{"ActionGuideBase_02", "MenuBg", "MenuHeader_00", "MenuOpenBg_", "OcarinaBgLarge_", "SystemBg_", "SystemCaptionBg_", "SystemHeader_", "SystemMenuBg_", "FacilityIconNoise_", "LocalMapPaper_", "LocalMapPic_", "MapTexWorldAll_"}

func starts(s string, l []string) bool {
	for _, p := range l {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// dye is one of the menus' colours in the look's: the browns, golds and creams turn; black, white and the colours that
// say something (red, green, blue) stay.
func dye(c [3]float64, color string, u *core.UILook) [3]float64 {
	h, s, l := hsl(c)
	red := h < 12 || h > 345
	if s < 0.08 || h > 70 && !red || red && l > 0.25 {
		return c
	}
	H, S, _ := hsl(tone(color))
	if l > 0.75 { // (words)
		if u.Text != "" {
			t := tone(u.Text)
			return t
		}
		return rgb(H, math.Min(1, 0.35+0.5*S), math.Min(0.96, l))
	}
	k := 0.045 * math.Max(0, 1-l/0.25) // (a dark blue or purple looks darker than a dark brown)
	return rgb(H, math.Min(1, 0.35*s+0.65*S), math.Min(1, (l+k)*(1+u.Light)))
}

func tone(hex string) [3]float64 {
	v, err := geom.Color(hex)
	if err != nil {
		return [3]float64{0.3, 0.1, 0.5}
	}
	return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
}

func hsl(c [3]float64) (h, s, l float64) {
	hi, lo := math.Max(c[0], math.Max(c[1], c[2])), math.Min(c[0], math.Min(c[1], c[2]))
	l = (hi + lo) / 2
	d := hi - lo
	if d < 1e-6 {
		return 0, 0, l
	}
	s = d / math.Max(1e-6, 1-math.Abs(2*l-1))
	switch hi {
	case c[0]:
		h = math.Mod((c[1]-c[2])/d+6, 6)
	case c[1]:
		h = (c[2]-c[0])/d + 2
	default:
		h = (c[0]-c[1])/d + 4
	}
	return h * 60, math.Min(1, s), l
}

func rgb(h, s, l float64) [3]float64 {
	a := s * math.Min(l, 1-l)
	f := func(n float64) float64 {
		k := math.Mod(n+h/30, 12)
		return l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
	}
	return [3]float64{f(0), f(8), f(4)}
}

// order is how a brown picture's red, green and blue are read to come out nearest to a hue (2 red, 3 green, 4 blue).
func order(hue float64) [3]byte {
	best, far := [3]byte{2, 3, 4}, 999.0
	for h, o := range map[float64][3]byte{32: {2, 3, 4}, 88: {3, 2, 4}, 152: {4, 2, 3}, 208: {4, 3, 2}, 272: {3, 4, 2}, 328: {2, 4, 3}} {
		if d := math.Abs(math.Mod(hue-h+540, 360) - 180); d < far {
			best, far = o, d
		}
	}
	return best
}

// layoutEdits are the changes to a layout archive: the look's colours, and the title's logo taken out.
func layoutEdits(b []byte, u *core.UILook, noLogo bool) (ed []edit, n int) {
	le := binary.LittleEndian
	if len(b) < 0x20 || string(b[:4]) != "SARC" {
		return nil, 0
	}
	at, data := int(le.Uint16(b[4:])), int(le.Uint32(b[12:]))
	if at+12 > len(b) || data > len(b) {
		return nil, 0
	}
	count := int(le.Uint16(b[at+6:]))
	names := at + 12 + 16*count + 8
	nb := bytes.Clone(b)
	if noLogo {
		hideLogo(nb)
	}
	for i := 0; i < count && at+28+16*i <= len(b); i++ {
		e := b[at+12+16*i:]
		from, to, nm := data+int(le.Uint32(e[8:])), data+int(le.Uint32(e[12:])), names+int(le.Uint32(e[4:])&0xffffff)*4
		if from > to || to > len(b) || to-from < 0x320 || nm >= len(b) {
			continue
		}
		name, _, _ := bytes.Cut(b[nm:min(nm+80, len(b))], []byte{0})
		d := nb[from:to]
		if u == nil || string(d[:4]) != "BFFH" || starts(string(name), keeps) {
			continue
		}
		color := partOf(string(name), u)
		if color == "" {
			continue
		}
		p, k := le.Uint64(d[0x2c0:]), uint64(le.Uint32(d[0x2c8:]))
		if le.Uint32(d[0x2cc:]) != 16 || k > 4096 || p > uint64(len(d)) || uint64(len(d))-p < 16*k {
			continue
		}
		for j := uint64(0); j < k; j++ {
			q := d[p+16*j:]
			c := [3]float64{}
			for x := range c {
				c[x] = float64(math.Float32frombits(le.Uint32(q[4*x:])))
			}
			if o := dye(c, color, u); o != c {
				for x := range o {
					le.PutUint32(q[4*x:], math.Float32bits(float32(o[x])))
				}
				n++
			}
		}
	}
	return differ(b, nb), n
}

// differ lists where two files of one length are not the same.
func differ(a, b []byte) (ed []edit) {
	for i := 0; i < len(a); i++ {
		if a[i] == b[i] {
			continue
		}
		j := i + 1
		for j < len(a) && (a[j] != b[j] || j+8 < len(a) && !bytes.Equal(a[j:j+8], b[j:j+8])) {
			j++
		}
		ed = append(ed, edit{i, bytes.Clone(b[i:j])})
		i = j
	}
	return
}

// pictureEdits are the changes to a texture file's heads: how the pictures' colours are read.
func pictureEdits(b []byte, u *core.UILook) (ed []edit) {
	le, n := binary.LittleEndian, uint64(len(b))
	if u == nil || n < 0x48 || string(b[:4]) != "BNTX" {
		return nil
	}
	tab := le.Uint64(b[0x28:])
	for i := uint64(0); i < uint64(le.Uint32(b[0x24:])) && tab+8*i+8 <= n; i++ {
		t := le.Uint64(b[tab+8*i:])
		if t > n-0xA0 || string(b[t:t+4]) != "BRTI" {
			return nil
		}
		nm := le.Uint64(b[t+0x60:])
		if nm > n-2 || nm+2+uint64(le.Uint16(b[nm:])) > n {
			return nil
		}
		s := string(b[nm+2 : nm+2+uint64(le.Uint16(b[nm:]))])
		if string(b[t+0x58:t+0x5C]) == "\x02\x03\x04\x05" && starts(s, painted) {
			if c := partOf(s, u); c != "" {
				h, _, _ := hsl(tone(c))
				if o := order(h); o != [3]byte{2, 3, 4} {
					ed = append(ed, edit{int(t + 0x58), o[:]})
				}
			}
		}
	}
	return
}

// uiFiles are the asset patches of the game's layouts, by their path in the mod.
func (a *Adapter) uiFiles(ctx context.Context, u *core.UILook, noLogo bool, w *world) (map[string][]byte, error) {
	navi := ""
	if u != nil && !u.Off {
		navi = u.Navi
	}
	if u.Any() {
		x := *u
		x.Navi, u = "", &x
	} else {
		u = nil
	}
	out := map[string][]byte{}
	x, err := a.GameIndex()
	if err != nil {
		return nil, err
	}
	for _, f := range x.Files {
		if n, ok := strings.CutSuffix(f.Name, ".Nin_Ounce_NVN2.vsetb.byml.zs"); navi != "" && ok || navi != "" && strings.HasPrefix(f.Name, "Model/Npc_Navi.") {
			n, model := strings.CutPrefix(strings.TrimSuffix(n, ".bfres.zs"), "Model/")
			if model && !naviModels[n] || !model && !naviFiles[strings.TrimPrefix(n, "Effect/")] {
				continue
			}
			key := sha256.Sum256([]byte("navi5 " + f.Name + " " + navi))
			p, err := a.patched(ctx, f.Name, key, func(b []byte) ([]edit, error) {
				ed := []edit(nil)
				if model {
					ed = modelEdits(b, navi, n == "Npc_Navi.anim")
				} else {
					var err error
					if ed, err = naviEdits(b, navi); err != nil {
						return nil, core.Errf("engine_failed", "%s: %v", path.Base(f.Name), err)
					}
				}
				if len(ed) == 0 {
					return nil, core.Errf("engine_failed", "Navi's glow is not in %s as the studio knows it", path.Base(f.Name))
				}
				return ed, nil
			})
			if err != nil {
				return nil, err
			}
			out["romfs/"+f.Name+".lspatch"] = p
			continue
		}
		rest, ok := strings.CutPrefix(f.Name, "UI/Layout2Archive/")
		lay, pic := strings.HasSuffix(rest, ".blarc.zs"), strings.HasSuffix(rest, ".bntx.zs")
		title := strings.HasPrefix(rest, "Title.")
		if !ok || !lay && !pic || u == nil && !(title && lay && noLogo) && !(w != nil && strings.HasPrefix(rest, worldFile)) || pic && title {
			continue
		}
		own := w
		if !strings.HasPrefix(rest, worldFile) {
			own = nil
		}
		key := sha256.Sum256([]byte(fmt.Sprintf("6 %s %s %v", f.Name, js(u), title && noLogo)))
		if pic { // (only the order of the colours matters)
			l := []any{}
			if u != nil {
				for _, c := range []string{u.Menus, u.Messages, u.Ocarina, u.Maps} {
					h, _, _ := hsl(tone(c))
					l = append(l, c != "", order(h))
				}
			}
			key = sha256.Sum256([]byte(fmt.Sprintf("6 %s %v", f.Name, l)))
		}
		if own != nil {
			key = sha256.Sum256(append(key[:], own.key(pic)...))
		}
		p, err := a.patched(ctx, f.Name, key, func(b []byte) ([]edit, error) {
			if pic {
				if own != nil {
					return own.picture(b, pictureEdits(b, u))
				}
				return pictureEdits(b, u), nil
			}
			if own != nil {
				nb := bytes.Clone(b)
				if err := own.places(nb); err != nil {
					return nil, err
				}
				if u != nil {
					ed, _ := layoutEdits(nb, u, false)
					for _, e := range ed {
						copy(nb[e.at:], e.to)
					}
				}
				return differ(b, nb), nil
			}
			ed, _ := layoutEdits(b, u, title && noLogo)
			if title && noLogo && len(ed) == 0 {
				return nil, core.Errf("engine_failed", "the title screen's layout is not as the studio knows it")
			}
			return ed, nil
		})
		if err != nil {
			return nil, err
		}
		if len(p) > 0 {
			out["romfs/"+f.Name+".lspatch"] = p
		}
	}
	return out, nil
}

// patched is the asset patch of a game file, kept by its key; empty when nothing of it changes.
func (a *Adapter) patched(ctx context.Context, name string, key [32]byte, make func([]byte) ([]edit, error)) ([]byte, error) {
	keep := filepath.Join(a.cacheDir(), "ui-"+hex.EncodeToString(key[:8])+".lspatch")
	if b, err := os.ReadFile(keep); err == nil {
		return b, nil
	}
	got, bad := a.Extract(ctx, name)
	b := got[name]
	if b == nil {
		return nil, core.Errf("engine_failed", "%s could not be read: %v", path.Base(name), bad[name])
	}
	ed, err := make(b)
	if err != nil {
		return nil, err
	}
	p := []byte{}
	if len(ed) > 0 {
		p = assetPatch(b, ed)
	}
	if os.MkdirAll(a.cacheDir(), 0o755) == nil && os.WriteFile(keep+".new", p, 0o644) == nil {
		_ = os.Rename(keep+".new", keep)
	}
	return p, nil
}

func sortEdits(ed []edit) { slices.SortFunc(ed, func(a, b edit) int { return a.at - b.at }) }
