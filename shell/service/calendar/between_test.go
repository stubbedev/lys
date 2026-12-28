package calendar

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/source"
	"github.com/stubbedev/lys/desktop/fakeclock"
)

func betweenText(occurrences []Occurrence) []string {
	out := make([]string, len(occurrences))
	for i, o := range occurrences {
		if o.AllDay {
			out[i] = o.Start.Format("01-02") + " " + o.Summary
			continue
		}
		out[i] = o.Start.Format("01-02 15:04") + " " + o.Summary
	}
	return out
}

func TestBetweenListsEachOccurrenceOnceByDayThenAsADayListsThem(t *testing.T) {
	s, _ := newFixtureStore(t, fixture)
	loc := copenhagen(t)
	from := time.Date(2026, 10, 23, 0, 0, 0, 0, loc)
	got := betweenText(s.Between(from, from.AddDate(0, 0, 3)))
	want := []string{
		"10-23 15:00 NY standup",
		"10-24 Holiday",
		"10-24 15:00 NY standup",
		"10-25 14:00 NY standup",
	}
	if !slices.Equal(got, want) {
		t.Errorf("between\n got %q\nwant %q", got, want)
	}
}

func TestBetweenOfAnEmptyRangeIsNothing(t *testing.T) {
	s, _ := newFixtureStore(t, fixture)
	at := time.Date(2026, 10, 23, 12, 0, 0, 0, copenhagen(t))
	if got := s.Between(at, at); len(got) != 0 {
		t.Errorf("an empty range holds %q", betweenText(got))
	}
}

func TestAnOccurrenceCarriesItsDescriptionLinkAttendeesCalendarAndFile(t *testing.T) {
	s, dir := newFixtureStore(t, map[string]string{
		"meet.ics": vevent("UID:meet", "SUMMARY:Planning", "DESCRIPTION:Agenda\\nJoin: https://meet.google.com/abc-defg-hij",
			"URL:https://example.org/planning", "ATTENDEE;CN=\"Ann B\";ROLE=REQ-PARTICIPANT:mailto:ann@example.org",
			"ATTENDEE:MAILTO:bob@example.org", "ATTENDEE:urn:uuid:room-1",
			"DTSTART:20261020T120000Z", "DTEND:20261020T130000Z"),
	})
	got := s.Between(time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC))
	if len(got) != 1 {
		t.Fatalf("occurrences %q", betweenText(got))
	}
	o := got[0]
	if o.UID != "meet" || o.Description != "Agenda\nJoin: https://meet.google.com/abc-defg-hij" || o.URL != "https://example.org/planning" {
		t.Errorf("event %+v", o)
	}
	if want := []Attendee{{Name: "Ann B", Addr: "ann@example.org"}, {Addr: "bob@example.org"}}; !slices.Equal(o.Attendees, want) {
		t.Errorf("attendees %+v, want %+v: an address no mailto: names is no attendee to write to", o.Attendees, want)
	}
	if o.Calendar != filepath.Base(dir) || o.Path != filepath.Join(dir, "meet.ics") {
		t.Errorf("calendar %q, path %q", o.Calendar, o.Path)
	}
}

func TestACalendarIsNamedByItsVdirDisplayname(t *testing.T) {
	dir := writeFixture(t, map[string]string{"single.ics": fixture["single.ics"], source.NameFile: "  Work\n"})
	empty := writeFixture(t, map[string]string{"allday.ics": fixture["allday.ics"], source.NameFile: "\n"})
	s := NewStore(fakeclock.New(), time.UTC)
	t.Cleanup(s.Close)
	if err := s.Configure([]Source{{Dir: dir}, {Dir: empty}}); err != nil {
		t.Fatal(err)
	}
	got := s.Between(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	names := map[string]string{}
	for _, o := range got {
		names[o.Summary] = o.Calendar
	}
	if names["Lunch, with Ann"] != "Work" || names["Holiday"] != filepath.Base(empty) {
		t.Errorf("calendars %v: a blank displayname falls back to the directory's name", names)
	}
}

func TestADisplaynameThatCannotBeReadFallsBackToTheDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, source.NameFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if got := sourceName(dir); got != filepath.Base(dir) {
		t.Errorf("name %q", got)
	}
}
