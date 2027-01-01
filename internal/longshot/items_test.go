package longshot

import (
	"encoding/json"
	"testing"

	"ootstudio/internal/core"
)

// TestSlots: no item names a slot of the pause menu that is not there, for Longshot would leave out the whole project.
func TestSlots(t *testing.T) {
	var table any
	_ = json.Unmarshal([]byte(`{"AutoRotateDegree":0.5,"ItemArray":[{"Actor":[{"ActorShort":"Item_Boomerang"}]},{"Actor":[{"ActorShort":"Weapon_Range_SlingShot"}]}],
	"EquipmentArray":[{"Actor":[{"ActorShort":"Armor_Child_Mask_Truth"},{"ActorShort":"Armor_Child_Mask_Bunny"}]},{"Actor":[{"ActorShort":"Armor_GlassTruth"}]},{"Actor":[{"ActorShort":"Armor_Adult_HeavyBoot"}]}],"OcarinaArray":[{"Actor":[{"ActorShort":"Item_Ocarina_Fairy"}]}]}`), &table)
	for _, x := range []struct {
		from string
		own  bool
		is   string
		slot string
	}{{"Item_Mask_Bunny", true, "Armor_Child_Mask_Bunny", `{"with":"Armor_Child_Mask_Bunny"}`}, {"Item_Boomerang", true, "Item_Boomerang", `{"id":"X"}`}, {"Item_Boomerang", false, "Item_Boomerang", `{"with":"Item_Boomerang"}`},
		{"Item_Range_SlingShot", true, "Weapon_Range_SlingShot", `{"id":"X"}`}, {"Item_GlassTruth", false, "Armor_GlassTruth", `{"with":"Armor_GlassTruth"}`}, {"Item_HeavyBoot", false, "Armor_Adult_HeavyBoot", `{"with":"Armor_Adult_HeavyBoot"}`},
		{"Item_Ocarina_Fairy", true, "Item_Ocarina_Fairy", `{"with":"Item_Ocarina_Fairy"}`}, {"Obj_Rupee_Gold", true, "Obj_Rupee_Gold", "null"}} {
		c := &compiler{rep: &core.BuildReport{}, look: look{slots: func() (map[string]string, error) { return menuSlots(table), nil }}}
		from, slot := c.slot(&core.Item{ID: "X", Name: "X", From: x.from, OwnSlot: x.own})
		if b, _ := json.Marshal(slot); from != x.is || string(b) != x.slot {
			t.Errorf("%s: %s %s", x.from, from, b)
		}
	}
}
