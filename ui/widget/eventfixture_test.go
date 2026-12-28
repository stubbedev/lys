package widget

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// diary is a model in a test's hands, counting what it is asked.
type diary struct {
	events []Event
	asked  int
}

func (d *diary) Events(_, _ Date) []Event {
	d.asked++
	return d.events
}

var (
	diaryWork   = render.RGB(0x2B, 0x7F, 0xFF)
	diaryHome   = render.RGB(0x00, 0xBC, 0x7D)
	diaryFamily = render.RGB(0xFF, 0x20, 0x56)
	diaryTravel = render.RGB(0xFE, 0x9A, 0x00)
	diaryCourse = render.RGB(0xAD, 0x46, 0xFF)
)

// diaryNow is a Wednesday morning, in the week the diary's events are.
func diaryNow(tb testing.TB) time.Time { return instantOf(tb, "2026-10-21T10:20:00+02:00") }

func october(day int) Date { return Date{2026, time.October, day} }

func diarySource(tb testing.TB, d *diary) EventSource {
	tb.Helper()
	now := diaryNow(tb)
	return EventSource{Model: d, Zone: zoneOf(tb, "Europe/Copenhagen"), Now: func() time.Time { return now }}
}

// octoberAt is the times from one to another of an October day, "9:00".
func octoberAt(tb testing.TB, day int, from, to string) EventTimes {
	tb.Helper()
	zone := zoneOf(tb, "Europe/Copenhagen")
	at := func(clock string) time.Time {
		t, err := time.Parse("15:04", clock)
		if err != nil {
			tb.Fatal(err)
		}
		return instantAt(october(day), clockMinute(t), zone)
	}
	return EventTimes{at(from), at(to)}
}

func weekDiary(tb testing.TB) *diary {
	at := func(day int, from, to string) EventTimes { return octoberAt(tb, day, from, to) }
	days := func(from, to int) EventDays { return EventDays{october(from), october(to)} }
	return &diary{events: []Event{
		{ID: "leave", When: days(23, 27), Title: "Autumn break", Color: diaryFamily},
		{ID: "sprint", When: days(19, 21), Title: "Sprint 41", Color: diaryWork},
		{ID: "birthday", When: days(21, 21), Title: "Ida's birthday", Color: diaryHome},
		{ID: "tax", When: days(21, 21), Title: "File the VAT return", Color: diaryTravel, Todo: TodoOpen},
		{ID: "bins", When: days(20, 20), Title: "Put the bins out", Color: diaryTravel, Todo: TodoDone},
		{ID: "visit", When: days(21, 22), Title: "Visitors from Aarhus", Color: diaryCourse, State: EventTentative},
		{ID: "standup-mon", When: at(19, "09:00", "09:15"), Title: "Stand-up", Color: diaryWork},
		{ID: "planning", When: at(19, "09:30", "11:30"), Title: "Sprint planning", Detail: "Room Fanø", Color: diaryWork},
		{ID: "standup-tue", When: at(20, "09:00", "09:15"), Title: "Stand-up", Color: diaryWork},
		{ID: "dentist", When: at(20, "10:00", "11:00"), Title: "Dentist", Detail: "Nørregade 12", Color: diaryHome},
		{ID: "lunch-tue", When: at(20, "12:00", "13:00"), Title: "Lunch with Maja", Color: diaryFamily, State: EventDeclined},
		{ID: "standup-wed", When: at(21, "09:00", "09:15"), Title: "Stand-up", Color: diaryWork},
		{ID: "review", When: at(21, "10:00", "11:30"), Title: "Design review of the calendar", Detail: "Meet", Color: diaryWork},
		{ID: "call", When: at(21, "10:30", "11:00"), Title: "Call the bank", Color: diaryHome},
		{ID: "course", When: at(21, "13:00", "15:30"), Title: "Accessibility course", Detail: "Online", Color: diaryCourse, State: EventTentative},
		{ID: "hold", When: at(22, "09:00", "12:00"), Color: diaryWork, State: EventBusy},
		{ID: "gym", When: at(22, "12:30", "13:30"), Title: "Gym", Color: diaryHome},
		{ID: "parcel", When: at(22, "14:00", "14:30"), Title: "Collect the parcel", Color: diaryTravel, Todo: TodoOpen},
		{ID: "interview", When: at(23, "10:00", "11:00"), Title: "Interview", Color: diaryWork},
		{ID: "interview-2", When: at(23, "10:15", "11:45"), Title: "Second interview", Color: diaryCourse},
		{ID: "interview-3", When: at(23, "10:30", "11:30"), Title: "Debrief", Color: diaryTravel},
		{ID: "train", When: at(23, "14:10", "16:55"), Title: "Train to Skagen", Detail: "Coach 21, seat 46", Color: diaryTravel},
		{ID: "football", When: at(24, "10:00", "12:00"), Title: "Football", Detail: "Away", Color: diaryHome},
	}}
}

func diaryText(tb testing.TB) TextFace {
	return TextFace{Font: goldenFace(tb), Px: lengths().TextSize}
}

func newDiaryGrid(tb testing.TB, d *diary, days int) *TimeGrid {
	first := october(19)
	if days < weekDays {
		first = october(21)
	}
	return NewTimeGrid(diaryText(tb), diarySource(tb, d), first, days)
}

// eventScales are the themes the event views' goldens are of: both
// palettes, and each of the scales a desktop most often has.
func eventScales(name string) []paletteShot {
	both := bothPalettes(name)
	return append(both[:], paletteShot{name + "-150", DarkTheme().WithScale(1.5)})
}

// monthDiary is weekDiary with the weeks around it.
func monthDiary(tb testing.TB) *diary {
	d := weekDiary(tb)
	at := func(day int, from, to string) EventTimes { return octoberAt(tb, day, from, to) }
	d.events = append(d.events,
		Event{ID: "conference", When: EventDays{october(1), october(5)}, Title: "Conference in Malmö", Color: diaryCourse},
		Event{ID: "invoice", When: EventDays{october(1), october(1)}, Title: "Send the invoices", Color: diaryTravel, Todo: TodoDone},
		Event{ID: "dinner", When: at(3, "18:30", "22:00"), Title: "Dinner at Jonas's", Color: diaryFamily},
		Event{ID: "sprint-40", When: EventDays{october(5), october(16)}, Title: "Sprint 40", Color: diaryWork},
		Event{ID: "physio", When: at(8, "08:00", "08:45"), Title: "Physio", Color: diaryHome},
		Event{ID: "retro", When: at(16, "13:00", "14:00"), Title: "Retrospective", Color: diaryWork},
		Event{ID: "concert", When: at(17, "20:00", "23:00"), Title: "Concert", Color: diaryFamily, State: EventTentative},
		Event{ID: "sprint-42", When: EventDays{october(28), Date{2026, 11, 10}}, Title: "Sprint 42", Color: diaryWork},
		Event{ID: "halloween", When: EventDays{october(31), october(31)}, Title: "Halloween", Color: diaryTravel},
	)
	return d
}

// diaryViews is the week of weekDiary in each view of events.
func diaryViews(tb testing.TB) []Widget {
	d := weekDiary(tb)
	return []Widget{
		newDiaryGrid(tb, d, weekDays),
		NewMonthGrid(diaryText(tb), diarySource(tb, d), october(21)),
		NewAgendaList(diaryText(tb), diarySource(tb, d), october(19), weekDays),
	}
}
