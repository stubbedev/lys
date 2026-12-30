package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

// understood are the names of the labels of a field.
func understood(a *adder) string {
	var out []string
	for i := range a.Labels.Len() {
		out = append(out, widget.Describe(a.Labels.ChildAt(i).Child()).Name)
	}
	return strings.Join(out, "|")
}

// write has text in the field and presses Enter.
func (a *adder) write(text string) {
	a.SetText(text)
	a.OnActivate(text)
}

// menuOf is the menu of the label of a field called name.
func (hs *harness) menuOf(a *adder, name string) (items []widget.MenuItem) {
	hs.t.Helper()
	hs.run(func() {
		for i := range a.Labels.Len() {
			if label := a.Labels.ChildAt(i).Child().(*widget.Button); widget.Describe(label).Name == name {
				items = menutest.Opened(hs.t, a.v.root, label.OnClick)
			}
		}
	})
	return items
}

func TestTheFieldShowsWhatItUnderstood(t *testing.T) {
	for _, c := range []struct{ text, labels, summary string }{
		{"Call Ana", "", "Call Ana"},
		{"Call Ana tomorrow 9:00 !high #work", "High priority|Work|Tomorrow, 09:00", "Call Ana"},
		{"Water the plants every week #garden", "Every week|garden|Today", "Water the plants"},
		{"Lunch at Noma friday", "Noma|Fri, Oct 23", "Lunch"},
		{"Swim #holidays", "holidays", "Swim"},
	} {
		t.Run(c.text, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).start()
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.do(func() { v.add.SetText(c.text) })
			hs.run(func() {
				if got := understood(v.add); got != c.labels {
					t.Errorf("understood %q, want %q", got, c.labels)
				}
			})
			hs.do(func() { v.add.OnActivate(v.add.Text()) })
			hs.run(func() {
				if added := f.todos[len(f.todos)-1]; v.add.Text() != "" || understood(v.add) != "" {
					t.Errorf("%+v was added and %q stays", added, v.add.Text())
				}
			})
			if !slices.ContainsFunc(f.todos, func(t calendarapi.Task) bool { return t.Todo.Summary == c.summary }) {
				t.Errorf("%q was not added", c.summary)
			}
		})
	}
}

func TestTheLabelsOfTheFieldChangeWhatIsAdded(t *testing.T) {
	const text = "Call Ana tomorrow 9:00 !high #work"
	for _, c := range []struct {
		label, option string
		field, labels string
		want          func(calendarapi.Task) bool
	}{
		{
			"Tomorrow, 09:00", "Today", "Call Ana !high #work", "High priority|Work|Today, 09:00",
			func(t calendarapi.Task) bool { return t.Todo.Due.In(zone).Equal(at(21, 9, 0).In(zone)) },
		},
		{
			"Tomorrow, 09:00", "No day", "Call Ana !high #work", "High priority|Work",
			func(t calendarapi.Task) bool { return t.Todo.Due.IsZero() },
		},
		{
			"Tomorrow, 09:00", "Keep as Text", text, "High priority|Work",
			func(t calendarapi.Task) bool {
				return t.Todo.Summary == "Call Ana tomorrow 9:00" && t.Todo.Due.IsZero()
			},
		},
		{
			"High priority", "Low priority", "Call Ana tomorrow 9:00 #work", "Low priority|Work|Tomorrow, 09:00",
			func(t calendarapi.Task) bool { return todofield.LevelOf(t.Todo.Priority) == todofield.Low },
		},
		{
			"Work", "Groceries", "Call Ana tomorrow 9:00 !high", "High priority|Groceries|Tomorrow, 09:00",
			func(t calendarapi.Task) bool { return t.List == groceries },
		},
		{
			"Work", "Keep as Text", text, "High priority|Tomorrow, 09:00",
			func(t calendarapi.Task) bool { return t.Todo.Summary == "Call Ana #work" },
		},
	} {
		t.Run(c.label+" "+c.option, func(t *testing.T) {
			f := aWeek(t)
			hs := newHarness(t, f).start()
			v := hs.todoView(todoFilter{scope: todosAll})
			hs.do(func() { v.add.SetText(text) })
			hs.do(pick(t, hs.menuOf(v.add, c.label), c.option))
			hs.run(func() {
				if got := understood(v.add); v.add.Text() != c.field || got != c.labels {
					t.Errorf("the field has %q and %q", v.add.Text(), got)
				}
				if hs.focused != widget.Widget(v.add.Entry) {
					t.Errorf("the keyboard is on %T", hs.focused)
				}
			})
			known := len(f.todos)
			hs.do(func() { v.add.OnActivate(v.add.Text()) })
			if len(f.todos) != known+1 || !slices.ContainsFunc(f.todos, func(t calendarapi.Task) bool {
				return strings.HasPrefix(t.Todo.Summary, "Call Ana") && c.want(t)
			}) {
				t.Errorf("added %q", f.called("AddTodo"))
			}
		})
	}
}

// Words written after a choice say more than it does, and none of it is left
// for the todo after.
func TestWhatWasChosenYieldsToWords(t *testing.T) {
	f := aWeek(t)
	hs := newHarness(t, f).start()
	v := hs.todoView(todoFilter{scope: todosAll})
	hs.do(func() { v.add.SetText("Call Ana tomorrow") })
	hs.do(pick(t, hs.menuOf(v.add, "Tomorrow"), "Today"))
	hs.do(func() { v.add.SetText("Call Ana friday") })
	hs.run(func() {
		if got := understood(v.add); got != "Fri, Oct 23" {
			t.Errorf("understood %q", got)
		}
	})
	hs.do(func() { v.add.OnActivate(v.add.Text()) })
	hs.do(func() { v.add.SetText("Call Bea") })
	hs.run(func() {
		if got := understood(v.add); got != "" {
			t.Errorf("understood %q of the next", got)
		}
	})
}
