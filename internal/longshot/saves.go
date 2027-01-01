package longshot

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"ootstudio/internal/core"
)

// A project keeps what was saved in its playtests: the playtest profile is made anew each time, so its saves are put by
// in data/playtest-saves/<project> first, and the project's next playtest goes on from there. The player's own saves are
// only ever read.

func (a *Adapter) savesOf(id string) string {
	return filepath.Join(a.data, "playtest-saves", strings.ReplaceAll(id, "/", "_"))
}

// putBySaves moves the saves of the last playtest to the project that played it.
func (a *Adapter) putBySaves() error {
	from := filepath.Join(a.profileDir(), "saves")
	var p struct {
		Mods []struct {
			ID string `json:"id"`
		} `json:"mods"`
	}
	b, err := os.ReadFile(filepath.Join(a.profileDir(), "profile.json"))
	if err != nil || json.Unmarshal(b, &p) != nil || len(p.Mods) == 0 || p.Mods[0].ID == "" || !hasSlot(from) {
		return nil
	}
	to := a.savesOf(p.Mods[0].ID)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	// (the one before is kept beside it: a test save that is broken is not all there is)
	if isDir(to) {
		_ = os.RemoveAll(to + ".before")
		if err := os.Rename(to, to+".before"); err != nil {
			return core.Errf("in_use", "the test save could not be put by: %v", err)
		}
	}
	if err := os.Rename(from, to); err != nil {
		return core.Errf("in_use", "the test save could not be put by: %v", err).WithHint("close any game started from here")
	}
	return nil
}

func hasSlot(dir string) bool {
	l, _ := filepath.Glob(filepath.Join(dir, "save", "*", "slot_*"))
	return len(l) > 0
}

// ForgetSave lets go of a project's test save.
func (a *Adapter) ForgetSave(id string) error {
	if a.Status().Playing {
		return core.Errf("already_playing", "a playtest runs").WithHint("playtest_stop first")
	}
	if err := a.putBySaves(); err != nil {
		return err
	}
	if !isDir(a.savesOf(id)) {
		return nil
	}
	_ = os.RemoveAll(a.savesOf(id) + ".before")
	return os.Rename(a.savesOf(id), a.savesOf(id)+".before")
}

// seedOwnSaves gives a project with items of its own the saves it has: Longshot plays a mod that adds flags to the save in
// a folder apart (save/.profiles/<mod>), empty at first. Done once; from then on that folder goes its own way.
func seedOwnSaves(saves, id string) error {
	name := strings.ReplaceAll(id, "/", "~")
	mark := filepath.Join(saves, ".oot-studio-seeded-"+name)
	if isFile(mark) {
		return nil
	}
	own := filepath.Join(saves, "save", ".profiles", name)
	users, err := os.ReadDir(filepath.Join(saves, "save"))
	if err != nil {
		return err
	}
	for _, u := range users {
		if !u.IsDir() || strings.HasPrefix(u.Name(), ".") {
			continue
		}
		from, to := filepath.Join(saves, "save", u.Name()), filepath.Join(own, "save", u.Name())
		for _, d := range []string{to, filepath.Join(own, "save-work", u.Name())} {
			if err := os.RemoveAll(d); err != nil {
				return err
			}
		}
		err := filepath.WalkDir(from, func(f string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(from, f)
			if e.IsDir() {
				return os.MkdirAll(filepath.Join(to, rel), 0o755)
			}
			return copyFile(f, filepath.Join(to, rel))
		})
		if err != nil {
			return err
		}
	}
	return os.WriteFile(mark, nil, 0o644)
}
