package client

import (
	"context"
	"errors"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/ui/widget"
)

// openTodo shows t: at the right of the todos, and beside it elsewhere.
func (c *Client) openTodo(t calendarapi.Task) {
	if c.views.kind == todosView {
		c.views.todos.page.open(t)
		return
	}
	c.openTodoEditor(newTodoDraft(t))
}

func (c *Client) openTodoEditor(d todoDraft) {
	c.openFields(func(leave func()) fields { return newTodoEditor(c, d, brief, leave) }, c.anchor(taskID(d.was.Key)))
}

// composeTodo begins a todo as t in list, the usual one for "", that something
// outside of the window asks for.
func (c *Client) composeTodo(list calendarapi.CalendarID, t calendarapi.Todo) {
	list, ok := c.listFor(list)
	if !ok {
		return
	}
	t.Alarms = c.newTodoAlarms(t.Planned())
	d := newTodoDraft(calendarapi.Task{List: list, Todo: t})
	c.slideInForm("calendar-todo", newTodoEditor(c, d, whole, c.sheetBody.leave))
}

func (c *Client) addTodo(at calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) {
	ask(c, func(ctx context.Context) (calendarapi.Changed, error) { return c.cfg.Service.AddTodo(ctx, at, t, r) },
		func(done calendarapi.Changed, err error) {
			c.settled("calendar-todo-added", done.Undo, err, func() { c.addTodo(at, t, r) })
		})
}

// changeTodo has t be as to says, after asking which times of one that
// repeats; abandoned is for when that is not answered.
func (c *Client) changeTodo(t calendarapi.Task, to calendarapi.Todo, abandoned func()) {
	shown := t
	shown.Todo = to
	if i, ok := c.book.task(shown); ok {
		c.book.replace(i)
	}
	words := locale.T()
	q := question{title: words.Get("calendar-ask-save"), verb: words.Get("calendar-save")}
	if t.Todo.Rule != "" {
		q = q.ofWhich(words.Get("calendar-ask-change"), t.Todo.Rule, to.Rule)
	}
	c.settle(q, c.anchor(taskID(t.Key)), func(scope calendarapi.Scope, _ calendarapi.Tell) { c.applyTodo(t, to, scope) }, func() {
		c.reread()
		abandoned()
	})
}

func (c *Client) applyTodo(t calendarapi.Task, to calendarapi.Todo, scope calendarapi.Scope) {
	write(c, func(ctx context.Context) (calendarapi.Changed, error) {
		return c.cfg.Service.ChangeTodo(ctx, t.Key, scope, t.Todo, to)
	}, func(done calendarapi.Changed, err error) {
		c.settled("calendar-todo-changed", done.Undo, err, func() { c.applyTodo(t, to, scope) })
	})
}

// planTodo plans t for day d, at the time of day it has.
func (c *Client) planTodo(t calendarapi.Task, d widget.Date) {
	c.regroup(t, dayGroup{d})
}

// rescheduleTodo has t be when the views say it was dragged to.
func (c *Client) rescheduleTodo(t calendarapi.Task, when widget.EventWhen) {
	was := t.Todo.Planned()
	at, _ := moments(when, was, was)
	c.changeTodo(t, t.Todo.PlannedAt(at), func() {})
}

func (c *Client) placeTodo(t calendarapi.Task, to calendarapi.Place) {
	c.placeTodoReaching(t, to, calendarapi.Own)
}

func (c *Client) placeTodoReaching(t calendarapi.Task, to calendarapi.Place, r calendarapi.Reach) {
	write(c, func(ctx context.Context) (calendarapi.Changed, error) {
		return c.cfg.Service.PlaceTodo(ctx, t.Key, to, r)
	},
		func(done calendarapi.Changed, err error) {
			if errors.Is(err, calendarapi.ErrAssigned) {
				c.askOriginals(t, movingOriginals, func() { c.placeTodoReaching(t, to, calendarapi.Originals) })
				return
			}
			c.settled("calendar-todo-moved", done.Undo, err, func() { c.placeTodoReaching(t, to, r) })
		})
}

// loss is what is asked before something deletes the originals of todos that
// were assigned to the user: the messages of its title, of what comes of it
// and of its button.
type loss struct{ title, note, verb string }

var (
	deletingOriginals = loss{"calendar-ask-delete-originals", "calendar-delete-originals-note", "calendar-delete-originals"}
	movingOriginals   = loss{"calendar-ask-move-originals", "calendar-move-originals-note", "calendar-move-originals"}
)

// askOriginals asks whether to do what deletes the originals of t and its
// parts, and says how many they are.
func (c *Client) askOriginals(t calendarapi.Task, of loss, do func()) {
	c.reread()
	ask(c, func(ctx context.Context) ([]calendarapi.Task, error) {
		return c.cfg.Service.AssignedTodos(ctx, []calendarapi.Key{t.Key})
	}, func(assigned []calendarapi.Task, err error) {
		words := locale.T()
		if err != nil {
			c.failed(words.Get("calendar-change-failed"), err, func() { c.askOriginals(t, of, do) })
			return
		}
		q := question{title: words.Get(of.title), note: words.Get(of.note, i18n.Int("count", int64(len(assigned)))), verb: words.Get(of.verb)}
		c.settle(q, c.anchor(taskID(t.Key)), func(calendarapi.Scope, calendarapi.Tell) { do() }, func() {})
	})
}

func (c *Client) removeTodo(t calendarapi.Task) {
	if t.ReadOnly {
		c.cfg.Host.Toast(locale.T().Get("calendar-read-only"), nil)
		return
	}
	c.deleteTodo(t, calendarapi.Own)
}

func (c *Client) deleteTodo(t calendarapi.Task, r calendarapi.Reach) {
	c.book.hide(taskID(t.Key))
	ask(c, func(ctx context.Context) (calendarapi.Token, error) {
		return c.cfg.Service.DeleteTodos(ctx, []calendarapi.Key{t.Key}, r)
	}, func(undo calendarapi.Token, err error) {
		if errors.Is(err, calendarapi.ErrAssigned) {
			c.askOriginals(t, deletingOriginals, func() { c.deleteTodo(t, calendarapi.Originals) })
			return
		}
		c.settled("calendar-todo-deleted", undo, err, func() { c.deleteTodo(t, r) })
	})
}

func (c *Client) setDone(t calendarapi.Task, done bool) {
	message := "calendar-todo-reopened"
	shown := t
	shown.Done = 0
	if done {
		message = "calendar-todo-done"
		shown.Done = c.cfg.Now().Unix()
	}
	if i, ok := c.book.task(shown); ok {
		c.book.replace(i)
	}
	if v := c.views.todos; v != nil {
		v.checked(shown)
	}
	ask(c, func(ctx context.Context) (calendarapi.Token, error) {
		return c.cfg.Service.SetDone(ctx, []calendarapi.Key{t.Key}, done)
	}, func(undo calendarapi.Token, err error) {
		c.settled(message, undo, err, func() { c.setDone(t, done) })
	})
}

// showTodos opens the view of the todos on those of f.
func (c *Client) showTodos(f todoFilter) {
	c.views.open(todosView)
	c.views.todos.showOnly(f)
	c.side.mark()
}

// writeTodo has the keyboard where a new todo is written.
func (c *Client) writeTodo() {
	c.views.open(todosView)
	c.focus(c.views.todos.add.Entry)
}
