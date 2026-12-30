package reminding

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
)

func TestNewEntriesRemindAsChosen(t *testing.T) {
	noon := time.Date(2026, time.October, 21, 12, 0, 0, 0, time.UTC)
	const hour = int64(time.Hour / time.Second)
	for _, tc := range []struct {
		name  string
		is    config.CalendarReminder
		start calendarapi.Moment
		want  []calendarapi.Alarm
	}{
		{"never", config.CalendarReminderNone, calendarapi.At(noon), nil},
		{"never of a whole day", config.CalendarReminderNone, calendarapi.DayOf(noon), nil},
		{"with no time to remind of", config.CalendarReminder1Hour, calendarapi.Moment{}, nil},
		{"as it starts", config.CalendarReminderAtStart, calendarapi.At(noon), []calendarapi.Alarm{{}}},
		{"an hour before", config.CalendarReminder1Hour, calendarapi.At(noon), []calendarapi.Alarm{{Seconds: -hour}}},
		{"a week before", config.CalendarReminder1Week, calendarapi.At(noon), []calendarapi.Alarm{{Seconds: -7 * 24 * hour}}},
		{"on the morning of a whole day", config.CalendarReminder1Hour, calendarapi.DayOf(noon), []calendarapi.Alarm{{Seconds: 9 * hour}}},
		{"on the morning before a whole day", config.CalendarReminder1Day, calendarapi.DayOf(noon), []calendarapi.Alarm{{Seconds: -15 * hour}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := For(tc.is, tc.start); !slices.Equal(got, tc.want) {
				t.Errorf("reminds %+v, want %+v", got, tc.want)
			}
		})
	}
}
