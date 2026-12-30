package client

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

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
	e.name(role, "calendar-todo-new", func() string { return e.todo.Summary }, func(s string) { e.edit(func() { e.todo.Summary = strings.TrimSpace(s) }) })
	e.addProblem(d.was.Key)
	e.addLink(func() string { return e.todo.URL }, e.unlink)
	e.row(symbolic.Clock, "calendar-event-when", e.when())
	rule := newRepeatField(&e.form, func() widget.Date { return c.dayOf(e.todo.Planned()) }, func(rule string) { e.edit(func() { e.todo.Rule = rule }) })
	rule.show(d.todo.Rule)
	says(&e.form, func() string { return e.todo.Rule }, rule.show)
	rule.row()
	e.reminder = e.choice("calendar-event-reminder", func(i int) { e.edit(func() { e.todo.Alarms = reminded(e.todo.Alarms, e.alarms, i) }) })
	e.row(symbolic.Bell, "calendar-event-reminder", e.reminder)
	levels := todofield.Levels[:]
	urgent := e.choice("calendar-todo-priority", func(i int) { e.edit(func() { e.todo.Priority = levels[i].Priority(e.todo.Priority) }) })
	level := func() int { return slices.Index(levels, todofield.LevelOf(e.todo.Priority)) }
	urgent.SetItems(mapped(levels, todofield.Level.Said), level())
	says(&e.form, level, urgent.SetSelected)
	e.row(symbolic.Flag, "calendar-todo-priority", urgent)
	lists := e.calendars(func(k calendarapi.Calendar) bool { return k.Holds.Todos }, func() calendarapi.CalendarID { return e.list }, func(id calendarapi.CalendarID) { e.edit(func() { e.list = id }) })
	e.row(symbolic.List, "calendar-todo-list", lists)
	said := func() string { return e.todo.Description }
	note := func(s string) { e.edit(func() { e.todo.Description = s }) }
	if x == whole && !d.was.ReadOnly {
		e.addBlocks(said, note)
	} else {
		e.addNote(said, 0, note)
	}
	e.fill()
	says(&e.form, func() []calendarapi.Alarm { return e.todo.Alarms }, func([]calendarapi.Alarm) { e.fillAlarms() })
	says(&e.form, func() calendarapi.Moment { return e.todo.Planned() }, func(calendarapi.Moment) { e.fill() })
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

// unlink takes away what the todo is about, nil for a todo that stays as it is.
func (e *todoEditor) unlink(string) func() {
	if e.was.ReadOnly {
		return nil
	}
	return func() {
		e.edit(func() { e.todo.URL = "" })
		e.c.focus(e.title)
	}
}

// become has the fields show what the todo is now, but those that say what is not
// kept yet.
func (e *todoEditor) become(now calendarapi.Task) {
	e.form.become(func() {
		mine, was := e.todo, e.was.Todo
		e.todo = rebased(mine, was, now.Todo)
		if mine.Start != was.Start || mine.Due != was.Due {
			e.todo.Start, e.todo.Due, e.todo.Alarms = mine.Start, mine.Due, mine.Alarms
		}
		if e.list == e.was.List {
			e.list = now.List
		}
		e.was = now
	})
}

// refresh reads the todo again, which closes the form of one that is gone.
func (e *todoEditor) refresh() {
	if e.fresh() {
		return
	}
	service, key := e.c.cfg.Service, e.was.Key
	renew(e.c, &e.form, func(ctx context.Context) (calendarapi.Task, error) {
		return one(service.Todos(ctx, []calendarapi.Key{key}))
	}, func() {
		if !e.differs() {
			e.leave()
		}
	}, e.become)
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
			e.plan(e.was.Todo.Planned().At(timeOn(on, at, c.cfg.Zone)))
		default:
			e.plan(dayMoment(on))
		}
	})
	e.clock.SetPlaceholder(t.Get("calendar-todo-time"))
	e.clear = e.quiet(symbolic.Close, t.Get("calendar-todo-no-day"), func() {
		e.plan(calendarapi.Moment{})
		e.fill()
	})
	line := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceXS), 0)
	line.AddClass("calendar-todo-when")
	line.AppendAligned(day, false, widget.AlignCenter)
	line.AppendAligned(e.clock, false, widget.AlignCenter)
	line.AppendAligned(e.clear, false, widget.AlignCenter)
	line.Append(widget.NewSpacer(0, 0), true)
	return line
}

func (e *todoEditor) planOn(d widget.Date) {
	e.plan(e.todo.Planned().OnDay(d.Time(), e.c.cfg.Zone))
	e.fill()
}

func (e *todoEditor) plan(at calendarapi.Moment) {
	e.edit(func() {
		days, was := e.wholeDays(), e.todo.Planned()
		e.todo = e.todo.PlannedAt(at)
		switch {
		case e.fresh() && (was.IsZero() != at.IsZero() || days != e.wholeDays()):
			e.todo.Alarms = e.c.newTodoAlarms(at)
		case days != e.wholeDays():
			e.todo.Alarms = nil
		default:
			return
		}
		e.fillAlarms()
	})
}

func (e *todoEditor) wholeDays() bool {
	return e.todo.Planned().Kind != calendarapi.Instant && e.todo.Planned().Kind != calendarapi.Floating
}

func (e *todoEditor) fillAlarms() {
	defer e.fills()()
	e.alarms = e.c.offerAlarms(e.reminder, e.todo.Alarms, e.wholeDays())
}

func (e *todoEditor) fill() {
	e.fillAlarms()
	at := e.todo.Planned()
	defer e.fills()()
	text, clock := locale.T().Get("calendar-todo-no-day"), ""
	if !at.IsZero() {
		text = e.c.words.Date(e.c.plannedDay(e.todo))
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

func sameTodo(a, b calendarapi.Todo) bool { return len(differing(a, b)) == 0 }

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
			e.c.addTodo(e.c.endOf(e.list), e.todo, calendarapi.RemindAsGiven)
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
