package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

func TestDeletingWhatWasAssignedAsksWithTheNumberOfOriginals(t *testing.T) {
	document := ical.Assignment{From: ical.OriginDocument, URL: "https://docs.example/1"}
	for name, tt := range map[string]struct {
		parts int
		note  string
	}{
		"one":     {0, "This todo was assigned to you in a document or a chat. Deleting it deletes the original there, which undo does not bring back."},
		"several": {2, "\u20683\u2069 of these todos were assigned to you in a document or a chat. Deleting them deletes the originals there, which undo does not bring back."},
	} {
		for _, agreed := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				fake := aList(t)
				assigned := func(task *calendarapi.Task) { task.Assigned = document }
				fake.todo(groceries, "Review", assigned, func(task *calendarapi.Task) { task.UID = "review" })
				for range tt.parts {
					fake.todo(groceries, "Part", assigned, partOf("review"))
				}
				hs := newHarness(t, fake).start()
				v := hs.todoView(ofGroceries)
				hs.choose(v, "Review")
				hs.key(v.list, xkb.KeyDelete, 0)
				card := hs.popover(t).Content
				said := false
				for _, l := range treetest.All[*widget.Label](card) {
					said = said || l.Text() == tt.note
				}
				if !said {
					t.Errorf("it does not say %q", tt.note)
				}
				if agreed {
					hs.press(t, card, "Delete there too")
				}
				hs.run(func() {
					if gone := !slices.ContainsFunc(fake.todos, func(task calendarapi.Task) bool { return task.UID == "review" }); gone != agreed {
						t.Errorf("agreed: %v, deleted: %v", agreed, gone)
					}
				})
			})
		}
	}
}

func TestMovingWhatWasAssignedToAnotherListAsks(t *testing.T) {
	for _, agreed := range []bool{false, true} {
		fake := aList(t)
		fake.todo(groceries, "Review", func(task *calendarapi.Task) { task.Assigned.From = ical.OriginChat })
		hs := newHarness(t, fake).start()
		hs.todoView(ofGroceries)
		hs.do(func() { hs.c.placeTodo(fake.todos[len(fake.todos)-1], calendarapi.Place{List: workTodos}) })
		card := hs.popover(t).Content
		want := groceries
		if agreed {
			hs.press(t, card, "Move and delete there")
			want = workTodos
		}
		hs.run(func() {
			at := slices.IndexFunc(fake.todos, func(task calendarapi.Task) bool { return task.Todo.Summary == "Review" })
			if got := fake.todos[at].List; got != want {
				t.Errorf("agreed: %v, and it is in %s", agreed, got)
			}
		})
	}
}
