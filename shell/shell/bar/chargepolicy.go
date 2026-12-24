package bar

import (
	"context"
	"log"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/charge"
	"github.com/stubbedev/lys/shell/service/calendar"
	"github.com/stubbedev/lys/shell/service/chargestate"
)

type chargeSource interface {
	Value() (charge.State, bool)
	Subscribe() (<-chan struct{}, func())
	ChargeFull(ctx context.Context) error
	SetLimit(ctx context.Context, limit charge.Limit) error
}

// managedCharge is src's charge policy, false while lys-power is not
// running or manages no battery.
func managedCharge(src chargeSource) (charge.State, bool) {
	st, running := src.Value()
	return st, running && st.Reason != charge.ReasonUnmanaged
}

// startCharge follows lys-power's charge policy and passes it the start
// of the next calendar event with a location.
func startCharge(ctx *ModuleContext, system *dbus.Conn) func() {
	if system == nil {
		return func() {}
	}
	monitor := chargestate.Follow(system, logutil.Logged("charge policy"))
	ctx.Charge = monitor
	store, clk := ctx.Calendar, ctx.Clock
	if store == nil || clk == nil {
		return closeCharge(monitor, func() {})
	}
	life, cancel := context.WithCancel(context.Background())
	changes := make(chan struct{}, 1)
	forward := func(subscribe subscription) {
		followTicks(life, subscribe, func() {
			select {
			case changes <- struct{}{}:
			default:
			}
		})
	}
	forward(store.Changes)
	forward(clk.Changes)
	done := make(chan struct{})
	go func() {
		defer close(done)
		monitor.PassDepartures(life, chargestate.DepartureDeps{
			Clock:   clk,
			Next:    func(now time.Time) time.Time { return departure(store, now) },
			Changes: changes,
			Failed:  logutil.Logged("charge policy: pass the next departure"),
		})
	}()
	return closeCharge(monitor, func() {
		cancel()
		<-done
	})
}

func closeCharge(monitor *chargestate.Monitor, stop func()) func() {
	return func() {
		stop()
		if err := monitor.Close(); err != nil {
			log.Printf("charge policy: %v", err)
		}
	}
}

// departure is the start of the next event away from the desk, zero
// when none is ahead.
func departure(store *calendar.Store, now time.Time) time.Time {
	o, ok := store.NextAway(now)
	if !ok {
		return time.Time{}
	}
	return o.Start
}

// chargeExplanation words why the battery holds or charges to full; at
// renders a time of day. It is empty while lys-power manages no battery.
func chargeExplanation(st charge.State, at func(time.Time) string) string {
	limit := i18n.Str("limit", strconv.Itoa(st.Limit.Percent()))
	switch st.Reason {
	case charge.ReasonHolding:
		if st.FullBy.IsZero() {
			return shelllocale.T("dropdown-battery-hold", limit)
		}
		return shelllocale.T("dropdown-battery-hold-until", limit, i18n.Str("time", at(st.FullBy)))
	case charge.ReasonUnlimited:
		return shelllocale.T("dropdown-battery-hold-off")
	case charge.ReasonRequested:
		return shelllocale.T("dropdown-battery-full-requested")
	case charge.ReasonUnplug:
		return shelllocale.T("dropdown-battery-full-unplug", i18n.Str("time", at(st.FullBy)))
	case charge.ReasonEvent:
		return shelllocale.T("dropdown-battery-full-event", i18n.Str("time", at(st.FullBy)))
	case charge.ReasonUnmanaged:
	}
	return ""
}
