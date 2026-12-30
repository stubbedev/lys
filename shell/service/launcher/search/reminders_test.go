package search

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/undoing/undoingtest"
)

// fakeReminders records what is added and deleted, and fails with err.
type fakeReminders struct {
	open    []calendarapi.Task
	added   []calendarapi.Todo
	reminds []calendarapi.Remind
	deleted []calendarapi.Key
	offers  undoingtest.Offers
	undone  []calendarapi.Token
	err     error
}

func (f *fakeReminders) AddTodo(_ context.Context, _ calendarapi.Place, t calendarapi.Todo, r calendarapi.Remind) (calendarapi.Changed, error) {
	f.added, f.reminds = append(f.added, t), append(f.reminds, r)
	return calendarapi.Changed{Undo: "added"}, f.err
}

func (f *fakeReminders) OpenTodos(context.Context, calendarapi.CalendarID) ([]calendarapi.Task, error) {
	return slices.Clone(f.open), f.err
}

func (f *fakeReminders) DeleteTodos(_ context.Context, keys []calendarapi.Key, _ calendarapi.Reach) (calendarapi.Token, error) {
	f.deleted = append(f.deleted, keys...)
	return "deleted", f.err
}

func (f *fakeReminders) Undo(_ context.Context, token calendarapi.Token) (calendarapi.Token, error) {
	f.undone = append(f.undone, token)
	return "", nil
}

func reminderNow() time.Time { return timerClock }

func TestAReminderIsATodoWithAnAlarmWhenItIsDue(t *testing.T) {
	for query, want := range map[string]struct {
		label string
		at    time.Time
	}{
		"remind 17:00 call mum":          {"call mum", time.Date(2026, 3, 1, 17, 0, 0, 0, time.UTC)},
		"remind 08:00 run":               {"run", time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)},
		"remind 45m stretch":             {"stretch", timerClock.Add(45 * time.Minute)},
		"remind tomorrow 9:00 call bank": {"call bank", time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)},
		"remind Today 23:30":             {shelllocale.T("launcher-timer-kind-reminder"), time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC)},
		"remind fri 8:15 standup":        {"standup", time.Date(2026, 3, 6, 8, 15, 0, 0, time.UTC)},
		"remind sunday 08:00 run":        {"run", time.Date(2026, 3, 8, 8, 0, 0, 0, time.UTC)},
	} {
		f := &fakeReminders{}
		a := NewReminderAnswer(f, f.offers.Offer, reminderNow)
		rows := a.Answer(query)
		if len(rows) != 1 {
			t.Errorf("%q: rows %q", query, answerTitles(rows))
			continue
		}
		closes(t, a.Actions(rows[0])[0].Run(t.Context()))
		at := calendarapi.At(want.at)
		if len(f.added) != 1 || f.added[0].Summary != want.label || f.added[0].Due != at || !slices.Equal(f.added[0].Alarms, []calendarapi.Alarm{{At: at}}) {
			t.Errorf("%q added %+v, want %q at %v", query, f.added, want.label, want.at)
		}
		if err := f.offers.Undo(t); err != nil || !slices.Equal(f.undone, []calendarapi.Token{"added"}) {
			t.Errorf("%q: the undo undid %q, %v", query, f.undone, err)
		}
		if !slices.Equal(f.reminds, []calendarapi.Remind{calendarapi.RemindAsGiven}) {
			t.Errorf("%q reminds %q, want at its own time alone", query, f.reminds)
		}
	}
}

func TestWhatIsNoReminderAddsNothing(t *testing.T) {
	a := NewReminderAnswer(&fakeReminders{}, nil, reminderNow)
	for _, q := range []string{"remind", "remind noon call", "remind 25:00", "remind tomorrow", "remind tomorrow call", "remind tomorrow 25:00", "remind today 08:00 run", "remind someday 9:00", "timer 10m"} {
		if rows := a.Answer(q); rows != nil {
			t.Errorf("%q answered %q", q, answerTitles(rows))
		}
	}
}

func TestAReminderThatCannotBeAddedSaysSo(t *testing.T) {
	f := &fakeReminders{err: errors.New("no calendar")}
	a := NewReminderAnswer(f, f.offers.Offer, reminderNow)
	o, ok := a.Actions(a.Answer("remind 45m stretch")[0])[0].Run(t.Context()).(Failed)
	if !ok || o.Summary != shelllocale.T("launcher-reminder-not-added") || !errors.Is(o.Err, f.err) {
		t.Errorf("ended as %#v", o)
	}
}

func dueTodo(entry int64, name string, at time.Time, alarms ...calendarapi.Alarm) calendarapi.Task {
	return calendarapi.Task{Key: calendarapi.Key{Entry: entry}, Todo: calendarapi.Todo{Summary: name, Due: calendarapi.At(at), Alarms: alarms}}
}

func TestTheRemindersToComeAreListedWithCancel(t *testing.T) {
	alarm := calendarapi.Alarm{}
	f := &fakeReminders{open: []calendarapi.Task{
		dueTodo(1, "later", timerClock.Add(48*time.Hour), alarm), dueTodo(2, "soon", timerClock.Add(time.Hour), alarm),
		dueTodo(3, "past", timerClock.Add(-time.Hour), alarm), dueTodo(4, "a todo", timerClock.Add(time.Hour)),
		{Key: calendarapi.Key{Entry: 5}, Todo: calendarapi.Todo{Summary: "some day", Alarms: []calendarapi.Alarm{alarm}}},
	}}
	r := NewComingReminders(f, f.offers.Offer, reminderNow, func(err error) { t.Error(err) })
	rows := loaded(t, r)
	if got, want := answerTitles(rows), []string{"soon", "later"}; !slices.Equal(got, want) {
		t.Fatalf("rows %q, want %q", got, want)
	}
	if want := shelllocale.T("launcher-timer-reminds-at", i18n.Str("time", shelllocale.Desktop().Time(timerClock.Add(time.Hour)))); rows[0].Subtitle != want {
		t.Errorf("subtitle %q, want %q", rows[0].Subtitle, want)
	}
	cancel := r.Actions(rows[0])[0]
	if _, ok := cancel.Run(t.Context()).(Reload); !ok || !slices.Equal(f.deleted, []calendarapi.Key{{Entry: 2}}) {
		t.Errorf("cancelling deleted %v", f.deleted)
	}
	if err := f.offers.Undo(t); err != nil || !slices.Equal(f.undone, []calendarapi.Token{"deleted"}) {
		t.Errorf("the undo of it undid %q, %v", f.undone, err)
	}
	if got, want := f.offers.Said(), []string{shelllocale.T("undo-deleted", i18n.Str("what", "soon"))}; !slices.Equal(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
	f.err = calendarapi.ErrNoSuchEntry
	if o, ok := cancel.Run(t.Context()).(Failed); !ok || o.Summary != shelllocale.T("launcher-timer-gone") {
		t.Errorf("a reminder that is gone: %#v", o)
	}
}

func TestRemindersThatCannotBeListedAreReported(t *testing.T) {
	var failed error
	r := NewComingReminders(&fakeReminders{err: errors.New("no calendar")}, nil, reminderNow, func(err error) { failed = err })
	r.Load(t.Context(), func([]Entry) { t.Error("rows were published") })
	if failed == nil {
		t.Error("nothing was reported")
	}
}
