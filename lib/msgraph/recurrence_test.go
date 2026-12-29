package msgraph

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/ical"
)

// A rule that Microsoft can be told comes back as one that is told the same,
// and that is at the same times.
func FuzzARuleComesBack(f *testing.F) {
	for _, rule := range []string{
		"FREQ=DAILY", "FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR", "FREQ=WEEKLY;INTERVAL=2;BYDAY=SU,MO;WKST=SU", "FREQ=MONTHLY;BYMONTHDAY=31", "FREQ=MONTHLY;BYDAY=-1FR",
		"FREQ=MONTHLY;BYDAY=MO,TU,WE;BYSETPOS=2;COUNT=9", "FREQ=YEARLY;UNTIL=20300101T000000Z", "FREQ=YEARLY;BYMONTH=3;BYDAY=2SU", "FREQ=HOURLY",
	} {
		f.Add(rule, int64(1_798_000_000), false)
		f.Add(rule, int64(1_798_000_000), true)
	}
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		f.Fatal(err)
	}
	z := newZones(loc)
	f.Fuzz(func(t *testing.T, text string, start int64, day bool) {
		at := time.Unix(start%(1<<32), 0).In(loc)
		first := ical.At(at)
		if day {
			first = ical.DayOf(at)
		}
		rule, err := ical.ParseRule(text, loc)
		if err != nil || rule.Interval > 1000 || rule.Count > 1000 {
			return
		}
		e := ical.Entry{UID: "u", Start: first, Rule: &rule}
		told, err := z.recurrenceOf(e)
		if err != nil {
			return
		}
		back, err := told.rule(first)
		if err != nil {
			t.Fatalf("%s is told as %+v, which does not read: %v", text, *told, err)
		}
		again, err := z.recurrenceOf(ical.Entry{UID: "u", Start: first, Rule: &back})
		if err != nil || !again.equal(*told) {
			t.Fatalf("%s is told as %+v, and as %+v once read, %v", text, *told, again, err)
		}
		if was, now := times(t, e, loc), times(t, ical.Entry{UID: "u", Start: first, Rule: &back}, loc); !same(was, now) {
			t.Fatalf("%s from %v is at %v, and as %s at %v", text, first.Time, was, back, now)
		}
	})
}

// times are the first times of e.
func times(t *testing.T, e ical.Entry, reader *time.Location) []time.Time {
	t.Helper()
	cal, err := ical.New("test", reader, e)
	if err != nil {
		return nil
	}
	var out []time.Time
	for _, s := range cal.Series() {
		for o := range s.Occurrences(e.Start.Time.AddDate(0, 0, -2), e.Start.Time.AddDate(12, 0, 0)) {
			if out = append(out, o.Start.In(reader)); len(out) == 30 {
				return out
			}
		}
	}
	return out
}

func same(a, b []time.Time) bool {
	if a == nil || b == nil {
		return true
	}
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !a[i].Equal(b[i]) {
			return false
		}
	}
	return true
}

func TestAZoneGoesByTheNameWindowsHasForIt(t *testing.T) {
	z := newZones(time.UTC)
	for location, want := range map[string]string{
		"UTC": "UTC", "Europe/Berlin": "W. Europe Standard Time", "Europe/Copenhagen": "W. Europe Standard Time", "Asia/Kolkata": "India Standard Time",
		"America/New_York": "Eastern Standard Time", "Antarctica/Troll": "",
	} {
		loc, err := time.LoadLocation(location)
		if err != nil {
			t.Fatal(err)
		}
		got, err := z.windows(loc)
		if err != nil || got.name != want {
			t.Errorf("%s is %q, %v; want %q", location, got.name, err, want)
		}
	}
	for _, w := range windowsZones {
		if _, err := time.LoadLocation(w.location); err != nil {
			t.Errorf("%s: %v", w.name, err)
		}
	}
	for _, name := range []string{"", "tzone://Microsoft/Custom", "Local", "Customized Time Zone"} {
		if loc, err := z.location(name, ical.Moment{}); loc != nil || err != nil {
			t.Errorf("%q is %v, %v", name, loc, err)
		}
	}
}
