package wording

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

func TestASpanSaysItsDaysAndTimes(t *testing.T) {
	now := time.Date(2027, 3, 11, 10, 0, 0, 0, time.UTC)
	w := Words{Names: shelllocale.ClockNames(), Zone: time.UTC, Now: func() time.Time { return now }}
	at := func(day, hour int) calendarapi.Moment {
		return calendarapi.At(time.Date(2027, 3, day, hour, 30, 0, 0, time.UTC))
	}
	day := func(d int) calendarapi.Moment { return calendarapi.DayOf(time.Date(2027, 3, d, 0, 0, 0, 0, time.UTC)) }
	midnight := calendarapi.At(time.Date(2027, 3, 13, 0, 0, 0, 0, time.UTC))
	for name, c := range map[string]struct {
		start, end calendarapi.Moment
		want       string
	}{
		"an hour":             {at(12, 12), at(12, 13), "Fri, Mar 12, 12:30 – 13:30"},
		"until midnight":      {at(12, 12), midnight, "Fri, Mar 12, 12:30 – 00:00"},
		"over night":          {at(12, 22), at(13, 1), "Fri, Mar 12, 22:30 – Sat, Mar 13, 01:30"},
		"a day":               {day(12), day(13), "Fri, Mar 12"},
		"days":                {day(12), day(15), "Fri, Mar 12 – Sun, Mar 14"},
		"that ends before it": {at(12, 12), at(12, 11), "Fri, Mar 12, 12:30 – 12:30"},
	} {
		if got := w.Span(c.start, c.end); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
