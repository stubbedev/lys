package client

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/ui/widget"
)

// sorting is the order of the todos that stand together.
type sorting uint8

const (
	// asPlaced is the order of the lists, but where the todos are of days.
	asPlaced sorting = iota
	soonest
	mostUrgent
	alphabetic
)

// sortingNames are what a sorting is remembered by and, after calendar-sort-,
// named by.
var sortingNames = []string{asPlaced: "placed", soonest: "day", mostUrgent: "priority", alphabetic: "name"}

// MarshalText implements encoding.TextMarshaler.
func (s sorting) MarshalText() ([]byte, error) {
	return remember.Text(s, sortingNames, "the order of the todos")
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (s *sorting) UnmarshalText(text []byte) error {
	return remember.Parse(text, sortingNames, "the order of the todos", s)
}

func (s sorting) message() string { return "calendar-sort-" + sortingNames[s] }

// sieve lets through the todos that have one of the priorities, are in one of
// the lists and have one of the tags; none of a kind lets all through.
type sieve struct {
	Priorities []todofield.Level        `json:"priorities,omitempty"`
	Lists      []calendarapi.CalendarID `json:"lists,omitempty"`
	Tags       []string                 `json:"tags,omitempty"`
}

func (s sieve) open() bool { return len(s.Priorities)+len(s.Lists)+len(s.Tags) == 0 }

func (s sieve) lets(t calendarapi.Task) bool {
	return (len(s.Priorities) == 0 || slices.Contains(s.Priorities, todofield.LevelOf(t.Todo.Priority))) &&
		(len(s.Lists) == 0 || slices.Contains(s.Lists, t.List)) &&
		(len(s.Tags) == 0 || slices.ContainsFunc(t.Todo.Categories, func(tag string) bool { return slices.Contains(s.Tags, tag) }))
}

// toggled is of with v, or without it if it was there.
func toggled[T comparable](of []T, v T) []T {
	if without := slices.DeleteFunc(slices.Clone(of), func(o T) bool { return o == v }); len(without) < len(of) {
		return without
	}
	return append(slices.Clone(of), v)
}

func (v *todos) sorting() sorting { return v.c.remembered.Value().Sorts[v.filter.scope] }

func (v *todos) sieve() sieve { return v.c.remembered.Value().Sieves[v.filter.scope] }

// chosenFor is chosen with what was chosen for a scope.
func chosenFor[T any](chosen map[todoScope]T, s todoScope, to T) map[todoScope]T {
	out := map[todoScope]T{s: to}
	maps.Copy(out, chosen)
	out[s] = to
	return out
}

func (v *todos) sort(by sorting) {
	v.c.remembered.Change(func(r *Remembered) { r.Sorts = chosenFor(r.Sorts, v.filter.scope, by) })
	v.fill()
}

func (v *todos) sift(by sieve) {
	v.c.remembered.Change(func(r *Remembered) { r.Sieves = chosenFor(r.Sieves, v.filter.scope, by) })
	v.fill()
}

// sifted are those of tasks that the sieve lets through, with their parts.
func (v *todos) sifted(tasks []calendarapi.Task) []calendarapi.Task {
	by := v.sieve()
	if by.open() {
		return tasks
	}
	known := make(map[uidIn]calendarapi.Task, len(tasks))
	for _, t := range tasks {
		known[itselfIn(t)] = t
	}
	var out []calendarapi.Task
	for _, t := range tasks {
		of, there := t, true
		for steps := 0; there && steps <= len(tasks); steps++ {
			if by.lets(of) {
				out = append(out, t)
				break
			}
			of, there = known[parentIn(of)]
		}
	}
	return out
}

// sorted orders tasks as chosen, those that are alike as they were.
func (v *todos) sorted(tasks []calendarapi.Task) {
	by := v.sorting()
	if by == asPlaced && (v.grouping() == byDay || v.byTheDay()) {
		by = soonest
	}
	switch by {
	case soonest:
		slices.SortStableFunc(tasks, v.sooner)
	case mostUrgent:
		slices.SortStableFunc(tasks, func(a, b calendarapi.Task) int { return cmp.Compare(urgency(a), urgency(b)) })
	case alphabetic:
		slices.SortStableFunc(tasks, func(a, b calendarapi.Task) int {
			return strings.Compare(strings.ToLower(a.Todo.Summary), strings.ToLower(b.Todo.Summary))
		})
	}
}

// urgency is less for what is more urgent, and the most for what says nothing.
func urgency(t calendarapi.Task) todofield.Level { return todofield.LevelOf(t.Todo.Priority) - 1 }

func (v *todos) sooner(a, b calendarapi.Task) int {
	from, to := a.Todo.Planned(), b.Todo.Planned()
	switch {
	case from.IsZero() && to.IsZero():
		return 0
	case from.IsZero():
		return 1
	case to.IsZero():
		return -1
	}
	return from.In(v.c.cfg.Zone).Compare(to.In(v.c.cfg.Zone))
}

// arrangeMenu is how the todos on show stand together and are sorted, and which
// of them show.
func (v *todos) arrangeMenu() []widget.MenuItem {
	words, icon := locale.T(), v.c.cfg.Icon
	var sorts []widget.MenuItem
	for s := asPlaced; s <= alphabetic; s++ {
		sorts = append(sorts, todofield.Option(nil, words.Get(s.message()), v.sorting() == s, func() { v.sort(s) }))
	}
	out := []widget.MenuItem{
		{Label: words.Get("calendar-group"), Icon: icon(symbolic.Layers), Items: v.groupMenu()},
		{Label: words.Get("calendar-sort"), Icon: icon(symbolic.ArrowUpDown), Items: sorts},
		widget.MenuSeparator(),
	}
	by := v.sieve()
	check := func(label string, on bool, to sieve) widget.MenuItem {
		return widget.MenuItem{Label: label, Kind: widget.ItemCheck, Checked: on, OnClick: func() { v.sift(to) }}
	}
	var levels, lists, tags []widget.MenuItem
	for _, l := range todofield.Levels {
		to := by
		to.Priorities = toggled(by.Priorities, l)
		levels = append(levels, check(l.Said(), slices.Contains(by.Priorities, l), to))
	}
	for _, k := range v.c.calendars {
		if k.Holds.Todos && k.Look.Shown {
			to := by
			to.Lists = toggled(by.Lists, k.ID)
			lists = append(lists, check(k.Look.Name, slices.Contains(by.Lists, k.ID), to))
		}
	}
	for _, tag := range v.tags() {
		to := by
		to.Tags = toggled(by.Tags, tag)
		tags = append(tags, check(tag, slices.Contains(by.Tags, tag), to))
	}
	out = append(out, widget.MenuItem{Label: words.Get("calendar-todo-priority"), Icon: icon(symbolic.Flag), Items: levels})
	if v.filter.scope != todosOf {
		out = append(out, widget.MenuItem{Label: words.Get("calendar-todo-list"), Icon: icon(symbolic.List), Items: lists})
	}
	if len(tags) > 0 {
		out = append(out, widget.MenuItem{Label: words.Get("calendar-todo-tag"), Icon: icon(symbolic.Tag), Items: tags})
	}
	if !by.open() {
		out = append(out, widget.MenuSeparator(), widget.MenuItem{Label: words.Get("calendar-sift-none"), Icon: icon(symbolic.Close), OnClick: func() { v.sift(sieve{}) }})
	}
	return out
}

// tags are those the todos have, and those that are asked for.
func (v *todos) tags() []string {
	out := slices.Clone(v.sieve().Tags)
	for _, t := range v.tasks {
		out = append(out, t.Todo.Categories...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// showSieve has the labels say what the todos on show are chosen by, each of
// which drops what it says.
func (v *todos) showSieve() {
	by, c := v.sieve(), v.c
	v.sieved.Clear()
	add := func(m todofield.Remark, without sieve) {
		m.Name = i18n.Unisolated(locale.T().Get("calendar-sift-drop", i18n.Str("filter", m.Name)))
		m.Drops = true
		v.sieved.Append(todofield.NewLabel(c.cfg.Metrics, m, func(*widget.Button) { v.sift(without) }))
	}
	for _, l := range by.Priorities {
		to := by
		to.Priorities = toggled(by.Priorities, l)
		add(todofield.LevelRemark(l), to)
	}
	for _, id := range by.Lists {
		to := by
		to.Lists = toggled(by.Lists, id)
		add(c.listRemark(id), to)
	}
	for _, tag := range by.Tags {
		to := by
		to.Tags = toggled(by.Tags, tag)
		add(todofield.TagRemark(tag), to)
	}
	v.sieved.SetVisible(!by.open())
}

// emptiness is why there are no todos to show.
type emptiness uint8

const (
	nothingToDo emptiness = iota
	doneForToday
	nothingThrough
)

var emptyPages = [...]struct{ icon, title, why string }{
	nothingToDo:    {symbolic.Check, "calendar-todos-none", "calendar-todos-none-why"},
	doneForToday:   {symbolic.Coffee, "calendar-todos-none-today", "calendar-todos-none-today-why"},
	nothingThrough: {symbolic.ListFilter, "calendar-todos-none-sifted", "calendar-todos-none-sifted-why"},
}

// emptyView says that there is nothing, and why.
type emptyView struct {
	*widget.Box
	pages [len(emptyPages)]*widget.StatusPage
}

func newEmptyView(c *Client) *emptyView {
	e := &emptyView{Box: widget.NewBox(widget.Column, 0, 0)}
	for i, p := range emptyPages {
		e.pages[i] = widgets.EmptyState(c.cfg.Face(styling.Body), p.icon, locale.T().Get(p.title), locale.T().Get(p.why))
		e.Append(e.pages[i], true)
	}
	return e
}

func (e *emptyView) show(why emptiness) {
	for i, p := range e.pages {
		p.SetVisible(i == int(why))
	}
}

func (v *todos) emptiness() emptiness {
	switch {
	case !v.sieve().open():
		return nothingThrough
	case v.filter.scope == todosToday:
		return doneForToday
	default:
		return nothingToDo
	}
}
