package editing

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/calendartest"
	"github.com/stubbedev/lys/calendar/quickadd"
	"github.com/stubbedev/lys/calendar/service"
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/notes/internal/client/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// ada is a contact list of one, or one that does not answer.
type ada struct{ away error }

func (a ada) Search(_ context.Context, words string, _ uint32) ([]contactsapi.Summary, error) {
	if a.away != nil || !strings.HasPrefix("plada", words) {
		return nil, a.away
	}
	return []contactsapi.Summary{{ID: "b/1", Name: "Ada Lovelace", Organization: "Engines"}}, nil
}

// mentioning is a note with everything there is to mention, and its calendar.
func mentioning(t *testing.T, people People) (*harness, *Note, *window, *service.Service) {
	t.Helper()
	h := newHarness(t)
	settings := config.DefaultsCalendar()
	settings.TodoReminder = config.CalendarReminder1Hour
	calendar := calendartest.NewWith(t, now, calendartest.Silent{}, settings)
	h.desk.cfg.Calendar, h.desk.cfg.People, h.desk.cfg.Reader = calendar, people, quickadd.For("en")
	h.Put("work/plan.md", "# Plan\n")
	if _, err := calendar.AddTodo(t.Context(), calendarapi.Place{}, calendarapi.Todo{Summary: "plant a tree"}, calendarapi.RemindAsGiven); err != nil {
		t.Fatal(err)
	}
	at := calendarapi.At(now.Add(time.Hour))
	if _, err := calendar.AddEvent(t.Context(), "", calendarapi.Event{Summary: "Planning", Start: at, End: calendarapi.At(now.Add(2 * time.Hour))}, false); err != nil {
		t.Fatal(err)
	}
	n, w := h.open("# Trip\n\nask \n")
	n.Text.SetCaret(len("Trip\nask "))
	return h, n, w, calendar
}

// mentions are what is offered for typed, under its headings.
func (n *Note) mentions(typed string) map[string][]widget.CommandItem {
	out := map[string][]widget.CommandItem{}
	n.offerMentions(typed, func(groups []widget.CommandGroup) {
		for _, g := range groups {
			if len(g.Items) > 0 {
				out[g.Heading] = g.Items
			}
		}
	})
	return out
}

func TestEverythingWithAWordIsOfferedByItsKind(t *testing.T) {
	h, n, _, _ := mentioning(t, ada{})
	got := n.mentions("pla")
	for key, want := range map[string]string{"notes-mention-people": "Ada Lovelace", "notes-mention-events": "Planning", "notes-mention-todos": "plant a tree", "notes-mention-notes": "Plan"} {
		items := got[locale.T().Get(key)]
		if len(items) != 1 || items[0].Label != want || items[0].Icon == nil {
			t.Errorf("under %s it offers %q, want %q", key, labels(items), want)
			continue
		}
		items[0].OnSelect()
		n.Text.Insert(" ")
	}
	links := map[string]bool{}
	for _, sp := range n.Text.Document().Block(1).Spans {
		if l := sp.Style.Link; !l.IsZero() {
			kind, _, _ := strings.Cut(l.String(), "/")
			links[kind] = true
			if n.desk.linkIcon(l, n.id) == nil {
				t.Errorf("%s shows without an icon", l)
			}
		}
	}
	for _, kind := range []string{"lys:contact", "lys:event", "lys:todo", "work"} {
		if !links[kind] {
			t.Errorf("no %s is linked: %v", kind, links)
		}
	}
	if h.logged.String() != "" {
		t.Errorf("it logs %s", h.logged.String())
	}
}

func TestWhatDoesNotAnswerIsLeftOut(t *testing.T) {
	h, n, _, _ := mentioning(t, ada{away: errors.New("away")})
	got := n.mentions("pla")
	if len(got) != 3 || !strings.Contains(h.logged.String(), "away") {
		t.Errorf("it offers %d kinds and logs %q", len(got), h.logged.String())
	}
}

func TestADayIsLinkedAndRemindsWhenWanted(t *testing.T) {
	_, n, w, calendar := mentioning(t, nil)
	days := locale.T().Get("notes-mention-days")
	if got := n.mentions("")[days]; len(got) != 1 {
		t.Fatalf("before anything is typed it offers %q", labels(got))
	}
	if got := n.mentions("tomorrow")[days]; len(got) != 1 {
		t.Errorf("for a day it offers %q", labels(got))
	}
	if got := n.mentions("tomorrow bread")[days]; len(got) != 0 {
		t.Errorf("for more than a day it offers %q", labels(got))
	}
	got := n.mentions("tomorrow 9:00")[days]
	if len(got) != 2 {
		t.Fatalf("for a time it offers %q", labels(got))
	}
	n.Text.Insert(" Ada ")
	got[1].OnSelect()
	tomorrow := now.AddDate(0, 0, 1)
	if text := n.Text.Document().Markdown(); !strings.Contains(text, "](lys:day/"+tomorrow.Format(time.DateOnly)+")") {
		t.Errorf("the note holds %q", text)
	}
	tasks, err := calendar.OpenTodos(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(tasks, func(d calendarapi.Task) bool { return d.Todo.Summary == "ask Ada" })
	if i < 0 {
		t.Fatalf("there is no todo of it among %+v", tasks)
	}
	due := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 9, 0, 0, 0, now.Location())
	if todo := tasks[i].Todo; todo.Due.Seconds != due.Unix() || !slices.Equal(todo.Alarms, []calendarapi.Alarm{{At: todo.Due}}) || todo.URL != AddressOf(note) {
		t.Errorf("it is %+v", todo)
	}
	w.undo()
	if left, err := calendar.OpenTodos(t.Context(), ""); err != nil || len(left) != len(tasks)-1 {
		t.Errorf("undone there are %d todos, %v", len(left), err)
	}
}

func TestALinkOutOfTheAppsIsNoChip(t *testing.T) {
	h := newHarness(t)
	for _, to := range []string{"https://example.org/a.md", "report.pdf", "mailto:a@b.example"} {
		l, err := richtext.LinkTo(to)
		if err != nil {
			t.Fatal(err)
		}
		if h.desk.linkIcon(l, note) != nil {
			t.Errorf("%s is a chip", to)
		}
	}
}
