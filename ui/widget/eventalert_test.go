package widget

import (
	"strings"
	"testing"
)

// What is wrong with an event is marked in every view, and said to who points
// at it or has it read; nothing is of one with nothing wrong.
func TestWhatIsWrongWithAnEventIsMarkedAndSaid(t *testing.T) {
	const wrong = "not saved"
	d := &diary{events: []Event{
		{ID: "good", Title: "Good", When: octoberAt(t, 21, "09:00", "10:00")},
		{ID: "bad", Title: "Bad", When: octoberAt(t, 21, "11:00", "12:00"), Alert: wrong},
		{ID: "long", Title: "A long one", When: octoberAt(t, 21, "13:00", "16:00"), Alert: wrong},
		{ID: "todo", Title: "Todo", When: EventDays{october(21), october(21)}, Todo: TodoOpen, Alert: wrong},
	}}
	g := NewTimeGrid(diaryText(t), diarySource(t, d), october(19), 7)
	m := NewMonthGrid(diaryText(t), diarySource(t, d), october(21))
	a := NewAgendaList(diaryText(t), diarySource(t, d), october(21))
	for name, w := range map[string]Widget{"week": g, "month": m, "agenda": a} {
		t.Run(name, func(t *testing.T) {
			newStage(t, stillClock(), w, 1200, 900)
			seen := map[EventID]bool{}
			var visit func(Widget)
			visit = func(w Widget) {
				if v, ok := w.(*eventView); ok {
					seen[v.event.ID] = true
					is := v.event.Alert != ""
					if v.alert.Empty() == is {
						t.Errorf("%s has the mark %+v", v.event.ID, v.alert)
					}
					for _, line := range v.lines {
						if is && !line.box().Intersect(v.alert).Empty() {
							t.Errorf("the mark %+v of %s lies on its text %+v", v.alert, v.event.ID, line)
						}
					}
					if got := strings.HasSuffix(Describe(v).Description, ", "+wrong); got != is {
						t.Errorf("%s reads %q", v.event.ID, Describe(v).Description)
					}
					if got := hoverTitle(v, "") == wrong; got != is {
						t.Errorf("%s says %q under the pointer", v.event.ID, hoverTitle(v, ""))
					}
					if is && v.event.Todo != TodoNone && !v.check.Intersect(v.alert).Empty() {
						t.Errorf("the mark %+v lies on the circle %+v", v.alert, v.check)
					}
				}
				for _, k := range AppendAccessibleChildren(w, nil) {
					visit(k)
				}
			}
			visit(w)
			if len(seen) != len(d.events) {
				t.Errorf("there are %v", seen)
			}
		})
	}
}
