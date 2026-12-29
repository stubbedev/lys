package client

import (
	"cmp"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// adder is a field that a todo is written in: the one above the todos, or one
// in a group of them.
type adder struct {
	*widget.Entry
	v    *todos
	root *adderRow
	said *widget.Label
	// group is what a todo written here is one of, nil for none.
	group todoGroup
}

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
	a := &adder{Entry: widget.NewEntry(cfg.Face(styling.Body), 0), v: v, group: group}
	a.AddClass("calendar-todo-add")
	a.SetPlaceholder(t.Get("calendar-todo-add"))
	name := t.Get("calendar-todo-add")
	if group != nil {
		name = i18n.Unisolated(t.Get("calendar-group-add", i18n.Str("group", group.title(v.c))))
	}
	a.SetAccessibleName(name)
	a.OnChanged = a.reads
	a.OnActivate = a.write
	a.OnEscape = func() bool {
		if a.Text() == "" {
			leave()
		} else {
			a.SetText("")
		}
		return true
	}
	a.said = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	a.said.AddClass(css.Caption, "calendar-reading")
	a.said.SetVisible(false)
	a.root = &adderRow{group: group, Box: widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)}
	gap := cfg.Space(tokens.SpaceSM)
	plus := cfg.Icon(symbolic.Plus)
	plus.AddClass(css.DimLabel)
	line := widget.NewBox(widget.Row, gap, 0)
	line.AppendAligned(plus, false, widget.AlignCenter)
	line.AppendAligned(a.Entry, true, widget.AlignCenter)
	a.root.SetPadding(render.Insets{Left: cfg.Px(gutterW) + gap})
	a.root.Append(line, false)
	a.root.Append(a.said, false)
	return a
}

// understand is the todo that words say, and one of the group and the day on
// show where they do not say otherwise.
func (a *adder) understand(text string) (t calendarapi.Todo, said bool) {
	c := a.v.c
	read := c.cfg.Reader.Read(text, c.cfg.Now().In(c.cfg.Zone))
	t = read.Todo()
	said = !t.Due.IsZero() || t.Priority != 0 || t.Rule != "" || t.Location != ""
	var usual calendarapi.Todo
	if a.v.filter.scope == todosToday {
		usual.Due = dayMoment(c.today())
	}
	if a.group != nil {
		usual = a.group.joined(c, usual)
	}
	if t.Due.IsZero() {
		t.Due = usual.Due
	}
	t.Priority = cmp.Or(t.Priority, usual.Priority)
	return t, said
}

func (a *adder) reads(text string) {
	t, said := a.understand(text)
	a.said.SetVisible(said)
	if said {
		a.said.SetText(strings.Join(append([]string{title(t.Summary)}, a.v.c.sayTodo(t)...), " · "))
	}
}

// write adds the todo that was written.
func (a *adder) write(text string) {
	t, _ := a.understand(text)
	if t.Summary == "" {
		return
	}
	in := a.v.filter.list
	if a.group != nil {
		in = cmp.Or(a.group.into(), in)
	}
	list, ok := a.v.c.listFor(in)
	if !ok {
		return
	}
	a.SetText("")
	a.v.c.addTodo(a.v.c.endOf(list), t)
}

// addTo opens the field of a group and has the keyboard there.
func (v *todos) addTo(g todoGroup) {
	v.inline = newAdder(v, g, func() {
		v.inline = nil
		v.c.focus(v.list)
		v.fill()
	})
	field := v.inline.Entry
	v.inline.root.arrived = func() { v.c.cfg.Host.Invoke(func() { v.c.focus(field) }) }
	delete(v.folded, g)
	v.fill()
	v.list.reveal(rowName{kind: addLine, group: g})
}
