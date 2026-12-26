package settings

import (
	"log"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

type aligned interface {
	widget.Widget
	SetHAlign(widget.Align)
	SetVAlign(widget.Align)
	SetVisible(bool)
	SetSizeRequest(w, h int)
}

func alignedOf(w widget.Widget) aligned {
	a, ok := w.(aligned)
	if !ok {
		log.Panicf("settings: %T takes no alignment", w)
	}
	return a
}

type reflowPart struct {
	w      aligned
	expand bool
	align  widget.Align
	// whole, set for a part added through addWhole, keeps the part its
	// natural width beside the others.
	whole *wholePart
}

// wholePart is what the reflow keeps of a part shown whole: its own
// least width, read while it is not held, and the width it is held to
// beside the others, 0 while stacked.
type wholePart struct{ least, held int }

type reflow struct {
	*widget.Box
	owned
	parts   []reflowPart
	stacked bool
	even    bool
}

func newReflow(gap int) *reflow { return &reflow{Box: widget.NewBox(widget.Row, gap, 0)} }

func (f *reflow) add(w aligned, expand bool, align widget.Align) *reflow {
	p := reflowPart{w: w, expand: expand, align: align}
	f.parts = append(f.parts, p)
	f.Append(w, expand)
	p.place(f.stacked)
	return f
}

// addWhole adds w at its natural width, never narrower beside the other
// parts: where the line cannot hold it whole beside their least, the
// reflow stacks, so a name sized to read whole (an environment
// variable's) stands over its value instead of being cut.
func (f *reflow) addWhole(w aligned, align widget.Align) *reflow {
	f.add(w, false, align)
	f.parts[len(f.parts)-1].whole = &wholePart{}
	return f
}

func (f *reflow) setEven() {
	f.even = true
	f.SetHomogeneous(!f.stacked)
}

func (f *reflow) clear() {
	f.parts = f.parts[:0]
	f.Clear()
}

func (p reflowPart) place(stacked bool) {
	if !stacked {
		p.w.SetHAlign(widget.AlignFill)
		p.w.SetVAlign(p.align)
		return
	}
	h := widget.AlignStart
	if p.expand {
		h = widget.AlignFill
	}
	p.w.SetHAlign(h)
	p.w.SetVAlign(widget.AlignFill)
}

func (f *reflow) sizes() (beside, widest widget.Sizes) {
	shown := 0
	for _, p := range f.parts {
		if !shownPart(p.w) {
			continue
		}
		s := widget.MeasureAsChild(p.w, widget.Row, widget.Unknown)
		least := s.Min
		if w := p.whole; w != nil {
			if w.held == 0 {
				w.least = s.Min
			}
			s.Min, least = w.least, s.Nat
		}
		beside = widget.Sizes{Min: beside.Min + least, Nat: beside.Nat + s.Nat}
		widest = widestOf(widest, s)
		shown++
	}
	if f.even {
		beside = widget.Sizes{Min: widest.Min * shown, Nat: widest.Nat * shown}
	}
	gaps := f.Spacing() * max(0, shown-1)
	return widget.Sizes{Min: beside.Min + gaps, Nat: beside.Nat + gaps}, widest
}

func (f *reflow) requests() (beside, stacked widget.Sizes) {
	beside, widest := f.sizes()
	own := beside
	if f.stacked {
		own = widest
	}
	pad := f.Box.Measure(widget.Row, widget.Unknown).Nat - own.Nat
	return widget.Sizes{Min: beside.Min + pad, Nat: beside.Nat + pad}, widget.Sizes{Min: widest.Min + pad, Nat: widest.Nat + pad}
}

func (f *reflow) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis != widget.Row {
		return f.Box.Measure(axis, forSize)
	}
	beside, stacked := f.requests()
	return widget.Sizes{Min: stacked.Min, Nat: beside.Nat}
}

func (f *reflow) Arrange(r render.Rect) {
	beside, _ := f.requests()
	f.stack(r.W < beside.Min)
	f.holdWhole()
	f.Box.Arrange(r)
}

// holdWhole holds every whole part to its natural width while the parts
// stand side by side, so the line's box never shrinks it, and lets it go
// while they are stacked.
func (f *reflow) holdWhole() {
	for _, p := range f.parts {
		w := p.whole
		if w == nil {
			continue
		}
		held := 0
		if !f.stacked {
			held = widget.MeasureAsChild(p.w, widget.Row, widget.Unknown).Nat
		}
		if held != w.held {
			w.held = held
			p.w.SetSizeRequest(held, 0)
		}
	}
}

func (f *reflow) stack(on bool) {
	if f.stacked == on {
		return
	}
	f.stacked = on
	f.SetAxis(widget.Row)
	if on {
		f.SetAxis(widget.Column)
	}
	f.SetHomogeneous(f.even && !on)
	for _, p := range f.parts {
		p.place(on)
	}
}

func shownPart(w widget.Widget) bool {
	v, ok := w.(interface{ Visible() bool })
	return !ok || v.Visible()
}

// rowHeads is where a standing table's rows show their heads: beside
// their cells, in a column of their own, or stacked above them.
type rowHeads int

const (
	headsBeside rowHeads = iota
	headsAbove
)

// stacked reports whether the heads stand over their cells.
func (h rowHeads) stacked() bool { return h == headsAbove }

// standing is what a standing table asks for across with heads its
// rows' heads and cols its columns, gap apart.
func (h rowHeads) standing(heads, cols widget.Sizes, gap int) widget.Sizes {
	if h.stacked() {
		return widestOf(heads, cols)
	}
	return widget.Sizes{Min: heads.Min + gap + cols.Min, Nat: heads.Nat + gap + cols.Nat}
}

type foldTable struct {
	*widget.Box
	owned
	header   *widget.Box
	headings *widget.Box
	heading  func(c int) aligned
	columns  []foldColumn
	rows     []*foldRow
	heads    rowHeads
	gap      int
	folded   bool
}

type foldColumn struct {
	heading, member widget.Widget
	width           *widget.SizeGroup
}

type foldRow struct {
	line  *widget.Box
	head  widget.Widget
	tiles []foldTile
	row   *widget.Box
	flow  *widget.FlowBox
}

type foldTile struct {
	cell, caption, member aligned
}

// foldGaps are a fold table's spacing: between its columns, and between
// its rows.
type foldGaps struct{ column, row int }

func newFoldTable(columns int, heading func(c int) aligned, gaps foldGaps, heads rowHeads) *foldTable {
	gap := gaps.column
	t := &foldTable{Box: widget.NewBox(widget.Column, gaps.row, 0), header: widget.NewBox(widget.Row, gap, 0), headings: widget.NewBox(widget.Row, gap, 0), heading: heading, heads: heads, gap: gap}
	if !heads.stacked() {
		t.header.Append(widget.NewBox(widget.Row, 0, 0), true)
	}
	t.header.Append(t.headings, false)
	t.Append(t.header, false)
	for c := range columns {
		h := heading(c)
		width := widget.NewSizeGroup(widget.SizeGroupHorizontal)
		t.columns = append(t.columns, foldColumn{heading: h, member: width.Add(h), width: width})
	}
	t.placeHeader()
	return t
}

func (t *foldTable) addRow(head widget.Widget, cells []aligned) {
	if len(cells) != len(t.columns) {
		log.Panicf("settings: a folding table's row has %d cells for %d columns", len(cells), len(t.columns))
	}
	r := &foldRow{line: widget.NewBox(widget.Row, t.gap, 0), head: head, row: widget.NewBox(widget.Row, t.gap, 0), flow: widget.NewWrapBox(t.gap, t.gap, widget.JustifyStart)}
	for c, cell := range cells {
		body := aligned(widget.NewBox(widget.Row, 0, 0))
		if cell != nil {
			body = cell
		}
		caption := t.heading(c)
		member := alignedOf(t.columns[c].width.Add(captionTile(caption, body)))
		member.SetVAlign(widget.AlignCenter)
		r.tiles = append(r.tiles, foldTile{cell: cell, caption: caption, member: member})
	}
	t.rows = append(t.rows, r)
	t.Append(r.line, false)
	t.placeRow(r)
}

func (t *foldTable) removeColumn(c int) {
	t.columns = append(t.columns[:c:c], t.columns[c+1:]...)
	for _, r := range t.rows {
		r.tiles = append(r.tiles[:c:c], r.tiles[c+1:]...)
	}
	t.place()
}

func (t *foldTable) fold(on bool) {
	if t.folded == on {
		return
	}
	t.folded = on
	t.place()
}

func (t *foldTable) place() {
	t.placeHeader()
	for _, r := range t.rows {
		t.placeRow(r)
	}
}

func (t *foldTable) placeHeader() {
	t.header.SetVisible(!t.folded)
	t.headings.Clear()
	for _, c := range t.columns {
		t.headings.AppendAligned(c.member, false, widget.AlignCenter)
	}
}

// placeRow lays row r out: its head beside its cells, or, stacked, over
// them as a caption over its tile, nearer its own cells than the row
// above, so each head reads as theirs.
func (t *foldTable) placeRow(r *foldRow) {
	r.line.Clear()
	r.row.Clear()
	r.flow.Clear()
	stacked := t.heads.stacked() || t.folded
	r.line.SetAxis(widget.Row)
	r.line.SetSpacing(t.gap)
	if stacked {
		r.line.SetAxis(widget.Column)
		r.line.SetSpacing(choiceCardGap / 2)
	}
	align := widget.AlignCenter
	if stacked {
		align = widget.AlignFill
	}
	r.line.AppendAligned(r.head, !stacked, align)
	for _, tile := range r.tiles {
		tile.caption.SetVisible(t.folded && tile.cell != nil)
		tile.member.SetVisible(!t.folded || tile.cell != nil)
		if t.folded {
			r.flow.Append(tile.member)
		} else {
			r.row.Append(tile.member, false)
		}
	}
	if t.folded {
		r.line.Append(r.flow, false)
		return
	}
	if stacked {
		align = widget.AlignStart
	}
	r.line.AppendAligned(r.row, false, align)
}

func (t *foldTable) sizes() (standing, folded widget.Sizes) {
	var heads, cols widget.Sizes
	for _, r := range t.rows {
		heads = widestOf(heads, widget.MeasureAsChild(r.head, widget.Row, widget.Unknown))
	}
	folded = heads
	for c, col := range t.columns {
		s := widget.MeasureAsChild(col.heading, widget.Row, widget.Unknown)
		for _, r := range t.rows {
			tile := r.tiles[c]
			if tile.cell == nil {
				continue
			}
			s = widestOf(s, cellSizes(tile.cell))
			folded = widestOf(folded, widestOf(s, widget.MeasureAsChild(tile.caption, widget.Row, widget.Unknown)))
		}
		cols = widget.Sizes{Min: cols.Min + s.Min, Nat: cols.Nat + s.Nat}
	}
	gaps := t.gap * max(0, len(t.columns)-1)
	cols = widget.Sizes{Min: cols.Min + gaps, Nat: cols.Nat + gaps}
	return t.heads.standing(heads, cols, t.gap), folded
}

// cellSizes is what a table's cell asks for across: a cell that reads a
// value (valueWidth: a closed choice, a colour picker) never gives way
// below the width that value takes, so a column never cuts a value it
// shows; any other cell (a field whose text pans) gives way to its
// least.
func cellSizes(cell widget.Widget) widget.Sizes {
	s := widget.MeasureAsChild(cell, widget.Row, widget.Unknown)
	if v, ok := partAt[interface{ valueWidth() int }](cell); ok {
		s.Min = min(s.Nat, max(s.Min, v.valueWidth()))
	}
	return s
}

func widestOf(a, b widget.Sizes) widget.Sizes {
	return widget.Sizes{Min: max(a.Min, b.Min), Nat: max(a.Nat, b.Nat)}
}

func (t *foldTable) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis != widget.Row {
		return t.Box.Measure(axis, forSize)
	}
	standing, folded := t.sizes()
	return widget.Sizes{Min: folded.Min, Nat: standing.Nat}
}

// Arrange folds the table where its columns do not fit beside the
// headings, and otherwise gives the header and every row one column
// solution (holdColumns) before laying them out.
func (t *foldTable) Arrange(r render.Rect) {
	standing, _ := t.sizes()
	t.fold(r.W < standing.Min)
	t.holdColumns(r.W, standing)
	t.Box.Arrange(r)
}

// holdColumns sizes the headings and every row's cells to one width in
// a standing table of width w: the columns' natural width, or what the
// rows' headings at their natural width leave them where w is narrower,
// down to the columns' least (cellSizes: never under a value a cell
// shows), past which the headings give way. The header and every row
// split that width alike, their columns one size group each. A stacked
// or folded table lets its lines take their own widths.
func (t *foldTable) holdColumns(w int, standing widget.Sizes) {
	block := 0
	if !t.heads.stacked() && !t.folded {
		var heads widget.Sizes
		for _, r := range t.rows {
			heads = widestOf(heads, widget.MeasureAsChild(r.head, widget.Row, widget.Unknown))
		}
		cols := widget.Sizes{Min: standing.Min - heads.Min - t.gap, Nat: standing.Nat - heads.Nat - t.gap}
		block = max(cols.Min, min(cols.Nat, w-t.gap-heads.Nat))
	}
	for _, b := range append([]*widget.Box{t.headings}, t.rowBoxes()...) {
		b.SetSizeRequest(block, 0)
		b.SetMaximumSize(block, 0)
	}
}

// rowBoxes are the boxes holding each row's cells.
func (t *foldTable) rowBoxes() []*widget.Box {
	out := make([]*widget.Box, len(t.rows))
	for i, r := range t.rows {
		out[i] = r.row
	}
	return out
}
