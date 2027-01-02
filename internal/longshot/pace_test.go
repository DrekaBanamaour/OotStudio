package longshot

import (
	"strings"
	"testing"
	"time"

	"ootstudio/internal/core"
)

// TestPace: whatever the clock's own speed, it comes to take the minutes asked for.
func TestPace(t *testing.T) {
	for _, speed := range []float64{60, 120, 96} {
		for _, want := range []float64{18, 36, 60} {
			if want*60 < 86400/speed { // (it is never made faster)
				continue
			}
			f, now, h := newFlow(), time.Unix(1e9, 0), 6.0
			var day float64
			for i := 0; i < 400; i++ {
				f.see(want, h, now)
				part, slow := f.part()
				k := 1.0
				if slow {
					k = float64(part) / float64(beat)
				}
				went := speed * k / 3600
				h, now, day = h+went, now.Add(time.Second), 24*60/(went*60*60)*60/60
				if h >= 24 {
					h -= 24
				}
			}
			if day < want*.93/1 || day > want*1.07 {
				t.Errorf("at %g a day takes %.1f minutes, not %g", speed, day, want)
			}
		}
	}
}

// TestQuietSongs: each song left out has as many notes as its entry, and none of those of a project's songs.
func TestQuietSongs(t *testing.T) {
	s := string(quietSongs(core.GameSongs, nil))
	for i, n := range bookNotes {
		if k := strings.Count(s, "MelodyScores/"+itoaT(i)+"/"); k != n {
			t.Errorf("%s: %d notes of %d", core.GameSongs[i], k, n)
		}
	}
	if s := string(quietSongs([]string{"SunSong"}, nil)); strings.Count(s, `"op"`) != 6 || !strings.Contains(s, "MelodyScores/3/") {
		t.Error(s)
	}
}

func itoaT(i int) string { return string(rune('0' + i/10))[:b2i(i >= 10)] + string(rune('0'+i%10)) }
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestClockFlags: the flags the game's story holds its clock by.
func TestClockFlags(t *testing.T) {
	if NameHash(firstField) != 0x804aec99 || NameHash(laterHours) != 0x53efe6f6 {
		t.Fatalf("%x %x", NameHash(firstField), NameHash(laterHours))
	}
}
