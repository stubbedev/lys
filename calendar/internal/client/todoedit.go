package client

import (
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// planAt is t planned for at, or for no time where that is none: a todo of one
// date is due on it, and one with a start keeps its end from coming before.
func planAt(t calendarapi.Todo, at calendarapi.Moment) calendarapi.Todo {
	switch {
	case at.IsZero():
		t.Start, t.Due = at, at
	case t.Start.IsZero():
		t.Due = at
	default:
		t.Start = at
		if !t.Due.IsZero() && t.Due.Seconds < at.Seconds {
			t.Due = at
		}
	}
	return t
}

// todoDraft is a todo being written: as it was, with an Entry of 0 for one there
// is none of yet, and as it is to be.
type todoDraft struct {
	was  calendarapi.Task
	list calendarapi.CalendarID
	todo calendarapi.Todo
}

func newTodoDraft(t calendarapi.Task) todoDraft {
	d := todoDraft{was: t, list: t.List, todo: t.Todo}
	d.todo.Alarms = slices.Clone(t.Todo.Alarms)
	return d
}

func (d todoDraft) fresh() bool { return d.was.Key.Entry == 0 }

// todoEditor has the fields of a todo.
type todoEditor struct {
	form
	todoDraft

	day      *widget.Label
	clock    *widget.Entry
	clear    *widget.Button
	reminder *widget.Dropdown
	alarms   []calendarapi.Alarm
	// written is told of each change, and refused that the user kept the todo as
	// it was after all; nil for nobody.
	written, refused func()
}

func newTodoEditor(c *Client, d todoDraft, x extent, leave func()) *todoEditor {
	e := &todoEditor{form: newForm(c, "calendar-todo", leave), todoDraft: d}
	e.save = func() {
		e.leave()
		e.keep()
	}
	role := styling.Subtitle
	if x == whole {
		role = styling.Title
	}
	e.name(role, "calendar-todo-new", d.todo.Summary, func(s string) { e.edit(func() { e.todo.Summary = strings.TrimSpace(s) }) })
	e.addProblem(d.was.Key)
	e.addLink(d.todo.URL)
	e.row(symbolic.Clock, "calendar-event-when", e.when())
	rule := newRepeatField(&e.form, func() widget.Date { return c.dayOf(planned(e.todo)) }, func(rule string) { e.edit(func() { e.todo.Rule = rule }) })
	rule.show(d.todo.Rule)
	rule.row()
	e.reminder = e.choice("calendar-event-reminder", func(i int) { e.edit(func() { e.todo.Alarms = reminded(e.todo.Alarms, e.alarms, i) }) })
	e.row(symbolic.Bell, "calendar-event-reminder", e.reminder)
	var names []string
	for l := levelNone; l <= levelLow; l++ {
		names = append(names, locale.T().Get(l.message()))
	}
	urgent := e.choice("calendar-todo-priority", func(i int) { e.edit(func() { e.todo.Priority = levelPriorities[i] }) })
	urgent.SetItems(names, int(levelOf(d.todo.Priority)))
	e.row(symbolic.Flag, "calendar-todo-priority", urgent)
	lists := e.calendars(func(k calendarapi.Calendar) bool { return k.Holds.Todos }, d.list, func(id calendarapi.CalendarID) { e.edit(func() { e.list = id }) })
	e.row(symbolic.List, "calendar-todo-list", lists)
	note := func(s string) { e.edit(func() { e.todo.Description = s }) }
	if x == whole && !d.was.ReadOnly {
		e.addBlocks(d.todo.Description, note)
	} else {
		e.addNote(d.todo.Description, 0, note)
	}
	e.fill()
	if d.was.ReadOnly {
		e.title.SetReadOnly(true)
		e.note.SetReadOnly(true)
		e.clock.SetReadOnly(true)
		for _, w := range []interface{ SetEnabled(bool) }{e.clear, rule.usual, e.reminder, urgent, lists} {
			w.SetEnabled(false)
		}
	}
	return e
}

// edit has change be told of.
func (e *todoEditor) edit(change func()) {
	change()
	if e.written != nil {
		e.written()
	}
}

func mapped[T, U any](in []T, by func(T) U) []U {
	out := make([]U, len(in))
	for i, v := range in {
		out[i] = by(v)
	}
	return out
}

// when is the day a todo is planned for, and the time of it, both of which it
// can be without.
func (e *todoEditor) when() widget.Widget {
	c, t := e.c, locale.T()
	e.day = widget.NewLabel(c.cfg.Face(styling.Body), "", 0)
	day := widget.NewButton(e.day, 0, 0)
	day.AddClass(css.Ghost, css.Small, "calendar-field")
	day.SetTooltip(t.Get("calendar-todo-day"))
	day.OnClick = func() {
		if e.was.ReadOnly {
			return
		}
		from := c.plannedDay(e.todo)
		if from.IsZero() {
			from = c.today()
		}
		c.pickDay(day, from, e.planOn)
	}
	e.clock = c.clockEntry("calendar-todo-time", func(at widget.TimeOfDay, said bool) {
		on := c.plannedDay(e.todo)
		switch {
		case e.filling || on.IsZero():
		case said:
			e.plan(momentLike(timeOn(on, at, c.cfg.Zone), planned(e.was.Todo)))
		default:
			e.plan(dayMoment(on))
		}
	})
	e.clock.SetPlaceholder(t.Get("calendar-todo-time"))
	e.clear = widget.NewButton(c.cfg.Icon(symbolic.Close), 0, 0)
	e.clear.AddClass(css.Ghost, css.Icon, css.Small, "calendar-quiet")
	e.clear.SetTooltip(t.Get("calendar-todo-no-day"))
	e.clear.SetAccessibleName(t.Get("calendar-todo-no-day"))
	e.clear.OnClick = func() {
		e.plan(calendarapi.Moment{})
		e.fill()
	}
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(day, false, widget.AlignCenter)
	line.AppendAligned(e.clock, false, widget.AlignCenter)
	line.AppendAligned(e.clear, false, widget.AlignCenter)
	line.Append(widget.NewSpacer(0, 0), true)
	return line
}

func (e *todoEditor) planOn(d widget.Date) {
	e.plan(onDayOf(e.todo, d, e.c))
	e.fill()
}

// onDayOf is the moment on day d at the time that t has, if it has one.
func onDayOf(t calendarapi.Todo, d widget.Date, c *Client) calendarapi.Moment {
	at := planned(t)
	if at.IsZero() || at.Kind == calendarapi.Day {
		return dayMoment(d)
	}
	return momentLike(timeOn(d, timeOf(at.In(c.cfg.Zone)), c.cfg.Zone), at)
}

func (e *todoEditor) plan(at calendarapi.Moment) {
	e.edit(func() {
		days := e.wholeDays()
		e.todo = planAt(e.todo, at)
		if days != e.wholeDays() {
			e.todo.Alarms = nil
			e.fillAlarms()
		}
	})
}

func (e *todoEditor) wholeDays() bool {
	return planned(e.todo).Kind != calendarapi.Instant && planned(e.todo).Kind != calendarapi.Floating
}

func (e *todoEditor) fillAlarms() {
	defer e.fills()()
	e.alarms = e.c.offerAlarms(e.reminder, e.todo.Alarms, e.wholeDays())
}

func (e *todoEditor) fill() {
	e.fillAlarms()
	at := planned(e.todo)
	defer e.fills()()
	text, clock := locale.T().Get("calendar-todo-no-day"), ""
	if !at.IsZero() {
		text = e.c.shortDate(e.c.plannedDay(e.todo))
		if !e.wholeDays() {
			clock = e.c.names.clockTime(at.In(e.c.cfg.Zone))
		}
	}
	e.day.SetText(text)
	e.clock.SetText(clock)
	e.clock.SetVisible(!at.IsZero())
	e.clear.SetVisible(!at.IsZero())
}

// first is the field the editor begins in.
func (e *todoEditor) first() widget.Widget { return e.title }

// sameTodo reports whether two todos say the same: none of something is none,
// whether it came over the bus or not.
func sameTodo(a, b calendarapi.Todo) bool {
	for _, t := range []*calendarapi.Todo{&a, &b} {
		if len(t.Alarms) == 0 {
			t.Alarms = nil
		}
		if len(t.Categories) == 0 {
			t.Categories = nil
		}
	}
	return reflect.DeepEqual(a, b)
}

// differs reports whether the fields say other than the todo was.
func (e *todoEditor) differs() bool {
	return !e.was.ReadOnly && (e.list != e.was.List || !sameTodo(e.todo, e.was.Todo))
}

// kept has what the fields say be what the todo was.
func (e *todoEditor) kept() {
	e.was.List, e.was.Todo = e.list, e.todo
	e.was.Todo.Alarms = slices.Clone(e.todo.Alarms)
}

// keep has the todo be as the fields say.
func (e *todoEditor) keep() {
	switch {
	case e.was.ReadOnly:
		return
	case e.fresh():
		if e.todo.Summary != "" {
			e.c.addTodo(e.c.endOf(e.list), e.todo)
		}
		return
	}
	if !sameTodo(e.todo, e.was.Todo) {
		d, t := e.todoDraft, locale.T()
		e.c.changeTodo(e.was, e.todo, func() {
			if e.refused != nil {
				e.refused()
			}
			e.c.cfg.Host.Offer(t.Get("calendar-todo-kept"), t.Get("calendar-event-edit"), func() { e.c.openTodoEditor(d) })
		})
	}
	if e.list != e.was.List {
		e.c.placeTodo(e.was, calendarapi.Place{List: e.list})
	}
}

func (e *todoEditor) buttons() *widget.Box {
	var remove func()
	if !e.fresh() && !e.was.ReadOnly {
		remove = func() { e.c.removeTodo(e.was) }
	}
	line := e.buttonRow(remove)
	if e.fresh() {
		line.Append(widget.NewSpacer(0, 0), true)
		e.button(line, "calendar-add", e.save, css.SuggestedAction)
	}
	return line
}
