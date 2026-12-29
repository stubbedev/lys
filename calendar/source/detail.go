package source

import (
	"github.com/stubbedev/lys/lib/ical"
)

// Detail is a thing that a todo says and that not every server has a place
// for.
type Detail string

// The details.
const (
	TimeOfDay  Detail = "detail-time"
	Reminders  Detail = "detail-reminders"
	Priority   Detail = "detail-priority"
	Repeating  Detail = "detail-repeating"
	Planned    Detail = "detail-planned"
	Categories Detail = "detail-categories"
	Location   Detail = "detail-location"
	Link       Detail = "detail-link"
	Parts      Detail = "detail-parts"
)

// Says reports a todo that says any of details.
func Says(e ical.Entry, details []Detail) bool {
	for _, d := range details {
		if says(e, d) {
			return true
		}
	}
	return false
}

func says(e ical.Entry, d Detail) bool {
	switch d {
	case TimeOfDay:
		return !e.End.IsZero() && e.End.Kind != ical.Day
	case Reminders:
		return len(e.Alarms) > 0
	case Priority:
		return e.Priority > 0
	case Repeating:
		return e.Repeats()
	case Planned:
		return !e.Start.IsZero()
	case Categories:
		return len(e.Categories) > 0
	case Location:
		return e.Location != ""
	case Link:
		return e.URL != ""
	case Parts:
		return e.Parent != ""
	}
	return false
}
