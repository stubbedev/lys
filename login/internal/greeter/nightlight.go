package greeter

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/geo"
	"github.com/stubbedev/lys/desktop/tzdb"

	"github.com/stubbedev/lys/shell/service/nightlight"
)

// The greeter's night light follows the schedule the session's does, so
// the login screen is tinted as the desktop behind it will be and the
// hand-over between them changes no colour. It has no toggle: it shows
// what the schedule asks for, and nothing without one.
const (
	// nightTintTick is how often the schedule is read outside an ease.
	nightTintTick = time.Minute
	// nightTintStep is how often it is read inside one, the schedule's
	// own or the one the greeter comes in on: once a frame.
	nightTintStep = 16 * time.Millisecond
)

// tintFilter is the colour filter the tint drives; nightlight.Filter in
// production.
type tintFilter interface {
	Apply(nightlight.Setting) error
	Clear() error
	Close()
}

// nightTint is the greeter's night light and what it runs on.
type nightTint struct {
	cfg config.NightlightConfig
	// easeIn is how long the tint takes to come in over the splash's
	// untinted frame, the greeter's own fade; 0 shows it at once.
	easeIn time.Duration
	open   func() (tintFilter, error)
	locate func() (geo.Coordinates, error)
	now    func() time.Time
	// wait sleeps d and reports whether ctx still runs.
	wait func(ctx context.Context, d time.Duration) bool
}

// liveNightTint is the night light of a greeter configured with cfg.
func liveNightTint(cfg config.NightlightConfig, easeIn time.Duration) nightTint {
	return nightTint{
		cfg: cfg, easeIn: easeIn,
		open: func() (tintFilter, error) {
			f, err := nightlight.Open(func() {})
			if err != nil {
				return nil, err
			}
			return f, nil
		},
		locate: func() (geo.Coordinates, error) { return nightlight.Locate(tzdb.System) },
		now:    time.Now,
		wait: func(ctx context.Context, d time.Duration) bool {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return false
			case <-t.C:
				return true
			}
		},
	}
}

// schedule is the days the config's schedule follows and the strength of
// its night; ok is false for a config with no schedule, which tints
// nothing.
func (n nightTint) schedule() (days nightlight.Daylight, night nightlight.Setting, ok bool, err error) {
	if !n.cfg.AutoSchedule {
		return nil, nightlight.Setting{}, false, nil
	}
	if night, err = nightlight.NewSetting(int(n.cfg.Temperature), int(n.cfg.Gamma)); err != nil {
		return nil, nightlight.Setting{}, false, err
	}
	if n.cfg.Schedule == config.NightlightScheduleCustom {
		return nightlight.HoursOf(n.cfg.CustomHours.Hours()), night, true, nil
	}
	if place, pinned := n.cfg.Location.Pinned(); pinned {
		return nightlight.SunAt(place.Coordinates()), night, true, nil
	}
	at, err := n.locate()
	if err != nil {
		return nil, nightlight.Setting{}, false, fmt.Errorf("no location to follow the sun at: %w", err)
	}
	return nightlight.SunAt(at), night, true, nil
}

// run tints the outputs as the schedule asks until ctx ends. The filter is
// left as it is then: the greeter's compositor keeps the tint for the
// session that takes its frame over.
func (n nightTint) run(ctx context.Context) {
	days, night, ok, err := n.schedule()
	if err != nil {
		log.Printf("greeter: no night light: %v", err)
	}
	if !ok {
		return
	}
	filter, err := n.open()
	if err != nil {
		log.Printf("greeter: no night light: %v", err)
		return
	}
	started := n.now()
	live, tinted := nightlight.Setting{}, false
	for {
		now := n.now()
		target := nightlight.TargetAt(now, days, n.cfg.TransitionDuration.Transition(), night)
		want, easing := target.Setting, target.Easing
		if in := now.Sub(started); in < n.easeIn {
			want, easing = want.Eased(float64(in)/float64(n.easeIn)), true
		}
		switch {
		case want.IsIdentity() && tinted:
			err, tinted = filter.Clear(), false
		case !want.IsIdentity() && (!tinted || want != live):
			err, live, tinted = filter.Apply(want), want, true
		}
		if err != nil {
			log.Printf("greeter: the night light: %v", err)
			filter.Close()
			return
		}
		step := nightTintTick
		if easing {
			step = nightTintStep
		}
		if !n.wait(ctx, step) {
			return
		}
	}
}
