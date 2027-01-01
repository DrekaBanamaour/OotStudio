// Package server gives the studio's one set of operations to its two kinds of client: the editor's window (HTTP and
// events) and AI agents (the Model Context Protocol, mcp.go). It listens on this PC alone.
package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/geom"
)

// Server serves one studio.
type Server struct {
	S       *core.Studio
	Web     fs.FS
	Catalog func() string // where the game's exported models are
	Version string
	Port    int
	Show    func() // brings a window up

	mu       sync.Mutex
	sessions map[string]string
	lastMCP  time.Time
	texMu    sync.Mutex
	Codec    *Codec // for the window of its own, or nil
}

// LastMCP is when an agent last called.
func (s *Server) LastMCP() time.Time { s.mu.Lock(); defer s.mu.Unlock(); return s.lastMCP }

// local refuses requests that a web page elsewhere, or a name made to point here, could make.
func (s *Server) local(r *http.Request) bool {
	ok := func(host string) bool {
		h, _, err := net.SplitHostPort(host)
		if err != nil {
			h = host
		}
		return h == "127.0.0.1" || h == "localhost" || h == "::1"
	}
	if !ok(r.Host) {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || !ok(u.Host) || u.Port() != strconv.Itoa(s.Port) {
			return false
		}
	}
	return r.Header.Get("Sec-Fetch-Site") != "cross-site"
}

func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	e := core.AsError(err)
	c, ok := map[string]int{"not_found": 404, "needs_confirmation": 409, "conflict": 409}[e.Code]
	if !ok {
		c = 400
	}
	reply(w, c, map[string]any{"error": e})
}

// Handler is everything served.
func (s *Server) Handler() http.Handler {
	s.sessions = map[string]string{}
	m := http.NewServeMux()
	m.HandleFunc("GET /api/ping", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"app": "oot-studio", "version": s.Version, "pid": os.Getpid()})
	})
	m.HandleFunc("POST /api/show", func(w http.ResponseWriter, r *http.Request) {
		if s.Show != nil {
			s.Show()
		}
		reply(w, 200, map[string]any{"ok": true})
	})
	m.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, s.S.Full()) })
	m.HandleFunc("GET /api/ops", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, core.Ops()) })
	m.HandleFunc("POST /api/op/{name}", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
		if err != nil {
			fail(w, err)
			return
		}
		out, err := s.S.Do(r.Context(), "editor", r.PathValue("name"), b)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("X-Rev", strconv.Itoa(s.S.Rev()))
		if i, ok := out.(core.Image); ok {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(i.PNG)
			return
		}
		reply(w, 200, map[string]any{"result": out})
	})
	m.HandleFunc("GET /api/events", s.events)
	m.HandleFunc("POST /api/viewshot/{id}", func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
		if err == nil {
			s.S.ViewShotDone(r.PathValue("id"), b)
		}
		reply(w, 200, map[string]any{"ok": err == nil})
	})
	// (a model picked in the window: its bytes kept in the studio's folder, then imported by asset_import)
	m.HandleFunc("POST /api/upload/{name}", func(w http.ResponseWriter, r *http.Request) {
		n := filepath.Base(r.PathValue("name"))
		if e := strings.ToLower(filepath.Ext(n)); e != ".glb" && e != ".gltf" && e != ".png" && e != ".wav" && e != ".ogg" && e != ".webm" && e != ".mp3" && e != ".flac" && e != ".m4a" && e != ".aac" && e != ".opus" {
			fail(w, core.Errf("bad_argument", "a .glb, a .gltf, a .png, a .webm or a sound"))
			return
		}
		d := filepath.Join(s.S.Root, "cache", "uploads")
		_ = os.MkdirAll(d, 0o755)
		f := filepath.Join(d, core.NewID("")+"-"+n)
		o, err := os.Create(f)
		if err == nil {
			_, err = io.Copy(o, http.MaxBytesReader(w, r.Body, 400<<20))
			o.Close()
		}
		if err != nil {
			fail(w, err)
			return
		}
		reply(w, 200, map[string]any{"file": f})
	})
	m.HandleFunc("GET /api/shape", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		n := func(k string) float64 { v, _ := strconv.ParseFloat(q.Get(k), 64); return v }
		size := geom.V3{n("x"), n("y"), n("z")}
		if !(size[0] > 0 && size[1] > 0 && size[2] > 0) {
			http.Error(w, "size", 400)
			return
		}
		g, err := geom.Shape(q.Get("shape"), size, n("tile"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write(g.Encode())
	})
	m.HandleFunc("GET /api/colliders", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		n := func(k string) float64 { v, _ := strconv.ParseFloat(q.Get(k), 64); return v }
		out := []any{}
		for _, b := range geom.ShapeSolids(q.Get("shape"), geom.V3{n("x"), n("y"), n("z")}) {
			out = append(out, map[string]any{"position": b.Center, "rotation": b.Rotation, "size": b.Size})
		}
		reply(w, 200, out)
	})
	m.HandleFunc("GET /api/pattern", func(w http.ResponseWriter, r *http.Request) {
		c, err := geom.Color(r.URL.Query().Get("color"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		b, nm, _ := geom.Textures(r.URL.Query().Get("name"), c, 0.8)
		if r.URL.Query().Get("map") == "normal" {
			b = nm
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "max-age=86400")
		_, _ = w.Write(b)
	})
	m.HandleFunc("GET /api/map/{name}", func(w http.ResponseWriter, r *http.Request) {
		d := s.S.Engine.MapIfReady(r.PathValue("name"))
		if d == nil {
			fail(w, core.Errf("not_found", "not exported"))
			return
		}
		reply(w, 200, d)
	})
	m.HandleFunc("GET /project/", func(w http.ResponseWriter, r *http.Request) {
		s.file(w, r, s.S.Dir(), strings.TrimPrefix(r.URL.Path, "/project/"), "meshes/", "textures/", "terrain/", "files/media/", "music/")
	})
	m.HandleFunc("GET /catalog/", func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/catalog/")
		if f, ok := strings.CutPrefix(rel, "game/models/"); ok && s.Catalog() != "" && filepath.IsLocal(f) {
			if b := tinted(filepath.Join(s.Catalog(), "game", "models", f), filepath.Join(s.Catalog(), "tints", strings.TrimSuffix(f, ".glb")+".json")); b != nil {
				w.Header().Set("Content-Type", "model/gltf-binary")
				w.Header().Set("Cache-Control", "no-cache")
				_, _ = w.Write(b)
				return
			}
		}
		s.file(w, r, s.Catalog(), rel, "game/models/")
	})
	m.HandleFunc("GET /tex/{name}", s.texture)
	// (Majora's Mask 3D's own models and textures, as they are, for the window to show)
	m.HandleFunc("GET /api/majora/{what}", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var b []byte
		var err error
		t := "model/gltf-binary"
		switch r.PathValue("what") {
		case "model":
			b, err = s.S.MMModel(q.Get("kind"), q.Get("from"))
		case "texture":
			b, err = s.S.MMTexture(q.Get("kind"), q.Get("from"), q.Get("key"))
			t = "image/png"
		default:
			http.NotFound(w, r)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", t)
		w.Header().Set("Cache-Control", "max-age=3600")
		_, _ = w.Write(b)
	})
	if s.Codec != nil {
		s.Codec.routes(m)
	}
	m.HandleFunc("/mcp", s.mcp)
	files := http.FileServerFS(s.Web)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { // (never kept: a newer studio has a newer page at the same address)
		w.Header().Set("Cache-Control", "no-store")
		files.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.local(r) {
			http.Error(w, "OOT Studio answers this PC alone", http.StatusForbidden)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		m.ServeHTTP(w, r)
	})
}

// file serves one file under root, in one of the folders named.
func (s *Server) file(w http.ResponseWriter, r *http.Request, root, rel string, in ...string) {
	ok := false
	for _, p := range in {
		ok = ok || strings.HasPrefix(rel, p)
	}
	if !ok || root == "" || !filepath.IsLocal(filepath.FromSlash(rel)) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(root, filepath.FromSlash(rel)))
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "no events", 500)
		return
	}
	c, cancel := s.S.Subscribe()
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, ": hello\n\n")
	fl.Flush()
	t := time.NewTicker(8 * time.Second)
	defer t.Stop()
	for {
		select {
		case e := <-c:
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-t.C:
			fmt.Fprintf(w, "data: {\"type\":\"beat\",\"rev\":%d}\n\n", s.S.Rev())
		case <-r.Context().Done():
			return
		}
		fl.Flush()
	}
}

// texture serves one of the game's exported textures, small enough for a viewport of thousands of them.
func (s *Server) texture(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("name"))
	most, _ := strconv.Atoi(r.URL.Query().Get("max"))
	if most < 16 || most > 4096 {
		most = 512
	}
	src := filepath.Join(s.Catalog(), "game", "textures", name)
	small := filepath.Join(filepath.Dir(s.Catalog()), "small", strconv.Itoa(most), name)
	i, err := os.Stat(src)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if o, err := os.Stat(small); err != nil || o.ModTime().Before(i.ModTime()) {
		s.texMu.Lock()
		err := shrink(src, small, most)
		s.texMu.Unlock()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	d, err := os.ReadFile(small)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(d))
	w.Header().Set("Cache-Control", "max-age=3600")
	_, _ = w.Write(d)
}

func shrink(from, to string, most int) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return err
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	k := 1
	for max(w, h)/k > most {
		k *= 2
	}
	var out image.Image = src
	alpha := false
	if k > 1 {
		m := image.NewNRGBA(image.Rect(0, 0, max(1, w/k), max(1, h/k)))
		nr, _ := src.(*image.NRGBA)
		for y := 0; y < m.Rect.Dy(); y++ {
			for x := 0; x < m.Rect.Dx(); x++ {
				var c [4]int
				n := 0
				for j := 0; j < k && y*k+j < h; j += max(1, k/4) {
					for i := 0; i < k && x*k+i < w; i += max(1, k/4) {
						var p color.NRGBA
						if nr != nil {
							p = nr.NRGBAAt(nr.Rect.Min.X+x*k+i, nr.Rect.Min.Y+y*k+j)
						} else {
							p = color.NRGBAModel.Convert(src.At(src.Bounds().Min.X+x*k+i, src.Bounds().Min.Y+y*k+j)).(color.NRGBA)
						}
						c[0] += int(p.R)
						c[1] += int(p.G)
						c[2] += int(p.B)
						c[3] += int(p.A)
						n++
					}
				}
				q := color.NRGBA{uint8(c[0] / n), uint8(c[1] / n), uint8(c[2] / n), uint8(c[3] / n)}
				alpha = alpha || q.A < 250
				m.SetNRGBA(x, y, q)
			}
		}
		out = m
	} else {
		alpha = true
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	if alpha {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, out)
	} else { // (browsers read the picture's own bytes, not its name)
		err = jpeg.Encode(&buf, out, &jpeg.Options{Quality: 88})
	}
	if err != nil {
		return err
	}
	return os.WriteFile(to, buf.Bytes(), 0o644)
}
