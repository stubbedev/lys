package ical

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func editedAt() time.Time { return time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC) }

// standup is every working week's Tuesday and Thursday at 10 in Copenhagen,
// from 2 June 2026, ten times; not on the 9th; on the 11th at 12 instead, for
// "moved"; and on the 16th for "renamed".
func standup() []string {
	return []string{
		event("UID:s", "SEQUENCE:4", "DTSTAMP:20260101T000000Z", "SUMMARY;LANGUAGE=en:a", "LOCATION:here", "X-KEEP;P=1:yes", "DTSTART;TZID=Europe/Copenhagen:20260602T100000", "DTEND;TZID=Europe/Copenhagen:20260602T110000",
			"RRULE:FREQ=WEEKLY;BYDAY=TU,TH;COUNT=10", "EXDATE;TZID=Europe/Copenhagen:20260609T100000", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT5M", "X-ALARM:1", "END:VALARM"),
		event("UID:s", "SEQUENCE:4", "SUMMARY:moved", "LOCATION:here", "RECURRENCE-ID;TZID=Europe/Copenhagen:20260611T100000", "DTSTART;TZID=Europe/Copenhagen:20260611T120000", "DTEND;TZID=Europe/Copenhagen:20260611T130000"),
		event("UID:s", "SEQUENCE:4", "SUMMARY:renamed", "LOCATION:here", "RECURRENCE-ID;TZID=Europe/Copenhagen:20260616T100000", "DTSTART;TZID=Europe/Copenhagen:20260616T100000", "DTEND;TZID=Europe/Copenhagen:20260616T110000"),
		event("UID:other", "SUMMARY:other", "DTSTART:20260501T100000Z"),
	}
}

// brief are the calendar's occurrences but the other event's, by their start
// and summary.
func brief(c *Calendar) string {
	if c == nil {
		return "nothing"
	}
	var out []string
	for _, s := range c.Series() {
		if s.UID == "other" {
			continue
		}
		for o := range s.Occurrences(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)) {
			at := o.Start.Time
			text := at.Format("0102T15")
			if o.Start.Kind == Day {
				text = at.Format("0102")
			}
			text += o.Entry.Summary
			if length := o.End.Time.Sub(at); length != time.Hour {
				text += "+" + strconv.Itoa(int(length.Hours()))
			}
			out = append(out, text)
		}
	}
	return strings.Join(out, " ")
}

// shownAt is the time of uid's series on the day, a month and a day, that its
// rule has it.
func shownAt(t *testing.T, c *Calendar, uid, day string) Occurrence {
	t.Helper()
	for _, s := range c.Series() {
		if s.UID != uid {
			continue
		}
		for o := range s.Occurrences(time.Time{}, time.Time{}) {
			if o.ID.Time.Format("0102") == day {
				return o
			}
		}
	}
	t.Fatalf("no time of %s on %s", uid, day)
	return Occurrence{}
}

func TestAChangeIsOfATimeThoseAfterItOrAll(t *testing.T) {
	copenhagen, newYork := location(t, "Europe/Copenhagen"), location(t, "America/New_York")
	const was = "0602T10a 0604T10a 0611T12moved 0616T10renamed 0618T10a 0623T10a 0625T10a 0630T10a 0702T10a"
	rename := func(e *Entry) { e.Summary = "b" }
	hours := func(n int) func(*Entry) {
		return func(e *Entry) {
			e.Start.Time, e.End.Time = e.Start.Time.Add(time.Duration(n)*time.Hour), e.End.Time.Add(time.Duration(n)*time.Hour)
		}
	}
	for _, c := range []struct {
		name, day   string
		scope       Scope
		change      func(*Entry)
		want, later string
	}{
		{"nothing", "0604", All, func(*Entry) {}, was, ""},
		{"nothing of one", "0604", This, func(*Entry) {}, was, ""},
		{"one renamed", "0604", This, rename, strings.Replace(was, "0604T10a", "0604T10b", 1), ""},
		{"one moved", "0604", This, hours(3), strings.Replace(was, "0604T10a", "0604T13a", 1), ""},
		{"one that has an entry of its own moved again", "0611", This, hours(3), strings.Replace(was, "0611T12", "0611T15", 1), ""},
		{"one made longer", "0702", This, func(e *Entry) { e.End.Time = e.End.Time.Add(time.Hour) }, was + "+2", ""},
		{"later renamed", "0618", ThisAndLater, rename, "0602T10a 0604T10a 0611T12moved 0616T10renamed", "0618T10b 0623T10b 0625T10b 0630T10b 0702T10b"},
		{"later moved, the times that have entries of their own among them", "0604", ThisAndLater, hours(2), "0602T10a", "0604T12a 0611T12moved 0616T12renamed 0618T12a 0623T12a 0625T12a 0630T12a 0702T12a"},
		{"later moved a day", "0618", ThisAndLater, hours(24), "0602T10a 0604T10a 0611T12moved 0616T10renamed", "0619T10a 0624T10a 0626T10a 0701T10a 0703T10a"},
		{"later from one with an entry of its own", "0611", ThisAndLater, rename, "0602T10a 0604T10a", "0611T12b 0616T10renamed 0618T10b 0623T10b 0625T10b 0630T10b 0702T10b"},
		{"later from the first is all", "0602", ThisAndLater, rename, strings.ReplaceAll(was, "0a", "0b"), ""},
		{"later never again", "0618", ThisAndLater, func(e *Entry) { e.Rule = nil }, "0602T10a 0604T10a 0611T12moved 0616T10renamed", "0618T10a"},
		{"later each week", "0618", ThisAndLater, func(e *Entry) { r := Repeat(Weekly); r.Count = 2; e.Rule = &r }, "0602T10a 0604T10a 0611T12moved 0616T10renamed", "0618T10a 0625T10a"},
		{"all renamed", "0618", All, rename, strings.ReplaceAll(was, "0a", "0b"), ""},
		{"all moved", "0618", All, hours(1), "0602T11a 0604T11a 0611T12moved 0616T11renamed 0618T11a 0623T11a 0625T11a 0630T11a 0702T11a", ""},
		{"all moved over midnight", "0618", All, hours(20), "0603T06a 0605T06a 0611T12moved 0617T06renamed 0619T06a 0624T06a 0626T06a 0701T06a 0703T06a", ""},
		{"all as one moved before", "0611", All, hours(1), "0602T11a 0604T11a 0611T13moved 0616T11renamed 0618T11a 0623T11a 0625T11a 0630T11a 0702T11a", ""},
		{
			"all to days", "0618", All, func(e *Entry) { e.Start, e.End = DayOf(e.Start.Time), DayOf(e.Start.Time.AddDate(0, 0, 1)) },
			"0602a+24 0604a+24 0611T12moved 0616renamed+24 0618a+24 0623a+24 0625a+24 0630a+24 0702a+24", "",
		},
		{"all to the same clock elsewhere", "0618", All, func(e *Entry) {
			e.Start, e.End = At(time.Date(2026, 6, 18, 10, 0, 0, 0, newYork)), At(time.Date(2026, 6, 18, 11, 0, 0, 0, newYork))
		}, was, ""},
		{
			"all to the same instant elsewhere", "0618", All, func(e *Entry) { e.Start, e.End = At(e.Start.Time.In(newYork)), At(e.End.Time.In(newYork)) },
			"0602T04a 0604T04a 0611T12moved 0616T04renamed 0618T04a 0623T04a 0625T04a 0630T04a 0702T04a", "",
		},
		{
			"all on other days of the week", "0604", All, func(e *Entry) {
				r := Repeat(Weekly)
				r.Count = 3
				r.ByDay = []WeekdayNum{{Day: time.Tuesday}}
				e.Rule = &r
			},
			"0602T10a 0616T10renamed", "",
		},
	} {
		cal := read(t, copenhagen, standup()...)
		before := string(cal.Encode())
		o := shownAt(t, cal, "s", c.day)
		to := o.Shown()
		c.change(&to)
		got, err := cal.Change(Edit{UID: "s", ID: o.ID, Scope: c.scope, Now: editedAt(), NewUID: "new"}, to)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		later := ""
		if got.Later != nil {
			later = brief(got.Later)
			for _, e := range got.Later.Entries() {
				if e.UID != "new" || e.Sequence != 0 || !e.Stamp.Equal(editedAt()) || e.Err != nil {
					t.Errorf("%s: the later ones are %+v", c.name, e)
				}
			}
			if !strings.Contains(string(got.Later.Encode()), "X-KEEP;P=1:yes") {
				t.Errorf("%s: the later ones lost what they had", c.name)
			}
		}
		if brief(got.Calendar) != c.want || later != c.later {
			t.Errorf("%s:\n got %s\nwant %s\nlater %s\n want %s\n%s", c.name, brief(got.Calendar), c.want, later, c.later, got.Calendar.Encode())
		}
		if string(cal.Encode()) != before {
			t.Errorf("%s: changed the calendar it is of", c.name)
		}
		text := string(got.Calendar.Encode())
		for _, kept := range []string{"X-KEEP;P=1:yes", "X-ALARM:1", "UID:other"} {
			if !strings.Contains(text, kept) {
				t.Errorf("%s: lost %s", c.name, kept)
			}
		}
		if again, err := Read(got.Calendar.Encode(), copenhagen); err != nil || brief(again) != c.want {
			t.Errorf("%s: read again it is %s, %v", c.name, brief(again), err)
		}
	}
}

func TestAChangeStampsWhatChangedAndCountsWhatIsAtAnotherTime(t *testing.T) {
	for _, c := range []struct {
		name     string
		scope    Scope
		change   func(*Entry)
		sequence []int
		stamped  []bool
	}{
		{"nothing", All, func(*Entry) {}, []int{4, 4, 4}, []bool{false, false, false}},
		{"a word", All, func(e *Entry) { e.Location = "there" }, []int{4, 4, 4}, []bool{true, true, true}},
		{"a time", All, func(e *Entry) { e.End.Time = e.End.Time.Add(time.Hour) }, []int{5, 4, 5}, []bool{true, false, true}},
		{"one's word", This, func(e *Entry) { e.Summary = "x" }, []int{4, 4, 4, 4}, []bool{false, false, false, true}},
		{"one's time", This, func(e *Entry) { e.End.Time = e.End.Time.Add(time.Hour) }, []int{4, 4, 4, 5}, []bool{false, false, false, true}},
	} {
		cal := read(t, time.UTC, standup()[:3]...)
		o := shownAt(t, cal, "s", "0604")
		to := o.Shown()
		c.change(&to)
		got, err := cal.Change(Edit{UID: "s", ID: o.ID, Scope: c.scope, Now: editedAt()}, to)
		if err != nil {
			t.Fatal(err)
		}
		var sequence []int
		var stamped []bool
		for _, e := range got.Calendar.Entries() {
			sequence, stamped = append(sequence, e.Sequence), append(stamped, e.Stamp.Equal(editedAt()) && e.Modified.Equal(editedAt()))
		}
		if !slices.Equal(sequence, c.sequence) || !slices.Equal(stamped, c.stamped) {
			t.Errorf("%s: sequences %v, stamped %v; want %v, %v", c.name, sequence, stamped, c.sequence, c.stamped)
		}
	}
}

func TestADeletionIsOfATimeThoseAfterItOrAll(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	for _, c := range []struct {
		name  string
		lines []string
		day   string
		scope Scope
		want  string
	}{
		{"one", standup(), "0604", This, "0602T10a 0611T12moved 0616T10renamed 0618T10a 0623T10a 0625T10a 0630T10a 0702T10a"},
		{"one that has an entry of its own", standup(), "0611", This, "0602T10a 0604T10a 0616T10renamed 0618T10a 0623T10a 0625T10a 0630T10a 0702T10a"},
		{"later", standup(), "0616", ThisAndLater, "0602T10a 0604T10a 0611T12moved"},
		{"later than the first", standup(), "0602", ThisAndLater, ""},
		{"all", standup(), "0616", All, ""},
		{"all there is", standup()[:1], "0616", All, "nothing"},
		{"the only time", []string{event("UID:s", "DTSTART:20260602T100000Z")}, "0602", This, "nothing"},
		{"the last of its times", []string{event("UID:s", "DTSTART:20260602T100000Z", "RRULE:FREQ=DAILY;COUNT=2", "EXDATE:20260603T100000Z")}, "0602", This, "nothing"},
		{"a date besides", []string{event("UID:s", "DTSTART:20260602T100000Z", "DTEND:20260602T110000Z", "RDATE:20260603T110000Z,20260604T110000Z")}, "0603", This, "0602T10 0604T11"},
		{"later dates", []string{event("UID:s", "DTSTART:20260602T100000Z", "DTEND:20260602T110000Z", "RDATE:20260603T110000Z,20260604T110000Z")}, "0603", ThisAndLater, "0602T10"},
		{"later days", []string{event("UID:s", "DTSTART;VALUE=DATE:20260602", "RRULE:FREQ=DAILY;UNTIL=20260610")}, "0604", ThisAndLater, "0602+24 0603+24"},
		{"one of an invitation to some times", []string{event("UID:s", "RECURRENCE-ID:20260602T100000Z", "DTSTART:20260602T100000Z", "DTEND:20260602T110000Z"), event("UID:s", "RECURRENCE-ID:20260603T100000Z", "DTSTART:20260603T100000Z", "DTEND:20260603T110000Z")}, "0602", This, "0603T10"},
	} {
		cal := read(t, copenhagen, c.lines...)
		got, err := cal.Delete(Edit{UID: "s", ID: shownAt(t, cal, "s", c.day).ID, Scope: c.scope, Now: editedAt()})
		if err != nil || got.Later != nil || brief(got.Calendar) != c.want {
			t.Errorf("%s:\n got %s, %v\nwant %s", c.name, brief(got.Calendar), err, c.want)
		}
	}
}

func TestAnEditOfWhatIsNotThereIsRefused(t *testing.T) {
	cal := read(t, time.UTC, standup()...)
	first := shownAt(t, cal, "s", "0602")
	for name, at := range map[string]Edit{
		"no such series":  {UID: "x", ID: first.ID},
		"no such time":    {UID: "s", ID: At(first.ID.Time.Add(time.Hour))},
		"a time left out": {UID: "s", ID: At(first.ID.Time.AddDate(0, 0, 7))},
		"past the last":   {UID: "s", ID: At(first.ID.Time.AddDate(1, 0, 1))},
	} {
		if _, err := cal.Delete(at); !errors.Is(err, ErrNoOccurrence) {
			t.Errorf("%s deleted: %v", name, err)
		}
		if _, err := cal.Change(at, first.Shown()); !errors.Is(err, ErrNoOccurrence) {
			t.Errorf("%s changed: %v", name, err)
		}
	}
	to := first.Shown()
	to.Rule = nil
	if _, err := cal.Change(Edit{UID: "s", ID: first.ID}, to); !errors.Is(err, ErrScope) {
		t.Errorf("one time repeats by itself: %v", err)
	}
	to = shownAt(t, cal, "s", "0604").Shown()
	if _, err := cal.Change(Edit{UID: "s", ID: to.Start, Scope: ThisAndLater}, to); !errors.Is(err, ErrEntry) {
		t.Errorf("a series parted without a UID: %v", err)
	}
	to.End = At(to.Start.Time.Add(-time.Hour))
	if _, err := cal.Change(Edit{UID: "s", ID: to.Start, Scope: All}, to); !errors.Is(err, ErrEntry) {
		t.Errorf("an end before the start: %v", err)
	}
}

func TestARulesDaysFollowItsStart(t *testing.T) {
	for _, c := range []struct{ rule, from, to, want string }{
		{"FREQ=WEEKLY;BYDAY=MO,SA", "20260601", "20260603", "FREQ=WEEKLY;BYDAY=WE,MO"},
		{"FREQ=WEEKLY;BYDAY=MO", "20260601", "20260531", "FREQ=WEEKLY;BYDAY=SU"},
		{"FREQ=MONTHLY;BYMONTHDAY=1", "20260601", "20260605", "FREQ=MONTHLY;BYMONTHDAY=5"},
		{"FREQ=MONTHLY;BYMONTHDAY=1,15", "20260601", "20260605", "FREQ=MONTHLY;BYMONTHDAY=1,15"},
		{"FREQ=MONTHLY;BYDAY=1MO", "20260601", "20260609", "FREQ=MONTHLY;BYDAY=2TU"},
		{"FREQ=MONTHLY;BYDAY=-1TU", "20260630", "20260622", "FREQ=MONTHLY;BYDAY=-2MO"},
		{"FREQ=YEARLY;BYMONTH=6;BYMONTHDAY=1", "20260601", "20260702", "FREQ=YEARLY;BYMONTH=7;BYMONTHDAY=2"},
		{"FREQ=YEARLY;BYDAY=1TH", "20260101", "20260109", "FREQ=YEARLY;BYDAY=2FR"},
		{"FREQ=DAILY", "20260601", "20260603", "FREQ=DAILY"},
	} {
		r, err := ParseRule(c.rule, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		from, _ := time.Parse(dayLayout, c.from)
		to, _ := time.Parse(dayLayout, c.to)
		if got := r.moved(from, to).String(); got != c.want || r.String() != c.rule {
			t.Errorf("%s from %s to %s is %s, want %s", c.rule, c.from, c.to, got, c.want)
		}
	}
}
