// Package reminding is when events and todos remind that nobody said a time
// for.
package reminding

import (
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
)

const (
	day = 24 * time.Hour
	// morning is when a whole day reminds, from its beginning.
	morning = 9 * time.Hour
)

// Before is the reminder lead before something starts.
func Before(lead time.Duration) calendarapi.Alarm {
	return calendarapi.Alarm{Seconds: -int64(lead / time.Second)}
}

// Morning is the reminder of a whole day in the morning so many days before
// it, of itself for 0.
func Morning(days int) calendarapi.Alarm { return Before(time.Duration(days)*day - morning) }

// For are the reminders r gives to something new that starts at start, none
// where that is no time.
func For(r config.CalendarReminder, start calendarapi.Moment) []calendarapi.Alarm {
	lead, ok := r.Lead()
	switch {
	case !ok || start.IsZero():
		return nil
	case start.Kind == calendarapi.Day:
		return []calendarapi.Alarm{Morning(int(lead / day))}
	default:
		return []calendarapi.Alarm{Before(lead)}
	}
}
