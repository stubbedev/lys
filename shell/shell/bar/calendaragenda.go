package bar

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	calEventButtonClass = "cal-event-button"
	calEventJoinClass   = "cal-event-join"
	calTodoClass        = "cal-todo"
)

// calendarTodos is what adds todos and checks them off; a calendarapi.Client does.
type calendarTodos interface {
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo) (calendarapi.Changed, error)
}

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
	unchecked := func(tasks []calendarapi.Task) []calendarapi.Task {
		out := slices.Clone(tasks)
		for i := range out {
			out[i].Done = 0
		}
		return out
	}
	y, m, day := d.now.Date()
	oy, om, oday := o.now.Date()
	return d.near == o.near && y == oy && m == om && day == oday && slices.Equal(d.events, o.events) && reflect.DeepEqual(unchecked(d.todos), unchecked(o.todos))
}

// calendarAgenda lists what a day has: its events, each of which opens in
// Calendar and offers to join its call, and its todos, to check off.
type calendarAgenda struct {
	*widget.Box
	ctx    ModuleContext
	font   render.Font
	px     float64
	opener eventOpener
	shown  *calendarDay
	// touched are the todos that were checked or opened again here, which stay
	// until the dropdown closes.
	touched map[calendarapi.Key]calendarapi.Task
}

func newCalendarAgenda(ctx ModuleContext, font render.Font, px float64, opener eventOpener) *calendarAgenda {
	a := &calendarAgenda{
		Box: widget.NewBox(widget.Column, 3*widget.Current().Spacing, 0), ctx: ctx, font: font, px: px, opener: opener,
		touched: map[calendarapi.Key]calendarapi.Task{},
	}
	a.AddClass("cal-agenda")
	return a
}

func (a *calendarAgenda) label(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: a.font, Px: a.px * role.Ratio()}, text, 0)
	l.AddClass(classes...)
	return l
}

// todosOn are the open todos for day, with those that were touched here.
func (a *calendarAgenda) todosOn(open []calendarapi.Task, day, now time.Time) []calendarapi.Task {
	out := slices.Clone(open)
	for i, t := range out {
		if was, touched := a.touched[t.Key]; touched && was.Todo.Planned() == t.Todo.Planned() {
			out[i].Done = was.Done
		}
	}
	for _, was := range a.touched {
		if !slices.ContainsFunc(open, func(t calendarapi.Task) bool { return t.Key == was.Key && t.Todo.Planned() == was.Todo.Planned() }) {
			out = append(out, was)
		}
	}
	return agenda.OnDay(out, day, now)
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
		todos[i] = a.todoRow(t, lists.Color(t.List), d.now, clock)
	}
	for _, rows := range [][]widget.Widget{events, todos} {
		if len(rows) == 0 {
			continue
		}
		group := widget.NewBox(widget.Column, widget.Current().Spacing, 0)
		for _, row := range rows {
			group.Append(row, false)
		}
		a.Append(group, false)
	}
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

// listColor is the color of a list, 0 for one without.
func listColor(css string) render.Color {
	c, ok := styling.ParseHex(css)
	if !ok {
		return 0
	}
	return c
}

// todoRow is a todo: its circle checks it off, and its name shows it in
// Calendar.
func (a *calendarAgenda) todoRow(t calendarapi.Task, color string, now time.Time, clock clockTimes) widget.Widget {
	th := widget.Current()
	row := widget.NewBox(widget.Row, th.Spacing, 0)
	row.AddClass("calendar-todo", calTodoClass)
	row.SetClass("done", t.Done != 0)
	check := widget.NewCheckButton(t.Done != 0)
	check.AddClass("calendar-todo-check")
	check.SetColor(listColor(color))
	check.SetAccessibleName(t.Todo.Summary)
	check.SetEnabled(!t.ReadOnly)
	check.OnChanged = func(on bool) { a.check(t, row, check, on) }
	name := a.label(styling.Body, t.Todo.Summary, "calendar-todo-name")
	name.SetEllipsize(widget.EllipsizeEnd)
	line := widget.NewBox(widget.Row, th.Spacing, 0)
	line.AppendAligned(name, true, widget.AlignCenter)
	at := t.Todo.Planned()
	when := func(text, tone string) {
		line.AppendAligned(a.label(styling.Caption, text, css.Caption, css.Numeric, tone), false, widget.AlignCenter)
	}
	switch {
	case agenda.Late(t, now):
		when(shelllocale.T("dropdown-calendar-late"), css.Error)
	case at.Kind != calendarapi.Day:
		when(clockText(at.In(now.Location()), clock, shellClockNames()), css.DimLabel)
	}
	row.AppendAligned(check, false, widget.AlignCenter)
	row.Append(dropdownButton(line, func() { a.opener.showTodo(t) }, calEventButtonClass, css.Activatable), true)
	return row
}

// check checks t off, or not any more, and puts it back where that fails.
func (a *calendarAgenda) check(t calendarapi.Task, row *widget.Box, check *widget.CheckButton, on bool) {
	if was, touched := a.touched[t.Key]; touched && (was.Done != 0) == on {
		return
	}
	a.mark(t, row, on)
	serviceWrite(a.ctx, func(ctx context.Context) error {
		_, err := a.ctx.CalendarTodos.SetDone(ctx, []calendarapi.Key{t.Key}, on)
		return err
	}, func(err error) {
		if err != nil {
			toastFailure(a.ctx.Toast, "calendar", shelllocale.T("dropdown-calendar-todo-failed"), err)
			a.mark(t, row, !on)
			check.SetChecked(!on)
		}
	})
}

func (a *calendarAgenda) mark(t calendarapi.Task, row *widget.Box, done bool) {
	t.Done = 0
	if done {
		t.Done = a.ctx.Clock.Now().Unix()
	}
	a.touched[t.Key] = t
	row.SetClass("done", done)
}

// forget lets the todos that were checked off go.
func (a *calendarAgenda) forget() {
	clear(a.touched)
	a.shown = nil
}
