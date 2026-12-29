package client

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	refusedID int64 = 1
	unsentID  int64 = -2
	copiedID  int64 = 3
	todoID    int64 = 4
)

// troubled is a week with changes that did not go through.
func troubled(t *testing.T) *fakeCalendar {
	f := aWeek(t)
	of := func(summary string) calendarapi.Key {
		at := slices.IndexFunc(f.events, func(d calendarapi.Details) bool { return d.Event.Summary == summary })
		return f.events[at].Key
	}
	f.problems = []calendarapi.Problem{
		{ID: refusedID, Kind: calendarapi.Refused, Calendar: workCalendar, Entry: of("Write the report"), Summary: "Write the report", Text: "The recurrence pattern is not valid."},
		{ID: unsentID, Kind: calendarapi.Unsent, Calendar: homeCalendar, Entry: of("Lunch with Ana"), Summary: "Lunch with Ana", Text: "no mail account"},
		{ID: copiedID, Kind: calendarapi.Copied, Calendar: teamCalendar, Entry: of("Demo"), Summary: "Demo"},
		{ID: todoID, Kind: calendarapi.Refused, Calendar: workTodos, Entry: f.todos[0].Key, Todo: true, Summary: "Send the invoice"},
	}
	return f
}

// line is what the status says, and its button.
func (hs *harness) line() (text, verb string) {
	hs.run(func() {
		s := hs.c.status
		if s.root.Visible() {
			text = i18n.Unisolated(s.text.Text())
			if s.button.Visible() {
				verb = s.verb.Text()
			}
		}
	})
	return text, verb
}

func (hs *harness) changed(f func()) {
	hs.fake.mu.Lock()
	f()
	hs.fake.mu.Unlock()
	hs.do(hs.c.Changed)
}

func (hs *harness) problems(t *testing.T) widget.Widget {
	t.Helper()
	hs.do(func() { hs.c.status.button.OnClick() })
	return hs.popover(t).Content
}

func TestWhatDidNotGoThroughIsSaidUntilItIsSettled(t *testing.T) {
	hs := newHarness(t, aWeek(t)).start()
	if text, _ := hs.line(); text != "" {
		t.Errorf("of changes that went through it says %q", text)
	}
	if e := hs.find(t, october(21), "Write the report"); e.Alert != "" {
		t.Errorf("one that went through is marked %q", e.Alert)
	}
	all := troubled(t).problems
	hs.changed(func() { hs.fake.problems = all[:2] })
	if text, verb := hs.line(); text != "2 changes need a look" || verb != "Show" {
		t.Errorf("it says %q, %q", text, verb)
	}
	if e := hs.find(t, october(21), "Write the report"); e.Alert != "The server did not accept this change." {
		t.Errorf("it is marked %q", e.Alert)
	}
	hs.problems(t)
	hs.changed(func() { hs.fake.problems = all[:1] })
	if text, _ := hs.line(); text != "1 change needs a look" || hs.c.problems.rows == nil {
		t.Errorf("once one is settled elsewhere it says %q", text)
	}
	hs.changed(func() { hs.fake.problems = nil })
	if text, _ := hs.line(); text != "" || hs.c.problems.rows != nil {
		t.Errorf("once all are settled elsewhere it says %q, and the list is open %v", text, hs.c.problems.rows != nil)
	}
	if e := hs.find(t, october(21), "Write the report"); e.Alert != "" {
		t.Errorf("a settled one is marked %q", e.Alert)
	}
}

func TestAProblemIsSettledWhereItIsShown(t *testing.T) {
	for name, tt := range map[string]struct {
		id           int64
		press, asked string
		// buttons are all there are, and undo is whether it can be taken back.
		buttons []string
		undo    bool
	}{
		"a refused change again":     {refusedID, "Try Again", "Retry 1", []string{"Try Again", "Undo My Change"}, false},
		"a refused change given up":  {refusedID, "Undo My Change", "Settle 1", []string{"Try Again", "Undo My Change"}, true},
		"a message again":            {unsentID, "Try Again", "Retry -2", []string{"Try Again", "Do Not Send"}, false},
		"a message given up":         {unsentID, "Do Not Send", "Settle -2", []string{"Try Again", "Do Not Send"}, false},
		"a change made on two sides": {copiedID, "OK", "Settle 3", []string{"OK"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := troubled(t)
			f.problems = slices.DeleteFunc(f.problems, func(p calendarapi.Problem) bool { return p.ID != tt.id })
			hs := newHarness(t, f).start()
			card := hs.problems(t)
			var buttons []string
			for _, b := range treetest.All[*widget.Button](card) {
				if !b.HasClass("link") {
					buttons = append(buttons, treetest.First[*widget.Label](t, b).Text())
				}
			}
			if !slices.Equal(buttons, tt.buttons) {
				t.Errorf("it offers %q, want %q", buttons, tt.buttons)
			}
			hs.press(t, card, tt.press)
			method, _, _ := strings.Cut(tt.asked, " ")
			if got := f.called(method); !slices.Equal(got, []string{tt.asked}) {
				t.Errorf("asked %q", got)
			}
			if text, _ := hs.line(); text != "" {
				t.Errorf("it still says %q", text)
			}
			if o := hs.said(); (o.do != nil) != tt.undo {
				t.Fatalf("it offers %+v", o)
			}
			if tt.undo {
				hs.do(hs.said().do)
				hs.do(hs.c.Changed)
				if text, _ := hs.line(); text != "1 change needs a look" {
					t.Errorf("brought back it says %q", text)
				}
			}
		})
	}
}

func TestAProblemThatIsNotSettledStays(t *testing.T) {
	f := troubled(t)
	f.problems = f.problems[:1]
	f.refuse("Settle", errDown)
	hs := newHarness(t, f).start()
	hs.press(t, hs.problems(t), "Undo My Change")
	if text, _ := hs.line(); text != "1 change needs a look" {
		t.Errorf("it says %q", text)
	}
	if o := hs.said(); o.label != "Try Again" {
		t.Errorf("it offers %+v", o)
	}
}

func TestAProblemOpensWhatItIsOf(t *testing.T) {
	hs := newHarness(t, troubled(t)).start()
	hs.press(t, hs.problems(t), "Write the report")
	e := hs.editing(t)
	if e.title.Text() != "Write the report" {
		t.Errorf("it opened %q", e.title.Text())
	}
	hs.press(t, e, "Undo My Change")
	if got := hs.fake.called("Settle"); !slices.Equal(got, []string{"Settle 1"}) {
		t.Errorf("from the event it asked %q", got)
	}
	hs.press(t, hs.problems(t), "Send the invoice")
	hs.run(func() {
		if hs.c.views.kind != todosView {
			t.Error("the todo is not shown in its list")
		}
	})
}

func TestADeletionThatWasRefusedNamesWhatIsGone(t *testing.T) {
	f := aWeek(t)
	f.problems = []calendarapi.Problem{{ID: 1, Kind: calendarapi.Refused, Calendar: workCalendar, Summary: "Offsite"}}
	hs := newHarness(t, f).start()
	var said []string
	for _, l := range treetest.All[*widget.Label](hs.problems(t)) {
		said = append(said, l.Text())
	}
	if want := []string{"Offsite", "The server did not delete this.", "Try Again", "Undo My Change"}; !slices.Equal(said, want) {
		t.Errorf("it says %q, want %q", said, want)
	}
}

func TestTheProblemsAreNamedForAScreenReader(t *testing.T) {
	hs := newHarness(t, troubled(t)).start()
	hs.named(t, "the problems", hs.problems(t))
}
