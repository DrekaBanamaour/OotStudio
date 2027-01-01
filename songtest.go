package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"strings"
	"time"

	"ootstudio/internal/chart"
	"ootstudio/internal/longshot"
)

// songTest answers with the running game whether a song of the studio's own can be played on the ocarina: first known
// by the studio's script alone, then written in the game's own song book too. It takes the ocarina out as a player
// does, presses the notes, and writes down what the game and the script say. On the way it shows the game a map picture
// the studio drew in place of Kokiri Forest's, to see that the game takes one. It plays from a copy of the save.
func songTest(root string) bool {
	t := newTester(root, "songtest")
	defer t.stop()
	say, do := t.say, t.do
	say("OOT Studio %s song test, %s", version, time.Now().Format(time.RFC3339))
	do("project_create", map[string]any{"name": "Song test"})
	do("scene_create", map[string]any{"name": "Forest", "map": "KokiriForest_Child"})
	// (a tune made up for this test, none of any game's)
	do("song_create", map[string]any{"name": "Studio test tune", "notes": []string{"a", "up", "a", "down", "left", "left"}, "effect": map[string]any{"kind": "heal"}})
	button := map[string]string{"a": "l", "down": "r", "right": "a", "left": "y", "up": "x"}
	p, _, _, err := t.st.Copy()
	if err != nil {
		say("FAIL %v", err)
		return false
	}
	tune := p.Songs[0]
	pictures := testPictures()
	live := t.eng.Live()
	flags := []string{"HavePreparedToPlayOcarina", "HavePlayedEvent.Dm_SY_Ocarina", "IsGet.Item_Ocarina_Fairy", "IsGet.Item_Ocarina_Time", "UI_IsOpenedOcarinaSongEstimateByUserInput"}
	type look struct {
		Mode       string    `json:"mode"`
		Layout     *string   `json:"layout"`
		Holding    bool      `json:"holding"`
		Played     []any     `json:"played"`
		Heard      []string  `json:"heard"`
		Flags      any       `json:"flags"`
		Animations []*string `json:"animations"`
	}
	ask := func(fn string, a any) (json.RawMessage, error) {
		ctx, stop := context.WithTimeout(context.Background(), 25*time.Second)
		defer stop()
		v, err := live.Call(ctx, fn, a)
		b, _ := json.Marshal(v)
		return b, err
	}
	last := ""
	see := func() (l look) {
		b, err := ask("songs", map[string]any{"flags": flags})
		_ = json.Unmarshal(b, &l)
		s := string(b)
		if err != nil {
			s = err.Error()
		}
		if s != last {
			last = s
			say("     %.900s", s)
		}
		return
	}
	watch := func(d time.Duration, until func(look) bool) (l look) {
		for end := time.Now().Add(d); time.Now().Before(end) && t.eng.Status().Playing; time.Sleep(250 * time.Millisecond) {
			if l = see(); until != nil && until(l) {
				return
			}
		}
		return
	}
	press := func(b string) {
		if _, err := ask("press", map[string]any{"button": b}); err != nil {
			say("     press %s: %v", b, err)
		}
	}
	results := []string{}
	for _, way := range []string{"the studio's script alone", "the game's own song book too"} {
		say("")
		say("==== a new song known by %s", way)
		more := map[string][]byte{}
		for f, b := range pictures {
			more[f] = b
		}
		book := strings.Contains(way, "book")
		if book {
			b, ok := longshot.SongBookPatch(p.Songs)
			if !ok {
				say("FAIL no entry of the book has that many notes")
				break
			}
			more["patches/song-book.json"] = b
		}
		t.eng.AlsoBuild(more)
		if do("playtest_start", map[string]any{}) == nil {
			results = append(results, way+": the game was not started")
			t.gameLog(40)
			continue
		}
		if !t.inGame() {
			results = append(results, way+": the game did not get into play")
			t.eng.EndNow()
			do("playtest_stop", nil)
			t.gameLog(60)
			continue
		}
		time.Sleep(3 * time.Second)
		do("game_screenshot", nil) // (with the minimap)
		b, err := ask("give", map[string]any{"item": "Item_Ocarina_Fairy"})
		say("     an ocarina: %s %v", b, orNone(err))
		time.Sleep(3 * time.Second)
		see()
		before := see()
		say("---- the ocarina out")
		press("dpadLeft")
		out := watch(6*time.Second, func(l look) bool { return l.Holding })
		do("game_screenshot", nil)
		if !out.Holding {
			say("     his animations do not name an ocarina: before %s", names(before.Animations))
		}
		say("---- the tune")
		for _, n := range tune.Notes {
			press(button[n])
			time.Sleep(550 * time.Millisecond)
			see()
		}
		do("game_screenshot", nil)
		end := watch(25*time.Second, func(l look) bool { return len(l.Played) > 0 })
		do("game_screenshot", nil)
		watch(8*time.Second, nil)
		do("game_screenshot", nil)
		results = append(results, fmt.Sprintf("%s: the ocarina came out %v, the script answered %v, the game itself recognized %v", way, out.Holding, orNone2(end.Played), orNone2(end.Heard)))
		do("playtest_stop", nil)
		t.gameLog(30)
		time.Sleep(3 * time.Second)
	}
	t.eng.AlsoBuild(nil)
	say("")
	for _, r := range results {
		say("RESULT  %s", r)
	}
	say("RESULT  steps that failed: %d. Pictures of the game: %v", t.bad, t.pics)
	return t.bad == 0
}

func names(l []*string) string {
	o := []string{}
	for _, s := range l {
		if s != nil {
			o = append(o, *s)
		}
	}
	return strings.Join(o, ", ")
}

func orNone2[T any](l []T) string {
	if len(l) == 0 {
		return "nothing"
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// testPictures are map pictures of a made-up area under the names of Kokiri Forest's.
func testPictures() map[string][]byte {
	a := &chart.Area{All: true, Grounds: []chart.Ground{{Low: chart.P{-100, -72}, High: chart.P{100, 72}, Height: func(x, z float64) (float64, bool) {
		return 0, x*x/8100+z*z/3600 < 1 // (a plain oval island, not to be taken for the forest)
	}}}, Trees: []chart.Tree{{At: chart.P{-40, 0}, Radius: 12}, {At: chart.P{40, 0}, Radius: 12}}}
	o := map[string][]byte{}
	for _, n := range []string{"KokiriForest_Child_00", "KokiriForest_Child_01", "Mini_KokiriForest_Child_00", "Mini_KokiriForest_Child_01"} {
		v := chart.View{Depth: 200, W: 2000, H: 1440}
		if strings.HasPrefix(n, "Mini_") {
			v = chart.View{Depth: 277.8, W: 1067, H: 1067}
		}
		m := a.Draw(v, chart.Parchment)
		for i := -40; i < 40; i++ { // (a red cross marks its middle)
			m.SetNRGBA(v.W/2+i, v.H/2, color.NRGBA{200, 30, 20, 255})
			m.SetNRGBA(v.W/2, v.H/2+i, color.NRGBA{200, 30, 20, 255})
		}
		if f, b, err := longshot.MapPicture(n, v.W, v.H, m.Pix); err == nil {
			o[f] = b
		}
	}
	return o
}
