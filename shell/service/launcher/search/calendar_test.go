package search

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/shell/service/calendar"
)

// fakeCalendar holds occurrences and answers Between as the store does,
// counting what it was asked.
type fakeCalendar struct {
	events []calendar.Occurrence
	asked  [][2]time.Time
}

func (f *fakeCalendar) Between(from, until time.Time) []calendar.Occurrence {
	f.asked = append(f.asked, [2]time.Time{from, until})
	var out []calendar.Occurrence
	for _, o := range f.events {
		if o.Start.Before(until) && o.End.After(from) {
			out = append(out, o)
		}
	}
	return out
}

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// calendarFixture is a calendar of an ended event, a call about to
// start, one later in the week without a call, and one past the agenda,
// each in a file of its own under a temporary directory, as of now.
func calendarFixture(t *testing.T, now time.Time) *fakeCalendar {
	t.Helper()
	dir := t.TempDir()
	file := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	return &fakeCalendar{events: []calendar.Occurrence{
		{UID: "ended", Summary: "Breakfast", Start: now.Add(-2 * time.Hour), End: now.Add(-time.Hour), Calendar: "Home", Path: file("ended.ics")},
		{
			UID: "standup", Summary: "Standup", Start: now.Add(10 * time.Minute), End: now.Add(25 * time.Minute), Calendar: "Work", Location: "Room 4",
			Description: "Agenda\nJoin: https://meet.google.com/abc-defg-hij.", Path: file("standup.ics"),
			Attendees: []calendar.Attendee{{Name: "Ann Lee", Addr: "ann@example.org"}, {Addr: "bob@example.org"}},
		},
		{UID: "dentist", Summary: "Dentist", Start: now.Add(50 * time.Hour), End: now.Add(51 * time.Hour), Calendar: "Home", Location: "Main St 1", Path: file("dentist.ics")},
		{UID: "far", Summary: "Conference", Start: now.Add(10 * 24 * time.Hour), End: now.Add(11 * 24 * time.Hour), Calendar: "Work", Path: file("far.ics")},
	}}
}

func calendarNow(t *testing.T) time.Time {
	return time.Date(2026, 12, 14, 9, 50, 0, 0, berlin(t))
}

func TestTheCalendarListsTheComingDaysEventsByTitleLocationAndAttendee(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(t, now)
	s := &sink{}
	e := start(t, s, nil, NewCalendar(cal, Env{}, nil, func() time.Time { return now }))
	e.SetQuery("standup", 1)
	untilHas(t, s, "Standup")
	row := rowTitled(t, s.last(), "Standup").Entry
	when := i18n.T("launcher-calendar-when", i18n.Str("day", i18n.T("launcher-calendar-today")), i18n.Str("start", i18n.Shell().Time(now.Add(10*time.Minute))), i18n.Str("end", i18n.Shell().Time(now.Add(25*time.Minute))))
	if want := when + " · Work · Room 4"; row.Subtitle != want {
		t.Errorf("subtitle %q, want %q", row.Subtitle, want)
	}
	if row.Preview.Text != "Agenda\nJoin: https://meet.google.com/abc-defg-hij." || len(row.Preview.Facts) != 5 {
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
	if from.Location() != time.UTC || !from.Equal(time.Date(2026, 12, 14, 0, 0, 0, 0, berlin(t))) || until.Sub(from) != agendaDays*24*time.Hour {
		t.Errorf("asked from %v until %v, want local midnight as an instant in UTC and %d days", from, until, agendaDays)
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
	start(t, s, nil, NewCalendar(calendarFixture(t, now), Env{}, nil, func() time.Time { return now }))
	until(t, s, "#"+SectionCalendar.Title(), "Standup")
}

func TestACallIsNotSuggestedLongBeforeOrAfterItStarts(t *testing.T) {
	for _, at := range []time.Duration{-time.Hour, 20 * time.Minute} {
		now := calendarNow(t)
		cal := calendarFixture(t, now)
		later := now.Add(at + 10*time.Minute)
		s := &sink{}
		e := start(t, s, nil, NewCalendar(cal, Env{}, nil, func() time.Time { return later }))
		e.SetQuery("", 1)
		waittest.Until(t, func() bool { return s.last().QuerySeq == 1 }, "a frame")
		if rows := s.last().Rows; len(rows) != 0 {
			t.Errorf("%v from its start the call is suggested: %q", -at-10*time.Minute, titles(s.last()))
		}
	}
}

func TestAnEventsActionsJoinCopyOpenAndWrite(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(t, now)
	ran := &spawned{}
	f := newFakeMail(t)
	var toasts []string
	m := mailOf(f, &toasts)
	p := NewCalendar(cal, ran.env(), &m, func() time.Time { return now })
	standup := eventRow(t, p, "Standup")
	actions := p.Actions(standup)
	join := i18n.T("launcher-action-join-call", i18n.Str("service", "Google Meet"))
	want := []string{join, i18n.T("launcher-action-copy-link"), i18n.T("launcher-action-open-in-calendar"), i18n.T("launcher-action-email-attendees")}
	if got := actionTitles(actions); !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	closes(t, actions[0].Run(context.Background()))
	if o, ok := actions[1].Run(context.Background()).(Copy); !ok || o.Text != "https://meet.google.com/abc-defg-hij" {
		t.Errorf("copy link %#v", o)
	}
	closes(t, actions[2].Run(context.Background()))
	if !slices.Equal(ran.opened, []string{"https://meet.google.com/abc-defg-hij", cal.events[1].Path}) {
		t.Errorf("opened %q", ran.opened)
	}
	runEnding(t, actions[3].Run(context.Background()))
	if got := f.noted(); !slices.Equal(got, []string{`compose ["Ann Lee <ann@example.org>" "bob@example.org"] [] tok`}) {
		t.Errorf("mail %q", got)
	}
}

func TestAnEventWithoutACallOrMailOpensInTheCalendarApp(t *testing.T) {
	now := calendarNow(t)
	p := NewCalendar(calendarFixture(t, now), Env{}, nil, func() time.Time { return now })
	if got := actionTitles(p.Actions(eventRow(t, p, "Dentist"))); !slices.Equal(got, []string{i18n.T("launcher-action-open-in-calendar")}) {
		t.Errorf("actions %q", got)
	}
	if got := actionTitles(p.Actions(eventRow(t, p, "Standup"))); slices.Contains(got, i18n.T("launcher-action-email-attendees")) {
		t.Errorf("without mail the actions write to the attendees: %q", got)
	}
}

func TestAnEventDeletedSinceItWasListedSaysSo(t *testing.T) {
	now := calendarNow(t)
	cal := calendarFixture(t, now)
	ran := &spawned{}
	p := NewCalendar(cal, ran.env(), nil, func() time.Time { return now })
	standup := eventRow(t, p, "Standup")
	if err := os.Remove(cal.events[1].Path); err != nil {
		t.Fatal(err)
	}
	for _, a := range p.Actions(standup) {
		o, ok := a.Run(context.Background()).(Failed)
		if !ok || o.Summary != i18n.T("launcher-calendar-event-gone", i18n.Str("event", "Standup")) || !errors.Is(o.Err, os.ErrNotExist) {
			t.Errorf("%s on a deleted event: %#v", a.Title, o)
		}
	}
	if len(ran.opened) != 0 {
		t.Errorf("a deleted event opened %q", ran.opened)
	}
}

func TestTheAgendaListsTheComingDaysInALevel(t *testing.T) {
	now := calendarNow(t)
	p := NewCalendar(calendarFixture(t, now), Env{}, nil, func() time.Time { return now })
	agendaRow := eventRow(t, p, i18n.T("launcher-calendar-agenda"))
	if agendaRow.Subtitle != i18n.T("launcher-calendar-agenda-count", i18n.Int("count", 2)) {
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
	p := NewCalendar(&fakeCalendar{}, Env{}, nil, func() time.Time { return now })
	o, ok := p.Actions(eventRow(t, p, i18n.T("launcher-calendar-agenda")))[0].Run(context.Background()).(Stay)
	if !ok || o.Message != i18n.T("launcher-calendar-agenda-empty") {
		t.Errorf("an empty agenda: %#v", o)
	}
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
	with := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now, Calendar: &fakeCalendar{}}, t.TempDir())
	if len(with.Providers) != 1 {
		t.Errorf("providers %d with calendars", len(with.Providers))
	}
	without := NewRoot(cfg, config.DefaultsPower(), Deps{Getenv: os.Getenv, Now: time.Now}, t.TempDir())
	if len(without.Providers) != 0 {
		t.Errorf("providers %d without calendars", len(without.Providers))
	}
}

func TestMeetingLinksOfEachServiceAreFound(t *testing.T) {
	for text, want := range map[string]meetingLink{
		"https://meet.google.com/abc-defg-hij":                                               {url: "https://meet.google.com/abc-defg-hij", service: "Google Meet"},
		"Click <https://teams.microsoft.com/l/meetup-join/19%3ameeting_X%40thread.v2/0?c=1>": {url: "https://teams.microsoft.com/l/meetup-join/19%3ameeting_X%40thread.v2/0?c=1", service: "Microsoft Teams"},
		"https://teams.live.com/meet/9876543210":                                             {url: "https://teams.live.com/meet/9876543210", service: "Microsoft Teams"},
		"Zoom: https://us02web.zoom.us/j/81234567890?pwd=abc, passcode 1":                    {url: "https://us02web.zoom.us/j/81234567890?pwd=abc", service: "Zoom"},
		"(https://meet.jit.si/OurStandup)":                                                   {url: "https://meet.jit.si/OurStandup", service: "Jitsi Meet"},
		"Agenda https://example.org/doc then https://zoom.us/my/ann.":                        {url: "https://zoom.us/my/ann", service: "Zoom"},
	} {
		got, ok := findMeetingLink(text)
		if !ok || got != want {
			t.Errorf("%q: %+v, %t, want %+v", text, got, ok, want)
		}
	}
}

func TestTextWithoutAJoinLinkHasNone(t *testing.T) {
	for _, text := range []string{
		"", "Room 4", "https://example.org/meet", "http://meet.google.com/abc-defg-hij", "https://meet.google.com/",
		"https://teams.microsoft.com/v2/", "https://evilzoom.us/j/1", "https://zoom.us/pricing", "https://meet.jit.si/",
	} {
		if got, ok := findMeetingLink(text); ok {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

func TestTheLocationsLinkIsJoinedBeforeTheDescriptions(t *testing.T) {
	got, ok := findMeetingLink("https://meet.jit.si/Room", "", "https://meet.google.com/abc-defg-hij")
	if !ok || got.service != "Jitsi Meet" {
		t.Errorf("link %+v", got)
	}
}
