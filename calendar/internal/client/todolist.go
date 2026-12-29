package client

import (
	"slices"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/internal/client/locale"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/link"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget"
)

// todoList is the list with its keys and what is dropped on it.
type todoList struct {
	*widget.List
	v *todos
	// drop is where a todo over the list would go.
	drop *landing
}

type todoRows struct{ v *todos }

func (m todoRows) Len() int { return len(m.v.rows) }

func (m todoRows) Row(i int) rowWidget { return m.v.row(m.v.rows[i]) }

func newTodoList(v *todos) *todoList {
	l := &todoList{v: v, List: widget.NewList(todoRows{v}, 0)}
	l.SetVariedHeights(true)
	l.AddClass("calendar-todo-list")
	l.SetAccessibleName(locale.T().Get("calendar-view-todos"))
	l.SetSingleClickActivate(false)
	l.SetRowControls(true)
	l.OnActivate = func(i int) {
		if r, ok := l.at(i); ok {
			v.c.openTodo(r.task)
		}
	}
	l.DragContent = l.drag
	return l
}

// menu is the list with what can be done with the todo that is clicked.
func (l *todoList) menu() *widget.ContextMenu {
	return widget.NewContextMenuAt(l.v.c.cfg.Font, l, func(at widget.Point) []widget.MenuItem {
		i := l.IndexAt(at)
		r, ok := l.at(i)
		if !ok {
			return l.v.groupMenu()
		}
		l.Select(i)
		return l.v.c.todoMenu(r.task)
	})
}

// at is the todo in row i, if that has one.
func (l *todoList) at(i int) (todoRow, bool) {
	if i < 0 || i >= len(l.v.rows) || l.v.rows[i].kind != todoLine {
		return todoRow{}, false
	}
	return l.v.rows[i], true
}

func (l *todoList) index(n rowName) int {
	return slices.IndexFunc(l.v.rows, func(r todoRow) bool { return r.name() == n })
}

// choose selects the row called n.
func (l *todoList) choose(n rowName) {
	if at := l.index(n); at >= 0 && at != l.Selected() {
		l.Select(at)
	}
}

func (l *todoList) reveal(n rowName) {
	if at := l.index(n); at >= 0 {
		l.RevealRow(at)
	}
}

// keep has the rows whose widgets can show what they are now do so, and makes
// those of the others anew.
func (l *todoList) keep() {
	now := make(map[rowName]todoRow, len(l.v.rows))
	for _, r := range l.v.rows {
		now[r.name()] = r
	}
	kept := map[rowName]bool{}
	l.EachRow(func(w widget.Widget) {
		row, ok := w.(rowWidget)
		if !ok {
			return
		}
		name := row.shows()
		r, there := now[name]
		kept[name] = there && row.becomes(r)
	})
	l.RowsChanged(func(i int) bool { return !kept[l.v.rows[i].name()] })
}

// foldAway has the rows of todos leave, those in view.
func (l *todoList) foldAway(keys []calendarapi.Key) {
	l.EachRow(func(w widget.Widget) {
		if r, ok := w.(*taskRow); ok && slices.Contains(keys, r.r.task.Key) {
			r.fold()
		}
	})
}

// check checks a todo off or opens it again. The keyboard goes on from one that
// was checked off to the next that is open.
func (l *todoList) check(t calendarapi.Task) {
	on := l.Selected()
	l.v.c.setDone(t, t.Done == 0)
	if t.Done != 0 {
		return
	}
	for i := on + 1; i < len(l.v.rows); i++ {
		if r, ok := l.at(i); ok && r.task.Done == 0 {
			l.Select(i)
			return
		}
	}
}

// chosenRow is the row that is selected, if there is one.
func (l *todoList) chosenRow() (todoRow, bool) {
	if i := l.Selected(); i >= 0 && i < len(l.v.rows) {
		return l.v.rows[i], true
	}
	return todoRow{}, false
}

// fold leaves out what is below a heading or the parts of a todo, or has them
// back.
func (v *todos) fold(r todoRow) { v.setFolded(r, !r.folded) }

func (v *todos) setFolded(r todoRow, on bool) {
	switch {
	case r.kind == headLine:
		v.folded[r.group] = on
	case r.kind == todoLine && r.task.Parts > 0:
		v.closed[r.task.Key] = on
	}
	v.fill()
}

// KeyAction implements widget.KeyActionHandler.
func (l *todoList) KeyAction(a widget.KeyAction, mods widget.Mods) {
	r, ok := l.at(l.Selected())
	row, some := l.chosenRow()
	switch {
	case some && (a == widget.KeyLeft || a == widget.KeyRight):
		l.v.setFolded(row, a == widget.KeyLeft)
	case some && row.kind == headLine && (a == widget.KeySpace || a == widget.KeyEnter):
		l.v.fold(row)
	case ok && a == widget.KeySpace:
		l.check(r.task)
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
func (v *todos) ordered() bool {
	by := v.grouping()
	return !v.byTheDay() && (by == byList || by == byNothing)
}

// like are the todos beside t: of its list and its parent, in order.
func (v *todos) like(t calendarapi.Task) []calendarapi.Task {
	var out []calendarapi.Task
	for _, r := range v.rows {
		if r.kind == todoLine && r.task.List == t.List && r.task.Parent == t.Parent && r.task.Done == 0 {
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
// into a group; the line is where in the view that is.
type landing struct {
	place calendarapi.Place
	group todoGroup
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
	case to.group != nil:
		l.v.c.regroup(*t, to.group)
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
		if r.group != nil && r.group.takes(l.v.c) {
			l.setDrop(&landing{group: r.group, line: line})
		}
		return
	}
	if r.kind != todoLine {
		if r.group.takes(l.v.c) {
			l.setDrop(&landing{place: calendarapi.Place{List: r.group.into()}, line: line})
		}
		return
	}
	t := r.task
	if t.Done != 0 || l.v.within(t, *l.v.c.dragged) {
		return
	}
	indent := func(depth int) int { return cfg.Px(gutterW) + cfg.Space(tokens.SpaceSM) + depth*cfg.Px(todoIndent) }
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
