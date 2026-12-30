package bar

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/internal/walltimer"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
)

// clock renders the time through the configured strftime format beside
// the clock icon, and wakes when the format's text can change: on the
// minute, or the second for a format that shows seconds. The event that
// is near stands beside it.
type clock struct {
	btn  *barButton
	next *nextEvent
}

// clockShown is what the clock shows: its label, and the event that is
// near, the zero one for none.
type clockShown struct {
	text string
	near agenda.Event
}

func newClock(ctx ModuleContext) (Module, error) {
	layout := ctx.Config.Clock.Format.Layout()
	if layout == nil {
		return nil, errors.New("clock: no format")
	}
	spec := clockSampler(ctx, layout.Resolution())
	shown, _ := spec.sample()
	c := &clock{btn: newBarButton(ctx, barview.Icon(ctx.Config.Clock.Icon()), shown.text), next: newNextEvent(ctx)}
	c.next.show(shown.near)
	if ctx.App == nil {
		return c, nil
	}
	if err := joinSampler(ctx.Life(), ctx.Polls, spec, func(s clockShown) { ctx.Invoke(func() { c.show(s) }) }); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *clock) show(s clockShown) {
	c.btn.SetLabel(s.text)
	c.next.show(s.near)
}

func clockSampler(ctx ModuleContext, resolution time.Duration) samplerSpec[clockShown] {
	cfg, store, wall := ctx.Config.Clock, ctx.Calendar, ctx.Clock
	lead := time.Duration(cfg.NextEventMinutes) * time.Minute
	told := store
	if lead == 0 && !strings.Contains(cfg.Format.String(), barview.NextEventPlaceholder) {
		told = nil
	}
	return samplerSpec[clockShown]{
		key:    configKey(config.ModuleClock, ctx.Config),
		pause:  pauseLocked,
		source: wallSource(told, wall, resolution),
		sample: func() (clockShown, bool) {
			now := wall.Now()
			shown := clockShown{text: clockLabel(cfg, store, now, shelllocale.ClockNames())}
			if store != nil && lead > 0 {
				shown.near, _ = store.Near(now, lead)
			}
			return shown, true
		},
		same: func(a, b clockShown) bool { return a == b },
	}
}

// wallSource fires at every resolution of wall, as it changes, and with the
// events of store, nil for none.
func wallSource(store *agenda.Agenda, wall timeclock.Changing, resolution time.Duration) pollSource {
	return func(life context.Context, spawn func(func()), fire func(), _ func(time.Duration) time.Duration) error {
		if store != nil {
			changes, stop := store.Changes()
			spawn(func() { fireOnTicks(life, changes, stop, fire) })
		}
		changes, stop := wall.Changes()
		spawn(func() { fireOnTicks(life, changes, stop, fire) })
		return walltimer.Start(life, spawn, resolution, fire)
	}
}

func fireOnTicks(life context.Context, ticks <-chan struct{}, stop func(), fire func()) {
	defer stop()
	for {
		select {
		case <-life.Done():
			return
		case _, open := <-ticks:
			if !open {
				return
			}
			fire()
		}
	}
}

func (c *clock) Root() widget.Widget { return c.btn }

func (c *clock) button() *barButton { return c.btn }

func (c *clock) beside() widget.Widget { return c.next }
