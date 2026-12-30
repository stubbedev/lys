package digest_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/ical"
)

func reader(t testing.TB, zone string) digest.Reader {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return digest.Reader{Zone: loc, Me: func(p ical.Person) bool { return p.Address == "me@example.com" }}
}

// series reads the one series of entries, each its component's name and lines.
func series(t testing.TB, r digest.Reader, entries ...string) digest.Series {
	t.Helper()
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n")
	for _, e := range entries {
		kind, lines, _ := strings.Cut(e, " ")
		fmt.Fprintf(&b, "BEGIN:%s\r\nUID:1\r\n%s\r\nEND:%s\r\n", kind, strings.ReplaceAll(lines, " ", "\r\n"), kind)
	}
	b.WriteString("END:VCALENDAR\r\n")
	c, err := ical.Read([]byte(b.String()), r.Zone)
	if err != nil {
		t.Fatal(err)
	}
	all := digest.Of(c)
	if len(all) != 1 {
		t.Fatalf("%d series in\n%s", len(all), b.String())
	}
	return all[0]
}

const alarm = " BEGIN:VALARM ACTION:DISPLAY TRIGGER:%s END:VALARM"

func months(names ...string) []int {
	var out []int
	for _, name := range names {
		at, err := time.Parse("2006-01", name)
		if err != nil {
			panic(err)
		}
		out = append(out, digest.Month(at))
	}
	return out
}

func TestASeriesIsFoundByItsMonths(t *testing.T) {
	for name, tt := range map[string]struct {
		entries  []string
		months   []int
		open     bool
		personal bool
	}{
		"one time":              {[]string{"VEVENT DTSTART:20260615T100000Z DTEND:20260615T110000Z"}, months("2026-06"), false, false},
		"at a month's edge":     {[]string{"VEVENT DTSTART:20260630T230000Z"}, months("2026-06", "2026-07"), false, false},
		"a day of any zone":     {[]string{"VEVENT DTSTART;VALUE=DATE:20260601"}, months("2026-05", "2026-06"), false, true},
		"over a year's end":     {[]string{"VEVENT DTSTART:20261110T100000Z DTEND:20270110T100000Z"}, months("2026-11", "2026-12", "2027-01"), false, false},
		"some times":            {[]string{"VEVENT DTSTART:20260115T100000Z RRULE:FREQ=MONTHLY;INTERVAL=2;COUNT=3"}, months("2026-01", "2026-03", "2026-05"), false, false},
		"one moved far":         {[]string{"VEVENT DTSTART:20260115T100000Z RRULE:FREQ=DAILY;COUNT=2", "VEVENT RECURRENCE-ID:20260116T100000Z DTSTART:20260915T100000Z"}, months("2026-01", "2026-09"), false, false},
		"for ever":              {[]string{"VEVENT DTSTART:20260115T100000Z RRULE:FREQ=WEEKLY"}, nil, true, false},
		"for a lifetime":        {[]string{"VEVENT DTSTART:20260115T100000Z RRULE:FREQ=WEEKLY;UNTIL=20991231T000000Z"}, nil, true, false},
		"every second for long": {[]string{"VEVENT DTSTART:20260115T100000Z RRULE:FREQ=SECONDLY;UNTIL=20270115T000000Z"}, nil, true, false},
		"with a guest":          {[]string{"VEVENT DTSTART:20260615T100000Z ATTENDEE:mailto:a@example.com"}, months("2026-06"), false, true},
		"a todo of no time":     {[]string{"VTODO SUMMARY:milk"}, nil, false, false},
	} {
		r := reader(t, "Europe/Copenhagen")
		s := series(t, r, tt.entries...)
		if x := s.Extent(r); !slices.Equal(x.Months, tt.months) || x.Open != tt.open || s.Personal() != tt.personal {
			t.Errorf("%s: %+v, personal %t; want %v, %t, %t", name, x, s.Personal(), tt.months, tt.open, tt.personal)
		}
	}
}

func TestAnInvitationWaitsForItsAnswer(t *testing.T) {
	const at = "VEVENT DTSTART:20260615T100000Z ORGANIZER:mailto:%s ATTENDEE;PARTSTAT=%s:mailto:me@example.com"
	for _, tt := range []struct {
		organizer, answer string
		asked             bool
	}{{"ann@example.com", "NEEDS-ACTION", true}, {"ann@example.com", "ACCEPTED", false}, {"me@example.com", "NEEDS-ACTION", false}} {
		r := reader(t, "UTC")
		if s := series(t, r, fmt.Sprintf(at, tt.organizer, tt.answer)); (s.Asks(r) > 0) != tt.asked {
			t.Errorf("of %s, %s: asked %t, want %t", tt.organizer, tt.answer, s.Asks(r) > 0, tt.asked)
		}
	}
}

func TestATodoIsDoneOnceAllItsTimesAre(t *testing.T) {
	for name, tt := range map[string]struct {
		entries []string
		// done is when, "" for not; current the day of its first open time.
		done, current string
	}{
		"open":             {[]string{"VTODO SUMMARY:a"}, "", "none"},
		"done":             {[]string{"VTODO COMPLETED:20260601T100000Z STATUS:COMPLETED"}, "2026-06-01", "none"},
		"done, not when":   {[]string{"VTODO STATUS:COMPLETED"}, "1970-01-01", "none"},
		"due":              {[]string{"VTODO DUE:20260610T100000Z"}, "", "2026-06-10"},
		"its first done":   {[]string{"VTODO DUE:20260610T100000Z RRULE:FREQ=DAILY", "VTODO RECURRENCE-ID:20260610T100000Z DUE:20260610T100000Z COMPLETED:20260609T100000Z"}, "", "2026-06-11"},
		"every time done":  {[]string{"VTODO DUE:20260610T100000Z RRULE:FREQ=DAILY;COUNT=1", "VTODO RECURRENCE-ID:20260610T100000Z DUE:20260610T100000Z COMPLETED:20260609T100000Z"}, "2026-06-09", "2026-06-10"},
		"called off as is": {[]string{"VTODO STATUS:CANCELLED LAST-MODIFIED:20260602T100000Z"}, "2026-06-02", "none"},
	} {
		s := series(t, reader(t, "UTC"), tt.entries...)
		day := func(at time.Time, none string) string {
			if at.IsZero() {
				return none
			}
			return at.Format(time.DateOnly)
		}
		o, open := s.Current()
		if got := day(s.Done(), ""); got != tt.done || open != (tt.done == "") {
			t.Errorf("%s: done %q, open %t; want %q", name, got, open, tt.done)
		}
		if got := day(o.Start.Time, "none"); got != tt.current {
			t.Errorf("%s: now at %s, want %s", name, got, tt.current)
		}
	}
}

func TestWhenASeriesReminds(t *testing.T) {
	quarter := fmt.Sprintf(alarm, "-PT15M")
	weekly := "VEVENT DTSTART;TZID=Europe/Copenhagen:20260302T090000 DTEND;TZID=Europe/Copenhagen:20260302T100000 RRULE:FREQ=WEEKLY"
	for name, tt := range map[string]struct {
		zone    string
		entries []string
		after   string
		next    string
	}{
		"before it":                   {"UTC", []string{"VEVENT DTSTART:20260615T100000Z" + quarter}, "2026-06-01T00:00", "2026-06-15T09:45"},
		"at that very time":           {"UTC", []string{"VEVENT DTSTART:20260615T100000Z" + quarter}, "2026-06-15T09:45", ""},
		"none":                        {"UTC", []string{"VEVENT DTSTART:20260615T100000Z RRULE:FREQ=DAILY"}, "2026-06-01T00:00", ""},
		"the first of two":            {"UTC", []string{"VEVENT DTSTART:20260615T100000Z" + quarter + fmt.Sprintf(alarm, "-P1D")}, "2026-06-01T00:00", "2026-06-14T10:00"},
		"over the change of clocks":   {"Europe/Copenhagen", []string{weekly + quarter}, "2026-03-28T00:00", "2026-03-30T06:45"},
		"a week ahead, of the next":   {"UTC", []string{"VEVENT DTSTART:20260601T100000Z RRULE:FREQ=WEEKLY" + fmt.Sprintf(alarm, "-P7D")}, "2026-06-02T00:00", "2026-06-08T10:00"},
		"after its end":               {"UTC", []string{"VEVENT DTSTART:20260601T100000Z DTEND:20260601T110000Z RRULE:FREQ=WEEKLY BEGIN:VALARM ACTION:DISPLAY TRIGGER;RELATED=END:PT30M END:VALARM"}, "2026-06-01T11:00", "2026-06-01T11:30"},
		"a day's, where the user is":  {"Asia/Tokyo", []string{"VEVENT DTSTART;VALUE=DATE:20260615" + fmt.Sprintf(alarm, "PT9H")}, "2026-06-01T00:00", "2026-06-15T00:00"},
		"earlier for the way":         {"UTC", []string{"VEVENT DTSTART:20260615T100000Z X-APPLE-TRAVEL-DURATION;VALUE=DURATION:PT30M" + quarter}, "2026-06-01T00:00", "2026-06-15T09:15"},
		"at a time of its own":        {"UTC", []string{"VEVENT DTSTART:20260615T100000Z BEGIN:VALARM ACTION:DISPLAY TRIGGER;VALUE=DATE-TIME:20260610T080000Z END:VALARM"}, "2026-06-01T00:00", "2026-06-10T08:00"},
		"not when called off":         {"UTC", []string{"VEVENT STATUS:CANCELLED DTSTART:20260615T100000Z RRULE:FREQ=DAILY" + quarter}, "2026-06-01T00:00", ""},
		"not when declined":           {"UTC", []string{"VEVENT DTSTART:20260615T100000Z ORGANIZER:mailto:a@example.com ATTENDEE;PARTSTAT=DECLINED:mailto:me@example.com" + quarter}, "2026-06-01T00:00", ""},
		"the time that is otherwise":  {"UTC", []string{"VEVENT DTSTART:20260615T100000Z RRULE:FREQ=DAILY", "VEVENT RECURRENCE-ID:20260620T100000Z DTSTART:20260620T120000Z" + quarter}, "2026-06-01T00:00", "2026-06-20T11:45"},
		"no more after a new series":  {"UTC", []string{"VEVENT DTSTART:20260615T100000Z RRULE:FREQ=HOURLY" + quarter, "VEVENT RECURRENCE-ID;RANGE=THISANDFUTURE:20260616T100000Z DTSTART:20260616T100000Z"}, "2026-06-17T00:00", ""},
		"a todo's, of its first open": {"UTC", []string{"VTODO DUE:20260610T100000Z RRULE:FREQ=DAILY" + quarter, "VTODO RECURRENCE-ID:20260610T100000Z DUE:20260610T100000Z COMPLETED:20260609T100000Z"}, "2026-06-01T00:00", "2026-06-11T09:45"},
		"a todo's of no time":         {"UTC", []string{"VTODO SUMMARY:x BEGIN:VALARM ACTION:DISPLAY TRIGGER;VALUE=DATE-TIME:20260610T080000Z END:VALARM"}, "2026-06-01T00:00", "2026-06-10T08:00"},
		"not of a todo done":          {"UTC", []string{"VTODO COMPLETED:20260601T000000Z DUE:20260610T100000Z" + quarter}, "2026-06-01T00:00", ""},
	} {
		r := reader(t, tt.zone)
		after, err := time.Parse("2006-01-02T15:04", tt.after)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		s := series(t, r, tt.entries...)
		if next := s.Next(after, r); !next.IsZero() {
			got = next.UTC().Format("2006-01-02T15:04")
		}
		if got != tt.next {
			t.Errorf("%s: reminds at %q, want %q", name, got, tt.next)
		}
	}
}

func TestWhatWasNotToldInTimeIsToldOnce(t *testing.T) {
	r := reader(t, "UTC")
	s := series(t, r, "VEVENT DTSTART:20260601T100000Z RRULE:FREQ=DAILY"+fmt.Sprintf(alarm, "-PT15M"))
	day := func(d, h int) time.Time { return time.Date(2026, 6, d, h, 0, 0, 0, time.UTC) }
	a, ok := s.Last(day(2, 12), day(5, 12), r)
	if !ok || !a.At.Equal(day(5, 10).Add(-15*time.Minute)) || !a.Occurrence.ID.Equal(ical.At(day(5, 10))) {
		t.Errorf("after three days: %v, %t", a, ok)
	}
	if a, ok := s.Last(day(2, 12), day(2, 13), r); ok {
		t.Errorf("within an hour of none: %v", a)
	}
}

func TestTheTimesOfASeriesAreBounded(t *testing.T) {
	r := reader(t, "UTC")
	s := series(t, r, "VEVENT DTSTART:20260601T100000Z RRULE:FREQ=MINUTELY")
	from := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	if got := len(s.Within(from, from.AddDate(1, 0, 0), 100)); got != 100 {
		t.Errorf("%d times", got)
	}
	if got := len(s.Within(from.AddDate(-1, 0, 0), from, 100)); got != 0 {
		t.Errorf("%d times before the first", got)
	}
}
