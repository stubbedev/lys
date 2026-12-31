package launcherview

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// List is the virtualized results view: only the rows inside the
// viewport exist as widgets, so a ten-thousand-row dmenu costs a
// viewport's worth. It owns the selection and the scroll offset; the
// row widgets are the factory's, styled by CSS classes. It is a widget
// of its own rather than a lys-ui List because it shows whole rows only,
// scrolling by them, and because a style preset addresses the rows
// themselves (.launcher-search-row:selected) over the panel: a lys-ui List
// paints a surface of its own and has the selection on a node around the row.
type List struct {
	widget.Base
	count   int
	factory func(i int) widget.Widget
	// shows is what the row at i shows, nil where the list is not told.
	shows    func(i int) Row
	selected int
	offset   int
	rowH     int
	margin   render.Insets
	// visibleRows is how many rows the viewport shows.
	visibleRows int
	// fixed holds the viewport at visibleRows rows; otherwise it is as
	// tall as its rows, up to visibleRows.
	fixed bool
	rows  map[int]widget.Widget
}

// Rows is how many rows a list shows, Visible (at least one), and
// whether it is always that tall (Fixed) or only up to it.
type Rows struct {
	Visible int
	Fixed   bool
}

// NewList is an empty list of rows rowH tall inside margin, built by
// factory as they come into view, showing rows. A RowView factory built
// stays while shows has a row like it; with a nil shows every row is
// built again at each Reset.
func NewList(rowH int, margin render.Insets, rows Rows, factory func(i int) widget.Widget, shows func(i int) Row) *List {
	l := &List{rowH: rowH, margin: margin, factory: factory, shows: shows, rows: map[int]widget.Widget{}, visibleRows: max(rows.Visible, 1), fixed: rows.Fixed, selected: -1}
	l.SetElement("listview")
	l.AddClass("launcher-listview")
	return l
}

// Reset replaces the row count and the rows with it: one that shows what
// a row in view showed takes its widget, wherever that was, and the rest
// are built. Rows equal to the last cost nothing.
func (l *List) Reset(count int) {
	height, was, offset := l.height(), l.rows, l.offset
	l.count = count
	l.offset = min(l.offset, max(0, count-l.visibleRows))
	l.selected = min(l.selected, count-1)
	l.rows = l.kept(was)
	for i, w := range l.rows {
		selectRow(w, i == l.selected)
	}
	first, last := l.visible()
	switch {
	case l.height() != height:
		l.InvalidateLayout()
	case l.offset != offset || len(l.rows) != last-first || !maps.Equal(l.rows, was):
		l.rearrange(was)
	}
}

// kept are the widgets of was that show a row now in view, each at its
// place.
func (l *List) kept(was map[int]widget.Widget) map[int]widget.Widget {
	now := make(map[int]widget.Widget, len(was))
	if l.shows == nil {
		return now
	}
	first, last := l.visible()
	taken := make(map[widget.Widget]bool, len(was))
	take := func(i int, w widget.Widget, shows func(*RowView, Row) bool) bool {
		v, ok := w.(*RowView)
		if !ok || taken[w] || !shows(v, l.shows(i)) {
			return false
		}
		now[i], taken[w] = w, true
		return true
	}
	places := slices.Sorted(maps.Keys(was))
	for i := first; i < last; i++ {
		if take(i, was[i], (*RowView).showsRow) {
			continue
		}
		for _, at := range places {
			if take(i, was[at], (*RowView).showsRow) {
				break
			}
		}
	}
	for i := first; i < last; i++ {
		if now[i] == nil {
			take(i, was[i], (*RowView).become)
		}
	}
	return now
}

// rearrange lays out the rows in view, those of was no longer in it owing
// what they covered. Rows that stay where they were repaint nothing.
func (l *List) rearrange(was map[int]widget.Widget) {
	still := make(map[widget.Widget]bool, len(l.rows))
	for _, w := range l.rows {
		still[w] = true
	}
	for _, w := range was {
		if b, ok := w.(widget.Boundser); ok && !still[w] {
			l.InvalidateRect(b.Bounds())
		}
	}
	widget.Rearrange(l)
}

// selectRow has w show whether it is the selected row.
func selectRow(w widget.Widget, on bool) {
	if v, ok := w.(*RowView); ok {
		v.setSelected(on)
	}
}

// Refresh has row i show what it is now.
func (l *List) Refresh(i int) {
	w, ok := l.rows[i]
	if !ok {
		return
	}
	if v, ok := w.(*RowView); ok && l.shows != nil && v.become(l.shows(i)) {
		return
	}
	was := maps.Clone(l.rows)
	delete(l.rows, i)
	l.rearrange(was)
}

// SetSelected moves the selection and scrolls it into view; -1 clears.
func (l *List) SetSelected(i int) {
	if i >= l.count {
		i = l.count - 1
	}
	if i < 0 {
		i = -1
	}
	if i == l.selected {
		return
	}
	prev, offset := l.selected, l.offset
	l.selected = i
	if i >= 0 {
		if i < l.offset {
			l.offset = i
		} else if i >= l.offset+l.visibleRows {
			l.offset = i - l.visibleRows + 1
		}
	}
	for _, at := range []int{prev, i} {
		selectRow(l.rows[at], at == i)
	}
	if l.offset != offset {
		l.scrolled()
	}
}

// scrolled lays out the rows now in view, dropping the rest.
func (l *List) scrolled() {
	was := maps.Clone(l.rows)
	first, last := l.visible()
	maps.DeleteFunc(l.rows, func(i int, _ widget.Widget) bool { return i < first || i >= last })
	l.rearrange(was)
}

// Position is the row w shows, false for one no longer in view.
func (l *List) Position(w widget.Widget) (int, bool) {
	for i, row := range l.rows {
		if row == w {
			return i, true
		}
	}
	return 0, false
}

// RowH is every row's height.
func (l *List) RowH() int { return l.rowH }

// Edge is the gap above the first row and below the last.
func (l *List) Edge() int { return l.margin.Left - l.margin.Top }

// Row is row i's widget while it is built.
func (l *List) Row(i int) (widget.Widget, bool) {
	w, ok := l.rows[i]
	return w, ok
}

// RowBounds is where row i lays out, false while it is out of view.
func (l *List) RowBounds(i int) (render.Rect, bool) {
	first, last := l.visible()
	if i < first || i >= last {
		return render.Rect{}, false
	}
	return l.slotRect(l.Bounds(), i-first), true
}

// slotRect is the rect of the slot-th row in view of a list laid out
// in r.
func (l *List) slotRect(r render.Rect, slot int) render.Rect {
	return l.margin.Shrink(render.Rect{X: r.X, Y: r.Y + l.Edge() + slot*l.rowH, W: r.W, H: l.rowH})
}

// visible is the half-open range of rows in the viewport.
func (l *List) visible() (int, int) {
	first := min(l.offset, max(0, l.count-1))
	return first, min(l.count, first+l.visibleRows)
}

// rowAt returns the row widget for index i, building it when absent.
func (l *List) rowAt(i int) widget.Widget {
	if w, ok := l.rows[i]; ok {
		return w
	}
	w := l.factory(i)
	l.rows[i] = w
	return w
}

// Measure is the viewport: no width of its own, the column it sits in
// gives it one; visibleRows rows tall when fixed, its rows up to
// visibleRows otherwise.
func (l *List) Measure(axis widget.Axis, _ int) widget.Sizes {
	if axis == widget.Row {
		return widget.Sizes{}
	}
	return widget.FixedSizes(l.height())
}

func (l *List) height() int {
	rows := l.visibleRows
	if !l.fixed {
		rows = min(l.count, l.visibleRows)
	}
	if rows == 0 {
		return 0
	}
	return rows*l.rowH + 2*l.Edge()
}

// Arrange lays the visible rows out, those built for it owing their place.
func (l *List) Arrange(r render.Rect) {
	l.ArrangeSelf(r)
	first, last := l.visible()
	kids := make([]widget.Widget, 0, last-first)
	for i := first; i < last; i++ {
		_, had := l.rows[i]
		w, slot := l.rowAt(i), l.slotRect(r, i-first)
		widget.ArrangeOwn(w, slot)
		if !had {
			l.InvalidateRect(slot)
		}
		kids = append(kids, w)
	}
	widget.SetParents(l, kids...)
}

// ArrangeRoot mirrors Arrange for the root path.
func (l *List) ArrangeRoot(r render.Rect) { l.Arrange(r) }

// Paint paints the visible rows inside the viewport.
func (l *List) Paint(cv *render.Canvas) {
	prev := cv.PushClip(l.Bounds())
	first, last := l.visible()
	for i := first; i < last; i++ {
		if w, ok := l.rows[i]; ok {
			widget.PaintChild(cv, w)
		}
	}
	cv.PopClip(prev)
}

// Children exposes the visible rows to the style cascade and hover.
func (l *List) Children() []widget.Widget {
	first, last := l.visible()
	return l.AppendChildren(make([]widget.Widget, 0, last-first))
}

// AppendChildren appends the visible rows onto buf, the buffered tree
// walks' form.
func (l *List) AppendChildren(buf []widget.Widget) []widget.Widget {
	first, last := l.visible()
	for i := first; i < last; i++ {
		if w, ok := l.rows[i]; ok {
			buf = append(buf, w)
		}
	}
	return buf
}

// HitTest descends into the row under p.
func (l *List) HitTest(p widget.Point) widget.Widget {
	b := l.Bounds()
	if p.X < b.X || p.Y < b.Y || p.X >= b.X+b.W || p.Y >= b.Y+b.H {
		return nil
	}
	first, last := l.visible()
	y := p.Y - b.Y - l.Edge()
	if i := first + y/l.rowH; y >= 0 && i < last {
		if w, ok := l.rows[i]; ok {
			if hit := w.HitTest(p); hit != nil {
				return hit
			}
		}
	}
	return l.HitLeaf(l, p)
}

// ScrollBy scrolls the viewport by whole rows.
func (l *List) ScrollBy(_, dy int) {
	next := min(max(0, l.offset+dy), max(0, l.count-l.visibleRows))
	if next != l.offset {
		l.offset = next
		l.scrolled()
	}
}
