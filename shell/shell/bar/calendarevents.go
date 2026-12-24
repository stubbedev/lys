package bar

import (
	"log"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/calendar"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// calendarSources are the configured calendars, ~ standing for home.
func calendarSources(cfg config.ClockConfig, home string) []calendar.Source {
	out := make([]calendar.Source, len(cfg.Calendars))
	for i, c := range cfg.Calendars {
		out[i] = calendar.Source{Dir: xdg.ExpandHome(c.Path, home), Color: c.Color.ToCSS()}
	}
	return out
}

func startCalendar(cfg config.ClockConfig, current func() *config.Config, clk timeclock.Changing, home string) (*calendar.Store, func()) {
	store := calendar.NewStore(clk, clk.Now().Location())
	if err := store.Configure(calendarSources(cfg, home)); err != nil {
		log.Print(err)
	}
	store.RunReminders(func(r calendar.Reminder) {
		desktopnotify.Notify(desktopnotify.Notice{
			AppName: shelllocale.T("dropdown-calendar-title"), Summary: r.Summary,
			Body: reminderBody(r.Occurrence, shellClock(current()), shellClockNames()), Icon: calendar.EventIcon,
		})
	})
	changes, stop := clk.Changes()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range changes {
			store.Rezone(clk.Now().Location())
		}
	}()
	return store, func() {
		stop()
		<-done
		store.Close()
	}
}

func reconfigureCalendar(store *calendar.Store, old, next config.ClockConfig, home string) {
	if store == nil || sameCalendars(old.Calendars, next.Calendars) {
		return
	}
	if err := store.Configure(calendarSources(next, home)); err != nil {
		log.Print(err)
	}
}

func sameCalendars(a, b []config.CalendarSource) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Path != b[i].Path || a[i].Color.ToCSS() != b[i].Color.ToCSS() {
			return false
		}
	}
	return true
}

func clockText(t time.Time, clock clockTimes, names strftime.Names) string {
	return clock.time.FormatIn(t, names)
}

func eventTimeText(o calendar.Occurrence, clock clockTimes, names strftime.Names) string {
	if o.AllDay {
		return shelllocale.T("dropdown-calendar-all-day")
	}
	if o.End.Equal(o.Start) {
		return clockText(o.Start, clock, names)
	}
	return i18n.Range(clockText(o.Start, clock, names), clockText(o.End, clock, names))
}

func reminderBody(o calendar.Occurrence, clock clockTimes, names strftime.Names) string {
	body := eventTimeText(o, clock, names)
	if o.Location != "" {
		body += "\n" + o.Location
	}
	return body
}

func nextEventText(store *calendar.Store, now time.Time, clock clockTimes, names strftime.Names) string {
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

func clockLabel(cfg config.ClockConfig, store *calendar.Store, now time.Time, names strftime.Names) string {
	return barview.ClockLabel(cfg, now, names, func() string {
		return nextEventText(store, now, clockTimesOf(cfg.Format.String()), names)
	})
}

const calEventButtonClass = "cal-event-button"

// calendarAgenda lists a day's events; each opens in the calendar app
// and offers its calendar.Commands in a context menu, run through run.
type calendarAgenda struct {
	*widget.Box
	font render.Font
	px   float64
	run  func(calendar.Command)
}

func newCalendarAgenda(font render.Font, px float64, run func(calendar.Command)) *calendarAgenda {
	a := &calendarAgenda{Box: widget.NewBox(widget.Column, widget.Current().Spacing, 0), font: font, px: px, run: run}
	a.AddClass("cal-agenda")
	return a
}

func (a *calendarAgenda) show(events []calendar.Occurrence, clock clockTimes, names strftime.Names) {
	a.Clear()
	if len(events) == 0 {
		empty := widget.NewLabel(widget.TextFace{Font: a.font, Px: a.px}, shelllocale.T("dropdown-calendar-no-events"), 0)
		empty.AddClass("cal-agenda-empty", css.DimLabel)
		a.Append(empty, false)
		return
	}
	th := widget.Current()
	for _, o := range events {
		row := widget.NewBox(widget.Row, th.Spacing, 0)
		row.AddClass("cal-event")
		stripe := widget.NewBox(widget.Row, 0, 0)
		stripe.AddClass("cal-event-color")
		stripe.SetInlineStyle("background-color: " + o.Color + ";")
		stripe.SetSizeRequest(int(styling.RemBase/4), 0)
		text := widget.NewBox(widget.Column, th.Spacing/4, 0)
		when := widget.NewLabel(widget.TextFace{Font: a.font, Px: a.px * styling.Caption.Ratio()}, eventTimeText(o, clock, names), 0)
		when.AddClass("cal-event-time", css.Caption, css.DimLabel, css.Numeric)
		summary := widget.NewLabel(widget.TextFace{Font: a.font, Px: a.px}, o.Summary, 0)
		summary.AddClass("cal-event-summary")
		summary.SetWrap(true)
		text.Append(when, false)
		text.Append(summary, false)
		if o.Location != "" {
			place := widget.NewLabel(widget.TextFace{Font: a.font, Px: a.px * styling.Caption.Ratio()}, o.Location, 0)
			place.AddClass("cal-event-location", css.Caption, css.DimLabel)
			place.SetEllipsize(widget.EllipsizeEnd)
			text.Append(place, false)
		}
		row.Append(stripe, false)
		row.Append(text, true)
		a.Append(a.eventRow(o, row), false)
	}
}

func (a *calendarAgenda) eventRow(o calendar.Occurrence, row *widget.Box) widget.Widget {
	commands := calendar.Commands(o)
	items := make([]widget.MenuItem, len(commands))
	for i, c := range commands {
		items[i] = widget.MenuItem{Label: c.Label, OnClick: func() { a.run(c) }}
	}
	open := calendar.OpenInApp(o)
	return widget.NewContextMenu(a.font, dropdownButton(row, func() { a.run(open) }, calEventButtonClass, css.Activatable), items...)
}

func dayDetail(events []calendar.Occurrence) string {
	parts := make([]string, len(events))
	for i, o := range events {
		parts[i] = o.Summary
	}
	return strings.Join(parts, "\n")
}
