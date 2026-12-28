package ical

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/ical/icaltest"
)

// calendar is a file of a calendar that holds lines.
func calendar(lines ...string) []byte {
	return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//test//EN\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VCALENDAR\r\n")
}

func event(lines ...string) string {
	return "BEGIN:VEVENT\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VEVENT"
}

func read(t testing.TB, reader *time.Location, lines ...string) *Calendar {
	t.Helper()
	c, err := Read(calendar(lines...), reader)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestACalendarIsNamedAndItsEventsAreByWhenTheyStart(t *testing.T) {
	c, err := Read(icaltest.Sample(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range c.Events() {
		got = append(got, e.Start.In(time.UTC).Format("0102T1504 ")+e.Summary)
	}
	want := []string{"0302T0830 Team meeting", "0305T0000 Holiday", "0310T1300 Call", "0701T0730 Summer"}
	if c.Name() != "Work" || !slices.Equal(got, want) || len(c.Todos()) != 0 {
		t.Errorf("%q holds %q, want %q", c.Name(), got, want)
	}
	meeting := c.Events()[0]
	if meeting.Rule.String() != "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO;UNTIL=20260630T000000Z" || meeting.Organizer.Name != "Ann" || meeting.Attendees[0].Answer != Accepted || meeting.Attendees[1].Answer != AnswerNeeded {
		t.Errorf("%+v", meeting)
	}
}

// A time whose zone neither the calendar nor the tz database knows, or
// one named Local, is taken to be in the reader's zone, never the
// process's own, and said to be; a moment in UTC stays one.
func TestATimeOfAnUnknownZoneIsTheReaders(t *testing.T) {
	reader := time.FixedZone("UTC+3", 3*60*60)
	for line, unknown := range map[string]bool{
		"DTSTART;TZID=Nowhere/Atlantis:20260302T093000":                      true,
		"DTSTART;TZID=Local:20260302T093000":                                 true,
		"DTSTART:20260302T093000":                                            false,
		"DTSTART;TZID=Nowhere/Atlantis:20260302T063000Z":                     false,
		"DTSTART;TZID=/citadel.org/20210210_1/Europe/Berlin:20260302T073000": false,
	} {
		e := read(t, reader, event("UID:1", line)).Events()[0]
		if e.Start.Kind == Day || !e.Start.Time.Equal(time.Date(2026, 3, 2, 6, 30, 0, 0, time.UTC)) || errors.Is(e.Err, ErrUnknownZone) != unknown {
			t.Errorf("%s is %v, %v; want 06:30 UTC, unknown: %v", line, e.Start, e.Err, unknown)
		}
	}
	if e := read(t, reader, event("UID:1", "DTSTART:tomorrow")).Events()[0]; e.Err == nil || !e.Start.IsZero() {
		t.Error("a value that is no time read as one")
	}
}

func TestWhatDoesNotReadIsSaidAndTheRestIsRead(t *testing.T) {
	for line, want := range map[string]error{
		"RRULE:FREQ=OFTEN":                           ErrRule,
		"EXDATE:never":                               errValue,
		"RDATE;VALUE=PERIOD:20260101T100000Z/x":      errValue,
		"DTEND:20250101T100000Z":                     errOrder,
		"DURATION:PT":                                errValue,
		"DURATION:-PT1H":                             errOrder,
		"RECURRENCE-ID:x":                            errValue,
		"BEGIN:VALARM\r\nACTION:AUDIO\r\nEND:VALARM": errAlarm,
		"BEGIN:VALARM\r\nTRIGGER:soon\r\nEND:VALARM": errAlarm,
		"BEGIN:VALARM\r\nTRIGGER:-PT5M\r\nREPEAT:1000000\r\nDURATION:PT1M\r\nEND:VALARM": errAlarm,
	} {
		e := read(t, time.UTC, event("UID:1", "SUMMARY:s", "DTSTART:20260101T100000Z", line)).Events()[0]
		if !errors.Is(e.Err, want) || e.Summary != "s" {
			t.Errorf("%s: %v, want %v", line, e.Err, want)
		}
		if _, err := New("p", time.UTC, e); !errors.Is(err, ErrEntry) {
			t.Errorf("%s: written: %v", line, err)
		}
	}
	if e := read(t, time.UTC, event("UID:1")).Events()[0]; !errors.Is(e.Err, errNoStart) {
		t.Errorf("an event without a start: %v", e.Err)
	}
}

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
	c, err := Read([]byte("BEGIN:VCALENDAR\r\nnonsense\r\nBEGIN:VEVENT\r\nSUMMARY:x\r\n"), time.UTC)
	if err != nil || len(c.Events()) != 1 || len(c.Faults()) != 3 {
		t.Errorf("a calendar cut short: %+v, %v", c, err)
	}
	if c, err = Read(append(calendar(event("UID:1", "DTSTART:20260101")), calendar(event("UID:2", "DTSTART:20260101"))...), time.UTC); err != nil || len(c.Events()) != 2 {
		t.Errorf("a file of two calendars: %+v, %v", c, err)
	}
}

// An organizer or attendee has the address of a mailto: URL, the scheme in any
// case, and is named by their CN or else the address; one of another address
// is their name and that.
func TestAPersonIsNamedAndReachedByMail(t *testing.T) {
	for line, want := range map[string]Person{
		"X;CN=Ann:MAILTO:ann@example.com": {Name: "Ann", Address: "ann@example.com"},
		"X:mailto:bea@example.com":        {Name: "bea@example.com", Address: "bea@example.com"},
		"X;CN=Carl:urn:uuid:1":            {Name: "Carl", URI: "urn:uuid:1"},
		"X:\xff":                          {Name: "\xff", URI: "\xff"},
	} {
		l, err := contentline.ParseLine(line)
		if err != nil {
			t.Fatal(err)
		}
		if got := personOf(l); got != want {
			t.Errorf("%s is %+v, want %+v", line, got, want)
		}
	}
}

func TestACalendarOrAnEventCallsItOff(t *testing.T) {
	for in, want := range map[string]bool{
		"METHOD:REQUEST\nBEGIN:VEVENT\nSTATUS:CONFIRMED\nEND:VEVENT": false,
		"METHOD:CANCEL\nBEGIN:VEVENT\nEND:VEVENT":                    true,
		"BEGIN:VEVENT\nSTATUS:cancelled\nEND:VEVENT":                 true,
	} {
		if e := read(t, time.UTC, in).Events()[0]; e.Cancelled() != want {
			t.Errorf("%q reads as %+v, want it called off %t", in, e, want)
		}
	}
}

func TestSpansReadAndAreWritten(t *testing.T) {
	for in, want := range map[string]Span{
		"P1W":         {Days: 7},
		"-P2D":        {Days: -2},
		"+P1DT2H3M4S": {1, 2*time.Hour + 3*time.Minute + 4*time.Second},
		"-PT15M":      {0, -15 * time.Minute},
		"PT0S":        {},
		"PT36H":       {0, 36 * time.Hour},
	} {
		got, err := parseSpan(in)
		if err != nil || got != want {
			t.Errorf("%s is %+v, %v; want %+v", in, got, err, want)
		}
		if again, err := parseSpan(got.text()); err != nil || again != want {
			t.Errorf("%s is written %s, which reads %+v, %v", in, got.text(), again, err)
		}
	}
	if got := (Span{Days: 1, Clock: -time.Hour}).text(); got != "PT23H" {
		t.Errorf("a day but an hour is %s", got)
	}
	for _, bad := range []string{"", "P", "PT", "1D", "P1", "P1H", "PT1D", "PT1MT1S", "P99999999D", "PT1", "--P1D"} {
		if s, err := parseSpan(bad); err == nil {
			t.Errorf("%q reads as %+v", bad, s)
		}
	}
}

func TestAnAlarmGoesOffBeforeTheStartTheEndOrAtATimeAndAgain(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	start := time.Date(2026, 3, 30, 10, 0, 0, 0, copenhagen)
	end := start.Add(time.Hour)
	for in, want := range map[string][]string{
		"TRIGGER:-PT15M": {"0330T0945"},
		"TRIGGER:-P1D":   {"0329T1000"},
		"TRIGGER:-PT24H": {"0329T1000"},
		"TRIGGER:-P2D":   {"0328T1000"},
		"TRIGGER:-PT48H": {"0328T0900"},
		"TRIGGER;RELATED=END:PT5M\r\nREPEAT:2\r\nDURATION:PT10M":   {"0330T1105", "0330T1115", "0330T1125"},
		"TRIGGER;VALUE=DATE-TIME:20260330T060000Z\r\nACTION:EMAIL": {"0330T0800"},
	} {
		e := read(t, copenhagen, event("UID:1", "DTSTART;TZID=Europe/Copenhagen:20260330T100000", "BEGIN:VALARM", in, "END:VALARM")).Events()[0]
		if len(e.Alarms) != 1 || e.Err != nil {
			t.Fatalf("%s: %+v %v", in, e.Alarms, e.Err)
		}
		var got []string
		for at := range e.Alarms[0].Times(start, end) {
			got = append(got, at.In(copenhagen).Format("0102T1504"))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s goes off at %q, want %q", in, got, want)
		}
	}
}

func full(zone *time.Location) Entry {
	rule := Repeat(Weekly)
	rule.Count = 5
	at := time.Date(2026, 6, 1, 9, 30, 0, 0, zone)
	return Entry{
		UID: "full", Summary: "A; b, c\nd", Description: "Long " + strings.Repeat("æøå ", 60), Location: "Room 4", URL: "https://example.com/a,b;c", Color: "teal",
		Comment: "so", Categories: []string{"a,b", "c"}, Start: At(at), End: At(at.Add(time.Hour)), Rule: &rule,
		Dates:     []Period{{Start: At(at.AddDate(0, 0, 1)), End: At(at.AddDate(0, 0, 1).Add(2 * time.Hour))}, {Start: At(at.AddDate(0, 0, 2))}},
		Except:    []Moment{At(at.AddDate(0, 0, 7))},
		Organizer: &Person{Name: "Ann: A", Address: "ann@example.com"},
		Attendees: []Attendee{{Name: "Bea", Address: "bea@example.com", Answer: Declined, Role: RoleOptional, Type: Individual, Asked: true}, {Name: "Room", URI: "urn:uuid:4", Answer: AnswerNeeded, Role: RoleRequired, Type: Room}},
		Alarms: []Alarm{
			{Action: Display, Offset: Span{Clock: -10 * time.Minute}, Description: "x"},
			{Action: Email, At: at.UTC(), Summary: "s", Description: "d", Attendees: []Attendee{{Name: "a@b", Address: "a@b", Answer: AnswerNeeded, Role: RoleRequired, Type: Individual}}},
			{Action: Audio, FromEnd: true, Repeat: 3, Every: Span{Clock: time.Minute}},
		},
		Status: StatusConfirmed, Privacy: Private, Priority: 5, Free: true, Sequence: 3,
		Stamp: at.UTC(), Created: at.UTC(), Modified: at.UTC(),
		Parent: "whole;1", Order: 40, Travel: 90 * time.Minute,
	}
}

// bare is an entry without where it was read from, its times in UTC of their
// zone's name, to compare.
func bare(e Entry) Entry {
	zoned := func(m Moment) Moment {
		if !m.IsZero() {
			m.Time = m.Time.In(time.FixedZone(m.Time.Location().String(), 0))
		}
		return m
	}
	e.from, e.Err = source{}, nil
	e.Start, e.End, e.RecurrenceID = zoned(e.Start), zoned(e.End), zoned(e.RecurrenceID)
	e.Dates, e.Except = slices.Clone(e.Dates), slices.Clone(e.Except)
	for i, p := range e.Dates {
		e.Dates[i] = Period{zoned(p.Start), zoned(p.End)}
	}
	for i, m := range e.Except {
		e.Except[i] = zoned(m)
	}
	return e
}

func TestAnEntryReadsAsItWasWritten(t *testing.T) {
	event := full(location(t, "Europe/Copenhagen"))
	todo := event
	todo.Type, todo.Status, todo.Free, todo.Completed, todo.Percent = Todo, StatusCompleted, false, event.Stamp, 100
	day := Entry{UID: "day", Start: DayOf(event.Start.Time), End: DayOf(event.Start.Time.AddDate(0, 0, 2))}
	due := Entry{UID: "due", Type: Todo, End: Moment{Time: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), Kind: Floating}}
	other := event
	other.RecurrenceID, other.ThisAndFuture, other.Rule, other.Dates, other.Except = event.Start, true, nil, nil, nil
	for _, e := range []Entry{event, todo, day, due, other} {
		c, err := New("-//lys//EN", time.UTC, e)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Read(c.Encode(), time.UTC)
		if err != nil || len(again.Faults()) != 0 || len(again.Entries()) != 1 || again.Entries()[0].Err != nil {
			t.Fatalf("%s: %v\n%s", e.UID, err, c.Encode())
		}
		if got := bare(again.Entries()[0]); !reflect.DeepEqual(got, bare(e)) {
			t.Errorf("%s reads as\n%+v, want\n%+v\n%s", e.UID, got, bare(e), c.Encode())
		}
	}
}

func TestAnEntryThatSaysWhatNoneMayIsNotWritten(t *testing.T) {
	at := At(time.Date(2026, 6, 1, 9, 30, 0, 0, time.UTC))
	for name, e := range map[string]Entry{
		"no UID":               {Start: at},
		"no start":             {UID: "1"},
		"an end before":        {UID: "1", Start: at, End: At(at.Time.Add(-time.Hour))},
		"a day and a time":     {UID: "1", Start: DayOf(at.Time), End: at},
		"the process's zone":   {UID: "1", Start: At(at.Time.In(time.Local))},
		"a rule of nothing":    {UID: "1", Start: at, Rule: &Rule{}},
		"an alarm of nothing":  {UID: "1", Start: at, Alarms: []Alarm{{}}},
		"an email to nobody":   {UID: "1", Start: at, Alarms: []Alarm{{Action: Email}}},
		"an alarm both ways":   {UID: "1", Start: at, Alarms: []Alarm{{Action: Audio, At: at.Time, FromEnd: true}}},
		"an alarm again never": {UID: "1", Start: at, Alarms: []Alarm{{Action: Audio, Repeat: 2}}},
		"a repeated bare todo": {UID: "1", Type: Todo, Dates: []Period{{Start: at}}},
	} {
		if _, err := New("p", time.UTC, e); !errors.Is(err, ErrEntry) {
			t.Errorf("%s: %v, want ErrEntry", name, err)
		}
	}
	if _, err := New("p", time.UTC, Entry{UID: "1", Type: Todo}); err != nil {
		t.Errorf("a todo of no time: %v", err)
	}
}

func FuzzRead(f *testing.F) {
	f.Add(icaltest.Sample())
	if c, err := New("p", time.UTC, full(time.UTC)); err == nil {
		f.Add(c.Encode())
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := Read(data, time.UTC)
		if err != nil {
			return
		}
		if !slices.IsSortedFunc(c.Events(), func(a, b Entry) int { return a.anchor().Time.Compare(b.anchor().Time) }) {
			t.Errorf("the events are out of order: %+v", c.Events())
		}
		again, err := Read(c.Encode(), time.UTC)
		if err != nil || !reflect.DeepEqual(again.tree, c.tree) {
			t.Fatalf("%q reads as another tree once written: %v", data, err)
		}
		for i, e := range c.Entries() {
			if !reflect.DeepEqual(e.written(), c.tree.Kids[slices.Index(c.tree.Kids, c.entries[i].from.comp)]) {
				t.Errorf("an entry unchanged is written another: %s", (&contentline.Component{Kids: []*contentline.Component{e.written(), e.from.comp}}).Encode())
			}
		}
		for _, s := range c.Series() {
			editAny(t, c, s)
			n := 0
			var last time.Time
			for o := range s.Occurrences(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) {
				if start := o.Start.In(time.UTC); start.Before(last) {
					t.Errorf("the times are out of order: %v after %v", start, last)
				} else {
					last = start
				}
				if n++; n == 100 {
					break
				}
			}
		}
	})
}

// editAny edits the first time of a series of c every way: what comes of it
// reads as itself, and c is as it was.
func editAny(t *testing.T, c *Calendar, s *Series) {
	before := c.Encode()
	for o := range s.Occurrences(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		for _, scope := range []Scope{This, ThisAndLater, All} {
			at := Edit{UID: s.UID, ID: o.ID, Scope: scope, Now: editedAt(), NewUID: "new"}
			to := o.Shown()
			to.Summary += "x"
			if !to.Start.IsZero() {
				to.Start = to.Start.withWall(to.Start.wall() - daySeconds)
			}
			changed, err := c.Change(at, to)
			deleted, _ := c.Delete(at)
			for _, got := range []*Calendar{changed.Calendar, changed.Later, deleted.Calendar} {
				if got == nil {
					continue
				}
				if again, err := Read(got.Encode(), time.UTC); err != nil || !reflect.DeepEqual(again.tree, got.tree) {
					t.Errorf("an edit reads as another calendar once written: %v\n%s", err, got.Encode())
				}
			}
			if err == nil && changed.Calendar == nil && changed.Later == nil {
				t.Errorf("a change left nothing of\n%s", before)
			}
		}
		break
	}
	if string(c.Encode()) != string(before) {
		t.Errorf("an edit changed what it is of:\n%s", before)
	}
}
