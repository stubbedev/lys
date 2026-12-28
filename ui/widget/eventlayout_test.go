package widget

import (
	"math/rand/v2"
	"slices"
	"testing"
	"time"
)

func zoneOf(tb testing.TB, name string) *time.Location {
	tb.Helper()
	zone, err := time.LoadLocation(name)
	if err != nil {
		tb.Fatalf("load zone %s: %v", name, err)
	}
	return zone
}

func instantOf(tb testing.TB, s string) time.Time {
	tb.Helper()
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		tb.Fatalf("parse %q: %v", s, err)
	}
	return at
}

func TestADayStartsWhereItsClockDoes(t *testing.T) {
	for _, tc := range []struct {
		name, zone string
		day        Date
		want       string
		hours      float64
	}{
		{"an ordinary day", "Europe/Copenhagen", Date{2026, 10, 24}, "2026-10-24T00:00:00+02:00", 24},
		{"spring forward", "Europe/Copenhagen", Date{2026, 3, 29}, "2026-03-29T00:00:00+01:00", 23},
		{"fall back", "Europe/Copenhagen", Date{2026, 10, 25}, "2026-10-25T00:00:00+02:00", 25},
		{"a skipped midnight", "America/Sao_Paulo", Date{2018, 11, 4}, "2018-11-04T01:00:00-02:00", 23},
		{"a clock put back at midnight", "America/Sao_Paulo", Date{2018, 2, 18}, "2018-02-18T00:00:00-03:00", 24},
		{"the day before it", "America/Sao_Paulo", Date{2018, 2, 17}, "2018-02-17T00:00:00-02:00", 25},
		{"a repeated midnight", "America/Havana", Date{2018, 11, 4}, "2018-11-04T00:00:00-04:00", 25},
		{"a day the zone skipped", "Pacific/Apia", Date{2011, 12, 30}, "2011-12-31T00:00:00+14:00", 0},
		{"the day after it", "Pacific/Apia", Date{2011, 12, 31}, "2011-12-31T00:00:00+14:00", 24},
		{"no clock changes at all", "UTC", Date{2026, 1, 1}, "2026-01-01T00:00:00Z", 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zone := zoneOf(t, tc.zone)
			got := dayStart(tc.day, zone)
			if !got.Equal(instantOf(t, tc.want)) {
				t.Errorf("starts %s, want %s", got.Format(time.RFC3339), tc.want)
			}
			if h := dayStart(tc.day.AddDays(1), zone).Sub(got).Hours(); h != tc.hours {
				t.Errorf("lasts %v h, want %v", h, tc.hours)
			}
		})
	}
}

func TestAClockTimeIsOneInstant(t *testing.T) {
	for _, tc := range []struct {
		name   string
		day    Date
		minute int
		want   string
	}{
		{"an ordinary time", Date{2026, 10, 24}, 9 * 60, "2026-10-24T09:00:00+02:00"},
		{"a time the clock skips", Date{2026, 3, 29}, 2*60 + 30, "2026-03-29T03:00:00+02:00"},
		{"after a skipped hour", Date{2026, 3, 29}, 3*60 + 30, "2026-03-29T03:30:00+02:00"},
		{"the first of a repeated time", Date{2026, 10, 25}, 2*60 + 30, "2026-10-25T02:30:00+02:00"},
		{"after a repeated hour", Date{2026, 10, 25}, 3 * 60, "2026-10-25T03:00:00+01:00"},
		{"the day's end", Date{2026, 10, 25}, dayMinutes, "2026-10-26T00:00:00+01:00"},
		{"before the day", Date{2026, 10, 25}, -60, "2026-10-24T23:00:00+02:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := instantAt(tc.day, tc.minute, zoneOf(t, "Europe/Copenhagen")); !got.Equal(instantOf(t, tc.want)) {
				t.Errorf("is %s, want %s", got.Format(time.RFC3339), tc.want)
			}
		})
	}
}

func TestEveryQuarterOfADayComesBackFromItsInstant(t *testing.T) {
	for _, name := range []string{"Europe/Copenhagen", "America/Sao_Paulo", "America/Havana", "Australia/Lord_Howe", "Asia/Kathmandu"} {
		zone := zoneOf(t, name)
		for d := (Date{2018, 1, 1}); d.Year < 2019; d = d.AddDays(1) {
			last := dayStart(d, zone)
			for m := 0; m < dayMinutes; m += 15 {
				at := instantAt(d, m, zone)
				if at.Before(last) || DateOf(at) != d {
					t.Fatalf("%s %s minute %d is %s, before %s or off its day", name, d, m, at, last)
				}
				last = at
			}
		}
	}
}

func timesOf(tb testing.TB, start, end string) EventTimes {
	tb.Helper()
	return EventTimes{instantOf(tb, start), instantOf(tb, end)}
}

func TestAnEventCoversTheDaysOfTheZoneItIsReadIn(t *testing.T) {
	late := timesOf(t, "2026-10-24T22:30:00Z", "2026-10-24T23:30:00Z")
	for _, tc := range []struct {
		name, zone  string
		when        EventWhen
		first, last Date
		fills       bool
	}{
		{"in UTC", "UTC", late, Date{2026, 10, 24}, Date{2026, 10, 24}, false},
		{"over midnight further east", "Europe/Copenhagen", late, Date{2026, 10, 25}, Date{2026, 10, 25}, false},
		{"across midnight", "Atlantic/Azores", timesOf(t, "2026-10-24T22:30:00Z", "2026-10-25T00:30:00Z"), Date{2026, 10, 24}, Date{2026, 10, 25}, false},
		{"ending at midnight", "UTC", timesOf(t, "2026-10-24T20:00:00Z", "2026-10-25T00:00:00Z"), Date{2026, 10, 24}, Date{2026, 10, 24}, false},
		{"a whole day's hours", "UTC", timesOf(t, "2026-10-24T09:00:00Z", "2026-10-25T09:00:00Z"), Date{2026, 10, 24}, Date{2026, 10, 25}, true},
		{"an instant", "UTC", timesOf(t, "2026-10-24T09:00:00Z", "2026-10-24T09:00:00Z"), Date{2026, 10, 24}, Date{2026, 10, 24}, false},
		{"whole days anywhere", "Pacific/Apia", EventDays{Date{2026, 10, 24}, Date{2026, 10, 26}}, Date{2026, 10, 24}, Date{2026, 10, 26}, true},
		{"whole days ending before they start", "UTC", EventDays{Date{2026, 10, 24}, Date{2026, 10, 20}}, Date{2026, 10, 24}, Date{2026, 10, 24}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := eventDays(tc.when, zoneOf(t, tc.zone)); got != (dateSpan{tc.first, tc.last}) {
				t.Errorf("covers %v, want %v to %v", got, tc.first, tc.last)
			}
			if got := fillsDays(tc.when); got != tc.fills {
				t.Errorf("fills days %v, want %v", got, tc.fills)
			}
		})
	}
}

func TestAnEventShowsOnTheClockOfEachDay(t *testing.T) {
	zone := zoneOf(t, "Europe/Copenhagen")
	for _, tc := range []struct {
		name string
		when EventTimes
		day  Date
		want clockSpan
		ok   bool
	}{
		{"a morning", timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-24T10:30:00+02:00"), Date{2026, 10, 24}, clockSpan{540, 630}, true},
		{"another day", timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-24T10:30:00+02:00"), Date{2026, 10, 25}, clockSpan{}, false},
		{"until midnight", timesOf(t, "2026-10-24T22:00:00+02:00", "2026-10-25T00:00:00+02:00"), Date{2026, 10, 24}, clockSpan{1320, 1440}, true},
		{"not after midnight", timesOf(t, "2026-10-24T22:00:00+02:00", "2026-10-25T00:00:00+02:00"), Date{2026, 10, 25}, clockSpan{}, false},
		{"a night's evening", timesOf(t, "2026-10-23T22:00:00+02:00", "2026-10-24T06:00:00+02:00"), Date{2026, 10, 23}, clockSpan{1320, 1440}, true},
		{"a night's morning", timesOf(t, "2026-10-23T22:00:00+02:00", "2026-10-24T06:00:00+02:00"), Date{2026, 10, 24}, clockSpan{0, 360}, true},
		{"over a skipped hour", timesOf(t, "2026-03-29T01:30:00+01:00", "2026-03-29T03:30:00+02:00"), Date{2026, 3, 29}, clockSpan{90, 210}, true},
		{"over a repeated hour", timesOf(t, "2026-10-25T01:30:00+02:00", "2026-10-25T03:30:00+01:00"), Date{2026, 10, 25}, clockSpan{90, 210}, true},
		{"back over the repeated hour", timesOf(t, "2026-10-25T02:45:00+02:00", "2026-10-25T02:15:00+01:00"), Date{2026, 10, 25}, clockSpan{165, 195}, true},
		{"an instant at midnight", timesOf(t, "2026-10-24T00:00:00+02:00", "2026-10-24T00:00:00+02:00"), Date{2026, 10, 24}, clockSpan{0, 0}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := clockSpanOn(tc.when, tc.day, zone); got != tc.want || ok != tc.ok {
				t.Errorf("shows %v %v, want %v %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestOverlapsShareTheWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		spans []clockSpan
		want  []columnPlace
	}{
		{"none", nil, []columnPlace{}},
		{"apart", []clockSpan{{0, 60}, {60, 120}}, []columnPlace{{0, 1, 1}, {0, 1, 1}}},
		{"two at once", []clockSpan{{0, 60}, {30, 90}}, []columnPlace{{0, 1, 2}, {1, 1, 2}}},
		{"a chain reuses the first column", []clockSpan{{0, 60}, {30, 90}, {60, 120}}, []columnPlace{{0, 1, 2}, {1, 1, 2}, {0, 1, 2}}},
		{"one grows over a free column", []clockSpan{{0, 120}, {0, 60}, {0, 30}, {60, 120}}, []columnPlace{{0, 1, 3}, {1, 1, 3}, {2, 1, 3}, {1, 2, 3}}},
		{"clusters stand apart", []clockSpan{{0, 60}, {0, 60}, {100, 160}}, []columnPlace{{0, 1, 2}, {1, 1, 2}, {0, 1, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := packColumns(tc.spans); !slices.Equal(got, tc.want) {
				t.Errorf("packed %v, want %v", got, tc.want)
			}
		})
	}
}

func FuzzOverlapsNeverCover(f *testing.F) {
	f.Add([]byte{0, 60, 30, 60, 60, 60})
	f.Fuzz(func(t *testing.T, data []byte) {
		var spans []clockSpan
		for i := 0; i+1 < len(data) && len(spans) < 40; i += 2 {
			from := int(data[i]) * 5
			spans = append(spans, clockSpan{from, from + 1 + int(data[i+1])})
		}
		slices.SortStableFunc(spans, compareSpans)
		places := packColumns(spans)
		for i, a := range places {
			if a.col < 0 || a.span < 1 || a.col+a.span > a.of {
				t.Fatalf("span %d stands at %+v", i, a)
			}
			for j, b := range places[:i] {
				if spans[i].from < spans[j].to && spans[j].from < spans[i].to && a.col < b.col+b.span && b.col < a.col+a.span {
					t.Fatalf("%v at %+v covers %v at %+v", spans[i], a, spans[j], b)
				}
			}
		}
	})
}

func TestAPlaceTakesItsShareOrInsets(t *testing.T) {
	for _, tc := range []struct {
		name  string
		place columnPlace
		width int
		want  horizontal
	}{
		{"alone", columnPlace{0, 1, 1}, 20, horizontal{0, 20}},
		{"a share", columnPlace{1, 1, 2}, 201, horizontal{100, 101}},
		{"a share grown over two", columnPlace{1, 2, 3}, 300, horizontal{100, 200}},
		{"inset where a share is too narrow", columnPlace{1, 1, 2}, 100, horizontal{16, 84}},
		{"inset less where the last would be too narrow", columnPlace{4, 1, 5}, 100, horizontal{40, 60}},
		{"narrower than one", columnPlace{1, 1, 2}, 40, horizontal{0, 40}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.place.across(tc.width, 60, 16); got != tc.want {
				t.Errorf("stands %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestDaySpansPackInRows(t *testing.T) {
	day := func(d int) Date { return Date{2026, 10, d} }
	spans := []dateSpan{{day(1), day(3)}, {day(1), day(1)}, {day(2), day(2)}, {day(3), day(4)}, {day(3), day(3)}}
	rows := packRows(spans)
	if want := []int{0, 1, 1, 1, 2}; !slices.Equal(rows, want) {
		t.Fatalf("rows %v, want %v", rows, want)
	}
	whole := func(i int) shownRun { return shownRun{i, spans[i], rows[i]} }
	for _, tc := range []struct {
		name  string
		room  int
		shown []shownRun
		more  []int
	}{
		{"room for all", 3, []shownRun{whole(0), whole(1), whole(2), whole(3), whole(4)}, []int{0, 0, 0, 0}},
		{"one too many on a day", 2, []shownRun{whole(0), whole(1), whole(2), {3, dateSpan{day(4), day(4)}, 1}}, []int{0, 0, 2, 0}},
		{"a row each", 1, []shownRun{{3, dateSpan{day(4), day(4)}, 0}}, []int{2, 2, 3, 0}},
		{"none", 0, nil, []int{2, 2, 3, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shown, more := foldRows(spans, rows, day(1), 4, tc.room)
			if !slices.Equal(shown, tc.shown) || !slices.Equal(more, tc.more) {
				t.Errorf("shows %v leaving %v, want %v leaving %v", shown, more, tc.shown, tc.more)
			}
		})
	}
}

func TestADayNeverLeavesOutTheOnlyOneItHasNoRowFor(t *testing.T) {
	r := rand.New(rand.NewPCG(12, 78))
	first := Date{2026, 10, 19}
	for range 2000 {
		spans := make([]dateSpan, r.IntN(12))
		for i := range spans {
			from := r.IntN(weekDays)
			spans[i] = dateSpan{first.AddDays(from), first.AddDays(from + r.IntN(weekDays-from))}
		}
		slices.SortFunc(spans, compareDates)
		room := 1 + r.IntN(5)
		shown, more := foldRows(spans, packRows(spans), first, weekDays, room)
		for i, n := range more {
			day := first.AddDays(i)
			taken, held := make([]bool, room), 0
			for _, run := range shown {
				if !run.days.meets(dateSpan{day, day}) {
					continue
				}
				if taken[run.row] {
					t.Fatalf("%v in %d rows: row %d of %v holds two", spans, room, run.row, day)
				}
				taken[run.row] = true
				held++
			}
			all := 0
			for _, s := range spans {
				if s.meets(dateSpan{day, day}) {
					all++
				}
			}
			if n == 1 || held+n != all || n > 0 && taken[room-1] {
				t.Fatalf("%v in %d rows: %v shows %d of %d and leaves out %d", spans, room, day, held, all, n)
			}
		}
	}
}

func TestWeeksStartOnTheirFirstDay(t *testing.T) {
	for _, tc := range []struct {
		first time.Weekday
		want  Date
	}{
		{time.Monday, Date{2026, 10, 19}},
		{time.Sunday, Date{2026, 10, 25}},
		{time.Saturday, Date{2026, 10, 24}},
	} {
		if got := (Date{2026, 10, 25}).WeekStart(tc.first); got != tc.want {
			t.Errorf("a week from %s starts %s, want %s", tc.first, got, tc.want)
		}
	}
}

func TestSnapping(t *testing.T) {
	for _, tc := range []struct{ v, step, near, down, up int }{
		{0, 15, 0, 0, 0}, {7, 15, 0, 0, 15}, {8, 15, 15, 0, 15}, {15, 15, 15, 15, 15}, {-7, 15, 0, -15, 0}, {12, 5, 10, 10, 15},
	} {
		if near, down, up := snapNear(tc.v, tc.step), snapDown(tc.v, tc.step), snapUp(tc.v, tc.step); near != tc.near || down != tc.down || up != tc.up {
			t.Errorf("%d by %d snaps to %d, %d, %d, want %d, %d, %d", tc.v, tc.step, near, down, up, tc.near, tc.down, tc.up)
		}
	}
}

func TestMovesAndResizesKeepWhatTheyShould(t *testing.T) {
	zone := zoneOf(t, "Europe/Copenhagen")
	hour := timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-24T10:00:00+02:00")
	days := EventDays{Date{2026, 10, 24}, Date{2026, 10, 26}}
	long := timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-26T12:00:00+01:00")
	at := func(day, minute int) slotTime { return slotTime{Date{2026, 10, day}, minute} }
	for _, tc := range []struct {
		name string
		got  EventWhen
		want EventWhen
	}{
		{"a move lasts as long over a clock change", movedTo(hour, at(25, 90), zone), timesOf(t, "2026-10-25T01:30:00+02:00", "2026-10-25T02:30:00+02:00")},
		{"a day on keeps its time of day", movedDays(hour, 1, zone), timesOf(t, "2026-10-25T09:00:00+01:00", "2026-10-25T10:00:00+01:00")},
		{"whole days move whole", movedDays(days, -1, zone), EventDays{Date{2026, 10, 23}, Date{2026, 10, 25}}},
		{"the end follows", resizedTo(hour, edgeEnd, at(24, 690), 15, zone), timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-24T11:30:00+02:00")},
		{"the end stays after the start", resizedTo(hour, edgeEnd, at(24, 0), 15, zone), timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-24T09:15:00+02:00")},
		{"the start stays before the end", resizedTo(hour, edgeStart, at(24, 900), 15, zone), timesOf(t, "2026-10-24T09:45:00+02:00", "2026-10-24T10:00:00+02:00")},
		{"days grow at the end", resizedDays(days, edgeEnd, Date{2026, 10, 28}, zone), EventDays{days.First, Date{2026, 10, 28}}},
		{"days keep one", resizedDays(days, edgeEnd, Date{2026, 10, 1}, zone), EventDays{days.First, days.First}},
		{"days shrink at the start", resizedDays(days, edgeStart, Date{2026, 10, 25}, zone), EventDays{Date{2026, 10, 25}, days.Last}},
		{"a long span keeps its times", resizedDays(long, edgeEnd, Date{2026, 10, 27}, zone), timesOf(t, "2026-10-24T09:00:00+02:00", "2026-10-27T12:00:00+01:00")},
		{"a range drawn backwards", spanning(at(24, 660), at(24, 600), 15, zone), timesOf(t, "2026-10-24T10:00:00+02:00", "2026-10-24T11:00:00+02:00")},
		{"a range of nothing takes a step", spanning(at(24, 600), at(24, 600), 15, zone), timesOf(t, "2026-10-24T10:00:00+02:00", "2026-10-24T10:15:00+02:00")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !sameTime(tc.got, tc.want) {
				t.Errorf("is %v, want %v", tc.got, tc.want)
			}
		})
	}
}

func TestEventsReadInOrder(t *testing.T) {
	day := EventDays{Date{2026, 10, 24}, Date{2026, 10, 24}}
	events := []Event{
		{ID: "late", When: timesOf(t, "2026-10-24T12:00:00Z", "2026-10-24T13:00:00Z")},
		{ID: "next", When: EventDays{Date{2026, 10, 25}, Date{2026, 10, 25}}},
		{ID: "short", When: timesOf(t, "2026-10-24T09:00:00Z", "2026-10-24T09:30:00Z")},
		{ID: "long", When: timesOf(t, "2026-10-24T09:00:00Z", "2026-10-24T11:00:00Z")},
		{ID: "b", When: day, Title: "b"},
		{ID: "a", When: day, Title: "a"},
	}
	slices.SortFunc(events, func(a, b Event) int { return compareEvents(a, b, time.UTC) })
	var got []EventID
	for _, e := range events {
		got = append(got, e.ID)
	}
	if want := []EventID{"a", "b", "long", "short", "late", "next"}; !slices.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
}

func TestTimesOfDayAreWrittenByTheirClock(t *testing.T) {
	for _, tc := range []struct {
		names        EventCatalog
		hour, minute int
		want         string
	}{
		{EventCatalog{}, 9, 5, "09:05"},
		{EventCatalog{}, 0, 0, "00:00"},
		{EventCatalog{TwelveHour: true}, 0, 0, "12 AM"},
		{EventCatalog{TwelveHour: true}, 9, 30, "9:30 AM"},
		{EventCatalog{TwelveHour: true}, 12, 0, "12 PM"},
		{EventCatalog{TwelveHour: true}, 23, 5, "11:05 PM"},
	} {
		if got := tc.names.FormatTime(tc.hour, tc.minute); got != tc.want {
			t.Errorf("%d:%d is %q, want %q", tc.hour, tc.minute, got, tc.want)
		}
	}
}
