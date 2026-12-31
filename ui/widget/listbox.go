package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/widget/css"
)

// ListBox is a non-virtualized list of rows: every row is a child
// widget kept in the tree, measured and painted in order, so it is
// for short lists where a List's viewport recycling would be overhead.
// Selection is pointer and keyboard driven through the embedded
// selection model; OnSelectionChanged fires once per gesture, OnActivate
// on row activation (a double-click or a single click when
// SetSingleClickActivate is on).
type ListBox struct {
	node
	last arrangement
	selection
	rows         []*ListBoxRow
	filterFn     func(*ListBoxRow) bool
	sortFn       func(a, b *ListBoxRow) int
	headerFn     func(*ListBoxRow) Widget
	order        []int
	hidden       []bool
	ph           Widget
	minHeight    int
	singleClick  bool
	noSeparators bool

	OnSelectionChanged func(rows []int)
	OnActivate         func(i int)
}

// ListBoxRow is one row in a ListBox: a child widget with an optional
// header, selectable and activatable flags, and the row's own CSS box.
type ListBoxRow struct {
	node
	last        arrangement
	box         *ListBox
	child       Widget
	header      Widget
	headH       int
	selectable  bool
	activatable bool
}

// NewListBox returns an empty single-select ListBox styled as a
// boxed list (CSS class boxedList).
func NewListBox() *ListBox {
	l := &ListBox{singleClick: true}
	l.AddClass(css.BoxedList)
	l.initSelection(l, SelectionSingle)
	return l
}

func (l *ListBox) elementName() (Widget, string) { return l, "list" }

// SetSingleClickActivate toggles whether a plain click activates a
// row (on by default); off means activation needs a double-click.
func (l *ListBox) SetSingleClickActivate(on bool) { l.singleClick = on }

// SetSeparators toggles the line between two rows (on by default); off suits a
// list whose rows are rounded, as a sidebar's.
func (l *ListBox) SetSeparators(on bool) {
	if l.noSeparators == !on {
		return
	}
	l.noSeparators = !on
	l.Invalidate()
}

func (l *ListBox) count() int { return len(l.rows) }

func (l *ListBox) selectionSync() {
	for i, r := range l.rows {
		if on := l.isSelected(i); r.HasState(StateSelected) != on {
			r.SetState(StateSelected, on)
			r.Invalidate()
		}
	}
	MarkA11yChanged()
}

func (l *ListBox) selectionNotify() {
	if l.OnSelectionChanged != nil {
		l.OnSelectionChanged(l.Selection())
	}
}

func (l *ListBox) selectionSingle(int) {}

func (l *ListBox) reveal(i int) {
	if r := l.RowAt(i); r != nil {
		l.revealItem(i, r)
	}
}

// item is row i as a Widget, nil when there is none.
func (l *ListBox) item(i int) Widget {
	if r := l.RowAt(i); r != nil {
		return r
	}
	return nil
}

func (l *ListBox) activate(i int) {
	if r := l.RowAt(i); r != nil && r.activatable && l.OnActivate != nil {
		l.OnActivate(i)
	}
}

// Append adds w as a new row at the end and returns the row.
func (l *ListBox) Append(w Widget) *ListBoxRow { return l.Insert(len(l.rows), w) }

// Insert adds w as a new row at position i (clamped to the ends) and
// returns the row.
func (l *ListBox) Insert(i int, w Widget) *ListBoxRow {
	r := NewListBoxRow(w)
	r.box = l
	i = min(max(i, 0), len(l.rows))
	l.rows = append(l.rows, nil)
	copy(l.rows[i+1:], l.rows[i:])
	l.rows[i] = r
	l.hidden = append(l.hidden, false)
	copy(l.hidden[i+1:], l.hidden[i:])
	l.hidden[i] = false
	l.inserted(i, 1)
	setParents(l, r)
	l.recompute()
	restyleChange(l, childAt(i))
	return r
}

// NewListBoxRow is a row showing w, for a ListBox filled by key.
func NewListBoxRow(w Widget) *ListBoxRow {
	r := &ListBoxRow{child: w, selectable: true, activatable: true}
	r.AddClass(css.Activatable)
	r.cursorName = xcursor.ShapePointer
	setParents(r, w)
	return r
}

// follow has the list hold n rows, what was row i being row to[i] now, or
// gone where that is -1. row makes the others, and those stale reports by
// the index they had; what neither moves nor changes is not laid out again.
func (l *ListBox) follow(to []int, stale func(was int) bool, n int, row func(i int) *ListBoxRow) {
	was, rows := l.rows, make([]*ListBoxRow, n)
	var gone []*ListBoxRow
	for i, r := range was {
		if to[i] < 0 || stale(i) {
			gone = append(gone, r)
		} else {
			rows[to[i]] = r
		}
	}
	first := min(firstMoved(to), n)
	come := false
	for i := range rows {
		if rows[i] == nil {
			rows[i] = row(i)
			rows[i].box = l
			setParents(l, rows[i])
			rows[i].Invalidate()
			first, come = min(first, i), true
		}
	}
	if len(gone) == 0 && !come && first == n {
		return
	}
	l.rows, l.hidden = rows, make([]bool, n)
	for _, r := range gone {
		l.InvalidateRect(r.ink.Grow(r.bounds))
		l.detach(r)
	}
	if l.ph != nil && (len(was) == 0 || n == 0) {
		l.Invalidate()
	}
	l.followed(func(i int) int {
		if i < 0 {
			return i
		}
		return to[i]
	})
	l.reorder()
	if l.headerFn != nil {
		l.rerunHeaders()
	}
	l.dropLayout()
	l.owePaint(damageState)
	restyleChange(l, childrenBetween(first, max(first, n-1)))
}

// detach lets go of a row that left the list.
func (l *ListBox) detach(r *ListBoxRow) {
	if r.header != nil {
		clearParents(r.header)
	}
	notifyRemoved(r.child)
	clearParents(r, r.child)
	r.box = nil
}

func (r *ListBoxRow) elementName() (Widget, string) { return r, "row" }

// RemoveAt removes the row at position i, doing nothing when i is
// out of range.
func (l *ListBox) RemoveAt(i int) {
	if i < 0 || i >= len(l.rows) {
		return
	}
	r := l.rows[i]
	l.rows = append(l.rows[:i], l.rows[i+1:]...)
	l.hidden = append(l.hidden[:i], l.hidden[i+1:]...)
	l.removed(i, 1)
	l.detach(r)
	l.recompute()
	restyleChange(l, childAt(i))
}

// Move relocates the row at from to position to (both clamped to the
// row range), adjusting the selection to follow.
func (l *ListBox) Move(from, to int) {
	if from < 0 || from >= len(l.rows) {
		return
	}
	to = min(max(to, 0), len(l.rows)-1)
	if from == to {
		return
	}
	r := l.rows[from]
	l.rows = slices.Insert(slices.Delete(l.rows, from, from+1), to, r)
	h := l.hidden[from]
	l.hidden = slices.Insert(slices.Delete(l.hidden, from, from+1), to, h)
	l.moved(from, to)
	l.recompute()
	restyleChange(l, childMoved(from, to))
}

// Len returns the number of rows.
func (l *ListBox) Len() int { return len(l.rows) }

// RowAt returns the row at position i, or nil when i is out of range.
func (l *ListBox) RowAt(i int) *ListBoxRow {
	if i < 0 || i >= len(l.rows) {
		return nil
	}
	return l.rows[i]
}

// Children returns the rows in order, then the placeholder: what tree
// walks (the restyle pass, focus traversal, the accessibility bridge)
// descend into, as for every container.
func (l *ListBox) Children() []Widget { return l.AppendChildren(make([]Widget, 0, len(l.rows)+1)) }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (l *ListBox) AppendChildren(buf []Widget) []Widget {
	for _, r := range l.rows {
		buf = append(buf, r)
	}
	if l.ph != nil {
		buf = append(buf, l.ph)
	}
	return buf
}

// Rows returns every row widget in order.
func (l *ListBox) Rows() []Widget {
	out := make([]Widget, len(l.rows))
	for i, r := range l.rows {
		out[i] = r
	}
	return out
}

// SetMinHeight floors the height the list measures to, in logical
// pixels: a filter that hides rows keeps the box's extent, so the
// layout around it never moves.
func (l *ListBox) SetMinHeight(h int) {
	if h == l.minHeight {
		return
	}
	l.minHeight = h
	l.InvalidateLayout()
}

// SetPlaceholder sets a widget shown when no row is visible, replacing
// any previous placeholder.
func (l *ListBox) SetPlaceholder(w Widget) {
	if w == l.ph {
		return
	}
	if l.ph != nil {
		clearParents(l.ph)
	}
	l.ph = w
	if w != nil {
		setParents(l, w)
	}
	l.InvalidateLayout()
}

// SetFilterFunc installs a filter: rows where keep returns false are
// hidden, and the list is recomputed. A nil keep clears the filter.
func (l *ListBox) SetFilterFunc(keep func(*ListBoxRow) bool) {
	l.filterFn = keep
	l.rearrangeRows()
}

// SetSortFunc installs a sort comparator and recomputes the row
// order. A nil cmp clears the sort, restoring insertion order.
func (l *ListBox) SetSortFunc(cmp func(a, b *ListBoxRow) int) {
	l.sortFn = cmp
	l.rearrangeRows()
}

// SetHeaderFunc installs a header builder: fn is called per row to
// produce its header widget (nil for none), and the headers are
// rerun. A nil fn clears all headers.
func (l *ListBox) SetHeaderFunc(fn func(*ListBoxRow) Widget) {
	l.headerFn = fn
	l.rerunHeaders()
}

// InvalidateFilter re-runs the filter, and relayouts where that hides or
// shows a row.
func (l *ListBox) InvalidateFilter() { l.rearrangeRows() }

// InvalidateSort re-runs the sort, and relayouts where that moves a row.
func (l *ListBox) InvalidateSort() { l.rearrangeRows() }

func (l *ListBox) rearrangeRows() {
	if l.reorder() {
		l.InvalidateLayout()
	}
}

// InvalidateHeaders reruns every row's header builder and relayouts.
func (l *ListBox) InvalidateHeaders() { l.rerunHeaders() }

func (l *ListBox) recompute() {
	l.reorder()
	l.InvalidateLayout()
}

// reorder runs the filter and the sort, and reports whether other rows show
// than did, or in another order.
func (l *ListBox) reorder() bool {
	order := make([]int, 0, len(l.rows))
	for i, r := range l.rows {
		keep := l.filterFn == nil || l.filterFn(r)
		l.hidden[i] = !keep
		if keep {
			order = append(order, i)
		}
	}
	if l.sortFn != nil {
		slices.SortStableFunc(order, func(a, b int) int { return l.sortFn(l.rows[a], l.rows[b]) })
	}
	changed := !slices.Equal(order, l.order)
	l.order = order
	l.dropHiddenSelection()
	return changed
}

func (l *ListBox) dropHiddenSelection() {
	before := l.Selection()
	switch l.mode {
	case SelectionMultiple:
		set := make(map[int]struct{}, len(l.multi))
		for i := range l.multi {
			if !l.hidden[i] {
				set[i] = struct{}{}
			}
		}
		l.applyMulti(set)
	case SelectionBrowse:
		if l.sel >= 0 && l.hidden[l.sel] {
			l.sel = -1
			for _, i := range l.order {
				l.sel = i
				break
			}
		}
	case SelectionSingle:
		if l.sel >= 0 && l.hidden[l.sel] {
			l.sel = -1
		}
	}
	l.selectionSync()
	if after := l.Selection(); !slices.Equal(before, after) {
		l.notify()
	}
}

func (l *ListBox) rerunHeaders() {
	for _, r := range l.rows {
		if r.header != nil {
			clearParents(r.header)
		}
		r.header = nil
		if l.headerFn != nil {
			if h := l.headerFn(r); h != nil {
				r.header = h
				setParents(r, h)
			}
		}
	}
	l.InvalidateLayout()
}

func (l *ListBox) anyVisible() bool {
	for _, i := range l.order {
		if ownVisible(l.rows[i]) {
			return true
		}
	}
	return false
}

func (l *ListBox) placeholderShown() bool {
	return l.ph != nil && !l.anyVisible() && ownVisible(l.ph)
}

func (l *ListBox) indexAt(p Point) int {
	for _, i := range l.order {
		if ownVisible(l.rows[i]) && l.rows[i].bounds.Contains(p.X, p.Y) {
			return i
		}
	}
	return -1
}

func (l *ListBox) rowClick(i int) {
	r := l.RowAt(i)
	if r == nil {
		return
	}
	if r.selectable {
		l.click(i)
	}
	if l.singleClick && l.mode != SelectionMultiple && r.activatable {
		l.activate(i)
	}
}

// KeyAction forwards a keyboard action to the selection model when
// the list is enabled.
func (l *ListBox) KeyAction(a KeyAction, mods Mods) {
	if IsEnabled(l) {
		l.key(a, mods, l.navigate)
	}
}

func (l *ListBox) navigate(from int, a KeyAction) (int, bool) {
	if a != KeyUp && a != KeyDown {
		return 0, false
	}
	navigable := func(i int) bool { return !l.hidden[i] && l.rows[i].selectable }
	pos := slices.Index(l.order, from)
	if pos < 0 {
		for _, i := range l.order {
			if navigable(i) {
				return i, true
			}
		}
		return 0, false
	}
	step := -1
	if a == KeyDown {
		step = 1
	}
	for p := pos + step; p >= 0 && p < len(l.order); p += step {
		if navigable(l.order[p]) {
			return l.order[p], true
		}
	}
	return from, true
}

// Measure reports the widest visible row by their total height (or the
// placeholder's request), at least the minimum height.
func (l *ListBox) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := l.measureHit(axis, forSize); ok {
		return sz
	}
	v := l.style(l)
	box := boxOf(v, render.Insets{})
	return l.measureStore(axis, forSize, measureBox(v, box, axis, forSize, func(axis Axis, forSize int) Sizes {
		var req Sizes
		switch {
		case l.placeholderShown():
			req = measureChild(l, l.ph, axis, forSize)
		case axis == Row:
			for _, i := range l.order {
				if r := l.rows[i]; ownVisible(r) {
					req = req.widest(measureChild(l, r, Row, forSize))
				}
			}
		default:
			for _, i := range l.order {
				if r := l.rows[i]; ownVisible(r) {
					req = req.plus(measureChild(l, r, Column, forSize))
				}
			}
		}
		if axis == Column {
			req = req.atLeast(l.minHeight)
		}
		return req
	}))
}

// Arrange lays out the visible rows top to bottom inside the box.
func (l *ListBox) Arrange(r render.Rect) {
	if l.last.holds(l, r) {
		return
	}
	defer l.last.begin(&l.node, r).end()
	border, inner := boxRects(boxOf(l.style(l), render.Insets{}), r)
	l.node.Arrange(border)
	y := inner.Y
	for _, i := range l.order {
		r := l.rows[i]
		if !ownVisible(r) {
			continue
		}
		h := measureChild(l, r, Column, inner.W).Nat
		ArrangeOwn(r, render.Rect{X: inner.X, Y: y, W: inner.W, H: h})
		setParents(l, r)
		y += h
	}
	if l.placeholderShown() {
		arrangeChild(l.ph, inner)
	}
	l.revealArranged(l.item)
}

// listBoxSeparatorInset is how far a row separator stays clear of the
// box's sides and listBoxSeparatorW its thickness, at scale 1.
const (
	listBoxSeparatorInset = 8
	listBoxSeparatorW     = 1
)

// Paint draws the box background, the row separators, and the
// visible rows in order.
func (l *ListBox) Paint(cv *render.Canvas) {
	paintCSSBox(cv, l.style(l), l.bounds)
	th := Current()
	prev := false
	for _, i := range l.order {
		r := l.rows[i]
		if !ownVisible(r) {
			continue
		}
		if prev && !l.noSeparators && (r.header == nil || !ownVisible(r.header)) {
			b := r.bounds
			in := th.Px(listBoxSeparatorInset)
			cv.FillRect(render.Rect{X: b.X + in, Y: b.Y, W: b.W - 2*in, H: th.Px(listBoxSeparatorW)}, th.Border)
		}
		prev = true
		PaintChild(cv, r)
	}
	if l.placeholderShown() {
		PaintChild(cv, l.ph)
	}
}

// HitTest returns the topmost visible row under p, or the
// placeholder when it is shown, or the list itself.
func (l *ListBox) HitTest(p Point) Widget {
	for _, i := range l.order {
		r := l.rows[i]
		if !ownVisible(r) {
			continue
		}
		if hit := HitChild(r, p); hit != nil {
			return hit
		}
	}
	if l.placeholderShown() {
		return l.HitLeaf(l.ph, p)
	}
	return l.HitLeaf(l, p)
}

// Child returns the row's content widget.
func (r *ListBoxRow) Child() Widget { return r.child }

// Header returns the row's header widget, or nil when it has none.
func (r *ListBoxRow) Header() Widget { return r.header }

// Index returns the row's position in its ListBox, or -1 when
// detached.
func (r *ListBoxRow) Index() int {
	if r.box != nil {
		return slices.Index(r.box.rows, r)
	}
	return -1
}

// ChildVisible reports whether the list shows the row: false while its
// filter hides it (gtk_widget_get_child_visible), true when detached.
func (r *ListBoxRow) ChildVisible() bool {
	i := r.Index()
	return i < 0 || !r.box.hidden[i]
}

// Visible reports whether the row shows: its own visibility and whether
// the list's filter shows it.
func (r *ListBoxRow) Visible() bool { return r.node.Visible() && r.ChildVisible() }

// SetSelectable toggles whether the row responds to selection
// gestures.
func (r *ListBoxRow) SetSelectable(on bool) { r.selectable = on }

// Selectable reports whether the row responds to selection gestures.
func (r *ListBoxRow) Selectable() bool { return r.selectable }

// SetActivatable toggles whether the row can be activated (firing
// the list's OnActivate); it also sets the cursor and activatable CSS
// class accordingly.
func (r *ListBoxRow) SetActivatable(on bool) {
	if r.activatable == on {
		return
	}
	r.activatable = on
	r.cursorName = ""
	if on {
		r.cursorName = xcursor.ShapePointer
		r.AddClass(css.Activatable)
	} else {
		r.RemoveClass(css.Activatable)
	}
	r.Invalidate()
}

// Activatable reports whether the row can be activated.
func (r *ListBoxRow) Activatable() bool { return r.activatable }

// Measure reports the header (when shown) above the child: the wider
// of the two across, their heights summed.
func (r *ListBoxRow) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := r.measureHit(axis, forSize); ok {
		return sz
	}
	v := r.style(r)
	box := boxOf(v, render.Insets{})
	return r.measureStore(axis, forSize, measureBox(v, box, axis, forSize, func(axis Axis, forSize int) Sizes {
		req := measureChild(r, r.child, axis, forSize)
		if r.header == nil || !ownVisible(r.header) {
			return req
		}
		head := measureChild(r, r.header, axis, forSize)
		if axis == Row {
			return req.widest(head)
		}
		return req.plus(head)
	}))
}

// Arrange lays out the header (if any) on top and the row's box below it.
func (r *ListBoxRow) Arrange(rct render.Rect) {
	if r.last.holds(r, rct) {
		return
	}
	defer r.last.begin(&r.node, rct).end()
	border, inner := boxRects(boxOf(r.style(r), render.Insets{}), rct)
	r.node.Arrange(border)
	r.headH = 0
	if r.header != nil && ownVisible(r.header) {
		r.headH = measureChild(r, r.header, Column, inner.W).Nat
	}
	if r.headH > 0 {
		arrangeChild(r.header, render.Rect{X: inner.X, Y: border.Y, W: inner.W, H: r.headH})
		inner.Y += r.headH
		inner.H -= r.headH
	}
	arrangeChild(r.child, inner)
}

// boxBounds is the row without its header, which heads the rows from here on
// and is no part of this one.
func (r *ListBoxRow) boxBounds() render.Rect {
	b := r.bounds
	b.Y += r.headH
	b.H -= r.headH
	return b
}

// Paint draws the selected tint when the row is selected and the
// stylesheet did not set a background, then the box, header, and child.
func (r *ListBoxRow) Paint(cv *render.Canvas) {
	v, box := r.style(r), r.boxBounds()
	if r.HasState(StateSelected) && !v.Declares(style.PropBackgroundColor) {
		cv.RoundedRect(box, radiusOr(v, atScale(selectedRadius)).TopLeft, selectedTint())
	}
	paintCSSBox(cv, v, box)
	if r.headH > 0 {
		PaintChild(cv, r.header)
	}
	PaintChild(cv, r.child)
}

// HitTest returns the child or header widget under p when it can
// handle the hit, or the row itself where p is not in the header.
func (r *ListBoxRow) HitTest(p Point) Widget {
	if r.headH > 0 && p.Y < r.boxBounds().Y {
		return HitChild(r.header, p)
	}
	if hit := HitChild(r.child, p); hit != nil && (r.box == nil || r.box.mode == SelectionNone || !r.selectable || interactiveWithin(hit, r, p)) {
		return hit
	}
	return r.HitLeaf(r, p)
}

// ClickAt forwards a click to the list's row click handler.
func (r *ListBoxRow) ClickAt(Point) { r.box.rowClick(r.Index()) }

// DoubleClickAt activates the row when single-click activation is off.
func (r *ListBoxRow) DoubleClickAt(Point) {
	if !r.box.singleClick && r.box.mode != SelectionNone && r.activatable {
		r.box.activate(r.Index())
	}
}

// SetPressed holds the list's selection press while on.
func (r *ListBoxRow) SetPressed(on bool) {
	if on {
		r.box.hold()
	}
}

// DragMove moves the selection to the row under p in single and
// browse mode (pointer-follows-selection).
func (r *ListBoxRow) DragMove(p Point) {
	b := r.box
	if b.mode != SelectionSingle && b.mode != SelectionBrowse {
		return
	}
	if at := b.indexAt(p); at >= 0 && at != b.sel {
		b.selectOne(at)
	}
}

// PressEnd releases the list's selection press.
func (r *ListBoxRow) PressEnd() { r.box.release() }

// KeyAction forwards a keyboard action to the list's selection model.
func (r *ListBoxRow) KeyAction(a KeyAction, mods Mods) { r.box.KeyAction(a, mods) }

// SelectAll selects every row through the list's selection model.
func (r *ListBoxRow) SelectAll() { r.box.SelectAll() }

// Children returns the header (if any) and the child widget.
func (r *ListBoxRow) Children() []Widget { return r.AppendChildren(nil) }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (r *ListBoxRow) AppendChildren(buf []Widget) []Widget {
	if r.header == nil {
		return append(buf, r.child)
	}
	return append(buf, r.header, r.child)
}

// Role implements Roleer.
func (*ListBox) Role() Role { return RoleList }

// AppendAccessibleChildren implements AccessibleParent: the rows that show in
// the order they do, each after the header over it, or the placeholder.
func (l *ListBox) AppendAccessibleChildren(buf []Widget) []Widget {
	for _, i := range l.order {
		r := l.rows[i]
		if !ownVisible(r) {
			continue
		}
		if r.header != nil && ownVisible(r.header) {
			buf = append(buf, r.header)
		}
		buf = append(buf, r)
	}
	if l.placeholderShown() {
		buf = append(buf, l.ph)
	}
	return buf
}

// AccessibleFocus implements AccessibleFocuser: the row the keys act on, nil
// while that is none.
func (l *ListBox) AccessibleFocus() Widget { return l.item(l.at()) }

// AccessibleFocus implements AccessibleFocuser: the list's, whose keys a
// focused row takes.
func (r *ListBoxRow) AccessibleFocus() Widget { return r.box.AccessibleFocus() }

// Role implements Roleer.
func (*ListBoxRow) Role() Role { return RoleListItem }

func (r *ListBoxRow) a11yContent(st A11yState) A11yState {
	mode := SelectionNone
	if r.box != nil {
		mode = r.box.mode
	}
	if !r.selectable {
		mode = SelectionNone
	}
	return itemContent(st, r.child, mode)
}

// AccessibleItem implements AccessibleItem: the row among those that show.
func (r *ListBoxRow) AccessibleItem() (position, of int) {
	if r.box == nil {
		return 0, 0
	}
	for _, i := range r.box.order {
		other := r.box.rows[i]
		if !ownVisible(other) {
			continue
		}
		of++
		if other == r {
			position = of
		}
	}
	return position, of
}

// AppendAccessibleChildren implements AccessibleParent.
func (r *ListBoxRow) AppendAccessibleChildren(buf []Widget) []Widget {
	return appendItemChildren(buf, r.child)
}

// AccessibleActivate implements AccessibleActivator: a click on the row.
func (r *ListBoxRow) AccessibleActivate() { r.box.rowClick(r.Index()) }

// CursorName asks for no shape of its own: only part of it is clickable.
func (*ListBoxRow) CursorName() string { return "" }
