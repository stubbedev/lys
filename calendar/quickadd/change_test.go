package quickadd

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
)

// The tables are written at ten on Tuesday, June 2 2026.
func TestAnEventIsChangedByWhatIsSaidOfItAlone(t *testing.T) {
	z := zone(t)
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, z)
	at := func(day, hour int) calendarapi.Moment {
		return calendarapi.At(time.Date(2026, 6, day, hour, 0, 0, 0, z))
	}
	day := func(day int) calendarapi.Moment {
		return calendarapi.DayOf(time.Date(2026, 6, day, 0, 0, 0, 0, z))
	}
	const rest = " *DAILY @Noma"
	timed := calendarapi.Event{Summary: "lunch", Location: "Noma", Rule: "FREQ=DAILY", Start: at(4, 12), End: at(4, 14), Description: "kept"}
	whole := calendarapi.Event{Summary: "trip", Start: day(4), End: day(6)}
	early := calendarapi.Event{Summary: "early", Start: at(2, 8), End: at(2, 9)}
	for _, c := range []struct {
		was        calendarapi.Event
		text, want string
	}{
		{timed, "", "lunch 0604T1200 - 0604T1400" + rest},
		{timed, "dinner", "dinner 0604T1200 - 0604T1400" + rest},
		{timed, "friday", "lunch 0605T1200 - 0605T1400" + rest},
		{timed, "18:00", "lunch 0604T1800 - 0604T2000" + rest},
		{timed, "dinner friday 18:00 at Joe's", "dinner 0605T1800 - 0605T2000 *DAILY @Joe's"},
		{timed, "at the office", "lunch 0604T1200 - 0604T1400 *DAILY @the office"},
		{timed, "at Joe's friday", "lunch 0605T1200 - 0605T1400 *DAILY @Joe's"},
		{timed, "from 13:00 to 13:30", "lunch 0604T1300 - 0604T1330" + rest},
		{timed, "for 30 minutes", "lunch 0604T1200 - 0604T1230" + rest},
		{timed, "friday all day", "lunch 0605 - 0606" + rest},
		{timed, "all day", "lunch 0604 - 0605" + rest},
		{timed, "12-14 june", "lunch 0612 - 0615" + rest},
		{timed, "every monday", "lunch 0608T1200 - 0608T1400 *WEEKLY;BYDAY=MO @Noma"},
		{timed, "every week", "lunch 0604T1200 - 0604T1400 *WEEKLY @Noma"},
		{timed, "every thursday until june 30", "lunch 0604T1200 - 0604T1400 *WEEKLY;BYDAY=TH;UNTIL=20260630T215959Z @Noma"},
		{timed, "in 2 hours", "lunch 0602T1200 - 0602T1400" + rest},
		{whole, "monday", "trip 0608 - 0610"},
		{whole, "15:00", "trip 0604T1500 - 0604T1600"},
		{whole, "for 3 days", "trip 0604 - 0607"},
		{early, "every day", "early 0602T0800 - 0602T0900 *DAILY"},
		{early, "9:30", "early 0602T0930 - 0602T1030"},
	} {
		got, _, err := For("en").ChangeEvent(c.text, now, c.was)
		if err != nil {
			t.Errorf("%q: %v", c.text, err)
			continue
		}
		shown := written(Entry{Summary: got.Summary, Location: got.Location, Start: got.Start, End: got.End, Rule: got.Rule}, z)
		if shown != c.want || got.Description != c.was.Description {
			t.Errorf("%s %q is\n\t%s, want\n\t%s", c.was.Summary, c.text, shown, c.want)
		}
	}
	if got, _, err := For("en").ChangeEvent("for 2 hours", now, whole); !errors.Is(err, ErrNoHours) || got.End != whole.End {
		t.Errorf("hours of whole days: %+v, %v", got, err)
	}
}

func TestAMomentThatStaysKeepsItsZone(t *testing.T) {
	z := zone(t)
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, z)
	was := calendarapi.Event{
		Summary: "call",
		Start:   calendarapi.Moment{Kind: calendarapi.Instant, Seconds: time.Date(2026, 6, 4, 12, 0, 0, 0, z).Unix(), Zone: "America/New_York"},
		End:     calendarapi.Moment{Kind: calendarapi.Instant, Seconds: time.Date(2026, 6, 4, 13, 0, 0, 0, z).Unix(), Zone: "America/New_York"},
	}
	for text, moved := range map[string]bool{"every thursday": false, "12:00": false, "friday": true} {
		got, _, err := For("en").ChangeEvent(text, now, was)
		if err != nil || got.Start.Zone != was.Start.Zone || got.End.Zone != was.End.Zone || (got.Start != was.Start) != moved || (got.End != was.End) != moved {
			t.Errorf("%q: %+v, %v", text, got, err)
		}
	}
}

func TestATodoIsChangedByWhatIsSaidOfItAlone(t *testing.T) {
	z := zone(t)
	now := time.Date(2026, 6, 2, 10, 0, 0, 0, z)
	due := calendarapi.At(time.Date(2026, 6, 4, 12, 0, 0, 0, z))
	timed := calendarapi.Todo{Summary: "milk", Due: due, Start: due, Priority: 5, Rule: "FREQ=DAILY", Categories: []string{"shop"}, Description: "kept"}
	for _, c := range []struct {
		was        calendarapi.Todo
		text, want string
	}{
		{timed, "", "milk 0604T1200 *DAILY 5 shop"},
		{timed, "oat milk", "oat milk 0604T1200 *DAILY 5 shop"},
		{timed, "friday", "milk 0605T1200 *DAILY 5 shop"},
		{timed, "tomorrow", "milk 0603T1200 *DAILY 5 shop"},
		{timed, "9:00 !!! #home", "milk 0604T0900 *DAILY 1 home"},
		{timed, "every week", "milk 0604T1200 *WEEKLY 5 shop"},
		{calendarapi.Todo{Summary: "tax"}, "friday", "tax 0605 0 "},
		{calendarapi.Todo{Summary: "tax"}, "9:00", "tax 0603T0900 0 "},
		{calendarapi.Todo{Summary: "tax"}, "!", "tax 9 "},
	} {
		got, _, err := For("en").ChangeTodo(c.text, now, c.was)
		shown := written(Entry{Summary: got.Summary, Start: got.Due, Rule: got.Rule}, z) + " " + string(rune('0'+got.Priority)) + " " + strings.Join(got.Categories, " ")
		if err != nil || shown != c.want || got.Description != c.was.Description {
			t.Errorf("%s %q is\n\t%s, want\n\t%s, %v", c.was.Summary, c.text, shown, c.want, err)
		}
		if !got.Start.IsZero() && got.Start.In(z).After(got.Due.In(z)) {
			t.Errorf("%q: it starts after it is due", c.text)
		}
	}
}
