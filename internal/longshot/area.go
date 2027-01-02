package longshot

import (
	"context"
	"fmt"
	"strings"

	"ootstudio/internal/bntx"
	"ootstudio/internal/chart"
	"ootstudio/internal/core"
	"ootstudio/internal/phive"
)

// An area's name and map. To the game a place is a *location*: a row of RSDB/Location whose name is a label of
// LocationMsg/Location.msbt. A map says which it is (GameBancParam's BaseLocation), and from there come the name shown on
// arrival, on the pause map and on a save file (which keeps the location's name as CaptionData.LocationName). Its map is:
//
//   - an entry of Game/MapMenuInfo: its maps by age, their pictures, and where on the world map it is;
//   - the entry of the same number of Game/MapCaptureInfo: the middle of the picture in the world, and its Height, of
//     which a picture shows two thirds;
//   - a page of Banc/BancBasedResource/MapParam: the chests, doors and icons on it (none here);
//   - two pictures, UI/CustomTex/Map/Field/<name> (2000 by 1440) and Mini_<name> (1067 square, the same width of ground).

const (
	mapMenu    = "Game/MapMenuInfo/MapMenuInfo.game__ui__MapMenuInfo.bgyml"
	mapCapture = "Game/MapCaptureInfo/MapCaptureInfo.game__MapCaptureInfo.bgyml"
	placeNames = "LocationMsg/Location.msbt"
)

// note is a text of the mod's in one of the game's message files.
type note struct {
	File  string `json:"file"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

// locationOf is the name the game knows a zone's place by; a save file has room for a short one.
func locationOf(m string) string {
	base, _ := ageOf(m)
	if len(base) > 31 {
		base = base[:24] + "_" + short([]byte(base))[:6]
	}
	return base
}

func locationFile(loc string) string {
	return "Work/Location/" + loc + ".game__location__Location.gyml"
}

// firstPlace is a flag the game goes by for every map: while the Kokiri Forest was not visited, no minimap is shown
// anywhere. Someone who comes to an area of the project's without having been there (a playtest does) would have none.
const firstPlace = "IsVisitLocation.KokiriForest"

// firstField is the flag of Link's first coming to Hyrule Field: until it is set the game's story holds the clock at 6:00,
// everywhere. In a project that begins in an area of its own he never comes there, and no time would pass.
const firstField = "HyruleField_ArriveEntrance"

// laterHours is a flag of the same story: until it is set the clock stops at 15:00. The game's files have no name for it;
// this one is made up to have its number (0x53efe6f6), which is all the game and Longshot go by.
const laterHours = "ClockRunsPast15_00954Bn0"

// visited is the flag the game keeps for a place once Link has been there: until then its page of the map is "???". An
// area's is set from the start: a flag of a mod's is not saved, and its map would be lost with each new game.
func visited(m string) string { return "IsVisitLocation." + locationOf(m) }

// mapSeat is a place of the game's whose map an area's takes the place of. The game knows thirty places by a list in its
// own code (WorldMapLocationType): for each it takes the one entry of MapMenuInfo of that type, and the map Link is in
// is the place whose BancName it is. So an entry past those is never looked at, and a type left without an entry stops
// the game: an area can only have a map in a place's stead.
type mapSeat struct {
	At    int    // its entry, in both lists
	Map   string // one of its maps
	Place string // in words
	Pane  string // its name on the map of the world
}

// Those least missed first: child Link never comes to the first two. None that a warp song leads to.
var mapSeats = []mapSeat{{18, "HountedWasteland_Child", "the Haunted Wasteland", "Pa_Desert_00"}, {6, "GerudoFortress_Adult", "Gerudo's Fortress", "Pa_Fortress_00"}, {7, "LostWood_Child", "the Lost Woods", "Pa_LostWood_00"},
	{17, "GerudoValley_Child", "Gerudo Valley", "Pa_Valley_00"}, {15, "ZoraFountain_Child", "Zora's Fountain", "Pa_Fountain_00"}, {12, "DeathMountainTrail_Child", "Death Mountain Trail", "Pa_Trail_00"}, {14, "ZoraRiver_Child", "Zora's River", "Pa_River_00"},
	{5, "ZoraDomain_Child", "Zora's Domain", "Pa_ZoraDomain_00"}, {4, "GoronCity_Child", "Goron City", "Pa_GoronCity_00"}, {10, "HyruleCastle", "Hyrule Castle", "Pa_Castle_00"}, {1, "KakarikoVillage_Child", "Kakariko Village", "Pa_Village_00"}, {0, "KokiriForest_Child", "Kokiri Forest", "Pa_KokiriForest_00"}}

// seat is the next place to take, past those whose maps the project's own scenes are in; nil when none is left.
func (c *compiler) seat(s *core.Scene) *mapSeat {
	if s.Chart != nil && s.Chart.Off || c.look.chart == nil || c.look.mapLists == nil {
		return nil
	}
	for c.seats < len(mapSeats) {
		x := &mapSeats[c.seats]
		c.seats++
		if base, _ := ageOf(x.Map); !c.used[base] {
			return x
		}
	}
	return nil
}

// placeOf gives a zone its name, and its map.
func (c *compiler) placeOf(s *core.Scene, seat *mapSeat) error {
	loc := locationOf(s.Map)
	base, _ := ageOf(s.Map)
	name := strings.NewReplacer("{", "{{", "}", "}}", "\n", " ").Replace(s.Name)
	c.notes = append(c.notes, note{placeNames, loc, name})
	if base != loc {
		c.notes = append(c.notes, note{placeNames, base, name})
	}
	if err := c.row("Location", map[string]any{"op": "add", "key": locationFile(loc), "value": map[string]any{"IsShowLocationUIFirstTimeInDemo": true}}); err != nil {
		return err
	}
	c.flagOps = append(c.flagOps, js(map[string]any{"op": "add", "name": visited(s.Map), "kind": "bool", "default": true}))
	c.visits = append(c.visits, s.Map)
	if s.Chart != nil && s.Chart.Off || c.look.chart == nil || c.look.mapLists == nil {
		return nil
	}
	if seat == nil {
		c.problem("warning", s.ID, "%s has no map: the game's map screen has room for %d areas of a project's", s.Name, len(mapSeats))
		return nil
	}
	area, v, err := c.look.chart(s)
	if err != nil {
		c.problem("warning", s.ID, "%s has no map: %v", s.Name, err)
		return nil
	}
	if menus, captures, err := c.look.mapLists(); err != nil {
		return err
	} else if menus <= seat.At || captures <= seat.At {
		return core.Errf("engine_failed", "the game's map screen is not as the studio knows it")
	}
	if c.world != nil {
		if p, ok := c.world.at[s.ID]; ok {
			c.world.panes[seat.Pane] = p
		} else {
			c.problem("warning", s.ID, "%s has no place on the project's map of the world: world_map_set gives it one", s.Name)
		}
	} else if c.seats > 2 {
		c.problem("warning", s.ID, "the map of %s takes the place of %s's: the game has room for thirty", s.Name, seat.Place)
	}
	pic := s.Map + "_00"
	big := core.DrawChart(s, area, v, 2000)
	mini := area.Draw(chart.View{X: v.X, Z: v.Z, Depth: v.Depth * core.ChartAspect, W: 1067, H: 1067}, s.ChartInk())
	for n, p := range map[string]struct {
		w, h int
		pix  []byte
	}{pic: {big.Rect.Dx(), big.Rect.Dy(), big.Pix}, "Mini_" + pic: {1067, 1067, mini.Pix}} {
		t, err := bntx.WriteASTC(n, p.w, p.h, p.pix) // (the game sets room aside for its own pictures' size)
		if err != nil {
			return err
		}
		c.files["romfs/UI/CustomTex/Map/Field/"+n+".bntx.zs"] = phive.Frame(t)
	}
	set := []struct {
		k string
		v any
	}{{"BancName/0", s.Map}, {"BancName/1", s.Map}, {"Location", locationFile(loc)}, {"LocationName", loc}, {"TextureName/0", pic}, {"TextureName/1", pic}}
	if seat.At == 18 || seat.At == 7 { // (the game keeps it to itself where Link is in these two, as one is lost there)
		set = append(set, struct {
			k string
			v any
		}{"IsInvisibleMapIcon", false})
	}
	for _, x := range set {
		c.menuOps = append(c.menuOps, js(map[string]any{"op": "set", "path": fmt.Sprintf("MapMenuParamArray/%d/%s", seat.At, x.k), "value": x.v}))
	}
	c.captureOps = append(c.captureOps, fmt.Sprintf(`{"op": "set", "path": "MapCaptureParamArray/%d", "value": {"CameraPos": {"X": %.3f, "Y": 200.0, "Z": %.3f}, "Height": %.3f, "CaptureParamData": {"00": {"MapCaptureParam": {}}}, "LightParamData": {"00": {"Lighting": {}}}}}`, seat.At, v.X, v.Z, v.Depth*1.5))
	c.pageOps = append(c.pageOps, fmt.Sprintf(`{"op": "add", "path": %q, "value": {"MapMode": 0}}`, "/"+s.Map))
	return nil
}

// mapLists counts the game's places and their captures.
func (a *Adapter) mapLists(ctx context.Context) (menus, captures int, err error) {
	count := func(file, key string) (n int) {
		if err != nil {
			return
		}
		var v any
		if v, err = a.DataRead(ctx, file); err != nil {
			return
		}
		m, _ := v.(map[string]any)
		l, _ := m[key].([]any)
		if n = len(l); n < 3 {
			err = core.Errf("engine_failed", "the game's %s is not as the studio knows it", file)
		}
		return
	}
	menus, captures = count(mapMenu, "MapMenuParamArray"), count(mapCapture, "MapCaptureParamArray")
	return
}
