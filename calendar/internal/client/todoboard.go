package client

import (
	"maps"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// columnW is how wide a column of the board is, and columnPeek how much of
	// the one beside it comes into view with it.
	columnW    = 264
	columnPeek = 40
	// headingH is how high the heading of a column is, with a button or without.
	headingH = 36
	// cardLines is how many lines a name has on a card.
	cardLines = 3
)

// todoLayout is how todos are laid out.
type todoLayout uint8

const (
	asList todoLayout = iota
	asBoard
)

// layouts are those there are, as the switch has them.
var layouts = [...]todoLayout{asList, asBoard}

var layoutLooks = [...]struct{ name, message, icon string }{
	asList:  {"list", "calendar-todos-as-list", symbolic.List},
	asBoard: {"board", "calendar-todos-as-board", symbolic.Columns3},
}

var layoutNames = []string{asList: layoutLooks[asList].name, asBoard: layoutLooks[asBoard].name}

// MarshalText implements encoding.TextMarshaler.
func (l todoLayout) MarshalText() ([]byte, error) {
	return remember.Text(l, layoutNames, "how todos are laid out")
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (l *todoLayout) UnmarshalText(text []byte) error {
	return remember.Parse(text, layoutNames, "how todos are laid out", l)
}

// layout is how the todos on show are laid out.
func (v *todos) layout() todoLayout { return v.c.remembered.Value().Layouts[v.filter.scope] }

// layOut has the todos of the scope on show laid out as l from now on.
func (v *todos) layOut(l todoLayout) {
	if l == v.layout() {
		return
	}
	scope := v.filter.scope
	v.c.remembered.Change(func(r *Remembered) {
		chosen := map[todoScope]todoLayout{}
		maps.Copy(chosen, r.Layouts)
		chosen[scope] = l
		r.Layouts = chosen
	})
	v.inline = nil
	v.fill()
	v.c.bar.retitle()
	v.c.focus(v.focus())
}

// board has the todos of each group in a column.
type board struct {
	v       *todos
	root    *widget.Scroll
	deck    *deck
	columns []*column
	// make is newColumn: the actions on todos reach the board, whose columns
	// name those actions, and Go initializes no such ring.
	make func(todoGroup) *column
}

// deck is the columns beside each other. It asks for no height: each column
// scrolls by itself.
type deck struct{ *widget.Box }

// Measure implements widget.Widget.
func (d *deck) Measure(axis widget.Axis, across int) widget.Sizes {
	if axis == widget.Column {
		return widget.Sizes{}
	}
	return d.Box.Measure(axis, across)
}

func newBoard(v *todos) *board {
	cfg := v.c.cfg
	b := &board{v: v, deck: &deck{widget.NewBox(widget.Row, cfg.Space(tokens.SpaceMD), 0)}}
	pad := cfg.Space(tokens.SpaceMD)
	b.deck.SetPadding(render.Insets{Left: pad, Right: pad, Bottom: pad})
	b.root = widget.NewScroll(b.deck)
	b.root.FillX, b.root.FillY = true, true
	b.make = b.newColumn
	return b
}

// column is a group with its cards.
type column struct {
	*widget.Box
	b     *board
	list  *todoList
	count *widget.Label
}

func (b *board) newColumn(g todoGroup) *column {
	v, c, cfg, t := b.v, b.v.c, b.v.c.cfg, locale.T()
	col := &column{Box: widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0), b: b, list: newTodoList(v, g)}
	col.AddClass("calendar-column")
	col.SetSizeRequest(cfg.Px(columnW), 0)
	name := g.title(c)
	col.list.AddClass("calendar-cards")
	col.list.SetAccessibleName(name)
	col.list.OnSelect = func(i int) {
		if i >= 0 {
			b.choose(col.list)
		}
	}
	text := widget.NewLabel(cfg.Face(styling.Body), name, 0)
	text.AddClass(css.Heading)
	text.SetEllipsize(widget.EllipsizeEnd)
	col.count = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	col.count.AddClass(css.Caption, css.DimLabel, css.Numeric)
	head := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	head.SetPadding(render.Insets{Top: cfg.Space(tokens.SpaceXS), Left: cfg.Space(tokens.SpaceSM) + cfg.Space(tokens.SpaceXS), Right: cfg.Space(tokens.SpaceSM)})
	head.SetSizeRequest(0, cfg.Px(headingH))
	head.AppendAligned(g.icon(c), false, widget.AlignCenter)
	head.AppendAligned(text, false, widget.AlignCenter)
	head.AppendAligned(col.count, false, widget.AlignCenter)
	head.Append(widget.NewSpacer(0, 0), true)
	if g.takes(c) {
		adds := i18n.Unisolated(t.Get("calendar-group-add", i18n.Str("group", name)))
		head.AppendAligned(v.quiet(symbolic.Plus, adds, func(*widget.Button) { v.addTo(g) }), false, widget.AlignCenter)
	}
	col.Append(head, false)
	col.Append(widgets.ScrolledList(col.list.List, col.list.menu()), true)
	return col
}

// columns is every group with its todos below it, without their parts, as rows.
func (v *todos) columns(rows []todoRow) []todoRow {
	below := byGroup(rows)
	var out []todoRow
	for _, g := range v.groups(rows) {
		if len(below[g]) > 0 || v.c.receives(g) {
			out = append(out, v.cards(g, below[g])...)
		}
	}
	if v.filter.scope == todosOf {
		out = append(out, v.cards(doneGroup{}, v.finishedRows())...)
	}
	return out
}

func (v *todos) cards(g todoGroup, of []todoRow) []todoRow {
	cards := slices.DeleteFunc(slices.Clone(of), func(r todoRow) bool { return r.depth > 0 })
	out := append([]todoRow{{kind: headLine, group: g, count: len(cards)}}, cards...)
	if v.adds(g) {
		out = append(out, todoRow{kind: addLine, group: g})
	}
	return out
}

func (b *board) lists() []*todoList {
	out := make([]*todoList, len(b.columns))
	for i, col := range b.columns {
		out[i] = col.list
	}
	return out
}

// become has a column for each heading of rows, with what is below it.
func (b *board) become(rows []todoRow, anew bool) {
	known := map[todoGroup]*column{}
	if !anew {
		for _, col := range b.columns {
			known[col.list.group] = col
		}
	}
	var now []*column
	for len(rows) > 0 {
		head := rows[0]
		end := 1
		for end < len(rows) && rows[end].kind != headLine {
			end++
		}
		col, ok := known[head.group]
		if !ok {
			col = b.make(head.group)
		}
		col.count.SetText(strconv.Itoa(head.count))
		col.list.become(rows[1:end:end], false)
		now, rows = append(now, col), rows[end:]
	}
	if slices.Equal(now, b.columns) {
		return
	}
	b.columns = now
	b.deck.Clear()
	for _, col := range now {
		b.deck.Append(col, false)
	}
}

// choose has l be the one column that has a card chosen.
func (b *board) choose(l *todoList) {
	for _, col := range b.columns {
		if col.list != l {
			col.list.UnselectAll()
		}
	}
}

func (b *board) index(l *todoList) int {
	return slices.IndexFunc(b.columns, func(col *column) bool { return col.list == l })
}

// cross has the keyboard go from l to the column so many on that has cards.
func (b *board) cross(l *todoList, by int) {
	for at := b.index(l) + by; at >= 0 && at < len(b.columns); at += by {
		if to := b.columns[at]; len(to.list.rows) > 0 {
			to.list.Select(min(max(l.Selected(), 0), len(to.list.rows)-1))
			b.v.c.focus(to.list)
			to.reveal()
			return
		}
	}
}

// carry moves t from l to the next column that takes it.
func (b *board) carry(l *todoList, t calendarapi.Task, by int) {
	for at := b.index(l) + by; at >= 0 && at < len(b.columns); at += by {
		to := b.columns[at]
		if !t.ReadOnly && b.v.c.receives(to.list.group) {
			b.v.c.regroup(t, to.list.group)
			to.reveal()
			return
		}
	}
}

// reveal scrolls to the column, and to some of those beside it.
func (col *column) reveal() {
	at, peek := col.Bounds(), col.b.v.c.cfg.Px(columnPeek)
	widget.RevealRect(col, render.Rect{X: at.X - peek, Y: at.Y, W: at.W + 2*peek, H: at.H})
}

// newCard is a todo of the board: its name over several lines, and what else
// there is to say of it below.
func newCard(l *todoList, r todoRow) *taskRow {
	w, v, cfg := newTodoWidget(l, r), l.v, l.v.c.cfg
	gap := cfg.Space(tokens.SpaceSM)
	card := widget.NewBox(widget.Column, cfg.Space(tokens.SpaceXS), 0)
	card.AddClass(css.Card)
	card.SetPadding(render.UniformInsets(gap))
	w.name.SetWrap(true)
	w.name.SetMaxLines(cardLines)
	top := widget.NewBox(widget.Row, gap, 0)
	line := w.more.Measure(widget.Column, widget.Unknown).Nat
	top.AppendAligned(centred(w.check, line), false, widget.AlignStart)
	top.AppendAligned(centred(w.name, line), true, widget.AlignStart)
	top.AppendAligned(w.more, false, widget.AlignStart)
	card.Append(top, false)
	if note := w.note(); note != nil {
		card.Append(note, false)
	}
	if said := v.labels(r); len(said) > 0 {
		labels := wrapped(cfg)
		for _, s := range said {
			labels.Append(s)
		}
		card.Append(labels, false)
	}
	w.line.SetPadding(render.Insets{Bottom: gap})
	w.line.Append(card, false)
	return w
}

// centred is w with its first line in the middle of one so high.
func centred(w widget.Widget, line int) *widget.Box {
	box := widget.NewBox(widget.Column, 0, 0)
	box.SetPadding(render.Insets{Top: max(0, line-w.Measure(widget.Column, widget.Unknown).Nat) / 2})
	box.Append(w, false)
	return box
}

// wrapped is a box for labels, which go on below where the line ends.
func wrapped(cfg Config) *widget.FlowBox {
	gap := cfg.Space(tokens.SpaceXS)
	return widget.NewWrapBox(gap, gap, widget.JustifyStart)
}
