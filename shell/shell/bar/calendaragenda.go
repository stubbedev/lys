package bar

import (
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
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
	*calendarRows
	shown *calendarDay
}

func newCalendarAgenda(rows *calendarRows) *calendarAgenda {
	a := &calendarAgenda{Box: widget.NewBox(widget.Column, 3*widget.Current().Spacing, 0), calendarRows: rows}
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
		todos[i] = a.todoRow(t, lists.Color(t.List), dayTime(t, d.now, clock))
	}
	for _, rows := range [][]widget.Widget{events, todos} {
		if len(rows) == 0 {
			continue
		}
		a.Append(dropdownGroup(rows...), false)
	}
}

// nearCall is the place in events of the one whose call is to be joined at now, -1
// for none.
func nearCall(cfg *config.Config, events []agenda.Event, now time.Time) int {
	lead := time.Duration(cfg.Clock.NextEventMinutes) * time.Minute
	return slices.IndexFunc(events, func(e agenda.Event) bool { return e.Call.URL != "" && e.Near(now, lead) })
}

// dayTime is when t is, on its own day: a time where it has one, and that it is
// late.
func dayTime(t calendarapi.Task, now time.Time, clock clockTimes) todoTime {
	switch at := t.Todo.Planned(); {
	case agenda.Late(t, now):
		return todoTime{shelllocale.T("dropdown-calendar-late"), css.Error}
	case at.Kind != calendarapi.Day:
		return todoTime{clockText(at.In(now.Location()), clock, shelllocale.ClockNames()), css.DimLabel}
	}
	return todoTime{}
}

// forget lets the todos that were checked off go.
func (a *calendarAgenda) forget() {
	a.calendarRows.forget()
	a.shown = nil
}
