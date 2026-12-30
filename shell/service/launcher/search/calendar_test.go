package search

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeCalendar holds events and answers as lys-calendar does, noting what it
// was asked.
type fakeCalendar struct {
	events []fakeEvent
	asked  [][2]time.Time
	shown  []calendarapi.Key
	begun  []string
	err    error
}

type fakeEvent struct {
	calendarapi.Occurrence
	description string
	guests      []calendarapi.Guest
}

func (f *fakeCalendar) Occurrences(_ context.Context, from, to time.Time) ([]calendarapi.Occurrence, error) {
	f.asked = append(f.asked, [2]time.Time{from, to})
	var out []calendarapi.Occurrence
	for _, e := range f.events {
		if e.Start.In(time.UTC).Before(to) && e.End.In(time.UTC).After(from) {
			out = append(out, e.Occurrence)
		}
	}
	return out, f.err
}

func (f *fakeCalendar) Details(_ context.Context, keys []calendarapi.Key) ([]calendarapi.Details, error) {
	var out []calendarapi.Details
	for _, e := range f.events {
		if slices.Contains(keys, e.Key) {
			out = append(out, calendarapi.Details{Key: e.Key, Event: calendarapi.Event{Description: e.description, Guests: e.guests}})
		}
	}
	return out, nil
}

func (*fakeCalendar) Calendars(context.Context) ([]calendarapi.Calendar, error) {
	return []calendarapi.Calendar{{ID: "home", Look: calendarapi.Look{Name: "Home"}}, {ID: "work", Look: calendarapi.Look{Name: "Work"}}}, nil
}

func (f *fakeCalendar) ShowEvent(_ context.Context, k calendarapi.Key) error {
	f.shown = append(f.shown, k)
	return f.err
}

func (f *fakeCalendar) BeginEvent(_ context.Context, words string) error {
	f.begun = append(f.begun, words)
	return f.err
}

// shownIn has the events of f shown by f.
func shownIn(f *fakeCalendar) CalendarDeps { return CalendarDeps{Events: f, Windows: f} }

func fakeEventAt(entry int64, uid, summary string, in calendarapi.CalendarID, location string, start, end time.Time) fakeEvent {
	return fakeEvent{
		Key: calendarapi.Key{Entry: entry}, UID: uid, Summary: summary, Calendar: in, Location: location,
		Start: calendarapi.At(start), End: calendarapi.At(end),
	}
}

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// calendarFixture is an event that ended, a call about to start, one later in
// the week without a call, and one past the agenda, as of now.
func calendarFixture(now time.Time) *fakeCalendar {
	standup := fakeEventAt(2, "standup", "Standup", "work", "Room 4", now.Add(10*time.Minute), now.Add(25*time.Minute))
	standup.Call = calendarapi.Call{URL: "https://meet.google.com/abc-defg-hij", Service: "Google Meet"}
	standup.description = "Agenda\nJoin: https://meet.google.com/abc-defg-hij."
	standup.guests = []calendarapi.Guest{{Person: calendarapi.Person{Name: "Ann Lee", Address: "ann@example.org"}}, {Person: calendarapi.Person{Address: "bob@example.org"}}}
	return &fakeCalendar{events: []fakeEvent{
		fakeEventAt(1, "ended", "Breakfast", "home", "", now.Add(-2*time.Hour), now.Add(-time.Hour)), standup,
		fakeEventAt(3, "dentist", "Dentist", "home", "Main St 1", now.Add(50*time.Hour), now.Add(51*time.Hour)),
		fakeEventAt(4, "far", "Conference", "work", "", now.Add(10*24*time.Hour), now.Add(11*24*time.Hour)),
	}}
}

func calendarNow(t *testing.T) time.Time {
	return time.Date(2026, 12, 14, 9, 50, 0, 0, berlin(t))
}

func TestTheCalendarListsTheComingDaysEventsByTitleLocationAndAttendee(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(now)
	s := &sink{}
	e := start(t, s, nil, NewCalendar(shownIn(cal), Env{}, nil, func() time.Time { return now }, unlisted(t)))
	e.SetQuery("standup", 1)
	untilHas(t, s, "Standup")
	row := rowTitled(t, s.last(), "Standup").Entry
	when := shelllocale.T("launcher-calendar-when", i18n.Str("day", shelllocale.T("launcher-calendar-today")), i18n.Str("start", shelllocale.Desktop().Time(now.Add(10*time.Minute))), i18n.Str("end", shelllocale.Desktop().Time(now.Add(25*time.Minute))))
	if want := when + " · Work · Room 4"; row.Subtitle != want {
		t.Errorf("subtitle %q, want %q", row.Subtitle, want)
	}
	if row.Preview.Note != "Agenda\nJoin: https://meet.google.com/abc-defg-hij." || len(row.Preview.Facts) != 5 {
		t.Errorf("preview %+v", row.Preview)
	}
	for _, q := range []string{"main st", "ann lee", "bob@example"} {
		e.SetQuery(q, 2)
		untilCalendarRow(t, s, q)
	}
	e.SetQuery("breakfast", 3)
	untilQuery(t, s, "breakfast")
	if slices.Contains(titles(s.last()), "Breakfast") {
		t.Errorf("an ended event listed: %q", titles(s.last()))
	}
	e.SetQuery("conference", 4)
	untilQuery(t, s, "conference")
	if slices.Contains(titles(s.last()), "Conference") {
		t.Errorf("an event past the agenda listed: %q", titles(s.last()))
	}
	from, until := cal.asked[0][0], cal.asked[0][1]
	if !from.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, berlin(t))) || until.Sub(from) != agendaDays*24*time.Hour {
		t.Errorf("asked from %v until %v, want local midnight and %d days", from, until, agendaDays)
	}
}

// untilCalendarRow waits for a frame answering q with a calendar row.
func untilCalendarRow(t *testing.T, s *sink, q string) {
	t.Helper()
	f := untilQuery(t, s, q)
	if !slices.Contains(titles(f), "#"+SectionCalendar.Title()) {
		t.Errorf("%q finds no event: %q", q, titles(f))
	}
}

func TestACallAboutToStartIsSuggestedBeforeAnythingIsTyped(t *testing.T) {
	now := calendarNow(t)
	s := &sink{}
	start(t, s, nil, NewCalendar(shownIn(calendarFixture(now)), Env{}, nil, func() time.Time { return now }, unlisted(t)))
	until(t, s, "#"+SectionCalendar.Title(), "Standup")
}

func TestACallIsNotSuggestedLongBeforeOrAfterItStarts(t *testing.T) {
	for _, at := range []time.Duration{-time.Hour, 20 * time.Minute} {
		now := calendarNow(t)
		cal := calendarFixture(now)
		later := now.Add(at + 10*time.Minute)
		s := &sink{}
		e := start(t, s, nil, NewCalendar(shownIn(cal), Env{}, nil, func() time.Time { return later }, unlisted(t)))
		e.SetQuery("", 1)
		waittest.Until(t, func() bool { return s.last().QuerySeq == 1 }, "a frame")
		if rows := s.last().Rows; len(rows) != 0 {
			t.Errorf("%v from its start the call is suggested: %q", -at-10*time.Minute, titles(s.last()))
		}
	}
}

func TestAnEventsActionsJoinCopyAndWrite(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(now)
	ran := &spawned{}
	f := newFakeMail(t)
	var toasts []string
	m := mailOf(f, &toasts)
	p := NewCalendar(shownIn(cal), ran.env(), &m, func() time.Time { return now }, unlisted(t))
	standup := eventRow(t, p, "Standup")
	actions := p.Actions(standup)
	join := shelllocale.T("calendar-event-join", i18n.Str("service", "Google Meet"))
	show := shelllocale.T("launcher-action-show-in-calendar")
	want := []string{join, show, shelllocale.T("calendar-event-copy-link"), shelllocale.T("launcher-action-copy-link"), shelllocale.T("launcher-action-email-attendees")}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	closes(t, actions[0].Run(context.Background()))
	if o, ok := actions[2].Run(context.Background()).(Copy); !ok || o.Text != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("copy link %#v", o)
	}
	if !slices.Equal(ran.opened, []string{"https://meet.google.com/abc-defg-hij"}) {
		t.Errorf("opened %q", ran.opened)
	}
	closes(t, actions[1].Run(context.Background()))
	if want := []calendarapi.Key{standup.Data.(calendarEvent).Key}; !slices.Equal(cal.shown, want) {
		t.Errorf("shown %v, want %v", cal.shown, want)
	}
	runEnding(t, actions[4].Run(context.Background()))
	if got := f.noted(); !slices.Equal(got, []string{`compose ["Ann Lee <ann@example.org>" "bob@example.org"] [] tok`}) {
		t.Errorf("mail %q", got)
	}
}

func TestAnEventWithoutACallOrMailIsOnlyShown(t *testing.T) {
	now := calendarNow(t)
	p := NewCalendar(shownIn(calendarFixture(now)), Env{}, nil, func() time.Time { return now }, unlisted(t))
	if got := actionTitles(p.Actions(eventRow(t, p, "Dentist"))); !slices.Equal(got, []string{shelllocale.T("launcher-action-show-in-calendar"), shelllocale.T("launcher-action-copy-link")}) {
		t.Errorf("actions %q", got)
	}
	if got := actionTitles(p.Actions(eventRow(t, p, "Standup"))); slices.Contains(got, shelllocale.T("launcher-action-email-attendees")) {
		t.Errorf("without mail the actions write to the attendees: %q", got)
	}
}

func TestAnEventDeletedSinceItWasListedSaysSo(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(now)
	ran := &spawned{}
	p := NewCalendar(shownIn(cal), ran.env(), nil, func() time.Time { return now }, unlisted(t))
	standup := eventRow(t, p, "Standup")
	cal.events = slices.Delete(cal.events, 1, 2)
	for _, a := range p.Actions(standup) {
		o, ok := a.Run(context.Background()).(Failed)
		if !ok || o.Summary != shelllocale.T("launcher-calendar-event-gone", i18n.Str("event", "Standup")) || !errors.Is(o.Err, calendarapi.ErrNoSuchEntry) {
			t.Errorf("%s on a deleted event: %#v", a.Title, o)
		}
	}
	if len(ran.opened) != 0 {
		t.Errorf("a deleted event opened %q", ran.opened)
	}
}

func TestAnEventThatCannotBeShownSaysSo(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(now)
	p := NewCalendar(shownIn(cal), Env{}, nil, func() time.Time { return now }, unlisted(t))
	dentist := eventRow(t, p, "Dentist")
	cal.err = errors.New("no window")
	if o, ok := p.Actions(dentist)[0].Run(t.Context()).(Failed); !ok || !errors.Is(o.Err, cal.err) {
		t.Errorf("without a window: %#v", o)
	}
}

func TestTheAgendaListsTheComingDaysInALevel(t *testing.T) {
	now := calendarNow(t)
	p := NewCalendar(shownIn(calendarFixture(now)), Env{}, nil, func() time.Time { return now }, unlisted(t))
	agendaRow := eventRow(t, p, shelllocale.T("launcher-calendar-agenda"))
	if agendaRow.Subtitle != shelllocale.T("launcher-calendar-agenda-count", i18n.Int("count", 2)) {
		t.Errorf("subtitle %q", agendaRow.Subtitle)
	}
	push, ok := p.Actions(agendaRow)[0].Run(context.Background()).(Push)
	if !ok {
		t.Fatal("Show Agenda entered no level")
	}
	s := &sink{}
	startLevel(t, s, push.Level, nil)
	until(t, s, "Standup", "Dentist")
}

func TestAnEmptyAgendaSaysSo(t *testing.T) {
	now := calendarNow(t)
	p := NewCalendar(shownIn(&fakeCalendar{}), Env{}, nil, func() time.Time { return now }, unlisted(t))
	o, ok := p.Actions(eventRow(t, p, shelllocale.T("launcher-calendar-agenda")))[0].Run(context.Background()).(Stay)
	if !ok || o.Message != shelllocale.T("launcher-calendar-agenda-empty") {
		t.Errorf("an empty agenda: %#v", o)
	}
}

func TestEventsThatCannotBeListedAreReported(t *testing.T) {
	var failed error
	p := NewCalendar(shownIn(&fakeCalendar{err: errors.New("no calendar")}), Env{}, nil, time.Now, func(err error) { failed = err })
	p.Load(t.Context(), func([]Entry) { t.Error("rows were published") })
	if failed == nil {
		t.Error("nothing was reported")
	}
}

// unlisted fails the test for events that could not be listed.
func unlisted(t *testing.T) func(error) {
	return func(err error) { t.Errorf("the events were not listed: %v", err) }
}

// eventRow is the row p publishes titled title.
func eventRow(t *testing.T, p *CalendarSource, title string) Entry {
	t.Helper()
	var rows []Entry
	p.Load(context.Background(), func(e []Entry) { rows = e })
	i := slices.IndexFunc(rows, func(e Entry) bool { return e.Title == title })
	if i < 0 {
		t.Fatalf("no row %q in %d rows", title, len(rows))
	}
	return rows[i]
}

func TestTheCalendarSourceFollowsTheConfigAndItsService(t *testing.T) {
	cfg := config.DefaultsLauncher().Search
	cfg.Providers = []config.LauncherSearchProvider{config.SearchCalendar}
	with := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Calendar: &CalendarDeps{Events: &fakeCalendar{}}}, t.TempDir())
	if len(with.Providers) != 2 {
		t.Errorf("providers %d with calendars", len(with.Providers))
	}
	without := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir())
	if len(without.Providers) != 0 {
		t.Errorf("providers %d without calendars", len(without.Providers))
	}
}
