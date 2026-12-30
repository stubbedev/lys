package search

import (
	"testing"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/shell/service/agenda"
)

func TestWhatIsFoundHasAnAddress(t *testing.T) {
	now := calendarNow(t)
	events := NewCalendar(shownIn(calendarFixture(now)), Env{}, nil, clockOf(now), unlisted(t))
	todos := someTodos()
	todos.Open[1].UID = "train@example.org"
	open := NewTodos(todos.deps(), nil, clockOf(todosNow), unlisted(t))
	store := newNoteStore(t)
	store.Put("trips/plan b.md", "# Plan B")
	notes := NewNotes(store, Env{}, nil, nil)
	people := contactsOf(newFakeBook(), nil)
	for want, offered := range map[string][]Action{
		"lys:event/standup":          events.Actions(eventRow(t, events, "Standup")),
		"lys:todo/train@example.org": open.Actions(Entry{Data: todos.Open[1]}),
		"lys:note/trips/plan%20b.md": notes.Actions(loaded(t, notes)[1]),
		"lys:contact/grace":          people.Actions(personEntry(personOf(cardGrace))),
	} {
		if o, ok := actionTitled(t, offered, shelllocale.T("launcher-action-copy-link")).Run(t.Context()).(Copy); !ok || o.Text != want {
			t.Errorf("Copy Link gave %#v, want %q", o, want)
		}
	}
	gone := agenda.EventOf(calendarapi.Occurrence{UID: "gone"}, now.Location())
	if o, ok := actionTitled(t, events.Actions(Entry{Data: calendarEvent{Event: gone}}), shelllocale.T("launcher-action-copy-link")).Run(t.Context()).(Failed); !ok {
		t.Errorf("an event that is gone gave %#v", o)
	}
}
