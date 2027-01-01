package longshot

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"

	"ootstudio/internal/core"
)

// bridge is a client of the running game's control bridge: one JSON request a line, its reply a line. A line is read only
// after a request is written, never both at once: a Windows pipe opened for plain I/O holds a write up behind a read.
type bridge struct {
	mu   sync.Mutex
	conn io.ReadWriteCloser
	r    *bufio.Reader
	id   int
}

func dialBridge(addr string) (*bridge, error) {
	c, err := openPipe(addr)
	if err != nil {
		return nil, err
	}
	return &bridge{conn: c, r: bufio.NewReaderSize(c, 1<<20)}, nil
}

var errClosed = errors.New("the game closed the connection")

func (b *bridge) alive() bool { b.mu.Lock(); defer b.mu.Unlock(); return b.conn != nil }

func (b *bridge) close() {
	if b.conn == nil {
		return
	}
	c := b.conn
	go c.Close() // (closing waits for a read in progress)
}

// request sends a command and waits for its reply. After a timeout the connection is of no use and is closed.
func (b *bridge) request(ctx context.Context, cmd string, args map[string]any, wait time.Duration) (map[string]any, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn == nil {
		return nil, errClosed
	}
	b.id++
	id := b.id
	m := map[string]any{"id": id, "cmd": cmd}
	for k, v := range args {
		m[k] = v
	}
	line, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	if len(line) > 65000 {
		return nil, core.Errf("too_long", "a request of %d bytes: the game takes 65536", len(line))
	}
	type got struct {
		m   map[string]any
		err error
	}
	done := make(chan got, 1)
	conn, rd := b.conn, b.r
	go func() {
		if _, err := conn.Write(append(line, '\n')); err != nil {
			done <- got{nil, err}
			return
		}
		for {
			l, err := rd.ReadBytes('\n')
			if err != nil {
				done <- got{nil, err}
				return
			}
			var r map[string]any
			if json.Unmarshal(l, &r) != nil {
				continue
			}
			if n, ok := r["id"].(float64); ok && int(n) == id {
				done <- got{r, nil}
				return
			}
		}
	}()
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case g := <-done:
		if g.err != nil {
			b.close()
			b.conn = nil
			return nil, errClosed
		}
		if g.m["ok"] != true {
			code, _ := g.m["error"].(string)
			msg, _ := g.m["message"].(string)
			if msg == "" {
				msg = cmd + " was refused"
			}
			return nil, core.Errf("game_"+code, "%s", msg)
		}
		return g.m, nil
	case <-t.C:
	case <-ctx.Done():
	}
	b.close()
	b.conn = nil
	return nil, core.Errf("timeout", "the game did not answer %s", cmd)
}
