package service_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/mediatype"
)

// given is a todo that a document assigned if link says so.
func given(uid, parent, link string) itemsync.Content {
	lines := []string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:x", "BEGIN:VTODO", "UID:" + uid, "SUMMARY:" + uid, "DTSTAMP:20260101T000000Z"}
	if parent != "" {
		lines = append(lines, "RELATED-TO:"+parent)
	}
	if link != "" {
		lines = append(lines, "X-LYS-ASSIGNED;X-LYS-ORIGIN=document:"+link)
	}
	return itemsync.Content{Type: mediatype.Calendar, Data: strings.Join(append(lines, "END:VTODO", "END:VCALENDAR", ""), "\r\n")}
}

func TestTheOriginalOfAnAssignedTodoIsNotDeletedBySurprise(t *testing.T) {
	type done func(*world, map[string]calendarapi.Task, calendarapi.Reach) error
	remove := func(names ...string) done {
		return func(w *world, all map[string]calendarapi.Task, r calendarapi.Reach) error {
			var keys []calendarapi.Key
			for _, name := range names {
				keys = append(keys, all[name].Key)
			}
			_, err := w.DeleteTodos(w.t.Context(), keys, r)
			return err
		}
	}
	place := func(name, list string) done {
		return func(w *world, all map[string]calendarapi.Task, r calendarapi.Reach) error {
			_, err := w.PlaceTodo(w.t.Context(), all[name].Key, calendarapi.Place{List: w.online()[list].ID}, r)
			return err
		}
	}
	for name, tt := range map[string]struct {
		do done
		// says is how many are the reason that it is refused, "" for none.
		says string
		// left is how many todos the server then has, once it was agreed to.
		left int
	}{
		"deleting one":                  {remove("given"), "1 of 1 todos", 3},
		"deleting several":              {remove("given", "own", "other"), "2 of 4 todos", 0},
		"deleting the user's own":       {remove("own"), "", 3},
		"deleting what it is a part of": {remove("other"), "1 of 2 todos", 2},
		"moving it to another list":     {place("given", "Else"), "1 of 1 todos", 3},
		"moving it in its list":         {place("given", "Errands"), "", 4},
		"removing the list": {func(w *world, _ map[string]calendarapi.Task, r calendarapi.Reach) error {
			_, err := w.RemoveCalendar(w.t.Context(), w.online()["Errands"].ID, r)
			return err
		}, "2 of 4 todos", 4},
	} {
		t.Run(name, func(t *testing.T) {
			bubble(t, func(t *testing.T, w *world) {
				s := newServer("", calendarapi.Holds{Todos: true}, "Errands", "Else")
				errands := s.remotes["Errands"]
				for _, c := range [][3]string{{"given", "", "https://docs.example/1"}, {"own"}, {"other"}, {"part", "other", "https://docs.example/2"}} {
					errands.Put(c[0], given(c[0], c[1], c[2]))
				}
				if err := w.SetAccounts(t.Context(), w.account(s)); err != nil {
					t.Fatal(err)
				}
				w.pass(time.Second)
				all := map[string]calendarapi.Task{}
				for _, task := range check[[]calendarapi.Task](t)(w.OpenTodos(t.Context(), "")) {
					all[task.UID] = task
				}
				if got := all["given"].Assigned; got != (ical.Assignment{From: ical.OriginDocument, URL: "https://docs.example/1"}) || all["own"].Assigned != (ical.Assignment{}) {
					t.Fatalf("they are %+v", all)
				}
				if err := tt.do(w, all, "both"); refusedAs(err) == "" {
					t.Errorf("a reach there is none of: %v", err)
				}
				err := tt.do(w, all, calendarapi.Own)
				w.pass(time.Second)
				if tt.says == "" {
					if err != nil {
						t.Errorf("it is refused: %v", err)
					}
				} else {
					if !errors.Is(err, calendarapi.ErrAssigned) || !strings.Contains(err.Error(), tt.says) || len(errands.Contents()) != 4 {
						t.Errorf("it is %v, and the server has %d", err, len(errands.Contents()))
					}
					if err := tt.do(w, all, calendarapi.Originals); err != nil {
						t.Errorf("agreed to it is %v", err)
					}
					w.pass(time.Second)
				}
				if got := len(errands.Contents()); got != tt.left {
					t.Errorf("the server has %d todos, want %d", got, tt.left)
				}
				for _, c := range s.remotes["Else"].Contents() {
					if strings.Contains(c.Data, "X-LYS") {
						t.Errorf("the one in the other list says it was assigned:\n%s", c.Data)
					}
				}
			})
		})
	}
}

func TestTheAssignedAmongTodosAreTold(t *testing.T) {
	bubble(t, func(t *testing.T, w *world) {
		s := newServer("", calendarapi.Holds{Todos: true}, "Errands")
		s.remotes["Errands"].Put("own", given("own", "", ""))
		s.remotes["Errands"].Put("part", given("part", "own", "https://docs.example/2"))
		if err := w.SetAccounts(t.Context(), w.account(s)); err != nil {
			t.Fatal(err)
		}
		w.pass(time.Second)
		for _, task := range check[[]calendarapi.Task](t)(w.OpenTodos(t.Context(), "")) {
			got := check[[]calendarapi.Task](t)(w.AssignedTodos(t.Context(), []calendarapi.Key{task.Key}))
			if len(got) != 1 || got[0].UID != "part" {
				t.Errorf("with %s go the originals of %+v", task.UID, got)
			}
		}
	})
}
