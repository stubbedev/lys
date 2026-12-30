package wording

import (
	"fmt"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/ui/widget"
)

// WhenOf is when something from start to end is, seen in zone.
func WhenOf(start, end calendarapi.Moment, zone *time.Location) widget.EventWhen {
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

// DaysOf are the first and the last day of when: one that ends at midnight is
// not on the day that begins then.
func DaysOf(when widget.EventWhen) (first, last widget.Date) {
	switch w := when.(type) {
	case widget.EventDays:
		return w.First, w.Last
	case widget.EventTimes:
		first, last = widget.DateOf(w.Start), widget.DateOf(w.End)
		if begins := time.Date(last.Year, last.Month, last.Day, 0, 0, 0, 0, w.End.Location()); first.Before(last) && begins.Equal(w.End) {
			last = last.AddDays(-1)
		}
		return first, last
	default:
		panic(fmt.Sprintf("calendar: an event at a %T", when))
	}
}

// Span is when something from start to end is, in one line.
func (w Words) Span(start, end calendarapi.Moment) string { return w.When(WhenOf(start, end, w.Zone)) }

// When is when in one line.
func (w Words) When(when widget.EventWhen) string {
	first, last := DaysOf(when)
	from, to := w.Date(first), w.Date(last)
	if at, ok := when.(widget.EventTimes); ok {
		from += ", " + w.clock(at.Start)
		end := w.clock(at.End)
		if first == last {
			return from + " – " + end
		}
		return from + " – " + to + ", " + end
	}
	if first == last {
		return from
	}
	return from + " – " + to
}

func (w Words) clock(t time.Time) string {
	return widget.EventCatalog{TwelveHour: w.TwelveHour}.FormatTime(t.Hour(), t.Minute())
}
