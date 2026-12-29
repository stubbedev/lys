package client

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// monthsAtOnce is how many months are asked for in one call, which
	// calendarapi.MaxRange holds.
	monthsAtOnce = 12
	// around is how many days next to those shown are read with them, so
	// that turning a page waits for nothing.
	around = 7
	// todoLasts is the time a todo takes of a day where it has one.
	todoLasts = 30 * time.Minute
)

// entry is what an item on show is of: an occurrence or a task.
type entry interface {
	key() calendarapi.Key
	calendar() calendarapi.CalendarID
}

type occurrence struct{ calendarapi.Occurrence }

type task struct{ calendarapi.Task }

func (o occurrence) key() calendarapi.Key { return o.Key }

func (o occurrence) calendar() calendarapi.CalendarID { return o.Calendar }

func (t task) key() calendarapi.Key { return t.Key }

func (t task) calendar() calendarapi.CalendarID { return t.List }

func eventID(kind string, k calendarapi.Key) widget.EventID {
	return widget.EventID(fmt.Sprintf("%s:%d:%s:%d:%s", kind, k.Entry, k.Time.Kind, k.Time.Seconds, k.Time.Zone))
}

func occurrenceID(k calendarapi.Key) widget.EventID { return eventID("event", k) }

func taskID(k calendarapi.Key) widget.EventID { return eventID("todo", k) }

// item is an entry as the views show it, on the days first to last.
type item struct {
	entry
	event       widget.Event
	first, last widget.Date
}

func (i *item) on(first, last widget.Date) bool {
	return !last.Before(i.first) && !i.last.Before(first)
}

// monthPage is what a month has, read in the epoch.
type monthPage struct {
	items []*item
	// asked is the epoch it was last asked for in.
	asked int
}

// book is what of the calendars was read, by month: the views' model. What
// changed is read again once a view asks, what is on show staying meanwhile.
type book struct {
	c     *Client
	pages map[widget.Date]*monthPage
	epoch int
	// first and last are the days asked for last.
	first, last widget.Date
	failed      error
	// others are when the guests of the event being written are busy.
	others []widget.Event
	colors map[string]render.Color
}

func newBook(c *Client) *book {
	return &book{c: c, epoch: 1, pages: map[widget.Date]*monthPage{}, colors: map[string]render.Color{}}
}

// Events implements widget.EventModel.
func (b *book) Events(first, last widget.Date) []widget.Event {
	b.first, b.last = first, last
	b.ask(first.AddDays(-around), last.AddDays(around))
	var out []widget.Event
	b.each(first, last, func(i *item) { out = append(out, i.event) })
	if b.c.views.kind != dayView {
		return out
	}
	for _, e := range b.others {
		if from, to := daysOf(e.When); !last.Before(from) && !to.Before(first) {
			out = append(out, e)
		}
	}
	return out
}

// beside has the view of a day show others beside the events, or none again.
func (b *book) beside(others []widget.Event) {
	if len(others)+len(b.others) == 0 {
		return
	}
	b.others = others
	b.c.views.refresh()
}

func (b *book) each(first, last widget.Date, visit func(*item)) {
	from := first.FirstOfMonth()
	for month := from; !last.Before(month); month = month.AddMonths(1) {
		p, ok := b.pages[month]
		if !ok {
			continue
		}
		for _, i := range p.items {
			if month != from && i.first.Before(month) || !i.on(first, last) || !b.c.shows(i) {
				continue
			}
			visit(i)
		}
	}
}

func (b *book) find(id widget.EventID) (*item, bool) {
	for _, p := range b.pages {
		if at := slices.IndexFunc(p.items, func(i *item) bool { return i.event.ID == id }); at >= 0 {
			return p.items[at], true
		}
	}
	return nil, false
}

// ask reads the months of the days that were not read since they changed.
func (b *book) ask(first, last widget.Date) {
	if !b.c.opened {
		return
	}
	var from widget.Date
	count := 0
	flush := func() {
		if count > 0 {
			b.read(from, count)
		}
		count = 0
	}
	for month := first.FirstOfMonth(); !last.Before(month); month = month.AddMonths(1) {
		p, ok := b.pages[month]
		if !ok {
			p = &monthPage{}
			b.pages[month] = p
		}
		if p.asked == b.epoch || count == monthsAtOnce {
			flush()
		}
		if p.asked == b.epoch {
			continue
		}
		if count == 0 {
			from = month
		}
		p.asked = b.epoch
		count++
	}
	flush()
}

type pages struct {
	events []calendarapi.Occurrence
	todos  []calendarapi.Task
}

func midnight(d widget.Date, zone *time.Location) time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, zone)
}

func (b *book) read(from widget.Date, months int) {
	epoch, to := b.epoch, from.AddMonths(months)
	zone, service := b.c.cfg.Zone, b.c.cfg.Service
	start, end := midnight(from, zone), midnight(to, zone)
	ask(b.c, func(ctx context.Context) (pages, error) {
		events, err := service.Occurrences(ctx, start, end)
		if err != nil {
			return pages{}, err
		}
		todos, err := service.TodosWithin(ctx, start, end)
		return pages{events: events, todos: todos}, err
	}, func(read pages, err error) {
		b.readOr(err)
		if err == nil && epoch == b.epoch {
			b.fill(from, months, read)
			b.c.views.refresh()
		}
	})
}

// readOr takes note of how a read went, for the status to say.
func (b *book) readOr(err error) {
	if err != nil {
		b.c.cfg.Log.Printf("calendar: %v", err)
	}
	if err != nil || b.failed != nil {
		b.failed = err
		b.c.status.refresh()
	}
}

func (b *book) fill(from widget.Date, months int, read pages) {
	items := make([]*item, 0, len(read.events)+len(read.todos))
	for _, o := range read.events {
		items = append(items, b.occurrence(o))
	}
	for _, t := range read.todos {
		if i, ok := b.task(t); ok {
			items = append(items, i)
		}
	}
	slices.SortStableFunc(items, func(a, z *item) int { return a.first.Compare(z.first) })
	for n := range months {
		month := from.AddMonths(n)
		p := b.pages[month]
		last := month.AddMonths(1).AddDays(-1)
		p.items = nil
		for _, i := range items {
			if i.on(month, last) {
				p.items = append(p.items, i)
			}
		}
	}
}

// changed has everything read again once it shows; what was read of days far
// from those on show is let go.
func (b *book) changed() {
	b.epoch++
	for month := range b.pages {
		if month.AddMonths(1).Before(b.first) || b.last.Before(month.AddMonths(-1)) {
			delete(b.pages, month)
		}
	}
	b.c.views.refresh()
}

// replace shows i in place of what has its ID, until the service says.
func (b *book) replace(i *item) {
	for month, p := range b.pages {
		p.items = slices.DeleteFunc(slices.Clone(p.items), func(o *item) bool { return o.event.ID == i.event.ID })
		if i.on(month, month.AddMonths(1).AddDays(-1)) {
			p.items = append(p.items, i)
		}
	}
	b.c.views.refresh()
}

// hide takes what has the ID off show, until the service says.
func (b *book) hide(id widget.EventID) {
	for _, p := range b.pages {
		p.items = slices.DeleteFunc(p.items, func(i *item) bool { return i.event.ID == id })
	}
	b.c.views.refresh()
}

func (b *book) color(css string) render.Color {
	if css == "" {
		return 0
	}
	c, ok := b.colors[css]
	if !ok {
		parsed, err := widget.ParseColor(css)
		if err != nil {
			b.c.cfg.Log.Printf("calendar: the colour %q: %v", css, err)
		}
		c = parsed
		b.colors[css] = c
	}
	return c
}

// when is a span of moments as the views have it, the end not part of it.
func (b *book) when(start, end calendarapi.Moment) widget.EventWhen {
	zone := b.c.cfg.Zone
	from, to := start.In(zone), end.In(zone)
	if start.Kind == calendarapi.Day {
		first := widget.DateOf(from)
		last := first
		if !end.IsZero() {
			last = widget.DateOf(to).AddDays(-1)
		}
		if last.Before(first) {
			last = first
		}
		return widget.EventDays{First: first, Last: last}
	}
	if end.IsZero() || to.Before(from) {
		to = from
	}
	return widget.EventTimes{Start: from, End: to}
}

func daysOf(when widget.EventWhen) (first, last widget.Date) {
	switch w := when.(type) {
	case widget.EventDays:
		return w.First, w.Last
	case widget.EventTimes:
		first, last = widget.DateOf(w.Start), widget.DateOf(w.End)
		if first.Before(last) && midnight(last, w.End.Location()).Equal(w.End) {
			last = last.AddDays(-1)
		}
		return first, last
	default:
		panic(fmt.Sprintf("calendar: an event at a %T", when))
	}
}

func newItem(e entry, shown widget.Event) *item {
	first, last := daysOf(shown.When)
	return &item{entry: e, event: shown, first: first, last: last}
}

func eventState(o calendarapi.Occurrence) widget.EventState {
	switch {
	case o.Answer == ical.Declined, o.Status == ical.StatusCancelled:
		return widget.EventDeclined
	case o.Tentative():
		return widget.EventTentative
	case o.Private && o.Summary == "":
		return widget.EventBusy
	default:
		return widget.EventConfirmed
	}
}

func (b *book) occurrence(o calendarapi.Occurrence) *item {
	detail := o.Location
	if detail == "" {
		detail = o.Call.Service
	}
	cal, _ := b.c.calendar(o.Calendar)
	return newItem(occurrence{o}, widget.Event{
		ID: occurrenceID(o.Key), When: b.when(o.Start, o.End), Title: o.Summary, Detail: detail,
		Color: b.color(o.Color), State: eventState(o), Fixed: cal.ReadOnly, Alert: b.c.problems.saidOf(o.Key),
	})
}

// planned is when a todo is on the calendar: when it is planned, or else due.
func planned(t calendarapi.Todo) calendarapi.Moment {
	if !t.Start.IsZero() {
		return t.Start
	}
	return t.Due
}

func (b *book) task(t calendarapi.Task) (*item, bool) {
	at := planned(t.Todo)
	if at.IsZero() {
		return nil, false
	}
	var when widget.EventWhen
	if at.Kind == calendarapi.Day {
		day := widget.DateOf(at.In(b.c.cfg.Zone))
		when = widget.EventDays{First: day, Last: day}
	} else {
		start := at.In(b.c.cfg.Zone)
		when = widget.EventTimes{Start: start, End: start.Add(todoLasts)}
	}
	list, _ := b.c.calendar(t.List)
	return newItem(task{t}, widget.Event{
		ID: taskID(t.Key), When: when, Title: t.Todo.Summary, Color: b.color(list.Look.Color),
		Todo: todoState(t), Fixed: t.ReadOnly || list.ReadOnly, Alert: b.c.problems.saidOf(t.Key),
	}), true
}

func todoState(t calendarapi.Task) widget.EventTodo {
	if t.Done != 0 {
		return widget.TodoDone
	}
	return widget.TodoOpen
}

// title is what an event or a todo is called where it has no name.
func title(summary string) string {
	if summary == "" {
		return locale.T().Get("calendar-untitled")
	}
	return summary
}
