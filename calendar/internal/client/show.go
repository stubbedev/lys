package client

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/urischeme"
)

// whenOpened does fn once the calendars were read, which what others ask of a
// window that has just been opened waits for.
func (c *Client) whenOpened(fn func()) {
	if c.opened {
		fn()
		return
	}
	c.waiting = append(c.waiting, fn)
}

// ShowDay shows the day of a moment, today for none.
func (c *Client) ShowDay(day calendarapi.Moment) {
	c.whenOpened(func() { c.goTo(c.dayOf(day)) })
}

// ShowEvent shows an event on its day, open in the sheet.
func (c *Client) ShowEvent(d calendarapi.Details) {
	c.whenOpened(func() {
		c.goTo(c.dayOf(d.Event.Start))
		c.openSheet(newDraft(d))
	})
}

// showInViews shows an event that the user went to in the window on its day,
// open beside itself.
func (c *Client) showInViews(d calendarapi.Details) {
	c.goTo(c.dayOf(d.Event.Start))
	c.openEditor(newDraft(d), c.anchor(occurrenceID(d.Key)))
}

// ShowTodo shows a todo in its list, open.
func (c *Client) ShowTodo(t calendarapi.Task) {
	c.whenOpened(func() {
		c.showTodos(todoFilter{scope: todosOf, list: t.List})
		c.openTodo(t)
	})
}

// Begin opens a new event for the user to add.
func (c *Client) Begin(d calendarapi.Draft) {
	c.whenOpened(func() {
		s := seed{words: d.Words, title: d.Title, link: d.Link, guests: mapped(d.People, invited)}
		if !d.Start.IsZero() {
			end := d.End
			if end.IsZero() && d.Start.Kind != calendarapi.Day {
				end = calendarapi.At(d.Start.In(c.cfg.Zone).Add(quickadd.UsualLength))
			}
			s.when = c.book.when(d.Start, end)
			c.goTo(c.dayOf(d.Start))
		}
		c.begin(s)
	})
}

// BeginTodo opens a new todo for the user to add.
func (c *Client) BeginTodo(d calendarapi.TodoDraft) {
	c.whenOpened(func() { c.composeTodo("", calendarapi.Todo{Summary: d.Title, URL: d.Link}) })
}

// Open takes in files by their paths and calendars on the web by their
// addresses, and shows the events, todos and days that lys: links lead to.
func (c *Client) Open(what []string) {
	c.whenOpened(func() {
		var paths []string
		for _, w := range what {
			switch a, linked := entryLink(w); {
			case linked:
				c.showLinked(a)
			case isFeed(w):
				c.subscribe(w)
			default:
				paths = append(paths, w)
			}
		}
		c.openFiles(paths, dropPlace{})
	})
}

// showLinked shows the day, the event or the todo of a link, or says that it is
// gone.
func (c *Client) showLinked(a link.Address) {
	if day, err := a.Date(); err == nil {
		c.ShowDay(calendarapi.DayOf(day))
		return
	}
	if a.Kind == link.Todo {
		showOne(c, a, c.cfg.Service.Todos, c.ShowTodo, "calendar-todo-gone", "calendar-read-todo-failed")
		return
	}
	showOne(c, a, c.cfg.Service.Details, c.ShowEvent, "calendar-event-gone", "calendar-read-event-failed")
}

func showOne[T any](c *Client, a link.Address, read func(context.Context, []calendarapi.Key) ([]T, error), show func(T), gone, failed string) {
	ask(c, func(ctx context.Context) (T, error) {
		keys, err := c.cfg.Service.ByUID(ctx, a.ID)
		if err != nil {
			var none T
			return none, err
		}
		return one(read(ctx, keys))
	}, func(got T, err error) {
		switch {
		case errors.Is(err, calendarapi.ErrNoSuchEntry):
			c.cfg.Host.Toast(locale.T().Get(gone), nil)
		case err != nil:
			c.failed(locale.T().Get(failed), fmt.Errorf("open %s: %w", a, err), func() { showOne(c, a, read, show, gone, failed) })
		default:
			show(got)
		}
	})
}

// IsAddress reports what Open takes by its address, and not as a file.
func IsAddress(arg string) bool {
	_, linked := entryLink(arg)
	return linked || isFeed(arg)
}

// entryLink is the address of an event, a todo or a day.
func entryLink(arg string) (link.Address, bool) {
	a, err := link.Parse(arg)
	if err != nil {
		return a, false
	}
	_, noDay := a.Date()
	return a, noDay == nil || a.Kind == link.Event || a.Kind == link.Todo
}

// isFeed reports the address of a calendar on the web.
func isFeed(arg string) bool {
	_, ok := urischeme.Cut(arg, urischeme.Webcal)
	return ok
}
