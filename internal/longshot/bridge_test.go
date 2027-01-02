package longshot

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"ootstudio/internal/core"
)

// serveFake answers as the game's control bridge does: events between replies, tickets for mod_eval.
func serveFake(c io.ReadWriteCloser, sets chan<- string) {
	r := bufio.NewReader(c)
	jobs, n := map[int]string{}, 0
	for {
		l, err := r.ReadBytes('\n')
		if err != nil {
			return
		}
		var q map[string]any
		_ = json.Unmarshal(l, &q)
		a := map[string]any{"id": q["id"], "ok": true, "frame": 100}
		switch q["cmd"] {
		case "status":
			a["fps"], a["state"], a["map"] = 60, "play", "Field_Child"
			_, _ = c.Write([]byte("{\"event\":\"log\",\"sub\":1,\"line\":\"hi\"}\n"))
		case "option_set":
			sets <- q["name"].(string)
		case "mod_eval":
			n++
			jobs[n] = q["code"].(string)
			a["ticket"] = n
		case "mod_job":
			t := int(q["ticket"].(float64))
			a["state"] = "done"
			switch {
			case strings.Contains(jobs[t], `call("phase"`):
				a["value"] = map[string]any{"phase": "in scene", "scene": "attic", "error": nil}
			case strings.Contains(jobs[t], `call("bad"`):
				a["error"] = map[string]any{"message": "no live call bad"}
			default:
				a["value"] = map[string]any{"code": jobs[t]}
			}
		case "silent":
			continue
		default:
			a = map[string]any{"id": q["id"], "ok": false, "error": "bad_request", "message": "no such command"}
		}
		b, _ := json.Marshal(a)
		if _, err := c.Write(append(b, '\n')); err != nil {
			return
		}
	}
}

func TestTheLiveLink(t *testing.T) {
	sets := make(chan string, 8)
	addr := `\\.\pipe\oot-studio-test`
	if runtime.GOOS == "windows" {
		go func() {
			for {
				c, err := listenPipe(addr)
				if err != nil {
					t.Error(err)
					return
				}
				go serveFake(c, sets)
			}
		}()
		time.Sleep(200 * time.Millisecond)
	} else {
		addr = filepath.Join(t.TempDir(), "s")
		l, err := net.Listen("unix", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				go serveFake(c, sets)
			}
		}()
	}
	h := 18
	a := New(t.TempDir())
	a.play.addr, a.play.modID = addr, "oot-studio/demo"
	a.play.envs = map[string]core.Environment{"attic": {Hour: &h}}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go a.watch(ctx)
	for _, want := range []string{"debug_tools", "clock_hour", "set_time"} { // (the clock is one of Longshot's cheats)
		select {
		case s := <-sets:
			if s != want {
				t.Error(s, want)
			}
		case <-time.After(12 * time.Second):
			t.Fatal("the scene's hour was not set: no "+want, a.Status(), a.Live().Log(20))
		}
	}
	if s := a.Status(); s.Phase != "in scene" || !s.Live {
		t.Errorf("%+v", s)
	}
	v, err := a.Live().Call(ctx, "movePlayer", map[string]any{"position": []float64{1, 2, 3}})
	if err != nil || !strings.Contains(js(v), "movePlayer") {
		t.Error(v, err)
	}
	if _, err := a.Live().Call(ctx, "bad", nil); err == nil || !strings.Contains(err.Error(), "no live call bad") {
		t.Error("the mod's error comes back", err)
	}
	if _, err := a.Live().Request(ctx, "nope", nil); core.AsError(err).Code != "game_bad_request" {
		t.Error(err)
	}
	b := a.Live().(live).get()
	if _, err := b.request(ctx, "silent", nil, 300*time.Millisecond); core.AsError(err).Code != "timeout" || b.alive() {
		t.Error("a game that does not answer is let go", err)
	}
	time.Sleep(3 * time.Second)
	if !a.Live().Connected() {
		t.Error("and connected to again")
	}
}
