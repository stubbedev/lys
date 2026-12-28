package ical

import (
	"errors"
	"iter"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/testbuild"
)

func location(t testing.TB, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// told are the first n times of a rule from start, all of them for one that
// ends sooner.
func told(t *testing.T, rule, start string, zone *time.Location, n int) []string {
	t.Helper()
	r, err := ParseRule(rule, zone)
	if err != nil {
		t.Fatalf("%s: %v", rule, err)
	}
	at, err := time.ParseInLocation(contentline.DateTimeLayout, start, zone)
	if err != nil {
		t.Fatal(err)
	}
	s := &Series{reader: zone, base: &Entry{Start: At(at), Rule: &r}}
	s.settle()
	next, stop := iter.Pull(s.Occurrences(time.Time{}, time.Time{}))
	defer stop()
	var out []string
	for range n {
		o, ok := next()
		if !ok {
			break
		}
		out = append(out, o.Start.Time.Format(contentline.DateTimeLayout))
	}
	return out
}

// days are times at nine of the days of each "yyyymm: dd dd", and moments the
// "hhmm"s of a day.
func days(months ...string) []string {
	var out []string
	for _, m := range months {
		month, list, _ := strings.Cut(m, ":")
		for d := range strings.FieldsSeq(list) {
			out = append(out, month+d+"T090000")
		}
	}
	return out
}

func moments(day string, times ...string) []string {
	out := make([]string, len(times))
	for i, t := range times {
		out[i] = day + "T" + t + "00"
	}
	return out
}

func span(first, last int) string {
	var b strings.Builder
	for d := first; d <= last; d++ {
		b.WriteByte(' ')
		b.WriteByte(byte('0' + d/10))
		b.WriteByte(byte('0' + d%10))
	}
	return b.String()
}

// The examples of RFC 5545, section 3.8.5.3, in New York. An endless one is
// checked by the times the RFC lists; its "first weekday" and "day of the
// year" ones begin where it says.
func TestTheRecurrenceExamplesOfTheRFC(t *testing.T) {
	newYork := location(t, "America/New_York")
	const sep2 = "19970902T090000"
	everyTwenty := func(day string) []string {
		var out []string
		for h := 9; h < 17; h++ {
			for _, m := range []string{"00", "20", "40"} {
				out = append(out, day+"T"+time.Date(0, 1, 1, h, 0, 0, 0, time.UTC).Format("15")+m+"00")
			}
		}
		return out
	}
	january := []string{}
	for _, y := range []string{"199801", "199901", "200001"} {
		january = append(january, y+":"+span(1, 31))
	}
	for _, c := range []struct {
		name, start, rule string
		want              []string
		ends              bool
	}{
		{"daily for 10 occurrences", sep2, "FREQ=DAILY;COUNT=10", days("199709:" + span(2, 11)), true},
		{"daily until December 24, 1997", sep2, "FREQ=DAILY;UNTIL=19971224T000000Z", days("199709:"+span(2, 30), "199710:"+span(1, 31), "199711:"+span(1, 30), "199712:"+span(1, 23)), true},
		{"every other day", sep2, "FREQ=DAILY;INTERVAL=2", days("199709: 02 04 06 08 10 12 14 16 18 20 22 24 26 28 30", "199710: 02 04 06"), false},
		{"every 10 days, 5 occurrences", sep2, "FREQ=DAILY;INTERVAL=10;COUNT=5", days("199709: 02 12 22", "199710: 02 12"), true},
		{"every day in January, for 3 years, by year", "19980101T090000", "FREQ=YEARLY;UNTIL=20000131T140000Z;BYMONTH=1;BYDAY=SU,MO,TU,WE,TH,FR,SA", days(january...), true},
		{"every day in January, for 3 years, by day", "19980101T090000", "FREQ=DAILY;UNTIL=20000131T140000Z;BYMONTH=1", days(january...), true},
		{"weekly for 10 occurrences", sep2, "FREQ=WEEKLY;COUNT=10", days("199709: 02 09 16 23 30", "199710: 07 14 21 28", "199711: 04"), true},
		{"weekly until December 24, 1997", sep2, "FREQ=WEEKLY;UNTIL=19971224T000000Z", days("199709: 02 09 16 23 30", "199710: 07 14 21 28", "199711: 04 11 18 25", "199712: 02 09 16 23"), true},
		{"every other week", sep2, "FREQ=WEEKLY;INTERVAL=2;WKST=SU", days("199709: 02 16 30", "199710: 14 28", "199711: 11 25", "199712: 09 23", "199801: 06 20", "199802: 03 17"), false},
		{"weekly on Tuesday and Thursday for five weeks, until", sep2, "FREQ=WEEKLY;UNTIL=19971007T000000Z;WKST=SU;BYDAY=TU,TH", days("199709: 02 04 09 11 16 18 23 25 30", "199710: 02"), true},
		{"weekly on Tuesday and Thursday for five weeks, count", sep2, "FREQ=WEEKLY;COUNT=10;WKST=SU;BYDAY=TU,TH", days("199709: 02 04 09 11 16 18 23 25 30", "199710: 02"), true},
		{"every other week on Monday, Wednesday and Friday", "19970901T090000", "FREQ=WEEKLY;INTERVAL=2;UNTIL=19971224T000000Z;WKST=SU;BYDAY=MO,WE,FR", days("199709: 01 03 05 15 17 19 29", "199710: 01 03 13 15 17 27 29 31", "199711: 10 12 14 24 26 28", "199712: 08 10 12 22"), true},
		{"every other week on Tuesday and Thursday, for 8 occurrences", sep2, "FREQ=WEEKLY;INTERVAL=2;COUNT=8;WKST=SU;BYDAY=TU,TH", days("199709: 02 04 16 18 30", "199710: 02 14 16"), true},
		{"monthly on the first Friday for 10 occurrences", "19970905T090000", "FREQ=MONTHLY;COUNT=10;BYDAY=1FR", days("199709: 05", "199710: 03", "199711: 07", "199712: 05", "199801: 02", "199802: 06", "199803: 06", "199804: 03", "199805: 01", "199806: 05"), true},
		{"monthly on the first Friday until December 24, 1997", "19970905T090000", "FREQ=MONTHLY;UNTIL=19971224T000000Z;BYDAY=1FR", days("199709: 05", "199710: 03", "199711: 07", "199712: 05"), true},
		{"every other month on the first and last Sunday", "19970907T090000", "FREQ=MONTHLY;INTERVAL=2;COUNT=10;BYDAY=1SU,-1SU", days("199709: 07 28", "199711: 02 30", "199801: 04 25", "199803: 01 29", "199805: 03 31"), true},
		{"monthly on the second-to-last Monday for 6 months", "19970922T090000", "FREQ=MONTHLY;COUNT=6;BYDAY=-2MO", days("199709: 22", "199710: 20", "199711: 17", "199712: 22", "199801: 19", "199802: 16"), true},
		{"monthly on the third-to-the-last day", "19970928T090000", "FREQ=MONTHLY;BYMONTHDAY=-3", days("199709: 28", "199710: 29", "199711: 28", "199712: 29", "199801: 29", "199802: 26"), false},
		{"monthly on the 2nd and 15th", sep2, "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=2,15", days("199709: 02 15", "199710: 02 15", "199711: 02 15", "199712: 02 15", "199801: 02 15"), true},
		{"monthly on the first and last day", "19970930T090000", "FREQ=MONTHLY;COUNT=10;BYMONTHDAY=1,-1", days("199709: 30", "199710: 01 31", "199711: 01 30", "199712: 01 31", "199801: 01 31", "199802: 01"), true},
		{"every 18 months on the 10th thru 15th", "19970910T090000", "FREQ=MONTHLY;INTERVAL=18;COUNT=10;BYMONTHDAY=10,11,12,13,14,15", days("199709: 10 11 12 13 14 15", "199903: 10 11 12 13"), true},
		{"every Tuesday, every other month", sep2, "FREQ=MONTHLY;INTERVAL=2;BYDAY=TU", days("199709: 02 09 16 23 30", "199711: 04 11 18 25", "199801: 06 13 20 27", "199803: 03 10 17 24 31"), false},
		{"yearly in June and July", "19970610T090000", "FREQ=YEARLY;COUNT=10;BYMONTH=6,7", days("199706: 10", "199707: 10", "199806: 10", "199807: 10", "199906: 10", "199907: 10", "200006: 10", "200007: 10", "200106: 10", "200107: 10"), true},
		{"every other year in January, February and March", "19970310T090000", "FREQ=YEARLY;INTERVAL=2;COUNT=10;BYMONTH=1,2,3", days("199703: 10", "199901: 10", "199902: 10", "199903: 10", "200101: 10", "200102: 10", "200103: 10", "200301: 10", "200302: 10", "200303: 10"), true},
		{"every third year on the 1st, 100th and 200th day", "19970101T090000", "FREQ=YEARLY;INTERVAL=3;COUNT=10;BYYEARDAY=1,100,200", days("199701: 01", "199704: 10", "199707: 19", "200001: 01", "200004: 09", "200007: 18", "200301: 01", "200304: 10", "200307: 19", "200601: 01"), true},
		{"every 20th Monday of the year", "19970519T090000", "FREQ=YEARLY;BYDAY=20MO", days("199705: 19", "199805: 18", "199905: 17"), false},
		{"Monday of week number 20", "19970512T090000", "FREQ=YEARLY;BYWEEKNO=20;BYDAY=MO", days("199705: 12", "199805: 11", "199905: 17"), false},
		{"every Thursday in March", "19970313T090000", "FREQ=YEARLY;BYMONTH=3;BYDAY=TH", days("199703: 13 20 27", "199803: 05 12 19 26", "199903: 04 11 18 25"), false},
		{"every Thursday in June, July and August", "19970605T090000", "FREQ=YEARLY;BYDAY=TH;BYMONTH=6,7,8", days("199706: 05 12 19 26", "199707: 03 10 17 24 31", "199708: 07 14 21 28", "199806: 04 11 18 25", "199807: 02 09 16 23 30", "199808: 06 13 20 27"), false},
		{"every Friday the 13th, the first left in", sep2, "FREQ=MONTHLY;BYDAY=FR;BYMONTHDAY=13", days("199709: 02", "199802: 13", "199803: 13", "199811: 13", "199908: 13", "200010: 13"), false},
		{"the first Saturday that follows the first Sunday", "19970913T090000", "FREQ=MONTHLY;BYDAY=SA;BYMONTHDAY=7,8,9,10,11,12,13", days("199709: 13", "199710: 11", "199711: 08", "199712: 13", "199801: 10", "199802: 07", "199803: 07", "199804: 11", "199805: 09", "199806: 13"), false},
		{"U.S. Presidential Election Day", "19961105T090000", "FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8", days("199611: 05", "200011: 07", "200411: 02"), false},
		{"the third instance of Tuesday, Wednesday or Thursday", "19970904T090000", "FREQ=MONTHLY;COUNT=3;BYDAY=TU,WE,TH;BYSETPOS=3", days("199709: 04", "199710: 07", "199711: 06"), true},
		{"the second-to-last weekday of the month", "19970929T090000", "FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-2", days("199709: 29", "199710: 30", "199711: 27", "199712: 30", "199801: 29", "199802: 26", "199803: 30"), false},
		{"every 3 hours from 9 to 5 on a day", sep2, "FREQ=HOURLY;INTERVAL=3;UNTIL=19970902T210000Z", moments("19970902", "0900", "1200", "1500"), true},
		{"every 15 minutes for 6 occurrences", sep2, "FREQ=MINUTELY;INTERVAL=15;COUNT=6", moments("19970902", "0900", "0915", "0930", "0945", "1000", "1015"), true},
		{"every hour and a half for 4 occurrences", sep2, "FREQ=MINUTELY;INTERVAL=90;COUNT=4", moments("19970902", "0900", "1030", "1200", "1330"), true},
		{"every 20 minutes from 9 to 4:40, by day", sep2, "FREQ=DAILY;BYHOUR=9,10,11,12,13,14,15,16;BYMINUTE=0,20,40", append(everyTwenty("19970902"), everyTwenty("19970903")...), false},
		{"every 20 minutes from 9 to 4:40, by minute", sep2, "FREQ=MINUTELY;INTERVAL=20;BYHOUR=9,10,11,12,13,14,15,16", append(everyTwenty("19970902"), everyTwenty("19970903")...), false},
		{"weeks from Monday", "19970805T090000", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=MO", days("199708: 05 10 19 24"), true},
		{"weeks from Sunday", "19970805T090000", "FREQ=WEEKLY;INTERVAL=2;COUNT=4;BYDAY=TU,SU;WKST=SU", days("199708: 05 17 19 31"), true},
		{"an invalid date is left out", "20070115T090000", "FREQ=MONTHLY;BYMONTHDAY=15,30;COUNT=5", days("200701: 15 30", "200702: 15", "200703: 15 30"), true},
	} {
		n := len(c.want)
		if c.ends {
			n++
		}
		if got := told(t, c.rule, c.start, newYork, n); !slices.Equal(got, c.want) {
			t.Errorf("%s: %s\n got %q\nwant %q", c.name, c.rule, got, c.want)
		}
	}
}

func TestWhatElseARuleSays(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	for _, c := range []struct {
		name, start, rule string
		want              []string
	}{
		{"seconds by day", "20260101T090000", "FREQ=DAILY;BYSECOND=0,30,60;COUNT=4", []string{"20260101T090000", "20260101T090030", "20260101T090059", "20260102T090000"}},
		{"every 10 seconds of a minute of an hour", "20260101T090050", "FREQ=SECONDLY;INTERVAL=10;BYHOUR=9;BYMINUTE=0;COUNT=3", []string{"20260101T090050", "20260102T090000", "20260102T090010"}},
		{"by hour, one minute of it", "20260101T093000", "FREQ=HOURLY;BYMINUTE=15,45;BYSETPOS=-1;COUNT=3", []string{"20260101T093000", "20260101T094500", "20260101T104500"}},
		{"the last working day of a year", "20261231T090000", "FREQ=YEARLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=3", []string{"20261231T090000", "20271231T090000", "20281229T090000"}},
		{"a week of its number alone, on the start's weekday", "20260107T090000", "FREQ=YEARLY;BYWEEKNO=2,-1;COUNT=4", []string{"20260107T090000", "20261230T090000", "20270113T090000", "20271229T090000"}},
		{"the last day of the year", "20261231T090000", "FREQ=YEARLY;BYYEARDAY=-1;COUNT=2", []string{"20261231T090000", "20271231T090000"}},
		{"the 29th of February", "20240229T090000", "FREQ=YEARLY;COUNT=3", []string{"20240229T090000", "20280229T090000", "20320229T090000"}},
		{"a time the clock leaves out, and the day after", "20260328T023000", "FREQ=DAILY;COUNT=3", []string{"20260328T023000", "20260329T033000", "20260330T023000"}},
		{"hours over the clock going forward, none twice", "20260329T010000", "FREQ=HOURLY;COUNT=3", []string{"20260329T010000", "20260329T030000", "20260329T040000"}},
		{"an end on the start", "20260101T090000", "FREQ=DAILY;UNTIL=20260101T080000Z", []string{"20260101T090000"}},
		{"an end by the day", "20260101T090000", "FREQ=DAILY;UNTIL=20260102", []string{"20260101T090000", "20260102T090000"}},
		{"a day no month has", "20260130T090000", "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30", []string{"20260130T090000"}},
	} {
		if got := told(t, c.rule, c.start, copenhagen, len(c.want)+1); !slices.Equal(got[:min(len(got), len(c.want))], c.want) || strings.Contains(c.rule, "UNTIL") && len(got) > len(c.want) || strings.Contains(c.rule, "COUNT") && len(got) > len(c.want) {
			t.Errorf("%s: %s\n got %q\nwant %q", c.name, c.rule, got, c.want)
		}
	}
}

func TestARuleIsWrittenAsItReads(t *testing.T) {
	for in, want := range map[string]string{
		"FREQ=DAILY": "FREQ=DAILY",
		"freq=weekly;interval=1;wkst=mo;byday=we,mo":        "FREQ=WEEKLY;BYDAY=WE,MO",
		"FREQ=WEEKLY;WKST=SU;INTERVAL=2;":                   "FREQ=WEEKLY;INTERVAL=2;WKST=SU",
		"FREQ=MONTHLY;BYDAY=-1FR,+2MO;COUNT=3":              "FREQ=MONTHLY;BYDAY=-1FR,2MO;COUNT=3",
		"FREQ=YEARLY;UNTIL=20300101;BYMONTH=3,4":            "FREQ=YEARLY;BYMONTH=3,4;UNTIL=20300101",
		"FREQ=DAILY;UNTIL=20300101T100000":                  "FREQ=DAILY;UNTIL=20300101T100000",
		"FREQ=HOURLY;UNTIL=20300101T100000Z;BYMINUTE=1,2":   "FREQ=HOURLY;BYMINUTE=1,2;UNTIL=20300101T100000Z",
		"FREQ=YEARLY;BYWEEKNO=-1;BYYEARDAY=-366;BYHOUR=0,1": "FREQ=YEARLY;BYHOUR=0,1;BYYEARDAY=-366;BYWEEKNO=-1",
	} {
		r, err := ParseRule(in, time.UTC)
		if err != nil || r.String() != want {
			t.Errorf("%s is written %s, %v; want %s", in, r, err, want)
		}
	}
	for _, bad := range []string{
		"", "INTERVAL=2", "FREQ=FORTNIGHTLY", "FREQ=", "FREQ=DAILY;INTERVAL=0", "FREQ=DAILY;COUNT=0", "FREQ=DAILY;COUNT=2;UNTIL=20270101", "FREQ=DAILY;UNTIL=someday", "FREQ=DAILY;UNTIL=",
		"FREQ=WEEKLY;BYDAY=2MO", "FREQ=WEEKLY;BYDAY=XX", "FREQ=WEEKLY;BYDAY=", "FREQ=WEEKLY;BYDAY=M", "FREQ=MONTHLY;BYDAY=0MO", "FREQ=MONTHLY;BYDAY=54MO", "FREQ=YEARLY;BYWEEKNO=20;BYDAY=1MO",
		"FREQ=DAILY;BYHOUR=24", "FREQ=DAILY;BYHOUR=-1", "FREQ=MONTHLY;BYMONTHDAY=0", "FREQ=MONTHLY;BYMONTHDAY=32", "FREQ=YEARLY;BYMONTH=13", "FREQ=YEARLY;BYMONTH=x",
		"FREQ=WEEKLY;BYMONTHDAY=3", "FREQ=MONTHLY;BYWEEKNO=3", "FREQ=DAILY;BYYEARDAY=3", "FREQ=DAILY;BYSETPOS=1", "FREQ=DAILY;WKST=X", "FREQ=DAILY;RSCALE=CHINESE", "FREQ=DAILY;INTERVAL=9223372036854775807", "FREQ=SECONDLY;COUNT=2000000000", "FREQ=DAILY;BYHOUR=1,2;COUNT=2000000000", "FREQ=DAILY;BYSETPOS=oops;BYDAY=MO",
	} {
		if r, err := ParseRule(bad, time.UTC); !errors.Is(err, ErrRule) {
			t.Errorf("%s reads as %s, %v; want ErrRule", bad, r, err)
		}
	}
}

// A rule is told of from where it is asked for: the days and periods looked at
// are as many for one that began long ago as for one that began this year, and
// no more than its range has reason for.
func TestARuleThatBeganLongAgoIsNotWalkedFromItsStart(t *testing.T) {
	from := time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, 1, 0)
	for _, c := range []struct {
		rule       string
		times, max int
	}{
		{"FREQ=DAILY", 30, 90},
		{"FREQ=DAILY;COUNT=100000", 30, 90},
		{"FREQ=WEEKLY;BYDAY=MO,WE;COUNT=6000", 9, 80},
		{"FREQ=WEEKLY;INTERVAL=3", 1, 40},
		{"FREQ=MONTHLY;BYDAY=-1FR;COUNT=1000", 1, 220},
		{"FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", 1, 200},
		{"FREQ=YEARLY", 0, 30},
		{"FREQ=YEARLY;COUNT=200", 0, 40},
		{"FREQ=HOURLY;BYHOUR=9", 30, 200},
		{"FREQ=SECONDLY;BYMONTH=1;BYHOUR=9;BYMINUTE=0;BYSECOND=0", 0, 40},
		{"FREQ=SECONDLY;BYSETPOS=2;BYMONTH=11", 0, 10},
		{"FREQ=MINUTELY;INTERVAL=7;BYMONTH=2;BYMONTHDAY=30", 0, 40},
	} {
		r, err := ParseRule(c.rule, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		steps := map[int]int{}
		for _, year := range []int{1975, 2025} {
			// 1 January is a Wednesday in both years.
			start := At(time.Date(year, time.January, 1, 9, 0, 0, 0, time.UTC))
			s := &Series{reader: time.UTC, base: &Entry{Start: start, Rule: &r}}
			s.settle()
			w := s.walk(from, to)
			times := 0
			var none queue
			s.eachRuled(&w, &none, from, to, func(Occurrence) bool { times++; return true })
			steps[year] = w.steps
			if w.steps > c.max || times < c.times-1 || times > c.times+1 {
				t.Errorf("%s from %d: %d times in %d steps, want about %d in at most %d", c.rule, year, times, w.steps, c.times, c.max)
			}
		}
		if steps[1975] > 2*steps[2025]+10 {
			t.Errorf("%s: %d steps for one that began in 1975, %d for one of 2025", c.rule, steps[1975], steps[2025])
		}
	}
}

func TestARulesCountIsTheSameSoughtAsWalked(t *testing.T) {
	copenhagen := location(t, "Europe/Copenhagen")
	for _, rule := range []string{
		"FREQ=DAILY;INTERVAL=3;COUNT=500", "FREQ=WEEKLY;BYDAY=MO,WE,SU;COUNT=400", "FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,TU;WKST=SU;COUNT=300", "FREQ=MONTHLY;BYMONTHDAY=1,15,28;COUNT=100",
		"FREQ=MONTHLY;BYDAY=-2TH;COUNT=100", "FREQ=MONTHLY;COUNT=60", "FREQ=YEARLY;BYMONTH=3,8;COUNT=31", "FREQ=YEARLY;COUNT=12", "FREQ=MONTHLY;BYMONTHDAY=-1,-5;COUNT=77", "FREQ=DAILY;BYHOUR=2,3;COUNT=900",
	} {
		for _, start := range []Moment{At(time.Date(1999, 3, 17, 9, 0, 0, 0, copenhagen)), At(time.Date(2000, 1, 31, 23, 30, 0, 0, copenhagen)), DayOf(time.Date(1996, 2, 29, 0, 0, 0, 0, time.UTC))} {
			r, err := ParseRule(rule, copenhagen)
			if err != nil {
				t.Fatal(err)
			}
			p := newPlan(r, start)
			var walked []int64
			w := newWalk(p, lastWall)
			for at, ok := w.next(); ok; at, ok = w.next() {
				walked = append(walked, at)
			}
			if len(walked) != r.Count {
				t.Fatalf("%s from %s: %d times", rule, start.text(), len(walked))
			}
			for _, i := range []int{1, len(walked) / 2, len(walked) - 1} {
				sought := newWalk(p, lastWall)
				sought.seek(walked[i])
				var got []int64
				for at, ok := sought.next(); ok; at, ok = sought.next() {
					if at >= walked[i] {
						got = append(got, at)
					}
				}
				if !slices.Equal(got, walked[i:]) {
					t.Errorf("%s from %s: sought from its time %d it has %d more, walked %d", rule, start.text(), i, len(got), len(walked)-i)
				}
			}
		}
	}
}

func TestExpandingARuleAllocatesNothing(t *testing.T) {
	r := Repeat(Daily)
	s := &Series{reader: time.UTC, base: &Entry{Start: At(time.Date(1990, 1, 1, 9, 0, 0, 0, time.UTC)), Rule: &r}}
	s.settle()
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	times := 0
	allocs := testbuild.AllocsPerRun(10, func() {
		for range s.Occurrences(from, from.AddDate(0, 1, 0)) {
			times++
		}
	})
	if allocs > 0 || times == 0 {
		t.Errorf("a month of a 36-year series allocated %v times for %d occurrences", allocs, times)
	}
}
