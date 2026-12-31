package widget

import (
	"strconv"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// EventID names one event of an EventModel, as its owner knows it: an
// occurrence of a repeating event has an ID of its own.
type EventID string

// EventWhen is when an event is: EventTimes or EventDays.
type EventWhen interface{ eventWhen() }

// EventTimes is a span between two instants, End not part of it.
type EventTimes struct{ Start, End time.Time }

// EventDays is a span of whole days, Last part of it, the same days in
// every zone.
type EventDays struct{ First, Last Date }

func (EventTimes) eventWhen() {}
func (EventDays) eventWhen()  {}

// EventState is how firmly an event stands in the calendar.
type EventState uint8

// The event states.
const (
	// EventConfirmed takes place.
	EventConfirmed EventState = iota
	// EventTentative may take place; it paints hatched.
	EventTentative
	// EventDeclined is one the owner of the calendar stays away from; it
	// paints struck out.
	EventDeclined
	// EventBusy is time taken by an event whose content stays private.
	EventBusy
)

// EventTodo is whether an event is a task to check off.
type EventTodo uint8

// The todo states.
const (
	// TodoNone is an event that is no task.
	TodoNone EventTodo = iota
	// TodoOpen is a task still to do.
	TodoOpen
	// TodoDone is a task checked off.
	TodoDone
)

// Event is one item of a TimeGrid, a MonthGrid or an AgendaList.
type Event struct {
	ID    EventID
	When  EventWhen
	Title string
	// Detail is a second line where there is room: a place, a calendar.
	Detail string
	// Color is the event's calendar's colour, any at all: the views keep
	// the text over it readable.
	Color render.Color
	State EventState
	Todo  EventTodo
	// Alert says what is wrong with the event, empty for nothing: it has a
	// mark, which says it under the pointer and to a screen reader.
	Alert string
	// Fixed keeps the event where it is: no drag and no key moves,
	// resizes or deletes it.
	Fixed bool
}

// same reports that e and o are one event as it is.
func (e Event) same(o Event) bool {
	if !sameTime(e.When, o.When) {
		return false
	}
	e.When, o.When = nil, nil
	return e == o
}

// EventModel supplies the events of the days first to last, both part of
// them, in any order; one that reaches out of the days is among them.
// The views ask once for the days they show and again on Refresh.
type EventModel interface {
	Events(first, last Date) []Event
}

// EventIntents are what the user asks of a view's events. The views
// change nothing themselves: the owner applies an intent to its model and
// calls Refresh. A nil callback leaves that intent out.
type EventIntents struct {
	// OnSelect hears the event selected, empty for none.
	OnSelect func(id EventID)
	OnOpen   func(id EventID)
	OnDelete func(id EventID)
	// OnToggle asks for a task to be checked off, or back on.
	OnToggle func(id EventID)
	// OnOpenDay asks for the day whose events do not all fit.
	OnOpenDay func(day Date)
}

// EventEdits are what the user asks of when a view's events are, applied
// as EventIntents are.
type EventEdits struct {
	// OnCreate asks for a new event over the range drawn.
	OnCreate func(when EventWhen)
	// OnMove asks for the event to be at when, OnResize for it to span
	// when and OnCopy for a copy of it there.
	OnMove   func(id EventID, when EventWhen)
	OnResize func(id EventID, when EventWhen)
	OnCopy   func(id EventID, when EventWhen)
}

// EventNames supplies the localized pieces of the event views: a
// calendar's, and the weekdays and times of day they write out.
type EventNames interface {
	CalendarNames
	// LongWeekdayName is the full weekday: "Monday".
	LongWeekdayName(time.Weekday) string
	// ShortMonthName is the month shortened, beside a day's number:
	// "Nov".
	ShortMonthName(time.Month) string
	// FormatTime writes a time of day.
	FormatTime(hour, minute int) string
}

// EventCatalog is the default EventNames, read through the message
// catalog as CalendarCatalog is.
type EventCatalog struct {
	CalendarCatalog
	// TwelveHour writes "9 AM" and "9:30 AM" rather than "09:00".
	TwelveHour bool
}

// LongWeekdayName implements EventNames.
func (EventCatalog) LongWeekdayName(w time.Weekday) string { return TrCtx("weekday", w.String()) }

// ShortMonthName implements EventNames.
func (EventCatalog) ShortMonthName(m time.Month) string { return TrCtx("short month", m.String()[:3]) }

// FormatTime implements EventNames.
func (n EventCatalog) FormatTime(hour, minute int) string {
	if !n.TwelveHour {
		return string(appendTwo(append(appendTwo(nil, hour, true), ':'), minute, true))
	}
	b := strconv.AppendInt(nil, int64((hour+11)%12+1), 10)
	if minute != 0 {
		b = appendTwo(append(b, ':'), minute, true)
	}
	half := TrCtx("time", "AM")
	if hour >= 12 {
		half = TrCtx("time", "PM")
	}
	return string(b) + " " + half
}

// sameTime reports a and b the same instants or days, by whatever zone.
func sameTime(a, b EventWhen) bool {
	ta, aTimed := a.(EventTimes)
	tb, bTimed := b.(EventTimes)
	if aTimed && bTimed {
		return ta.Start.Equal(tb.Start) && ta.End.Equal(tb.End)
	}
	return a == b
}
