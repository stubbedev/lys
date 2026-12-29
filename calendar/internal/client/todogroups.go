package client

import (
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/ui/widget"
)

// grouping is what the todos of a view stand together by.
type grouping uint8

const (
	byNothing grouping = iota
	byList
	byDay
	byPriority
)

// groupingNames are what a grouping is remembered by and, after
// calendar-group-, named by.
var groupingNames = []string{byNothing: "nothing", byList: "list", byDay: "day", byPriority: "priority"}

// MarshalText implements encoding.TextMarshaler.
func (g grouping) MarshalText() ([]byte, error) {
	return remember.Text(g, groupingNames, "what todos stand together by")
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (g *grouping) UnmarshalText(text []byte) error {
	return remember.Parse(text, groupingNames, "what todos stand together by", g)
}

func (g grouping) message() string { return "calendar-group-" + groupingNames[g] }

// usualGroupings are what the todos of a scope stand together by until the user
// chooses.
var usualGroupings = map[todoScope]grouping{todosToday: byDay, todosUpcoming: byDay, todosAll: byList, todosOf: byNothing}

// told is what a heading says of the todos below it, so that they need not.
type told struct{ day, list, priority bool }

// todoGroup is what the todos below a heading have in common. Groups are
// compared: one read anew is the same.
type todoGroup interface {
	title(c *Client) string
	icon(c *Client) *widget.Icon
	tells() told
	// takes reports whether a todo can be made one of the group.
	takes(c *Client) bool
	// joined is t made one of the group.
	joined(c *Client, t calendarapi.Todo) calendarapi.Todo
	// into is the list its todos are in, "" for any.
	into() calendarapi.CalendarID
}

// listGroup are the todos of a list.
type listGroup struct{ id calendarapi.CalendarID }

func (g listGroup) title(c *Client) string {
	k, _ := c.calendar(g.id)
	return k.Look.Name
}

func (g listGroup) icon(c *Client) *widget.Icon { return c.listIcon(g.id, c.cfg.Px(iconPx)) }

func (listGroup) tells() told { return told{list: true} }

func (g listGroup) takes(c *Client) bool {
	k, ok := c.calendar(g.id)
	return ok && !k.ReadOnly
}

func (listGroup) joined(_ *Client, t calendarapi.Todo) calendarapi.Todo { return t }

func (g listGroup) into() calendarapi.CalendarID { return g.id }

// dayGroup are the todos of a day.
type dayGroup struct{ day widget.Date }

func (g dayGroup) title(c *Client) string {
	if g.day == c.today() {
		return locale.T().Get("calendar-today")
	}
	return c.longDay(g.day)
}

func (g dayGroup) icon(c *Client) *widget.Icon {
	icon := c.cfg.Icon(symbolic.Calendar)
	if g.day == c.today() {
		icon.AddClass(toneAccent)
	}
	return icon
}

func (dayGroup) tells() told { return told{day: true} }

func (dayGroup) takes(*Client) bool { return true }

func (g dayGroup) joined(c *Client, t calendarapi.Todo) calendarapi.Todo {
	return planAt(t, onDayOf(t, g.day, c))
}

func (dayGroup) into() calendarapi.CalendarID { return "" }

// spanGroup are the todos of days that are far, of those that went by, or of
// none.
type spanGroup uint8

const (
	spanLate spanGroup = iota
	spanWeek
	spanLater
	spanNever
)

var spanMessages = map[spanGroup]string{
	spanLate: "calendar-todos-late", spanWeek: "calendar-todos-week", spanLater: "calendar-todos-later", spanNever: "calendar-todo-no-day",
}

func (g spanGroup) title(*Client) string { return locale.T().Get(spanMessages[g]) }

func (g spanGroup) icon(c *Client) *widget.Icon {
	icon := c.cfg.Icon(symbolic.Calendar)
	if g == spanLate {
		icon.AddClass(toneLate)
	}
	return icon
}

func (spanGroup) tells() told { return told{} }

// takes is false for the days that went by and for a week that has no more.
func (g spanGroup) takes(c *Client) bool {
	return g != spanLate && (g != spanWeek || c.weekEnd().Compare(c.today().AddDays(1)) > 0)
}

func (g spanGroup) joined(c *Client, t calendarapi.Todo) calendarapi.Todo {
	if day := c.plannedDay(t); g == c.spanOf(day) {
		return t
	}
	switch g {
	case spanWeek:
		return planAt(t, onDayOf(t, c.weekEnd(), c))
	case spanLater:
		return planAt(t, onDayOf(t, c.nextWeek(), c))
	default:
		return planAt(t, calendarapi.Moment{})
	}
}

func (spanGroup) into() calendarapi.CalendarID { return "" }

// weekEnd is the last day of the week it is.
func (c *Client) weekEnd() widget.Date { return c.today().WeekStart(c.names.weekStart).AddDays(6) }

// nextWeek is the first day of the week to come that is not tomorrow.
func (c *Client) nextWeek() widget.Date {
	next := c.weekEnd().AddDays(1)
	if next == c.today().AddDays(1) {
		return next.AddDays(1)
	}
	return next
}

// spanOf is the span that day is in, today and tomorrow in none of their own.
func (c *Client) spanOf(day widget.Date) todoGroup {
	today := c.today()
	switch {
	case day.IsZero():
		return spanNever
	case day.Before(today):
		return spanLate
	case day.Compare(today.AddDays(1)) <= 0:
		return dayGroup{day}
	case day.Compare(c.weekEnd()) <= 0:
		return spanWeek
	default:
		return spanLater
	}
}

// levelGroup are the todos as urgent as each other.
type levelGroup struct{ level level }

func (g levelGroup) title(*Client) string { return locale.T().Get(g.level.message()) }

func (g levelGroup) icon(c *Client) *widget.Icon {
	icon := c.cfg.Icon(symbolic.Flag)
	icon.AddClass(levelTones[g.level])
	return icon
}

func (levelGroup) tells() told { return told{priority: true} }

func (levelGroup) takes(*Client) bool { return true }

func (g levelGroup) joined(_ *Client, t calendarapi.Todo) calendarapi.Todo {
	if levelOf(t.Priority) != g.level {
		t.Priority = levelPriorities[g.level]
	}
	return t
}

func (levelGroup) into() calendarapi.CalendarID { return "" }

// doneGroup are the todos of a list that are done.
type doneGroup struct{}

func (doneGroup) title(*Client) string { return locale.T().Get("calendar-todos-done") }

func (doneGroup) icon(c *Client) *widget.Icon                           { return c.cfg.Icon(symbolic.Check) }
func (doneGroup) tells() told                                           { return told{} }
func (doneGroup) takes(*Client) bool                                    { return false }
func (doneGroup) joined(_ *Client, t calendarapi.Todo) calendarapi.Todo { return t }
func (doneGroup) into() calendarapi.CalendarID                          { return "" }

// receives reports whether a todo can be moved into g: where one can be added,
// and to those that are done, which checks it off.
func (c *Client) receives(g todoGroup) bool { return g == todoGroup(doneGroup{}) || g.takes(c) }

// regroup makes t one of g.
func (c *Client) regroup(t calendarapi.Task, g todoGroup) {
	if g == todoGroup(doneGroup{}) {
		c.setDone(t, true)
		return
	}
	if to := g.into(); to != "" && to != t.List {
		c.placeTodo(t, c.endOf(to))
		return
	}
	if to := g.joined(c, t.Todo); planned(to) != planned(t.Todo) || to.Priority != t.Todo.Priority {
		c.changeTodo(t, to, func() {})
	}
}

// groupOf is the one that t is in, nil where nothing groups them.
func (v *todos) groupOf(t calendarapi.Task) todoGroup {
	switch v.grouping() {
	case byList:
		return listGroup{t.List}
	case byPriority:
		return levelGroup{levelOf(t.Todo.Priority)}
	case byDay:
		day := v.c.plannedDay(t.Todo)
		if v.filter.scope == todosUpcoming && !day.IsZero() {
			return dayGroup{day}
		}
		return v.c.spanOf(day)
	default:
		return nil
	}
}

// groupIn is the one that t stands in: that of what it is a part of where it
// says nothing of its own.
func (v *todos) groupIn(t calendarapi.Task) todoGroup {
	for _, r := range v.rows {
		if r.kind == todoLine && r.task.Key == t.Key {
			return r.group
		}
	}
	return v.groupOf(t)
}

// loose reports whether t says nothing of its own that todos stand together by,
// so that it stays with what it is a part of.
func (v *todos) loose(t calendarapi.Task) bool {
	switch g := v.groupOf(t).(type) {
	case spanGroup:
		return g == spanNever
	case levelGroup:
		return g.level == levelNone
	default:
		return false
	}
}

// groups are the groups there can be, in order, those of rows among them.
func (v *todos) groups(rows []todoRow) []todoGroup {
	switch v.grouping() {
	case byList:
		var out []todoGroup
		for _, k := range v.c.calendars {
			if k.Holds.Todos {
				out = append(out, listGroup{k.ID})
			}
		}
		return out
	case byPriority:
		return []todoGroup{levelGroup{levelHigh}, levelGroup{levelMedium}, levelGroup{levelLow}, levelGroup{levelNone}}
	case byDay:
		if v.filter.scope == todosUpcoming {
			return v.upcomingDays(rows)
		}
		today := v.c.today()
		return []todoGroup{spanLate, dayGroup{today}, dayGroup{today.AddDays(1)}, spanWeek, spanLater, spanNever}
	default:
		return nil
	}
}

// upcomingDays are the days that are plannable and those of rows.
func (v *todos) upcomingDays(rows []todoRow) []todoGroup {
	var days []widget.Date
	for off := range plannable {
		days = append(days, v.c.today().AddDays(off+1))
	}
	for _, r := range rows {
		if g, ok := r.group.(dayGroup); ok {
			days = append(days, g.day)
		}
	}
	slices.SortFunc(days, widget.Date.Compare)
	days = slices.Compact(days)
	out := make([]todoGroup, len(days))
	for i, d := range days {
		out[i] = dayGroup{d}
	}
	return out
}

// grouping is what the todos on show stand together by.
func (v *todos) grouping() grouping {
	g, chosen := v.c.remembered.Value().Groups[v.filter.scope]
	if !chosen {
		g = usualGroupings[v.filter.scope]
	}
	if g == byNothing && v.layout() == asBoard {
		return byDay
	}
	return g
}

// groupings are those that make a difference in a scope, laid out as l.
func groupings(s todoScope, l todoLayout) []grouping {
	var out []grouping
	if l == asList {
		out = append(out, byNothing)
	}
	if s != todosOf {
		out = append(out, byList)
	}
	return append(out, byDay, byPriority)
}
