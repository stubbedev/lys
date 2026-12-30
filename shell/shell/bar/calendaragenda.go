package bar

import (
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	calEventButtonClass = "cal-event-button"
	calEventJoinClass   = "cal-event-join"
)

// calendarDay is what a day has.
type calendarDay struct {
	events []agenda.Event
	todos  []calendarapi.Task
	// near is the event that is to be joined now, by its place in events, -1
	// for none.
	near int
	now  time.Time
}

func (d calendarDay) empty() bool { return len(d.events) == 0 && len(d.todos) == 0 }

// same reports whether the rows of d are those of o, whatever is checked.
func (d calendarDay) same(o calendarDay) bool {
	y, m, day := d.now.Date()
	oy, om, oday := o.now.Date()
	return d.near == o.near && y == oy && m == om && day == oday && slices.Equal(d.events, o.events) && reflect.DeepEqual(unchecked(d.todos), unchecked(o.todos))
}

// calendarAgenda lists what a day has: its events, each of which opens in
// Calendar and offers to join its call, and its todos, to check off.
type calendarAgenda struct {
	*widget.Box
	*todoRows
	shown *calendarDay
}

func newCalendarAgenda(rows *todoRows) *calendarAgenda {
	a := &calendarAgenda{Box: widget.NewBox(widget.Column, 3*widget.Current().Spacing, 0), todoRows: rows}
	a.AddClass("cal-agenda")
	return a
}

// show lists the events of d and, apart from them, its todos. It leaves the rows
// that are there alone where they are the same.
func (a *calendarAgenda) show(d calendarDay, lists agenda.Todos) {
	if a.shown != nil && a.shown.same(d) {
		return
	}
	a.shown = &d
	a.Clear()
	if d.empty() {
		a.Append(a.label(styling.Body, shelllocale.T("dropdown-calendar-nothing"), "cal-agenda-empty", css.DimLabel), false)
		return
	}
	clock := shellClock(a.ctx.Config)
	events, todos := make([]widget.Widget, len(d.events)), make([]widget.Widget, len(d.todos))
	for i, e := range d.events {
		events[i] = a.eventRow(e, i == d.near, clock)
	}
	for i, t := range d.todos {
		todos[i] = a.row(t, lists.Color(t.List), dayTime(t, d.now, clock))
	}
	for _, rows := range [][]widget.Widget{events, todos} {
		if len(rows) == 0 {
			continue
		}
		a.Append(dropdownGroup(rows...), false)
	}
}

// dayTime is when t is, on its own day: a time where it has one, and that it is
// late.
func dayTime(t calendarapi.Task, now time.Time, clock clockTimes) todoTime {
	switch at := t.Todo.Planned(); {
	case agenda.Late(t, now):
		return todoTime{shelllocale.T("dropdown-calendar-late"), css.Error}
	case at.Kind != calendarapi.Day:
		return todoTime{clockText(at.In(now.Location()), clock, shellClockNames()), css.DimLabel}
	}
	return todoTime{}
}

// eventRow is an event: a click shows it in Calendar, and one with a call has a
// button that joins it, which stands out while the event is near.
func (a *calendarAgenda) eventRow(e agenda.Event, near bool, clock clockTimes) widget.Widget {
	th := widget.Current()
	stripe := widget.NewBox(widget.Row, 0, 0)
	stripe.AddClass("cal-event-color")
	stripe.SetInlineStyle("background-color: " + e.Color + ";")
	stripe.SetSizeRequest(int(styling.RemBase/4), 0)
	summary := a.label(styling.Body, e.Summary, "cal-event-summary")
	summary.SetEllipsize(widget.EllipsizeEnd)
	place := e.Location
	if place == e.Call.URL {
		place = e.Call.Service
	}
	detail := a.label(styling.Caption, i18n.Detail(eventTimeText(e, clock, shellClockNames()), place), "cal-event-detail", css.Caption, css.DimLabel, css.Numeric)
	detail.SetEllipsize(widget.EllipsizeEnd)
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(summary, false)
	text.Append(detail, false)
	inner := widget.NewBox(widget.Row, th.Spacing, 0)
	inner.Append(stripe, false)
	inner.Append(text, true)
	row := widget.NewBox(widget.Row, th.Spacing, 0)
	row.AddClass("cal-event")
	row.Append(dropdownButton(inner, func() { a.opener.show(e) }, calEventButtonClass, css.Activatable), true)
	items := []widget.MenuItem{{Label: shelllocale.T("calendar-event-open"), OnClick: func() { a.opener.show(e) }}}
	for i, c := range agenda.Commands(e.Call) {
		run := func() { a.opener.run(c) }
		items = append(items, widget.MenuItem{Label: c.Label, OnClick: run})
		if i == 0 {
			tone := css.Ghost
			if near {
				tone = css.SuggestedAction
			}
			row.AppendAligned(iconButton(widget.NewThemeIcon(c.Icon, int(a.px)), c.Label, run, tone, css.Icon, css.Small, calEventJoinClass), false, widget.AlignCenter)
		}
	}
	return widget.NewContextMenu(a.font, row, items...)
}

// forget lets the todos that were checked off go.
func (a *calendarAgenda) forget() {
	a.todoRows.forget()
	a.shown = nil
}
