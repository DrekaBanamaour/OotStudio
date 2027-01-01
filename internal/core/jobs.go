package core

import (
	"context"
	"runtime/debug"
	"sort"
	"sync"
	"time"
)

// Job is long work (a map export, a build): started by an operation, watched with job_status.
type Job struct {
	ID      string   `json:"id"`
	Kind    string   `json:"kind"`
	State   string   `json:"state"` // running, done, failed, cancelled
	Lines   []string `json:"log"`
	Result  any      `json:"result,omitempty"`
	Error   *Error   `json:"error,omitempty"`
	Seconds float64  `json:"seconds"`
	start   time.Time
	cancel  context.CancelFunc
	done    chan struct{}
}

// Jobs are the studio's.
type Jobs struct {
	mu sync.Mutex
	m  map[string]*Job
	s  *Studio
}

func newJobs(s *Studio) *Jobs { return &Jobs{m: map[string]*Job{}, s: s} }

// Run starts f, or joins the job of that key already running.
func (j *Jobs) Run(kind, key string, f func(ctx context.Context, say func(string)) (any, error)) *Job {
	j.mu.Lock()
	defer j.mu.Unlock()
	id := kind + ":" + key
	if o := j.m[id]; o != nil && o.State == "running" {
		return o
	}
	ctx, cancel := context.WithCancel(context.Background())
	o := &Job{ID: id, Kind: kind, State: "running", Lines: []string{}, start: time.Now(), cancel: cancel, done: make(chan struct{})}
	j.m[id] = o
	say := func(l string) {
		j.mu.Lock()
		o.Lines = append(o.Lines, l)
		if len(o.Lines) > 200 {
			o.Lines = o.Lines[len(o.Lines)-200:]
		}
		j.mu.Unlock()
		j.s.Emit("job", "", map[string]any{"id": id, "kind": kind, "state": "running", "line": l})
	}
	go func() {
		defer cancel()
		r, err := f(ctx, say)
		j.mu.Lock()
		o.Result, o.State, o.Seconds = r, "done", time.Since(o.start).Seconds()
		if err != nil {
			o.State, o.Error = "failed", AsError(err)
			if ctx.Err() != nil {
				o.State = "cancelled"
			}
		}
		st := o.State
		j.mu.Unlock()
		close(o.done)
		if o.Seconds > 1 {
			go debug.FreeOSMemory()
		}
		j.s.Emit("job", "", map[string]any{"id": id, "kind": kind, "state": st, "error": o.Error})
	}()
	return o
}

// AsError is any error as one with a code.
func AsError(err error) *Error {
	if e, ok := err.(*Error); ok {
		return e
	}
	return Errf("failed", "%v", err)
}

// Wait waits up to d and gives a copy of the job as it is then.
func (j *Jobs) Wait(ctx context.Context, id string, d time.Duration) (*Job, error) {
	j.mu.Lock()
	o := j.m[id]
	j.mu.Unlock()
	if o == nil {
		return nil, Errf("not_found", "no job %s", id)
	}
	select {
	case <-o.done:
	case <-time.After(d):
	case <-ctx.Done():
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	c := *o
	c.Lines = append([]string(nil), o.Lines...)
	if c.State == "running" {
		c.Seconds = time.Since(o.start).Seconds()
	}
	return &c, nil
}

// Cancel stops a job.
func (j *Jobs) Cancel(id string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if o := j.m[id]; o != nil {
		o.cancel()
		return nil
	}
	return Errf("not_found", "no job %s", id)
}

// List gives every job, the running first.
func (j *Jobs) List() []map[string]any {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := []map[string]any{}
	for _, o := range j.m {
		out = append(out, map[string]any{"id": o.ID, "kind": o.Kind, "state": o.State})
	}
	sort.Slice(out, func(a, b int) bool { return out[a]["state"].(string) > out[b]["state"].(string) })
	return out
}
