package ical

import (
	"strings"
	"testing"
	"time"
)

func TestACalendarComesApartAndTogether(t *testing.T) {
	c := read(t, time.UTC, append(standup(), "BEGIN:VEVENT\r\nSUMMARY:nameless\r\nDTSTART:20260701T100000Z\r\nEND:VEVENT\r\n")...)
	parts := c.Apart()
	if len(parts) != 3 {
		t.Fatalf("%d parts", len(parts))
	}
	for i, want := range []struct {
		entries int
		zone    bool
	}{{3, true}, {1, false}, {1, false}} {
		text := string(parts[i].Encode())
		if len(parts[i].Entries()) != want.entries || strings.Contains(text, "TZID=") != want.zone || strings.Contains(text, "BEGIN:VTIMEZONE") {
			t.Errorf("part %d has %d entries:\n%s", i, len(parts[i].Entries()), text)
		}
	}
	name := parts[2].Entries()[0].UID
	if again := c.Apart()[2].Entries()[0].UID; name == "" || again != name {
		t.Errorf("the nameless is %q, then %q", name, again)
	}

	zone := location(t, "Europe/Copenhagen")
	one, err := New("p", time.UTC, Entry{UID: "1", Start: At(time.Date(2026, 1, 1, 9, 0, 0, 0, zone))})
	if err != nil {
		t.Fatal(err)
	}
	two, err := New("p", time.UTC, Entry{UID: "2", Start: At(time.Date(2026, 1, 1, 9, 0, 0, 0, zone))})
	if err != nil {
		t.Fatal(err)
	}
	both := Together("p", "Mine", time.UTC, one, two)
	if text := string(both.Encode()); both.Name() != "Mine" || len(both.Entries()) != 2 || strings.Count(text, "BEGIN:VTIMEZONE") != 1 {
		t.Errorf("together they are\n%s", text)
	}
	if parts := both.Apart(); len(parts) != 2 || strings.Count(string(parts[1].Encode()), "BEGIN:VTIMEZONE") != 1 {
		t.Errorf("apart again they are %d", len(parts))
	}
}
