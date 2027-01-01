package core

import "strings"

// What is known of the archives' names, which are short forms of the game's own working names.
var mmKnown = map[string]string{
	"ah": "Anju's mother", "al": "Madame Aroma", "am": "Armos", "an1": "Anju", "aob": "Dog race woman", "az": "Beaver brother", "bal": "Tingle's balloon", "bat": "Bad Bat", "bee": "Bee", "bigokuta": "Big Octo", "bigpo": "Big Poe", "bigslime": "Great Gekko's jelly",
	"bombiwa": "Rock that bombs break", "box": "Treasure chest", "bsb": "Captain Keeta", "crace_object": "Deku Shrine parts", "cs": "Bomber", "ctower_rot": "Clock Tower corridor", "death": "Gomess", "delf": "Great Fairy's fountain parts", "dekunuts": "Mad Scrub", "dinofos": "Dinolfos", "dno": "Deku Butler",
	"dnq": "Deku King", "dog": "Dog", "driftice": "Drifting ice", "dt": "Mayor Dotour", "dy_obj": "Great Fairy", "eg": "Eyegore", "famos": "Death Armos", "fb": "Freezard", "flowerpot": "Flower pot", "fsn": "Curiosity Shop owner", "fusen": "Balloon", "ge1": "Pirate", "gg": "Darmani", "giant": "Giant", "go": "Goron",
	"goroiwa": "Rolling boulder", "gs": "Gossip Stone", "hakaisi": "Gravestone", "hata": "Flag", "hsstump": "Hookshot stump", "hunsui": "Fountain", "ice_block": "Ice block", "icicle": "Icicle", "ik": "Iron Knuckle", "jg": "Goron Elder", "jso": "Garo", "kaizoku_obj": "Pirates' Fortress parts", "kbt": "Zubora", "kgy": "Gabora",
	"kibako": "Small crate", "kibako2": "Large crate", "kujiya": "Lottery shop", "knight": "Igos du Ikana", "ladder": "Ladder", "lodmoon": "The Moon, far", "lotus": "Lily pad", "ma1": "Romani", "ma2": "Cremia", "maruta": "Log", "mag": "Title", "mk": "Marine researcher", "mkk": "Boe", "mnk": "Monkey", "mm_letter": "Letter",
	"moonend": "The Moon", "moonston": "Moon's Tear", "obj_tokeidai": "Clock Tower", "obj_milk_bin": "Milk can", "owl": "Kaepora Gaebora", "pamera": "Pamela", "po_composer": "Sharp and Flat", "po_sisters": "Poe Sisters", "pst": "Postbox", "rat": "Real Bombchu", "rd": "ReDead", "rb": "Leever",
	"racetsubo": "Race pot", "sdn": "Sword instructor's parts", "sek": "Owl statue", "skb": "Stalchild", "skj": "Skull Kid without the mask", "ob": "Happy Mask Salesman", "smtower": "Small tower", "snowman": "Eeno", "snowwd": "Snowy tree", "spdweb": "Spider web", "ssh": "Cursed man", "stk": "Skull Kid", "stk2": "Skull Kid, second set", "stk3": "Skull Kid, third set",
	"syoten": "Shop sign", "tab": "Mr. Barten", "taru": "Barrel", "timeblock": "Song of Time block", "tk": "Dampe", "tokei_step": "Clock Tower stairs", "tokei_tobira": "Clock Tower door", "tokei_turret": "Clock Tower turret", "toryo": "Mutoh", "tree": "Tree", "trt": "Koume and Kotake", "tru": "Koume", "tsubo": "Pot", "umajump": "Horse fence",
	"warp1": "Warp light", "wf": "Wolfos", "wiz": "Wizzrobe", "wood02": "Trees and bushes", "yado_obj": "Stock Pot Inn parts", "yasi": "Palm tree", "yb": "Kamaro", "zl4": "Zelda", "zo": "Zora", "zog": "Mikau", "zoraegg": "Zora egg", "zov": "Lulu", "zos": "Evan", "zoraband": "The Indigo-Go's",
	"boss01": "Odolwa", "boss02": "Twinmold", "boss02_blue": "Twinmold, blue", "boss02_red": "Twinmold, red", "boss03": "Gyorg", "boss_hakugin": "Goht", "boss04": "Wart", "boss05": "Bio Deku Baba", "boss07": "Majora", "boss_door": "Boss door", "bsmask": "Boss remains",
	"daiku": "Carpenter", "dekubaba": "Deku Baba", "cow": "Cow", "crow": "Guay", "dodongo": "Dodongo", "bb": "Bubble", "bombf": "Bomb Flower", "ff": "Floor Master and Wallmaster", "fz": "Ice statue", "kanban": "Sign", "kusa": "Grass tufts", "ms": "Bean Seller", "po": "Poe", "ny": "Nejiron", "rr": "Like Like", "sb": "Shell Blade", "st": "Skulltula", "syokudai": "Torch", "tt": "Tektite", "vm": "Beamos",
	"keep": "Things used everywhere", "field_keep": "Outdoor things", "dangeon_keep": "Dungeon things", "link_child_new": "Link", "link_goron_new": "Goron Link", "link_nuts_new": "Deku Link", "link_zora_new": "Zora Link", "link_boy_new": "Fierce Deity Link",
	"gi_ocarina": "Ocarina", "gi_goronmask": "Goron Mask", "gi_nutsmask": "Deku Mask", "gi_zoramask": "Zora Mask", "gi_truth_mask": "Mask of Truth", "gi_rabit_mask": "Bunny Hood", "gi_ki_tan_mask": "Keaton Mask", "gi_stonemask": "Stone Mask", "gi_mssa": "Mask of Scents", "gi_shield_01": "Hero's Shield's place", "gi_shield_02": "Mirror Shield",
	"gi_bow": "Hero's Bow", "gi_hookshot": "Hookshot", "gi_camera": "Pictograph Box", "gi_drum": "Goron Drums", "gi_guitar": "Zora Guitar", "gi_trumpet": "Deku Pipes", "gi_bigbomb": "Powder Keg", "gi_glasses": "Lens of Truth", "gi_heart": "Recovery heart", "gi_hearts": "Heart Container and Piece", "gi_bottle": "Bottle", "gi_schedule": "Bombers' Notebook", "gi_ruppy": "Rupees",
	"gi_key": "Small key", "gi_bosskey": "Boss Key", "gi_map": "Dungeon map", "gi_compass": "Compass", "gi_longsword": "Great Fairy's Sword", "gi_magicpot": "Magic jar", "gi_nuts": "Deku Nuts", "gi_stick": "Deku Stick", "gi_purse": "Wallet", "gi_arrow": "Arrows", "gi_arrowcase": "Quiver", "gi_bean": "Magic Beans", "gi_bomb_1": "Bomb", "gi_bomb_2": "Bombchu", "gi_milk": "Milk", "gi_fish": "Fish", "gi_insect": "Bugs", "gi_seahorse": "Seahorse", "gi_strayfairy": "Stray Fairy", "gi_gold_dust": "Gold Dust", "gi_magicmushroom": "Magic Mushroom", "gi_fire_arrow": "Fire Arrow", "gi_ice_arrow": "Ice Arrow", "gi_light_arrow": "Light Arrow",
}

func mmShort(file string) string {
	n := strings.TrimSuffix(strings.TrimSuffix(file[strings.LastIndex(file, "/")+1:], ".lzs"), ".gar")
	return strings.TrimPrefix(strings.TrimPrefix(n, "zelda2_"), "zelda_")
}

// mmPart is a model's own name, without the words all of them have.
func mmPart(n string) string {
	for _, w := range []string{"zelda2_", "zelda_", "gi_", "mask_gi_", "z2_"} {
		n = strings.TrimPrefix(n, w)
	}
	for _, w := range []string{"_modelT", "_model", "_mdl"} {
		n = strings.TrimSuffix(n, w)
	}
	return strings.TrimSpace(strings.ReplaceAll(n, "_", " "))
}

// mmKind sorts an archive for browsing.
func mmKind(short string, bones int) string {
	switch {
	case strings.Contains(short, "mask"):
		return "Masks"
	case strings.HasPrefix(short, "gi_"):
		return "Items"
	case strings.HasPrefix(short, "link_"):
		return "Link"
	case strings.HasPrefix(short, "boss"):
		return "Bosses"
	case strings.Contains(short, "dor") || strings.Contains(short, "door") || strings.Contains(short, "tobira"):
		return "Doors"
	case strings.Contains(short, "_obj") || strings.Contains(short, "object") || strings.Contains(short, "keep"):
		return "Parts of places"
	case bones > 9:
		return "Characters"
	}
	return "Things"
}
