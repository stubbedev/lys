package agenda

import (
	"context"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
)

// Todos are the todos that are open, in the order of their lists.
type Todos struct {
	Open []calendarapi.Task
	// Lists are the lists there are, those that can hold none left out.
	Lists []calendarapi.Calendar
}

// Color is the color of a list, "" for one that is gone.
func (t Todos) Color(list calendarapi.CalendarID) string {
	for _, l := range t.Lists {
		if l.ID == list {
			return l.Look.Color
		}
	}
	return ""
}

// Late reports whether t was planned for a day before the one of now.
func Late(t calendarapi.Task, now time.Time) bool {
	at := t.Todo.Planned()
	return !at.IsZero() && at.In(now.Location()).Before(midnight(now))
}

// OnDay are those of tasks that are for the day of day, by when. Those that are
// late are for the day of now, before the others.
func OnDay(tasks []calendarapi.Task, day, now time.Time) []calendarapi.Task {
	from := midnight(day)
	until, today := from.AddDate(0, 0, 1), from.Equal(midnight(now))
	var out []calendarapi.Task
	for _, t := range tasks {
		at := t.Todo.Planned()
		if at.IsZero() {
			continue
		}
		when := at.In(now.Location())
		if when.Before(until) && (today || !when.Before(from)) {
			out = append(out, t)
		}
	}
	slices.SortStableFunc(out, func(a, b calendarapi.Task) int {
		return a.Todo.Planned().In(now.Location()).Compare(b.Todo.Planned().In(now.Location()))
	})
	return out
}

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func (a *Agenda) openTodos(life context.Context) (Todos, error) {
	ctx, cancel := context.WithTimeout(life, askTimeout)
	defer cancel()
	open, err := a.calendars.OpenTodos(ctx, "")
	if err != nil {
		return Todos{}, err
	}
	calendars, err := a.calendars.Calendars(ctx)
	if err != nil {
		return Todos{}, err
	}
	return Todos{Open: open, Lists: slices.DeleteFunc(calendars, func(c calendarapi.Calendar) bool { return !c.Holds.Todos })}, nil
}
