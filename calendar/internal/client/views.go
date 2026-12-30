package client

import (
	"time"

	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// viewKind is a way to look at the days.
type viewKind uint8

const (
	weekView viewKind = iota
	dayView
	workWeekView
	monthView
	yearView
	agendaView
	todosView
)

type viewChoice struct {
	kind viewKind
	key  xkb.Keysym
}

// viewOrder are the views as the toolbar has them, each with its key.
var viewOrder = [...]viewChoice{{dayView, '1'}, {workWeekView, '2'}, {weekView, '3'}, {monthView, '4'}, {yearView, '5'}, {agendaView, '6'}, {todosView, '7'}}

// viewNames are what a view is remembered by and, after calendar-view-, named
// by.
var viewNames = []string{
	weekView: "week", dayView: "day", workWeekView: "work-week", monthView: "month", yearView: "year", agendaView: "agenda", todosView: "todos",
}

func (v viewKind) MarshalText() ([]byte, error) { return remember.Text(v, viewNames, "the view") }

func (v *viewKind) UnmarshalText(text []byte) error {
	return remember.Parse(text, viewNames, "the view", v)
}

func (v viewKind) message() string { return "calendar-view-" + viewNames[v] }

// view shows some days, or the todos.
type view interface {
	widget() widget.Widget
	// focus is what takes the keyboard.
	focus() widget.Widget
	show(day widget.Date)
	// turn is the day so many pages on.
	turn(by int) widget.Date
	title() string
	refresh()
	// bounds is where the event is on show.
	bounds(id widget.EventID) (render.Rect, bool)
	// draft shows an event that is none yet, or none for the zero value, and
	// says where.
	draft(d widget.EventDraft) (render.Rect, bool)
}

// views holds the views opened so far and shows one of them.
type views struct {
	c     *Client
	root  *widget.Box
	stack *widget.Stack
	// nothing stands in for the views while there are no calendars to show.
	nothing *widget.StatusPage
	held    map[viewKind]view
	kind    viewKind
	shown   view
	// todos is the view of them, nil until it was opened.
	todos *todos
}

func newViews(c *Client) *views {
	v := &views{c: c, held: map[viewKind]view{}, stack: widget.NewStack()}
	t := locale.T()
	v.nothing = widgets.EmptyState(c.cfg.Face(styling.Body), symbolic.CalendarClock, t.Get("calendar-unavailable"), t.Get("calendar-unavailable-why"))
	again := widgets.WordedButton(c.cfg.Face(styling.Body), symbolic.RefreshCw, t.Get("calendar-try-again"), c.readCalendars)
	again.AddClass(css.SuggestedAction)
	v.nothing.SetChild(again)
	v.nothing.SetVisible(false)
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.AddClass("calendar-views")
	v.root.Append(&viewDrop{widget.NewBox(widget.Column, 0, 0).Append(v.stack, true), c}, true)
	v.root.Append(v.nothing, true)
	return v
}

func (v *views) make(kind viewKind) view {
	switch kind {
	case dayView, workWeekView, weekView:
		return newHours(v.c, kind)
	case monthView:
		return newMonth(v.c)
	case yearView:
		return newYear(v.c)
	case agendaView:
		return newAgenda(v.c)
	case todosView:
		v.todos = newTodos(v.c)
		return v.todos
	default:
		panic("calendar: a view there is none of: " + viewNames[kind])
	}
}

// page is the one a view shows in: the hours of a day and of a week share
// theirs, and with it where they are scrolled to.
func (v *views) page(kind viewKind) viewKind {
	if kind == dayView || kind == workWeekView {
		return weekView
	}
	return kind
}

// open shows the view kind at the day the window is at.
func (v *views) open(kind viewKind) {
	page := v.page(kind)
	w, ok := v.held[page]
	if !ok {
		w = v.make(kind)
		v.held[page] = w
		v.stack.Add(viewNames[page], w.widget())
	}
	if h, ok := w.(*hours); ok {
		h.kind = kind
	}
	v.kind, v.shown = kind, w
	w.show(v.c.day)
	v.stack.Show(viewNames[page])
	v.c.remembered.Change(func(r *Remembered) { r.View = kind })
	v.c.bar.pick(kind)
	v.c.bar.retitle()
	v.c.side.mark()
}

// whenAt is the time of an event that is dropped at p, nil where the view has
// none there.
func (v *views) whenAt(p widget.Point) widget.EventWhen {
	if at, ok := v.shown.focus().(interface {
		WhenAt(p widget.Point) widget.EventWhen
	}); ok {
		return at.WhenAt(p)
	}
	return nil
}

func (v *views) refresh() {
	missing := v.c.unavailable != nil && !v.c.opened
	v.nothing.SetVisible(missing)
	v.stack.SetVisible(!missing)
	if v.shown != nil {
		v.shown.refresh()
	}
}

// hours are a day, a work week and a week by the clock.
type hours struct {
	c    *Client
	root *widget.Adaptive
	grid *widget.TimeGrid
	kind viewKind
	// few is whether a week has no room for its days, and shows some of them.
	few bool
}

const (
	weekLong     = 7
	workWeekLong = 5
	fewDays      = 3
)

func (c *Client) intents() widget.EventIntents {
	return widget.EventIntents{OnOpen: c.open, OnDelete: c.removeByID, OnToggle: c.toggle, OnOpenDay: c.openDay}
}

func (c *Client) edits() widget.EventEdits {
	return widget.EventEdits{OnCreate: c.compose, OnMove: c.reschedule, OnResize: c.reschedule, OnCopy: c.copyTo}
}

// drawing is a view that a time is drawn in.
type drawing interface {
	SetDraft(d widget.EventDraft)
	DraftBounds() (render.Rect, bool)
}

func drawn(w drawing, d widget.EventDraft) (render.Rect, bool) {
	w.SetDraft(d)
	return w.DraftBounds()
}

func newHours(c *Client, kind viewKind) *hours {
	h := &hours{c: c, kind: kind}
	first, days, stride := h.span(c.day)
	h.grid = widget.NewTimeGrid(c.cfg.Face(styling.Body), c.source(), first, days)
	h.grid.SetStride(stride)
	h.grid.SetNames(c.names)
	h.grid.EventIntents, h.grid.EventEdits = c.intents(), c.edits()
	if hour := c.remembered.Value().Hour; hour > 0 {
		h.grid.SetHourHeight(hour)
	}
	h.heed(c.cfg.Options)
	h.grid.OnZoom = func(hour float64) { c.remembered.Change(func(r *Remembered) { r.Hour = hour }) }
	h.grid.OnDays = func(first widget.Date) { c.arrive(h.within(first)) }
	h.root = widget.NewAdaptive(func(_, width int) int {
		h.fit(width)
		return 0
	}, []widget.Widget{h.grid})
	return h
}

// fit shows as many days of a week as width has room for.
func (h *hours) fit(width int) {
	zones := 1
	if h.c.cfg.Options.SecondTimeZone.Location() != nil {
		zones++
	}
	few := width < h.c.cfg.Px(zones*hoursW+weekLong*leastDayW)
	if few == h.few {
		return
	}
	h.few = few
	if h.kind == weekView {
		h.show(h.c.day)
		h.c.bar.retitle()
	}
}

// heed shows the hours as o has it.
func (h *hours) heed(o config.CalendarConfig) {
	from, to := 0, dayHours*hourMinutes
	if o.ShowWorkHours {
		from, to = o.WorkHours.From().Minutes(), o.WorkHours.To().Minutes()
	}
	h.grid.SetWorkHours(from, to)
	h.grid.SetSecondZone(o.SecondTimeZone.Location())
}

// partly reports whether some days of a week are shown.
func (h *hours) partly() bool { return h.few && h.kind == weekView }

// span is the days shown around day, and how far the next page is.
func (h *hours) span(day widget.Date) (first widget.Date, days, stride int) {
	if h.partly() {
		return day, fewDays, fewDays
	}
	return h.whole(day)
}

// whole is span with room for every day.
func (h *hours) whole(day widget.Date) (first widget.Date, days, stride int) {
	switch h.kind {
	case dayView:
		return day, 1, 1
	case workWeekView:
		return day.WeekStart(time.Monday), workWeekLong, weekLong
	default:
		return day.WeekStart(h.c.names.FirstWeekday()), weekLong, weekLong
	}
}

// within is the day of the page from first on that is the weekday the window
// is at.
func (h *hours) within(first widget.Date) widget.Date {
	was, days, stride := h.span(h.c.day)
	off := int(h.c.day.Time().Sub(was.Time()) / (24 * time.Hour))
	if stride == 1 {
		off = 0
	}
	return first.AddDays(min(off, days-1))
}

func (h *hours) widget() widget.Widget { return h.root }

func (h *hours) focus() widget.Widget { return h.grid }

func (h *hours) show(day widget.Date) {
	first, days, stride := h.span(day)
	h.grid.SetStride(stride)
	h.grid.SetDays(first, days)
}

func (h *hours) turn(by int) widget.Date {
	_, _, stride := h.span(h.c.day)
	return h.c.day.AddDays(by * stride)
}

func (h *hours) title() string {
	first, days, _ := h.span(h.c.day)
	if days == 1 {
		return h.c.names.FormatDate(first)
	}
	return h.c.names.span(first, first.AddDays(days-1))
}

// week is the number of the week on show, or that the day on show is in.
func (h *hours) week() int {
	day := h.c.day.WeekStart(time.Monday)
	if h.kind == weekView {
		day, _, _ = h.whole(h.c.day)
	}
	return day.WeekNumber()
}

func (h *hours) refresh() { h.grid.Refresh() }

func (h *hours) bounds(id widget.EventID) (render.Rect, bool) { return h.grid.EventBounds(id) }

func (h *hours) draft(d widget.EventDraft) (render.Rect, bool) { return drawn(h.grid, d) }

type month struct {
	c    *Client
	grid *widget.MonthGrid
}

func newMonth(c *Client) *month {
	m := &month{c: c, grid: widget.NewMonthGrid(c.cfg.Face(styling.Body), c.source(), c.day)}
	m.grid.SetNames(c.names)
	m.grid.SetTitled(false)
	m.grid.EventIntents, m.grid.EventEdits = c.intents(), c.edits()
	m.heed(c.cfg.Options)
	m.grid.OnMonth = func(first widget.Date) {
		if c.views.shown == view(m) && first != c.day.FirstOfMonth() {
			c.arrive(first)
		}
	}
	return m
}

// heed shows the weeks as o has it.
func (m *month) heed(o config.CalendarConfig) { m.grid.SetWeekNumbers(o.WeekNumbers) }

func (m *month) widget() widget.Widget { return m.grid }

func (m *month) focus() widget.Widget { return m.grid }

func (m *month) show(day widget.Date) { m.grid.ShowDay(day) }

func (m *month) turn(by int) widget.Date { return m.c.day.AddMonths(by) }

func (m *month) title() string { return m.c.names.month(m.c.day) }

func (m *month) refresh() { m.grid.Refresh() }

func (m *month) bounds(id widget.EventID) (render.Rect, bool) { return m.grid.EventBounds(id) }

func (m *month) draft(d widget.EventDraft) (render.Rect, bool) { return drawn(m.grid, d) }

type agenda struct {
	c    *Client
	list *widget.AgendaList
}

func newAgenda(c *Client) *agenda {
	a := &agenda{c: c, list: widget.NewAgendaList(c.cfg.Face(styling.Body), c.source(), c.day)}
	a.list.SetNames(c.names)
	a.list.EventIntents = c.intents()
	return a
}

func (a *agenda) widget() widget.Widget { return a.list }

func (a *agenda) focus() widget.Widget { return a.list }

func (a *agenda) show(day widget.Date) { a.list.ShowDay(day) }

func (a *agenda) turn(by int) widget.Date { return a.c.day.AddDays(by * weekLong) }

func (a *agenda) title() string { return a.c.names.month(a.c.day) }

func (a *agenda) refresh() { a.list.Refresh() }

func (a *agenda) bounds(id widget.EventID) (render.Rect, bool) { return a.list.EventBounds(id) }

func (a *agenda) draft(widget.EventDraft) (render.Rect, bool) { return render.Rect{}, false }
