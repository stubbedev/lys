package bar

import (
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/render"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	timeclock "github.com/stubbedev/lys/shell/internal/clock"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// startAgenda follows the calendars of the session bus conn, none without one.
func startAgenda(conn *dbus.Conn, clk timeclock.Changing) (*agenda.Agenda, func()) {
	if conn == nil {
		return nil, func() {}
	}
	events := agenda.Follow(calendarapi.NewClient(conn), clk, logutil.Logged("calendar"))
	return events, events.Close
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
		return nextEventText(store, now, clockTimesOf(cfg.Format.String()), names)
	})
}

const calEventButtonClass = "cal-event-button"

// calendarAgenda lists a day's events, whose agenda.Commands run runs.
type calendarAgenda struct {
	*widget.Box
	font render.Font
	px   float64
	run  func(agenda.Command)
}

func newCalendarAgenda(font render.Font, px float64, run func(agenda.Command)) *calendarAgenda {
	a := &calendarAgenda{Box: widget.NewBox(widget.Column, widget.Current().Spacing, 0), font: font, px: px, run: run}
	a.AddClass("cal-agenda")
	return a
}

func (a *calendarAgenda) show(events []agenda.Event, clock clockTimes, names strftime.Names) {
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

// eventRow is row for an event: one with a call joins it, and offers the rest
// in its menu.
func (a *calendarAgenda) eventRow(e agenda.Event, row *widget.Box) widget.Widget {
	commands := agenda.Commands(e.Call)
	if len(commands) == 0 {
		return row
	}
	items := make([]widget.MenuItem, len(commands))
	for i, c := range commands {
		items[i] = widget.MenuItem{Label: c.Label, OnClick: func() { a.run(c) }}
	}
	return widget.NewContextMenu(a.font, dropdownButton(row, func() { a.run(commands[0]) }, calEventButtonClass, css.Activatable), items...)
}

func dayDetail(events []agenda.Event) string {
	parts := make([]string, len(events))
	for i, o := range events {
		parts[i] = o.Summary
	}
	return strings.Join(parts, "\n")
}
