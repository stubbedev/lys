package ical

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/ical/icaltest"
)

func recurrenceEqual(a, b Recurrence) bool {
	return a.Rule == b.Rule && a.Every == b.Every && a.Interval == b.Interval && slices.Equal(a.Weekdays, b.Weekdays) &&
		a.Nth == b.Nth && a.MonthDay == b.MonthDay && a.Count == b.Count && a.Until.Equal(b.Until) && a.UntilDay == b.UntilDay
}

// A rule says what Recurrence can of it, and one that says more is
// RepeatsCustom.
func TestARulesRecurrenceIsWhatItSays(t *testing.T) {
	c := times{reader: time.UTC}
	for rule, want := range map[string]Recurrence{
		"FREQ=DAILY":                        {Every: RepeatsDaily, Interval: 1},
		"FREQ=DAILY;COUNT=5":                {Every: RepeatsDaily, Interval: 1, Count: 5},
		"FREQ=WEEKLY;BYDAY=FR;WKST=MO":      {Every: RepeatsWeekly, Interval: 1, Weekdays: []time.Weekday{time.Friday}},
		"FREQ=MONTHLY;BYDAY=-1FR":           {Every: RepeatsMonthly, Interval: 1, Weekdays: []time.Weekday{time.Friday}, Nth: -1},
		"FREQ=MONTHLY;BYMONTHDAY=15":        {Every: RepeatsMonthly, Interval: 1, MonthDay: 15},
		"FREQ=YEARLY;UNTIL=20300101":        {Every: RepeatsYearly, Interval: 1, Until: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), UntilDay: true},
		"FREQ=YEARLY;BYMONTH=3;INTERVAL=4":  {Every: RepeatsYearly, Interval: 4},
		"FREQ=HOURLY":                       {},
		"FREQ=WEEKLY;BYDAY=2MO":             {},
		"FREQ=MONTHLY;BYDAY=MO,TU":          {},
		"FREQ=MONTHLY;BYDAY=1MO;BYSETPOS=1": {},
		"FREQ=DAILY;INTERVAL=0":             {},
		"FREQ=DAILY;COUNT=2;UNTIL=20300101": {},
		"FREQ=YEARLY;BYMONTH=3,4":           {},
		"":                                  {},
	} {
		want.Rule = rule
		if got := c.recurrence(rule); !recurrenceEqual(got, want) {
			t.Errorf("the rule %q is %+v, want %+v", rule, got, want)
		}
	}
}

// A time whose zone neither the calendar nor the tz database knows, or
// one named Local, is taken to be in the reader's zone, never the
// process's own; a moment in UTC stays one.
func TestATimeOfAnUnknownZoneIsTheReaders(t *testing.T) {
	reader := time.FixedZone("UTC+3", 3*60*60)
	c := times{zones: map[string]zone{}, reader: reader}
	for _, l := range []contentline.Line{
		{Params: []contentline.Param{{Name: "TZID", Values: []string{"Nowhere/Atlantis"}}}, Value: "20260302T093000"},
		{Params: []contentline.Param{{Name: "TZID", Values: []string{"Local"}}}, Value: "20260302T093000"},
		{Value: "20260302T093000"},
		{Params: []contentline.Param{{Name: "TZID", Values: []string{"Nowhere/Atlantis"}}}, Value: "20260302T063000Z"},
	} {
		m, ok := c.moment(l)
		if !ok || m.Day || !m.Time.Equal(time.Date(2026, 3, 2, 6, 30, 0, 0, time.UTC)) {
			t.Errorf("%+v is %v, %v, want 06:30 UTC", l, m, ok)
		}
	}
	if _, ok := c.moment(contentline.Line{Value: "tomorrow"}); ok {
		t.Error("a value that is no time read as one")
	}
}

// A zone's observance recurs until its rule's end, and a rule whose end does
// not read leaves the observance out, rather than have it never end.
func TestAnObservanceEndsWhereItsRuleSays(t *testing.T) {
	summer := func(until string) *contentline.Component {
		return &contentline.Component{Name: "DAYLIGHT", Lines: []contentline.Line{
			{Name: "DTSTART", Value: "19700329T020000"},
			{Name: "TZOFFSETFROM", Value: "+0100"},
			{Name: "TZOFFSETTO", Value: "+0200"},
			{Name: "RRULE", Value: "FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU" + until},
		}}
	}
	for until, want := range map[string]struct {
		reads, in2026 bool
	}{
		"":                        {true, true},
		";UNTIL=20300101T000000Z": {true, true},
		";UNTIL=20200101T000000Z": {true, false},
		";UNTIL=20200101":         {true, false},
		";UNTIL=someday":          {false, false},
		";UNTIL=":                 {false, false},
	} {
		o, reads := readObservance(summer(until))
		if reads != want.reads {
			t.Errorf("a rule%s reads: %v, want %v", until, reads, want.reads)
			continue
		}
		if !reads {
			continue
		}
		if _, on := o.onset(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)); on != want.in2026 {
			t.Errorf("a rule%s holds in 2026: %v, want %v", until, on, want.in2026)
		}
	}
}

// A file that is no calendar, or nests past the bound, does not read.
func TestABrokenCalendarDoesNotRead(t *testing.T) {
	if _, err := Read([]byte("BEGIN:VCARD\r\nEND:VCARD\r\n"), time.UTC); !errors.Is(err, ErrNoCalendar) {
		t.Errorf("a file of no calendar = %v, want ErrNoCalendar", err)
	}
	deep := strings.Repeat("BEGIN:X\r\n", contentline.MaxDepth+1)
	if _, err := Read([]byte("BEGIN:VCALENDAR\r\n"+deep), time.UTC); !errors.Is(err, contentline.ErrTooLarge) {
		t.Errorf("a calendar nested past the bound = %v, want ErrTooLarge", err)
	}
	if Is([]byte("Notes: BEGIN:VCALENDAR")) || !Is([]byte("\xef\xbb\xbf\r\nbegin:vcalendar\r\n")) {
		t.Error("the head of a calendar is not told from text")
	}
}

// An organizer or attendee has the address of a mailto: URL, the scheme in any
// case, and is named by their CN or else the address; one of another address is
// their name alone.
func TestAPersonIsNamedAndReachedByMail(t *testing.T) {
	for _, c := range []struct {
		l    contentline.Line
		want Person
	}{
		{contentline.Line{Params: []contentline.Param{{Name: "CN", Values: []string{"Ann"}}}, Value: "MAILTO:ann@example.com"}, Person{"Ann", "ann@example.com"}},
		{contentline.Line{Value: "mailto:bea@example.com"}, Person{"bea@example.com", "bea@example.com"}},
		{contentline.Line{Params: []contentline.Param{{Name: "CN", Values: []string{"Carl"}}}, Value: "urn:uuid:1"}, Person{"Carl", ""}},
		{contentline.Line{Value: "\xff"}, Person{"\xff", ""}},
	} {
		if got := personOf(c.l); got != c.want {
			t.Errorf("%+v is %+v, want %+v", c.l, got, c.want)
		}
	}
}

func TestACalendarOrAnEventCallsItOff(t *testing.T) {
	for in, want := range map[string]bool{
		"METHOD:REQUEST\nBEGIN:VEVENT\nSTATUS:CONFIRMED\nEND:VEVENT": false,
		"METHOD:CANCEL\nBEGIN:VEVENT\nEND:VEVENT":                    true,
		"BEGIN:VEVENT\nSTATUS:cancelled\nEND:VEVENT":                 true,
	} {
		cal, err := Read([]byte("BEGIN:VCALENDAR\n"+in+"\nEND:VCALENDAR"), time.UTC)
		if err != nil || len(cal.Events) != 1 || cal.Events[0].Cancelled != want {
			t.Errorf("%q reads as %+v, %v, want it called off %t", in, cal, err, want)
		}
	}
}

func TestAWeekdayIsItsTwoLetters(t *testing.T) {
	for letters, want := range map[string]time.Weekday{"SU": time.Sunday, "WE": time.Wednesday, "SA": time.Saturday} {
		if got, ok := weekdayOf(letters); !ok || got != want {
			t.Errorf("%s is %v, %t, want %v", letters, got, ok, want)
		}
	}
	for _, letters := range []string{"", "S", "UM", "XX", "SUMO"} {
		if got, ok := weekdayOf(letters); ok {
			t.Errorf("%q reads as %v", letters, got)
		}
	}
}

func FuzzRead(f *testing.F) {
	f.Add(icaltest.Sample())
	f.Fuzz(func(t *testing.T, data []byte) {
		if cal, err := Read(data, time.UTC); err == nil && !slices.IsSortedFunc(cal.Events, func(a, b Event) int { return a.Start.Time.Compare(b.Start.Time) }) {
			t.Errorf("the events are out of order: %+v", cal.Events)
		}
	})
}
