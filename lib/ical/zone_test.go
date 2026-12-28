package ical

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
)

func zoneLines(id string, observances ...string) string {
	return "BEGIN:VTIMEZONE\r\nTZID:" + id + "\r\n" + strings.Join(observances, "\r\n") + "\r\nEND:VTIMEZONE"
}

func observed(name, start, from, to string, more ...string) string {
	return strings.Join(slices.Concat([]string{"BEGIN:" + name, "DTSTART:" + start, "TZOFFSETFROM:" + from, "TZOFFSETTO:" + to}, more, []string{"END:" + name}), "\r\n")
}

// The zone a calendar defines is used before the tz database's of its name.
func TestAZoneIsAsItsCalendarDefinesIt(t *testing.T) {
	standard := observed("STANDARD", "16010101T030000", "+0200", "+0100", "RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10")
	summer := func(rule string) string {
		return observed("DAYLIGHT", "19700329T020000", "+0100", "+0200", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU"+rule)
	}
	for _, c := range []struct {
		name, zone string
		want       map[string]string
	}{
		{"summer time for ever", zoneLines("Europe/Copenhagen", standard, summer("")), map[string]string{
			"20260701T090000": "0700", "20260101T090000": "0800", "20991201T090000": "0800", "20990701T090000": "0700", "19500701T090000": "0800",
			"20260329T013000": "0030", "20260329T033000": "0130", "20261025T013000": "2330", "20261025T033000": "0230",
		}},
		{"summer time until 2020", zoneLines("Europe/Copenhagen", standard, summer(";UNTIL=20200101T000000Z")), map[string]string{"20190701T090000": "0700", "20260701T090000": "0800"}},
		{"summer time until 2030", zoneLines("Europe/Copenhagen", standard, summer(";UNTIL=20300101")), map[string]string{"20260701T090000": "0700", "20300701T090000": "0800"}},
		{"a rule no POSIX zone has", zoneLines("Europe/Copenhagen", standard, observed("DAYLIGHT", "19700401T020000", "+0100", "+0300", "RRULE:FREQ=YEARLY;BYMONTH=4;BYMONTHDAY=1")), map[string]string{"20260401T040000": "0100", "20260331T090000": "0800", "20990701T090000": "0600"}},
		{"by its dates", zoneLines("Europe/Copenhagen", observed("STANDARD", "20250101T000000", "+0000", "-0330"), observed("DAYLIGHT", "20260601T000000", "-0330", "+054521", "RDATE:20270601T000000,20280601T000000")), map[string]string{
			"20260501T090000": "1230", "20270701T120000": "0614", "20241201T090000": "0900",
		}},
		{"with an end that does not read, the tz database's", zoneLines("Europe/Copenhagen", observed("DAYLIGHT", "19700329T020000", "+0100", "+0900", "RRULE:FREQ=YEARLY;UNTIL=someday")), map[string]string{"20260701T090000": "0700"}},
		{"changing by the second, the tz database's", zoneLines("Europe/Copenhagen", observed("DAYLIGHT", "19700329T020000", "+0100", "+0900", "RRULE:FREQ=SECONDLY")), map[string]string{"20260701T090000": "0700"}},
		{"with no observance, the tz database's", zoneLines("Europe/Copenhagen"), map[string]string{"20260701T090000": "0700"}},
		{"a name of its own", zoneLines("Mine", standard), map[string]string{"20260701T090000": "0800"}},
	} {
		id, _, _ := strings.Cut(strings.SplitN(c.zone, "TZID:", 2)[1], "\r\n")
		for local, utc := range c.want {
			e := read(t, time.UTC, c.zone, event("UID:1", "DTSTART;TZID="+id+":"+local)).Events()[0]
			if got := e.Start.Time.UTC().Format("1504"); got != utc || e.Err != nil {
				t.Errorf("%s: %s is %s in UTC, %v; want %s", c.name, local, got, e.Err, utc)
			}
		}
	}
}

// A zone is defined so that every calendar that reads it has the times it had.
func TestADefinedZoneKeepsTheTimesOfTheZone(t *testing.T) {
	for _, name := range []string{
		"Europe/Copenhagen", "America/New_York", "America/Sao_Paulo", "Asia/Kolkata", "Asia/Jerusalem", "Australia/Lord_Howe", "Europe/Dublin", "Africa/Casablanca", "Pacific/Auckland", "Asia/Tehran", "Etc/GMT-3",
	} {
		zone := location(t, name)
		first := time.Date(2004, time.May, 4, 9, 0, 0, 0, zone)
		def := defineZone(zone, first)
		root, faults, err := contentline.Parse(def.Encode())
		if err != nil || len(faults) != 0 {
			t.Fatal(name, faults, err)
		}
		again, err := readZone(root.Kids[0])
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, def.Encode())
		}
		for at := first; at.Before(first.AddDate(definedYears-1, 0, 0)); at = at.Add(31 * time.Hour) {
			_, want := at.Zone()
			if _, got := at.In(again).Zone(); got != want {
				t.Errorf("%s: %s is %d seconds from UTC, want %d\n%s", name, at, got, want, def.Encode())
				break
			}
		}
		if n := strings.Count(string(def.Encode()), "\r\n"); n > 120 {
			t.Errorf("%s is defined in %d lines", name, n)
		}
	}
	if def := string(defineZone(location(t, "Europe/Copenhagen"), time.Date(2026, 5, 4, 0, 0, 0, 0, time.UTC)).Encode()); strings.Count(def, "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU") != 1 || strings.Count(def, "BEGIN:") != 3 {
		t.Errorf("summer time by a rule is\n%s", def)
	}
}

func TestACalendarDefinesTheZonesItsEntriesAreIn(t *testing.T) {
	newYork := location(t, "America/New_York")
	at := time.Date(2026, 6, 1, 9, 0, 0, 0, newYork)
	c, err := New("p", time.UTC, Entry{UID: "1", Start: At(at), End: At(at.Add(time.Hour).In(time.FixedZone("Ship", 5400)))})
	if err != nil {
		t.Fatal(err)
	}
	text := string(c.Encode())
	for _, want := range []string{"BEGIN:VTIMEZONE\r\nTZID:America/New_York\r\n", "BEGIN:VTIMEZONE\r\nTZID:Ship\r\n", "DTSTART;TZID=America/New_York:20260601T090000\r\n", "DTEND;TZID=Ship:20260601T153000\r\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if e := c.Events()[0]; e.Err != nil || !e.End.Time.Equal(at.Add(time.Hour)) {
		t.Errorf("%+v", e)
	}
	if utc, err := New("p", time.UTC, Entry{UID: "1", Start: At(at.UTC())}); err != nil || strings.Contains(string(utc.Encode()), "VTIMEZONE") {
		t.Errorf("a calendar in UTC: %s %v", utc.Encode(), err)
	}
}
