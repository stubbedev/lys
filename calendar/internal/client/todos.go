package client

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/shell/remember"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	// lingering is how long a todo that was checked off stays where it was,
	// and foldsAway how long its row takes to leave.
	lingering = 1200 * time.Millisecond
	foldsAway = 200 * time.Millisecond
	// plannable is how many days from tomorrow on have a heading to drop a
	// todo on, whether they have todos or not.
	plannable = 7
	// doneAtOnce is how many of the todos that are done are asked for.
	doneAtOnce = 50
	// todosW is the widest a list of todos gets, and todoIndent how far a part
	// of a todo stands in.
	todosW     = 860
	todoIndent = 26
	// roomForLabels is the width from which the labels of a todo stand beside
	// its name.
	roomForLabels = 560
	// todoMime is a todo dragged within the window.
	todoMime = "application/x-lys-calendar-todo"
)

// todoScope is which todos are listed.
type todoScope uint8

const (
	todosToday todoScope = iota
	todosUpcoming
	todosAll
	// todosOf are those of one list.
	todosOf
)

// scopeKeys are what the scopes are remembered by.
var scopeKeys = []string{todosToday: "today", todosUpcoming: "upcoming", todosAll: "all", todosOf: "list"}

// MarshalText implements encoding.TextMarshaler.
func (s todoScope) MarshalText() ([]byte, error) {
	return remember.Text(s, scopeKeys, "which todos are listed")
}

// UnmarshalText implements encoding.TextUnmarshaler.
func (s *todoScope) UnmarshalText(text []byte) error {
	return remember.Parse(text, scopeKeys, "which todos are listed", s)
}

// todoScopeTitles are what the scopes are called where nothing says that they
// are of todos.
var todoScopeTitles = map[todoScope]string{
	todosToday: "calendar-today", todosUpcoming: "calendar-todos-upcoming", todosAll: "calendar-todos-all-title",
}

var todoScopeNames = map[todoScope]string{
	todosToday: "calendar-today", todosUpcoming: "calendar-todos-upcoming", todosAll: "calendar-todos-all",
}

type todoFilter struct {
	scope todoScope
	list  calendarapi.CalendarID
}

// rowKind is what a row of the list is.
type rowKind uint8

const (
	todoLine rowKind = iota
	// headLine is the heading of a group.
	headLine
	// addLine is the field that a todo is added to a group in.
	addLine
)

// todoRow is a row of the list: a todo, or the heading or the field of a group.
type todoRow struct {
	kind  rowKind
	group todoGroup
	task  calendarapi.Task
	depth int
	// count is how many todos a heading has below it, and folded whether they,
	// or the parts of a todo, are left out.
	count  int
	folded bool
}

func (r todoRow) isHeading() bool { return r.kind == headLine }

// rowName tells a row from the others.
type rowName struct {
	kind  rowKind
	group todoGroup
	task  calendarapi.Key
}

func (r todoRow) name() rowName {
	if r.kind == todoLine {
		return rowName{task: r.task.Key}
	}
	return rowName{kind: r.kind, group: r.group}
}

// uidIn is a todo by its UID, which another list may have too.
type uidIn struct {
	list calendarapi.CalendarID
	uid  string
}

func itselfIn(t calendarapi.Task) uidIn { return uidIn{t.List, t.UID} }

func parentIn(t calendarapi.Task) uidIn { return uidIn{t.List, t.Parent} }

// treeOf is tasks with the parts of each after it, those that stay with it.
func treeOf(tasks []calendarapi.Task, stays func(part, whole calendarapi.Task) bool) []todoRow {
	known := make(map[uidIn]calendarapi.Task, len(tasks))
	for _, t := range tasks {
		known[itselfIn(t)] = t
	}
	var roots []calendarapi.Task
	parts := map[uidIn][]calendarapi.Task{}
	for _, t := range tasks {
		if of, ok := known[parentIn(t)]; ok && stays(t, of) {
			parts[itselfIn(of)] = append(parts[itselfIn(of)], t)
		} else {
			roots = append(roots, t)
		}
	}
	out := make([]todoRow, 0, len(tasks))
	var walk func(below []calendarapi.Task, depth int)
	walk = func(below []calendarapi.Task, depth int) {
		for _, t := range below {
			out = append(out, todoRow{task: t, depth: depth})
			next := parts[itselfIn(t)]
			delete(parts, itselfIn(t))
			walk(next, depth+1)
		}
	}
	walk(roots, 0)
	for _, t := range tasks {
		if below, ring := parts[parentIn(t)]; ring {
			delete(parts, parentIn(t))
			walk(below, 0)
		}
	}
	return out
}

// todos is the view of the todos by themselves.
type todos struct {
	c    *Client
	root *widget.Box
	// beside has the todos, and the page of one at their right.
	beside *widget.Box
	// list has the todos below each other, and board those of each group beside
	// those of the others.
	list  *todoList
	board *board
	clamp *widget.Clamp
	// page is the todo that is open at the right, and tight whether there is no
	// room for it beside the others.
	page  *todoPage
	tight bool
	add   *adder
	// inline is the field in the group adding, nil while there is none.
	inline *adder
	// shown is whether a list of nothing but todos is on the calendar too.
	shown *widget.CheckButton
	// grouper opens what the todos can stand together by.
	grouper *widget.Button
	// sieved are labels of what the todos on show are chosen by.
	sieved *widget.FlowBox
	empty  *emptyView
	scroll *widget.Box
	filter todoFilter
	tasks  []calendarapi.Task
	done   []calendarapi.Task
	rows   []todoRow
	// drawn is what the rows on show were drawn by, besides themselves.
	drawn surroundings
	// narrow is whether the labels of a todo stand below its name.
	narrow bool
	// folded and closed are the groups and the todos whose todos are left out.
	folded map[todoGroup]bool
	closed map[calendarapi.Key]bool
	// asked is the epoch of the book the todos were read in, and of the
	// filter they are of.
	asked int
	of    todoFilter
	read  bool
	// leaving are the todos checked off a moment ago, by key.
	leaving map[calendarapi.Key]calendarapi.Task
	// lingers ends the wait for them to go, nil before the first.
	lingers func()
}

// surroundings are what a row shows that is not the todo's own.
type surroundings struct {
	filter    todoFilter
	grouping  grouping
	layout    todoLayout
	today     widget.Date
	narrow    bool
	calendars []calendarapi.Calendar
	problems  []calendarapi.Problem
}

func newTodos(c *Client) *todos {
	cfg, t := c.cfg, locale.T()
	v := &todos{c: c, leaving: map[calendarapi.Key]calendarapi.Task{}, folded: map[todoGroup]bool{}, closed: map[calendarapi.Key]bool{}}
	v.list = newTodoList(v, nil)
	v.board = newBoard(v)
	v.add = newAdder(v, nil, func() { c.focus(v.focus()) })
	v.shown = widget.NewCheckButton(false)
	v.shown.AddClass("calendar-todos-shown")
	v.shown.SetChild(widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-todos-show"), 0))
	v.shown.OnChanged = func(on bool) { c.look(v.filter.list, func(l *calendarapi.Look) { l.Shown = on }) }
	head := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	pad := cfg.Space(tokens.SpaceMD)
	// The rows below stand in by what the list and a row of it leave free.
	beside := pad + cfg.Space(tokens.SpaceSM) + cfg.Space(tokens.SpaceXS)
	head.SetPadding(render.Insets{Top: pad, Left: beside, Right: beside, Bottom: cfg.Space(tokens.SpaceSM)})
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	line.Append(v.add.root, true)
	v.grouper = v.quiet(groupAction.Icon, groupAction.Title(t), func(*widget.Button) { v.arranging() })
	v.grouper.SetTooltip(groupAction.Tooltip(t))
	line.AppendAligned(v.grouper, false, widget.AlignCenter)
	head.Append(line, false)
	v.sieved = wrapped(cfg)
	sieved := widget.NewBox(widget.Column, 0, 0)
	sieved.SetPadding(render.Insets{Left: cfg.Px(gutterW) + cfg.Space(tokens.SpaceSM)})
	head.Append(sieved.Append(v.sieved, false), false)
	head.AppendAligned(v.shown, false, widget.AlignStart)
	v.empty = newEmptyView(c)
	body := widget.NewBox(widget.Column, 0, 0)
	body.Append(head, false)
	v.scroll = widget.NewBox(widget.Column, 0, 0)
	v.scroll.SetPadding(render.Insets{Left: pad, Right: pad})
	v.scroll.Append(widgets.ScrolledList(v.list.List, v.list.menu()), true)
	body.Append(v.scroll, true)
	body.Append(v.board.root, true)
	body.Append(v.empty, true)
	room := widget.NewBreakpointBin(body)
	room.Add(widget.Breakpoint{Max: cfg.Px(roomForLabels), Apply: func() { v.squeeze(true) }, Unapply: func() { v.squeeze(false) }})
	v.clamp = widget.NewClamp(cfg.Px(todosW), room)
	v.page = newTodoPage(v)
	v.beside = widget.NewBox(widget.Row, 0, 0).Append(v.clamp, true).Append(v.page.slide, false)
	sides := widget.NewBreakpointBin(v.beside)
	sides.Add(widget.Breakpoint{Max: cfg.Px(roomForPage), Apply: func() { v.tighten(true) }, Unapply: func() { v.tighten(false) }})
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.AddClass("calendar-todos")
	v.root.Append(sides, true)
	v.fill()
	return v
}

func (v *todos) squeeze(narrow bool) {
	v.narrow = narrow
	v.add.lay()
	if v.inline != nil {
		v.inline.lay()
	}
	v.become(v.rows)
}

func (v *todos) tighten(on bool) {
	v.tight = on
	v.beside.Remove(v.page.slide)
	v.beside.Append(v.page.slide, on)
	v.paged()
}

// paged has the page beside the todos, or in their place where it is tight.
func (v *todos) paged() {
	width := v.c.cfg.Px(pageW)
	if v.tight {
		width = 0
	}
	v.page.SetSizeRequest(width, 0)
	v.clamp.SetVisible(!v.tight || !v.page.shows())
}

func (v *todos) widget() widget.Widget { return v.root }

func (v *todos) focus() widget.Widget {
	for _, l := range v.lists() {
		if len(l.rows) > 0 {
			return l
		}
	}
	return v.add.Entry
}

// focusOn has the keyboard where t is.
func (v *todos) focusOn(t calendarapi.Task) {
	at := v.focus()
	for _, l := range v.lists() {
		if n := (rowName{task: t.Key}); l.index(n) >= 0 {
			l.choose(n)
			at = l
			break
		}
	}
	v.c.focus(at)
}

func (v *todos) show(widget.Date) { v.refresh() }

// turn goes on to the todos that the sidebar has next.
func (v *todos) turn(by int) widget.Date {
	all := []todoFilter{{scope: todosToday}, {scope: todosUpcoming}, {scope: todosAll}}
	for _, k := range v.c.calendars {
		if k.Holds.Todos {
			all = append(all, todoFilter{scope: todosOf, list: k.ID})
		}
	}
	if to := slices.Index(all, v.filter) + by; to >= 0 && to < len(all) {
		v.showOnly(all[to])
	}
	return v.c.day
}

func (v *todos) title() string {
	if v.filter.scope == todosOf {
		k, _ := v.c.calendar(v.filter.list)
		return k.Look.Name
	}
	return locale.T().Get(todoScopeTitles[v.filter.scope])
}

func (v *todos) bounds(id widget.EventID) (render.Rect, bool) {
	for _, l := range v.lists() {
		if at := slices.IndexFunc(l.rows, func(r todoRow) bool { return r.kind == todoLine && taskID(r.task.Key) == id }); at >= 0 {
			return l.ItemBounds(at)
		}
	}
	return render.Rect{}, false
}

func (v *todos) draft(widget.EventWhen) (render.Rect, bool) { return render.Rect{}, false }

// showOnly lists the todos of f.
func (v *todos) showOnly(f todoFilter) {
	if f == v.filter {
		return
	}
	v.page.shut()
	v.filter = f
	v.inline = nil
	clear(v.leaving)
	v.refresh()
	v.c.bar.retitle()
	v.c.side.mark()
}

type todoLists struct{ open, done []calendarapi.Task }

func (v *todos) refresh() {
	if !v.c.opened {
		return
	}
	v.fill()
	if v.asked == v.c.book.epoch && v.of == v.filter {
		return
	}
	v.asked, v.of = v.c.book.epoch, v.filter
	v.page.read()
	epoch, of, service := v.asked, v.of, v.c.cfg.Service
	ask(v.c, func(ctx context.Context) (todoLists, error) {
		open, err := service.OpenTodos(ctx, of.list)
		if err != nil || of.scope != todosOf {
			return todoLists{open: open}, err
		}
		done, err := service.DoneTodos(ctx, of.list, calendarapi.Task{}, doneAtOnce)
		return todoLists{open: open, done: done}, err
	}, func(read todoLists, err error) {
		if epoch != v.asked || of != v.of {
			return
		}
		v.c.book.readOr(err)
		if err != nil {
			return
		}
		v.read = true
		v.tasks, v.done = v.keepLeaving(read.open), read.done
		v.fill()
	})
}

// keepLeaving is open with the todos checked off a moment ago still where they
// were.
func (v *todos) keepLeaving(open []calendarapi.Task) []calendarapi.Task {
	for i, t := range v.tasks {
		left, ok := v.leaving[t.Key]
		if !ok || slices.ContainsFunc(open, func(o calendarapi.Task) bool { return o.Key == t.Key }) {
			continue
		}
		at := 0
		if i > 0 {
			before := v.tasks[i-1].Key
			at = slices.IndexFunc(open, func(o calendarapi.Task) bool { return o.Key == before }) + 1
		}
		open = slices.Insert(open, at, left)
	}
	return open
}

// checked has a todo that was checked off stay a moment. Each one more has all
// of them wait anew, for nothing to move below the pointer meanwhile.
func (v *todos) checked(t calendarapi.Task) {
	v.page.checked(t)
	at := slices.IndexFunc(v.tasks, func(o calendarapi.Task) bool { return o.Key == t.Key })
	if at < 0 {
		return
	}
	v.tasks[at] = t
	if t.Done == 0 {
		delete(v.leaving, t.Key)
	} else {
		v.leaving[t.Key] = t
		if v.lingers != nil {
			v.lingers()
		}
		v.lingers = v.c.cfg.Host.After(lingering, v.leave)
	}
	v.fill()
}

// leave has the rows of the todos that were checked off fold away.
func (v *todos) leave() {
	var going []calendarapi.Key
	for k := range v.leaving {
		if v.left(k) {
			going = append(going, k)
		}
	}
	for _, l := range v.lists() {
		l.foldAway(going)
	}
	v.c.cfg.Host.After(foldsAway, func() { v.gone(going) })
}

// left reports whether a todo that was checked off still is.
func (v *todos) left(k calendarapi.Key) bool {
	_, ok := v.leaving[k]
	return ok && slices.ContainsFunc(v.tasks, func(o calendarapi.Task) bool { return o.Key == k && o.Done != 0 })
}

// gone takes out todos that were checked off, but those open again.
func (v *todos) gone(keys []calendarapi.Key) {
	v.tasks = slices.DeleteFunc(v.tasks, func(t calendarapi.Task) bool { return slices.Contains(keys, t.Key) && v.left(t.Key) })
	for _, k := range keys {
		delete(v.leaving, k)
	}
	v.fill()
}

func (c *Client) plannedDay(t calendarapi.Todo) widget.Date {
	at := planned(t)
	if at.IsZero() {
		return widget.Date{}
	}
	return widget.DateOf(at.In(c.cfg.Zone))
}

// fill lays the todos out in rows.
func (v *todos) fill() {
	of, _ := v.c.calendar(v.filter.list)
	v.shown.SetVisible(of.Holds.Todos && !of.Holds.Events)
	v.shown.SetChecked(of.Look.Shown)
	rows := v.arrange()
	nothing := v.read && !slices.ContainsFunc(rows, func(r todoRow) bool { return r.kind != headLine || r.count > 0 })
	boarded, empty := v.layout() == asBoard, nothing && (v.filter.scope != todosUpcoming || !v.sieve().open())
	v.empty.SetVisible(empty)
	v.empty.show(v.emptiness())
	v.showSieve()
	v.scroll.SetVisible(!empty && !boarded)
	v.board.root.SetVisible(!empty && boarded)
	v.add.lay()
	if boarded {
		v.clamp.SetMaximum(0)
	} else {
		v.clamp.SetMaximum(v.c.cfg.Px(todosW))
	}
	v.become(rows)
}

// become has rows on show. Those that are still there keep their widgets, and
// with them the motion they are in.
func (v *todos) become(rows []todoRow) {
	v.rows = rows
	drawn := surroundings{
		filter: v.filter, grouping: v.grouping(), layout: v.layout(), today: v.c.today(), narrow: v.narrow,
		calendars: slices.Clone(v.c.calendars), problems: slices.Clone(v.c.problems.all),
	}
	anew := !reflect.DeepEqual(drawn, v.drawn)
	v.drawn = drawn
	if drawn.layout == asBoard {
		v.board.become(rows, anew)
	} else {
		v.list.become(rows, anew)
	}
}

// lists are those that the todos on show are in.
func (v *todos) lists() []*todoList {
	if v.layout() == asBoard {
		return v.board.lists()
	}
	return []*todoList{v.list}
}

// arrange is the rows of the todos: below their headings, but where nothing
// groups them.
func (v *todos) arrange() []todoRow {
	rows := v.tree()
	if v.layout() == asBoard {
		return v.columns(rows)
	}
	if v.grouping() == byNothing {
		return append(v.opened(rows), v.finished()...)
	}
	below := byGroup(rows)
	soon := v.c.today().AddDays(plannable)
	if of := below[dayGroup{v.c.today()}]; v.filter.scope == todosToday && len(below) == 1 && len(of) > 0 {
		return v.opened(rows)
	}
	var out []todoRow
	for _, g := range v.groups(rows) {
		of := below[g]
		day, planned := g.(dayGroup)
		empty := v.filter.scope == todosUpcoming && planned && !soon.Before(day.day)
		if len(of) == 0 && !empty && !v.adds(g) {
			continue
		}
		out = append(out, v.under(g, of)...)
	}
	return append(out, v.finished()...)
}

func byGroup(rows []todoRow) map[todoGroup][]todoRow {
	below := map[todoGroup][]todoRow{}
	for _, r := range rows {
		below[r.group] = append(below[r.group], r)
	}
	return below
}

// under is the heading of a group, and what is below it unless it is folded.
// It counts the todos, not their parts.
func (v *todos) under(g todoGroup, of []todoRow) []todoRow {
	folded, count := v.folded[g], 0
	for _, r := range of {
		if r.depth == 0 {
			count++
		}
	}
	out := []todoRow{{kind: headLine, group: g, count: count, folded: folded}}
	if !folded {
		out = append(out, v.opened(of)...)
	}
	if v.adds(g) {
		out = append(out, todoRow{kind: addLine, group: g})
	}
	return out
}

func (v *todos) adds(g todoGroup) bool { return v.inline != nil && v.inline.group == g }

// opened is rows without the parts of the todos that are closed.
func (v *todos) opened(rows []todoRow) []todoRow {
	out := rows[:0:0]
	closed := -1
	for _, r := range rows {
		if closed >= 0 && r.depth > closed {
			continue
		}
		closed = -1
		if r.folded = v.closed[r.task.Key]; r.folded {
			closed = r.depth
		}
		out = append(out, r)
	}
	return out
}

// finished are the todos of a list that are done, below their heading.
func (v *todos) finished() []todoRow {
	done := v.finishedRows()
	if v.filter.scope != todosOf || len(done) == 0 {
		return nil
	}
	return v.under(doneGroup{}, done)
}

func (v *todos) finishedRows() []todoRow {
	var done []todoRow
	for _, t := range v.sifted(v.done) {
		if _, stays := v.leaving[t.Key]; !stays {
			done = append(done, todoRow{task: t, group: doneGroup{}})
		}
	}
	return done
}

// tree is the todos of the filter, each with its parts below it and the group
// they are in.
func (v *todos) tree() []todoRow {
	var tasks []calendarapi.Task
	admits := v.admitted()
	for _, t := range v.tasks {
		if admits(t) {
			tasks = append(tasks, t)
		}
	}
	tasks = v.sifted(tasks)
	v.sorted(tasks)
	rows := treeOf(tasks, func(part, whole calendarapi.Task) bool {
		return v.loose(part) || v.groupOf(part) == v.groupOf(whole)
	})
	var in todoGroup
	for i := range rows {
		if rows[i].depth == 0 {
			in = v.groupOf(rows[i].task)
		}
		rows[i].group = in
	}
	return rows
}

// byTheDay reports whether the todos on show are those of some days.
func (v *todos) byTheDay() bool {
	return v.filter.scope == todosToday || v.filter.scope == todosUpcoming
}

// admitted is whether a todo is of the filter: by the day it has, or that of
// what it is a part of.
func (v *todos) admitted() func(calendarapi.Task) bool {
	if !v.byTheDay() {
		return func(t calendarapi.Task) bool {
			k, _ := v.c.calendar(t.List)
			return v.filter.scope == todosOf || k.Look.Shown
		}
	}
	known := make(map[uidIn]calendarapi.Task, len(v.tasks))
	for _, t := range v.tasks {
		known[itselfIn(t)] = t
	}
	today := v.c.today()
	return func(t calendarapi.Task) bool {
		for range known {
			if day := v.c.plannedDay(t.Todo); !day.IsZero() {
				return today.Before(day) == (v.filter.scope == todosUpcoming)
			}
			of, ok := known[parentIn(t)]
			if !ok {
				return false
			}
			t = of
		}
		return false
	}
}

// longDay is a day by its name where it is near.
func (c *Client) longDay(d widget.Date) string {
	if d == c.today().AddDays(1) {
		return locale.T().Get("calendar-tomorrow")
	}
	return c.names.longDate(d)
}

// sayTodo is what is said of a todo beside its name.
func (c *Client) sayTodo(t calendarapi.Todo) []string {
	var out []string
	if at := planned(t); !at.IsZero() {
		out = append(out, c.sayDue(at))
	}
	if t.Location != "" {
		out = append(out, t.Location)
	}
	if t.Rule != "" {
		out = append(out, c.sayRule(t.Rule))
	}
	if l := levelOf(t.Priority); l != levelNone {
		out = append(out, locale.T().Get(l.message()))
	}
	return out
}

func (c *Client) sayDue(at calendarapi.Moment) string {
	t := at.In(c.cfg.Zone)
	day, now := widget.DateOf(t), c.today()
	text := c.shortDate(day)
	for off, message := range map[int]string{-1: "calendar-yesterday", 0: "calendar-today", 1: "calendar-tomorrow"} {
		if day == now.AddDays(off) {
			text = locale.T().Get(message)
		}
	}
	if at.Kind != calendarapi.Day {
		text += ", " + c.names.clockTime(t)
	}
	return text
}

// listFor is the list that new todos of list go to, the usual one for "". Where
// there is none it says so.
func (c *Client) listFor(list calendarapi.CalendarID) (calendarapi.CalendarID, bool) {
	if list != "" {
		return list, true
	}
	usual, ok := c.usualList()
	if !ok {
		c.cfg.Host.Toast(locale.T().Get("calendar-no-list"), nil)
	}
	return usual, ok
}

// endOf is the place after every todo of list that is on show.
func (c *Client) endOf(list calendarapi.CalendarID) calendarapi.Place {
	at := calendarapi.Place{List: list}
	if c.views.todos == nil {
		return at
	}
	for _, o := range c.views.todos.tasks {
		if o.List == list && o.Parent == "" {
			at.After = o.Key.Entry
		}
	}
	return at
}

// usualList is the one new todos go to.
func (c *Client) usualList() (calendarapi.CalendarID, bool) {
	return c.usual(func(k calendarapi.Calendar) (is, can bool) { return k.ForTodos, k.Holds.Todos })
}

func (v *todos) late(t calendarapi.Task) bool {
	day := v.c.plannedDay(t.Todo)
	return t.Done == 0 && !day.IsZero() && day.Before(v.c.today())
}

// level is how urgent a todo is, as it is chosen.
type level uint8

const (
	levelNone level = iota
	levelHigh
	levelMedium
	levelLow
)

// The priorities of RFC 5545, section 3.8.1.9.
var levelPriorities = [...]int64{levelNone: 0, levelHigh: 1, levelMedium: 5, levelLow: 9}

// levelNames are what the levels are remembered by.
var levelNames = []string{levelNone: "none", levelHigh: "high", levelMedium: "medium", levelLow: "low"}

// MarshalText implements encoding.TextMarshaler.
func (l level) MarshalText() ([]byte, error) { return remember.Text(l, levelNames, "a priority") }

// UnmarshalText implements encoding.TextUnmarshaler.
func (l *level) UnmarshalText(text []byte) error {
	return remember.Parse(text, levelNames, "a priority", l)
}

func (l level) message() string { return "calendar-priority-" + levelNames[l] }

func levelOf(priority int64) level {
	switch {
	case priority == 0:
		return levelNone
	case priority < levelPriorities[levelMedium]:
		return levelHigh
	case priority == levelPriorities[levelMedium]:
		return levelMedium
	default:
		return levelLow
	}
}
