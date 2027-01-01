package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Track is a piece of music: the file as it was brought in, kept whole, and how it is cut. What the game plays is made of
// it by the editor's page (which reads any sound a browser does): Out, the piece's first stretch to past where it loops,
// and Loop, the stretch that goes round. The two sound at once and are crossed while they say the same, so no seam is heard.
type Track struct {
	ID      string       `json:"id"`
	Name    string       `json:"name"`
	Source  string       `json:"source"`            // project-relative, in music/
	Length  float64      `json:"length,omitempty"`  // the source's, seconds: known once the page has read it
	Parts   [][2]float64 `json:"parts,omitempty"`   // the stretches of the source that are kept, in their order; all of it when none
	FadeIn  float64      `json:"fadeIn,omitempty"`  // seconds
	FadeOut float64      `json:"fadeOut,omitempty"` // seconds; not heard where it loops
	Gain    float64      `json:"gain"`              // 1 as it is
	Loops   bool         `json:"loops"`
	LoopA   float64      `json:"loopStart,omitempty"` // seconds of the cut piece; the end when LoopB is 0
	LoopB   float64      `json:"loopEnd,omitempty"`
	Made    *TrackMade   `json:"made,omitempty"`
}

// TrackMade is what was made of a track, and of which cut.
type TrackMade struct {
	Key    string  `json:"key"`
	Cut    string  `json:"cut,omitempty"`  // the same in the page's own words
	Out    string  `json:"out"`            // media/..., in the project's files
	Loop   string  `json:"loop,omitempty"` // media/...
	At     float64 `json:"at,omitempty"`   // when Out reaches the loop's end, and Loop may take over
	Length float64 `json:"length"`
}

// SceneMusic is an area's own music.
type SceneMusic struct {
	Track   string  `json:"track"`
	Volume  float64 `json:"volume"`            // 1 as it is
	Morning bool    `json:"morning,omitempty"` // at dawn the game's morning tune plays first
	Fade    float64 `json:"fade,omitempty"`    // seconds to come and go, 1.5 when 0
}

// Key says what a track's sound is made of.
func (t *Track) Key() string {
	return hash8(jsonOf([]any{2, t.Source, t.Parts, t.FadeIn, t.FadeOut, t.Gain, t.Loops, t.LoopA, t.LoopB}))
}

// Track finds one.
func (p *Project) Track(id string) *Track {
	for _, t := range p.Tracks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// Cut is how long a track is once cut.
func (t *Track) Cut() float64 {
	if len(t.Parts) == 0 {
		return t.Length
	}
	n := 0.0
	for _, p := range t.Parts {
		n += p[1] - p[0]
	}
	return n
}

const soundKinds = ".mp3 .ogg .wav .flac .m4a .aac .opus .webm"

func init() {
	track := func(t *Tx, id string) (*Track, error) {
		x := t.P.Track(id)
		if x == nil {
			return nil, Errf("not_found", "no track %s", id).WithHint("music_list")
		}
		return x, nil
	}
	op("music_list", read, "The project's music: each track's length, cut and loop, whether what the game plays is made of it as it is now (ready), and the scenes it plays in.", func(_ context.Context, c *Call, _ struct{}) (any, error) {
		return c.S.View(func(t *Tx) (any, error) {
			out := []map[string]any{}
			for _, x := range t.P.Tracks {
				in := []string{}
				for _, s := range *t.Scenes {
					if s.Music != nil && s.Music.Track == x.ID {
						in = append(in, s.ID)
					}
				}
				out = append(out, map[string]any{"track": x, "key": x.Key(), "cutLength": x.Cut(), "ready": x.Made != nil && x.Made.Key == x.Key(), "scenes": in})
			}
			return map[string]any{"tracks": out}, nil
		})
	})
	op("music_add", 0, "Brings a piece of music into the project (mp3, ogg, wav, flac, m4a): the file is copied and never changed. Cut it and set its loop with music_update, give it to an area with scene_music. The open editor makes what the game plays of it; without an editor window it waits for one.", func(_ context.Context, c *Call, in struct {
		File string `json:"file" req:"1" doc:"Its path on this PC."`
		Name string `json:"name"`
	}) (any, error) {
		ext := strings.ToLower(filepath.Ext(in.File))
		if ext == "" || !strings.Contains(soundKinds+" ", ext+" ") {
			return nil, Errf("bad_argument", "a sound file: %s", soundKinds)
		}
		i, err := os.Stat(in.File)
		if err != nil || i.IsDir() {
			return nil, Errf("missing_file", "no file %s on this PC", in.File)
		}
		if i.Size() > 300<<20 {
			return nil, Errf("limit", "at most 300 MB")
		}
		b, err := os.ReadFile(in.File)
		if err != nil {
			return nil, err
		}
		dir := c.S.Dir()
		return c.S.Edit(c.By, "Add music", func(t *Tx) (any, error) {
			x := &Track{ID: NewID("k"), Name: strings.TrimSpace(in.Name), Gain: 1, Loops: true}
			if x.Name == "" {
				x.Name = strings.TrimSuffix(filepath.Base(in.File), filepath.Ext(in.File))
			}
			x.Source = "music/" + x.ID + ext
			p := filepath.Join(dir, filepath.FromSlash(x.Source))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(p, b, 0o644); err != nil {
				return nil, err
			}
			t.P.Tracks = append(t.P.Tracks, x)
			return x, nil
		})
	})
	op("music_update", 0, "Cuts a track and sets its loop. Times are seconds: parts are of the file as it was brought in, fades and loop of the cut piece.", func(_ context.Context, c *Call, in struct {
		Track   string        `json:"track" req:"1"`
		Name    *string       `json:"name"`
		Parts   *[][2]float64 `json:"parts" doc:"The stretches kept, each [from, to], joined in this order; an empty list keeps the whole file."`
		FadeIn  *float64      `json:"fadeIn"`
		FadeOut *float64      `json:"fadeOut" doc:"Heard only where it does not loop."`
		Gain    *float64      `json:"gain" doc:"0 to 3: how loud, 1 as it is."`
		Loops   *bool         `json:"loops"`
		LoopA   *float64      `json:"loopStart" doc:"Where it goes back to."`
		LoopB   *float64      `json:"loopEnd" doc:"Where it goes back from; 0 is the end."`
		Length  *float64      `json:"length" doc:"The file's own length, as the page read it."`
	}) (any, error) {
		return c.S.Edit(c.By, "Cut music", func(t *Tx) (any, error) {
			old, err := track(t, in.Track)
			if err != nil {
				return nil, err
			}
			x := *old
			if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
				x.Name = strings.TrimSpace(*in.Name)
			}
			if in.Length != nil {
				x.Length = *in.Length
			}
			if in.Parts != nil {
				x.Parts = append([][2]float64(nil), *in.Parts...)
			}
			for to, from := range map[*float64]*float64{&x.FadeIn: in.FadeIn, &x.FadeOut: in.FadeOut, &x.Gain: in.Gain, &x.LoopA: in.LoopA, &x.LoopB: in.LoopB} {
				if from != nil {
					*to = *from
				}
			}
			if in.Loops != nil {
				x.Loops = *in.Loops
			}
			if len(x.Parts) > 200 {
				return nil, Errf("limit", "at most 200 parts")
			}
			for _, p := range x.Parts {
				if !(p[0] >= 0 && p[1] > p[0]+0.02) || x.Length > 0 && p[1] > x.Length+0.05 {
					return nil, Errf("bad_argument", "a part is [from, to], inside the file's %.2f s", x.Length)
				}
			}
			n := x.Cut()
			if !(x.FadeIn >= 0 && x.FadeIn <= 60) || !(x.FadeOut >= 0 && x.FadeOut <= 60) || !(x.Gain >= 0 && x.Gain <= 3) || math.IsNaN(x.LoopA) || x.LoopA < 0 || !(x.LoopB >= 0) {
				return nil, Errf("bad_argument", "fades are 0 to 60 s, gain 0 to 3, the loop inside the piece")
			}
			if n > 0 {
				x.LoopB = math.Min(x.LoopB, n)
				end := x.LoopB
				if end == 0 {
					end = n
				}
				if x.Loops && end-x.LoopA < 0.5 {
					if in.LoopA != nil || in.LoopB != nil {
						return nil, Errf("bad_argument", "a loop is at least half a second")
					}
					x.LoopA, x.LoopB = 0, 0
				}
			}
			*old = x
			return old, nil
		})
	})
	op("music_made", 0, "For the editor's page: what it made of a track for the game to play.", func(_ context.Context, c *Call, in struct {
		Track  string  `json:"track" req:"1"`
		Key    string  `json:"key" req:"1"`
		Cut    string  `json:"cut"`
		Out    string  `json:"out" req:"1"`
		Loop   string  `json:"loop"`
		At     float64 `json:"at"`
		Length float64 `json:"length"`
	}) (any, error) {
		dir := c.S.Dir()
		return c.S.Edit(c.By, "Make music", func(t *Tx) (any, error) {
			x, err := track(t, in.Track)
			if err != nil {
				return nil, err
			}
			if x.Key() != in.Key {
				return map[string]any{"late": true}, nil
			}
			m := &TrackMade{Key: in.Key, Cut: in.Cut, At: in.At, Length: in.Length}
			good := map[string]string{".ogg": "OggS"}
			if m.Out, err = bring(dir, in.Out, "music-"+x.ID+"-a-"+in.Key, 32<<20, good); err != nil {
				return nil, err
			}
			if in.Loop != "" {
				if m.Loop, err = bring(dir, in.Loop, "music-"+x.ID+"-b-"+in.Key, 32<<20, good); err != nil {
					return nil, err
				}
			}
			if x.Made != nil && x.Made.Key != in.Key { // (they would go into every build)
				for _, f := range []string{x.Made.Out, x.Made.Loop} {
					if f != "" {
						_ = os.Remove(filepath.Join(dir, "files", filepath.FromSlash(f)))
					}
				}
			}
			x.Made = m
			return x, nil
		})
	})
	op("music_delete", destroys, "Takes a track out of the project, and from the areas it plays in. Needs confirm.", func(_ context.Context, c *Call, in struct {
		Track   string `json:"track" req:"1"`
		Confirm bool   `json:"confirm"`
	}) (any, error) {
		dir := c.S.Dir()
		return c.S.Edit(c.By, "Delete music", func(t *Tx) (any, error) {
			x, err := track(t, in.Track)
			if err != nil {
				return nil, err
			}
			if !in.Confirm {
				return nil, Errf("needs_confirmation", "deletes the track %s", x.Name).WithHint("call again with confirm: true")
			}
			l := []*Track{}
			for _, y := range t.P.Tracks {
				if y != x {
					l = append(l, y)
				}
			}
			t.P.Tracks = l
			for _, s := range *t.Scenes {
				if s.Music != nil && s.Music.Track == x.ID {
					s.Music = nil
				}
			}
			if x.Made != nil {
				for _, f := range []string{x.Made.Out, x.Made.Loop} {
					if f != "" {
						_ = os.Remove(filepath.Join(dir, "files", filepath.FromSlash(f)))
					}
				}
			}
			return map[string]any{"deleted": x.ID}, nil
		})
	})
	op("scene_music", 0, "What plays in an area of the project's own: a track of the project's in place of the game's music there, its sounds of wind and birds kept. morning: at dawn the game's own morning tune first, then the track from its start; it stays on this PC, so a mod made to share goes without it. An empty track gives the area the game's music back.", func(_ context.Context, c *Call, in struct {
		sceneRef
		Track   *string  `json:"track"`
		Volume  *float64 `json:"volume" doc:"0 to 2, 1 as it is."`
		Morning *bool    `json:"morning"`
		Fade    *float64 `json:"fade" doc:"Seconds it takes to come and go, 0 to 20; 1.5 when left out."`
	}) (any, error) {
		return c.S.Edit(c.By, "Area's music", func(t *Tx) (any, error) {
			s, err := t.Scene(in.Scene)
			if err != nil {
				return nil, err
			}
			if s.Zone == nil {
				return nil, Errf("conflict", "%s is hosted by the game's %s: only an area of the project's own has music of its own", s.Name, s.Map)
			}
			m := SceneMusic{Volume: 1}
			if s.Music != nil {
				m = *s.Music
			}
			if in.Track != nil {
				if *in.Track == "" {
					s.Music = nil
					return map[string]any{"music": nil}, nil
				}
				if _, err := track(t, *in.Track); err != nil {
					return nil, err
				}
				m.Track = *in.Track
			}
			if in.Volume != nil {
				m.Volume = *in.Volume
			}
			if in.Morning != nil {
				m.Morning = *in.Morning
			}
			if in.Fade != nil {
				m.Fade = *in.Fade
			}
			if m.Track == "" {
				return nil, Errf("bad_argument", "which track?").WithHint("music_list")
			}
			if !(m.Volume >= 0 && m.Volume <= 2) || !(m.Fade >= 0 && m.Fade <= 20) {
				return nil, Errf("bad_argument", "volume is 0 to 2, fade 0 to 20 seconds")
			}
			s.Music = &m
			return map[string]any{"music": s.Music}, nil
		})
	})
}

func hash8(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:4])
}

// MakesMusic: the editor's window is open, which makes what the game plays of each track by itself.
var MakesMusic bool

// settled is Copy, once the tracks the scenes play are made as they are now: a build in the seconds after a project is
// opened, or a cut changed, would name a file that is being replaced.
func (s *Studio) settled(ctx context.Context) (*Project, []*Scene, string, error) {
	for end := time.Now().Add(time.Minute); ; {
		p, sc, dir, err := s.Copy()
		if err != nil || !MakesMusic || time.Now().After(end) {
			return p, sc, dir, err
		}
		wait := false
		for _, x := range sc {
			if x.Enabled && x.Music != nil {
				if t := p.Track(x.Music.Track); t != nil && (t.Made == nil || t.Made.Key != t.Key()) {
					wait = true
				}
			}
		}
		if !wait {
			return p, sc, dir, nil
		}
		select {
		case <-ctx.Done():
			return nil, nil, "", ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
}
