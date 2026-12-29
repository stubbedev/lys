package gtasks_test

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/gtasks/gtaskstest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
)

func TestATaskSaysWhereItWasAssigned(t *testing.T) {
	const link = "https://docs.example/d/1"
	for surface, want := range map[string]ical.Origin{"DOCUMENT": ical.OriginDocument, "SPACE": ical.OriginChat, "BOARD": ical.OriginOther} {
		t.Run(surface, func(t *testing.T) {
			s := gtaskstest.Start(t, gtaskstest.Behaviour{})
			list, store := s.Add("chores"), itemsynctest.NewStore()
			list.Put("given", gtaskstest.Props{"title": "Review", "assignmentInfo": gtaskstest.Props{"surfaceType": surface, "linkToTask": link}})
			list.Put("own", gtaskstest.Props{"title": "Shop"})
			e := engine(t, client(t, s, always).Remote("chores"), store)
			read := func() map[string]ical.Assignment {
				t.Helper()
				itemsynctest.Sync(t, e)
				records, err := itemsynctest.Records(t.Context(), store)
				if err != nil {
					t.Fatal(err)
				}
				out := map[string]ical.Assignment{}
				for id, r := range records {
					todo, err := ical.ItemTodo(*r.Shown(), time.UTC)
					if err != nil {
						t.Fatal(err)
					}
					out[todo.Summary] = todo.Assigned
					if todo.Summary != "Review" {
						continue
					}
					todo.Priority, todo.Summary = 1, "Review it"
					to, err := ical.WithTodo(*r.Shown(), time.UTC, todo, today)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := e.Edit(t.Context(), id, *r.Shown(), to); err != nil {
						t.Fatal(err)
					}
				}
				return out
			}
			given := ical.Assignment{From: want, URL: link}
			if got := read(); got["Review"] != given || got["Shop"] != (ical.Assignment{}) {
				t.Errorf("they were assigned %+v", got)
			}
			if got := read(); got["Review it"] != given || list.Tasks()["given"]["title"] != "Review it" {
				t.Errorf("once changed they were assigned %+v", got)
			}
			list.Put("given", gtaskstest.Props{"assignmentInfo": nil})
			if got := read(); got["Review it"] != (ical.Assignment{}) {
				t.Errorf("once it is the user's own it was assigned %+v", got)
			}
		})
	}
}

// A task that is made again after it was deleted is not the one that was
// assigned.
func TestACopyOfAnAssignedTaskIsTheUsersOwn(t *testing.T) {
	s := gtaskstest.Start(t, gtaskstest.Behaviour{})
	s.Add("chores")
	made, err := client(t, s, always).Remote("chores").Create(t.Context(), itemsync.Name("one"), todo("SUMMARY:Review", "PRIORITY:1", "X-LYS-ASSIGNED;X-LYS-ORIGIN=chat:https://chat.example/"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ical.ItemTodo(made.Content, time.UTC)
	if err != nil || got.Assigned != (ical.Assignment{}) || got.Priority != 1 {
		t.Errorf("it is %+v, %v", got, err)
	}
}
