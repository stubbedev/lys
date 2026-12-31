package bar

import (
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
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
	nothing               *widget.Label
	eventGroup, todoGroup *widget.Box
	eventsListed          *widgets.KeptRows[agenda.Event, eventShown]
	todosListed           *widgets.KeptRows[todoRowKey, todoShown]
}

func newCalendarAgenda(rows *calendarRows) *calendarAgenda {
	a := &calendarAgenda{
		Box: widget.NewBox(widget.Column, 3*widget.Current().Spacing, 0), calendarRows: rows,
		nothing:    rows.label(styling.Body, shelllocale.T("dropdown-calendar-nothing"), "cal-agenda-empty", css.DimLabel),
		eventGroup: dropdownGroup(), todoGroup: dropdownGroup(),
		eventsListed: rows.eventRows(), todosListed: rows.todoRows(),
	}
	a.AddClass("cal-agenda")
	return a
}

// show lists the events of d and, apart from them, its todos.
func (a *calendarAgenda) show(d calendarDay, lists agenda.Todos) {
	clock := shellClock(a.ctx.Config)
	a.eventGroup.SetChildren(a.eventsListed.Of(eventsShown(d.events, d.near))...)
	a.todoGroup.SetChildren(a.todosListed.Of(todosShown(d.todos, lists, func(t calendarapi.Task) todoTime { return dayTime(t, d.now, clock) }))...)
	var groups []widget.Widget
	if len(d.events) > 0 {
		groups = append(groups, a.eventGroup)
	}
	if len(d.todos) > 0 {
		groups = append(groups, a.todoGroup)
	}
	if len(groups) == 0 {
		groups = append(groups, a.nothing)
	}
	a.SetChildren(groups...)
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
