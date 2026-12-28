package ical

import "time"

// Dates say days and moments in their reader's language.
type Dates interface {
	// DateTime is a moment, in the zone it is in, with its weekday.
	DateTime(t time.Time) string
	// Date is a day, with its weekday.
	Date(t time.Time) string
	// Time is a moment's hour and minute, in the zone it is in.
	Time(t time.Time) string
}

// When says when the entry is in zone, "" for one that does not tell: a day, or
// the days from its first to its last; a moment, to the time it ends that day,
// or to the moment it ends another.
func (e Entry) When(say Dates, zone *time.Location) string {
	if e.Start.IsZero() {
		return ""
	}
	ends := !e.End.IsZero()
	if e.Start.Kind == Day {
		last := e.End.Time.AddDate(0, 0, -1)
		if !ends || e.End.Kind != Day || !last.After(e.Start.Time) {
			return say.Date(e.Start.Time)
		}
		return say.Date(e.Start.Time) + " – " + say.Date(last)
	}
	start := e.Start.In(zone)
	if !ends || e.End.Kind == Day || !e.End.Time.After(e.Start.Time) {
		return say.DateTime(start)
	}
	end := e.End.In(zone)
	if y, m, d := end.Date(); y == start.Year() && m == start.Month() && d == start.Day() {
		return say.DateTime(start) + " – " + say.Time(end)
	}
	return say.DateTime(start) + " – " + say.DateTime(end)
}
