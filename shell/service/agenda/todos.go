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
	sortByPlan(out, now)
	return out
}

// Plan is open todos by when they are for.
type Plan struct {
	// Late were for a day before today, Today are for this day, and Coming for a
	// later one, each by when. Anytime are for none, in the order of their lists.
	Late, Today, Coming, Anytime []calendarapi.Task
}

// Due is how many are to be done by the end of today.
func (p Plan) Due() int { return len(p.Late) + len(p.Today) }

// PlanOf is tasks by when they are for, at now.
func PlanOf(tasks []calendarapi.Task, now time.Time) Plan {
	var p Plan
	tomorrow := midnight(now).AddDate(0, 0, 1)
	for _, t := range tasks {
		switch at := t.Todo.Planned(); {
		case at.IsZero():
			p.Anytime = append(p.Anytime, t)
		case Late(t, now):
			p.Late = append(p.Late, t)
		case at.In(now.Location()).Before(tomorrow):
			p.Today = append(p.Today, t)
		default:
			p.Coming = append(p.Coming, t)
		}
	}
	for _, group := range [][]calendarapi.Task{p.Late, p.Today, p.Coming} {
		sortByPlan(group, now)
	}
	return p
}

func sortByPlan(tasks []calendarapi.Task, now time.Time) {
	slices.SortStableFunc(tasks, func(a, b calendarapi.Task) int {
		return a.Todo.Planned().In(now.Location()).Compare(b.Todo.Planned().In(now.Location()))
	})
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
