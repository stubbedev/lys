package html

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/third_party/folio/html/icstest"
)

// recordingWords are Plain's, recording each recurrence they are asked
// to say.
type recordingWords struct {
	plainWords
	seen *[]Recurrence
}

func (w recordingWords) Repeats(r Recurrence, zone *time.Location) string {
	*w.seen = append(*w.seen, r)
	return w.plainWords.Repeats(r, zone)
}

// A calendar reads as its events, by when they start: each its summary,
// when it is in the reader's zone (a time in a zone the calendar defines
// as Windows names it, in winter and in summer; one in a zone of the tz
// database; a run of days; a moment with a duration), where, how it
// repeats, its organizer and attendees as links, its description with
// its escapes undone and its link a link.
func TestACalendarReadsAsItsEvents(t *testing.T) {
	var seen []Recurrence
	b := icstest.Sample()
	d, err := NewReaderWith(newByteReader(b), int64(len(b)), Options{Zone: time.UTC, Words: recordingWords{seen: &seen}})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if d.Kind() != KindCalendar || d.Metadata().Title != "Work" {
		t.Errorf("the calendar is %v titled %q, want a calendar titled Work", d.Kind(), d.Metadata().Title)
	}
	plain, _ := pageText(t, d, 0)
	order := []string{
		"Team meeting", "DTSTART: Monday 2026-03-02 08:30 – 09:30", "LOCATION: Room 4",
		"RRULE: FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO;UNTIL=20260630T000000Z", "ORGANIZER: Ann", "ATTENDEE: Bea, carl@example.com",
		"The plan, briefly.", "See https://example.com/agenda.",
		"Holiday", "DTSTART: Thursday 2026-03-05 – Saturday 2026-03-07",
		"Call", "DTSTART: Tuesday 2026-03-10 13:00 – 13:30",
		"Summer", "DTSTART: Wednesday 2026-07-01 07:30",
	}
	at := 0
	for _, want := range order {
		i := strings.Index(plain[at:], want)
		if i < 0 {
			t.Fatalf("the page reads %q, want %q after %q", plain, want, plain[:at])
		}
		at += i + len(want)
	}
	links := strings.Join(pageLinks(t, d, 0), " ")
	for _, want := range []string{"mailto:ann@example.com", "mailto:bea@example.com", "mailto:carl@example.com", "https://example.com/agenda"} {
		if !strings.Contains(links, want) {
			t.Errorf("the page leads to %s, want %s among them", links, want)
		}
	}
	if strings.Contains(links, "https://example.com/agenda.") {
		t.Errorf("the description's link %s takes the full stop after it", links)
	}
	want := Recurrence{
		Rule: "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO;UNTIL=20260630T000000Z", Every: RepeatsWeekly, Interval: 2,
		Weekdays: []time.Weekday{time.Monday, time.Wednesday}, Until: time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC),
	}
	if len(seen) != 1 || !recurrenceEqual(seen[0], want) {
		t.Errorf("the recurrences said are %+v, want %+v", seen, want)
	}
}

func recurrenceEqual(a, b Recurrence) bool {
	return a.Rule == b.Rule && a.Every == b.Every && a.Interval == b.Interval && slices.Equal(a.Weekdays, b.Weekdays) &&
		a.Nth == b.Nth && a.MonthDay == b.MonthDay && a.Count == b.Count && a.Until.Equal(b.Until) && a.UntilDay == b.UntilDay
}

// A rule says what Recurrence can of it, and one that says more is
// RepeatsCustom.
func TestARulesRecurrenceIsWhatItSays(t *testing.T) {
	c := calendar{reader: time.UTC}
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
	c := calendar{zones: map[string]icsZone{}, reader: reader}
	for _, l := range []dirLine{
		{params: map[string]string{"TZID": "Nowhere/Atlantis"}, value: "20260302T093000"},
		{params: map[string]string{"TZID": "Local"}, value: "20260302T093000"},
		{params: map[string]string{}, value: "20260302T093000"},
		{params: map[string]string{"TZID": "Nowhere/Atlantis"}, value: "20260302T063000Z"},
	} {
		m, ok := c.moment(l)
		if !ok || m.day || !m.t.Equal(time.Date(2026, 3, 2, 6, 30, 0, 0, time.UTC)) {
			t.Errorf("%+v is %v, %v, want 06:30 UTC", l, m, ok)
		}
	}
	if _, ok := c.moment(dirLine{value: "tomorrow"}); ok {
		t.Error("a value that is no time read as one")
	}
}

// A file that is no calendar, or nests past the bound, does not read.
func TestABrokenCalendarDoesNotRead(t *testing.T) {
	if _, err := parseCalendar([]byte("BEGIN:VCARD\r\nEND:VCARD\r\n")); !errors.Is(err, ErrInvalid) {
		t.Errorf("a file of no calendar = %v, want ErrInvalid", err)
	}
	deep := strings.Repeat("BEGIN:X\r\n", dirDepth+1)
	if _, err := Load([]byte("BEGIN:VCALENDAR\r\n" + deep)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a calendar nested past the bound = %v, want ErrUnsupported", err)
	}
	if isCalendar([]byte("Notes: BEGIN:VCALENDAR")) || !isCalendar([]byte("\xef\xbb\xbf\r\nbegin:vcalendar\r\n")) {
		t.Error("the head of a calendar is not told from text")
	}
}

// An organizer or attendee is a link to their mailto: address, the
// scheme in any case, named by their CN or else the address; one of
// another address, or of bytes that are no text, is their name alone.
func TestAnEventsPeopleAreLinksToThem(t *testing.T) {
	for _, c := range []struct {
		l    dirLine
		want string
	}{
		{dirLine{params: map[string]string{"CN": "Ann"}, value: "MAILTO:ann@example.com"}, `<a href="mailto:ann@example.com">Ann</a>`},
		{dirLine{params: map[string]string{}, value: "mailto:bea@example.com"}, `<a href="mailto:bea@example.com">bea@example.com</a>`},
		{dirLine{params: map[string]string{"CN": "Carl"}, value: "urn:uuid:1"}, "Carl"},
		{dirLine{params: map[string]string{}, value: "\xff"}, "\xff"},
	} {
		if got := personMarkup(c.l); got != c.want {
			t.Errorf("%+v is %q, want %q", c.l, got, c.want)
		}
	}
}

func FuzzCalendar(f *testing.F) {
	f.Add(icstest.Sample())
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		for i := range min(d.NumPages(), 2) {
			if p, err := d.Page(i); err == nil {
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}
