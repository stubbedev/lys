package calendarapi

import "testing"

func TestNewEventsGoToTheUsualCalendarOrTheFirstThatCanHoldThem(t *testing.T) {
	events, todos := Holds{Events: true}, Holds{Todos: true}
	readOnly, tasks := Calendar{ID: "holidays", Holds: events, ReadOnly: true}, Calendar{ID: "tasks", Holds: todos, ForTodos: true}
	home, work := Calendar{ID: "home", Holds: events}, Calendar{ID: "work", Holds: events}
	usual := work
	usual.ForEvents = true
	for name, c := range map[string]struct {
		calendars []Calendar
		want      CalendarID
	}{
		"the usual one": {[]Calendar{readOnly, tasks, home, usual}, "work"},
		"the first":     {[]Calendar{readOnly, tasks, home, work}, "home"},
		"none":          {[]Calendar{readOnly, tasks}, ""},
	} {
		if got, ok := ForNewEvents(c.calendars); got.ID != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q, %v, want %q", name, got.ID, ok, c.want)
		}
	}
	if got, ok := ForNewTodos([]Calendar{home, tasks}); !ok || got.ID != "tasks" {
		t.Errorf("new todos go to %q, %v", got.ID, ok)
	}
}
