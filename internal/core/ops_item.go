package core

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ootstudio/internal/geom"
)

// Inventory is what Link has when a playtest starts. It is no part of an exported mod.
type Inventory struct {
	Items   map[string]int `json:"items,omitempty"` // by name, an item of the project's own by my:<id>; 0 takes it from him
	Life    int            `json:"life,omitempty"`  // quarter hearts; 0 leaves it
	MaxLife int            `json:"maxLife,omitempty"`
	Rupees  *int           `json:"rupees,omitempty"`
}

// Item is an item of the project's own: a copy of one of the game's with its own name, text and picture.
type Item struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	GetMessage  string `json:"getMessage,omitempty"`
	From        string `json:"from"`           // the game's item it behaves as
	Icon        string `json:"icon,omitempty"` // project-relative .png
	OwnSlot     bool   `json:"ownSlot"`        // a shortcut row of its own, else it shares the slot of the one it copies

	Kind     string  `json:"kind,omitempty"`     // of ItemKinds; empty: item
	Replaces bool    `json:"replaces,omitempty"` // it takes the place of the one it copies, in the whole game
	Mesh     string  `json:"mesh,omitempty"`     // a model of the project's, in place of the copied one's
	Fit      *Fit    `json:"fit,omitempty"`      // how that model sits where the copied one's was
	Texture  string  `json:"texture,omitempty"`  // project-relative .png on it
	Color    string  `json:"color,omitempty"`    // #rrggbb, with no texture
	Powers   *Powers `json:"powers,omitempty"`   // while Link has it on
}

// Fit places a model: sized, then turned, then moved.
type Fit struct {
	Position Vec3 `json:"position"`
	Rotation Vec3 `json:"rotation"`
	Scale    Vec3 `json:"scale"`
}

// Powers are what a piece of equipment does while Link has it on. 0 leaves a thing as it is.
type Powers struct {
	Attack  float64 `json:"attack,omitempty"`  // times the harm he does
	Defence float64 `json:"defence,omitempty"` // divides the harm done to him
	Speed   float64 `json:"speed,omitempty"`   // times his speed
	Regen   float64 `json:"regen,omitempty"`   // quarter hearts given back a minute
}

// ItemKinds are the kinds of things Link can have, with the game's own ones a new one can be made from. Masks and boots
// stand in for one of the game's: it lets Link wear no others.
var ItemKinds = []ItemKind{
	{"item", "Item", false, nil},
	{"sword", "Sword", false, []string{"Weapon_Sword_Kokiri", "Weapon_Sword_Master", "Weapon_Sword_Giant", "Weapon_Sword_Biggoron"}},
	{"shield", "Shield", false, []string{"Weapon_Shield_Deku", "Weapon_Shield_Hylian", "Weapon_Shield_Mirror"}},
	{"tunic", "Tunic", false, []string{"Armor_Adult_Goron", "Armor_Adult_Zora"}},
	{"mask", "Mask", true, []string{"Armor_Child_Mask_Keaton", "Armor_Child_Mask_Skull", "Armor_Child_Mask_Spooky", "Armor_Child_Mask_Bunny", "Armor_Child_Mask_Goron", "Armor_Child_Mask_Zora", "Armor_Child_Mask_Gerudo", "Armor_Child_Mask_Truth"}},
	{"boots", "Boots", true, []string{"Armor_Adult_HeavyBoot", "Armor_Adult_HoverBoot"}},
}

// ItemKind is one of them.
type ItemKind struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Replaces bool     `json:"replaces"` // always in place of one of the game's
	From     []string `json:"from"`
}

func itemKind(id string) *ItemKind {
	for i := range ItemKinds {
		if ItemKinds[i].ID == id || id == "" && i == 0 {
			return &ItemKinds[i]
		}
	}
	return nil
}

// Item finds an item by id.
func (p *Project) Item(id string) *Item {
	for _, x := range p.Items {
		if x.ID == id {
			return x
		}
	}
	return nil
}

var itemRe = regexp.MustCompile(`^(my:)?[A-Za-z][A-Za-z0-9_]{0,78}$`)

// itemID is a name as the game's item ids are: a letter, then letters and digits, at most 24.
func itemID(name string) string {
	b := strings.Builder{}
	for _, w := range strings.FieldsFunc(name, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') }) {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	s := strings.TrimLeft(b.String(), "0123456789")
	if s == "" {
		s = "Item"
	}
	return s[:min(len(s), 20)]
}

type itemIn struct {
	Name        *string `json:"name"`
	Description *string `json:"description" doc:"The pause menu's words about it."`
	GetMessage  *string `json:"getMessage" doc:"The line shown when Link gets it; its name when left out."`
	From        *string `json:"from" doc:"The game's item it is a copy of and behaves as, from asset_search type items, such as Item_Boomerang."`
	IconFile    *string `json:"iconFile" doc:"A square PNG on this PC, its picture in the menus; empty: the copied item's."`
	Kind        *string `json:"kind" enum:"item,sword,shield,tunic,mask,boots" doc:"Swords, shields and tunics are added beside the game's in the equipment menu (or take one's place with replaces). Masks and boots always take the place of the one they are made from."`
	Replaces    *bool   `json:"replaces" doc:"It takes the place of the one it copies, everywhere in the game."`
	Mesh        *string `json:"mesh" doc:"An imported model's id (asset_import), in place of the copied one's look; it is fitted to that one's size at first. Empty: the copied look. Not for tunics: cloth moves with Link's body."`
	Fit         *Fit    `json:"fit" doc:"How the model sits: metres, degrees, scale. Grip at the origin for a sword."`
	Refit       bool    `json:"refit" doc:"Fits the model to the copied one's size again."`
	TextureFile *string `json:"textureFile" doc:"A PNG on this PC for its surface; empty: none of its own."`
	Color       *string `json:"color" doc:"#rrggbb for its surface, without a texture; empty: as it was."`
	Powers      *Powers `json:"powers" doc:"While Link has it on: attack and speed multiply, defence divides the harm done to him (each 0.1 to 20, 0 leaves it), regen gives back quarter hearts a minute."`
	fitted      *Fit
	OwnSlot     *bool `json:"ownSlot" doc:"Only in the quick-select list, in a row of its own. false: on the pause menu's page, in the slot of the item it copies, seen while Link does not have that one."`
}

func (in *itemIn) apply(ctx context.Context, c *Call, t *Tx, x *Item) error {
	if in.Name != nil {
		if x.Name = strings.TrimSpace(*in.Name); x.Name == "" || len(x.Name) > 60 {
			return Errf("bad_argument", "an item's name is 1 to 60 characters")
		}
	}
	for _, f := range []struct {
		in *string
		to *string
	}{{in.Description, &x.Description}, {in.GetMessage, &x.GetMessage}} {
		if f.in != nil {
			if *f.to = strings.TrimSpace(*f.in); len(*f.to) > 400 {
				return Errf("bad_argument", "a text is at most 400 characters")
			}
		}
	}
	if in.From != nil {
		if !itemRe.MatchString(*in.From) || strings.HasPrefix(*in.From, "my:") {
			return Errf("bad_argument", "%q is not one of the game's items", *in.From).WithHint("asset_search type items")
		}
		x.From = *in.From
	}
	if in.OwnSlot != nil {
		x.OwnSlot = *in.OwnSlot
	}
	if in.Kind != nil {
		k := itemKind(*in.Kind)
		if k == nil {
			return Errf("bad_argument", "no kind %q", *in.Kind)
		}
		if x.Kind = k.ID; k.From != nil && !has(k.From, x.From) {
			x.From = k.From[0]
		}
	}
	if in.Replaces != nil {
		x.Replaces = *in.Replaces
	}
	k := itemKind(x.Kind)
	if k.From != nil && !has(k.From, x.From) {
		return Errf("bad_argument", "a %s is made from one of %s", k.ID, strings.Join(k.From, ", "))
	}
	x.Replaces = x.Replaces && k.From != nil || k.Replaces
	if x.Replaces {
		for _, o := range t.P.Items {
			if o.ID != x.ID && o.Replaces && o.From == x.From {
				return Errf("conflict", "%s takes the place of %s already", o.Name, x.From)
			}
		}
	}
	if in.Color != nil {
		if *in.Color != "" {
			if _, err := geom.Color(*in.Color); err != nil {
				return Errf("bad_argument", "%v", err)
			}
		}
		x.Color = *in.Color
	}
	if in.Powers != nil {
		for _, v := range []float64{in.Powers.Attack, in.Powers.Defence, in.Powers.Speed} {
			if v != 0 && !(v >= 0.1 && v <= 20) {
				return Errf("bad_argument", "attack, defence and speed are 0.1 to 20, or 0")
			}
		}
		if !(in.Powers.Regen >= 0 && in.Powers.Regen <= 600) {
			return Errf("bad_argument", "regen is 0 to 600 quarter hearts a minute")
		}
		if x.Powers = in.Powers; *in.Powers == (Powers{}) {
			x.Powers = nil
		}
	}
	if in.Mesh != nil {
		if *in.Mesh != "" && t.P.Mesh(*in.Mesh) == nil {
			return Errf("not_found", "no imported model %s", *in.Mesh)
		}
		if *in.Mesh != "" && x.Kind == "tunic" {
			return Errf("bad_argument", "a tunic moves with Link's body: give it a texture or a colour instead of a model")
		}
		in.Refit = in.Refit || *in.Mesh != "" && *in.Mesh != x.Mesh
		if x.Mesh = *in.Mesh; x.Mesh == "" {
			x.Fit = nil
		}
	}
	if in.Fit != nil {
		for _, s := range in.Fit.Scale {
			if !(s >= 0.001 && s <= 1000) {
				return Errf("bad_argument", "a scale is 0.001 to 1000")
			}
		}
		x.Fit = in.Fit
	} else if in.Refit && x.Mesh != "" {
		x.Fit = in.fitted
	}
	if in.TextureFile != nil {
		if *in.TextureFile == "" {
			x.Texture = ""
		} else {
			b, err := os.ReadFile(*in.TextureFile)
			if err != nil {
				return Errf("missing_file", "%v", err)
			}
			if w, h, err := pngSize(b); err != nil || w > 4096 || h > 4096 {
				return Errf("bad_argument", "a texture is a PNG of at most 4096 pixels a side")
			}
			rel := "textures/item-" + strings.ToLower(x.ID) + "-" + NewID("") + ".png"
			if err := os.MkdirAll(filepath.Join(t.s.dir, "textures"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(t.s.dir, filepath.FromSlash(rel)), b, 0o644); err != nil {
				return err
			}
			x.Texture = rel
		}
	}
	if in.IconFile != nil {
		if *in.IconFile == "" {
			x.Icon = ""
			return nil
		}
		b, err := os.ReadFile(*in.IconFile)
		if err != nil {
			return Errf("missing_file", "%v", err)
		}
		w, h, err := pngSize(b)
		if err != nil || w != h || w < 16 || w > 2048 {
			return Errf("bad_argument", "an item's picture is a square PNG of 16 to 2048 pixels")
		}
		rel := "textures/icon-" + strings.ToLower(x.ID) + "-" + NewID("") + ".png"
		if err := os.MkdirAll(filepath.Join(t.s.dir, "textures"), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(t.s.dir, filepath.FromSlash(rel)), b, 0o644); err != nil {
			return err
		}
		x.Icon = rel
	}
	return nil
}

// prefit works out the model's fit before the change is made: the game's model may have to be read out first, and no
// change may wait for that.
func (in *itemIn) prefit(ctx context.Context, c *Call, id string) {
	if (in.Mesh == nil || *in.Mesh == "") && !in.Refit {
		return
	}
	p, _, dir, err := c.S.Copy()
	if err != nil {
		return
	}
	mesh, from := "", ""
	if x := p.Item(id); x != nil {
		mesh, from = x.Mesh, x.From
	}
	if in.Mesh != nil {
		mesh = *in.Mesh
	}
	if in.From != nil {
		from = *in.From
	}
	if a := p.Mesh(mesh); a != nil {
		in.fitted = fitTo(ctx, c, a, from, dir)
	}
}

// fitTo sizes a model as the game's own is, its middle where that one's is.
func fitTo(ctx context.Context, c *Call, a *MeshAsset, from, dir string) *Fit {
	f := &Fit{Scale: Vec3{1, 1, 1}}
	m, err := readMesh(dir, a.File)
	if err != nil {
		return f
	}
	g, err := c.S.Engine.Models(ctx, []string{from}, func(string) {})
	if i := g[from]; err == nil && i.Low != nil && i.High != nil {
		lo, hi := m.Box()
		mine, its := 0.0, 0.0
		for k := range lo {
			mine, its = max(mine, hi[k]-lo[k]), max(its, i.High[k]-i.Low[k])
		}
		if mine > 1e-6 && its > 1e-6 {
			s := its / mine
			for k := range lo {
				f.Scale[k] = math.Round(s*1e5) / 1e5
				f.Position[k] = math.Round(((i.Low[k]+i.High[k])/2-s*(lo[k]+hi[k])/2)*1e4) / 1e4
			}
		}
	}
	return f
}

func init() {
	op("inventory_get", read, "What Link has as a playtest starts, and in a running one how many of each he holds now.", func(ctx context.Context, c *Call, in struct {
		Items []string `json:"items" doc:"Ask the running game about these too."`
	}) (any, error) {
		p, _, _, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		out := map[string]any{"start": p.Inventory, "ownItems": p.Items}
		if l := c.S.Engine.Live(); l != nil && l.Connected() {
			names := append([]string{}, in.Items...)
			for n := range p.Inventory.Items {
				names = append(names, n)
			}
			for _, x := range p.Items {
				names = append(names, "my:"+x.ID)
			}
			sort.Strings(names)
			if v, err := l.Call(ctx, "held", map[string]any{"items": names}); err == nil {
				out["now"] = v
			}
		}
		return out, nil
	})
	op("inventory_set", 0, "Sets what Link has as a playtest starts, and in a running playtest changes it at once. items: a count by the game's name (asset_search type items; my:<id> for one of the project's own); 0 takes it away, -1 stops setting it. Ammunition needs its bag.", func(ctx context.Context, c *Call, in struct {
		Items   map[string]int `json:"items"`
		Life    *int           `json:"life" doc:"Quarter hearts; 0 leaves what the save has."`
		MaxLife *int           `json:"maxLife" doc:"Quarter hearts, 4 to 80 by whole hearts; 0 leaves what the save has."`
		Rupees  *int           `json:"rupees" doc:"-1 leaves what the save has."`
	}) (any, error) {
		v, err := c.S.Edit(c.By, "Change inventory", func(t *Tx) (any, error) {
			v := &t.P.Inventory
			for n, k := range in.Items {
				if !itemRe.MatchString(n) || k < -1 || k > 999 {
					return nil, Errf("bad_argument", "%q with %d: an item's name and -1 to 999", n, k)
				}
				if id, ok := strings.CutPrefix(n, "my:"); ok && k >= 0 && t.P.Item(id) == nil {
					return nil, Errf("not_found", "no item %s in the project", id)
				}
				if k < 0 {
					delete(v.Items, n)
					continue
				}
				if v.Items == nil {
					v.Items = map[string]int{}
				}
				v.Items[n] = k
			}
			for _, x := range []struct {
				in *int
				to *int
			}{{in.Life, &v.Life}, {in.MaxLife, &v.MaxLife}} {
				if x.in != nil {
					if *x.in < 0 || *x.in > 80 {
						return nil, Errf("bad_argument", "hearts are 0 to 80 quarters")
					}
					*x.to = *x.in
				}
			}
			if v.MaxLife%4 != 0 {
				return nil, Errf("bad_argument", "maxLife is whole hearts: a multiple of 4")
			}
			if in.Rupees != nil {
				if v.Rupees = in.Rupees; *in.Rupees < 0 {
					v.Rupees = nil
				}
			}
			return clone(v), nil
		})
		if err != nil {
			return nil, err
		}
		out := map[string]any{"start": v}
		if l := c.S.Engine.Live(); l != nil && l.Connected() {
			r, err := l.Call(ctx, "inventory", map[string]any{"items": in.Items, "life": in.Life, "maxLife": in.MaxLife, "rupees": in.Rupees})
			if out["now"] = r; err != nil {
				out["now"] = map[string]any{"error": AsError(err)}
			}
		}
		return out, nil
	})
	op("playtest_save_reset", destroys, "Lets go of the project's own test save: the next playtest starts from a copy of the player's save again. Needs confirm. The player's own saves are never touched.", func(ctx context.Context, c *Call, in struct {
		Confirm bool `json:"confirm"`
	}) (any, error) {
		p, _, _, err := c.S.Copy()
		if err != nil {
			return nil, err
		}
		if err := confirmed(in.Confirm, "forget what was saved in this project's playtests?", nil); err != nil {
			return nil, err
		}
		return map[string]any{"reset": true}, c.S.Engine.ForgetSave(p.ID)
	})
	op("item_list", read, "The project's own items and equipment, and the kinds there are with what each is made from.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			return map[string]any{"items": append([]*Item{}, t.P.Items...), "kinds": ItemKinds}, nil
		})
	})
	op("item_create", 0, "Makes a new item, sword, shield, tunic, mask or pair of boots: made from one of the game's (from), with its own name, words and picture, an imported model, texture or colour for its look, and powers while Link has it on. Give it to Link with inventory_set, as my:<id>; scripts give it with items.grant(\"<the project's id>:<item id>\"). New items appear when the game starts, not in one running.", func(ctx context.Context, c *Call, in itemIn) (any, error) {
		if in.From == nil && in.Kind != nil {
			if k := itemKind(*in.Kind); k != nil && k.From != nil {
				in.From = &k.From[0]
			}
		}
		if in.Name == nil || in.From == nil {
			return nil, Errf("bad_argument", "an item has a name and the game's item it copies, from")
		}
		in.prefit(ctx, c, "")
		return c.S.Edit(c.By, "Add item "+*in.Name, func(t *Tx) (any, error) {
			if len(t.P.Items) >= 64 {
				return nil, Errf("limit", "a project has at most 64 items")
			}
			x := &Item{}
			base := itemID(*in.Name)
			for n := 1; ; n++ {
				if x.ID = base; n > 1 {
					x.ID += itoa(n)
				}
				same := false
				for _, o := range t.P.Items {
					same = same || strings.EqualFold(o.ID, x.ID)
				}
				if !same {
					break
				}
			}
			if err := in.apply(ctx, c, t, x); err != nil {
				return nil, err
			}
			t.P.Items = append(t.P.Items, x)
			return x, nil
		})
	})
	op("item_update", 0, "Changes one of the project's own items. Give only what changes.", func(ctx context.Context, c *Call, in struct {
		Item string `json:"item" req:"1"`
		itemIn
	}) (any, error) {
		in.itemIn.prefit(ctx, c, in.Item)
		return c.S.Edit(c.By, "Change item", func(t *Tx) (any, error) {
			x := t.P.Item(in.Item)
			if x == nil {
				return nil, Errf("not_found", "no item %s", in.Item)
			}
			return x, in.itemIn.apply(ctx, c, t, x)
		})
	})
	op("item_delete", 0, "Takes one of the project's own items out. Undo brings it back.", func(_ context.Context, c *Call, in struct {
		Item string `json:"item" req:"1"`
	}) (any, error) {
		return c.S.Edit(c.By, "Delete item", func(t *Tx) (any, error) {
			if by := usedBy(t.P, "item", in.Item); by != "" {
				return nil, Errf("in_use", "%s names it", by)
			}
			for i, x := range t.P.Items {
				if x.ID == in.Item {
					t.P.Items = append(t.P.Items[:i:i], t.P.Items[i+1:]...)
					delete(t.P.Inventory.Items, "my:"+x.ID)
					return map[string]any{"deleted": x.ID}, nil
				}
			}
			return nil, Errf("not_found", "no item %s", in.Item)
		})
	})
}
