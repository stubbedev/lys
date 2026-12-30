package bar

import (
	"context"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/agenda"
)

// startAgenda follows the calendars of the session bus conn, none without one.
func startAgenda(conn *dbus.Conn, clk timeclock.Changing) (*agenda.Agenda, func()) {
	if conn == nil {
		return nil, func() {}
	}
	events := agenda.Follow(calendarapi.NewClient(conn), clk, logutil.Logged("calendar"))
	return events, events.Close
}

// changing ticks as what it is may be another than before.
type changing interface {
	Changes() (ticks <-chan struct{}, stop func())
}

// followAgenda runs refresh, and again on the loop when the calendars change since,
// until life ends.
func followAgenda(ctx ModuleContext, life context.Context, refresh func()) {
	if ctx.Calendar == nil {
		refresh()
		return
	}
	followChanges(ctx, life, ctx.Calendar, refresh)
}

// followChanges runs refresh, and again on the loop when source changes since, until
// life ends.
func followChanges(ctx ModuleContext, life context.Context, source changing, refresh func()) {
	if ctx.App == nil {
		refresh()
		return
	}
	changes, stop := source.Changes()
	refresh()
	ctx.Go(func() {
		defer stop()
		for {
			select {
			case <-life.Done():
				return
			case <-changes:
				ctx.Invoke(refresh)
			}
		}
	})
}

func clockText(t time.Time, clock clockTimes, names strftime.Names) string {
	return clock.time.FormatIn(t, names)
}

func eventTimeText(o agenda.Event, clock clockTimes, names strftime.Names) string {
	if o.AllDay {
		return shelllocale.T("dropdown-calendar-all-day")
	}
	if o.End.Equal(o.Start) {
		return clockText(o.Start, clock, names)
	}
	return i18n.Range(clockText(o.Start, clock, names), clockText(o.End, clock, names))
}

func nextEventText(store *agenda.Agenda, now time.Time, clock clockTimes, names strftime.Names) string {
	if store == nil {
		return ""
	}
	o, ok := store.Next(now)
	if !ok {
		return ""
	}
	when := clockText(o.Start, clock, names)
	if y, m, d := o.Start.Date(); y != now.Year() || m != now.Month() || d != now.Day() {
		when = names.ShortWeekdays[o.Start.Weekday()] + " " + when
	}
	return when + " " + o.Summary
}

func clockLabel(cfg config.ClockConfig, store *agenda.Agenda, now time.Time, names strftime.Names) string {
	return barview.ClockLabel(cfg, now, names, func() string {
		return nextEventText(store, now, clockTimesOf(cfg.Format), names)
	})
}

func dayDetail(events []agenda.Event) string {
	parts := make([]string, len(events))
	for i, o := range events {
		parts[i] = o.Summary
	}
	return strings.Join(parts, "\n")
}
