package search

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
)

// plainSpan says when an event is as it is kept.
type plainSpan struct{ plainWords }

func (plainSpan) Span(start, end calendarapi.Moment) string {
	return plainWords{}.Moment(start) + "–" + plainWords{}.Moment(end)
}

// fakeEventStore records what is added and undone, and fails with err.
type fakeEventStore struct {
	added  []string
	undone []calendarapi.Token
	err    error
}

func (f *fakeEventStore) QuickEvent(_ context.Context, to calendarapi.CalendarID, words, locale string) (calendarapi.Changed, error) {
	f.added = append(f.added, string(to)+" "+locale+" "+words)
	return calendarapi.Changed{Undo: "added"}, f.err
}

func (f *fakeEventStore) Undo(_ context.Context, token calendarapi.Token) (calendarapi.Token, error) {
	f.undone = append(f.undone, token)
	return "", nil
}

// writtenTo has new events go to the calendar called Work.
func writtenTo(f *fakeCalendar, store *fakeEventStore) CalendarDeps {
	return CalendarDeps{Events: f, Windows: f, Writing: EventWriting{
		Store: store, Words: plainSpan{}, Locale: "en",
		To: func() *calendarapi.Calendar {
			return &calendarapi.Calendar{ID: "work", Look: calendarapi.Look{Name: "Work"}}
		},
	}}
}

func TestTheWordsOfAnEventAreShownAsTheyAreUnderstood(t *testing.T) {
	a := NewEventAnswer(writtenTo(&fakeCalendar{}, &fakeEventStore{}), nil, clockOf(todosNow))
	for query, want := range map[string]string{
		"event lunch with Ana friday 12:30":         "lunch with Ana · Mar 12 12:30–Mar 12 13:30 · Work",
		"Event Standup every day 9:00-9:15 @Room 2": "Standup · Mar 12 09:00–Mar 12 09:15 · FREQ=DAILY · Room 2 · Work",
		"event Holiday": "Holiday · Mar 11–Mar 12 · Work",
	} {
		rows := a.Answer(query)
		if len(rows) != 1 || rows[0].Title != shelllocale.T("launcher-event-new") || rows[0].Subtitle != want {
			t.Errorf("%q: %+v, want %q", query, rows, want)
		}
	}
}

func TestWhatIsNoEventAnswersNothing(t *testing.T) {
	deps := writtenTo(&fakeCalendar{}, &fakeEventStore{})
	a := NewEventAnswer(deps, nil, clockOf(todosNow))
	for _, q := range []string{"event", "event ", "events today", "event friday 12:30", "lunch friday"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
	deps.Writing.To = func() *calendarapi.Calendar { return nil }
	if rows := NewEventAnswer(deps, nil, clockOf(todosNow)).Answer("event lunch"); rows != nil {
		t.Errorf("with no calendar to add to it answers %q", answerTitles(rows))
	}
}

func TestANewEventIsBegunInCalendarOrAddedAtOnce(t *testing.T) {
	f, store := &fakeCalendar{}, &fakeEventStore{}
	var offers undoingtest.Offers
	a := NewEventAnswer(writtenTo(f, store), offers.Offer, clockOf(todosNow))
	actions := a.Actions(a.Answer("event lunch friday 12:30")[0])
	if got, want := actionTitles(actions), []string{shelllocale.T("launcher-event-new"), shelllocale.T("launcher-action-add-event")}; !slices.Equal(got, want) {
		t.Fatalf("actions %q, want %q", got, want)
	}
	closes(t, actions[0].Run(t.Context()))
	if !slices.Equal(f.begun, []string{"lunch friday 12:30"}) || len(store.added) != 0 {
		t.Errorf("Enter began %q and added %q", f.begun, store.added)
	}
	closes(t, actions[1].Run(t.Context()))
	if !slices.Equal(store.added, []string{"work en lunch friday 12:30"}) || len(f.begun) != 1 {
		t.Errorf("Add began %q and added %q", f.begun[1:], store.added)
	}
	if got, want := offers.Said(), []string{shelllocale.T("undo-added", i18n.Str("what", "lunch"))}; !slices.Equal(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
	if err := offers.Undo(t); err != nil || !slices.Equal(store.undone, []calendarapi.Token{"added"}) {
		t.Errorf("undid %q, %v", store.undone, err)
	}
	f.err, store.err = errors.New("no window"), errors.New("no calendar")
	if o, ok := actions[0].Run(t.Context()).(Failed); !ok || !errors.Is(o.Err, f.err) {
		t.Errorf("a window that is away: %#v", o)
	}
	if o, ok := actions[1].Run(t.Context()).(Failed); !ok || o.Summary != shelllocale.T("launcher-event-not-added") || !errors.Is(o.Err, store.err) {
		t.Errorf("a calendar that is away: %#v", o)
	}
	if len(offers.Said()) != 1 {
		t.Error("what failed is offered to be undone")
	}
}

func TestAnEventIsWrittenInALevel(t *testing.T) {
	p := NewCalendar(writtenTo(&fakeCalendar{}, &fakeEventStore{}), Env{}, nil, clockOf(todosNow), unlisted(t))
	push, ok := p.Actions(eventRow(t, p, shelllocale.T("launcher-event-new")))[0].Run(t.Context()).(Push)
	if !ok {
		t.Fatal("New Event entered no level")
	}
	s := &sink{}
	e := startLevel(t, s, push.Level, nil)
	e.SetQuery("lunch friday 12:30", 1)
	until(t, s, shelllocale.T("launcher-event-new"))
	if got := s.last().Rows[0].Entry.Subtitle; got != "lunch · Mar 12 12:30–Mar 12 13:30 · Work" {
		t.Errorf("reads %q", got)
	}
}
