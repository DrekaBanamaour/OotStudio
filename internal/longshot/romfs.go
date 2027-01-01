package longshot

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ootstudio/internal/core"
)

// GameFile is one of the game's own files as Longshot's index lists it: its name, and where its bytes are in the
// player's game file.
type GameFile struct {
	Name   string
	Offset uint64
	Size   uint64
}

// GameIndex is Longshot's index of the game's files (longshot_romfs.idx). It holds names, sizes and places, no content:
// the content stays in Source, which Longshot reads.
type GameIndex struct {
	Path       string // the index
	Source     string // the player's game file it points into
	SourceSize uint64 // that file's size when it was indexed
	Files      []GameFile
}

// indexPath is the index of the profile's build.
func (a *Adapter) indexPath() string {
	return filepath.Join(filepath.Dir(a.exe), "builds", "default", "data", "longshot_romfs.idx")
}

// GameIndex reads the index.
func (a *Adapter) GameIndex() (*GameIndex, error) {
	p := a.indexPath()
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	x, err := parseIndex(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	x.Path = p
	return x, nil
}

// parseIndex: "LSRI", u32 1, u64 count, u64 source size, 32 bytes of stamps, u32 source name length, u32 names length;
// the source's name, padded to 16; then 32 bytes a file (u64 place, u64 size, u64 stored size, u32 name's place, u32 name's
// length); then the names.
func parseIndex(b []byte) (*GameIndex, error) {
	le := binary.LittleEndian
	if len(b) < 64 || string(b[:4]) != "LSRI" || le.Uint32(b[4:]) != 1 {
		return nil, fmt.Errorf("not an index this studio reads")
	}
	n, sl, nl := le.Uint64(b[8:]), uint64(le.Uint32(b[56:])), uint64(le.Uint32(b[60:]))
	at := (64 + sl + 15) &^ 15
	if n > 1<<24 || at+n*32+nl != uint64(len(b)) {
		return nil, fmt.Errorf("its size is not what its header says")
	}
	x := &GameIndex{Source: strings.TrimPrefix(string(b[64:64+sl]), `\\?\`), SourceSize: le.Uint64(b[16:]), Files: make([]GameFile, n)}
	names := b[at+n*32:]
	for i := range x.Files {
		e := b[at+uint64(i)*32:]
		o, l := uint64(le.Uint32(e[24:])), uint64(le.Uint32(e[28:]))
		if o+l > nl {
			return nil, fmt.Errorf("file %d has its name outside the index", i)
		}
		x.Files[i] = GameFile{Name: string(names[o : o+l]), Offset: le.Uint64(e), Size: le.Uint64(e[8:])}
	}
	return x, nil
}

// Exe is the Longshot.exe in use.
func (a *Adapter) Exe() string { return a.exe }

// Forget drops what was read of the game before, so that the next question reads the game again.
func (a *Adapter) Forget() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lists = nil
	a.mapCache = map[string]*core.MapData{}
	return os.RemoveAll(a.cacheDir())
}

// Lists counts the game's lists, read by `mod data`.
func (a *Adapter) Lists(ctx context.Context) (map[string]int, error) {
	l, err := a.library(ctx)
	if err != nil {
		return nil, err
	}
	n := map[string]int{}
	for k, v := range l {
		n[k] = len(v)
	}
	return n, nil
}

// Missing is what the last export says it could not read.
func (a *Adapter) Missing() []string {
	if x, err := a.index(); err == nil {
		return x.Missing
	}
	return nil
}

// Raw reads one of the game's data files itself (`mod asset json`), as text.
func (a *Adapter) Raw(ctx context.Context, file string) ([]byte, error) {
	v, err := a.DataRead(ctx, file)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
