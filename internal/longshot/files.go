package longshot

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Extract reads some of the game's own files, unpacked, by their paths in the game. A file that cannot be read is left
// out, with why. They pass through the studio's cache and are removed from it again.
func (a *Adapter) Extract(ctx context.Context, files ...string) (map[string][]byte, map[string]error) {
	got, bad := map[string][]byte{}, map[string]error{}
	dir := filepath.Join(a.cacheDir(), "files-mod")
	if err := emptyMod(dir, "oot-studio/files"); err != nil {
		for _, f := range files {
			bad[f] = err
		}
		return got, bad
	}
	out := filepath.Join(dir, "extracted-assets")
	defer os.RemoveAll(out)
	take := func(batch []string) error {
		_ = os.RemoveAll(out)
		_, err := a.mod(ctx, a.profile, append(append([]string{"asset", "extract"}, batch...), "--mod", arg(dir))...)
		for _, f := range batch {
			p := filepath.Join(out, filepath.FromSlash(f))
			for _, q := range []string{strings.TrimSuffix(p, ".zs"), p} {
				if b, e := os.ReadFile(q); e == nil {
					got[f] = b
					break
				}
			}
		}
		return err
	}
	for i := 0; i < len(files) && ctx.Err() == nil; i += 40 {
		batch := files[i:min(i+40, len(files))]
		err := take(batch)
		for _, f := range batch {
			if _, ok := got[f]; ok {
				continue
			}
			if len(batch) > 1 {
				err = take([]string{f}) // (one that does not read must not hide the others)
			}
			if _, ok := got[f]; !ok {
				if err == nil {
					err = fmt.Errorf("Longshot wrote no file for it")
				}
				bad[f] = err
			}
		}
	}
	return got, bad
}

// NameHash is the hash the game's data names things by (murmur3, 32 bits, seed 0).
func NameHash(s string) uint32 {
	h, n := uint32(0), len(s)
	mix := func(k uint32) uint32 { k *= 0xcc9e2d51; k = k<<15 | k>>17; return k * 0x1b873593 }
	b := []byte(s)
	for ; len(b) >= 4; b = b[4:] {
		h ^= mix(binary.LittleEndian.Uint32(b))
		h = h<<13 | h>>19
		h = h*5 + 0xe6546b64
	}
	k := uint32(0)
	for i := len(b) - 1; i >= 0; i-- {
		k = k<<8 | uint32(b[i])
	}
	h ^= mix(k)
	h ^= uint32(n)
	h ^= h >> 16
	h *= 0x85ebca6b
	h ^= h >> 13
	h *= 0xc2b2ae35
	return h ^ h>>16
}
