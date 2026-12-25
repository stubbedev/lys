package html

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/ical/icaltest"
)

// recordingWords are Plain's, recording each recurrence they are asked
// to say.
type recordingWords struct {
	plainWords
	seen *[]ical.Recurrence
}

func (w recordingWords) Repeats(r ical.Recurrence, zone *time.Location) string {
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
	var seen []ical.Recurrence
	b := icaltest.Sample()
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
	want := ical.Recurrence{
		Rule: "FREQ=WEEKLY;INTERVAL=2;BYDAY=WE,MO;UNTIL=20260630T000000Z", Every: ical.RepeatsWeekly, Interval: 2,
		Weekdays: []time.Weekday{time.Monday, time.Wednesday}, Until: time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC),
	}
	if len(seen) != 1 || !reflect.DeepEqual(seen[0], want) {
		t.Errorf("the recurrences said are %+v, want %+v", seen, want)
	}
}

// A calendar that does not read, or nests past the bound, is a document that
// does not.
func TestABrokenCalendarIsNoDocument(t *testing.T) {
	deep := strings.Repeat("BEGIN:X\r\n", contentline.MaxDepth+1)
	if _, err := Load([]byte("BEGIN:VCALENDAR\r\n" + deep)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("a calendar nested past the bound = %v, want ErrUnsupported", err)
	}
}

// A person is a link to their address, or their name alone.
func TestAnEventsPeopleAreLinksToThem(t *testing.T) {
	for want, p := range map[string]ical.Person{
		`<a href="mailto:ann@example.com">Ann &amp; co</a>`: {Name: "Ann & co", Address: "ann@example.com"},
		"Carl": {Name: "Carl"},
	} {
		if got := personMarkup(p); got != want {
			t.Errorf("%+v is %q, want %q", p, got, want)
		}
	}
}

func FuzzCalendar(f *testing.F) {
	f.Add(icaltest.Sample())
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
