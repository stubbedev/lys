package bar

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/service/agenda"
	"github.com/stubbedev/lys/ui/widget"
)

// calendarEvents is what lys-calendar has, as the bar asks it.
type calendarEvents struct {
	mu     sync.Mutex
	events []calendarapi.Occurrence
	todos  []calendarapi.Task
	ticks  chan struct{}
}

func (c *calendarEvents) Occurrences(_ context.Context, from, to time.Time) ([]calendarapi.Occurrence, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(c.events), func(o calendarapi.Occurrence) bool {
		return !ical.Overlaps(o.Start.In(time.Local), o.End.In(time.Local), from, to)
	}), nil
}

func (c *calendarEvents) OpenTodos(context.Context, calendarapi.CalendarID) ([]calendarapi.Task, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.todos), nil
}

func (*calendarEvents) Calendars(context.Context) ([]calendarapi.Calendar, error) {
	return []calendarapi.Calendar{{ID: "work", Look: calendarapi.Look{Name: "Work", Color: "#3584e4"}, Holds: calendarapi.Holds{Todos: true}}}, nil
}

func (c *calendarEvents) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return c.ticks, func() error { return nil }, nil
}

func (c *calendarEvents) set(events ...calendarapi.Occurrence) {
	c.mu.Lock()
	c.events = events
	c.mu.Unlock()
	c.ticks <- struct{}{}
}

// eventOn is an event of March 2027, in Room 2 from start to end, its times of
// day.
func eventOn(summary string, day int, start, end time.Duration) calendarapi.Occurrence {
	midnight := time.Date(2027, time.March, day, 0, 0, 0, 0, time.Local)
	return calendarapi.Occurrence{
		Key: calendarapi.Key{Entry: midnight.Add(start).Unix()}, UID: summary, Summary: summary, Location: "Room 2", Color: "#3584e4",
		Start: calendarapi.At(midnight.Add(start)), End: calendarapi.At(midnight.Add(end)),
	}
}

func standupAndReview() []calendarapi.Occurrence {
	return []calendarapi.Occurrence{
		eventOn("Standup", 10, 9*time.Hour, 9*time.Hour+15*time.Minute),
		eventOn("Review", 10, 14*time.Hour, 15*time.Hour),
	}
}

func calendarFixture(t *testing.T) (*calendarEvents, *agenda.Agenda) {
	t.Helper()
	offsite := eventOn("Offsite", 22, 0, 0)
	offsite.Start = calendarapi.DayOf(time.Date(2027, time.March, 22, 0, 0, 0, 0, time.UTC))
	offsite.End = calendarapi.DayOf(time.Date(2027, time.March, 24, 0, 0, 0, 0, time.UTC))
	return calendarOf(t, append(standupAndReview(), offsite)...)
}

// calendarOf is an agenda of events that has read March 2027.
func calendarOf(t *testing.T, events ...calendarapi.Occurrence) (*calendarEvents, *agenda.Agenda) {
	t.Helper()
	return agendaOf(t, &calendarEvents{events: events, ticks: make(chan struct{})})
}

func agendaOf(t *testing.T, source *calendarEvents) (*calendarEvents, *agenda.Agenda) {
	t.Helper()
	a := agenda.Follow(source, fakeWallAt(time.Date(2027, time.March, 1, 0, 0, 0, 0, time.Local)), func(err error) { t.Error(err) })
	t.Cleanup(a.Close)
	awaitAgenda(t, a)
	return source, a
}

func awaitAgenda(t *testing.T, a *agenda.Agenda) {
	t.Helper()
	changes, stop := a.Changes()
	defer stop()
	for !a.Available() {
		waittest.For(t, changes, "the events")
	}
}

func calendarViewWith(t *testing.T, store *agenda.Agenda) *calendarView {
	t.Helper()
	return openView(t, calendarContext(t, store), calendarDropdown).(*calendarView)
}

func calendarContext(t *testing.T, store *agenda.Agenda) ModuleContext {
	t.Helper()
	cfg := config.Defaults()
	cfg.Clock.Format = mustStrftimeFormat(t, "%H:%M")
	ctx := newTestContext(t, cfg)
	ctx.Calendar = store
	return ctx
}

func TestCalendarDropdownMarksDaysAndListsTheAgenda(t *testing.T) {
	_, store := calendarFixture(t)
	v := calendarViewWith(t, store)
	if !widget.IsVisible(v.agenda) {
		t.Fatal("the agenda is hidden with a calendar service")
	}
	doOnLoopOf(v.ctx, func() { v.cal.ShowMonth(widget.Date{Year: 2027, Month: time.March, Day: 1}) })
	var marked []int
	for d := 1; d <= 31; d++ {
		if v.cal.DayMarked(widget.Date{Year: 2027, Month: time.March, Day: d}) {
			marked = append(marked, d)
		}
	}
	if !slices.Equal(marked, []int{10, 22, 23}) {
		t.Errorf("marked days %v, want 10, 22 and 23", marked)
	}

	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 10}) })
	labels := treetest.Labels(v.agenda)
	want := []string{"Standup", "09:00 – 09:15 · Room 2", "Review", "14:00 – 15:00 · Room 2"}
	if !slices.Equal(labels, want) {
		t.Errorf("agenda for March 10 = %q, want %q", labels, want)
	}
	if got := v.cal.Detail(widget.Date{Year: 2027, Month: time.March, Day: 10}); got != "Standup\nReview" {
		t.Errorf("the day's tooltip = %q", got)
	}

	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 23}) })
	if labels := treetest.Labels(v.agenda); !slices.Equal(labels, []string{"Offsite", shelllocale.T("dropdown-calendar-all-day") + " · Room 2"}) {
		t.Errorf("agenda for March 23 = %q, want the all-day offsite", labels)
	}
	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 11}) })
	if labels := treetest.Labels(v.agenda); !slices.Equal(labels, []string{shelllocale.T("dropdown-calendar-nothing")}) {
		t.Errorf("agenda for an empty day = %q", labels)
	}

	doOnLoopOf(v.ctx, func() { v.cal.ShowMonth(widget.Date{Year: 2027, Month: time.April, Day: 1}) })
	if v.cal.DayMarked(widget.Date{Year: 2027, Month: time.March, Day: 10}) {
		t.Error("a month change kept the previous month's marks")
	}
}

func TestCalendarDropdownFollowsAChange(t *testing.T) {
	source, store := calendarFixture(t)
	changes, stop := store.Changes()
	defer stop()
	v := calendarViewWith(t, store)
	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 10}) })
	source.set(eventOn("Retro", 10, 14*time.Hour, 15*time.Hour))
	for !slices.Contains(treetest.Labels(v.agenda), "Retro") {
		waittest.For(t, changes, "a change of the events")
		doOnLoopOf(v.ctx, v.refreshEvents)
	}
}

func TestCalendarDropdownWithoutACalendarServiceShowsNoAgenda(t *testing.T) {
	v := calendarViewWith(t, nil)
	if widget.IsVisible(v.agenda) || widget.IsVisible(v.agendaRule) {
		t.Error("an agenda shows without a calendar service")
	}
	doOnLoopOf(v.ctx, func() { v.cal.Select(widget.Date{Year: 2027, Month: time.March, Day: 10}) })
	if v.cal.Detail(widget.Date{Year: 2027, Month: time.March, Day: 10}) != "" {
		t.Error("a day has a detail without a calendar service")
	}
}

func TestClockLabelShowsTheNextEvent(t *testing.T) {
	_, store := calendarFixture(t)
	cfg := config.DefaultsClock()
	cfg.Format = mustStrftimeFormat(t, "%H:%M {{ next_event }}")
	at := func(day, hour, minute int) time.Time {
		return time.Date(2027, time.March, day, hour, minute, 0, 0, time.Local)
	}
	for _, tc := range []struct {
		now  time.Time
		want string
	}{
		{at(10, 8, 0), "08:00 09:00 Standup"},
		{at(10, 9, 1), "09:01 14:00 Review"},
		{at(9, 20, 0), "20:00 Wed 09:00 Standup"},
		{at(10, 15, 0), "15:00 "},
	} {
		if got := clockLabel(cfg, store, tc.now, strftime.English); got != tc.want {
			t.Errorf("label at %v = %q, want %q", tc.now, got, tc.want)
		}
	}
	twelve := cfg
	twelve.Format = mustStrftimeFormat(t, "%I:%M %p {{ next_event }}")
	if got := clockLabel(twelve, store, at(10, 13, 0), strftime.English); got != "01:00 PM 2:00 PM Review" {
		t.Errorf("12-hour label = %q", got)
	}
	plain := cfg
	plain.Format = mustStrftimeFormat(t, "%H:%M")
	if got := clockLabel(plain, store, at(10, 8, 0), strftime.English); got != "08:00" {
		t.Errorf("a format without the placeholder = %q", got)
	}
	if got := clockLabel(cfg, nil, at(10, 8, 0), strftime.English); got != "08:00 " {
		t.Errorf("no calendar store = %q", got)
	}
}

// clockNamesIn is shelllocale.ClockNames in one of the shell's languages.
func clockNamesIn(t *testing.T, lang string) strftime.Names {
	t.Helper()
	l, err := i18n.Select(shelllocale.Assets(), []i18n.LangID{i18n.MustLangID(lang)})
	if err != nil {
		t.Fatal(err)
	}
	own := shelllocale.Desktop
	defer func() { shelllocale.Desktop = own }()
	shelllocale.Desktop = func() *i18n.Loader { return l }
	return shelllocale.ClockNames()
}

func TestTheClockLabelNamesDaysAndMonthsInTheShellLanguage(t *testing.T) {
	_, store := calendarFixture(t)
	french, english := clockNamesIn(t, "fr"), clockNamesIn(t, "en-US")
	if english != strftime.English {
		t.Errorf("the en-US names %+v are not strftime's English %+v", english, strftime.English)
	}
	cfg := config.DefaultsClock()
	cfg.Format = mustStrftimeFormat(t, "%a %b %d %I:%M %p")
	now := time.Date(2026, time.November, 7, 19, 55, 0, 0, time.Local)
	if got, want := clockLabel(cfg, nil, now, french), "sam. nov. 07 07:55 PM"; got != want {
		t.Errorf("fr label = %q, want %q", got, want)
	}
	if got, want := clockLabel(cfg, nil, now, english), "Sat Nov 07 07:55 PM"; got != want {
		t.Errorf("en-US label = %q, want %q", got, want)
	}
	cfg.Format = mustStrftimeFormat(t, "%A %-d %B {{ next_event }}")
	if got, want := clockLabel(cfg, store, time.Date(2027, time.March, 9, 20, 0, 0, 0, time.Local), french), "mardi 9 mars mer. 09:00 Standup"; got != want {
		t.Errorf("fr label with the next event = %q, want %q", got, want)
	}
}

func TestTheClockPeriodIsInTheShellLanguage(t *testing.T) {
	cfg := config.DefaultsClock()
	cfg.Format = mustStrftimeFormat(t, "%I:%M %p")
	morning := time.Date(2026, time.November, 7, 7, 55, 0, 0, time.Local)
	evening := time.Date(2026, time.November, 7, 19, 55, 0, 0, time.Local)
	for _, tc := range []struct {
		lang, morning, evening string
	}{
		{"en-US", "07:55 AM", "07:55 PM"},
		{"fr", "07:55 AM", "07:55 PM"},
		{"es", "07:55 a. m.", "07:55 p. m."},
		{"pt", "07:55 a.m.", "07:55 p.m."},
		{"nl", "07:55 a.m.", "07:55 p.m."},
	} {
		names := clockNamesIn(t, tc.lang)
		if got := clockLabel(cfg, nil, morning, names); got != tc.morning {
			t.Errorf("%s morning label = %q, want %q", tc.lang, got, tc.morning)
		}
		if got := clockLabel(cfg, nil, evening, names); got != tc.evening {
			t.Errorf("%s evening label = %q, want %q", tc.lang, got, tc.evening)
		}
	}
}

func TestTheAgendaTimeCarriesTheShellLanguagesPeriod(t *testing.T) {
	at := time.Date(2026, time.March, 4, 15, 7, 0, 0, time.UTC)
	spanish := clockNamesIn(t, "es")
	if got, want := clockText(at, clock12h, spanish), "3:07 p. m."; got != want {
		t.Errorf("Spanish 12-hour agenda time = %q, want %q", got, want)
	}
	if got, want := clockText(at, clock24h, spanish), "15:07"; got != want {
		t.Errorf("Spanish 24-hour agenda time = %q, want %q, without a period", got, want)
	}
	if got, want := clockText(at, clock12h, clockNamesIn(t, "en-US")), "3:07 PM"; got != want {
		t.Errorf("English 12-hour agenda time = %q, want %q", got, want)
	}
}
