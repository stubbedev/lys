package client

import (
	"cmp"
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/todofield"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// adder is a field that a todo is written in: the one above the todos, or one
// in a group of them.
type adder struct {
	*todofield.Field
	v    *todos
	root *adderRow
	// line and below are where the labels stand.
	line, below *widget.Box
	// group is what a todo written here is one of, nil for none.
	group todoGroup
	// page has the todo that one written here is a part of, nil for one by itself.
	page *todoPage
}

// labelsBeside is how many labels leave room for what is written beside them.
const labelsBeside = 3

// adderRow is a field as a row of the list. The row is made once the list lays
// it out, and only then can the keyboard go there.
type adderRow struct {
	*widget.Box
	group   todoGroup
	arrived func()
}

// Arrange implements widget.Widget.
func (r *adderRow) Arrange(at render.Rect) {
	r.Box.Arrange(at)
	if arrived := r.arrived; arrived != nil {
		r.arrived = nil
		arrived()
	}
}

// becomes implements rowWidget: a field that was opened anew is another.
func (r *adderRow) becomes(todoRow) bool { return r.arrived == nil }

func (r *adderRow) shows() rowName { return rowName{kind: addLine, group: r.group} }

// newAdder is a field for the todos of group; leave is what Escape does in one
// with nothing in it.
func newAdder(v *todos, group todoGroup, leave func()) *adder {
	cfg, t := v.c.cfg, locale.T()
	name := t.Get("calendar-todo-add")
	if group != nil {
		name = i18n.Unisolated(t.Get("calendar-group-add", i18n.Str("group", group.title(v.c))))
	}
	a := &adder{v: v, group: group}
	a.Field = todofield.New(v.c.field, name, a.commit, func() bool { leave(); return true })
	a.OnRead = a.lay
	a.root = &adderRow{group: group, Box: widget.NewBox(widget.Column, 0, 0)}
	gap := cfg.Space(tokens.SpaceSM)
	plus := cfg.Icon(symbolic.Plus)
	plus.AddClass(css.DimLabel)
	a.line = widget.NewBox(widget.Row, gap, 0)
	a.line.AppendAligned(plus, false, widget.AlignCenter)
	a.line.AppendAligned(a.Entry, true, widget.AlignCenter)
	a.below = widget.NewBox(widget.Column, 0, 0)
	a.below.SetPadding(render.Insets{Left: cfg.Px(iconPx) + gap, Bottom: cfg.Space(tokens.SpaceXS)})
	a.root.Append(a.line, false)
	a.root.Append(a.below, false)
	a.lay()
	return a
}

// become has what is written be parts of the todo of p.
func (a *adder) become(p *todoPage) {
	name := locale.T().Get("calendar-todo-part-add")
	a.page, a.Unlisted = p, true
	a.SetPlaceholder(name)
	a.SetAccessibleName(name)
	a.lay()
}

// lists are those that a todo can be added to.
func (c *Client) lists() []calendarapi.Calendar {
	var out []calendarapi.Calendar
	for _, k := range c.calendars {
		if k.Holds.Todos && (listGroup{k.ID}).takes(c) {
			out = append(out, k)
		}
	}
	return out
}

// joined is what was read as one of the group and of the day on show, where it
// does not say otherwise.
func (a *adder) joined() (calendarapi.CalendarID, calendarapi.Todo) {
	c, in := a.v.c, a.v.filter.list
	var usual calendarapi.Todo
	if a.page == nil && a.v.filter.scope == todosToday {
		usual.Due = dayMoment(c.today())
	}
	if a.group != nil {
		usual = a.group.joined(c, usual)
		in = cmp.Or(a.group.into(), in)
	}
	return cmp.Or(a.Read().List, in), a.Or(usual)
}

// lay has the labels beside what is written where they leave it room, and below
// it where not.
func (a *adder) lay() {
	count := a.Labels.Len()
	beside := !a.v.narrow && !a.inColumn() && a.page == nil && count <= labelsBeside
	switch {
	case beside && !slices.Contains(a.line.Children(), widget.Widget(a.Labels)):
		a.below.Remove(a.Labels)
		a.line.AppendAligned(a.Labels, false, widget.AlignCenter)
	case !beside && !slices.Contains(a.below.Children(), widget.Widget(a.Labels)):
		a.line.Remove(a.Labels)
		a.below.Append(a.Labels, false)
	}
	gap := a.v.c.cfg.Space(tokens.SpaceSM)
	var room render.Insets
	if a.page == nil && a.v.layout() == asList {
		room.Left = a.v.c.cfg.Px(gutterW) + gap
		if a.group != nil {
			room.Right = a.v.c.cfg.Px(offerW) + gap
		}
	}
	a.root.SetPadding(room)
	a.below.SetVisible(!beside && count > 0)
}

// inColumn reports whether the field is in a column of the board, where there is
// room for little.
func (a *adder) inColumn() bool { return a.group != nil && a.v.layout() == asBoard }

// commit adds the todo that was written.
func (a *adder) commit() {
	in, t := a.joined()
	if t.Summary == "" {
		return
	}
	if a.page != nil {
		a.SetText("")
		a.v.c.addTodo(a.page.partAt(), t, calendarapi.RemindUsually)
		return
	}
	list, ok := a.v.c.listFor(in)
	if !ok {
		return
	}
	a.SetText("")
	a.v.c.addTodo(a.v.c.endOf(list), t, calendarapi.RemindUsually)
}

// addTo opens the field of a group and has the keyboard there.
func (v *todos) addTo(g todoGroup) {
	v.inline = newAdder(v, g, func() {
		v.inline = nil
		v.c.focus(v.focus())
		v.fill()
	})
	field := v.inline.Entry
	v.inline.root.arrived = func() { v.c.cfg.Host.Invoke(func() { v.c.focus(field) }) }
	delete(v.folded, g)
	v.fill()
	for _, l := range v.lists() {
		l.reveal(rowName{kind: addLine, group: g})
	}
}
