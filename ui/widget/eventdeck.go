package widget

import (
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// eventDeck is what the event views have in common: the model, how it is
// read, the selected event, and the intents on it. A view embeds it.
type eventDeck struct {
	EventIntents
	model EventModel
	names EventNames
	zone  *time.Location
	now   func() time.Time
	text  TextFace

	// said counts the changes of how names and times are written.
	said uint64

	selected EventID
	host     deckHost

	tick anim.Timer
	// shown is the time the view shows as now.
	shown time.Time
}

// deckHost is the view a deck belongs to.
type deckHost interface {
	Widget
	anim.Owner
	// pieces are the pieces on show, in reading order.
	pieces() []*eventView
	// loaded are the events of the days on show, in reading order.
	loaded() []Event
	// revealEvent brings an event of loaded into view.
	revealEvent(e Event)
	// reload asks the model again.
	reload()
	// showNow shows the time it is now.
	showNow()
	Invalidate()
}

// EventSource is what an event view reads by: the events, the zone whose
// days and clock it shows, and the clock that says what time it is.
type EventSource struct {
	Model EventModel
	Zone  *time.Location
	Now   func() time.Time
}

// ground is what the view's events lie on: its own background, or else the
// window's.
func (d *eventDeck) ground() render.Color {
	th := Current()
	return flattened(pickc(0, styleOf(d.host), style.PropBackgroundColor, th.Bg), th.Bg)
}

func (d *eventDeck) init(caller string, tf TextFace, src EventSource, host deckHost) {
	switch {
	case src.Model == nil:
		panic(caller + ": no event model")
	case src.Zone == nil:
		panic(caller + ": no time zone")
	case src.Now == nil:
		panic(caller + ": no clock")
	}
	tf.Font = requireFace(caller, tf.Font)
	d.model, d.zone, d.now, d.text, d.names, d.host = src.Model, src.Zone, src.Now, tf, EventCatalog{}, host
	d.shown = d.now()
	d.tick.Bind(host, d.ticked)
}

func (d *eventDeck) detailText() TextFace {
	return TextFace{Font: d.text.Font, Px: d.text.Px * eventSmall}
}

// SetNames swaps how weekdays, dates and times are written; nil restores
// EventCatalog.
func (d *eventDeck) SetNames(names EventNames) {
	if names == nil {
		names = EventCatalog{}
	}
	if same(names, d.names) {
		return
	}
	d.names = names
	d.said++
	d.host.reload()
}

// SetZone shows the days and the clock of zone.
func (d *eventDeck) SetZone(zone *time.Location) {
	if zone == nil {
		panic("widget: an event view without a time zone")
	}
	if zone == d.zone {
		return
	}
	d.zone = zone
	d.said++
	d.host.reload()
}

// Refresh asks the model for its events again: some were added, removed
// or changed. The selection stays with an event still there.
func (d *eventDeck) Refresh() { d.host.reload() }

// Selected is the selected event, empty for none.
func (d *eventDeck) Selected() EventID { return d.selected }

// Select selects an event, none for an empty id, bringing it into view.
func (d *eventDeck) Select(id EventID) {
	if id == d.selected {
		return
	}
	d.selected = id
	for _, v := range d.host.pieces() {
		v.SetState(StateSelected, d.isSelected(v.event.ID))
	}
	MarkA11yChanged()
	if e, ok := d.find(id); ok {
		d.host.revealEvent(e)
	}
	if d.OnSelect != nil {
		d.OnSelect(id)
	}
}

// EventBounds is where the event's first piece on show is, in the tree's
// coordinates: what a popover about it points at.
func (d *eventDeck) EventBounds(id EventID) (render.Rect, bool) {
	for _, v := range d.host.pieces() {
		if v.event.ID == id {
			return v.Bounds(), true
		}
	}
	return render.Rect{}, false
}

// keepSelected drops a selection the events loaded no longer have.
func (d *eventDeck) keepSelected() {
	if _, ok := d.find(d.selected); !ok {
		d.selected = ""
	}
}

func (d *eventDeck) isSelected(id EventID) bool { return id != "" && id == d.selected }

// syncTick keeps the time that is now on show while the view is.
func (d *eventDeck) syncTick() {
	if !d.tick.Pending() {
		d.tick.Restart(untilNextMinute(d.now()))
	}
}

func untilNextMinute(t time.Time) time.Duration {
	return t.Truncate(time.Minute).Add(time.Minute).Sub(t)
}

func (d *eventDeck) ticked() {
	if !onScreen(d.host) {
		nodeOf(d.host).parkUnseen()
		return
	}
	d.resumeSeen()
}

func (d *eventDeck) resumeSeen() {
	d.host.showNow()
	d.syncTick()
}

// passNow takes the time it is for now, and the events over by then for
// past, and reports whether another day began.
func (d *eventDeck) passNow() bool {
	was := d.shownDay()
	d.shown = d.now()
	for _, v := range d.host.pieces() {
		v.agePast()
	}
	return d.shownDay() != was
}

// shownDay is the day shown as today.
func (d *eventDeck) shownDay() Date { return DateOf(d.shown.In(d.zone)) }

func (d *eventDeck) isPast(e Event) bool {
	if e.Todo == TodoOpen {
		return false
	}
	switch w := e.When.(type) {
	case EventTimes:
		return !maxTime(w.Start, w.End).After(d.shown)
	case EventDays:
		return w.Last.Before(d.shownDay())
	}
	return false
}

func (d *eventDeck) find(id EventID) (Event, bool) {
	events := d.host.loaded()
	i := slices.IndexFunc(events, func(e Event) bool { return e.ID == id })
	if id == "" || i < 0 {
		return Event{}, false
	}
	return events[i], true
}

// load is the model's events of the days first to last, in reading order.
func (d *eventDeck) load(first, last Date) []Event {
	events := d.model.Events(first, last)
	within := dateSpan{first, last}
	events = slices.DeleteFunc(slices.Clone(events), func(e Event) bool { return !eventDays(e.When, d.zone).meets(within) })
	slices.SortFunc(events, func(a, b Event) int { return compareEvents(a, b, d.zone) })
	return events
}

// keyed reports whether the keyboard acts on the view and its focus
// shows.
func (d *eventDeck) keyed() bool {
	n := nodeOf(d.host)
	return n != nil && n.focused && n.focusVisible
}

func (d *eventDeck) clockText(t time.Time) string {
	t = t.In(d.zone)
	return d.names.FormatTime(t.Hour(), t.Minute())
}

// timeText writes when an event is, as short as it can be: its start and
// end, the days it takes, or that it takes the day.
func (d *eventDeck) timeText(when EventWhen) string {
	w, timed := when.(EventTimes)
	if !timed {
		return Tr("All day")
	}
	if !w.End.After(w.Start) {
		return d.clockText(w.Start)
	}
	return d.clockText(w.Start) + " – " + d.clockText(w.End)
}

// spokenTime writes when an event is in full, for assistive technology.
func (d *eventDeck) spokenTime(when EventWhen) string {
	days := eventDays(when, d.zone)
	out := d.longDate(days.first)
	if days.last != days.first {
		out += " – " + d.longDate(days.last)
	}
	return out + ", " + d.timeText(when)
}

func (d *eventDeck) longDate(day Date) string {
	return d.names.LongWeekdayName(day.Weekday()) + ", " + d.names.FormatDate(day)
}

// spokenDays writes the days of span in full.
func (d *eventDeck) spokenDays(span dateSpan) string {
	if span.first == span.last {
		return d.longDate(span.first)
	}
	return d.names.FormatDate(span.first) + " – " + d.names.FormatDate(span.last)
}

func (d *eventDeck) monthTitle(day Date) string {
	return d.names.MonthName(day.Month) + " " + strconv.Itoa(day.Year)
}

func (d *eventDeck) open(id EventID) {
	if d.OnOpen != nil {
		d.OnOpen(id)
	}
}

func (d *eventDeck) openDay(day Date) {
	if d.OnOpenDay != nil {
		d.OnOpenDay(day)
	}
}

func (d *eventDeck) toggle(e Event) {
	if e.Todo != TodoNone && d.OnToggle != nil {
		d.OnToggle(e.ID)
	}
}

// selectedKey acts on the selected event for a key every event view has
// alike, reporting whether it took it.
func (d *eventDeck) selectedKey(a KeyAction) bool {
	e, ok := d.find(d.selected)
	if !ok {
		return false
	}
	switch {
	case a == KeyEnter:
		d.open(e.ID)
	case a == KeySpace && e.Todo != TodoNone:
		d.toggle(e)
	case a == KeySpace:
		d.open(e.ID)
	case a == KeyDelete || a == KeyBackspace:
		if !e.Fixed && d.OnDelete != nil {
			d.OnDelete(e.ID)
		}
	default:
		return false
	}
	return true
}

// walkEvent selects the event step after the selected one in reading
// order, or from none the nearest to at; at the last it stays.
func (d *eventDeck) walkEvent(step int, at EventWhen) {
	events := d.host.loaded()
	i := slices.IndexFunc(events, func(e Event) bool { return d.isSelected(e.ID) })
	if i >= 0 {
		i += step
	} else {
		from := Event{When: at}
		i = slices.IndexFunc(events, func(e Event) bool { return compareEvents(from, e, d.zone) <= 0 })
		if i < 0 {
			i = len(events)
		}
		if step < 0 {
			i--
		}
	}
	if i >= 0 && i < len(events) {
		d.Select(events[i].ID)
	}
}

// accessibleFocus is the selected event's piece, else the view.
func (d *eventDeck) accessibleFocus() Widget {
	for _, v := range d.host.pieces() {
		if d.isSelected(v.event.ID) {
			return v
		}
	}
	return d.host
}
