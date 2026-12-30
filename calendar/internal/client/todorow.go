package client

import (
	"reflect"
	"strconv"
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
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// The tones of a label and of an icon, which are classes.
const (
	toneAccent = css.Accent
	toneLate   = css.Error
	toneMedium = css.Warning
	toneQuiet  = css.DimLabel
)

var levelTones = [...]string{levelNone: toneQuiet, levelHigh: toneLate, levelMedium: toneMedium, levelLow: toneQuiet}

// classOffer is what a row offers where the pointer or the keyboard is.
const classOffer = "calendar-todo-offer"

const (
	// iconPx is the size of an icon in a heading and labelIconPx in a label.
	iconPx      = 16
	labelIconPx = 13
	// gutterW is the room left of a todo and of a heading, for the grip and
	// for the arrow that folds.
	gutterW = 20
	// todoRowH is the least height of a todo and of the heading of a group.
	todoRowH = 34
	// offerW is the room of what a row offers right of it.
	offerW = 28
	// longLabel is how many characters a label has room for.
	longLabel = 24
)

// rowWidget is what the list shows a row with.
type rowWidget interface {
	widget.Widget
	// becomes has the widget show r, and reports whether it can without being
	// made anew.
	becomes(r todoRow) bool
	// shows is the row it is of.
	shows() rowName
}

func sameRow(a, b todoRow) bool { return reflect.DeepEqual(a, b) }

// headingRow is the heading of a group, which folds what is below it.
type headingRow struct {
	*widget.Box
	v *todos
	r todoRow
}

func newHeadingRow(v *todos, r todoRow) *headingRow {
	c, cfg, t := v.c, v.c.cfg, locale.T()
	h := &headingRow{Box: widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0), v: v, r: r}
	above := cfg.Space(tokens.SpaceMD)
	h.SetPadding(render.Insets{Top: above})
	h.SetSizeRequest(0, above+cfg.Px(todoRowH))
	arrow, opens := symbolic.ChevronDown, widget.ExpansionExpanded
	if r.folded {
		arrow, opens = symbolic.ChevronRight, widget.ExpansionCollapsed
	}
	fold := cfg.Icon(arrow)
	fold.AddClass(css.DimLabel)
	if !r.folded {
		fold.AddClass(classOffer)
	}
	name := r.group.title(c)
	text := widget.NewLabel(cfg.Face(styling.Body), name, 0)
	text.AddClass(css.Heading)
	text.SetEllipsize(widget.EllipsizeEnd)
	h.AppendAligned(v.gutter(fold), false, widget.AlignCenter)
	h.AppendAligned(r.group.icon(c), false, widget.AlignCenter)
	h.AppendAligned(text, false, widget.AlignCenter)
	if r.count > 0 {
		count := widget.NewLabel(cfg.Face(styling.Caption), strconv.Itoa(r.count), 0)
		count.AddClass(css.Caption, css.DimLabel, css.Numeric)
		h.AppendAligned(count, false, widget.AlignCenter)
	}
	h.Append(widget.NewSpacer(0, 0), true)
	if r.group.takes(c) {
		adds := i18n.Unisolated(t.Get("calendar-group-add", i18n.Str("group", name)))
		plus := v.quiet(symbolic.Plus, adds, func(*widget.Button) { v.addTo(r.group) })
		plus.AddClass(classOffer)
		h.AppendAligned(plus, false, widget.AlignCenter)
	}
	h.SetAccessibleName(i18n.Unisolated(t.Get("calendar-group-said", i18n.Str("group", name), i18n.Int("count", int64(r.count)))))
	h.SetAccessibleExpansion(opens)
	return h
}

func (h *headingRow) becomes(r todoRow) bool { return sameRow(h.r, r) }

func (h *headingRow) shows() rowName { return h.r.name() }

// ClickAt implements widget.Clicker.
func (h *headingRow) ClickAt(widget.Point) { h.v.fold(h.r) }

// DragsAt implements widget.DragHandler.
func (*headingRow) DragsAt(widget.Point) bool { return false }

// gutter is w in the room left of a row.
func (v *todos) gutter(w widget.Widget) *widget.Box {
	room := widget.NewBox(widget.Row, 0, 0)
	room.SetSizeRequest(v.c.cfg.Px(gutterW), 0)
	room.AppendAligned(w, true, widget.AlignCenter)
	return room
}

// quiet is a button with an icon that does something at itself.
func (v *todos) quiet(icon, name string, do func(at *widget.Button)) *widget.Button {
	image := v.c.cfg.Icon(icon)
	image.AddClass(css.DimLabel)
	b := widget.NewButton(image, 0, 0)
	b.AddClass(css.Ghost, css.Icon, css.Small)
	b.SetTooltip(name)
	b.SetAccessibleName(name)
	b.SetFocusOnClick(false)
	b.OnClick = func() { do(b) }
	return b
}

// taskRow is a todo in one line: its circle, its name, and what else there is
// to say of it as labels.
type taskRow struct {
	*widget.Box
	l     *todoList
	r     todoRow
	line  *widget.Box
	check *widget.CheckButton
	name  *widget.Label
	more  *widget.Button
}

// circle is what checks t off, in the color of its list.
func (c *Client) circle(t calendarapi.Task) *widget.CheckButton {
	k, _ := c.calendar(t.List)
	check := widget.NewCheckButton(t.Done != 0)
	check.AddClass("calendar-todo-check")
	check.SetColor(c.book.color(k.Look.Color))
	check.SetAccessibleName(title(t.Todo.Summary))
	check.SetEnabled(!t.ReadOnly)
	return check
}

func (c *Client) todoName(t calendarapi.Task) *widget.Label {
	name := widget.NewLabel(c.cfg.Face(styling.Body), title(t.Todo.Summary), 0)
	name.AddClass("calendar-todo-name")
	name.SetEllipsize(widget.EllipsizeEnd)
	return name
}

// newTodoWidget is what a row of a todo and its card are put together from, on a
// line that is empty yet.
func newTodoWidget(l *todoList, r todoRow) *taskRow {
	v, c, cfg, t := l.v, l.v.c, l.v.c.cfg, r.task
	w := &taskRow{Box: widget.NewBox(widget.Column, 0, 0), l: l, r: r, line: widget.NewBox(widget.Column, 0, 0)}
	w.check, w.name = c.circle(t), c.todoName(t)
	w.more = v.quiet(symbolic.Ellipsis, locale.T().Get("calendar-more-actions"), func(at *widget.Button) {
		l.choose(r.name())
		c.menuAt(at, c.todoMenu(t))
	})
	w.more.AddClass(classOffer)
	w.Append(w.line, false)
	w.line.AddClass("calendar-todo")
	w.line.SetSizeRequest(0, cfg.Px(todoRowH))
	w.show()
	return w
}

// note is the first line of what is written about the todo, nil for nothing.
func (w *taskRow) note() *widget.Label {
	text := noteOf(w.r.task.Todo)
	if text == "" {
		return nil
	}
	note := widget.NewLabel(w.l.v.c.cfg.Face(styling.Caption), text, 0)
	note.AddClass(css.Caption, css.DimLabel)
	note.SetEllipsize(widget.EllipsizeEnd)
	return note
}

func newTaskRow(l *todoList, r todoRow) *taskRow {
	w, v, cfg := newTodoWidget(l, r), l.v, l.v.c.cfg
	gap := cfg.Space(tokens.SpaceSM)
	top := widget.NewBox(widget.Row, gap, 0)
	grip := cfg.Icon(symbolic.GripVertical)
	grip.AddClass(classOffer, css.DimLabel)
	top.AppendAligned(v.gutter(grip), false, widget.AlignCenter)
	if r.depth > 0 {
		top.Append(widget.NewSpacer(r.depth*cfg.Px(todoIndent)-gap, 0), false)
	}
	top.AppendAligned(w.check, false, widget.AlignCenter)
	top.AppendAligned(w.name, true, widget.AlignCenter)
	labels := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	for _, l := range v.labels(r) {
		labels.AppendAligned(l, false, widget.AlignCenter)
	}
	beside := !v.narrow && len(labels.Children()) > 0
	if beside {
		top.AppendAligned(labels, false, widget.AlignCenter)
	}
	top.AppendAligned(w.more, false, widget.AlignCenter)
	w.line.Append(top, false)

	below := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	below.SetPadding(render.Insets{
		Left: cfg.Px(gutterW) + 2*gap + r.depth*cfg.Px(todoIndent) + w.check.Measure(widget.Row, widget.Unknown).Nat, Bottom: cfg.Space(tokens.SpaceXS),
	})
	if !beside && len(labels.Children()) > 0 {
		below.AppendAligned(labels, false, widget.AlignStart)
	}
	if note := w.note(); note != nil {
		below.Append(note, false)
	}
	if len(below.Children()) > 0 {
		w.line.Append(below, false)
	}
	return w
}

// show has the row say whether the todo is done.
func (w *taskRow) show() {
	t := w.r.task
	w.check.OnChanged = nil
	w.check.SetChecked(t.Done != 0)
	w.check.OnChanged = func(on bool) { w.l.v.c.setDone(w.r.task, on) }
	w.line.SetClass("done", t.Done != 0)
	w.SetAccessibleName(w.l.v.sentence(w.r))
}

// becomes implements rowWidget: a todo that is checked off is the same row.
func (w *taskRow) becomes(r todoRow) bool {
	was, is := w.r, r
	was.task.Done, is.task.Done = 0, 0
	if !sameRow(was, is) {
		return false
	}
	again := (w.r.task.Done != 0) != (r.task.Done != 0)
	w.r = r
	if again {
		if _, folding := w.Children()[0].(*widget.Revealer); folding {
			return false
		}
		w.show()
	}
	return true
}

func (w *taskRow) shows() rowName { return w.r.name() }

// fold has the row leave.
func (w *taskRow) fold() {
	w.Clear()
	away := widget.NewRevealer(w.line)
	away.SetTransition(widget.RevealSlideDown)
	away.SetCollapse(true)
	away.SetDuration(0)
	away.SetRevealed(true)
	w.Append(away, false)
	away.SetDuration(foldsAway)
	away.SetRevealed(false)
}

// DragsAt implements widget.DragHandler: a todo is dragged from anywhere on it.
func (*taskRow) DragsAt(widget.Point) bool { return true }

// AppendAccessibleChildren implements widget.AccessibleParent: the row is one
// thing, whose name says all of it.
func (*taskRow) AppendAccessibleChildren(buf []widget.Widget) []widget.Widget { return buf }

// noteOf is the first line of what is written about a todo.
func noteOf(t calendarapi.Todo) string {
	note, _, _ := strings.Cut(strings.TrimSpace(t.Description), "\n")
	return strings.TrimSpace(richtext.ReadMarkdown(note).Plain())
}

// tellsOf is what r has not to say, as something around it does.
func (v *todos) tellsOf(r todoRow) told {
	var out told
	if r.group != nil {
		out = r.group.tells()
	}
	out.list = out.list || v.filter.scope == todosOf || r.depth > 0
	out.day = out.day || r.group == nil && v.filter.scope == todosToday && !v.late(r.task)
	if r.depth > 0 && v.c.plannedDay(r.task.Todo).IsZero() {
		out.day = true
	}
	return out
}

func partsSaid(t calendarapi.Task) string {
	return i18n.Unisolated(locale.T().Get("calendar-todo-parts", i18n.Int("done", int64(t.PartsDone)), i18n.Int("all", int64(t.Parts))))
}

// sentence is the whole of a row in words.
func (v *todos) sentence(r todoRow) string {
	t := r.task
	k, _ := v.c.calendar(t.List)
	said := []string{title(t.Todo.Summary)}
	if t.Done != 0 {
		said = append(said, locale.T().Get("calendar-todos-done"))
	}
	if wrong := v.c.problems.saidOf(t.Key); wrong != "" {
		said = append(said, wrong)
	}
	if v.late(t) {
		said = append(said, locale.T().Get("calendar-todos-late"))
	}
	said = append(said, v.c.sayTodo(t.Todo)...)
	if t.Parts > 0 {
		said = append(said, partsSaid(t))
	}
	said = append(said, k.Look.Name)
	if note := noteOf(t.Todo); note != "" {
		said = append(said, note)
	}
	return strings.Join(said, ", ")
}

// labels are what there is to say of a todo beside its name, but for what its
// heading says. Each changes what it says. The day is the last, for the days to
// stand below each other.
func (v *todos) labels(r todoRow) []widget.Widget {
	c, t, tells := v.c, r.task, v.tellsOf(r)
	var out []widget.Widget
	add := func(m remark, do func(at *widget.Button)) { out = append(out, v.label(m, do)) }
	open := func(*widget.Button) { c.openTodo(t) }
	edits := func(menu func(calendarapi.Task) []widget.MenuItem) func(*widget.Button) {
		if t.ReadOnly {
			return open
		}
		return func(at *widget.Button) { c.menuAt(at, menu(t)) }
	}
	if wrong := c.problems.saidOf(t.Key); wrong != "" {
		add(remark{icon: c.labelIcon(symbolic.Failed), name: wrong, tone: toneLate}, func(*widget.Button) { c.problems.open() })
	}
	if at := t.Todo.Location; at != "" {
		add(c.placeRemark(at), open)
	}
	if t.Parts > 0 {
		done := strconv.Itoa(int(t.PartsDone)) + "/" + strconv.Itoa(int(t.Parts))
		add(remark{icon: c.labelIcon(symbolic.ListChecks), text: done, name: partsSaid(t), tone: toneQuiet}, func(*widget.Button) { v.fold(r) })
	}
	if t.Todo.Rule != "" {
		add(c.ruleRemark(t.Todo.Rule).bare(), open)
	}
	if l := levelOf(t.Todo.Priority); l != levelNone && !tells.priority {
		add(c.levelRemark(l).bare(), edits(c.priorityMenu))
	}
	if !tells.list {
		add(c.listRemark(t.List), edits(c.listMenu))
	}
	if at := planned(t.Todo); !at.IsZero() {
		m := c.dayRemark(at)
		switch {
		case v.late(t):
			m.tone = toneLate
		case t.Done != 0:
			m.tone = toneQuiet
		}
		if tells.day && at.Kind != calendarapi.Day {
			m.text, m.icon = c.names.clockTime(at.In(c.cfg.Zone)), c.labelIcon(symbolic.Clock)
		}
		if !tells.day || at.Kind != calendarapi.Day {
			add(m, edits(c.dayMenu))
		}
	}
	return out
}

// remark is one thing said of a todo: an icon and a text, in a tone, and what
// both are in words.
type remark struct {
	icon             *widget.Icon
	text, name, tone string
	// drops is whether a click takes away what it says, which a cross shows.
	drops bool
}

// bare is the remark as an icon alone.
func (m remark) bare() remark {
	m.text = ""
	return m
}

func (c *Client) labelIcon(name string) *widget.Icon {
	return widget.NewThemeIcon(name, c.cfg.Px(labelIconPx))
}

func (c *Client) placeRemark(at string) remark {
	return remark{icon: c.labelIcon(symbolic.MapPin), text: at, name: at, tone: toneQuiet}
}

func (c *Client) ruleRemark(rule string) remark {
	said := c.sayRule(rule)
	return remark{icon: c.labelIcon(symbolic.Repeat), text: said, name: said, tone: toneQuiet}
}

func (c *Client) levelRemark(l level) remark {
	said := locale.T().Get(l.message())
	return remark{icon: c.labelIcon(symbolic.Flag), text: said, name: said, tone: levelTones[l]}
}

func (c *Client) tagRemark(tag string) remark {
	return remark{icon: c.labelIcon(symbolic.Tag), text: tag, name: tag, tone: toneQuiet}
}

func (c *Client) listRemark(id calendarapi.CalendarID) remark {
	k, _ := c.calendar(id)
	return remark{icon: c.listIcon(id, c.cfg.Px(labelIconPx)), text: k.Look.Name, name: k.Look.Name, tone: toneQuiet}
}

func (c *Client) dayRemark(at calendarapi.Moment) remark {
	said := c.sayDue(at)
	m := remark{icon: c.labelIcon(symbolic.Calendar), text: said, name: said, tone: toneQuiet}
	if widget.DateOf(at.In(c.cfg.Zone)) == c.today() {
		m.tone = toneAccent
	}
	return m
}

// label is m as a button.
func (v *todos) label(m remark, do func(at *widget.Button)) *widget.Button {
	line := widget.NewBox(widget.Row, v.c.cfg.Space(tokens.SpaceXS), 0)
	line.AppendAligned(m.icon, false, widget.AlignCenter)
	if m.text != "" {
		says := widget.NewLabel(v.c.cfg.Face(styling.Caption), m.text, 0)
		says.AddClass(css.Caption, css.Numeric)
		says.SetEllipsize(widget.EllipsizeEnd)
		says.SetMaxWidthChars(longLabel)
		line.AppendAligned(says, false, widget.AlignCenter)
	}
	if m.drops {
		line.AppendAligned(v.c.labelIcon(symbolic.Close), false, widget.AlignCenter)
	}
	b := widget.NewButton(line, 0, 0)
	b.AddClass("calendar-label", m.tone)
	b.SetTooltip(m.name)
	b.SetAccessibleName(m.name)
	b.SetFocusOnClick(false)
	b.OnClick = func() { do(b) }
	return b
}

// listIcon is a list in its colour.
func (c *Client) listIcon(id calendarapi.CalendarID, px int) *widget.Icon {
	k, _ := c.calendar(id)
	icon := widget.NewThemeIcon(symbolic.List, px)
	icon.SetTint(c.book.color(k.Look.Color))
	return icon
}
