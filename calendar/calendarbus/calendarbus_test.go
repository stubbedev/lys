package calendarbus_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendarbus"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/testhome"
	"github.com/stubbedev/lys/lib/waittest"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

var now = time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)

func calendars(t *testing.T) (calendarapi.Client, *dbustest.Bus) {
	t.Helper()
	bus := dbustest.Start(t)
	calendartest.Serve(t, bus.Conn(t), now)
	return calendarapi.NewClient(bus.Conn(t)), bus
}

func plan() calendarapi.Event {
	return calendarapi.Event{
		Summary: "plan", Start: calendarapi.At(now.Add(time.Hour)), End: calendarapi.At(now.Add(2 * time.Hour)), Rule: "FREQ=DAILY;COUNT=5",
		Alarms: []calendarapi.Alarm{{Seconds: -600}}, Categories: []string{"work"}, Status: ical.StatusConfirmed,
	}
}

// Every method of the client is called once, so that what it sends is what the
// service takes, and what that answers is what the client reads.
func TestEveryCallGoesThroughTheBus(t *testing.T) {
	c, _ := calendars(t)
	ctx := t.Context()
	from, to := now, now.Add(48*time.Hour)
	added, err := c.AddEvent(ctx, "", plan(), calendarapi.TellNobody)
	if err != nil {
		t.Fatal(err)
	}
	todo, err := c.AddTodo(ctx, calendarapi.Place{}, calendarapi.Todo{Summary: "milk", Due: calendarapi.DayOf(now)}, calendarapi.RemindAsGiven)
	if err != nil {
		t.Fatal(err)
	}
	all, err := c.Calendars(ctx)
	if err != nil || len(all) != 1 || all[0].Look.Name != calendartest.Name {
		t.Fatalf("calendars: %+v, %v", all, err)
	}
	home := all[0]
	other, err := c.AddCalendar(ctx, calendarapi.NewCalendar{Kind: calendarapi.Local, Name: "Other"})
	if err != nil {
		t.Fatal(err)
	}
	details, err := c.Details(ctx, []calendarapi.Key{added.Key})
	if err != nil || len(details) != 1 || details[0].Event.Summary != "plan" || !slices.Equal(details[0].Event.Categories, []string{"work"}) {
		t.Fatalf("details: %+v, %v", details, err)
	}
	was := details[0].Event
	file, err := c.Export(ctx, home.ID)
	if err != nil {
		t.Fatal(err)
	}
	invitation := invitationTo(t, "me@example.com")
	hidden := home.Look
	hidden.Order = 3

	calls := map[string]func() error{
		"Undo":        func() error { _, err := c.Undo(ctx, other.Undo); return err },
		"Calendars":   func() error { _, err := c.Calendars(ctx); return err },
		"SetLook":     func() error { _, err := c.SetLook(ctx, home.ID, home.Look, hidden); return err },
		"SetDefault":  func() error { _, err := c.SetDefault(ctx, home.ID, calendarapi.Holds{Events: true}); return err },
		"Sync":        func() error { return c.Sync(ctx) },
		"Problems":    func() error { _, err := c.Problems(ctx); return err },
		"Occurrences": func() error { return holds(c.Occurrences(ctx, from, to)) },
		"Next":        func() error { _, found, err := c.Next(ctx, from); return errors.Join(err, mustBe(found)) },
		"ByUID":       func() error { return holds(c.ByUID(ctx, details[0].UID)) },
		"Search":      func() error { return holds(c.Search(ctx, "pla", 5)) },
		"Find": func() error {
			found, err := c.Find(ctx, "xplan", 5)
			return holds(found.Events, errors.Join(err, mustBe(found.Instead != "")))
		},
		"QuickEvent": func() error { _, err := c.QuickEvent(ctx, "", "tea at 15:00", "en"); return err },
		"QuickTodo":  func() error { _, err := c.QuickTodo(ctx, calendarapi.Place{}, "tea", "en"); return err },
		"ChangeEvent": func() error {
			_, err := c.ChangeEvent(ctx, added.Key, calendarapi.All, was, was, calendarapi.TellGuests)
			return err
		},
		"Busy":          func() error { return holds(c.Busy(ctx, []string{""}, from, to)) },
		"Import":        func() error { _, err := c.Import(ctx, "", file); return err },
		"ExportEntries": func() error { return holds(c.ExportEntries(ctx, []calendarapi.Key{added.Key})) },
		"Invitation":    func() error { _, err := c.Invitation(ctx, invitation); return err },
		"Receive":       func() error { return c.Receive(ctx, invitation) },
		"Unanswered":    func() error { _, err := c.Unanswered(ctx); return err },
		"Due":           func() error { _, err := c.Due(ctx); return err },
		"Snooze":        func() error { return c.Snooze(ctx, []int64{}, to) },
		"Dismiss":       func() error { return c.Dismiss(ctx, []int64{}) },
		"OpenTodos":     func() error { return holds(c.OpenTodos(ctx, "")) },
		"DoneTodos":     func() error { _, err := c.DoneTodos(ctx, "", calendarapi.Task{}, 5); return err },
		"TodosWithin":   func() error { return holds(c.TodosWithin(ctx, from.Add(-24*time.Hour), to)) },
		"Todos":         func() error { return holds(c.Todos(ctx, []calendarapi.Key{todo.Key})) },
		"PartsOf":       func() error { _, err := c.PartsOf(ctx, todo.Key); return err },
		"SearchTodos":   func() error { return holds(c.SearchTodos(ctx, "mil", 5)) },
		"PlaceTodo":     func() error { _, err := c.PlaceTodo(ctx, todo.Key, calendarapi.Place{}, calendarapi.Own); return err },
		"ChangeTodo": func() error {
			_, err := c.ChangeTodo(ctx, todo.Key, calendarapi.All, calendarapi.Todo{Summary: "milk"}, calendarapi.Todo{Summary: "oat milk"})
			return err
		},
		"SetDone":   func() error { _, err := c.SetDone(ctx, []calendarapi.Key{todo.Key}, true); return err },
		"MoveEntry": func() error { return named(c.MoveEntry(ctx, added.Key, "none"))(calendarapi.ErrNoSuchCalendar) },
		"RemoveCalendar": func() error {
			return named(c.RemoveCalendar(ctx, "none", calendarapi.Own))(calendarapi.ErrNoSuchCalendar)
		},
		"Settle": func() error { _, err := c.Settle(ctx, 1); return err },
		"Retry":  func() error { return c.Retry(ctx, 1) },
		"Answer": func() error {
			return named(c.Answer(ctx, added.Key, calendarapi.All, ical.Accepted, "yes"))(calendarapi.ErrNotInvited)
		},
		"AnswerMessage": func() error {
			return named(c.AnswerMessage(ctx, invitation, "", ical.Accepted, ""))(calendarapi.ErrNotInvited)
		},
		"DeleteEvent": func() error {
			return named(c.DeleteEvent(ctx, added.Key, "some", calendarapi.TellNobody))(dbusx.ErrInvalidArgs)
		},
		"AssignedTodos": func() error { _, err := c.AssignedTodos(ctx, []calendarapi.Key{todo.Key}); return err },
		"DeleteTodos":   func() error { _, err := c.DeleteTodos(ctx, []calendarapi.Key{todo.Key}, calendarapi.Own); return err },
	}
	before := []string{"AddEvent", "AddTodo", "AddCalendar", "Details", "Export", "Changes"}
	client := reflect.TypeFor[calendarapi.Client]()
	for method := range client.Methods() {
		name := method.Name
		if _, called := calls[name]; !called && !slices.Contains(before, name) {
			t.Errorf("%s is not called", name)
		}
	}
	last := []string{"SetDone", "DeleteTodos"}
	first := slices.DeleteFunc(slices.Sorted(maps.Keys(calls)), func(name string) bool { return slices.Contains(last, name) })
	for _, name := range slices.Concat(first, last) {
		if err := calls[name](); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func mustBe(found bool) error {
	if !found {
		return errors.New("nothing")
	}
	return nil
}

func holds[T any](list []T, err error) error { return errors.Join(err, mustBe(len(list) > 0)) }

func named[T any](_ T, err error) func(error) error {
	return func(want error) error {
		if !errors.Is(err, want) {
			return errors.Join(errors.New("another failure"), err)
		}
		return nil
	}
}

func invitationTo(t *testing.T, address string) []byte {
	t.Helper()
	own, err := ical.New("p", time.UTC, ical.Entry{
		UID: "theirs", Summary: "theirs", Start: ical.At(now.Add(time.Hour)), Organizer: &ical.Person{Address: "ann@example.com"},
		Attendees: []ical.Attendee{{Address: address, Answer: ical.AnswerNeeded}},
	})
	if err != nil {
		t.Fatal(err)
	}
	m, err := own.Invitation(ical.Matter{UID: "theirs", Now: now})
	if err != nil {
		t.Fatal(err)
	}
	return m.Encode()
}

func TestAChangeTicksItsClients(t *testing.T) {
	c, _ := calendars(t)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	ticks, done, err := c.Changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.AddEvent(ctx, "", plan(), calendarapi.TellNobody); err != nil {
		t.Fatal(err)
	}
	waittest.For(t, ticks, "a change")
	stop()
	if err := done(); err != nil && !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestOneServiceHasTheCalendars(t *testing.T) {
	_, bus := calendars(t)
	conn := bus.Conn(t)
	s := calendartest.New(t, now, calendarbus.Signals{Conn: conn, Failed: func(err error) { t.Log(err) }})
	if release, err := calendarbus.Serve(conn, s); !errors.Is(err, dbusx.ErrNameTaken) {
		t.Errorf("another: %v", err)
		release()
	}
}
