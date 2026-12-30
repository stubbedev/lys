package agenda

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/fakeclock"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/testhome"
)

func TestMain(m *testing.M) { testhome.Run(m) }

var may31 = time.Date(2026, 5, 31, 12, 0, 0, 0, time.UTC)

// service answers as lys-calendar does and counts what it is asked.
type service struct {
	mu         sync.Mutex
	events     []calendarapi.Occurrence
	todos      []calendarapi.Task
	err        error
	asked      int
	askedTodos int
	changed    chan struct{}
}

func (s *service) Occurrences(_ context.Context, from, to time.Time) ([]calendarapi.Occurrence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.asked++
	return slices.DeleteFunc(slices.Clone(s.events), func(o calendarapi.Occurrence) bool {
		return !ical.Overlaps(o.Start.In(from.Location()), o.End.In(from.Location()), from, to)
	}), s.err
}

func (s *service) OpenTodos(context.Context, calendarapi.CalendarID) ([]calendarapi.Task, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.askedTodos++
	return slices.Clone(s.todos), s.err
}

func (*service) Calendars(context.Context) ([]calendarapi.Calendar, error) {
	return []calendarapi.Calendar{
		{ID: "events", Holds: calendarapi.Holds{Events: true}},
		{ID: "work", Look: calendarapi.Look{Color: "#3584e4"}, Holds: calendarapi.Holds{Todos: true}},
	}, nil
}

func (s *service) Changes(context.Context) (<-chan struct{}, func() error, error) {
	return s.changed, func() error { return nil }, nil
}

func (s *service) set(err error, events ...calendarapi.Occurrence) {
	s.mu.Lock()
	s.err, s.events = err, events
	s.mu.Unlock()
	s.changed <- struct{}{}
	synctest.Wait()
}

// wall is a clock whose zone the test sets.
type wall struct {
	*fakeclock.Clock
	mu    sync.Mutex
	zone  *time.Location
	zones chan struct{}
}

func (w *wall) Now() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Clock.Now().In(w.zone)
}

func (w *wall) Changes() (<-chan struct{}, func()) { return w.zones, func() {} }

func at(day, hour int, name string) calendarapi.Occurrence {
	start := time.Date(2026, 6, day, hour, 0, 0, 0, time.UTC)
	return calendarapi.Occurrence{Summary: name, Start: calendarapi.At(start), End: calendarapi.At(start.Add(time.Hour))}
}

func days(from, to int, name string) calendarapi.Occurrence {
	day := func(d int) calendarapi.Moment { return calendarapi.DayOf(time.Date(2026, 6, d, 0, 0, 0, 0, time.UTC)) }
	return calendarapi.Occurrence{Summary: name, Start: day(from), End: day(to)}
}

type rig struct {
	*Agenda
	s      *service
	w      *wall
	failed []error
}

func follow(t *testing.T, err error, events ...calendarapi.Occurrence) *rig {
	t.Helper()
	r := &rig{s: &service{events: events, err: err, changed: make(chan struct{})}, w: &wall{Clock: fakeclock.At(may31), zone: time.UTC, zones: make(chan struct{})}}
	r.Agenda = Follow(r.s, r.w, func(err error) { r.failed = append(r.failed, err) })
	synctest.Wait()
	return r
}

// june is what the days of June have, once it was read.
func (r *rig) june(day int) []string {
	r.Month(2026, time.June)
	synctest.Wait()
	var out []string
	for _, e := range r.Month(2026, time.June).Day(day) {
		out = append(out, e.Summary)
	}
	return out
}

func TestADayHasWhatIsOnItInOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil, at(3, 14, "late"), at(3, 9, "early"), days(2, 4, "trip"), days(1, 1, "a day without an end"))
		defer r.Close()
		for day, want := range map[int][]string{1: {"a day without an end"}, 2: {"trip"}, 3: {"trip", "early", "late"}, 4: nil, 0: nil, 32: nil} {
			if got := r.june(day); !slices.Equal(got, want) {
				t.Errorf("June %d has %q, want %q", day, got, want)
			}
		}
	})
}

func TestTheMonthsAreReadOnceUntilTheyChange(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil, at(3, 9, "a"))
		defer r.Close()
		r.june(3)
		r.june(4)
		if r.s.asked != 2 {
			t.Errorf("asked %d times, want for May and June once each", r.s.asked)
		}
		ticks, stop := r.Changes()
		defer stop()
		r.s.set(nil, at(3, 9, "b"))
		select {
		case <-ticks:
		default:
			t.Error("no tick after a change")
		}
		if got := r.june(3); !slices.Equal(got, []string{"b"}) {
			t.Errorf("after the change there is %q", got)
		}
	})
}

func TestAnotherZoneMovesTheEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil, at(3, 23, "a"), days(3, 4, "a day"))
		defer r.Close()
		if got := r.june(3); !slices.Equal(got, []string{"a day", "a"}) {
			t.Fatalf("in UTC June 3 has %q", got)
		}
		r.w.mu.Lock()
		r.w.zone = time.FixedZone("UTC+5", 5*60*60)
		r.w.mu.Unlock()
		r.w.zones <- struct{}{}
		synctest.Wait()
		if on3, on4 := r.june(3), r.june(4); !slices.Equal(on3, []string{"a day"}) || !slices.Equal(on4, []string{"a"}) {
			t.Errorf("in UTC+5 June 3 has %q and June 4 %q", on3, on4)
		}
	})
}

func TestTheNextEventIsTheFirstTheUserGoesTo(t *testing.T) {
	declined, cancelled := at(1, 8, "declined"), at(1, 9, "cancelled")
	declined.Answer, cancelled.Status = ical.Declined, ical.StatusCancelled
	call := at(1, 11, "call")
	call.Location, call.Call.URL = "https://meet.example/a", "https://meet.example/a"
	away := at(2, 9, "dentist")
	away.Location = "Main St 1"
	synctest.Test(t, func(t *testing.T) {
		r := follow(t, nil, days(1, 2, "a day"), declined, cancelled, at(1, 10, "standup"), call, away, at(20, 9, "far"))
		defer r.Close()
		r.june(1)
		for _, c := range []struct {
			now        time.Time
			next, away string
		}{
			{may31, "standup", "dentist"},
			{time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC), "standup", "dentist"},
			{time.Date(2026, 6, 1, 10, 1, 0, 0, time.UTC), "call", "dentist"},
			{time.Date(2026, 6, 2, 9, 0, 0, 0, time.UTC), "dentist", ""},
			{time.Date(2026, 6, 3, 9, 0, 0, 0, time.UTC), "", ""},
			{time.Date(2026, 6, 13, 9, 30, 0, 0, time.UTC), "far", ""},
		} {
			next, _ := r.Next(c.now)
			if next.Summary != c.next {
				t.Errorf("after %v comes %q, want %q", c.now, next.Summary, c.next)
			}
			if away, _ := r.NextAway(c.now); away.Summary != c.away {
				t.Errorf("after %v the user leaves for %q, want %q", c.now, away.Summary, c.away)
			}
		}
	})
}

func TestAServiceThatDoesNotAnswerIsAskedAgainWhenItCameBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		broken := errors.New("no such service")
		r := follow(t, broken)
		defer r.Close()
		r.june(3)
		r.june(3)
		if r.Available() || len(r.failed) != 2 || r.s.asked != 2 {
			t.Errorf("available %v after %v, asked %d times", r.Available(), r.failed, r.s.asked)
		}
		r.s.set(nil, at(3, 9, "a"))
		if got := r.june(3); !r.Available() || !slices.Equal(got, []string{"a"}) {
			t.Errorf("available %v with %q", r.Available(), got)
		}
		r.s.set(broken)
		if got := r.june(3); !slices.Equal(got, []string{"a"}) {
			t.Errorf("events that cannot be read again went: %q", got)
		}
	})
}

func TestACallIsJoinedOrItsLinkCopied(t *testing.T) {
	if got := Commands(calendarapi.Call{}); got != nil {
		t.Errorf("an event without a call offers %+v", got)
	}
	got := Commands(calendarapi.Call{URL: "https://meet.example/a", Service: "Meet"})
	if len(got) != 2 || got[0].Effect != OpenTarget || got[1].Effect != CopyTarget || got[0].Target != got[1].Target {
		t.Errorf("a call offers %+v", got)
	}
}

func TestTheUserIsBusyWithWhatTheyGoTo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		free, asked, called := at(1, 9, "free"), at(1, 9, "asked"), at(1, 9, "called off")
		free.Free, asked.Answer, called.Status = true, ical.AnswerNeeded, ical.StatusCancelled
		r := follow(t, nil, days(1, 2, "holiday"), free, asked, called, at(1, 9, "standup"), at(1, 11, "review"))
		defer r.Close()
		nine := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
		if _, _, known := r.Busy(nine); known {
			t.Error("a month that was not read is known")
		}
		synctest.Wait()
		for _, c := range []struct {
			now     time.Time
			running []string
			changes time.Time
		}{
			{nine.Add(-time.Minute), nil, nine},
			{nine, []string{"standup"}, nine.Add(time.Hour)},
			{nine.Add(time.Hour), nil, nine.Add(2 * time.Hour)},
			{nine.Add(3 * time.Hour), nil, time.Time{}},
		} {
			running, changes, known := r.Busy(c.now)
			var names []string
			for _, e := range running {
				names = append(names, e.Summary)
			}
			if !known || !slices.Equal(names, c.running) || !changes.Equal(c.changes) {
				t.Errorf("at %s: busy with %q until %s, known %v; want %q until %s", c.now, names, changes, known, c.running, c.changes)
			}
		}
	})
}
