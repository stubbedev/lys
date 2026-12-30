package client

import (
	"maps"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

func (c *Client) menuAt(at widget.Boundser, items []widget.MenuItem) {
	widget.OpenMenu(c.views.todos.root, at, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
}

// option is an entry of a menu that has one of several.
func option(label string, chosen bool, do func()) widget.MenuItem {
	return widget.MenuItem{Label: label, Kind: widget.ItemRadio, Checked: chosen, OnClick: do}
}

// dayMenu puts t off to another day.
func (c *Client) dayMenu(t calendarapi.Task) []widget.MenuItem {
	return c.daysMenu(t.Todo, c.anchor(taskID(t.Key)), func(g todoGroup) { c.regroup(t, g) })
}

// daysMenu has the days a todo is put off to most, and every other below at.
func (c *Client) daysMenu(t calendarapi.Todo, at widget.Boundser, to func(todoGroup)) []widget.MenuItem {
	words, today, on := locale.T(), c.today(), c.plannedDay(t)
	day := func(message string, day widget.Date) widget.MenuItem {
		return option(words.Get(message), day == on, func() { to(dayGroup{day}) })
	}
	from := on
	if from.IsZero() {
		from = today
	}
	return []widget.MenuItem{
		day("calendar-today", today), day("calendar-tomorrow", today.AddDays(1)), day("calendar-next-week", c.weekEnd().AddDays(1)),
		{Label: words.Get("calendar-todo-choose-day"), OnClick: func() {
			c.chooseDay(at, from, func(day widget.Date) { to(dayGroup{day}) })
		}},
		widget.MenuSeparator(),
		option(words.Get("calendar-todo-no-day"), on.IsZero(), func() { to(spanNever) }),
	}
}

func (c *Client) priorityMenu(t calendarapi.Task) []widget.MenuItem {
	return levelsMenu(levelOf(t.Todo.Priority), func(g todoGroup) { c.regroup(t, g) })
}

func levelsMenu(is level, to func(todoGroup)) []widget.MenuItem {
	var out []widget.MenuItem
	for _, l := range []level{levelHigh, levelMedium, levelLow, levelNone} {
		out = append(out, option(locale.T().Get(l.message()), l == is, func() { to(levelGroup{l}) }))
	}
	return out
}

func (c *Client) listMenu(t calendarapi.Task) []widget.MenuItem {
	return c.listsMenu(t.List, func(g todoGroup) { c.regroup(t, g) })
}

func (c *Client) listsMenu(is calendarapi.CalendarID, to func(todoGroup)) []widget.MenuItem {
	var out []widget.MenuItem
	for _, k := range c.calendars {
		if g := (listGroup{k.ID}); k.Holds.Todos && g.takes(c) {
			out = append(out, option(k.Look.Name, k.ID == is, func() { to(g) }))
		}
	}
	return out
}

// rulesMenu has the usual ways to repeat.
func (c *Client) rulesMenu(is string, to func(rule string)) []widget.MenuItem {
	rules, chosen := c.rules(is)
	out := make([]widget.MenuItem, len(rules))
	for i, rule := range rules {
		out[i] = option(c.sayRule(rule), i == chosen, func() { to(rule) })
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

// arranging opens how the todos on show are arranged.
func (v *todos) arranging() { v.c.menuAt(v.grouper, v.groupMenu()) }

// groupMenu is what the todos on show can stand together by.
func (v *todos) groupMenu() []widget.MenuItem {
	var out []widget.MenuItem
	for _, g := range groupings(v.filter.scope, v.layout()) {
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

// bound is a with what it does, for the actions that the views name themselves.
func bound(a action, do func(*Client, widget.Widget), applies func(*Client, widget.Widget) bool) action {
	a.Do, a.Applies = do, applies
	return a
}

// menuOfChosen is a for the todo that is chosen in the list, at which it opens
// menu.
func menuOfChosen(a action, menu func(*Client, calendarapi.Task) []widget.MenuItem) action {
	return bound(a, func(c *Client, focused widget.Widget) {
		if r, ok := chosenIn(focused); ok {
			c.menuAt(c.anchor(taskID(r.task.Key)), menu(c, r.task))
		}
	}, hasChosen)
}

// hasChosen reports whether the keyboard is at a todo that can be changed.
func hasChosen(_ *Client, focused widget.Widget) bool {
	r, ok := chosenIn(focused)
	return ok && !r.task.ReadOnly
}

func chosenIn(focused widget.Widget) (todoRow, bool) {
	l, ok := focused.(*todoList)
	if !ok {
		return todoRow{}, false
	}
	return l.at(l.Selected())
}

func inTodos(c *Client, _ widget.Widget) bool { return c.views.kind == todosView }
