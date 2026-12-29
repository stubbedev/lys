package client

import (
	"maps"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

func (c *Client) menuAt(at widget.Boundser, items []widget.MenuItem) {
	widget.OpenMenu(c.views.todos.list, at, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
}

// option is an entry of a menu that has one of several.
func option(label string, chosen bool, do func()) widget.MenuItem {
	return widget.MenuItem{Label: label, Kind: widget.ItemRadio, Checked: chosen, OnClick: do}
}

// dayMenu has the days a todo is put off to most, and every other.
func (c *Client) dayMenu(t calendarapi.Task) []widget.MenuItem {
	words, today, on := locale.T(), c.today(), c.plannedDay(t.Todo)
	to := func(message string, day widget.Date) widget.MenuItem {
		return option(words.Get(message), day == on, func() { c.planTodo(t, day) })
	}
	from := on
	if from.IsZero() {
		from = today
	}
	return []widget.MenuItem{
		to("calendar-today", today), to("calendar-tomorrow", today.AddDays(1)), to("calendar-next-week", c.weekEnd().AddDays(1)),
		{Label: words.Get("calendar-todo-choose-day"), OnClick: func() {
			c.chooseDay(c.anchor(taskID(t.Key)), from, func(day widget.Date) { c.planTodo(t, day) })
		}},
		widget.MenuSeparator(),
		option(words.Get("calendar-todo-no-day"), on.IsZero(), func() { c.regroup(t, spanNever) }),
	}
}

func (c *Client) priorityMenu(t calendarapi.Task) []widget.MenuItem {
	var out []widget.MenuItem
	for _, l := range []level{levelHigh, levelMedium, levelLow, levelNone} {
		out = append(out, option(locale.T().Get(l.message()), levelOf(t.Todo.Priority) == l, func() { c.regroup(t, levelGroup{l}) }))
	}
	return out
}

func (c *Client) listMenu(t calendarapi.Task) []widget.MenuItem {
	var out []widget.MenuItem
	for _, k := range c.calendars {
		if g := (listGroup{k.ID}); k.Holds.Todos && g.takes(c) {
			out = append(out, option(k.Look.Name, k.ID == t.List, func() { c.regroup(t, g) }))
		}
	}
	return out
}

// todoMenu is everything that can be done with a todo.
func (c *Client) todoMenu(t calendarapi.Task) []widget.MenuItem {
	words := locale.T()
	open := widget.MenuItem{Label: openTodoAction.Title(words), Accel: openTodoAction.Keys[0].Label(), OnClick: func() { c.openTodo(t) }}
	if t.ReadOnly {
		return []widget.MenuItem{open}
	}
	check := widget.MenuItem{Label: checkAction.Title(words), Accel: checkAction.Keys[0].Label(), OnClick: func() { c.setDone(t, t.Done == 0) }}
	if t.Done != 0 {
		check.Label = words.Get("calendar-todo-reopen")
	}
	return []widget.MenuItem{
		open, check, widget.MenuSeparator(),
		{Label: setDayAction.Title(words), Items: c.dayMenu(t)},
		{Label: setPriorityAction.Title(words), Items: c.priorityMenu(t)},
		{Label: setListAction.Title(words), Items: c.listMenu(t)},
		widget.MenuSeparator(),
		{Label: deleteTodoAction.Title(words), Accel: deleteTodoAction.Keys[0].Label(), OnClick: func() { c.removeTodo(t) }},
	}
}

// groupMenu is what the todos on show can stand together by.
func (v *todos) groupMenu() []widget.MenuItem {
	var out []widget.MenuItem
	for _, g := range groupings(v.filter.scope) {
		out = append(out, option(locale.T().Get(g.message()), v.grouping() == g, func() { v.group(g) }))
	}
	return out
}

// group has the todos of the scope on show stand together by g from now on.
func (v *todos) group(g grouping) {
	scope := v.filter.scope
	v.c.remembered.Change(func(r *Remembered) {
		chosen := map[todoScope]grouping{scope: g}
		maps.Copy(chosen, r.Groups)
		chosen[scope] = g
		r.Groups = chosen
	})
	v.inline = nil
	v.fill()
}

// ofChosen is an action for the todo that is chosen in the list, which opens a
// menu at it.
func ofChosen(menu func(*Client, calendarapi.Task) []widget.MenuItem) func(*Client, widget.Widget) {
	return func(c *Client, _ widget.Widget) {
		if r, ok := c.views.todos.list.at(c.views.todos.list.Selected()); ok {
			c.menuAt(c.anchor(taskID(r.task.Key)), menu(c, r.task))
		}
	}
}

// hasChosen reports whether the keyboard is at a todo that can be changed.
func hasChosen(_ *Client, focused widget.Widget) bool {
	l, ok := focused.(*todoList)
	if !ok {
		return false
	}
	r, ok := l.at(l.Selected())
	return ok && !r.task.ReadOnly
}

func inTodos(c *Client, _ widget.Widget) bool { return c.views.kind == todosView }
