package client

import (
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

func (c *Client) menuAt(at widget.Boundser, items []widget.MenuItem) {
	widget.OpenMenu(c.views.todos.root, at, c.cfg.Face(styling.Body), items, widget.MenuOptions{Gap: widget.PopoverGap()})
}

// dayMenu puts t off to another day.
func (c *Client) dayMenu(t calendarapi.Task) []widget.MenuItem {
	return c.field.DaysMenu(t.Todo, c.anchor(taskID(t.Key)), func(day widget.Date) {
		if day.IsZero() {
			c.regroup(t, spanNever)
		} else {
			c.regroup(t, dayGroup{day})
		}
	})
}

func (c *Client) priorityMenu(t calendarapi.Task) []widget.MenuItem {
	return c.field.LevelsMenu(todofield.LevelOf(t.Todo.Priority), func(l todofield.Level) { c.regroup(t, levelGroup{l}) })
}

func (c *Client) listMenu(t calendarapi.Task) []widget.MenuItem {
	return c.field.ListsMenu(t.List, func(id calendarapi.CalendarID) { c.regroup(t, listGroup{id}) })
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
func (v *todos) arranging() { v.c.menuAt(v.grouper, v.arrangeMenu()) }

// groupMenu is what the todos on show can stand together by.
func (v *todos) groupMenu() []widget.MenuItem {
	var out []widget.MenuItem
	for _, g := range groupings(v.filter.scope, v.layout()) {
		out = append(out, todofield.Option(nil, locale.T().Get(g.message()), v.grouping() == g, func() { v.group(g) }))
	}
	return out
}

// group has the todos of the scope on show stand together by g from now on.
func (v *todos) group(g grouping) {
	scope := v.filter.scope
	v.c.remembered.Change(func(r *Remembered) { r.Groups = chosenFor(r.Groups, scope, g) })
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
