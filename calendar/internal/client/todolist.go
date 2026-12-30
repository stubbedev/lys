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

// todoList is a list of todos with its keys and what is dropped on it: all that
// are on show, or those of a column of the board.
type todoList struct {
	*widget.List
	v    *todos
	rows []todoRow
	// group is that of the column it is, nil for the list of all.
	group todoGroup
	// drop is where a todo over the list would go.
	drop *landing
}

type todoRows struct{ l *todoList }

func (m todoRows) Len() int { return len(m.l.rows) }

func (m todoRows) Row(i int) rowWidget { return m.l.row(m.l.rows[i]) }

func (l *todoList) row(r todoRow) rowWidget {
	switch {
	case r.kind == headLine:
		return newHeadingRow(l.v, r)
	case r.kind == addLine:
		return l.v.inline.root
	case l.group != nil:
		return newCard(l, r)
	default:
		return newTaskRow(l, r)
	}
}

// newTodoList is the list of the todos of group, or of all for nil.
func newTodoList(v *todos, group todoGroup) *todoList {
	l := &todoList{v: v, group: group}
	l.List = widget.NewList(todoRows{l}, 0)
	l.SetVariedHeights(true)
	l.AddClass("calendar-todo-list")
	l.SetAccessibleName(locale.T().Get("calendar-view-todos"))
	l.SetSingleClickActivate(true)
	l.SetRowControls(true)
	l.OnActivate = func(i int) {
		if r, ok := l.at(i); ok {
			v.c.openTodo(r.task)
		}
	}
	l.DragContent = l.drag
	return l
}

// become has the list hold rows, all of them made anew where what they are drawn
// by is another.
func (l *todoList) become(rows []todoRow, anew bool) {
	was, stood := l.rows, l.Selected()
	var chosen rowName
	if stood >= 0 && stood < len(was) {
		chosen = was[stood].name()
	}
	if anew {
		l.rows = rows
		l.Refresh()
	} else {
		l.replace(rows)
	}
	if stood < 0 || len(rows) == 0 {
		return
	}
	at := l.index(chosen)
	if at < 0 {
		at = min(stood, len(rows)-1)
	}
	if at != l.Selected() {
		l.Select(at)
	}
}

// replace has the rows between those at both ends that stay go and come.
func (l *todoList) replace(rows []todoRow) {
	was, now := l.rows, rows
	head := 0
	for head < len(was) && head < len(now) && was[head].name() == now[head].name() {
		head++
	}
	tail := 0
	for tail < len(was)-head && tail < len(now)-head && was[len(was)-1-tail].name() == now[len(now)-1-tail].name() {
		tail++
	}
	if gone := len(was) - head - tail; gone > 0 {
		l.rows = slices.Concat(was[:head], was[head+gone:])
		l.RowsRemoved(head, gone)
	}
	l.rows = rows
	if come := len(now) - head - tail; come > 0 {
		l.RowsInserted(head, come)
	}
	l.keep()
}

// menu is the list with what can be done with the todo that is clicked.
func (l *todoList) menu() *widget.ContextMenu {
	return widget.NewContextMenuAt(l.v.c.cfg.Font, l, func(at widget.Point) []widget.MenuItem {
		i := l.IndexAt(at)
		r, ok := l.at(i)
		if !ok {
			return l.v.arrangeMenu()
		}
		l.Select(i)
		return l.v.c.todoMenu(r.task)
	})
}

// at is the todo in row i, if that has one.
func (l *todoList) at(i int) (todoRow, bool) {
	if i < 0 || i >= len(l.rows) || l.rows[i].kind != todoLine {
		return todoRow{}, false
	}
	return l.rows[i], true
}

func (l *todoList) index(n rowName) int {
	return slices.IndexFunc(l.rows, func(r todoRow) bool { return r.name() == n })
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
	now := make(map[rowName]todoRow, len(l.rows))
	for _, r := range l.rows {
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
	l.RowsChanged(func(i int) bool { return !kept[l.rows[i].name()] })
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
	for i := on + 1; i < len(l.rows); i++ {
		if r, ok := l.at(i); ok && r.task.Done == 0 {
			l.Select(i)
			return
		}
	}
}

// chosenRow is the row that is selected, if there is one.
func (l *todoList) chosenRow() (todoRow, bool) {
	if i := l.Selected(); i >= 0 && i < len(l.rows) {
		return l.rows[i], true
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
	across := map[widget.KeyAction]int{widget.KeyLeft: -1, widget.KeyRight: 1}[a]
	switch {
	case l.group != nil && across != 0 && mods&widget.ModAlt != 0:
		if ok {
			l.v.board.carry(l, r.task, across)
		}
	case l.group != nil && across != 0:
		l.v.board.cross(l, across)
	case some && (a == widget.KeyLeft || a == widget.KeyRight):
		l.v.setFolded(row, a == widget.KeyLeft)
	case some && row.kind == headLine && (a == widget.KeySpace || a == widget.KeyEnter):
		l.v.fold(row)
	case ok && a == widget.KeySpace:
		l.check(r.task)
	case ok && a == widget.KeyEnter:
		l.v.page.open(r.task)
		l.v.page.enter()
	case ok && a == widget.KeyDelete:
		l.v.c.removeTodo(r.task)
	case ok && mods&widget.ModAlt != 0 && a == widget.KeyUp:
		l.v.shift(r, -1)
	case ok && mods&widget.ModAlt != 0 && a == widget.KeyDown:
		l.v.shift(r, 1)
	default:
		l.List.KeyAction(a, mods)
		if r, ok := l.at(l.Selected()); ok && l.v.page.shows() {
			l.v.page.open(r.task)
		}
	}
}

// TrapTab implements widget.TabTrapper: Tab makes a todo a part of the one
// above it, and Shift+Tab takes it out again.
func (l *todoList) TrapTab(dir widget.FocusDirection) bool {
	r, ok := l.at(l.Selected())
	if !ok || !l.v.ordered() || r.task.ReadOnly || l.group != nil {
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
	return v.sorting() == asPlaced && !v.byTheDay() && (by == byList || by == byNothing)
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

// shift moves the todo of r among its like.
func (v *todos) shift(r todoRow, by int) {
	if !v.ordered() {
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
// into a group. Where in the view that is, is a line between the todos or a
// frame around them.
type landing struct {
	place       calendarapi.Place
	group       todoGroup
	line, frame render.Rect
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
	if l.v.c.dragged == nil {
		return
	}
	if i < 0 || i >= len(l.rows) || l.group != nil && !l.v.ordered() {
		l.landIn(l.group)
		return
	}
	r := l.rows[i]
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
	indent := func(depth int) int {
		if l.group != nil {
			return 0
		}
		return cfg.Px(gutterW) + cfg.Space(tokens.SpaceSM) + depth*cfg.Px(todoIndent)
	}
	line.X, line.W = line.X+indent(r.depth), line.W-indent(r.depth)
	place := calendarapi.Place{List: t.List, Parent: t.Parent}
	like, n := l.v.like(t), l.v.place(t)
	switch {
	case p.Y < at.Y+at.H/2:
		line.Y = at.Y - cfg.Px(1)
		if n > 0 {
			place.After = like[n-1].Key.Entry
		}
	case l.group == nil && p.X > at.X+indent(r.depth+2):
		place.Parent = t.UID
		line.X, line.W = line.X+cfg.Px(todoIndent), line.W-cfg.Px(todoIndent)
	default:
		place.After = t.Key.Entry
	}
	l.setDrop(&landing{place: place, line: line})
}

// landIn has a todo that is dragged go into g, the whole of the list, unless it
// is there already.
func (l *todoList) landIn(g todoGroup) {
	if g != nil && l.v.c.receives(g) && l.v.groupIn(*l.v.c.dragged) != g {
		l.setDrop(&landing{group: g, frame: l.room()})
	}
}

// room is where todos go that have no place among the others: the whole of the
// list, or where the first card of an empty one comes.
func (l *todoList) room() render.Rect {
	all := l.Bounds()
	if len(l.rows) > 0 {
		return all
	}
	cfg := l.v.c.cfg
	in := cfg.Space(tokens.SpaceSM)
	return render.Rect{X: all.X + in, Y: all.Y, W: all.W - 2*in, H: min(cfg.Px(slotH), all.H)}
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
	switch now := widget.Current(); {
	case l.drop == nil:
	case !l.drop.frame.Empty():
		cv.RoundedBorder(l.drop.frame, render.UniformCorners(now.Radius), render.UniformInsets(l.v.c.cfg.Px(2)), now.Accent)
	default:
		cv.FillRect(l.drop.line, now.Accent)
	}
}
