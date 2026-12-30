package client

import (
	"cmp"
	"maps"
	"strings"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/calendar/quickadd"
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
	// labels are what was understood, in line or below.
	line, below *widget.Box
	labels      *widget.FlowBox
	// group is what a todo written here is one of, nil for none.
	group todoGroup
	// page has the todo that one written here is a part of, nil for one by itself.
	page *todoPage
	// literal are the words that mean nothing else, and chosen is what was
	// chosen instead of words.
	literal []string
	chosen  choices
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
	a := &adder{Entry: widget.NewEntry(cfg.Face(styling.Body), 0), v: v, group: group}
	a.AddClass("calendar-todo-add")
	a.SetPlaceholder(t.Get("calendar-todo-add"))
	name := t.Get("calendar-todo-add")
	if group != nil {
		name = i18n.Unisolated(t.Get("calendar-group-add", i18n.Str("group", group.title(v.c))))
	}
	a.SetAccessibleName(name)
	a.OnChanged = a.reads
	a.OnActivate = a.commit
	a.OnEscape = func() bool {
		if a.Text() == "" {
			leave()
		} else {
			a.SetText("")
		}
		return true
	}
	a.labels = wrapped(cfg)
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
	a.page = p
	a.SetPlaceholder(name)
	a.SetAccessibleName(name)
	a.lay()
}

// reading is what is understood of the words in a field.
type reading struct {
	// todo and list are what the words say, "" for a list they do not name.
	todo calendarapi.Todo
	list calendarapi.CalendarID
	// said are the words that were read, by what they are about.
	said map[quickadd.Meaning][]quickadd.Said
}

// choices are what was chosen at the labels of a field in the place of words,
// whose Meaning of has.
type choices struct {
	todo calendarapi.Todo
	list calendarapi.CalendarID
	of   map[quickadd.Meaning]bool
}

// read is what text says, and what was chosen where it does not say otherwise.
func (a *adder) read(text string) reading {
	c := a.v.c
	names, ids := c.lists()
	if a.page != nil {
		names = nil
	}
	entry := c.cfg.Reader.Among(names).Literally(a.literal...).Read(text, c.cfg.Now().In(c.cfg.Zone))
	r := reading{todo: entry.Todo(), list: ids[entry.List], said: map[quickadd.Meaning][]quickadd.Said{}}
	for _, s := range entry.Said {
		r.said[s.Meaning] = append(r.said[s.Meaning], s)
	}
	chose := func(m quickadd.Meaning) bool { return a.chosen.of[m] && len(r.said[m]) == 0 }
	if chose(quickadd.OfWhen) {
		r.todo.Due = a.chosen.todo.Due
	}
	if chose(quickadd.OfRepeat) {
		r.todo.Rule = a.chosen.todo.Rule
	}
	if chose(quickadd.OfPriority) {
		r.todo.Priority = a.chosen.todo.Priority
	}
	if chose(quickadd.OfList) {
		r.list = a.chosen.list
	}
	return r
}

// lists are those that a todo can be added to, by what they are called.
func (c *Client) lists() (names []string, ids map[string]calendarapi.CalendarID) {
	ids = map[string]calendarapi.CalendarID{}
	for _, k := range c.calendars {
		if _, twice := ids[k.Look.Name]; k.Holds.Todos && (listGroup{k.ID}).takes(c) && !twice {
			names = append(names, k.Look.Name)
			ids[k.Look.Name] = k.ID
		}
	}
	return names, ids
}

// joined is what was read as one of the group and of the day on show, where it
// does not say otherwise.
func (a *adder) joined(r reading) (calendarapi.CalendarID, calendarapi.Todo) {
	c, t, in := a.v.c, r.todo, a.v.filter.list
	var usual calendarapi.Todo
	if a.page == nil && a.v.filter.scope == todosToday {
		usual.Due = dayMoment(c.today())
	}
	if a.group != nil {
		usual = a.group.joined(c, usual)
		in = cmp.Or(a.group.into(), in)
	}
	if t.Due.IsZero() && !a.chosen.of[quickadd.OfWhen] {
		t.Due = usual.Due
	}
	if !a.chosen.of[quickadd.OfPriority] {
		t.Priority = cmp.Or(t.Priority, usual.Priority)
	}
	return cmp.Or(r.list, in), t
}

// reads shows what is understood as the labels that the todo will have, each of
// which changes it.
func (a *adder) reads(text string) {
	if text == "" {
		a.literal, a.chosen = nil, choices{}
	}
	a.labels.Clear()
	for _, s := range a.sayings(a.read(text)) {
		a.labels.Append(a.v.label(s.remark, func(at *widget.Button) { a.v.c.menuAt(at, s.menu(at)) }))
	}
	a.lay()
}

// saying is something that was understood, and the menu at it that changes it.
type saying struct {
	remark
	menu func(at widget.Boundser) []widget.MenuItem
}

func (a *adder) sayings(r reading) []saying {
	c, t := a.v.c, r.todo
	var out []saying
	add := func(m quickadd.Meaning, says remark, options func(at widget.Boundser) []widget.MenuItem) {
		out = append(out, saying{says, func(at widget.Boundser) []widget.MenuItem {
			items := options(at)
			if len(r.said[m]) == 0 {
				return items
			}
			if len(items) > 0 {
				items = append(items, widget.MenuSeparator())
			}
			return append(items, widget.MenuItem{Label: locale.T().Get("calendar-todo-literal"), OnClick: func() { a.leave(r.said[m]) }})
		}})
	}
	nothing := func(widget.Boundser) []widget.MenuItem { return nil }
	if t.Location != "" {
		add(quickadd.OfPlace, c.placeRemark(t.Location), nothing)
	}
	if t.Rule != "" {
		add(quickadd.OfRepeat, c.ruleRemark(t.Rule), func(widget.Boundser) []widget.MenuItem {
			return c.rulesMenu(t.Rule, func(rule string) {
				a.choose(quickadd.OfRepeat, r, func(to *choices) { to.todo.Rule = rule })
			})
		})
	}
	if l := levelOf(t.Priority); l != levelNone {
		add(quickadd.OfPriority, c.levelRemark(l), func(widget.Boundser) []widget.MenuItem {
			return levelsMenu(l, func(g todoGroup) {
				a.choose(quickadd.OfPriority, r, func(to *choices) { to.todo.Priority = g.joined(c, t).Priority })
			})
		})
	}
	for _, name := range t.Categories {
		add(quickadd.OfCategory, remark{icon: c.labelIcon(symbolic.Tag), text: name, name: name, tone: toneQuiet}, nothing)
	}
	if r.list != "" {
		add(quickadd.OfList, c.listRemark(r.list), func(widget.Boundser) []widget.MenuItem {
			return c.listsMenu(r.list, func(g todoGroup) {
				a.choose(quickadd.OfList, r, func(to *choices) { to.list = g.into() })
			})
		})
	}
	if !t.Due.IsZero() {
		add(quickadd.OfWhen, c.dayRemark(t.Due), func(at widget.Boundser) []widget.MenuItem {
			return c.daysMenu(t, at, func(g todoGroup) {
				a.choose(quickadd.OfWhen, r, func(to *choices) { to.todo.Due = g.joined(c, t).Due })
			})
		})
	}
	return out
}

// lay has the labels beside what is written where they leave it room, and below
// it where not.
func (a *adder) lay() {
	count := a.labels.Len()
	beside := !a.v.narrow && !a.inColumn() && a.page == nil && count <= labelsBeside
	a.line.Remove(a.labels)
	a.below.Remove(a.labels)
	if beside {
		a.line.AppendAligned(a.labels, false, widget.AlignCenter)
	} else {
		a.below.Append(a.labels, false)
	}
	a.labels.SetVisible(count > 0)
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

// choose has what set chooses stand for the words about m, which are taken out.
func (a *adder) choose(m quickadd.Meaning, r reading, set func(*choices)) {
	written, at := a.Text(), 0
	var kept strings.Builder
	for _, s := range r.said[m] {
		kept.WriteString(written[at:s.From])
		at = s.To
	}
	kept.WriteString(written[at:])
	of := map[quickadd.Meaning]bool{m: true}
	maps.Copy(of, a.chosen.of)
	a.chosen.of = of
	set(&a.chosen)
	a.write(strings.Join(strings.Fields(kept.String()), " "))
}

// leave has the words be part of what the todo is called.
func (a *adder) leave(said []quickadd.Said) {
	written := a.Text()
	for _, s := range said {
		a.literal = append(a.literal, written[s.From:s.To])
	}
	a.write(written)
}

// write has text in the field, and the keyboard after it.
func (a *adder) write(text string) {
	if text == a.Text() {
		a.reads(text)
	} else {
		a.SetText(text)
	}
	a.v.c.focus(a.Entry)
}

// commit adds the todo that was written.
func (a *adder) commit(text string) {
	in, t := a.joined(a.read(text))
	if t.Summary == "" {
		return
	}
	if a.page != nil {
		a.SetText("")
		a.v.c.addTodo(a.page.partAt(), t)
		return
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
