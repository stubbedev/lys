package ical

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// listed are the calendar's occurrences from from to to in reader, each its
// series' when it starts and ends, and its summary.
func occurring(c *Calendar, from, to time.Time) []string {
	var out []string
	for _, s := range c.Series() {
		for o := range s.Occurrences(from, to) {
			layout := "0102T1504"
			if o.Start.Kind == Day {
				layout = "0102"
			}
			start, end := o.Start.In(c.zones.reader), o.End.In(c.zones.reader)
			text := start.Format(layout)
			if !end.Equal(start) {
				text += "-" + end.Format(layout)
			}
			if o.Entry.Cancelled() {
				text += " off"
			}
			out = append(out, strings.TrimSpace(text+" "+o.Entry.Summary))
		}
	}
	return out
}

func month(m time.Month, reader *time.Location) (from, to time.Time) {
	return time.Date(2026, m, 1, 0, 0, 0, 0, reader), time.Date(2026, m+1, 1, 0, 0, 0, 0, reader)
}

func TestASeriesIsItsRuleItsDatesAndWhatSomeOfItsTimesAreInstead(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	weekly := event("UID:1", "SUMMARY:a", "DTSTART;TZID=Europe/Copenhagen:20260602T100000", "DURATION:PT1H", "RRULE:FREQ=WEEKLY")
	for _, c := range []struct {
		name  string
		lines []string
		want  []string
	}{
		{"by its rule", []string{weekly}, []string{"0602T1000-0602T1100 a", "0609T1000-0609T1100 a", "0616T1000-0616T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a"}},
		{
			"with dates besides, one its own length, one the rule's too",
			[]string{strings.Replace(weekly, "RRULE", "RDATE;TZID=Europe/Copenhagen:20260603T120000,20260609T100000\r\nRDATE;VALUE=PERIOD:20260604T100000Z/PT3H\r\nRRULE", 1)},
			[]string{"0602T1000-0602T1100 a", "0603T1200-0603T1300 a", "0604T1200-0604T1500 a", "0609T1000-0609T1100 a", "0616T1000-0616T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a"},
		},
		{"but for its exceptions, a time in UTC and a day", []string{strings.Replace(weekly, "RRULE", "EXDATE:20260609T080000Z\r\nEXDATE;VALUE=DATE:20260616\r\nRRULE", 1)}, []string{"0602T1000-0602T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a"}},
		{
			"one moved, ahead of others",
			[]string{weekly, event("UID:1", "SUMMARY:b", "RECURRENCE-ID:20260623T080000Z", "DTSTART;TZID=Europe/Copenhagen:20260603T090000", "DURATION:PT30M")},
			[]string{"0602T1000-0602T1100 a", "0603T0900-0603T0930 b", "0609T1000-0609T1100 a", "0616T1000-0616T1100 a", "0630T1000-0630T1100 a"},
		},
		{
			"one moved into the range, one out",
			[]string{
				weekly,
				event("UID:1", "SUMMARY:in", "RECURRENCE-ID:20270105T090000Z", "DTSTART:20260610T100000Z"), event("UID:1", "SUMMARY:out", "RECURRENCE-ID:20260609T080000Z", "DTSTART:20270610T100000Z"),
			},
			[]string{"0602T1000-0602T1100 a", "0610T1200 in", "0616T1000-0616T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a"},
		},
		{
			"the newest of two for the same time",
			[]string{weekly, event("UID:1", "SEQUENCE:2", "SUMMARY:new", "RECURRENCE-ID:20260609T080000Z", "DTSTART:20260609T080000Z"), event("UID:1", "SEQUENCE:1", "SUMMARY:old", "RECURRENCE-ID:20260609T080000Z", "DTSTART:20260609T080000Z")},
			[]string{"0602T1000-0602T1100 a", "0609T1000 new", "0616T1000-0616T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a"},
		},
		{
			"another from one on, a day sooner and longer",
			[]string{weekly, event("UID:1", "SUMMARY:c", "RECURRENCE-ID;RANGE=THISANDFUTURE:20260616T080000Z", "DTSTART;TZID=Europe/Copenhagen:20260615T140000", "DURATION:PT2H")},
			[]string{"0602T1000-0602T1100 a", "0609T1000-0609T1100 a", "0615T1400-0615T1600 c", "0622T1400-0622T1600 c", "0629T1400-0629T1600 c"},
		},
		{
			"another from one on, sooner than the last before it",
			[]string{weekly, event("UID:1", "SUMMARY:c", "RECURRENCE-ID;RANGE=THISANDFUTURE:20260616T080000Z", "DTSTART;TZID=Europe/Copenhagen:20260608T140000")},
			[]string{"0602T1000-0602T1100 a", "0608T1400 c", "0609T1000-0609T1100 a", "0615T1400 c", "0622T1400 c", "0629T1400 c"},
		},
		{
			"one called off",
			[]string{weekly, event("UID:1", "SUMMARY:a", "STATUS:CANCELLED", "RECURRENCE-ID:20260609T080000Z", "DTSTART:20260609T080000Z")},
			[]string{"0602T1000-0602T1100 a", "0609T1000 off a", "0616T1000-0616T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a"},
		},
		{"one time alone", []string{event("UID:1", "SUMMARY:x", "RECURRENCE-ID:20260609T080000Z", "DTSTART:20260609T080000Z")}, []string{"0609T1000 x"}},
		{"days", []string{event("UID:1", "SUMMARY:d", "DTSTART;VALUE=DATE:20260531", "DTEND;VALUE=DATE:20260602", "RRULE:FREQ=WEEKLY;COUNT=3", "EXDATE;VALUE=DATE:20260607")}, []string{"0531-0602 d", "0614-0616 d"}},
		{"a day of no end", []string{event("UID:1", "DTSTART;VALUE=DATE:20260630")}, []string{"0630-0701"}},
		{"over the end of the month", []string{event("UID:1", "DTSTART:20260630T210000Z", "DTEND:20260702T210000Z")}, []string{"0630T2300-0702T2300"}},
		{"over the start of the month", []string{event("UID:1", "DTSTART:20260530T210000Z", "DTEND:20260602T210000Z", "RRULE:FREQ=MONTHLY")}, []string{"0530T2300-0602T2300", "0630T2300-0703T2300"}},
		{"of no length at the start, and one over by it", []string{event("UID:1", "DTSTART:20260531T220000Z"), event("UID:2", "DTSTART:20260531T210000Z", "DTEND:20260531T220000Z")}, []string{"0601T0000"}},
		{"a todo that is due", []string{"BEGIN:VTODO\r\nUID:1\r\nDUE:20260601T100000Z\r\nRRULE:FREQ=MONTHLY\r\nEND:VTODO"}, []string{"0601T1200"}},
		{"a todo of no time", []string{"BEGIN:VTODO\r\nUID:1\r\nEND:VTODO"}, nil},
		{
			"two of a UID, each a series without the time another entry has",
			[]string{weekly, strings.Replace(weekly, "SUMMARY:a", "SUMMARY:z", 1), event("UID:1", "SUMMARY:b", "RECURRENCE-ID:20260609T080000Z", "DTSTART:20260609T080000Z")},
			[]string{"0602T1000-0602T1100 a", "0609T1000 b", "0616T1000-0616T1100 a", "0623T1000-0623T1100 a", "0630T1000-0630T1100 a", "0602T1000-0602T1100 z", "0616T1000-0616T1100 z", "0623T1000-0623T1100 z", "0630T1000-0630T1100 z"},
		},
	} {
		from, to := month(time.June, copenhagen)
		if got := occurring(read(t, copenhagen, c.lines...), from, to); !slices.Equal(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestOccurrencesStopWhereTheirReaderDoesAndGoOnForEver(t *testing.T) {
	c := read(t, time.UTC, event("UID:1", "DTSTART:20260101T100000Z", "RRULE:FREQ=SECONDLY"))
	n := 0
	for o := range c.Series()[0].Occurrences(time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), time.Time{}) {
		if want := time.Date(2030, 1, 1, 0, 0, n, 0, time.UTC); !o.Start.Time.Equal(want) || !o.ID.Time.Equal(want) {
			t.Fatalf("%v, want %v", o.Start, want)
		}
		if n++; n == 5 {
			return
		}
	}
	t.Errorf("%d times", n)
}
