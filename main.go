// OOT Studio: a development environment for the Ocarina of Time remake on Longshot.
//
//	OOT Studio.exe                the editor
//	OOT Studio.exe --mcp          an MCP server on standard input and output, for a client that starts its servers: it
//	                              passes on to the running editor, starting it when none runs
//	OOT Studio.exe --headless     the editor's server with no window
package main

import (
	"bufio"
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"ootstudio/internal/core"
	"ootstudio/internal/longshot"
	"ootstudio/internal/native"
	"ootstudio/internal/server"
	"ootstudio/internal/update"
)

//go:embed all:web/dist
var web embed.FS

const version = "1.7.0"

// The port agents are told of; another is taken only when some other program has it.
const usualPort = 47820

// (a window belongs to the program's first thread)
func init() { runtime.LockOSThread() }

func main() {
	old := flag.Bool("web", false, "the window of before, in Edge")
	take := flag.Bool("take", false, "take the place of a studio that runs without its window")
	script := flag.String("script", "", "")
	app := flag.String("app", "", "with --mcp: the studio to start when none runs")
	mcp := flag.Bool("mcp", false, "serve MCP on standard input and output")
	headless := flag.Bool("headless", false, "no window")
	data := flag.String("data", "", "the studio's data folder")
	port := flag.Int("port", usualPort, "the port to listen on")
	test := flag.Bool("selftest", false, "try everything the studio needs of Longshot, and write data/selftest/report.txt")
	noPlay := flag.Bool("no-play", false, "selftest: leave the game out")
	linkTest := flag.Bool("connect-test", false, "prove the link to the game's files, and write data/connection/report.txt; starts no game")
	land := flag.Bool("terrain-test", false, "make a terrain, start the game in it and see whether Link stands on it; writes data/terraintest/report.txt")
	pad := flag.Bool("pad-test", false, "with --terrain-test: first ask the game which ways make a thing solid")
	area := flag.Bool("zone-test", false, "make an area of its own, start the game in it and go in and out by its doors; writes data/zonetest/report.txt")
	areaParts := flag.Bool("zone-parts", false, "with --zone-test: first start the game with each part of an area alone")
	look := flag.Bool("zone-look", false, "write down what the game has for a map, in data/zonelook/report.txt; starts no game")
	toClaude := flag.Bool("connect-claude", false, "add the studio's tools to the Claude desktop app's settings; writes data/connect-claude.txt")
	songs := flag.Bool("song-test", false, "play a new song on the ocarina in the running game, and show it a map picture of the studio's; writes data/songtest/report.txt")
	gameLooks := flag.Bool("game-look", false, "write down how the game keeps its songs and its map pictures, in data/gamelook/report.txt; starts no game")
	flag.Parse()
	debug.SetGCPercent(50)
	longshot.OwnShaders()
	exe, _ := os.Executable()
	if *data == "" {
		*data = filepath.Join(filepath.Dir(exe), "data")
	}
	root, err := filepath.Abs(*data)
	if err != nil {
		die(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		die(err)
	}
	if *mcp {
		if isExe(*app) {
			exe = *app
		}
		stdio(exe, root)
		return
	}
	if *linkTest {
		if !connectTest(root) {
			os.Exit(1)
		}
		return
	}
	if *area {
		if !zoneTest(root, *areaParts) {
			os.Exit(1)
		}
		return
	}
	if *toClaude {
		if !connectClaude(root) {
			os.Exit(1)
		}
		return
	}
	if *songs {
		if !songTest(root) {
			os.Exit(1)
		}
		return
	}
	if *gameLooks {
		if !gameLook(root) {
			os.Exit(1)
		}
		return
	}
	if *look {
		if !zoneLook(root) {
			os.Exit(1)
		}
		return
	}
	if *land {
		if !terrainTest(root, *pad) {
			os.Exit(1)
		}
		return
	}
	if *test {
		selftest(root, !*noPlay)
		return
	}
	if f, err := os.OpenFile(filepath.Join(root, "studio.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644); err == nil {
		log.SetOutput(io.MultiWriter(f, os.Stderr))
	}
	if at, pid, v := runningBuild(root); at != 0 && (v != version || *take) && pid > 0 && pid != os.Getpid() {
		// (another version is open: this one takes its place. Every change is on the disk as it is made.)
		if p, err := os.FindProcess(pid); err == nil && p.Kill() == nil {
			for i := 0; i < 20 && running(root) != 0; i++ {
				time.Sleep(200 * time.Millisecond)
			}
		}
	}
	if at := running(root); at != 0 {
		_, _ = http.Post(fmt.Sprintf("http://127.0.0.1:%d/api/show", at), "application/json", nil)
		return
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*port))
	if err != nil {
		if l, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			die(err)
		}
	}
	at := l.Addr().(*net.TCPAddr).Port
	eng := longshot.New(root)
	st, err := core.NewStudio(root, eng)
	if err != nil {
		die(err)
	}
	st.Updater = update.New(exe, root, version, func(p string) error {
		c := exec.Command(p, "--take", "--data", root)
		c.Dir = filepath.Dir(p)
		detach(c)
		return c.Start()
	})
	st.Updater.Tidy()
	sweep(filepath.Join(root, "cache", "uploads"), 48*time.Hour)
	st.OpenLast()
	dist, _ := fs.Sub(web, "web/dist")
	srv := &server.Server{S: st, Web: dist, Catalog: eng.CatalogDir, Version: version, Port: at}
	page := fmt.Sprintf("http://127.0.0.1:%d/", at)
	closed := make(chan struct{}, 8)
	var open sync.Mutex
	up := false // the window of its own is there
	srv.Show = func() {
		open.Lock()
		defer open.Unlock()
		if up {
			native.Show()
			return
		}
		c := exec.Command(exe, "--take", "--data", root)
		detach(c)
		_ = c.Start()
	}
	srv.Codec = &server.Codec{Page: page + "codec.html", Root: root, Frame: native.Frame, Open: func(p string) (func(), error) { return hiddenPage(p, root) }}
	b, _ := json.Marshal(map[string]int{"port": at, "pid": os.Getpid()})
	inst := filepath.Join(root, "instance.json")
	_ = os.WriteFile(inst, b, 0o644)
	defer os.Remove(inst)
	log.Printf("OOT Studio %s: %s, MCP at %smcp", version, page, page)
	files := srv.Handler()
	h := &http.Server{Handler: files, ReadHeaderTimeout: 10 * time.Second}
	if *headless {
		die(h.Serve(l))
	}
	go func() { die(h.Serve(l)) }()
	busy := func() bool { return time.Since(srv.LastMCP()) < 10*time.Minute || eng.Status().Playing }
	if !*old {
		keep := filepath.Join(root, "window.json")
		remember(keep, "url", page+"mcp")
		_ = os.MkdirAll(filepath.Join(root, "cache", "uploads"), 0o755)
		_ = os.MkdirAll(filepath.Join(root, "cache", "thumbs"), 0o755)
		up = true
		core.MakesMusic = true
		code := native.Run(native.Core{S: st, Web: files, Codec: srv.Codec.Do, Stop: srv.Codec.Stop}, version, keep, *script)
		open.Lock()
		up = false
		open.Unlock()
		if code == 0 {
			// (its window closed: the studio ends, but not under an agent at work or a playtest)
			for busy() {
				time.Sleep(2 * time.Second)
			}
			return
		}
		log.Printf("the window could not open (%d): the page is shown in a browser's window instead", code)
	}
	srv.Show = func() { openWindow(page, root, closed) }
	srv.Show()
	for range closed {
		for {
			time.Sleep(2 * time.Second)
			if st.Clients() > 0 {
				break
			}
			if !busy() {
				return
			}
		}
	}
}

// sweep removes what was on its way into projects some days ago: each project has its own copy.
func sweep(dir string, old time.Duration) {
	l, _ := os.ReadDir(dir)
	for _, e := range l {
		if i, err := e.Info(); err == nil && !e.IsDir() && time.Since(i.ModTime()) > old {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// remember sets one of the window's own settings.
func remember(file, key, value string) {
	m := map[string]any{}
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	m[key] = value
	b, _ := json.MarshalIndent(m, "", " ")
	_ = os.WriteFile(file, b, 0o644)
}

func die(err error) {
	log.Print(err)
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

// running is the port of a studio on this data folder, or 0.
func running(root string) int {
	at, _, _ := runningBuild(root)
	return at
}

// runningBuild also gives its process and its version.
func runningBuild(root string) (int, int, string) {
	var i struct {
		Port int `json:"port"`
	}
	b, err := os.ReadFile(filepath.Join(root, "instance.json"))
	if err != nil || json.Unmarshal(b, &i) != nil || i.Port == 0 {
		return 0, 0, ""
	}
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", i.Port))
	if err != nil {
		return 0, 0, ""
	}
	defer r.Body.Close()
	var p struct {
		App     string `json:"app"`
		Version string `json:"version"`
		PID     int    `json:"pid"`
	}
	if json.NewDecoder(r.Body).Decode(&p) != nil || p.App != "oot-studio" {
		return 0, 0, ""
	}
	return i.Port, p.PID, p.Version
}

func isExe(p string) bool { i, err := os.Stat(p); return p != "" && err == nil && i.Mode().IsRegular() }

// stdio passes JSON-RPC lines on to the running studio.
func stdio(exe, root string) {
	at := func() (int, error) {
		if p := running(root); p != 0 {
			return p, nil
		}
		c := exec.Command(exe, "--data", root)
		detach(c)
		if err := c.Start(); err != nil {
			return 0, err
		}
		_ = c.Process.Release()
		for i := 0; i < 60; i++ {
			time.Sleep(250 * time.Millisecond)
			if p := running(root); p != 0 {
				return p, nil
			}
		}
		return 0, errors.New("OOT Studio did not start")
	}
	var mu sync.Mutex // (of the output and the session)
	session := ""
	send := func(line []byte) {
		var m struct {
			ID json.RawMessage `json:"id"`
		}
		_ = json.Unmarshal(line, &m)
		b, err := func() ([]byte, error) {
			p, err := at()
			if err != nil {
				return nil, err
			}
			q, err := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/mcp", p), bytes.NewReader(line))
			if err != nil {
				return nil, err
			}
			q.Header.Set("Content-Type", "application/json")
			mu.Lock()
			if session != "" {
				q.Header.Set("Mcp-Session-Id", session)
			}
			mu.Unlock()
			r, err := http.DefaultClient.Do(q)
			if err != nil {
				return nil, err
			}
			defer r.Body.Close()
			if s := r.Header.Get("Mcp-Session-Id"); s != "" {
				mu.Lock()
				session = s
				mu.Unlock()
			}
			return io.ReadAll(r.Body)
		}()
		if err != nil {
			if len(m.ID) == 0 {
				return
			}
			b, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32603, "message": err.Error()}})
		}
		if b = bytes.TrimSpace(b); len(b) > 0 {
			mu.Lock()
			_, _ = os.Stdout.Write(append(b, '\n'))
			mu.Unlock()
		}
	}
	var wg sync.WaitGroup
	r := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		l, err := r.ReadBytes('\n')
		if l = bytes.TrimSpace(l); len(l) > 0 {
			if strings.Contains(string(l), `"initialize"`) {
				send(l) // (first, for its session)
			} else {
				wg.Add(1)
				go func() { defer wg.Done(); send(l) }()
			}
		}
		if err != nil {
			break
		}
	}
	wg.Wait()
}
