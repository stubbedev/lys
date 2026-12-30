package service_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/calendar/source"
)

// online are the calendars of the account by their names.
func (w *world) online() map[string]calendarapi.Calendar {
	w.t.Helper()
	out := map[string]calendarapi.Calendar{}
	for _, c := range check[[]calendarapi.Calendar](w.t)(w.Service.Calendars(w.t.Context())) {
		if c.Kind == calendarapi.Online {
			out[c.Look.Name] = c
		}
	}
	return out
}

// The colour of a server that takes no other is only what a calendar begins
// with.
func TestTheColourOfACalendarIsTheUsersOnAServerThatTakesNone(t *testing.T) {
	const theirs, mine = "#0a64c8", "#112233"
	for name, tt := range map[string]struct {
		color, tint string
		later       string
	}{
		"a server that takes one":  {theirs, "", theirs},
		"a server that takes none": {"", theirs, mine},
	} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T, w *world) {
				s := newServer("", calendarapi.Holds{}, "Team")
				s.color, s.tint = tt.color, tt.tint
				a := w.account(s)
				if err := w.SetAccounts(t.Context(), a); err != nil {
					t.Fatal(err)
				}
				w.pass(time.Second)
				c := w.online()["Team"]
				if c.Look.Color != theirs {
					t.Errorf("it begins as %s", c.Look.Color)
				}
				to := c.Look
				to.Color = mine
				check[calendarapi.Token](t)(w.SetLook(t.Context(), c.ID, c.Look, to))
				w.SyncAccount(a[0].ID)
				w.pass(time.Second)
				if got := w.online()["Team"].Look.Color; got != tt.later {
					t.Errorf("listed again it is %s, want %s", got, tt.later)
				}
			})
		})
	}
}

func TestTheServersOfAnAccountDoNotDependOnEachOther(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		lists := newServer("tasks/", calendarapi.Holds{Todos: true}, "Errands", "Old")
		events := newServer("", calendarapi.Holds{Events: true}, "Team")
		if err := w.SetAccounts(ctx, w.account(lists, events)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		names := func(want ...string) {
			t.Helper()
			var got []string
			for name := range w.online() {
				got = append(got, name)
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("the calendars are %q, want %q", got, want)
			}
		}
		names("Errands", "Old", "Team")

		lists.fail(errors.New("the API is off"))
		events.drop("Team")
		w.SyncAccount("work")
		w.pass(time.Second)
		names("Errands", "Old")

		lists.fail(nil)
		lists.drop("tasks/Old")
		w.SyncAccount("work")
		w.pass(time.Second)
		names("Errands")

		if err := w.SetAccounts(ctx, w.account(events)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		names()
		w.logged = nil
	})
}

func TestHowAnAccountStandsIsToldForWhatItIsUsedFor(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		stands := func(events, todos string) {
			t.Helper()
			w.pass(time.Second)
			w.mu.Lock()
			defer w.mu.Unlock()
			if got := [2]string{w.stands[service.Events], w.stands[service.Todos]}; got != [2]string{events, todos} {
				t.Errorf("the account stands %q, want %q and %q", got, events, todos)
			}
		}
		events := newServer("", calendarapi.Holds{Events: true}, "Team")
		if err := w.SetAccounts(t.Context(), w.account(events)); err != nil {
			t.Fatal(err)
		}
		stands("work up-to-date ", "")
		lists := newServer("tasks/", calendarapi.Holds{Todos: true}, "Errands")
		lists.fail(errors.New("the API is off"))
		if err := w.SetAccounts(t.Context(), w.account(lists, events)); err != nil {
			t.Fatal(err)
		}
		stands("work up-to-date ", "work offline the API is off")
		lists.fail(nil)
		w.SyncAccount("work")
		stands("work up-to-date ", "work up-to-date ")
		w.logged = nil
	})
}

func TestANewCalendarGoesToTheServerThatTakesIt(t *testing.T) {
	for name, tt := range map[string]struct {
		asked, holds calendarapi.Holds
		place        string
		refused      error
	}{
		"for todos":      {asked: calendarapi.Holds{Todos: true}, holds: calendarapi.Holds{Todos: true}, place: "tasks/New"},
		"for events":     {asked: calendarapi.Holds{Events: true}, holds: calendarapi.Holds{Events: true}, place: "New"},
		"for whichever":  {holds: calendarapi.Holds{Events: true}, place: "New"},
		"for both alike": {asked: calendarapi.Holds{Events: true, Todos: true}, refused: calendarapi.ErrNotHeld},
	} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T, w *world) {
				servers := []*server{newServer("tasks/", calendarapi.Holds{Todos: true}), newServer("", calendarapi.Holds{Events: true})}
				if err := w.SetAccounts(t.Context(), w.account(servers...)); err != nil {
					t.Fatal(err)
				}
				w.pass(time.Second)
				_, err := w.AddCalendar(t.Context(), calendarapi.NewCalendar{Kind: calendarapi.Online, Account: "work", Name: "New", Holds: tt.asked})
				if !errors.Is(err, tt.refused) {
					t.Fatalf("it is %v, want %v", err, tt.refused)
				}
				made := servers[0].names[tt.place] + servers[1].names[tt.place]
				if tt.refused == nil && (made != "New" || w.online()["New"].Holds != tt.holds) {
					t.Errorf("it is not at %q: %+v", tt.place, w.online())
				}
			})
		})
	}
}

func TestWhatAListLacksIsToldOnce(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		ctx := t.Context()
		plain, full := newServer("tasks/", calendarapi.Holds{Todos: true}, "Errands", "Work"), newServer("", calendarapi.Holds{Todos: true}, "Whole")
		plain.lacks = []source.Detail{source.TimeOfDay, source.Priority}
		if err := w.SetAccounts(ctx, w.account(plain, full)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		add := func(list string, todo calendarapi.Todo) {
			t.Helper()
			check[calendarapi.Changed](t)(w.AddTodo(ctx, calendarapi.Place{List: w.online()[list].ID}, todo, calendarapi.RemindAsGiven))
		}
		told := func(what string, want ...string) {
			t.Helper()
			if !slices.Equal(w.lacks, want) {
				t.Errorf("%s: told %q, want %q", what, w.lacks, want)
			}
		}
		timed := calendarapi.Todo{Summary: "x", Due: calendarapi.At(w.at(3, 18, 0))}
		add("Whole", timed)
		add("Errands", calendarapi.Todo{Summary: "x", Due: calendarapi.DayOf(w.at(3, 0, 0))})
		told("nothing is lacking")
		add("Errands", timed)
		told("a time", "Errands[detail-time detail-priority]")
		add("Errands", calendarapi.Todo{Summary: "x", Priority: 1})
		told("the same list", "Errands[detail-time detail-priority]")
		add("Work", calendarapi.Todo{Summary: "x", Priority: 1})
		told("another list", "Errands[detail-time detail-priority]", "Work[detail-time detail-priority]")
	})
}
