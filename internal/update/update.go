// Package update brings the studio up to date by itself, from the releases of its repository on GitHub.
package update

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Repo is where its versions are published.
const Repo = "DrekaBanamaour/OotStudio"

// Status is what is known about a newer version.
type Status struct {
	Version string  `json:"version"`           // the one that runs
	Newest  string  `json:"newest,omitempty"`  // the newest published
	Newer   bool    `json:"newer"`             // that is newer than this one
	Notes   string  `json:"notes,omitempty"`   // what is new in it
	Size    int64   `json:"size,omitempty"`    // what there is to fetch
	State   string  `json:"state"`             // "", checking, fetching, ready
	At      float64 `json:"at,omitempty"`      // how far fetching is, 0 to 1
	Problem string  `json:"problem,omitempty"` // why the last look or fetch failed
	Checked string  `json:"checked,omitempty"`
}

// Updater looks for newer versions and puts them in place.
type Updater struct {
	Exe, Root, Version string
	Restart            func(exe string) error // starts the new one, which takes this one's place
	API                string                 // (tests)
	mu                 sync.Mutex
	st                 Status
	url, sum           string
	busy               bool
}

// New makes one for the program running now.
func New(exe, root, version string, restart func(string) error) *Updater {
	return &Updater{Exe: exe, Root: root, Version: version, Restart: restart, API: "https://api.github.com/repos/" + Repo + "/releases/latest", st: Status{Version: version}}
}

// Status is what is known now.
func (u *Updater) Status() Status { u.mu.Lock(); defer u.mu.Unlock(); return u.st }

func (u *Updater) set(f func(*Status)) { u.mu.Lock(); f(&u.st); u.mu.Unlock() }

// Newer: version a is newer than b (1.10.0 is newer than 1.9.2).
func Newer(a, b string) bool {
	p := func(s string) (o [3]int) {
		for i, x := range strings.SplitN(strings.TrimPrefix(strings.TrimSpace(s), "v"), ".", 3) {
			o[i], _ = strconv.Atoi(x)
		}
		return
	}
	x, y := p(a), p(b)
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}

// Check asks GitHub for the newest version. Nothing of the player's goes with it.
func (u *Updater) Check(ctx context.Context) (Status, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	u.set(func(s *Status) {
		if s.State == "" {
			s.State = "checking"
		}
	})
	err := u.check(ctx)
	u.set(func(s *Status) {
		if s.State == "checking" {
			s.State = ""
		}
		s.Problem = ""
		if err != nil {
			s.Problem = err.Error()
		} else {
			s.Checked = time.Now().Format(time.RFC3339)
		}
	})
	return u.Status(), err
}

func (u *Updater) get(ctx context.Context, url, accept string) (*http.Response, error) {
	q, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("User-Agent", "OOT-Studio/"+u.Version)
	q.Header.Set("Accept", accept)
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		return nil, errors.New("GitHub could not be reached: is this PC online?")
	}
	return r, nil
}

func (u *Updater) check(ctx context.Context) error {
	r, err := u.get(ctx, u.API, "application/vnd.github+json")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case 200:
	case 404:
		return errors.New("no version is published yet, or the repository is private")
	case 403, 429:
		return errors.New("GitHub asks to wait a while before looking again")
	default:
		return fmt.Errorf("GitHub answered %s", r.Status)
	}
	var d struct {
		Tag    string `json:"tag_name"`
		Body   string `json:"body"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&d); err != nil {
		return errors.New("GitHub's answer could not be read")
	}
	v := strings.TrimPrefix(d.Tag, "v")
	url, sum, size := "", "", int64(0)
	for _, a := range d.Assets {
		if strings.EqualFold(a.Name, "OOT-Studio.exe.gz") && strings.HasPrefix(a.URL, "https://github.com/") {
			url, size, sum = a.URL, a.Size, strings.TrimPrefix(a.Digest, "sha256:")
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.url, u.sum = url, sum
	u.st.Newest, u.st.Notes, u.st.Size = v, strings.TrimSpace(d.Body), size
	u.st.Newer = url != "" && len(sum) == 64 && Newer(v, u.Version)
	return nil
}

var ours = regexp.MustCompile(`(?i)^OOT Studio( \d+\.\d+\.\d+)?\.exe$`)

// place is where the studio lives from now on: one name that stays, beside the one that runs.
func (u *Updater) place() string {
	if d, n := filepath.Split(u.Exe); ours.MatchString(n) {
		return filepath.Join(d, "OOT Studio.exe")
	}
	return u.Exe
}

// Install fetches the newest version, checks that it is whole, puts it in place and starts it. The version before is
// kept in data/previous.
func (u *Updater) Install(ctx context.Context) error {
	u.mu.Lock()
	if u.busy {
		u.mu.Unlock()
		return errors.New("it is being fetched already")
	}
	if !u.st.Newer {
		u.mu.Unlock()
		return errors.New("this is the newest version")
	}
	u.busy = true
	url, sum, size, v := u.url, u.sum, u.st.Size, u.st.Newest
	u.st.State, u.st.At, u.st.Problem = "fetching", 0, ""
	u.mu.Unlock()
	err := u.install(ctx, url, sum, size, v)
	u.mu.Lock()
	u.busy = false
	u.st.State = "ready"
	if err != nil {
		u.st.State, u.st.Problem = "", err.Error()
	}
	u.mu.Unlock()
	return err
}

func (u *Updater) install(ctx context.Context, url, sum string, size int64, v string) error {
	if runtime.GOOS != "windows" {
		return errors.New("only the Windows program updates itself")
	}
	r, err := u.get(ctx, url, "application/octet-stream")
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("the download answered %s", r.Status)
	}
	if size <= 0 || size > 200<<20 {
		return errors.New("the download has an unlikely size")
	}
	dir := filepath.Join(u.Root, "update")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	pack := filepath.Join(dir, "OOT-Studio.exe.gz")
	f, err := os.Create(pack)
	if err != nil {
		return err
	}
	defer os.Remove(pack)
	h, n, buf := sha256.New(), int64(0), make([]byte, 128<<10)
	for {
		k, e := r.Body.Read(buf)
		if k > 0 {
			if _, err := f.Write(buf[:k]); err != nil {
				f.Close()
				return err
			}
			h.Write(buf[:k])
			n += int64(k)
			u.set(func(s *Status) { s.At = min(1, float64(n)/float64(size)) })
		}
		if e == io.EOF || n > size {
			break
		}
		if e != nil {
			f.Close()
			return errors.New("the download was cut off: try again")
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if n != size || hex.EncodeToString(h.Sum(nil)) != sum {
		return errors.New("what came is not what was published, so it was thrown away: try again")
	}
	fresh := filepath.Join(dir, "OOT Studio.exe")
	if err := unpack(pack, fresh); err != nil {
		return err
	}
	return u.swap(fresh)
}

func unpack(from, to string) error {
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	o, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err = io.Copy(o, io.LimitReader(z, 1<<30)); err != nil {
		o.Close()
		return err
	}
	if err := o.Close(); err != nil {
		return err
	}
	b := make([]byte, 2)
	g, err := os.Open(to)
	if err != nil {
		return err
	}
	defer g.Close()
	if _, err := io.ReadFull(g, b); err != nil || string(b) != "MZ" {
		return errors.New("what came is not a program")
	}
	return nil
}

// swap puts a new program in place of this one. A program that runs cannot be written over, but it can be moved.
func (u *Updater) swap(fresh string) error {
	to, prev := u.place(), filepath.Join(u.Root, "previous")
	if err := os.MkdirAll(prev, 0o755); err != nil {
		return err
	}
	move := func(from, name string) (string, error) {
		p := filepath.Join(prev, name)
		_ = os.Remove(p)
		if _, err := os.Stat(p); err == nil { // (in use)
			p = strings.TrimSuffix(p, ".exe") + time.Now().Format(" 150405") + ".exe"
		}
		return p, os.Rename(from, p)
	}
	back := ""
	if _, err := os.Stat(to); err == nil {
		name := "OOT Studio " + u.Version + ".exe"
		if !strings.EqualFold(to, u.Exe) {
			name = "OOT Studio (old).exe"
		}
		p, err := move(to, name)
		if err != nil {
			return fmt.Errorf("the program in place could not be moved: %w", err)
		}
		back = p
	}
	if err := os.Rename(fresh, to); err != nil {
		if back != "" {
			_ = os.Rename(back, to)
		}
		return err
	}
	if !strings.EqualFold(to, u.Exe) {
		_, _ = move(u.Exe, "OOT Studio "+u.Version+".exe")
	}
	if err := u.Restart(to); err != nil {
		return fmt.Errorf("the new version is in place but did not start: open %s", filepath.Base(to))
	}
	return nil
}

// Tidy keeps only the version before this one in data/previous.
func (u *Updater) Tidy() {
	_ = os.RemoveAll(filepath.Join(u.Root, "update"))
	l, _ := filepath.Glob(filepath.Join(u.Root, "previous", "*.exe"))
	newest := ""
	var at time.Time
	for _, p := range l {
		if i, err := os.Stat(p); err == nil && !strings.Contains(p, "(old)") && i.ModTime().After(at) {
			newest, at = p, i.ModTime()
		}
	}
	for _, p := range l {
		if p != newest {
			_ = os.Remove(p)
		}
	}
}
