package core

import (
	"bytes"
	"context"
	"image"
	png_ "image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"ootstudio/internal/geom"
)

// Title is the project's own look of the game's title screen. Its files are in the project's files folder.
type Title struct {
	Off      bool         `json:"off,omitempty"`
	Logo     string       `json:"logo,omitempty"`
	Video    string       `json:"video,omitempty"`
	VideoOf  string       `json:"videoOf,omitempty"` // what the video was made from, in words
	Scene    string       `json:"scene,omitempty"`   // the video with no logo in it, when the studio puts one in
	Mark     *TitleMark   `json:"mark,omitempty"`    // that logo
	Made     string       `json:"made,omitempty"`    // what the video was made of, to tell when it is out of date
	Music    string       `json:"music,omitempty"`
	MusicFor string       `json:"musicFor,omitempty"` // the game's stream it takes the place of
	Entry    *TitleEntry  `json:"entry,omitempty"`
	Layers   []TitleLayer `json:"layers"`
}

// TitleMark is a logo the studio puts into the title's video.
type TitleMark struct {
	File  string  `json:"file" req:"1" doc:"A .png on this PC to bring in, or one the project has (media/...)."`
	X     float64 `json:"x" doc:"Its middle across the screen, 0 (left) to 1."`
	Y     float64 `json:"y" doc:"Its middle down the screen, 0 (top) to 1."`
	Width float64 `json:"width" doc:"In pixels of a 1920 x 1080 screen."`
	From  float64 `json:"from" doc:"When it begins to come, in seconds from the video's start."`
}

// TitleEntry is one more line of the title's menu, and the page it opens.
type TitleEntry struct {
	Label string `json:"label" req:"1"`
	Head  string `json:"head,omitempty" doc:"The page's heading; the label when left out."`
	Text  string `json:"text,omitempty" doc:"The page's words."`
}

// TitleLayer is a text or a picture over the title's background.
type TitleLayer struct {
	Kind  string  `json:"kind" req:"1" enum:"text,image"`
	Text  string  `json:"text,omitempty"`
	File  string  `json:"file,omitempty" doc:"image: a .png on this PC to bring in, or one the project has (media/...)."`
	X     float64 `json:"x" doc:"Its middle across the screen, 0 (left) to 1."`
	Y     float64 `json:"y" doc:"Its middle down the screen, 0 (top) to 1."`
	Size  float64 `json:"size" doc:"A text's height, or a picture's width, in pixels of a 1920 x 1080 screen."`
	Color string  `json:"color,omitempty" doc:"#rrggbb"`
}

var (
	streamRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,80}$`)
	mediaRe  = regexp.MustCompile(`^media/[a-z0-9_-]{1,70}\.(png|webm|wav|ogg|glb)$`)
)

// bring copies a file into the project's own as media/<name>, or takes one it has already.
func bring(dir, from, name string, most int64, good map[string]string) (string, error) {
	if mediaRe.MatchString(from) {
		if _, err := os.Stat(filepath.Join(dir, "files", filepath.FromSlash(from))); err != nil {
			return "", Errf("not_found", "the project has no %s", from)
		}
		return from, nil
	}
	ext := strings.ToLower(filepath.Ext(from))
	head, ok := good[ext]
	if !ok {
		l := []string{}
		for e := range good {
			l = append(l, e)
		}
		return "", Errf("bad_argument", "%s is not one of %s", filepath.Base(from), strings.Join(l, ", "))
	}
	i, err := os.Stat(from)
	if err != nil || i.IsDir() {
		return "", Errf("not_found", "no file %s", from)
	}
	if i.Size() > most {
		return "", Errf("bad_argument", "%s is over %d MB", filepath.Base(from), most>>20)
	}
	b, err := os.ReadFile(from)
	if err != nil {
		return "", err
	}
	if !bytes.HasPrefix(b, []byte(head)) {
		return "", Errf("bad_argument", "%s is no %s file", filepath.Base(from), ext)
	}
	if ext == ".webm" && !bytes.Contains(b[:min(len(b), 4096)], []byte("V_AV1")) {
		return "", Errf("bad_argument", "the title plays AV1 video alone").WithHint("the Title tab turns any video the browser can play into one")
	}
	n := "media/" + name + ext
	to := filepath.Join(dir, "files", "media", name+ext)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return "", err
	}
	return n, os.WriteFile(to, b, 0o644)
}

func init() {
	op("title_get", read, "The project's own title screen: logo, background video, music, texts and pictures over it, and a menu entry with a page.", func(_ context.Context, c *Call, _ none) (any, error) {
		return c.S.View(func(t *Tx) (any, error) { return map[string]any{"title": t.P.Title}, nil })
	})
	op("title_update", 0, "Changes the title screen. Give only what changes; an empty file takes that part away. The game's title shows a video, not a live scene: the editor's Title tab films a cutscene or converts a video for it.", func(_ context.Context, c *Call, in struct {
		Off      *bool         `json:"off" doc:"Leaves it all out of builds."`
		Logo     *string       `json:"logo" doc:"A .png in place of the game's logo."`
		Video    *string       `json:"video" doc:"A .webm: AV1, 1920 x 1080, 60 frames a second, 8 bits, no sound."`
		VideoOf  *string       `json:"videoOf" doc:"What it shows, in words, for the editor."`
		Scene    *string       `json:"scene" doc:"The same video with no logo in it, to put one in: a loop of up to 30 s is repeated. Empty: no logo in the video."`
		Mark     *TitleMark    `json:"mark" doc:"The logo that goes into the video, over the scene. Moving it changes the video only once it is made again: the editor's Title tab does that (Put it in the video). An empty file takes it away."`
		Made     *string       `json:"made" doc:"Kept by the editor: what the video was made of."`
		Music    *string       `json:"music" doc:"A .wav or .ogg of at most 16 MB and 20 minutes."`
		MusicFor *string       `json:"musicFor" doc:"Leave it out: the title's own music is kept still and this plays. Or another of the game's streams, of one or two channels, to replace wherever the game plays it (data_files prefix Sound/Resource/Stream/)."`
		Entry    *TitleEntry   `json:"entry" doc:"One more line of the menu; an empty label takes it away."`
		Layers   *[]TitleLayer `json:"layers" doc:"All of them, the lowest first."`
	}) (any, error) {
		dir := c.S.Dir()
		return c.S.Edit(c.By, "Change title screen", func(t *Tx) (any, error) {
			if t.P.Title == nil {
				t.P.Title = &Title{Layers: []TitleLayer{}}
			}
			x := t.P.Title
			file := func(to, from *string, name string, most int64, good map[string]string) error {
				if from == nil {
					return nil
				}
				if *from == "" {
					*to = ""
					return nil
				}
				n, err := bring(dir, *from, name+"-"+NewID("")[:6], most, good)
				if err == nil {
					*to = n
				}
				return err
			}
			png := map[string]string{".png": "\x89PNG"}
			if err := file(&x.Logo, in.Logo, "title-logo", 32<<20, png); err != nil {
				return nil, err
			}
			if err := file(&x.Video, in.Video, "title-video", 800<<20, map[string]string{".webm": "\x1a\x45\xdf\xa3"}); err != nil {
				return nil, err
			}
			if err := file(&x.Scene, in.Scene, "title-scene", 800<<20, map[string]string{".webm": "\x1a\x45\xdf\xa3"}); err != nil {
				return nil, err
			}
			if m := in.Mark; m != nil && m.File == "" {
				x.Mark = nil
			} else if m != nil {
				if m.Width == 0 {
					m.Width = 800
				}
				if m.X < -0.5 || m.X > 1.5 || m.Y < -0.5 || m.Y > 1.5 || m.Width < 40 || m.Width > 3840 || m.From < 0 || m.From > 20 {
					return nil, Errf("bad_argument", "x and y go from 0 to 1 across the screen, width from 40 to 3840, from 0 to 20 seconds")
				}
				if err := file(&m.File, &m.File, "title-mark", 32<<20, png); err != nil {
					return nil, err
				}
				x.Mark = m
				if x.Logo == "" { // (the game's own logo would lie over it)
					x.Logo = "media/title-no-logo.png"
					f := filepath.Join(dir, "files", filepath.FromSlash(x.Logo))
					if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
						return nil, err
					}
					var b bytes.Buffer
					_ = png_.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 1024, 512)))
					if err := os.WriteFile(f, b.Bytes(), 0o644); err != nil {
						return nil, err
					}
				}
			}
			if in.Made != nil {
				x.Made = *in.Made
			}
			if err := file(&x.Music, in.Music, "title-music", 16<<20, map[string]string{".wav": "RIFF", ".ogg": "OggS"}); err != nil {
				return nil, err
			}
			if in.Off != nil {
				x.Off = *in.Off
			}
			if in.VideoOf != nil {
				x.VideoOf = *in.VideoOf
			}
			if in.MusicFor != nil {
				if !streamRe.MatchString(*in.MusicFor) {
					return nil, Errf("bad_argument", "%q is no stream's name", *in.MusicFor)
				}
				x.MusicFor = *in.MusicFor
			}
			if x.Music != "" && x.MusicFor == "" {
				x.MusicFor = "Dm_Title_0005"
			}
			if e := in.Entry; e != nil {
				if x.Entry = e; strings.TrimSpace(e.Label) == "" {
					x.Entry = nil
				} else if len([]rune(e.Label)) > 60 || len(e.Text) > 3000 || len(e.Head) > 80 {
					return nil, Errf("bad_argument", "a label is at most 60 characters, a page 3000")
				}
			}
			if in.Layers != nil {
				if len(*in.Layers) > 24 {
					return nil, Errf("limit", "at most 24 texts and pictures")
				}
				l := append([]TitleLayer{}, *in.Layers...)
				for i := range l {
					y := &l[i]
					if y.X < -0.5 || y.X > 1.5 || y.Y < -0.5 || y.Y > 1.5 {
						return nil, Errf("bad_argument", "x and y go from 0 to 1 across the screen")
					}
					switch y.Kind {
					case "text":
						if y.Size == 0 {
							y.Size = 40
						}
						if y.Color == "" {
							y.Color = "#ffffff"
						}
						if _, err := geom.Color(y.Color); err != nil || len(y.Text) > 400 || y.Size < 8 || y.Size > 300 {
							return nil, Errf("bad_argument", "a text is at most 400 characters, 8 to 300 high, in a colour #rrggbb")
						}
					case "image":
						if y.Size == 0 {
							y.Size = 400
						}
						if y.Size < 8 || y.Size > 3840 {
							return nil, Errf("bad_argument", "a picture is 8 to 3840 wide")
						}
						n, err := bring(dir, y.File, "title-picture-"+NewID("")[:6], 32<<20, png)
						if err != nil {
							return nil, err
						}
						y.File = n
					default:
						return nil, Errf("bad_argument", "a layer is a text or an image")
					}
				}
				x.Layers = l
			}
			return x, nil
		})
	})
}
