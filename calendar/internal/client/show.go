package client

import (
	"github.com/stubbedev/lys/calendar/calendarapi"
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

// ShowEvent shows an event on its day, open.
func (c *Client) ShowEvent(d calendarapi.Details) {
	c.whenOpened(func() {
		c.goTo(c.dayOf(d.Event.Start))
		c.openEditor(newDraft(d), c.anchor(occurrenceID(d.Key)))
	})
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
				end = calendarapi.At(d.Start.In(c.cfg.Zone).Add(usualLength))
			}
			s.when = c.book.when(d.Start, end)
			c.goTo(c.dayOf(d.Start))
		}
		c.composeAs(s)
	})
}

// BeginTodo opens a new todo for the user to add.
func (c *Client) BeginTodo(d calendarapi.TodoDraft) {
	c.whenOpened(func() { c.composeTodo("", calendarapi.Todo{Summary: d.Title, URL: d.Link}) })
}

// Open takes in files by their paths, and calendars on the web by their
// addresses.
func (c *Client) Open(what []string) {
	c.whenOpened(func() {
		var paths []string
		for _, w := range what {
			if IsFeed(w) {
				c.subscribe(w)
			} else {
				paths = append(paths, w)
			}
		}
		c.openFiles(paths, dropPlace{})
	})
}

// IsFeed reports the address of a calendar on the web.
func IsFeed(arg string) bool {
	_, ok := urischeme.Cut(arg, urischeme.Webcal)
	return ok
}
