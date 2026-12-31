package bar

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/shell/service/undoing"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const calTodoClass = "cal-todo"

// calendarTodos is what adds todos and checks them off; a calendarapi.Client does.
type calendarTodos interface {
	SetDone(ctx context.Context, keys []calendarapi.Key, done bool) (calendarapi.Token, error)
	AddTodo(ctx context.Context, at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error)
	Undo(ctx context.Context, t calendarapi.Token) (calendarapi.Token, error)
}

// calendarWords say when things are as the shell's clock does.
func calendarWords(ctx ModuleContext) wording.Words {
	return wording.Words{
		Names: shelllocale.ClockNames(), WeekStart: ctx.Config.Clock.CalendarWeekdayStart.Weekday(ctx.Region.WeekStart), TwelveHour: shellClock(ctx.Config).showsPeriod,
		Zone: ctx.Clock.Now().Location(), Now: ctx.Clock.Now,
	}
}

// maxDayRows is how many events or todos are listed together.
const maxDayRows = 8

// calendarRows are the rows of the events and the todos of a day, each of which
// opens in Calendar: an event offers to join its call, and a todo has a circle
// that checks it off.
type calendarRows struct {
	ctx    ModuleContext
	font   render.Font
	px     float64
	opener eventOpener
	// touched are the todos that were checked or opened again here, which stay
	// until the dropdown closes.
	touched map[occurrence]calendarapi.Task
}

// occurrence is a todo at the time it is for: one that repeats is another each
// time, under the same key.
type occurrence struct {
	key calendarapi.Key
	at  calendarapi.Moment
}

func occurrenceOf(t calendarapi.Task) occurrence { return occurrence{t.Key, t.Todo.Planned()} }

func newCalendarRows(ctx ModuleContext, font render.Font, px float64, leave func()) *calendarRows {
	return &calendarRows{ctx: ctx, font: font, px: px, opener: eventOpener{ctx: ctx, leave: leave}, touched: map[occurrence]calendarapi.Task{}}
}

func (r *calendarRows) label(role styling.TextRole, text string, classes ...string) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: r.font, Px: r.px * role.Ratio()}, text, 0)
	l.AddClass(classes...)
	return l
}

// kept are the open todos with those that were touched here.
func (r *calendarRows) kept(open []calendarapi.Task) []calendarapi.Task {
	out := slices.Clone(open)
	for i, t := range out {
		if was, touched := r.touched[occurrenceOf(t)]; touched {
			out[i].Done = was.Done
		}
	}
	for of, was := range r.touched {
		if !slices.ContainsFunc(open, func(t calendarapi.Task) bool { return occurrenceOf(t) == of }) {
			out = append(out, was)
		}
	}
	return out
}

// unchecked are tasks as if none was checked off.
func unchecked(tasks []calendarapi.Task) []calendarapi.Task {
	out := slices.Clone(tasks)
	for i := range out {
		out[i].Done = 0
	}
	return out
}

// todoTime is when a todo is, in words that have the class tone.
type todoTime struct{ text, tone string }

// todoShown is a todo as its row has it: in the color of its list, at when.
type todoShown struct {
	task  calendarapi.Task
	color render.Color
	when  todoTime
}

// todoRowKey is what makes a row its todo's; timed is one that says when it is.
type todoRowKey struct {
	occurrence
	timed bool
}

func todosShown(tasks []calendarapi.Task, lists agenda.Todos, when func(calendarapi.Task) todoTime) []todoShown {
	out := make([]todoShown, len(tasks))
	for i, t := range tasks {
		out[i] = todoShown{task: t, color: lists.Color(t.List), when: when(t)}
	}
	return out
}

// todoTones are the classes of when a todo is.
var todoTones = []string{css.Error, css.DimLabel}

func (r *calendarRows) todoRows() *widgets.KeptRows[todoRowKey, todoShown] {
	return widgets.NewKeptRows(func(s todoShown) todoRowKey {
		return todoRowKey{occurrence: occurrenceOf(s.task), timed: s.when.text != ""}
	}, r.todoRow)
}

func (r *calendarRows) todoRow(s todoShown) widgets.KeptRow[todoShown] {
	th := widget.Current()
	t := s.task
	row := widget.NewBox(widget.Row, th.Spacing, 0)
	row.AddClass("calendar-todo", calTodoClass)
	check := widget.NewCheckButton(t.Done != 0)
	check.AddClass("calendar-todo-check")
	changed := func(on bool) { r.check(t, row, check, on) }
	check.OnChanged = changed
	name := r.label(styling.Body, t.Todo.Summary, "calendar-todo-name")
	name.SetEllipsize(widget.EllipsizeEnd)
	when := r.label(styling.Caption, s.when.text, css.Caption, css.Numeric)
	line := widget.NewBox(widget.Row, th.Spacing, 0)
	line.AppendAligned(name, true, widget.AlignCenter)
	if s.when.text != "" {
		line.AppendAligned(when, false, widget.AlignCenter)
	}
	row.AppendAligned(check, false, widget.AlignCenter)
	row.Append(dropdownButton(line, func() { r.opener.showTodo(t) }, calEventButtonClass, css.Activatable), true)
	return widgets.KeptRow[todoShown]{Root: row, Show: func(s todoShown) {
		t = s.task
		row.SetClass("done", t.Done != 0)
		check.OnChanged = nil
		check.SetChecked(t.Done != 0)
		check.OnChanged = changed
		check.SetColor(s.color)
		check.SetAccessibleName(t.Todo.Summary)
		check.SetEnabled(!t.ReadOnly)
		name.SetText(t.Todo.Summary)
		when.SetText(s.when.text)
		when.SetOneClass(todoTones, s.when.tone)
	}}
}

// eventShown is an event as its row has it, whose call is to be joined now where
// it is near.
type eventShown struct {
	event agenda.Event
	near  bool
}

func eventsShown(events []agenda.Event, near int) []eventShown {
	out := make([]eventShown, len(events))
	for i, e := range events {
		out[i] = eventShown{event: e, near: i == near}
	}
	return out
}

func (r *calendarRows) eventRows() *widgets.KeptRows[agenda.Event, eventShown] {
	clock := shellClock(r.ctx.Config)
	return widgets.NewKeptRows(func(s eventShown) agenda.Event { return s.event }, func(s eventShown) widgets.KeptRow[eventShown] { return r.eventRow(s.event, clock) })
}

// eventRow is an event: a click shows it in Calendar, and one with a call has a
// button that joins it, which stands out while the event is near.
func (r *calendarRows) eventRow(e agenda.Event, clock clockTimes) widgets.KeptRow[eventShown] {
	th := widget.Current()
	stripe := widget.NewBox(widget.Row, 0, 0)
	stripe.AddClass("cal-event-color")
	stripe.SetInlineStyle("background-color: " + e.Color + ";")
	stripe.SetSizeRequest(int(styling.RemBase/4), 0)
	summary := r.label(styling.Body, e.Summary, "cal-event-summary")
	summary.SetEllipsize(widget.EllipsizeEnd)
	place := e.Location
	if place == e.Call.URL {
		place = e.Call.Service
	}
	detail := r.label(styling.Caption, i18n.Detail(eventTimeText(e, clock, shelllocale.ClockNames()), place), "cal-event-detail", css.Caption, css.DimLabel, css.Numeric)
	detail.SetEllipsize(widget.EllipsizeEnd)
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(summary, false)
	text.Append(detail, false)
	inner := widget.NewBox(widget.Row, th.Spacing, 0)
	inner.Append(stripe, false)
	inner.Append(text, true)
	row := widget.NewBox(widget.Row, th.Spacing, 0)
	row.AddClass("cal-event")
	row.Append(dropdownButton(inner, func() { r.opener.show(e) }, calEventButtonClass, css.Activatable), true)
	items := []widget.MenuItem{{Label: shelllocale.T("calendar-event-open"), OnClick: func() { r.opener.show(e) }}}
	var set func(eventShown)
	for i, c := range agenda.Commands(e.Call) {
		run := func() { r.opener.run(c) }
		items = append(items, widget.MenuItem{Label: c.Label, OnClick: run})
		if i == 0 {
			join := iconButton(widget.NewThemeIcon(c.Icon, int(r.px)), c.Label, run, css.Icon, css.Small, calEventJoinClass)
			row.AppendAligned(join, false, widget.AlignCenter)
			set = func(s eventShown) {
				join.SetClass(css.SuggestedAction, s.near)
				join.SetClass(css.Ghost, !s.near)
			}
		}
	}
	return widgets.KeptRow[eventShown]{Root: widget.NewContextMenu(r.font, row, items...), Show: set}
}

// shortRows are the rows of the first values, as many as have room, and for more
// a button that shows the next one in Calendar.
type shortRows[K comparable, V any] struct {
	rows  *widgets.KeptRows[K, V]
	more  *widget.Button
	count *widget.Label
	next  V
}

func newShortRows[K comparable, V any](r *calendarRows, rows *widgets.KeptRows[K, V], show func(V)) *shortRows[K, V] {
	s := &shortRows[K, V]{rows: rows, count: r.label(styling.Caption, "", css.DimLabel)}
	s.count.SetAlignment(render.AlignCenter)
	s.more = dropdownButton(s.count, func() { show(s.next) }, "todos-more", css.Ghost, css.Small)
	return s
}

func (s *shortRows[K, V]) widgets(values []V) []widget.Widget {
	listed := min(len(values), maxDayRows)
	rows := s.rows.Of(values[:listed])
	if listed == len(values) {
		return rows
	}
	s.next = values[listed]
	s.count.SetText(shelllocale.T("dropdown-todos-more", i18n.Int("count", int64(len(values)-listed))))
	return append(rows, s.more)
}

func (r *calendarRows) shortTodos() *shortRows[todoRowKey, todoShown] {
	return newShortRows(r, r.todoRows(), func(s todoShown) { r.opener.showTodo(s.task) })
}

func (r *calendarRows) shortEvents() *shortRows[agenda.Event, eventShown] {
	return newShortRows(r, r.eventRows(), func(s eventShown) { r.opener.show(s.event) })
}

// check checks t off, or not any more, and puts it back where that fails.
func (r *calendarRows) check(t calendarapi.Task, row *widget.Box, check *widget.CheckButton, on bool) {
	if was, touched := r.touched[occurrenceOf(t)]; touched && (was.Done != 0) == on {
		return
	}
	put := func(on bool) {
		r.mark(t, row, on)
		check.SetChecked(on)
	}
	put(on)
	todos := r.ctx.CalendarTodos
	var changed calendarapi.Token
	serviceWrite(r.ctx, func(ctx context.Context) (err error) {
		changed, err = todos.SetDone(ctx, []calendarapi.Key{t.Key}, on)
		return err
	}, func(err error) {
		if err != nil {
			toastFailure(r.ctx.Toast, "calendar", shelllocale.T("dropdown-calendar-todo-failed"), err)
			put(!on)
			return
		}
		if on {
			r.ctx.Undo(shelllocale.T("undo-checked-off", i18n.Str("what", t.Todo.Summary)), r.reopening(t, put, undoing.By(changed, todos.Undo)))
		}
	})
}

// reopening is undo, with put showing t as open while it is listed here.
func (r *calendarRows) reopening(t calendarapi.Task, put func(done bool), undo undoing.Undo) undoing.Undo {
	show := func(done bool) {
		r.ctx.Invoke(func() {
			if _, listed := r.touched[occurrenceOf(t)]; listed {
				put(done)
			}
		})
	}
	return func(ctx context.Context) error {
		show(false)
		err := undo(ctx)
		if err != nil {
			show(true)
		}
		return err
	}
}

func (r *calendarRows) mark(t calendarapi.Task, row *widget.Box, done bool) {
	t.Done = 0
	if done {
		t.Done = r.ctx.Clock.Now().Unix()
	}
	r.touched[occurrenceOf(t)] = t
	row.SetClass("done", done)
}

// forget lets the todos that were checked off go.
func (r *calendarRows) forget() { clear(r.touched) }
