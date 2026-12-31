package widget

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/transfer"
)

// ColumnView is the virtualized table (#90): typed columns over a
// ColumnModel, a header row with sort indicators, sort and filter in
// one stable permutation, tree indentation through the tree helpers,
// and optional row drag reordering. List underneath does what List is
// for - virtualization, selection, keyboard - through the same model
// adapter, so a million rows cost about what twenty do.
//
// The model layer is the GIO list-model analog, shared with the
// typed views (#166): sorting and a stack of toggleable filters never
// touch the source model, they live in a permutation of its row
// indices - stable (equal rows keep source order), recomputed on
// SortBy/SetFilter/SetModel/AddFilter/SetFilterStatus/PopFilter/
// ClearFilters, and the source's own order is one call away.
type ColumnView[T any] struct {
	composite
	face   render.Font
	sizePx float64

	cols      []TableColumn[T]
	vm        viewModel[T]
	search    *ViewFilter[T]
	sortBy    int
	sortOrder SortOrder

	header *Box
	heads  []*columnHead
	list   *List
	rows   *columnRows[T]

	// OnRowReorder, when set, receives drag-and-drop row moves: from
	// and to are visible indices (post sort/filter), fired on the loop
	// goroutine. The application performs the move in its model - the
	// view never mutates data it does not own.
	OnRowReorder func(from, to int)
	dragRows     bool

	// winOff and winLen are the window of the sorted, filtered rows the
	// view shows (SetWindow); winLen 0 shows them all.
	winOff, winLen int
	// shown are the source rows the list holds, in order.
	shown []int
	// onChanged hears every recompute: a data table resyncing its
	// selection and pager after a sort.
	onChanged func()
	// recomputing reports a recompute in progress: the list's reset
	// clears its selection then, which is not the user's doing.
	recomputing bool
}

// TableColumn is one typed table column: how a cell renders, how wide
// it sits, and whether the header sorts by it.
type TableColumn[T any] struct {
	// ID, when set, names the column among those of its view, no two alike:
	// one SetColumns is given again under its ID, as wide as it was, draws
	// the cells it drew, so the rows keep theirs. Functions do not compare,
	// so a column without one equals no other.
	ID    string
	Title string
	// Width is the cell's minimum width (the header's too, so columns
	// line up); Expand shares leftover table width across the
	// expanding columns, Box-style.
	Width  int
	Expand bool
	// Cell builds the cell's widget for one row value; nil renders the
	// zero label.
	Cell func(T) Widget
	// Sort, when non-nil, makes the header clickable and orders rows:
	// negative puts a first. Equal values keep source order (stable).
	Sort func(a, b T) int
	// Head, when set, is the header cell instead of Title's button: a
	// select-all check.
	Head Widget
}

// ColumnModel is the table's data source, ListModel's typed sibling.
type ColumnModel[T any] interface {
	Len() int
	Row(i int) T
}

// SliceModel adapts a slice as a ColumnModel.
type SliceModel[T any] []T

// Len implements ColumnModel.
func (s SliceModel[T]) Len() int { return len(s) }

// Row implements ColumnModel.
func (s SliceModel[T]) Row(i int) T { return s[i] }

// NewColumnView returns a view over model with the given columns.
func NewColumnView[T any](tf TextFace, model ColumnModel[T], cols []TableColumn[T]) *ColumnView[T] {
	face, sizePx := tf.Font, tf.Px
	face = requireFace("widget.NewColumnView", face)
	v := &ColumnView[T]{
		face: face, sizePx: sizePx,
		cols: slices.Clone(cols), sortBy: -1,
	}
	v.vm.setModel(model)
	v.rows = &columnRows[T]{view: v, built: map[int]columnRow{}}
	v.list = NewList(v.rows, 0)
	v.header = NewBox(Row, 0, 0)
	v.header.AddClass("header")
	column := NewBox(Column, 0, 0)
	column.Append(v.header, false)
	column.Append(v.list, true)
	v.initComposite(v, column)
	v.boxed = true
	v.layHeader(nil, columnsFrom(nil, cols))
	v.recompute()
	return v
}

func (v *ColumnView[T]) elementName() (Widget, string) { return v, "columnview" }

// List exposes the underlying list - selection, activation, keyboard,
// scrolling - the same surface a plain List gives.
func (v *ColumnView[T]) List() *List { return v.list }

// Row returns the data of visible row i (post sort, filter and
// window).
func (v *ColumnView[T]) Row(i int) T {
	return v.vm.at(i + v.winOff)
}

// Rows reports the visible row count: the window's share of the
// matching rows.
func (v *ColumnView[T]) Rows() int {
	n := max(0, v.vm.len()-v.winOff)
	if v.winLen > 0 {
		n = min(n, v.winLen)
	}
	return n
}

// Matching reports how many rows pass the filters, the window aside.
func (v *ColumnView[T]) Matching() int { return v.vm.len() }

// SourceIndex maps visible row i to its row in the model, -1 when out
// of range.
func (v *ColumnView[T]) SourceIndex(i int) int {
	if i < 0 || i >= v.Rows() {
		return -1
	}
	return v.vm.source(i + v.winOff)
}

// SetWindow shows only limit of the sorted, filtered rows from offset
// on - a page of them; limit 0 shows them all.
func (v *ColumnView[T]) SetWindow(offset, limit int) {
	offset, limit = max(0, offset), max(0, limit)
	if offset == v.winOff && limit == v.winLen {
		return
	}
	v.winOff, v.winLen = offset, limit
	v.rearrange()
}

// SetColumns replaces the columns: a column toggled visible or hidden.
// The sort stays on the column it was on when that column remains, and the
// rows keep the cells of the columns that stay (TableColumn.ID).
func (v *ColumnView[T]) SetColumns(cols []TableColumn[T]) {
	was := v.cols
	v.sortBy = sortedAmong(was, v.sortBy, cols)
	v.cols = slices.Clone(cols)
	from := columnsFrom(was, cols)
	v.layHeader(was, from)
	v.showSort()
	if v.vm.recounted() || !slices.ContainsFunc(from, func(at int) bool { return at >= 0 }) {
		v.recompute()
		return
	}
	if len(from) != len(was) || firstMoved(from) != len(from) {
		v.rows.recolumn(from)
	}
	v.rearrange()
}

// sortedAmong is where in cols the column at sortBy of was is, -1 for one
// that is gone or no longer sorts.
func sortedAmong[T any](was []TableColumn[T], sortBy int, cols []TableColumn[T]) int {
	if sortBy >= 0 && was[sortBy].ID != "" {
		sortBy = slices.IndexFunc(cols, func(c TableColumn[T]) bool { return c.ID == was[sortBy].ID })
	}
	if sortBy < 0 || sortBy >= len(cols) || cols[sortBy].Sort == nil {
		return -1
	}
	return sortBy
}

// columnsFrom is where in was is the column whose cells each of cols draws,
// -1 for one that draws others.
func columnsFrom[T any](was, cols []TableColumn[T]) []int {
	from := make([]int, len(cols))
	for i, c := range cols {
		from[i] = slices.IndexFunc(was, func(o TableColumn[T]) bool {
			return c.ID != "" && o.ID == c.ID && o.Width == c.Width && o.Expand == c.Expand
		})
	}
	return from
}

// SetModel replaces the data source and drops the sort/filter
// permutation back to the source order.
func (v *ColumnView[T]) SetModel(m ColumnModel[T]) {
	if same(m, v.vm.src) {
		return
	}
	v.vm.setModel(m)
	v.sortBy = -1
	v.showSort()
	v.recompute()
}

// Refresh shows the model anew after its rows changed, sorted and filtered
// as it was.
func (v *ColumnView[T]) Refresh() { v.recompute() }

// SortOrder is the direction rows sort in.
type SortOrder uint8

const (
	// Ascending sorts by a column's Sort as given.
	Ascending SortOrder = iota
	// Descending sorts by a column's Sort reversed.
	Descending
)

// SortBy sorts by column col in order; col -1 returns to the source
// order. A column without a Sort function clears the sort instead.
func (v *ColumnView[T]) SortBy(col int, order SortOrder) {
	if col < 0 || col >= len(v.cols) || v.cols[col].Sort == nil {
		col, order = -1, Ascending
	}
	if col != v.sortBy || order != v.sortOrder {
		v.sortBy, v.sortOrder = col, order
		v.showSort()
	}
	v.rearrange()
}

// SortedBy reports the active sort column (-1 when none) and its
// direction.
func (v *ColumnView[T]) SortedBy() (col int, order SortOrder) { return v.sortBy, v.sortOrder }

// SetFilter narrows the view to rows keep accepts (nil clears); the
// source model is untouched and the sort stays. It is one slot in the
// filter stack: AddFilter/SetFilterStatus/PopFilter/ClearFilters
// manage the rest alongside it.
func (v *ColumnView[T]) SetFilter(keep func(T) bool) {
	switch {
	case keep == nil:
		v.vm.setFilterStatus(v.search, false)
	case v.search == nil:
		v.search = v.vm.addFilter(keep)
	default:
		v.search.keep = keep
		v.search.on = true
	}
	v.rearrange()
}

// AddFilter appends a filter to the stack and returns its handle;
// every enabled filter must accept a row for it to show.
func (v *ColumnView[T]) AddFilter(keep func(T) bool) *ViewFilter[T] {
	f := v.vm.addFilter(keep)
	v.rearrange()
	return f
}

// SetFilterStatus turns a filter AddFilter returned on or off without
// dropping it.
func (v *ColumnView[T]) SetFilterStatus(f *ViewFilter[T], on bool) {
	if v.vm.setFilterStatus(f, on) {
		v.rearrange()
	}
}

// PopFilter drops the most recently added filter.
func (v *ColumnView[T]) PopFilter() {
	v.vm.popFilter()
	v.rearrange()
}

// ClearFilters drops every filter, SetFilter's slot included.
func (v *ColumnView[T]) ClearFilters() {
	v.vm.clearFilters()
	v.search = nil
	v.rearrange()
}

// EnableRowDrag turns row drag-and-drop on: rows become drag sources
// offering the internal reorder mime, and a row dropped on another
// fires OnRowReorder with the two visible indices.
func (v *ColumnView[T]) EnableRowDrag(on bool) {
	if on == v.dragRows {
		return
	}
	v.dragRows = on
	v.recompute()
}

// columnHead is a column's cell in the header: title is the button's line,
// nil for a column with a Head of its own, and arrow the sort's in it, nil
// where another column sorts.
type columnHead struct {
	cell  *sizedCell
	title *Box
	arrow Widget
	order SortOrder
}

// layHeader has the header show the columns, which were was before, from
// saying where each was: one button per column, every cell held to its
// column's width so rows and headers line up.
func (v *ColumnView[T]) layHeader(was []TableColumn[T], from []int) {
	heads, cells := make([]*columnHead, len(v.cols)), make([]Widget, len(v.cols))
	for i, col := range v.cols {
		if at := from[i]; at >= 0 && was[at].Title == col.Title && same(was[at].Head, col.Head) && (was[at].Sort == nil) == (col.Sort == nil) {
			heads[i] = v.heads[at]
		} else {
			heads[i] = v.newHead(col)
		}
		cells[i] = heads[i].cell
	}
	v.heads = heads
	layCells(v.header, cells, v.cols)
}

func (v *ColumnView[T]) newHead(col TableColumn[T]) *columnHead {
	th := lengths()
	inset := th.Px(headerInset)
	if col.Head != nil {
		head := NewBox(Row, 0, 0)
		head.Append(NewSpacer(inset, 0), false)
		head.AppendAligned(col.Head, false, AlignCenter)
		return &columnHead{cell: newSizedCell(head, col.Width)}
	}
	h := &columnHead{title: NewBox(Row, th.Px(4), 0)}
	h.title.AppendAligned(NewLabel(TextFace{Font: v.face, Px: v.sizePx}, col.Title, 0), false, AlignCenter)
	btn := NewButton(h.title, inset, th.Px(2))
	if col.Sort != nil {
		btn.OnClick = func() { v.cycleSort(slices.Index(v.heads, h)) }
	}
	h.cell = newSizedCell(btn, col.Width)
	return h
}

// showSort has the head of the active sort column alone carry its arrow.
func (v *ColumnView[T]) showSort() {
	for i, h := range v.heads {
		sorts := i == v.sortBy && h.title != nil
		if sorts == (h.arrow != nil) && (!sorts || h.order == v.sortOrder) {
			continue
		}
		if h.arrow != nil {
			h.title.Remove(h.arrow)
			h.arrow = nil
		}
		if sorts {
			arrow := SymbolChevronDown
			if v.sortOrder == Ascending {
				arrow = SymbolChevronUp
			}
			h.arrow, h.order = NewSymbol(arrow, int(v.sizePx)), v.sortOrder
			h.title.AppendAligned(h.arrow, false, AlignCenter)
		}
	}
}

// layCells has line hold cells, one for each of cols, those it has already
// staying in the tree.
func layCells[T any](line *Box, cells []Widget, cols []TableColumn[T]) {
	for _, w := range line.Children() {
		if !slices.Contains(cells, w) {
			line.Remove(w)
		}
	}
	for i, w := range cells {
		if at := slices.Index(line.Children(), w); at >= 0 {
			line.Move(at, i)
		} else {
			line.InsertAt(i, w, cols[i].Expand)
		}
	}
}

// cycleSort walks a column through ascending, descending, off.
func (v *ColumnView[T]) cycleSort(col int) {
	switch {
	case v.sortBy != col:
		v.SortBy(col, Ascending)
	case v.sortOrder == Ascending:
		v.SortBy(col, Descending)
	default:
		v.SortBy(-1, Ascending)
	}
}

// recompute has the list show the model anew, in columns that may be others.
func (v *ColumnView[T]) recompute() {
	v.permute()
	v.refill()
}

// rearrange is recompute for the model and the columns there were: the rows
// that still show keep their widgets, their selection and their place in
// view. Where none does, or the model holds another number of them, so that
// none is known to be the one it was, the list starts anew.
func (v *ColumnView[T]) rearrange() {
	was, others := v.shown, v.vm.recounted()
	if !v.permute() {
		if v.onChanged != nil {
			v.onChanged()
		}
		return
	}
	to, stays := make([]int, len(was)), false
	for i, src := range was {
		to[i] = v.rowOf(src)
		stays = stays || to[i] >= 0
	}
	if others || !stays {
		v.refill()
		return
	}
	v.recomputing = true
	defer func() { v.recomputing = false }()
	maps.DeleteFunc(v.rows.built, func(src int, _ columnRow) bool { return v.rowOf(src) < 0 })
	v.list.RowsMoved(to)
	if v.onChanged != nil {
		v.onChanged()
	}
}

// rowOf is the visible row that shows row src of the model, -1 for none.
func (v *ColumnView[T]) rowOf(src int) int {
	if i := v.vm.visible(src) - v.winOff; i >= 0 && i < v.Rows() {
		return i
	}
	return -1
}

// permute sorts and filters the rows, and reports whether others show than
// did, or in another order.
func (v *ColumnView[T]) permute() (changed bool) {
	var cmp func(a, b T) int
	if v.sortBy >= 0 && v.sortBy < len(v.cols) && v.cols[v.sortBy].Sort != nil && v.vm.src != nil {
		less := v.cols[v.sortBy].Sort
		desc := v.sortOrder == Descending
		cmp = func(a, b T) int {
			c := less(a, b)
			if desc {
				return -c
			}
			return c
		}
	}
	v.vm.setSort(cmp)
	v.vm.rebuild()
	from := min(v.winOff, v.vm.len())
	shown := v.vm.order[from : from+v.Rows()]
	if slices.Equal(shown, v.shown) {
		return false
	}
	v.shown = slices.Clone(shown)
	return true
}

// refill builds the rows shown anew.
func (v *ColumnView[T]) refill() {
	v.recomputing = true
	defer func() { v.recomputing = false }()
	clear(v.rows.built)
	v.list.Reset()
	v.InvalidateLayout()
	if v.onChanged != nil {
		v.onChanged()
	}
}

// columnRows adapts the view as a ListModel: each visible row builds a
// horizontal Box of cells, draggable when row drag is on.
type columnRows[T any] struct {
	view *ColumnView[T]
	// built are the rows built, by their row in the model.
	built map[int]columnRow
}

// columnRow is a row as the list has it and the line of its cells.
type columnRow struct {
	root  Widget
	cells *Box
}

// Len implements ListModel.
func (r *columnRows[T]) Len() int { return r.view.Rows() }

// Row implements ListModel; a row is built once and kept for as long as it
// shows, wherever a sort or a filter moves it.
func (r *columnRows[T]) Row(i int) Widget {
	src := r.view.SourceIndex(i)
	if src < 0 {
		return nil
	}
	row, ok := r.built[src]
	if !ok {
		row.cells = r.view.buildRow(src)
		row.root = row.cells
		if r.view.dragRows {
			row.root = &dragRow[T]{Box: row.cells, view: r.view, src: src}
		}
		r.built[src] = row
	}
	return row.root
}

// recolumn has the rows show the view's columns, from saying which of the
// cells they have each keeps: those in view change in place, and the others
// are built anew once they come into it.
func (r *columnRows[T]) recolumn(from []int) {
	v := r.view
	unseen := func(i int) bool { return v.list.rows[i] == nil }
	v.list.RowsChanged(unseen)
	maps.DeleteFunc(r.built, func(src int, _ columnRow) bool { return unseen(v.rowOf(src)) })
	for src, row := range r.built {
		had, cells := row.cells.Children(), make([]Widget, len(from))
		for i, at := range from {
			if at >= 0 {
				cells[i] = had[at]
			} else {
				cells[i] = v.buildCell(v.cols[i], v.vm.src.Row(src))
			}
		}
		layCells(row.cells, cells, v.cols)
	}
	v.list.InvalidateLayout()
}

// buildRow renders row src of the model: the cells in column order, widths
// held by the same spacer trick the header uses.
func (v *ColumnView[T]) buildRow(src int) *Box {
	val := v.vm.src.Row(src)
	row := NewBox(Row, 0, 0)
	for _, col := range v.cols {
		row.AppendAligned(v.buildCell(col, val), col.Expand, AlignFill)
	}
	return row
}

func (v *ColumnView[T]) buildCell(col TableColumn[T], val T) *sizedCell {
	th := lengths()
	var cell Widget
	if col.Cell != nil {
		cell = col.Cell(val)
	} else {
		cell = NewLabel(TextFace{Font: v.face, Px: v.sizePx}, "", 0)
	}
	// The inset matches the header button's padding, so a cell's
	// content starts under its column title.
	inner := NewBox(Row, 0, 0)
	inner.SetPadding(render.Insets{Top: th.Px(cellInsetY), Bottom: th.Px(cellInsetY)})
	inner.Append(NewSpacer(th.Px(headerInset), 0), false)
	inner.AppendAligned(cell, false, AlignCenter)
	return newSizedCell(inner, col.Width)
}

// headerInset is the header buttons' padding and the row cells' inset;
// cellInsetY pads a cell above and below its content; both at scale 1.
const (
	headerInset = 8
	cellInsetY  = 8
)

// rowReorderMime is the internal drag mime for row moves.
const rowReorderMime = "application/x-lys-ui-row"

// dragRow makes a table row a drag source and drop target for
// reordering: dragging offers the row's visible index, dropping on
// another row fires the view's OnRowReorder.
type dragRow[T any] struct {
	*Box
	view *ColumnView[T]
	// src is the row in the model, which a sort leaves as it is.
	src int
}

// DragContent implements DragSource.
func (d *dragRow[T]) DragContent() *DragContent {
	return &DragContent{
		Content: transfer.Bytes(rowReorderMime, []byte(rowKey(d.view.rowOf(d.src)))),
		Actions: transfer.ActionMove,
	}
}

// DragEnter implements DragEnterer.
func (d *dragRow[T]) DragEnter(mimes []string, _ Point) string {
	if slices.Contains(mimes, rowReorderMime) {
		return rowReorderMime
	}
	return ""
}

// Drop implements Dropper: the move lands as visible indices.
func (d *dragRow[T]) Drop(mime string, data []byte, _ Point) {
	if mime != rowReorderMime || d.view.OnRowReorder == nil {
		return
	}
	from := parseRowKey(string(data))
	if from >= 0 {
		d.view.OnRowReorder(from, d.view.rowOf(d.src))
	}
}

// rowKey encodes a visible index as the drag payload.
func rowKey(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [12]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}

// parseRowKey decodes one; anything else is -1.
func parseRowKey(s string) int {
	if s == "" {
		return -1
	}
	n := 0
	for i := 0; i < len(s); i++ { //nolint:intrange // the index dance is the point here
		if s[i] < '0' || s[i] > '9' {
			return -1
		}
		n = n*10 + int(s[i]-'0')
	}
	return n
}
