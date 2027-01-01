package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"ootstudio/internal/core"
)

// Codec has videos written and read for the studio's window. The title's video is AV1, and Windows has a writer of it in
// Edge: a page of the studio's (web/src/codec.js) does the work there out of sight, and ends with it.
type Codec struct {
	Open  func(page string) (stop func(), err error) // starts the page out of sight
	Frame func(t float64) []byte                     // a picture of what is filmed
	Page  string
	Root  string

	one  sync.Mutex // one at a time
	mu   sync.Mutex
	job  []byte
	file string
	tell func(float64)
	end  chan error
	last time.Time
}

var errStopped = errors.New("stopped")

// Do runs a job; its answer is the path of the file made.
func (c *Codec) Do(job []byte, tell func(float64)) ([]byte, error) {
	c.one.Lock()
	defer c.one.Unlock()
	var j struct {
		What string `json:"what"`
		File string `json:"file"`
	}
	if err := json.Unmarshal(job, &j); err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.job, c.file, c.tell, c.end, c.last = job, "", tell, make(chan error, 1), time.Now()
	end := c.end
	c.mu.Unlock()
	stop, err := c.Open(c.Page)
	if err != nil {
		return nil, err
	}
	defer stop()
	for {
		select {
		case err := <-end:
			if err != nil {
				return nil, err
			}
			c.mu.Lock()
			defer c.mu.Unlock()
			return []byte(c.file), nil
		case <-time.After(5 * time.Second):
			c.mu.Lock()
			quiet := time.Since(c.last)
			c.mu.Unlock()
			if quiet > 90*time.Second {
				return nil, errors.New("the video writer (Edge, out of sight) did not answer")
			}
		}
	}
}

// Stop ends the job at work.
func (c *Codec) Stop() { c.done(errStopped) }

func (c *Codec) done(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.end != nil {
		select {
		case c.end <- err:
		default:
		}
	}
}

func (c *Codec) routes(m *http.ServeMux) {
	seen := func(w http.ResponseWriter) {
		c.mu.Lock()
		c.last = time.Now()
		c.mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
	}
	m.HandleFunc("GET /api/codec/job", func(w http.ResponseWriter, _ *http.Request) {
		seen(w)
		c.mu.Lock()
		defer c.mu.Unlock()
		_, _ = w.Write(c.job)
	})
	m.HandleFunc("GET /api/codec/file", func(w http.ResponseWriter, r *http.Request) {
		seen(w)
		var j struct {
			File string `json:"file"`
		}
		c.mu.Lock()
		_ = json.Unmarshal(c.job, &j)
		c.mu.Unlock()
		if j.File == "" {
			http.NotFound(w, r)
			return
		}
		http.ServeFile(w, r, j.File)
	})
	m.HandleFunc("GET /api/codec/frame", func(w http.ResponseWriter, r *http.Request) {
		seen(w)
		t, _ := strconv.ParseFloat(r.URL.Query().Get("t"), 64)
		b := c.Frame(t)
		if b == nil {
			http.Error(w, "the window gave no picture", 500)
			return
		}
		_, _ = w.Write(b)
	})
	m.HandleFunc("POST /api/codec/tell", func(w http.ResponseWriter, r *http.Request) {
		seen(w)
		b, _ := io.ReadAll(io.LimitReader(r.Body, 100))
		k, _ := strconv.ParseFloat(string(b), 64)
		c.mu.Lock()
		tell := c.tell
		c.mu.Unlock()
		if tell != nil {
			tell(k)
		}
	})
	m.HandleFunc("POST /api/codec/done", func(w http.ResponseWriter, r *http.Request) {
		seen(w)
		if e := r.URL.Query().Get("error"); e != "" {
			c.done(errors.New(e))
			return
		}
		d := filepath.Join(c.Root, "cache", "uploads")
		_ = os.MkdirAll(d, 0o755)
		p := filepath.Join(d, core.NewID("")+"-title"+filepath.Ext(r.URL.Query().Get("name")))
		o, err := os.Create(p)
		if err == nil {
			_, err = io.Copy(o, r.Body)
			if e := o.Close(); err == nil {
				err = e
			}
		}
		c.mu.Lock()
		c.file = p
		c.mu.Unlock()
		c.done(err)
	})
}
