package client

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// lingering is how long a todo that was checked off stays where it was.
	lingering = 3 * time.Second
	// plannable is how many days from tomorrow on have a heading to drop a
	// todo on, whether they have todos or not.
	plannable = 7
	// doneAtOnce is how many of the todos that are done are asked for.
	doneAtOnce = 50
	// todosW is the widest a list of todos gets, and todoIndent how far a part
	// of a todo stands in.
	todosW     = 720
	todoIndent = 26
	// checkDrop is how far down a check stands to be beside its name.
	checkDrop = 3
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

// todoRow is a row of the list: a heading, for the day or the list that the
// rows below it are of, or a todo.
type todoRow struct {
	heading string
	day     widget.Date
	list    calendarapi.CalendarID
	task    calendarapi.Task
	depth   int
}

func (r todoRow) isHeading() bool { return r.heading != "" }

// treeOf is tasks with the parts of each after it.
func treeOf(tasks []calendarapi.Task) []todoRow {
	known := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		known[t.UID] = true
	}
	parts := map[string][]calendarapi.Task{}
	for _, t := range tasks {
		parent := t.Parent
		if !known[parent] {
			parent = ""
		}
		parts[parent] = append(parts[parent], t)
	}
	out := make([]todoRow, 0, len(tasks))
	var walk func(parent string, depth int)
	walk = func(parent string, depth int) {
		below := parts[parent]
		delete(parts, parent)
		for _, t := range below {
			out = append(out, todoRow{task: t, depth: depth, list: t.List})
			walk(t.UID, depth+1)
		}
	}
	walk("", 0)
	for _, t := range tasks {
		walk(t.Parent, 0)
	}
	return out
}

// todos is the view of the todos by themselves.
type todos struct {
	c    *Client
	root *widget.Box
	list *todoList
	add  *widget.Entry
	said *widget.Label
	// shown is whether a list of nothing but todos is on the calendar too.
	shown  *widget.CheckButton
	empty  *widget.StatusPage
	scroll *widget.Box
	filter todoFilter
	tasks  []calendarapi.Task
	done   []calendarapi.Task
	rows   []todoRow
	// asked is the epoch of the book the todos were read in, and of the
	// filter they are of.
	asked int
	of    todoFilter
	read  bool
	// leaving are the todos checked off a moment ago, by key.
	leaving map[calendarapi.Key]calendarapi.Task
}

func newTodos(c *Client) *todos {
	cfg, t := c.cfg, locale.T()
	v := &todos{c: c, leaving: map[calendarapi.Key]calendarapi.Task{}}
	v.list = newTodoList(v)
	v.add = widget.NewEntry(cfg.Face(styling.Body), 0)
	v.add.AddClass("calendar-todo-add")
	v.add.SetPlaceholder(t.Get("calendar-todo-add"))
	v.add.SetAccessibleName(t.Get("calendar-todo-add"))
	v.add.SetLeadingIcon(symbolic.Plus, cfg.IconPx(), nil)
	v.add.OnChanged = func(text string) { v.reads(text) }
	v.add.OnActivate = v.write
	v.add.OnEscape = func() bool {
		if v.add.Text() == "" {
			c.focus(v.list)
			return true
		}
		v.add.SetText("")
		return true
	}
	v.said = widget.NewLabel(cfg.Face(styling.Caption), "", 0)
	v.said.AddClass(css.Caption, "calendar-reading")
	v.said.SetVisible(false)
	head := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), cfg.Space(tokens.SpaceMD))
	head.Append(v.add, false)
	head.Append(v.said, false)
	v.shown = widget.NewCheckButton(false)
	v.shown.AddClass("calendar-todos-shown")
	v.shown.SetChild(widget.NewLabel(cfg.Face(styling.Body), t.Get("calendar-todos-show"), 0))
	v.shown.OnChanged = func(on bool) { c.look(v.filter.list, func(l *calendarapi.Look) { l.Shown = on }) }
	head.AppendAligned(v.shown, false, widget.AlignStart)
	v.empty = widgets.EmptyState(cfg.Face(styling.Body), symbolic.Check, t.Get("calendar-todos-none"), t.Get("calendar-todos-none-why"))
	body := widget.NewBox(widget.Column, 0, 0)
	body.Append(head, false)
	v.scroll = widget.NewBox(widget.Column, 0, 0)
	beside := cfg.Space(tokens.SpaceMD) - cfg.Space(tokens.SpaceSM)
	v.scroll.SetPadding(render.Insets{Left: beside, Right: beside})
	v.scroll.Append(widgets.ScrolledList(v.list.List, v.list), true)
	body.Append(v.scroll, true)
	body.Append(v.empty, true)
	v.root = widget.NewBox(widget.Column, 0, 0)
	v.root.AddClass("calendar-todos")
	v.root.Append(widget.NewClamp(cfg.Px(todosW), body), true)
	v.fill()
	return v
}

func (v *todos) widget() widget.Widget { return v.root }

func (v *todos) focus() widget.Widget {
	if len(v.rows) == 0 {
		return v.add
	}
	return v.list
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
	at := v.index(id)
	if at < 0 {
		return render.Rect{}, false
	}
	return v.list.ItemBounds(at)
}

func (v *todos) index(id widget.EventID) int {
	return slices.IndexFunc(v.rows, func(r todoRow) bool { return !r.isHeading() && taskID(r.task.Key) == id })
}

func (v *todos) draft(widget.EventWhen) (render.Rect, bool) { return render.Rect{}, false }

// showOnly lists the todos of f.
func (v *todos) showOnly(f todoFilter) {
	if f == v.filter {
		return
	}
	v.filter = f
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

// checked has a todo that was checked off stay a moment.
func (v *todos) checked(t calendarapi.Task) {
	at := slices.IndexFunc(v.tasks, func(o calendarapi.Task) bool { return o.Key == t.Key })
	if at < 0 {
		return
	}
	v.tasks[at] = t
	if t.Done == 0 {
		delete(v.leaving, t.Key)
	} else {
		v.leaving[t.Key] = t
		v.c.cfg.Host.After(lingering, func() {
			if _, ok := v.leaving[t.Key]; !ok {
				return
			}
			delete(v.leaving, t.Key)
			v.tasks = slices.DeleteFunc(v.tasks, func(o calendarapi.Task) bool { return o.Key == t.Key && o.Done != 0 })
			v.fill()
		})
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
	var id widget.EventID
	if r, ok := v.list.at(v.list.Selected()); ok {
		id = taskID(r.task.Key)
	}
	of, _ := v.c.calendar(v.filter.list)
	v.shown.SetVisible(of.Holds.Todos && !of.Holds.Events)
	v.shown.SetChecked(of.Look.Shown)
	v.rows = v.arrange()
	nothing := v.read && !slices.ContainsFunc(v.rows, func(r todoRow) bool { return !r.isHeading() })
	v.empty.SetVisible(nothing && v.filter.scope != todosUpcoming)
	v.scroll.SetVisible(!nothing || v.filter.scope == todosUpcoming)
	v.list.Refresh()
	if at := v.index(id); id != "" && at >= 0 {
		v.list.Select(at)
	}
}

func (v *todos) arrange() []todoRow {
	switch v.filter.scope {
	case todosToday:
		return v.today()
	case todosUpcoming:
		return v.upcoming()
	case todosAll:
		return v.all()
	default:
		rows := treeOf(v.tasks)
		var done []todoRow
		for _, t := range v.done {
			if _, stays := v.leaving[t.Key]; !stays {
				done = append(done, todoRow{task: t, list: t.List})
			}
		}
		if len(done) > 0 {
			rows = append(rows, todoRow{heading: locale.T().Get("calendar-todos-done"), list: v.filter.list})
		}
		return append(rows, done...)
	}
}

// byDay are the todos of the days that take admits, by when they are.
func (v *todos) byDay(takes func(widget.Date) bool) []todoRow {
	var out []todoRow
	for _, t := range v.tasks {
		if day := v.c.plannedDay(t.Todo); !day.IsZero() && takes(day) {
			out = append(out, todoRow{task: t, day: day, list: t.List})
		}
	}
	zone := v.c.cfg.Zone
	slices.SortStableFunc(out, func(a, b todoRow) int {
		if c := a.day.Compare(b.day); c != 0 {
			return c
		}
		return planned(a.task.Todo).In(zone).Compare(planned(b.task.Todo).In(zone))
	})
	return out
}

func (v *todos) today() []todoRow {
	now := v.c.today()
	late := v.byDay(func(d widget.Date) bool { return d.Before(now) })
	due := v.byDay(func(d widget.Date) bool { return d == now })
	if len(late) == 0 {
		return due
	}
	t := locale.T()
	out := append([]todoRow{{heading: t.Get("calendar-todos-late")}}, late...)
	return append(append(out, todoRow{heading: t.Get("calendar-today"), day: now}), due...)
}

func (v *todos) upcoming() []todoRow {
	now := v.c.today()
	soon := now.AddDays(plannable)
	var out []todoRow
	next := now.AddDays(1)
	head := func(day widget.Date) {
		out = append(out, todoRow{heading: v.c.longDay(day), day: day})
	}
	for _, r := range v.byDay(now.Before) {
		for ; !r.day.Before(next) && !soon.Before(next); next = next.AddDays(1) {
			head(next)
		}
		if len(out) == 0 || out[len(out)-1].day != r.day {
			head(r.day)
		}
		out = append(out, r)
	}
	for ; !soon.Before(next); next = next.AddDays(1) {
		head(next)
	}
	return out
}

func (v *todos) all() []todoRow {
	var out []todoRow
	for _, k := range v.c.calendars {
		if !k.Holds.Todos || !k.Look.Shown {
			continue
		}
		var of []calendarapi.Task
		for _, t := range v.tasks {
			if t.List == k.ID {
				of = append(of, t)
			}
		}
		if len(of) > 0 {
			out = append(out, todoRow{heading: k.Look.Name, list: k.ID})
			out = append(out, treeOf(of)...)
		}
	}
	return out
}

// longDay is a day by its name where it is near.
func (c *Client) longDay(d widget.Date) string {
	if d == c.today().AddDays(1) {
		return locale.T().Get("calendar-tomorrow")
	}
	return c.names.longDate(d)
}

// understand is the todo that words say, due on the day of the filter where
// they name none.
func (v *todos) understand(text string) (t calendarapi.Todo, said bool) {
	read := v.c.cfg.Reader.Read(text, v.c.cfg.Now().In(v.c.cfg.Zone))
	t = read.Todo()
	said = !t.Due.IsZero() || t.Priority != 0 || t.Rule != "" || t.Location != ""
	if t.Due.IsZero() && v.filter.scope == todosToday {
		t.Due = dayMoment(v.c.today())
	}
	return t, said
}

func (v *todos) reads(text string) {
	t, said := v.understand(text)
	v.said.SetVisible(said)
	if said {
		v.said.SetText(strings.Join(append([]string{title(t.Summary)}, v.c.sayTodo(t)...), " · "))
	}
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
	if message, ok := priorityMessages[levelOf(t.Priority)]; ok {
		out = append(out, locale.T().Get(message))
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

// write adds the todo that was written.
func (v *todos) write(text string) {
	t, _ := v.understand(text)
	if t.Summary == "" {
		return
	}
	list, ok := v.c.listFor(v.filter.list)
	if !ok {
		return
	}
	v.add.SetText("")
	v.c.addTodo(v.c.endOf(list), t)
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

// row is what the list shows for r.
func (v *todos) row(r todoRow) widget.Widget {
	cfg := v.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	pad := cfg.Space(tokens.SpaceSM)
	if r.isHeading() {
		text := widget.NewLabel(cfg.Face(styling.Body), r.heading, 0)
		text.AddClass(css.Heading)
		line.AddClass("calendar-todo-heading")
		line.SetPadding(render.Insets{Left: pad, Right: pad, Top: cfg.Space(tokens.SpaceMD), Bottom: cfg.Space(tokens.SpaceXS)})
		line.AppendAligned(text, true, widget.AlignCenter)
		return line
	}
	t := r.task
	k, _ := v.c.calendar(t.List)
	line.AddClass("calendar-todo")
	line.SetClass("done", t.Done != 0)
	line.SetPadding(render.Insets{Left: pad + r.depth*cfg.Px(todoIndent), Right: pad, Top: cfg.Space(tokens.SpaceXS), Bottom: cfg.Space(tokens.SpaceXS)})
	check := widget.NewCheckButton(t.Done != 0)
	check.AddClass("calendar-todo-check")
	check.SetColor(v.c.book.color(k.Look.Color))
	check.SetAccessibleName(title(t.Todo.Summary))
	check.SetEnabled(!t.ReadOnly)
	check.OnChanged = func(on bool) { v.c.setDone(t, on) }
	beside := widget.NewBox(widget.Column, 0, 0)
	beside.SetPadding(render.Insets{Top: cfg.Px(checkDrop)})
	beside.Append(check, false)
	line.AppendAligned(beside, false, widget.AlignStart)

	name := widget.NewLabel(cfg.Face(styling.Body), title(t.Todo.Summary), 0)
	name.AddClass("calendar-todo-name")
	name.SetEllipsize(widget.EllipsizeEnd)
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(name, false)
	about := v.about(r)
	if len(about) > 0 {
		more := widget.NewLabel(cfg.Face(styling.Caption), strings.Join(about, " · "), 0)
		more.AddClass(css.Caption, css.DimLabel, css.Numeric)
		more.SetClass("late", v.late(t) || v.c.problems.saidOf(t.Key) != "")
		more.SetEllipsize(widget.EllipsizeEnd)
		text.Append(more, false)
	}
	line.Append(text, true)
	line.SetAccessibleName(strings.Join(append([]string{title(t.Todo.Summary)}, about...), ", "))
	return line
}

func (v *todos) late(t calendarapi.Task) bool {
	day := v.c.plannedDay(t.Todo)
	return t.Done == 0 && !day.IsZero() && day.Before(v.c.today())
}

// about is what a row says below the todo's name: what the heading above it
// does not say already.
func (v *todos) about(r todoRow) []string {
	t := r.task
	said := t.Todo
	sameDay := !r.day.IsZero() && !r.day.Before(v.c.today())
	if sameDay {
		said.Start, said.Due = calendarapi.Moment{}, calendarapi.Moment{}
	}
	out := v.c.sayTodo(said)
	if wrong := v.c.problems.saidOf(t.Key); wrong != "" {
		out = append([]string{wrong}, out...)
	}
	if at := planned(t.Todo); sameDay && at.Kind != calendarapi.Day {
		out = append([]string{v.c.names.clockTime(at.In(v.c.cfg.Zone))}, out...)
	}
	if v.filter.scope == todosToday || v.filter.scope == todosUpcoming {
		k, _ := v.c.calendar(t.List)
		out = append(out, k.Look.Name)
	}
	if note, _, _ := strings.Cut(strings.TrimSpace(t.Todo.Description), "\n"); note != "" {
		out = append(out, note)
	}
	return out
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

var priorityMessages = map[level]string{
	levelHigh: "calendar-priority-high", levelMedium: "calendar-priority-medium", levelLow: "calendar-priority-low",
}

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

// todoList is the list with its keys and what is dropped on it.
type todoList struct {
	*widget.List
	v *todos
	// drop is where a todo over the list would go.
	drop *landing
}

type todoRows struct{ v *todos }

func (m todoRows) Len() int { return len(m.v.rows) }

func (m todoRows) Row(i int) widget.Widget { return m.v.row(m.v.rows[i]) }

func newTodoList(v *todos) *todoList {
	l := &todoList{v: v, List: widget.NewList(todoRows{v}, 0)}
	l.SetVariedHeights(true)
	l.AddClass("calendar-todo-list")
	l.SetAccessibleName(locale.T().Get("calendar-view-todos"))
	l.SetSingleClickActivate(false)
	l.OnActivate = func(i int) {
		if r, ok := l.at(i); ok {
			v.c.openTodo(r.task)
		}
	}
	l.DragContent = l.drag
	return l
}

// at is the todo in row i, if that has one.
func (l *todoList) at(i int) (todoRow, bool) {
	if i < 0 || i >= len(l.v.rows) || l.v.rows[i].isHeading() {
		return todoRow{}, false
	}
	return l.v.rows[i], true
}

// KeyAction implements widget.KeyActionHandler.
func (l *todoList) KeyAction(a widget.KeyAction, mods widget.Mods) {
	r, ok := l.at(l.Selected())
	switch {
	case ok && a == widget.KeySpace:
		l.v.c.setDone(r.task, r.task.Done == 0)
	case ok && a == widget.KeyDelete:
		l.v.c.removeTodo(r.task)
	case ok && mods&widget.ModAlt != 0 && a == widget.KeyUp:
		l.v.shift(l.Selected(), -1)
	case ok && mods&widget.ModAlt != 0 && a == widget.KeyDown:
		l.v.shift(l.Selected(), 1)
	default:
		l.List.KeyAction(a, mods)
	}
}

// TrapTab implements widget.TabTrapper: Tab makes a todo a part of the one
// above it, and Shift+Tab takes it out again.
func (l *todoList) TrapTab(dir widget.FocusDirection) bool {
	r, ok := l.at(l.Selected())
	if !ok || !l.v.ordered() || r.task.ReadOnly {
		return false
	}
	if dir == widget.FocusBackward {
		return l.v.unnest(r)
	}
	return l.v.nest(r)
}

// ordered reports whether the rows are in the lists' order, which is where a
// todo can be put after another.
func (v *todos) ordered() bool { return v.filter.scope == todosAll || v.filter.scope == todosOf }

// like are the todos beside t: of its list and its parent, in order.
func (v *todos) like(t calendarapi.Task) []calendarapi.Task {
	var out []calendarapi.Task
	for _, r := range v.rows {
		if !r.isHeading() && r.task.List == t.List && r.task.Parent == t.Parent && r.task.Done == 0 {
			out = append(out, r.task)
		}
	}
	return out
}

func (v *todos) place(t calendarapi.Task) int {
	return slices.IndexFunc(v.like(t), func(o calendarapi.Task) bool { return o.Key == t.Key })
}

func (v *todos) nest(r todoRow) bool {
	like, at := v.like(r.task), v.place(r.task)
	if at <= 0 {
		return false
	}
	parent := like[at-1]
	to := calendarapi.Place{List: r.task.List, Parent: parent.UID}
	for _, o := range v.tasks {
		if o.Parent == parent.UID && o.List == parent.List {
			to.After = o.Key.Entry
		}
	}
	v.c.placeTodo(r.task, to)
	return true
}

func (v *todos) unnest(r todoRow) bool {
	at := slices.IndexFunc(v.tasks, func(o calendarapi.Task) bool { return o.UID == r.task.Parent && o.List == r.task.List })
	if r.task.Parent == "" || at < 0 {
		return false
	}
	parent := v.tasks[at]
	v.c.placeTodo(r.task, calendarapi.Place{List: r.task.List, Parent: parent.Parent, After: parent.Key.Entry})
	return true
}

// shift moves the todo of row i among its like.
func (v *todos) shift(i, by int) {
	r, ok := v.list.at(i)
	if !ok || !v.ordered() {
		return
	}
	like, at := v.like(r.task), v.place(r.task)
	if to := at + by; at < 0 || to < 0 || to >= len(like) {
		return
	}
	place := calendarapi.Place{List: r.task.List, Parent: r.task.Parent}
	if by > 0 {
		place.After = like[at+1].Key.Entry
	} else if at > 1 {
		place.After = like[at-2].Key.Entry
	}
	v.c.placeTodo(r.task, place)
}

// landing is where a todo that is dragged would go: to a place in a list, or
// to a day; the line is where in the view that is.
type landing struct {
	place calendarapi.Place
	day   widget.Date
	line  render.Rect
}

func (l *todoList) drag(rows []int) *widget.DragContent {
	r, ok := l.at(rows[0])
	if !ok || r.task.ReadOnly {
		return nil
	}
	l.v.c.dragged = &r.task
	return &widget.DragContent{
		Content: transfer.Merge(
			transfer.Later(todoMime, func() ([]byte, error) { return []byte(r.task.UID), nil }),
			transfer.Later(mediatype.TitledLink, func() ([]byte, error) {
				return transfer.EncodeLinks([]transfer.Link{{Title: r.task.Todo.Summary, Address: link.Address{Kind: link.Todo, ID: r.task.UID}.String()}}), nil
			}),
		),
		Actions: transfer.ActionMove | transfer.ActionCopy,
		OnDone:  func(transfer.Action) { l.v.c.dragged = nil },
	}
}

// DragEnter implements widget.DragEnterer.
func (l *todoList) DragEnter(mimes []string, p widget.Point) string {
	if !slices.Contains(mimes, todoMime) {
		return accepts(mimes, dropped)
	}
	l.land(p)
	if l.drop == nil {
		return ""
	}
	return todoMime
}

// DragHover implements widget.DragHoverer.
func (l *todoList) DragHover(p widget.Point) { l.land(p) }

// DragLeave implements widget.DragLeaver.
func (l *todoList) DragLeave() { l.setDrop(nil) }

// Drop implements widget.Dropper.
func (l *todoList) Drop(kind string, data []byte, p widget.Point) {
	if kind != todoMime {
		l.v.c.takeDrop(kind, data, dropPlace{calendar: l.v.filter.list, todos: true})
		return
	}
	l.land(p)
	to, t := l.drop, l.v.c.dragged
	l.setDrop(nil)
	switch {
	case to == nil || t == nil:
	case !to.day.IsZero():
		l.v.c.planTodo(*t, to.day)
	default:
		l.v.c.placeTodo(*t, to.place)
	}
}

func (l *todoList) setDrop(d *landing) {
	l.drop = d
	l.Invalidate()
}

// land finds where a todo dragged to p goes: in the upper half of a row before
// it, in the lower after it, and as a part of it where p is further in.
func (l *todoList) land(p widget.Point) {
	l.setDrop(nil)
	i := l.IndexAt(p)
	if i < 0 || i >= len(l.v.rows) || l.v.c.dragged == nil {
		return
	}
	r := l.v.rows[i]
	at, ok := l.ItemBounds(i)
	if !ok {
		return
	}
	cfg := l.v.c.cfg
	line := render.Rect{X: at.X, Y: at.Y + at.H - cfg.Px(1), W: at.W, H: cfg.Px(2)}
	if !l.v.ordered() {
		if !r.day.IsZero() && !r.day.Before(l.v.c.today()) {
			l.setDrop(&landing{day: r.day, line: line})
		}
		return
	}
	if r.isHeading() {
		l.setDrop(&landing{place: calendarapi.Place{List: r.list}, line: line})
		return
	}
	t := r.task
	if t.Done != 0 || l.v.within(t, *l.v.c.dragged) {
		return
	}
	indent := func(depth int) int { return cfg.Space(tokens.SpaceSM) + depth*cfg.Px(todoIndent) }
	line.X, line.W = line.X+indent(r.depth), line.W-indent(r.depth)
	place := calendarapi.Place{List: t.List, Parent: t.Parent}
	like, n := l.v.like(t), l.v.place(t)
	switch {
	case p.Y < at.Y+at.H/2:
		line.Y = at.Y - cfg.Px(1)
		if n > 0 {
			place.After = like[n-1].Key.Entry
		}
	case p.X > at.X+indent(r.depth+2):
		place.Parent = t.UID
		line.X, line.W = line.X+cfg.Px(todoIndent), line.W-cfg.Px(todoIndent)
	default:
		place.After = t.Key.Entry
	}
	l.setDrop(&landing{place: place, line: line})
}

// within reports whether t is whole, or a part of it.
func (v *todos) within(t, whole calendarapi.Task) bool {
	for range v.tasks {
		if t.Key == whole.Key {
			return true
		}
		at := slices.IndexFunc(v.tasks, func(o calendarapi.Task) bool { return o.UID == t.Parent && o.List == t.List })
		if t.Parent == "" || at < 0 {
			return false
		}
		t = v.tasks[at]
	}
	return false
}

// Paint draws the list and where a todo over it would go.
func (l *todoList) Paint(cv *render.Canvas) {
	l.List.Paint(cv)
	if l.drop != nil {
		cv.FillRect(l.drop.line, widget.Current().Accent)
	}
}
