package widget

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/style"
)

// ListModel supplies rows to a List. Row may return a fresh widget per
// call; the List caches the ones it is currently showing. Len and Row
// are re-queried on List.Refresh and List.Reset.
type ListModel[W Widget] interface {
	Len() int
	Row(i int) W
}

// SelectionMode is how pointer and keyboard gestures turn into a
// selected row set on a List.
type SelectionMode uint8

const (
	// SelectionSingle keeps zero or one selected row: a click or a
	// plain motion key selects exactly that row, Enter activates it.
	// The zero value, so a List is single-select unless told otherwise.
	SelectionSingle SelectionMode = iota
	// SelectionNone ignores every selection gesture and Select call;
	// rows keep only their own widget behavior. Keyboard selection
	// keys do nothing.
	SelectionNone
	// SelectionBrowse is single-select that never sits empty once it
	// has selected: gestures cannot clear the selection, only move it
	// (GTK's browse mode).
	SelectionBrowse
	// SelectionMultiple keeps any set of rows. Clicks toggle rows (a
	// List's follow the modifiers instead under SetModifierClicks),
	// drags rubber-band select, shift+arrows extend from the anchor,
	// ctrl+arrows move the keyboard cursor without selecting,
	// ctrl+space toggles the cursor row, ctrl+a selects everything.
	SelectionMultiple
)

// List is a virtualized list view: only the rows inside the viewport
// are requested from the model, measured, and painted, so ten
// thousand rows cost about the same as ten. Selection is pointer and
// keyboard driven, clamps at the ends, and Enter activates.
//
// The selection model is SetSelectionMode: single (the default),
// none, browse, or multiple. Selection reports the whole selected set
// and OnSelectionChanged fires once per gesture with it; OnSelect
// keeps its single-row meaning in single and browse mode and stays
// silent in multiple mode.
//
// Pointer gestures land on a row proxy the List keeps over every
// visible row: the proxy forwards what the row widget itself
// implements (clicks, hover and press tracking, tooltips, cursor
// names) while the List owns selection. In selectable modes the
// proxy's drag is the List's (rubber-band in multiple, motion-select
// in single and browse); rows that need their own drag behavior
// belong in a SelectionNone list. In multiple mode a row that
// contains a CheckButton cedes the check to the selection model: the
// check reflects row membership and clicking it toggles membership
// instead of the check's own state.
type List struct {
	node
	selection
	model listModel
	// lines is where the rows lie: even, or heights once they vary
	// (SetVariedHeights), nil until then.
	lines   lineLayout
	even    evenLines
	heights *lineHeights
	// asked is the content height the list last asked for (naturalH), and
	// corrected how far heights that turned out other than estimated moved
	// the offset under rows that stood still, all of them added up.
	asked, corrected int
	// autoH derives the even row height from a styled row (a zero
	// rowHeight): probe is that row, parented below the list so the
	// stylesheets reach it.
	autoH bool
	probe *listRow
	// maxH caps the natural height (SetMaxHeight).
	maxH int
	// pxFrac is pixel scrolling below a whole pixel (ScrollPixels);
	// kin is the touchpad glide.
	pxFrac float64
	kin    kinetic
	// singleClick activates a row on a plain click (SetSingleClickActivate).
	singleClick bool
	// hoverSelect selects the row under the pointer (SetHoverSelect).
	hoverSelect bool
	// cellW is the grid mode's minimum cell width (0 is a plain
	// list); cols is how many cells the arranged width fits.
	cellW int
	cols  int
	// minCols and maxCols bound a grid's column count; zero leaves the
	// side open.
	minCols, maxCols int
	// colSpacing and rowSpacing are the gaps between a grid's columns
	// and between lines, before the stylesheet's border-spacing.
	colSpacing, rowSpacing int
	// rowElement names the row proxies' CSS node when the list is not
	// a plain listview (a GridView's cells are `child`).
	rowElement string

	// view is the content box, the scroll viewport inside the list's
	// CSS box, where the rows lay out.
	view  render.Rect
	offY  int
	hover int
	// dropRow is the item a drag over the list would drop into
	// (SetDropRow), -1 for none.
	dropRow int
	// told is how many rows the model had when the list last heard of it.
	told     int
	rows     map[int]*listRow
	order    []*listRow
	orderBuf []*listRow
	parked   map[int]*listRow
	shift    viewShift
	// watchers hear every range change (WatchRange); ranges is what
	// they last heard.
	watchers []func()
	ranges   ScrollRange

	// pointer gesture state: dragging while a press is down, the row
	// the press anchored on (-1 until a point resolves it), the last
	// drag point, and whether the band ever left the anchor row (a
	// click after that ends the gesture instead of toggling). The
	// selection holds its notification for the gesture.
	dragging   bool
	gestureRow int
	dragPoint  Point
	dragMoved  bool
	// band is the rubber band a multiple-mode drag draws.
	band sweep
	// modifierClicks makes multiple-mode clicks follow the modifiers
	// (SetModifierClicks); pressMods are the modifiers held at the last
	// press, which the click ending it selects by.
	modifierClicks bool
	pressMods      Mods
	// rowControls leaves the pointer to the controls in a row
	// (SetRowControls).
	rowControls bool
	// dragOut reports a gesture that began on a selected row of a list
	// with DragContent, or on the handle of any: it offers the selection to other apps instead
	// of moving the selection.
	dragOut bool

	// drag auto-scroll: direction and the running tween's cancel.
	scrollDir  int
	scrollAnim anim.Cancel

	OnSelect           func(i int)
	OnActivate         func(i int)
	OnSelectionChanged func(rows []int)
	// OnPointer sees every button press on the list first, with the
	// row under it (-1 below the last row); a true return consumes the
	// press, so no selection, activation or drag follows.
	OnPointer func(row int, e PointerEvent) bool
	// OnScroll sees every wheel step over the list first, with the row
	// under the pointer (-1 below the last row); a true return
	// consumes the step instead of scrolling.
	OnScroll func(row int, e ScrollEvent) bool

	// DragContent, when set, lets the selection be dragged out to other
	// applications, the way a file manager's is: a press on a selected
	// row that moves past the drag threshold offers DragContent of the
	// rows dragged - the whole selection in multiple mode, the pressed
	// row otherwise - instead of moving the selection. A press on an
	// unselected row drags it where the row's widget says it is held by
	// (DragHandler), selecting it as a click would, and still selects,
	// rubber-bands and motion-selects elsewhere; nil (or a nil return)
	// drags nothing.
	DragContent func(rows []int) *DragContent
}

// DragHandler is a row's widget that says where a press takes hold of the
// row to drag it out of a List with DragContent, selected or not.
type DragHandler interface{ DragsAt(p Point) bool }

// Edge bands that engage auto-scroll during a drag at scale 1, the
// time one rubber-band auto-scroll step takes per row, and a list's
// natural width without a cell width at scale 1.
const (
	listEdgeScroll = 24
	listScrollStep = 90 * time.Millisecond
	listNaturalW   = 120
)

// listModel erases the model's type parameter; the List only needs
// widgets out of it.
type listModel interface {
	len() int
	row(i int) Widget
}

// rowUnbinder is a model that recycles: the List tells it when a row's
// index left the viewport, so it can unbind the row's item and pool
// the widget.
type rowUnbinder interface {
	unbind(i int)
}

type modelRecycler interface {
	recycles() bool
	// refiles has a rowRefiler follow its rows, false for a model that is
	// none.
	refiles(to func(int) int) bool
}

// rowRefiler is a model that recycles and can follow its bound rows to
// other indexes: it files each under the one to gives it, and unbinds
// those of rows that are gone, for which that is -1.
type rowRefiler interface {
	refile(to func(int) int)
}

// modelAdapter binds a typed model to the erased interface.
type modelAdapter[W Widget] struct {
	m ListModel[W]
}

func (a modelAdapter[W]) len() int { return a.m.Len() }

func (a modelAdapter[W]) row(i int) Widget { return a.m.Row(i) }

func (a modelAdapter[W]) recycles() bool {
	_, ok := any(a.m).(rowUnbinder)
	return ok
}

func (a modelAdapter[W]) unbind(i int) {
	if u, ok := any(a.m).(rowUnbinder); ok {
		u.unbind(i)
	}
}

func (a modelAdapter[W]) refiles(to func(int) int) bool {
	r, ok := any(a.m).(rowRefiler)
	if ok {
		r.refile(to)
	}
	return ok
}

// NewList wraps a model with a uniform row height in pixels; zero
// derives the height from measuring the first row. SetVariedHeights gives
// each row its own.
func NewList[W Widget](model ListModel[W], rowHeight int) *List {
	l := &List{}
	initList(l, model, rowHeight)
	return l
}

func initList[W Widget](l *List, model ListModel[W], rowHeight int) {
	l.model = modelAdapter[W]{m: model}
	l.even.rowH = rowHeight
	l.lines = &l.even
	l.autoH = rowHeight <= 0
	l.hover, l.dropRow = -1, -1
	l.rows = make(map[int]*listRow)
	l.initSelection(l, SelectionSingle)
}

// SetModifierClicks makes multiple-mode clicks behave as a desktop
// file view's: a plain click selects the row alone, ctrl+click toggles
// it, shift+click selects from the anchor to it, ctrl+shift+click adds
// that range, and a plain click where no item's cell is clears the
// selection. Off, the default, a click toggles its row, as a checklist
// does. A row holding a CheckButton toggles through it either way.
func (l *List) SetModifierClicks(on bool) { l.modifierClicks = on }

// SetRowControls leaves a press, the hover and the tooltip on a control in a
// row, such as a button, to that control: the row is not selected by it. Off,
// the default, the whole row is the list's.
func (l *List) SetRowControls(on bool) { l.rowControls = on }

// RowHoverer is a row's widget that hears the pointer enter and leave the row,
// whichever control in it the pointer is over: it shows what it offers there.
type RowHoverer interface{ RowHovered(on bool) }

// EachRow has fn see the widget of every row the list holds one of, those in view
// among them.
func (l *List) EachRow(fn func(w Widget)) {
	for _, r := range l.rows {
		fn(r.row)
	}
	for _, r := range l.parked {
		fn(r.row)
	}
}

// RevealRow scrolls row i into view.
func (l *List) RevealRow(i int) { l.reveal(i) }

// SetCellWidth switches the list into a grid: items flow left to
// right in as many equal columns of at least w pixels as the width
// fits, every line the row height tall, still virtualized by line. Up
// and down move a line, left and right one item. Zero is a plain list.
func (l *List) SetCellWidth(w int) {
	if w == l.cellW {
		return
	}
	l.cellW = max(0, w)
	l.InvalidateLayout()
}

// columns is how many items share a line.
func (l *List) columns() int { return max(1, l.cols) }

// linesOf is how many lines n items take.
func (l *List) linesOf(n int) int {
	c := l.columns()
	return (n + c - 1) / c
}

// countLines makes the layout as many lines long as the model's rows
// take.
func (l *List) countLines() { l.lines.resize(l.linesOf(l.model.len())) }

// spacing is the gap between columns and between lines: the
// programmatic spacing plus the stylesheet's border-spacing, as GTK's
// list widgets take theirs from CSS.
func (l *List) spacing() (col, row int) {
	col, row = l.colSpacing, l.rowSpacing
	if v := l.style(l); v.Has(style.PropBorderSpacing) {
		col += v.BorderSpacingH
		row += v.BorderSpacingV
	}
	return col, row
}

// fitColumns is how many cells of the grid's cell width, with the
// column gaps between them, fit in w.
func (l *List) fitColumns(w int) int {
	if l.cellW <= 0 {
		return 1
	}
	gap, _ := l.spacing()
	c := max(1, (w+gap)/(l.cellW+gap), l.minCols)
	if l.maxCols > 0 {
		c = min(c, max(l.maxCols, l.minCols, 1))
	}
	return c
}

// stride is a cell's width and the distance from one column's left
// edge to the next's.
func (l *List) stride() (w, step int) {
	gap, _ := l.spacing()
	c := l.columns()
	w = max(1, (l.view.W-(c-1)*gap)/c)
	return w, w + gap
}

// cellRect is item i's rect in root coordinates; the last column
// takes the width's remainder.
func (l *List) cellRect(i int) render.Rect {
	line := i / l.columns()
	x, w := l.cellSpan(i)
	return render.Rect{X: x, Y: l.view.Y + l.lines.top(line) - l.offY, W: w, H: l.lines.height(line)}
}

// cellSpan is where item i's cell starts across and how wide it is.
func (l *List) cellSpan(i int) (x, w int) {
	c := l.columns()
	w, step := l.stride()
	x = l.view.X + (i%c)*step
	if i%c == c-1 {
		w = l.view.X + l.view.W - x
	}
	return x, w
}

// syncSelected mirrors membership and the cursor's ring into the cached
// row proxies, of which only those that flipped restyle and repaint.
// Virtualization means the rest are seeded by newRow as they scroll in.
func (l *List) syncSelected() {
	for i, r := range l.rows {
		if on := l.isSelected(i); r.HasState(StateSelected) != on {
			r.SetState(StateSelected, on)
			r.Invalidate()
		}
	}
	l.syncRing()
}

// syncRing repaints the rows the keyboard cursor's ring left and reached.
func (l *List) syncRing() {
	for i, r := range l.rows {
		if on := l.cursorRinged(i); r.ringed != on {
			r.ringed = on
			r.Invalidate()
		}
	}
}

// count implements selectionHost.
func (l *List) count() int { return l.model.len() }

// selectionSync implements selectionHost: the checkbox rows and the
// proxies' :selected state follow membership.
func (l *List) selectionSync() {
	l.syncChecks()
	l.syncSelected()
	MarkA11yChanged()
}

// selectionNotify implements selectionHost: OnSelectionChanged.
func (l *List) selectionNotify() {
	if l.OnSelectionChanged != nil {
		l.OnSelectionChanged(l.Selection())
	}
}

// selectionSingle implements selectionHost: OnSelect.
func (l *List) selectionSingle(i int) {
	if l.OnSelect != nil {
		l.OnSelect(i)
	}
}

// reveal implements selectionHost. Before the first layout there is
// no viewport to scroll against, so the reveal waits for Arrange.
func (l *List) reveal(i int) {
	l.kin.stop()
	if l.view.H <= 0 {
		l.revealAt = i + 1
		return
	}
	l.revealAt = 0
	l.scrollTo(i)
}

// evict drops a cached row and, when the model recycles, releases it
// back to the model's pool.
func (l *List) evict(i int) {
	delete(l.rows, i)
	l.order = nil
	if u, ok := l.model.(rowUnbinder); ok {
		u.unbind(i)
	}
}

func (l *List) parkOrEvict(i int, r *listRow, first, last int) {
	if a, ok := l.model.(modelRecycler); ok && a.recycles() {
		l.evict(i)
		return
	}
	delete(l.rows, i)
	if l.parked == nil {
		l.parked = make(map[int]*listRow)
	}
	l.parked[i] = r
	span := last - first
	for k := range l.parked {
		if k < first-span || k >= last+span {
			delete(l.parked, k)
		}
	}
}

// evictAll drops every cached row.
func (l *List) evictAll() {
	clear(l.parked)
	for i := range l.rows {
		l.evict(i)
	}
}

// changed re-queries the model's length, dropping cached row widgets
// past its end and clamping the scroll and the selection to it.
func (l *List) changed() {
	n := l.model.len()
	for i := range l.rows {
		if i >= n {
			l.evict(i)
		}
	}
	clear(l.parked)
	l.told = n
	l.countLines()
	l.offY = min(max(0, l.offY), l.scrollMax())
	l.clampTo(n)
	l.syncChecks()
	l.InvalidateLayout()
}

// RowsChanged is Refresh for a caller that knows which rows changed: of
// the cached row widgets those stale reports are asked for again, and
// the others are kept and repaint only where one before them grew or
// shrank. A model of another length than the list was told of has all of
// it laid out; with that length and nothing stale there is nothing to do.
func (l *List) RowsChanged(stale func(i int) bool) {
	gone := l.dropStale(stale)
	switch {
	case l.model.len() != l.told:
		l.changed()
	case gone:
		l.rearrange()
	}
}

// dropStale drops the cached widgets of the rows stale reports, and
// reports whether one of them was in view.
func (l *List) dropStale(stale func(i int) bool) (seen bool) {
	if l.probe != nil && stale(0) {
		l.probe = nil
	}
	for i := range l.parked {
		if stale(i) {
			delete(l.parked, i)
		}
	}
	for i, r := range l.rows {
		if stale(i) {
			l.invalidateSeen(r)
			l.evict(i)
			seen = true
		}
	}
	return seen
}

// invalidateSeen repaints what of r is in view, where it was laid out.
func (l *List) invalidateSeen(r *listRow) { l.InvalidateRect(r.Bounds().Intersect(l.view)) }

// RowsInserted tells the list that the model now holds n new rows from
// row i on, as RowsMoved does.
func (l *List) RowsInserted(i, n int) { l.rowsSpliced(l.model.len()-n, i, 0, n) }

// RowsRemoved tells the list that the n rows from row i on left the
// model, as RowsMoved does.
func (l *List) RowsRemoved(i, n int) { l.rowsSpliced(l.model.len()+n, i, n, 0) }

func (l *List) rowsSpliced(was, at, gone, come int) {
	to := make([]int, was)
	for i := range to {
		to[i] = movedIndex(i, at, gone, come)
	}
	l.RowsMoved(to)
}

// RowsMoved tells the list that the model holds other rows now: what was
// row i is row to[i], or gone where that is -1, and the rows nothing
// became are new. A row that stays keeps its widget, its selection and its
// height wherever it went, and only what is seen to change repaints. The
// first row in view that keeps its order among the others stays where it
// is, as far as the content still reaches, except at the very top, where a
// new first row comes into view. OnSelectionChanged fires when a selected
// row is gone.
func (l *List) RowsMoved(to []int) { l.follow(to, func(int) bool { return false }) }

// follow is RowsMoved where stale reports the rows, by the index they had,
// whose widgets no longer show them.
func (l *List) follow(to []int, stale func(was int) bool) {
	n, first := l.model.len(), firstMoved(to)
	if first == len(to) && first == n {
		l.told = n
		l.RowsChanged(stale)
		return
	}
	at := func(i int) int {
		if i < 0 || i >= len(to) {
			return -1
		}
		return to[i]
	}
	l.dropStale(stale)
	for i, r := range l.rows {
		if at(i) < 0 {
			l.invalidateSeen(r)
		}
	}
	l.told = n
	still := l.standsStill(at)
	l.moveLines(to, first)
	l.rekey(first, at)
	l.hover, l.dropRow, l.gestureRow = at(l.hover), at(l.dropRow), at(l.gestureRow)
	if l.revealAt > 0 {
		l.revealAt = at(l.revealAt-1) + 1
	}
	if !still {
		restyleChildren(l)
	}
	l.dropLayout()
	l.owePaint(damageState)
	l.followed(at)
}

// standsStill reports whether the rows in view are the same ones in the
// same order under the indexes to gives them, none joining before them.
func (l *List) standsStill(to func(int) int) bool {
	rows := l.realized()
	for k, r := range rows {
		if to(r.idx) < 0 || to(r.idx)-to(rows[0].idx) != k {
			return false
		}
	}
	return len(rows) > 0 && (l.offY > 0 || to(rows[0].idx) == rows[0].idx)
}

// moveLines has the lines be those of the rows as follow has them, the
// first row in view that keeps its order keeping its place.
func (l *List) moveLines(to []int, first int) {
	c, stays := l.columns(), inOrder(to)
	l.lines.resize(l.linesOf(len(to)))
	held := l.lines.at(l.offY) * c
	for held < len(to) && !stays[held] {
		held++
	}
	stood := l.lines.top(held/c) - l.offY
	switch more := l.linesOf(l.told) - l.linesOf(len(to)); {
	case l.heights != nil && c == 1:
		l.heights.follow(to, stays, l.told)
	case more > 0:
		l.lines.insert(first/c, more)
	default:
		l.lines.remove(first/c, -more)
	}
	if l.offY > 0 && held < len(to) {
		l.carry(l.lines.top(to[held]/c) - stood - l.offY)
	}
	l.offY = min(max(0, l.offY), l.scrollMax())
}

// rekey files the cached proxies under the index to gives their row,
// dropping those of rows gone; a recycling model that cannot follow its
// bound rows gets back all it bound from row first on, the first that
// moved.
func (l *List) rekey(first int, to func(int) int) {
	if first == 0 {
		l.probe = nil
	}
	if a, ok := l.model.(modelRecycler); ok && a.recycles() && !a.refiles(to) {
		for i := range l.rows {
			if i >= first {
				l.evict(i)
			}
		}
		return
	}
	l.rows, l.parked = rekeyed(l.rows, to), rekeyed(l.parked, to)
	l.order = nil
}

// rekeyed is rows filed under the index to gives each, less those gone.
func rekeyed(rows map[int]*listRow, to func(int) int) map[int]*listRow {
	out := make(map[int]*listRow, len(rows))
	for i, r := range rows {
		if j := to(i); j >= 0 {
			r.idx = j
			out[j] = r
		}
	}
	return out
}

// Refresh re-queries the length and every row widget, keeping the
// selection and the scroll: rows were inserted, removed, reordered or
// changed in place, so no cached widget is known to still show the row
// at its index. RowsMoved says where each row went, and keeps them.
func (l *List) Refresh() {
	l.evictAll()
	l.probe = nil
	l.changed()
}

// Reset is for a model whose rows were replaced wholesale (a folder
// listing for another folder): every cached row widget, the selection
// and the scroll go, and OnSelectionChanged fires when a selection was
// dropped. The range is told anew, even one equal to the last.
func (l *List) Reset() {
	l.evictAll()
	l.probe = nil
	l.offY, l.hover, l.dropRow, l.ranges = 0, -1, -1, ScrollRange{}
	if l.heights != nil {
		l.heights.forget()
	}
	had := l.clearAll()
	l.changed()
	if had {
		l.notify()
	}
}

// scrollTo nudges the offset so row i is inside the viewport, one taller
// than it with its top showing. A row never measured is measured first,
// so it lands where it belongs however far off the estimates were.
func (l *List) scrollTo(i int) {
	line := i / l.columns()
	if l.heights != nil {
		above := line < l.lines.at(l.offY)
		if grew := l.measureLine(line); above {
			l.carry(grew)
		}
	}
	top, h := l.lines.top(line)-l.offY, l.lines.height(line)
	switch {
	case top <= 0 && top+h >= l.view.H:
	case top < 0:
		l.place(line, 0)
	case top+h > l.view.H:
		l.place(line, max(0, l.view.H-h))
	}
}

// Lead scrolls so that row i is the first in view, or as near to it as the end
// of the list lets it be.
func (l *List) Lead(i int) {
	if i < 0 || i >= l.count() {
		return
	}
	line := i / l.columns()
	if l.heights != nil {
		l.measureLine(line)
	}
	if l.place(line, 0) {
		l.Invalidate()
	}
}

// Reveal scrolls as little as shows row i whole, as moving the cursor to it does,
// for a program that selected it out of view.
func (l *List) Reveal(i int) {
	if i < 0 || i >= l.count() {
		return
	}
	was := l.offY
	if l.reveal(i); l.offY != was {
		l.Invalidate()
	}
}

// setOffset scrolls to y, clamped to the content and on the device
// grid, and lays the rows now in view out, reporting whether they moved.
// Rows a step brings in from either side take their own height without
// moving those already in view, which move by the step alone; past a
// view's height no row stays to measure by, and y is taken as it stands.
func (l *List) setOffset(y int) bool {
	line := l.lines.at(l.offY)
	if far := y - l.offY; max(far, -far) > l.view.H {
		line = l.lines.at(max(0, y))
	}
	return l.place(line, l.lines.top(line)-y)
}

// place scrolls so that line stands at px below the top of the view, as
// far as the content's ends and the device grid let it, and lays the
// rows now in view out. It reports whether the rows moved.
func (l *List) place(line, at int) bool {
	l.countLines()
	end, grid := l.scrollMax(), DeviceGrid(l)
	to := l.lines.top(line) - at
	if to <= 0 && l.offY == 0 || to >= end && l.offY == end {
		return false
	}
	if l.heights != nil {
		to = l.offY + onSteps(to-l.offY, grid)
	} else {
		to = onGrid(min(max(0, to), end), grid, end)
	}
	if to == l.offY {
		return false
	}
	held := l.lines.at(l.offY)
	stood := l.lines.top(held) - l.offY
	l.offY = to
	t := l.scratch()
	st := t.beginShift(l.view, false)
	l.layoutRows(line)
	defer l.notifyRange()
	moved := l.lines.top(held) - l.offY - stood
	if t.endShift(st) || moved%grid != 0 || l.band.shown {
		l.Invalidate()
		return true
	}
	if moved == 0 {
		return false
	}
	l.shift.dy += moved
	l.owePaint(damageState)
	return true
}

// AxisRange implements Adjustable: the list scrolls vertically only,
// so along Row the page is the whole content.
func (l *List) AxisRange(axis Axis) ScrollRange {
	if axis == Row {
		return ScrollRange{Page: l.view.W, Total: l.view.W}
	}
	return ScrollRange{Offset: l.offY, Page: l.view.H, Total: l.view.H + l.scrollMax()}
}

// SetAxisOffset implements Adjustable.
func (l *List) SetAxisOffset(axis Axis, offset int) {
	if axis == Row {
		return
	}
	l.kin.stop()
	l.setOffset(offset)
}

// WatchRange implements Adjustable.
func (l *List) WatchRange(fn func()) { l.watchers = append(l.watchers, fn) }

// notifyRange tells the watchers when the vertical range moved since
// they last heard, once the rows lie at it.
func (l *List) notifyRange() {
	now := l.AxisRange(Column)
	if now == l.ranges {
		return
	}
	l.ranges = now
	for _, fn := range l.watchers {
		fn()
	}
}

// layoutRows realizes the rows in view and arranges each in its cell:
// virtualization is layout's work, so Paint only paints, and Children
// lists the rows on screen. Where the heights vary, line keeps its place
// in the view while the lines in view take theirs (settleLines).
func (l *List) layoutRows(line int) {
	switch {
	case l.heights == nil && l.even.rowH <= 0:
		return
	case l.heights != nil && l.view.W > 0:
		l.settleLines(line)
	}
	first, last := l.visible()
	for i := first; i < last; i++ {
		w := l.rows[i]
		// Parent first: the row measures and styles inside Arrange, and
		// its cascade must reach the stylesheets above the list.
		setParents(l, w)
		if w.placed || l.scratch().shift.shifted {
			ArrangeOwn(w, l.cellRect(i))
		} else {
			l.placeNew(w)
		}
		w.placed = true
	}
}

// placeNew arranges a row that comes into view other than by a scroll: it
// owes the cell it takes, and nothing where it was laid out before.
func (l *List) placeNew(r *listRow) {
	t := l.scratch()
	st := t.beginShift(l.view, false)
	ArrangeOwn(r, l.cellRect(r.idx))
	t.endShift(st)
	r.Invalidate()
}

// measureRowH settles the height the rows of an even list share: the
// fixed one, or the first row's as styled - measured on a probe row
// parented below the list, so the stylesheet's padding and fonts count
// (GTK sizes rows by their styled natural height), and re-measured as
// they change.
func (l *List) measureRowH() {
	if !l.autoH {
		return
	}
	if l.model.len() == 0 {
		l.even.rowH = 1
		return
	}
	if l.probe == nil {
		l.probe = l.newProxy(0)
	}
	setParents(l, l.probe)
	w := l.view.W
	if w <= 0 {
		w = Unknown // not arranged yet: the natural width
	}
	l.even.rowH = max(1, l.probe.Measure(Column, w).Nat)
}

// Measure reports a cell's width (or 120 for rows) by the full content
// height at the width given, held to the max height, inside the list's
// CSS box: the list is the viewport, not the content. It needs one row:
// a short parent gets the rest back and the list scrolls it.
func (l *List) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := l.measureHit(axis, forSize); ok {
		return sz
	}
	v := l.style(l)
	return l.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		w := atScale(listNaturalW)
		if l.cellW > 0 {
			w = l.cellW
		}
		if axis == Row {
			return FixedSizes(w)
		}
		if forSize != Unknown {
			w = forSize
		}
		if l.heights != nil {
			l.measureUnplaced(w)
			l.asked = l.naturalH()
			if l.asked == 0 {
				return Sizes{}
			}
			return Sizes{Min: min(l.asked, l.lines.height(0)), Nat: l.asked}
		}
		l.measureRowH()
		_, gap := l.spacing()
		c := l.fitColumns(w)
		even := evenLines{rowH: l.even.rowH, gap: gap, n: (l.model.len() + c - 1) / c}
		h := l.capped(even.extent())
		return Sizes{Min: min(h, even.rowH), Nat: h}
	}))
}

// naturalH is the height the list asks for: its content's, held to the
// max height.
func (l *List) naturalH() int { return l.capped(l.lines.extent()) }

// capped is h held to the max height.
func (l *List) capped(h int) int {
	if l.maxH > 0 {
		return min(h, l.maxH)
	}
	return h
}

// SetMaxHeight caps the list's natural height at h pixels (0 lifts the
// cap): a longer model scrolls inside it, still virtualized - GTK's
// list in a scrolled window with a max content height.
func (l *List) SetMaxHeight(h int) {
	if l.maxH == h {
		return
	}
	l.maxH = max(h, 0)
	l.InvalidateLayout()
}

// Arrange records the border box inside r and lays the viewport out in
// its content box.
func (l *List) Arrange(r render.Rect) {
	border, inner := boxRects(boxOf(l.style(l), render.Insets{}), r)
	l.node.Arrange(border)
	l.view = inner
	line := l.settleLayout()
	if i := l.revealAt - 1; i >= 0 && l.view.H > 0 {
		l.revealAt = 0
		if i < l.model.len() {
			l.scrollTo(i)
			line = i / l.columns()
		}
	}
	l.layoutRows(line)
	if l.heights != nil {
		l.askAgain()
	}
	l.notifyRange()
}

// settleLayout brings the columns, the gap, the line count and the row
// height up to what the view and the model are now, the offset with
// them, and returns the line that keeps its place in the view.
func (l *List) settleLayout() int {
	was := l.columns()
	_, gap := l.spacing()
	l.cols = l.fitColumns(l.view.W)
	if l.heights != nil {
		return l.resettle(was, gap)
	}
	l.measureRowH()
	l.even.setGap(gap)
	l.offY = min(l.offY, l.scrollMax())
	return l.lines.at(l.offY)
}

// visible returns the half-open range of rows inside the viewport and
// caches their proxy widgets, evicting everything off-screen.
func (l *List) visible() (first, last int) {
	n, c := l.model.len(), l.columns()
	first = min(l.lines.at(l.offY)*c, max(0, n-1))
	last = first
	if l.view.H > 0 {
		last = min(n, (l.lines.at(l.offY+l.view.H-1)+1)*c)
	}
	scrolls := l.scratch().shift.shifted
	for i, r := range l.rows {
		if i < first || i >= last {
			if r.placed && !scrolls {
				l.invalidateSeen(r)
			}
			r.placed = false
			l.parkOrEvict(i, r, first, last)
		}
	}
	l.orderBuf = l.orderBuf[:0]
	for i := first; i < last; i++ {
		r := l.realize(i)
		r.SetClass(listRowLast, i == n-1)
		l.orderBuf = append(l.orderBuf, r)
	}
	l.order = l.orderBuf
	return first, last
}

// realize is row i's cached proxy: the one in view, else one parked,
// else a new one.
func (l *List) realize(i int) *listRow {
	if r, ok := l.rows[i]; ok {
		return r
	}
	r, ok := l.parked[i]
	if ok {
		delete(l.parked, i)
	} else {
		r = l.newRow(i)
	}
	l.rows[i] = r
	return r
}

// listRowLast marks the model's last row, which the cascade cannot
// tell by position: the virtualized rows are only those in view.
const listRowLast = "last"

// newRow wraps model row i in its proxy, claiming the checkbox of a
// checkbox row in multiple mode and syncing it to membership.
func (l *List) newRow(i int) *listRow {
	r := l.newProxy(i)
	if l.isSelected(i) {
		r.flags = StateSelected // seeded pre-style; syncSelected carries the flips
	}
	if l.mode == SelectionMultiple {
		r.check = findCheckButton(r.row)
		if r.check != nil {
			r.check.SetChecked(l.isSelected(i))
		}
	}
	return r
}

// newProxy wraps model row i with no selection state: all a height
// probe is, as the height of the rows does not follow what is selected.
func (l *List) newProxy(i int) *listRow {
	r := &listRow{list: l, idx: i, row: l.widgetOf(i)}
	if l.rowElement != "" {
		r.SetElement(l.rowElement)
	}
	if h, ok := r.row.(RowHoverer); ok {
		r.SetOnHoverWithin(h.RowHovered)
	}
	return r
}

// widgetOf is the widget of row i: for the first one the probe's or its
// proxy's, whichever has it, unless the model, which recycles, knows.
func (l *List) widgetOf(i int) Widget {
	if a, ok := l.model.(modelRecycler); i > 0 || ok && a.recycles() {
		return l.model.row(i)
	}
	if r := cmp.Or(l.probe, l.rows[0], l.parked[0]); r != nil {
		return r.row
	}
	return l.model.row(i)
}

// syncChecks mirrors membership into the checkbox rows currently in
// the cache; virtualization means only visible checks exist to sync,
// and newRow syncs the rest as they scroll in.
func (l *List) syncChecks() {
	if l.mode != SelectionMultiple {
		return
	}
	for i, r := range l.rows {
		if r.check != nil {
			r.check.SetChecked(l.isSelected(i))
		}
	}
}

// findCheckButton returns the first CheckButton at or below w.
func findCheckButton(w Widget) *CheckButton {
	if c, ok := w.(*CheckButton); ok {
		return c
	}
	if c, ok := w.(childser); ok {
		for _, k := range c.Children() {
			if found := findCheckButton(k); found != nil {
				return found
			}
		}
	}
	return nil
}

// Paint draws the list's CSS box (its background, the theme's surface
// where none is declared, inside its rounded border) and exactly the
// visible rows, which paint their own hover and selection fills (the
// `row` node's CSS box); over a row go the ring of the keyboard cursor
// (cursorRinged) and the ring of a drop target, both following the
// row's rounded corners.
func (l *List) Paint(cv *render.Canvas) {
	th := Current()
	v := l.style(l)
	paintBoxBehind(cv, v, l.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, th.Surface))
	prev := cv.PushClip(l.view)
	deferred := cv.Overlays()
	for _, r := range l.realized() {
		PaintChild(cv, r)
		if l.cursorRinged(r.idx) {
			r.ring(cv, th.Px(cursorRingW))
		}
		if r.idx == l.dropRow {
			r.ring(cv, th.Px(dropRingW))
		}
	}
	l.paintSweep(cv)
	l.noteEscapes(cv, l.view, prev, deferred)
	cv.PopClip(prev)
}

// ring strokes the theme's accent w pixels wide inside the row's
// border box, along its rounded corners.
func (r *listRow) ring(cv *render.Canvas, w int) {
	cv.RoundedBorder(r.Bounds(), radiusOr(r.style(r), 0), render.UniformInsets(w), Current().Accent)
}

// dropRingW is the width of the ring around the item a drag would drop
// into, GTK's :drop(active) outline, and cursorRingW of the ring around
// the keyboard cursor's row, at scale 1.
const (
	dropRingW   = 2
	cursorRingW = 1
)

// SetDropRow rings item i as the one a drag hovering the list would
// drop into, the way GTK marks a drop target; -1 rings none. Reset
// clears it. Only the rows the ring leaves and reaches repaint.
func (l *List) SetDropRow(i int) {
	if i == l.dropRow {
		return
	}
	l.invalidateRow(l.dropRow)
	l.dropRow = i
	l.invalidateRow(i)
}

// invalidateRow repaints item i's row, with the ring over it, when it is
// in view; a row out of view paints as it comes.
func (l *List) invalidateRow(i int) {
	if r, ok := l.rows[i]; ok {
		r.Invalidate()
	}
}

// DropRow is the item SetDropRow rings, -1 for none.
func (l *List) DropRow() int { return l.dropRow }

// cardListPad is a card-framed list's (listview.card) padding inside
// its 1px card border, at scale 1.
const cardListPad = 6

// CardListRowInset is the start padding a row of a card-framed list
// gives its text at the theme's interface scale: past the card's
// border and padding it starts where an entry's text does, so a list
// under a search field reads in line with the field's text.
func CardListRowInset() int { return atScale(entryPadX - cardListPad - 1) }

// rowFill is the theme's band tint behind a hovered or selected row,
// the fallback under a stylesheet's `row:hover` / `row:selected`
// background: translucent over the viewport fill, as the bands always
// painted.
func (l *List) rowFill(i int) render.Color {
	switch {
	case l.isSelected(i):
		return selectedTint()
	case i == l.hover:
		tint := Current().SurfaceHover
		return render.RGBA(tint.R(), tint.G(), tint.B(), 120)
	}
	return 0
}

// selectedRadius rounds a selected item's tint (a list box row, a flow
// box child) where no stylesheet names a radius, at scale 1.
const selectedRadius = 6

// selectedTint is the theme's translucent accent behind a selected
// item (a list row, a flow box child) where no stylesheet names one.
func selectedTint() render.Color {
	hl := Current().Accent
	return render.RGBA(hl.R(), hl.G(), hl.B(), 70)
}

// Role implements Roleer.
func (l *List) Role() Role { return RoleList }

// HitTest returns the row proxy under p, or the list itself where no
// item is (see itemAt).
func (l *List) HitTest(p Point) Widget {
	if !l.bounds.Contains(p.X, p.Y) {
		return nil
	}
	if i, ok := l.itemAt(p); ok {
		if r, ok := l.rows[i]; ok {
			if c := r.control(p); c != nil {
				return c
			}
			return r
		}
	}
	return l
}

func (l *List) claimPointer(e PointerEvent) bool {
	l.pressMods = e.Mods
	if l.OnPointer != nil && l.OnPointer(l.IndexAt(e.At), e) {
		return true
	}
	return l.node.claimPointer(e)
}

func (l *List) listensScroll() bool { return l.OnScroll != nil || l.node.listensScroll() }

func (l *List) claimScroll(e ScrollEvent) bool {
	if l.OnScroll != nil && l.OnScroll(l.IndexAt(e.At), e) {
		return true
	}
	return l.node.claimScroll(e)
}

// IndexAt is the item under p, in root coordinates: -1 where none is,
// past the last item or in an item's margin.
func (l *List) IndexAt(p Point) int {
	if !l.view.Contains(p.X, p.Y) {
		return -1
	}
	if i, ok := l.itemAt(p); ok {
		return i
	}
	return -1
}

// itemAt maps a point to the item whose border box holds it: past the
// last item, or in a row proxy's margin, no item is under it.
func (l *List) itemAt(p Point) (int, bool) {
	i, ok := l.rowAtExact(p)
	if !ok {
		return 0, false
	}
	return i, l.itemBox(i).Contains(p.X, p.Y)
}

// itemBox is item i's border box in root coordinates, its whole cell
// while it has no proxy to ask for its margin.
func (l *List) itemBox(i int) render.Rect {
	box := l.cellRect(i)
	if r, ok := l.rows[i]; ok {
		box, _ = boxRects(boxOf(r.style(r), render.Insets{}), box)
	}
	return box
}

// ItemBounds is where item i lies, in root coordinates, false for one out of
// view.
func (l *List) ItemBounds(i int) (render.Rect, bool) {
	if _, ok := l.rows[i]; !ok {
		return render.Rect{}, false
	}
	box := l.itemBox(i)
	return box, !box.Intersect(l.view).Empty()
}

// emptyAt reports that no item's cell holds p: past the last item, or
// in a gap between lines or a grid's columns. A row proxy's margin is
// inside its cell.
func (l *List) emptyAt(p Point) bool {
	i, ok := l.rowAtExact(p)
	return !ok || !l.cellRect(i).Contains(p.X, p.Y)
}

// rowAt maps a point to a row index, clamped into the model; a gap
// counts toward the item before it.
func (l *List) rowAt(p Point) int {
	line := max(l.lines.at(p.Y-l.view.Y+l.offY), 0)
	return min(line*l.columns()+l.columnAt(p), l.model.len()-1)
}

// columnAt maps a point to its grid column, clamped.
func (l *List) columnAt(p Point) int {
	_, step := l.stride()
	return min(max((p.X-l.view.X)/step, 0), l.columns()-1)
}

// rowAtExact maps a point to a row index only when one is under it:
// the trailing band below the last row hits no row, where rowAt
// clamps into the last one.
func (l *List) rowAtExact(p Point) (int, bool) {
	y := p.Y - l.view.Y + l.offY
	if y < 0 {
		return 0, false
	}
	i := l.lines.at(y)*l.columns() + l.columnAt(p)
	if i >= l.model.len() {
		return 0, false
	}
	return i, true
}

// gestureStart records the press that begins a pointer gesture; row
// -1 defers the anchor to the first point that resolves one.
func (l *List) gestureStart(row int) {
	l.dragging = true
	l.dragMoved = false
	l.gestureRow = row
	l.dragOut = l.DragContent != nil && l.mode != SelectionNone && row >= 0 && l.isSelected(row)
	l.kin.stop()
	l.hold()
}

// gestureEnd closes a pointer gesture: auto-scroll stops and a held
// notification lands, exactly once, with the full final set.
func (l *List) gestureEnd() {
	if !l.dragging {
		return
	}
	l.dragging = false
	l.endSweep()
	l.stopAutoScroll()
	l.release()
}

// rowClick applies the click half of a pointer gesture on row r.idx,
// by the modifiers held at its press under SetModifierClicks
// (pointerClick). A click after the
// band left the anchor row ends the gesture without selecting: the
// drag already applied its selection. Checkbox rows in multiple mode
// toggle membership through the check and do not reach the row's own
// click handling; every other row forwards to it after the selection
// applies, so interactive rows keep working.
func (l *List) rowClick(r *listRow, p Point) {
	if !IsEnabled(r.row) {
		return
	}
	if l.dragMoved {
		return
	}
	if r.check == nil {
		l.clickSelect(r.idx)
	} else {
		l.click(r.idx)
	}
	if l.singleClick && l.mode != SelectionMultiple {
		l.activate(r.idx)
	}
	if r.check == nil || l.mode != SelectionMultiple {
		if c, ok := r.row.(Clicker); ok {
			c.ClickAt(p)
		}
	}
}

// clickSelect selects by a click on row i, by the modifiers held at its
// press under SetModifierClicks.
func (l *List) clickSelect(i int) {
	if l.modifierClicks {
		l.pointerClick(i, l.pressMods)
		return
	}
	l.click(i)
}

// rowDoubleClick applies the second click of a pair: the first click
// already applied the selection, so the pair activates the row
// (double-click opens, GTK-style) instead of toggling it back off.
func (l *List) rowDoubleClick(r *listRow, p Point) {
	if !IsEnabled(r.row) || l.mode == SelectionNone {
		return
	}
	l.activate(r.idx)
	if d, ok := r.row.(DoubleClicker); ok {
		d.DoubleClickAt(p)
	}
}

// dragApply applies the motion half of a pointer gesture at p: the
// rubber band in multiple mode, motion-select in single and browse. The
// gesture remembers leaving the anchor row, and the edge bands engage
// auto-scroll.
func (l *List) dragApply(p Point) {
	l.dragPoint = p
	if l.mode == SelectionMultiple {
		l.sweepTo()
		if l.band.shown {
			l.updateAutoScroll()
		}
		return
	}
	if l.gestureRow < 0 {
		if i, ok := l.itemAt(p); ok {
			l.gestureRow = i
		} else {
			return
		}
	}
	if row := l.rowAt(p); row != l.gestureRow {
		l.dragMoved = true
	}
	l.applyDragSelection()
	l.updateAutoScroll()
}

// applyDragSelection applies the pointer gesture's selection at the
// current drag point: the rubber band in multiple mode, motion-select in
// single and browse. Auto-scroll frames call it with the scrolled offset
// already in place, so it never touches the scroll state.
func (l *List) applyDragSelection() {
	if l.mode == SelectionMultiple {
		l.sweepTo()
		return
	}
	l.drag(l.gestureRow, l.rowAt(l.dragPoint))
}

// stopAutoScroll drops the drag auto-scroll tween, if any.
func (l *List) stopAutoScroll() {
	if l.scrollAnim != nil {
		l.scrollAnim()
		l.scrollAnim = nil
	}
	l.scrollDir = 0
}

// scrollMax is the largest viewport offset, on the device grid.
func (l *List) scrollMax() int {
	l.countLines()
	return scrollSpan(l.lines.extent(), l.view.H, DeviceGrid(l))
}

// updateAutoScroll runs or stops the edge auto-scroll for the current
// drag point: one row per step while the pointer sits in an edge band
// (or beyond it), nothing elsewhere or when the offset is already
// pinned at that end. On a clock whose motion does not travel each call
// steps one row discretely instead of animating, so no tween runs.
func (l *List) updateAutoScroll() {
	if !l.dragging {
		l.stopAutoScroll()
		return
	}
	dir, row := edgeDir(l.view, l.dragPoint), l.lines.step()
	if dir == 0 || l.pinnedAt(dir) {
		l.stopAutoScroll()
		return
	}
	if !anim.MotionOf(l).Travels() {
		l.setOffset(l.offY + dir*row)
		l.applyDragSelection()
		return
	}
	if l.scrollAnim != nil && l.scrollDir == dir {
		return
	}
	l.stopAutoScroll()
	l.scrollDir = dir
	base := l.offY - l.corrected
	l.scrollAnim = anim.Play(l, anim.Animate(listScrollStep, func(t float64) {
		l.setOffset(base + l.corrected + int(float64(dir*row)*t))
		l.applyDragSelection()
		if t >= 1 {
			l.scrollAnim = nil
			l.updateAutoScroll()
		}
	}).Easing(anim.Linear))
}

// HoverMove implements HoverMover: tracks the hovered row for styling
// and per-row tooltips, none where no item is under the pointer. Under
// SetHoverSelect, single and browse mode select the hovered row.
// Disabled lists highlight nothing.
func (l *List) HoverMove(p Point) {
	if !IsEnabled(l) {
		return
	}
	i := l.IndexAt(p)
	if i == l.hover {
		return
	}
	l.invalidateRow(l.hover)
	l.hover = i
	l.invalidateRow(i)
	if l.hoverSelect && i >= 0 && (l.mode == SelectionSingle || l.mode == SelectionBrowse) {
		l.selectOne(i)
	}
}

// ScrollBy implements ScrollHandler. Disabled lists do not scroll.
func (l *List) ScrollBy(dx, dy int) {
	if !IsEnabled(l) {
		return
	}
	l.kin.stop()
	l.setOffset(l.offY + dy*scrollStep())
	if l.band.shown {
		l.sweepTo()
	}
}

// ClickAt applies a press-and-release on the list itself: a row hit
// that no proxy covers (a partially visible last row, say) selects
// that row per the mode, and under SetModifierClicks a plain click
// where no item's cell is clears a multiple-mode selection.
func (l *List) ClickAt(p Point) {
	if !IsEnabled(l) {
		return
	}
	if i, ok := l.itemAt(p); ok {
		l.rowClick(&listRow{list: l, idx: i, row: l.model.row(i)}, p)
		return
	}
	if l.modifierClicks && l.mode == SelectionMultiple && !l.dragMoved && l.gestureRow < 0 && l.pressMods&(ModCtrl|ModShift) == 0 && l.emptyAt(p) {
		l.UnselectAll()
	}
}

// DragMove implements DragMover for presses on the list itself; see
// dragApply.
func (l *List) DragMove(p Point) {
	if !IsEnabled(l) {
		return
	}
	l.dragApply(p)
}

// SetPressed implements PressSetter: true begins a pointer gesture on
// the list itself, false only clears the row's own pressed tracking.
func (l *List) SetPressed(on bool) {
	if on {
		l.gestureStart(-1)
	}
}

// PressAt implements PressAter: a rubber band starts where the press
// landed.
func (l *List) PressAt(p Point) { l.armSweep(p) }

// PressEnd implements PressEnder: closes the gesture started by the
// press, landing the held selection notification.
func (l *List) PressEnd() {
	l.gestureEnd()
}

// KeyAction implements KeyActionHandler: selection motion clamps at
// the ends (pinned), PageUp/PageDown move a viewport of rows, and
// Enter activates exactly once per press. Multiple mode adds the
// cursor/anchor gestures; none mode ignores selection keys. Disabled
// lists ignore keys.
func (l *List) KeyAction(a KeyAction, mods Mods) {
	if IsEnabled(l) {
		l.key(a, mods, l.navigate)
		l.syncRing()
	}
}

// navigate maps a motion key to its target row: a line up or down, an
// item sideways in a grid, a viewport of lines per page.
func (l *List) navigate(from int, a KeyAction) (int, bool) {
	line, item := l.steps()
	page := func(h int) int { return max(1, l.lines.page(max(0, from)/l.columns(), h)) * line }
	switch a {
	case KeyUp:
		return from - line, true
	case KeyDown:
		return from + line, true
	case KeyLeft:
		return from - item, item > 0
	case KeyRight:
		return from + item, item > 0
	case KeyPriorPage:
		return from - page(-l.view.H), true
	case KeyNextPage:
		return from + page(l.view.H), true
	}
	return 0, false
}

// steps is how far up/down and left/right move: a line and nothing in
// a list, a line of cells and one cell in a grid.
func (l *List) steps() (line, item int) {
	if l.cellW > 0 {
		return l.columns(), 1
	}
	return 1, 0
}

// activate fires OnActivate for one row when it exists.
func (l *List) activate(i int) {
	if i >= 0 && i < l.model.len() && l.OnActivate != nil {
		l.OnActivate(i)
	}
}

// listRow is the interactive proxy the List puts over every visible
// row widget: pointer gestures land on it (the List returns it from
// HitTest), and it forwards what the row itself implements while the
// List owns selection.
type listRow struct {
	node
	list  *List
	idx   int
	row   Widget
	check *CheckButton
	// placed is that the row was laid out in the view and never left it
	// since, and ringed that the keyboard cursor's ring is over it.
	placed, ringed bool
}

// Measure wraps the row widget in the row's CSS box: margin, border,
// and padding around the row's natural size. The row is parented first
// so it measures as styled, unless a realized proxy holds it: the probe
// then measures in place, since taking the row would mark its branch
// for another arrange every frame.
func (r *listRow) Measure(axis Axis, forSize int) Sizes {
	r.claimRow()
	v := r.style(r)
	return measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, forSize int) Sizes {
		return r.row.Measure(axis, forSize)
	})
}

func (*listRow) measuresBare() {}

// tall is the row's height at the width w, at least a pixel, measured
// once until something in it changes. Measure keeps no such answer: the
// height probe asks it of a row another proxy holds, whose changes never
// reach the probe.
func (r *listRow) tall(w int) int {
	s, ok := r.measureHit(Column, w)
	if !ok {
		s = r.measureStore(Column, w, measureOwn(r, Column, w))
	}
	return max(1, s.Nat)
}

func (r *listRow) claimRow() {
	if holder, ok := parentOf(r.row).(*listRow); ok && holder != r && holder.list == r.list && r.list.rows[holder.idx] == holder {
		return
	}
	setParents(r, r.row)
}

// Arrange records the proxy's border box and lays the row widget out
// in the content box, linking it below the proxy for the ancestor
// walks.
func (r *listRow) Arrange(rect render.Rect) {
	border, inner := boxRects(boxOf(r.style(r), render.Insets{}), rect)
	r.node.Arrange(border)
	setParents(r, r.row)
	ArrangeOwn(r.row, inner)
}

// Paint draws the row's CSS box behind the row widget — GTK's `row`:
// the background the theme tints for hover and selection and a
// stylesheet overrides per state, rounded and bordered, with the
// outline above the content.
func (r *listRow) Paint(cv *render.Canvas) {
	v := r.style(r)
	fill := pickc(0, v, style.PropBackgroundColor, r.list.rowFill(r.idx))
	radii := radiusOr(v, 0)
	fx := pushEffects(cv, v, r.bounds, radii)
	cv = fx.cv
	paintBoxBehind(cv, v, r.bounds, radii, borderOf(v), fill)
	PaintChild(cv, r.row)
	paintOutline(cv, v, r.bounds, radii)
	fx.pop()
}

// HitTest returns the proxy while p is inside its band, or the control
// there under SetRowControls.
func (r *listRow) HitTest(p Point) Widget {
	if c := r.control(p); c != nil {
		return c
	}
	return r.HitLeaf(r, p)
}

// control is the control of the row at p under SetRowControls, nil for none.
func (r *listRow) control(p Point) Widget {
	if !r.list.rowControls {
		return nil
	}
	if hit := HitChild(r.row, p); hit != nil && interactiveWithin(hit, r.row, p) {
		return hit
	}
	return nil
}

// claimPointer offers a press on the row to the list's hooks: the row
// is the list's own part, not a control of its own.
func (r *listRow) claimPointer(e PointerEvent) bool { return r.list.claimPointer(e) }

// ClickAt applies the list's click selection, then the row's own.
func (r *listRow) ClickAt(p Point) { r.list.rowClick(r, p) }

// DoubleClickAt activates the row (double-click opens) and forwards
// to the row's own double-click handling. The first click of the pair
// already applied the selection; the second does not toggle it back.
func (r *listRow) DoubleClickAt(p Point) { r.list.rowDoubleClick(r, p) }

// DragMove applies the list's drag selection; in none mode the row's
// own drag handling runs instead.
func (r *listRow) DragMove(p Point) {
	if r.list.dragOut {
		return
	}
	if r.list.mode == SelectionNone {
		if d, ok := r.row.(DragMover); ok {
			d.DragMove(p)
		}
		return
	}
	r.list.dragApply(p)
}

// dragRows are the rows a drag-out from row idx carries: the whole
// selection in multiple mode, the row otherwise.
func (l *List) dragRows(idx int) []int {
	if l.mode == SelectionMultiple {
		return l.Selection()
	}
	return []int{idx}
}

// DragContent implements DragSource: a drag-out of the selection when
// the gesture began on a selected row of a list with DragContent, else
// the row's own content when it is a DragSource, else nothing.
func (r *listRow) DragContent() *DragContent {
	if r.list.dragOut {
		if !r.list.isSelected(r.idx) {
			r.list.clickSelect(r.idx)
		}
		return r.list.DragContent(r.list.dragRows(r.idx))
	}
	if s, ok := r.row.(DragSource); ok {
		return s.DragContent()
	}
	return nil
}

// DragIcon implements DragIconer: a drag of several rows shows the
// pressed row on a stack with their count.
func (r *listRow) DragIcon() Widget {
	if n := len(r.list.dragRows(r.idx)); r.list.dragOut && n > 1 {
		return newDragStack(r, n)
	}
	return r
}

// SetPressed tracks the row's own pressed state and opens the list's
// pointer gesture on the press.
func (r *listRow) SetPressed(on bool) {
	if pr, ok := r.row.(PressSetter); ok {
		pr.SetPressed(on)
	}
	if on {
		r.list.gestureStart(r.idx)
	}
}

// PressAt starts the list's rubber band, where a press on the list does,
// or takes hold of the row.
func (r *listRow) PressAt(p Point) {
	r.list.PressAt(p)
	if h, ok := r.row.(DragHandler); ok && r.list.DragContent != nil && r.list.mode != SelectionNone && h.DragsAt(p) {
		r.list.dragOut = true
	}
}

// PressEnd closes the list's pointer gesture.
func (r *listRow) PressEnd() { r.list.gestureEnd() }

// SetHovered forwards hover tracking to the row widget.
func (r *listRow) SetHovered(on bool) {
	if h, ok := r.row.(HoverSetter); ok {
		h.SetHovered(on)
	}
}

// HoverMove feeds the list's hover band, then the row's own handling.
func (r *listRow) HoverMove(p Point) {
	r.list.HoverMove(p)
	if h, ok := r.row.(HoverMover); ok {
		h.HoverMove(p)
	}
}

// TooltipText returns the row widget's tooltip, the proxy's own when
// the row carries none.
func (r *listRow) TooltipText() string {
	if t, ok := r.row.(TooltipTexter); ok {
		return t.TooltipText()
	}
	return r.tooltip
}

// CursorName is the row widget's shape, else the hand on a row a
// click selects or activates.
func (r *listRow) CursorName() string {
	if name := HoverCursor(r.row); name != "" {
		return name
	}
	if r.list.mode != SelectionNone || r.list.singleClick {
		return xcursor.ShapePointer
	}
	return ""
}

// KeyAction forwards keyboard actions into the list: a press on a row
// focuses the proxy, and the list owns the keyboard selection model.
func (r *listRow) KeyAction(a KeyAction, mods Mods) { r.list.KeyAction(a, mods) }

// SelectAll forwards the ctrl+a select-all route into the list.
func (r *listRow) SelectAll() { r.list.SelectAll() }

// styleChildren are the height probe and the materialized rows in
// model order (styleKids), so sibling selectors see a stable order.
func (l *List) appendStyleKids(buf []Widget) []Widget {
	if l.probe != nil {
		buf = append(buf, l.probe)
	}
	for _, r := range l.realized() {
		buf = append(buf, r)
	}
	return buf
}

// Children returns the realized rows in model order: the rows on
// screen, each the proxy around its model widget. Rows off screen do
// not exist.
func (l *List) Children() []Widget {
	return l.AppendChildren(make([]Widget, 0, len(l.rows)))
}

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (l *List) AppendChildren(buf []Widget) []Widget {
	for _, r := range l.realized() {
		buf = append(buf, r)
	}
	return buf
}

// realized is the realized rows in model order.
func (l *List) realized() []*listRow {
	if l.order != nil || len(l.rows) == 0 {
		return l.order
	}
	l.order = make([]*listRow, 0, len(l.rows))
	for _, i := range slices.Sorted(maps.Keys(l.rows)) {
		l.order = append(l.order, l.rows[i])
	}
	return l.order
}

// focusGroup implements focusGroup: the rows are one Tab stop with the
// list, the arrows moving the keyboard among them.
func (l *List) focusGroup() {}

// modelPosition implements modelPositioner: the row's place in the
// model.
func (r *listRow) modelPosition() (int, int) { return r.idx + 1, r.list.model.len() }

// AccessibleFocus implements AccessibleFocuser: the row the keys act on, nil
// while that is none or off screen.
func (l *List) AccessibleFocus() Widget {
	if r := l.rows[l.at()]; r != nil {
		return r
	}
	return nil
}

// AccessibleFocus implements AccessibleFocuser: the list's, whose keys a
// focused row takes.
func (r *listRow) AccessibleFocus() Widget { return r.list.AccessibleFocus() }

// Role implements Roleer.
func (*listRow) Role() Role { return RoleListItem }

func (r *listRow) a11yContent(st A11yState) A11yState {
	return itemContent(st, r.row, r.list.mode)
}

// AccessibleItem implements AccessibleItem.
func (r *listRow) AccessibleItem() (position, of int) { return r.modelPosition() }

// AppendAccessibleChildren implements AccessibleParent.
func (r *listRow) AppendAccessibleChildren(buf []Widget) []Widget {
	return appendItemChildren(buf, r.row)
}

// AccessibleActivate implements AccessibleActivator: a click on the row, with
// no modifier held.
func (r *listRow) AccessibleActivate() {
	r.list.pressMods = 0
	r.list.rowClick(r, Point{X: r.bounds.X + r.bounds.W/2, Y: r.bounds.Y + r.bounds.H/2})
}

// Children is the row widget, which the proxy lays out in its content
// box: the walks reach it through the proxy, the damage walk taking
// what changed inside a row rather than the whole row.
func (r *listRow) Children() []Widget { return r.AppendChildren(nil) }

func (r *listRow) AppendChildren(buf []Widget) []Widget { return append(buf, r.row) }

// SetSingleClickActivate makes a plain click activate the row
// (OnActivate) as well as select it, GTK's single-click-activate: a
// picker's rows act on one click. Multiple-selection lists keep
// clicks for membership.
func (l *List) SetSingleClickActivate(on bool) { l.singleClick = on }

// SetHoverSelect makes pointer motion over a row select it in single
// and browse mode, focus following the pointer: a launcher's results,
// where the pointer picks a row and Enter acts on it. Off, the default,
// only a click or a key selects, as a list whose selection opens what
// it selects needs.
func (l *List) SetHoverSelect(on bool) { l.hoverSelect = on }

// ScrollPixels implements PixelScroller: exact vertical deltas, the
// fraction kept for the next one.
func (l *List) ScrollPixels(_, dy float64) {
	if !IsEnabled(l) {
		return
	}
	l.kin.sample(l, 0, dy)
	l.movePixels(dy)
}

// ScrollEnd implements ScrollEnder: the list glides on from the
// gesture's velocity.
func (l *List) ScrollEnd() {
	l.kin.fling(l, func(_, dy float64) bool { return l.movePixels(dy) }, func() {})
}

// movePixels scrolls by a pixel delta in steps of the device grid,
// keeping the remainder; reports whether the offset moved (false pinned
// at an end).
func (l *List) movePixels(dy float64) bool {
	l.pxFrac += dy
	g := DeviceGrid(l)
	w := int(l.pxFrac) / g * g
	l.pxFrac -= float64(w)
	if w == 0 {
		return true
	}
	return l.setOffset(l.offY + w)
}

// CursorName asks for no shape of its own: only part of it is clickable.
func (*List) CursorName() string { return "" }

func (l *List) elementName() (Widget, string) { return l, "listview" }

func (r *listRow) elementName() (Widget, string) { return r, "row" }
