package longshot

import (
	"context"
	"sync"
	"time"
)

// The game has no setting for how fast a day goes by: its clock takes two seconds for each of its sixtieths, and a day is
// over in twelve minutes. Longshot can hold that clock still (Freeze day passage, of its cheats, which write no file and
// end with the run). So in a playtest the studio holds it back for a part of each quarter of a second, and sees from the
// hour the project's script tells each second whether that was the right part.

// flow is how much of the time the clock may run.
type flow struct {
	mu     sync.Mutex
	pace   float64 // real minutes a day is to take; 0: the game's own
	open   float64 // of each beat, how much the clock runs
	hour   float64 // the last told, -1: none
	from   float64 // the hour the measuring began at, -1: it has not
	since  time.Time
	gone   float64 // game hours since
	seenAt time.Time
}

// own is how many minutes a day of the game's own takes.
const own = 12.0

const beat = 250 * time.Millisecond

func newFlow() *flow { return &flow{open: 1, hour: -1, from: -1} }

// see takes what the script tells: the pace the project wants now and the hour, -1 while no time goes by.
func (f *flow) see(pace, hour float64, now time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pace != f.pace {
		f.pace, f.from, f.open = pace, -1, 1
		if pace > own {
			f.open = own / pace
		}
	}
	went := hour - f.hour
	if went < -12 {
		went += 24
	}
	late := now.Sub(f.seenAt) > 4*time.Second
	f.hour, f.seenAt = hour, now
	// (a menu, a load or a song that turns the clock: measured anew after it)
	if f.pace <= own || hour < 0 || late || went <= 0 || went > .3 {
		f.from = -1
		return
	}
	if f.from < 0 {
		f.from, f.since, f.gone = hour, now, 0
		return
	}
	f.gone += went
	if s := now.Sub(f.since).Seconds(); s >= 12 {
		is := f.gone * 3600 / s             // game seconds in one of ours
		should := 24 * 60 / f.pace          // (a day's 86400 in pace minutes)
		by := min(1.5, max(.67, should/is)) // (never far at once)
		f.open = min(1, max(.05, f.open*(1+(by-1)*.7)))
		f.from = -1
	}
}

// part is how long the clock runs in a beat.
func (f *flow) part() (time.Duration, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pace <= own || f.open >= .98 {
		return beat, false
	}
	return time.Duration(float64(beat) * f.open), f.hour >= 0
}

// slowly holds the clock back while the game runs and a project wants it.
func (a *Adapter) slowly(ctx context.Context, br *bridge, f *flow) {
	p := &a.play
	ready, held := false, false
	hold := func(on bool) bool {
		v := 0.0
		if on {
			v = 1
		}
		_, err := br.request(ctx, "option_set", map[string]any{"name": "freeze_day_passage", "value": v}, 5*time.Second)
		if err == nil {
			held = on
		}
		return err == nil
	}
	for ctx.Err() == nil {
		p.mu.Lock()
		mine, still := p.br == br, p.frozen
		p.mu.Unlock()
		if !mine {
			return
		}
		run, slow := f.part()
		if still || !slow {
			if held && !still { // (a scene that stops time has it stopped already)
				hold(false)
			}
			held = held && !still
			time.Sleep(beat)
			continue
		}
		if !ready {
			if !a.tools(ctx, br) {
				time.Sleep(2 * time.Second)
				continue
			}
			ready = true
		}
		t := time.Now()
		if !hold(false) {
			time.Sleep(time.Second)
			continue
		}
		time.Sleep(run - time.Since(t))
		hold(true)
		time.Sleep(beat - time.Since(t))
	}
}

// tools lets Longshot's cheats work in this playtest, which the clock's two are among. Turning them on turns Autosave off:
// it is put back as it was.
func (a *Adapter) tools(ctx context.Context, br *bridge) bool {
	value := func(n string) (float64, bool) {
		r, err := br.request(ctx, "option_get", map[string]any{"name": n}, 5*time.Second)
		if err != nil {
			return 0, false
		}
		o, _ := r["option"].(map[string]any)
		v, ok := o["value"].(float64)
		return v, ok
	}
	if v, ok := value("debug_tools"); ok && v != 0 {
		return true
	}
	save, had := value("autosave:")
	if _, err := br.request(ctx, "option_set", map[string]any{"name": "debug_tools", "value": 1}, 5*time.Second); err != nil {
		a.play.say("studio: the clock cannot be held back: " + err.Error())
		return false
	}
	time.Sleep(500 * time.Millisecond)
	if had && save != 0 {
		_, _ = br.request(ctx, "option_set", map[string]any{"name": "autosave:", "value": save}, 5*time.Second)
	}
	return true
}
