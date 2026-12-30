package client

import (
	"context"
	"errors"
	"reflect"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/wording"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// anchor is what a popover about the event id opens beside: the piece of it
// in view, or the views where there is none.
func (c *Client) anchor(id widget.EventID) widget.Boundser {
	r, ok := c.views.shown.bounds(id)
	return c.beside(r, ok)
}

func (c *Client) beside(r render.Rect, ok bool) widget.Boundser {
	in := c.views.root.Bounds()
	if shown := r.Intersect(in); ok && !shown.Empty() {
		return app.AnchorRect(shown)
	}
	return app.AnchorRect(render.Rect{X: in.X + in.W/2, Y: in.Y + in.H/3, W: 1, H: 1})
}

// open shows the event or the todo id beside it.
func (c *Client) open(id widget.EventID) {
	i, ok := c.book.find(id)
	if !ok {
		return
	}
	switch e := i.entry.(type) {
	case occurrence:
		c.details(e.Key, "calendar-read-event-failed", func(d calendarapi.Details) {
			c.openEditor(newDraft(d), c.anchor(id))
		})
	case task:
		c.openTodo(e.Task)
	}
}

// details reads the event of k in full.
func (c *Client) details(k calendarapi.Key, message string, then func(calendarapi.Details)) {
	ask(c, func(ctx context.Context) (calendarapi.Details, error) {
		return one(c.cfg.Service.Details(ctx, []calendarapi.Key{k}))
	}, func(d calendarapi.Details, err error) {
		if err != nil {
			c.failed(locale.T().Get(message), err, func() { c.details(k, message, then) })
			c.reread()
			return
		}
		then(d)
	})
}

// todo reads the todo of k.
func (c *Client) todo(k calendarapi.Key, then func(calendarapi.Task)) {
	ask(c, func(ctx context.Context) (calendarapi.Task, error) {
		return one(c.cfg.Service.Todos(ctx, []calendarapi.Key{k}))
	}, func(t calendarapi.Task, err error) {
		if err != nil {
			c.failed(locale.T().Get("calendar-read-todo-failed"), err, func() { c.todo(k, then) })
			return
		}
		then(t)
	})
}

// compose begins an event at when, its title in focus.
func (c *Client) compose(when widget.EventWhen) { c.composeAs(seed{when: when}, c.openNew) }

// seed is what a new event begins with.
type seed struct {
	// when is its time, nil for the next hour of the day the window is at.
	when widget.EventWhen
	// title is what it is called, and words what is read as if it were typed.
	title, words string
	// link is what it is about, and note what is said of it.
	link, note string
	guests     []calendarapi.Guest
}

// begin begins an event that something outside of the window asks for.
func (c *Client) begin(s seed) { c.composeAs(s, c.openSheet) }

// openNew shows a new event beside where it is in the views.
func (c *Client) openNew(d draft) {
	c.openEditor(d, c.beside(c.draw(d)))
}

// draw has the views show a new event as it is written so far, and says where.
func (c *Client) draw(d draft) (render.Rect, bool) {
	return c.views.shown.draft(widget.EventDraft{Title: d.event.Summary, When: c.book.when(d.event.Start, d.event.End)})
}

// composeAs begins an event as s and has open show it.
func (c *Client) composeAs(s seed, open func(d draft)) {
	calendar, ok := c.usualCalendar()
	if !ok {
		c.cfg.Host.Toast(locale.T().Get("calendar-no-calendar"), nil)
		return
	}
	var d calendarapi.Details
	d.Calendar, d.Mine = calendar, true
	d.Event.Summary, d.Event.URL, d.Event.Description, d.Event.Guests = s.title, s.link, s.note, s.guests
	if s.when == nil {
		start := c.nextHour(c.day)
		s.when = widget.EventTimes{Start: start, End: start.Add(quickadd.UsualLength)}
	}
	d.Event.Start, d.Event.End = moments(s.when, d.Event.Start, d.Event.End)
	d.Event.Alarms = c.newEventAlarms(d.Event.Start)
	begun := newDraft(d)
	begun.words = s.words
	open(begun)
}

// composeHere begins an event on the day the window is at, at the next hour.
func (c *Client) composeHere() { c.composeAs(seed{}, c.openNew) }

// usualCalendar is the one new events go to.
func (c *Client) usualCalendar() (calendarapi.CalendarID, bool) {
	k, ok := calendarapi.ForNewEvents(c.calendars)
	return k.ID, ok
}

// fields are the form of an event or a todo.
type fields interface {
	widget.Widget
	buttons() *widget.Box
	// first is the field it begins in.
	first() widget.Widget
	// keep saves what the fields say.
	keep()
	// refresh has them show what the service says now.
	refresh()
	// close is told once the form is gone.
	close()
}

// renew has the form e become what read finds, and lost be told of nothing there.
func renew[T any](c *Client, e *form, read func(context.Context) (T, error), lost func(), become func(T)) {
	still := c.steady()
	ask(c, read, func(now T, err error) {
		switch {
		case e.over || !still():
		case errors.Is(err, calendarapi.ErrNoSuchEntry):
			lost()
		case err != nil:
			c.book.readOr(err)
		default:
			become(now)
		}
	})
}

func (c *Client) openEditor(d draft, at widget.Boundser) {
	c.openFields(func(leave func()) fields { return newEditor(c, d, brief, leave) }, at)
}

// openFields opens a form beside at. Going elsewhere keeps what was written.
func (c *Client) openFields(build func(leave func()) fields, at widget.Boundser) {
	var dismiss func()
	left := false
	leave := func() {
		left = true
		dismiss()
	}
	e := build(leave)
	c.editing = e
	card := &leaver{widget.NewBox(widget.Column, c.cfg.Space(tokens.SpaceSM), 0), leave}
	card.AddClass("calendar-event-popover")
	card.SetSizeRequest(c.cfg.Px(popoverW), 0)
	card.Append(e, false)
	card.Append(e.buttons(), false)
	dismiss = c.popover(app.PopoverConfig{Anchor: at, Gravity: app.GravityRight, Content: card, Focus: e.first(), OnClosed: func() {
		c.closed(e)
		if !left {
			e.keep()
		}
	}})
}

// closed takes off the views what they showed for the form e.
func (c *Client) closed(e fields) {
	e.close()
	if c.editing == e {
		c.editing = nil
	}
	c.views.shown.draft(widget.EventDraft{})
	c.book.beside(nil)
}

func (c *Client) newSheet() {
	cfg := c.cfg
	leave := func() {
		c.sheetLeft = true
		c.sheet.SetOpen(false)
	}
	c.sheetBody, c.sheetFoot = &leaver{widget.NewBox(widget.Column, 0, 0), leave}, &leaver{widget.NewBox(widget.Column, 0, 0), leave}
	scroll := widget.NewScroll(c.sheetBody)
	scroll.VerticalOnly, scroll.FillX, scroll.FillY, scroll.ShowBars, scroll.Overlay = true, true, true, true, true
	c.sheet = widget.NewSheet(c.panes.adaptive, scroll, widget.SheetRight)
	c.sheet.SetWidth(cfg.Px(sheetW))
	c.sheet.SetFooter(c.sheetFoot)
	c.sheet.OnClosed = func() {
		if c.sheetHas == nil {
			return
		}
		c.emptySheet()
		c.focus(c.views.shown.focus())
	}
}

// emptySheet has the sheet show nothing.
func (c *Client) emptySheet() {
	had, left := c.sheetHas, c.sheetLeft
	c.sheetHas = nil
	c.sheetBody.Clear()
	c.sheetFoot.Clear()
	if had != nil {
		had.closed(left)
	}
}

// sheeted is what the sheet shows.
type sheeted struct {
	// name is the message of what it is.
	name  string
	body  widget.Widget
	first widget.Widget
	// foot is what stays below body as that scrolls, nil for nothing.
	foot *widget.Box
	// closed is told once it is gone, and whether it was left as it was.
	closed func(left bool)
}

// slideIn shows s beside the views, in place of what the sheet has. Unlike a
// popover it needs no press or key before it, so it is for what is asked for
// from outside of the window.
func (c *Client) slideIn(s sheeted) {
	c.emptySheet()
	c.sheetHas, c.sheetLeft = &s, false
	c.sheet.SetHeader(c.cfg.Font, locale.T().Get(s.name), "")
	c.sheetBody.Append(s.body, false)
	if s.foot != nil {
		c.sheetFoot.Append(s.foot, false)
	}
	c.sheet.SetOpen(true)
	c.focus(s.first)
}

// slideInForm is slideIn for the form e of name. Closing it keeps what was
// written.
func (c *Client) slideInForm(name string, e fields) {
	c.slideIn(sheeted{name: name, body: e, first: e.first(), foot: e.buttons(), closed: func(left bool) {
		c.closed(e)
		if !left {
			e.keep()
		}
	}})
	c.editing = e
}

// openSheet shows all of an event beside the views, a new one in them too.
func (c *Client) openSheet(d draft) {
	c.emptySheet()
	if d.fresh() {
		c.draw(d)
	}
	c.slideInForm("calendar-event", newEditor(c, d, whole, c.sheetBody.leave))
}

// first is the field an editor begins in.
func (e *editor) first() widget.Widget { return e.title }

// draftItem is how an event shows while the service is told of it.
func (c *Client) draftItem(d draft) *item {
	color := d.event.Color
	if k, ok := c.calendar(d.calendar); ok && color == "" {
		color = k.Look.Color
	}
	return c.book.occurrence(calendarapi.Occurrence{
		Key: d.was.Key, Calendar: d.calendar, UID: d.was.UID, Summary: d.event.Summary, Location: d.event.Location, Color: color,
		Start: d.event.Start, End: d.event.End, Status: d.event.Status, Answer: d.was.Answer, Repeats: d.was.Repeats, Call: d.was.Call,
	})
}

// add adds the event of d, on show at once.
func (c *Client) add(d draft) {
	c.book.replace(c.draftItem(d))
	ask(c, func(ctx context.Context) (calendarapi.Changed, error) {
		return c.cfg.Service.AddEvent(ctx, d.calendar, d.event, d.tells())
	}, func(done calendarapi.Changed, err error) {
		c.settled("calendar-event-added", done.Undo, err, func() { c.add(d) })
	})
}

// tells is whom to tell of a new event: whoever is asked to it.
func (d draft) tells() calendarapi.Tell {
	if len(d.event.Guests) > 0 {
		return calendarapi.TellGuests
	}
	return calendarapi.TellNobody
}

// settled tells how a change went and shows what is so now.
func (c *Client) settled(message string, undo calendarapi.Token, err error, again func()) {
	t := locale.T()
	switch {
	case errors.Is(err, calendarapi.ErrReadOnly):
		c.cfg.Host.Toast(t.Get("calendar-read-only"), nil)
	case err != nil:
		c.failed(t.Get("calendar-change-failed"), err, again)
	default:
		c.history.Add(t.Get(message), undo)
	}
	c.reread()
}

// change has an event be as d says, after asking what has to be; abandoned is
// for when that is not answered.
func (c *Client) change(d draft, abandoned func()) {
	if !d.changed() {
		return
	}
	i := c.draftItem(d)
	c.book.replace(i)
	t := locale.T()
	q := question{title: t.Get("calendar-ask-save"), verb: t.Get("calendar-save")}
	do := func(calendarapi.Scope, calendarapi.Tell) { c.move(d.was.Key, d.calendar) }
	changes := !reflect.DeepEqual(d.was.Event, d.event)
	if changes {
		do = func(scope calendarapi.Scope, tell calendarapi.Tell) { c.apply(d, scope, tell) }
		if d.was.Repeats {
			q = q.ofWhich(t.Get("calendar-ask-change"), d.was.Event.Rule, d.event.Rule)
		}
	}
	if d.calendar != d.was.Calendar {
		q = q.away(d.was)
	}
	if changes || d.was.Told {
		q = q.toGuests(d.was, d.event.Guests)
	}
	c.settle(q, c.anchor(i.event.ID), do, func() {
		c.reread()
		abandoned()
	})
}

func (c *Client) apply(d draft, scope calendarapi.Scope, tell calendarapi.Tell) {
	write(c, func(ctx context.Context) (calendarapi.Changed, error) {
		return c.cfg.Service.ChangeEvent(ctx, d.was.Key, scope, d.was.Event, d.event, tell)
	}, func(done calendarapi.Changed, err error) {
		c.settled("calendar-event-changed", done.Undo, err, func() { c.apply(d, scope, tell) })
		if err == nil && d.calendar != d.was.Calendar {
			c.move(done.Key, d.calendar)
		}
	})
}

// move moves an entry to another calendar.
func (c *Client) move(k calendarapi.Key, to calendarapi.CalendarID) {
	write(c, func(ctx context.Context) (calendarapi.Changed, error) { return c.cfg.Service.MoveEntry(ctx, k, to) },
		func(done calendarapi.Changed, err error) {
			c.settled("calendar-event-moved", done.Undo, err, func() { c.move(k, to) })
		})
}

// remove deletes an event, after asking what has to be.
func (c *Client) remove(d calendarapi.Details) {
	t := locale.T()
	q := question{title: t.Get("calendar-ask-remove"), verb: t.Get("calendar-delete")}.toGuests(d, nil).away(d)
	if d.Repeats {
		q = q.ofWhich(t.Get("calendar-ask-delete"), d.Event.Rule, d.Event.Rule)
	}
	c.settle(q, c.anchor(occurrenceID(d.Key)), func(scope calendarapi.Scope, tell calendarapi.Tell) { c.drop(d.Key, scope, tell) }, func() {})
}

func (c *Client) drop(k calendarapi.Key, scope calendarapi.Scope, tell calendarapi.Tell) {
	c.book.hide(occurrenceID(k))
	ask(c, func(ctx context.Context) (calendarapi.Token, error) {
		return c.cfg.Service.DeleteEvent(ctx, k, scope, tell)
	},
		func(undo calendarapi.Token, err error) {
			c.settled("calendar-event-deleted", undo, err, func() { c.drop(k, scope, tell) })
		})
}

// removeByID deletes what id names.
func (c *Client) removeByID(id widget.EventID) {
	i, ok := c.book.find(id)
	if !ok || i.event.Fixed {
		return
	}
	switch e := i.entry.(type) {
	case occurrence:
		c.details(e.Key, "calendar-change-failed", c.remove)
	case task:
		c.removeTodo(e.Task)
	}
}

// reschedule has the event id be at when, on show at once.
func (c *Client) reschedule(id widget.EventID, when widget.EventWhen) {
	i, ok := c.book.find(id)
	if !ok {
		return
	}
	if t, ok := i.entry.(task); ok {
		c.rescheduleTodo(t.Task, when)
		return
	}
	shown := *i
	shown.event.When = when
	shown.first, shown.last = wording.DaysOf(when)
	c.book.replace(&shown)
	c.details(i.key(), "calendar-change-failed", func(d calendarapi.Details) {
		to := newDraft(d)
		to.event.Start, to.event.End = moments(when, d.Event.Start, d.Event.End)
		c.change(to, func() {})
	})
}

// copyTo adds a copy of the event id at when, which does not repeat.
func (c *Client) copyTo(id widget.EventID, when widget.EventWhen) {
	i, ok := c.book.find(id)
	if !ok {
		return
	}
	if o, ok := i.entry.(occurrence); ok {
		c.details(o.Key, "calendar-change-failed", func(d calendarapi.Details) {
			to := newDraft(d)
			to.was = calendarapi.Details{}
			to.event.Rule, to.event.Guests = "", nil
			to.event.Start, to.event.End = moments(when, d.Event.Start, d.Event.End)
			if k, ok := c.calendar(d.Calendar); !ok || k.ReadOnly {
				to.calendar, _ = c.usualCalendar()
			}
			c.add(to)
		})
	}
}
