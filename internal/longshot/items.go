package longshot

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ootstudio/internal/core"
)

// rtKit is what the runtime gives Link as a playtest starts.
type rtKit struct {
	Items   []kitItem `json:"items"`
	Life    int       `json:"life,omitempty"`
	MaxLife int       `json:"maxLife,omitempty"`
	Rupees  *int      `json:"rupees,omitempty"`
}
type kitItem struct {
	Item  string `json:"item"`
	Count int    `json:"count"`
}

// kitOf is the project's inventory in the order to give it: bags and wallets before what goes in them.
func kitOf(p *core.Project) *rtKit {
	v := p.Inventory
	if len(v.Items) == 0 && v.Life == 0 && v.MaxLife == 0 && v.Rupees == nil {
		return nil
	}
	k := &rtKit{Items: []kitItem{}, Life: v.Life, MaxLife: v.MaxLife, Rupees: v.Rupees}
	for n, c := range v.Items {
		k.Items = append(k.Items, kitItem{n, c})
	}
	first := func(n string) int {
		for _, w := range []string{"Bag", "Quiver", "Wallet"} {
			if strings.Contains(n, w) {
				return 0
			}
		}
		return 1
	}
	sort.Slice(k.Items, func(i, j int) bool {
		a, b := k.Items[i].Item, k.Items[j].Item
		if first(a) != first(b) {
			return first(a) < first(b)
		}
		return a < b
	})
	return k
}

// item is one of the project's own items as content.item takes it.
func (c *compiler) item(x *core.Item) (map[string]any, error) {
	from, slot := c.slot(x)
	v := map[string]any{"id": x.ID, "from": from, "name": x.Name}
	if slot != nil {
		v["slot"] = slot
	}
	if x.Description != "" {
		v["description"] = x.Description
	}
	if x.GetMessage != "" {
		v["getMessage"] = x.GetMessage
	}
	if x.Icon != "" {
		b, err := os.ReadFile(filepath.Join(c.dir, filepath.FromSlash(x.Icon)))
		if err != nil {
			return nil, err
		}
		f := "icons/" + short(b) + ".png"
		c.files[f], v["icon"] = b, f
	}
	return v, nil
}

const pouchTable = "UI/Pouch/PouchTable/PouchTable.game__ui__PouchTable.bgyml"

// menuSlots reads, of the pause menu's table, which list each thing is in.
func menuSlots(table any) map[string]string {
	out := map[string]string{}
	t, _ := table.(map[string]any)
	for list, v := range t {
		rows, _ := v.([]any)
		for _, r := range rows {
			m, _ := r.(map[string]any)
			alts, _ := m["Actor"].([]any)
			for _, a := range alts {
				m, _ := a.(map[string]any)
				if n, _ := m["ActorShort"].(string); n != "" && out[n] != "ItemArray" {
					out[n] = list
				}
			}
		}
	}
	return out
}

// slot is what an own item is copied from and its place in the pause menu. The menu holds some things by another name
// than the one they are found as (a mask by the one Link wears), and only its items can have a slot of their own.
// Longshot leaves out everything a mod adds when one item names a slot that is not there, so none is named unseen.
func (c *compiler) slot(x *core.Item) (from string, slot map[string]any) {
	var in map[string]string
	if c.slots != nil {
		var err error
		if in, err = c.slots(); err != nil {
			c.problem("warning", "", "the pause menu's table could not be read: %s is in Link's bag, but not in the menu (%v)", x.Name, err)
			return x.From, nil
		}
	}
	from = x.From
	for _, r := range [][2]string{{"", ""}, {"Item_Mask_", "Armor_Child_Mask_"}, {"Item_Range_", "Weapon_Range_"}, {"Item_Sword_", "Weapon_Sword_"}, {"Item_Shield_", "Weapon_Shield_"}, {"Obj_Shield_", "Weapon_Shield_"},
		{"Item_", "Armor_Adult_"}, {"Item_", "Armor_Child_"}, {"Item_", "Armor_"}} {
		if rest, ok := strings.CutPrefix(x.From, r[0]); ok && in[r[1]+rest] != "" {
			from = r[1] + rest
			break
		}
	}
	switch in[from] {
	case "":
		c.problem("warning", "", "%s: the pause menu has no place for a thing like %s. Link can have it, but it does not show there", x.Name, x.From)
		return from, nil
	case "ItemArray":
		if x.OwnSlot {
			return from, map[string]any{"id": x.ID}
		}
	default:
		if strings.Contains(from, "Mask_") {
			c.problem("warning", "", "%s: the game's mask menu shows only its own masks. Link has it, but it is not seen there. Make it work like the Boomerang, say, to see it in the menu", x.Name)
		} else if x.OwnSlot {
			c.problem("warning", "", "%s shares the menu slot of %s: only things Link uses by a button can have one of their own", x.Name, x.From)
		}
	}
	return from, map[string]any{"with": from}
}
