package calendar

import (
	"strconv"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
)

// Moment is a time as a person writes it: a day, by its date or as seen
// from today, or a minute.
type Moment struct {
	at time.Time
	// day says that it is the whole day from at, or from days after today
	// when at is zero.
	day  bool
	days int
}

func relativeDay(name string) (days int, ok bool) {
	switch name {
	case "yesterday":
		return -1, true
	case "today":
		return 0, true
	case "tomorrow":
		return 1, true
	}
	return 0, false
}

// UnmarshalText reads a Moment, in the local time zone unless it has its
// own.
func (m *Moment) UnmarshalText(text []byte) error {
	written := string(text)
	if days, ok := relativeDay(written); ok {
		*m = Moment{day: true, days: days}
		return nil
	}
	if day, err := time.ParseInLocation(time.DateOnly, written, time.Local); err == nil {
		*m = Moment{at: day, day: true}
		return nil
	}
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02 15:04", time.RFC3339} {
		if at, err := time.ParseInLocation(layout, written, time.Local); err == nil {
			*m = Moment{at: at}
			return nil
		}
	}
	return locale.Fail("calendar-error-not-time", locale.Str("value", strconv.Quote(written)))
}

func (m Moment) start(now time.Time) time.Time {
	if !m.at.IsZero() {
		return m.at
	}
	year, month, day := now.Date()
	return time.Date(year, month, day+m.days, 0, 0, 0, 0, now.Location())
}

// end is the end of the day, or the moment itself.
func (m Moment) end(now time.Time) time.Time {
	if m.day {
		return m.start(now).AddDate(0, 0, 1)
	}
	return m.start(now)
}
