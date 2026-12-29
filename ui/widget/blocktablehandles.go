package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// The handles of a table at scale 1: how long and thick one is, and how far
// round it a press still takes it.
const (
	tableHandleLength = 22
	tableHandleThick  = 5
	tableHandleReach  = 6
)

// tableHandleAlpha is how strongly a handle shows that the pointer is not on.
const tableHandleAlpha = 0.35

// tableHandles stand on the edges of a table, at the row and the column the
// pointer is in: each drags its row or column and opens the menu of it.
type tableHandles struct {
	// table is what they stand on, nil for none, and cell the one they are for.
	table *tableBody
	cell  richtext.Cell
	block int
	// to is where what is being dragged lands, once dragging says so.
	to       int
	dragging bool
}

// besideCell puts the handles at the row and the column that p is in, or takes
// them away.
func (e *BlockEditor) besideCell(p Point) {
	var now tableHandles
	if i := e.blockAt(p); i >= 0 && e.handles.on && e.editable() {
		if t, ok := e.places[i].row.body.(*tableBody); ok && nearRect(t.grid.Bounds(), p) {
			c, _ := t.cellAt(t.runeAt(p))
			now = tableHandles{table: t, block: i, cell: c.Cell}
		}
	}
	was := &e.handles.cells
	if now.table == was.table && now.block == was.block && now.cell.Row == was.cell.Row && now.cell.Column == was.cell.Column {
		return
	}
	e.repaintCells()
	*was = now
	e.repaintCells()
}

// nearRect reports whether p is on r or as near as a handle on its edge reaches.
func nearRect(r render.Rect, p Point) bool {
	return expandRect(r, tableHandleRoom()).Contains(p.X, p.Y)
}

func tableHandleRoom() int { return atScale(tableHandleThick/2 + 1 + tableHandleReach) }

func (e *BlockEditor) repaintCells() {
	if t := e.handles.cells.table; t != nil {
		e.InvalidateRect(expandRect(t.grid.Bounds(), tableHandleRoom()))
	}
}

// rect is where the handle which shows.
func (h *tableHandles) rect(which blockHandle) render.Rect {
	c := h.table.cells[h.cell.Row*h.table.columns+h.cell.Column].box.Bounds()
	b := h.table.grid.Bounds()
	long, thick := atScale(tableHandleLength), atScale(tableHandleThick)
	if which == rowHandle {
		long = min(long, c.H)
		return render.Rect{X: b.X - thick/2, Y: c.Y + (c.H-long)/2, W: thick, H: long}
	}
	long = min(long, c.W)
	return render.Rect{X: c.X + (c.W-long)/2, Y: b.Y - thick/2, W: long, H: thick}
}

// at is the handle p takes hold of.
func (h *tableHandles) at(p Point) blockHandle {
	if h.table == nil {
		return noHandle
	}
	for _, which := range [...]blockHandle{rowHandle, columnHandle} {
		if expandRect(h.rect(which), atScale(tableHandleReach)).Contains(p.X, p.Y) {
			return which
		}
	}
	return noHandle
}

// aimCell finds where the row or the column being dragged to p lands.
func (e *BlockEditor) aimCell(which blockHandle, p Point) {
	h := &e.handles.cells
	c, _ := h.table.cellAt(h.table.runeAt(p))
	to := c.Column
	if which == rowHandle {
		to = c.Row
	}
	if h.dragging && to == h.to {
		return
	}
	h.dragging, h.to = true, to
	e.repaintCells()
}

// releaseCell ends a press on the handle which: its row or column lands where
// it was dragged, or its menu opens.
func (e *BlockEditor) releaseCell(which blockHandle) {
	h := &e.handles.cells
	b := e.doc.Block(h.block)
	p := richtext.Pos{Block: h.block, Offset: h.cell.From}
	switch {
	case !h.dragging:
		e.moveTo(p, p)
		items := e.columnItems(b, p)
		if which == rowHandle {
			items = e.rowItems(b, p)
		}
		OpenMenu(e, rectAnchor(h.rect(which)), e.face, items, MenuOptions{Gap: PopoverGap()})
	case which == rowHandle:
		e.editTable(e.doc.MoveRow(p, h.to))
	default:
		e.editTable(e.doc.MoveColumn(p, h.to))
	}
	h.dragging = false
}

// editTable lands what became of a table, nothing for a change that was none.
func (e *BlockEditor) editTable(d richtext.Doc, at richtext.Pos, ok bool) {
	if ok && !d.Equal(e.doc) {
		e.edit(d, at)
	}
}

// paintCells draws the handles of a table, and the line where the row or the
// column being dragged lands.
func (e *BlockEditor) paintCells(cv *render.Canvas) {
	h := &e.handles.cells
	if h.table == nil {
		return
	}
	accent := Current().Accent
	for _, which := range [...]blockHandle{rowHandle, columnHandle} {
		ink := scaleAlpha(e.color, tableHandleAlpha)
		if e.handles.over == which || e.handles.pressed == which {
			ink = accent
		}
		cv.RoundedRect(h.rect(which), atScale(tableHandleThick)/2, ink)
	}
	if h.dragging {
		cv.FillRect(h.landing(e.handles.pressed == rowHandle), accent)
	}
}

// landing is the line where a row, or else a column, lands.
func (h *tableHandles) landing(row bool) render.Rect {
	b, thick := h.table.grid.Bounds(), atScale(blockLandingW)
	if row {
		c := h.table.cells[h.to*h.table.columns].box.Bounds()
		y := c.Y
		if h.to > h.cell.Row {
			y += c.H
		}
		return render.Rect{X: b.X, Y: y - thick/2, W: b.W, H: thick}
	}
	c := h.table.cells[h.to].box.Bounds()
	x := c.X
	if h.to > h.cell.Column {
		x += c.W
	}
	return render.Rect{X: x - thick/2, Y: b.Y, W: thick, H: b.H}
}

// tableItem changes the table with do, and is there to see but not to use where
// can is not so.
func (e *BlockEditor) tableItem(word BlockWord, can bool, do func() (richtext.Doc, richtext.Pos, bool)) MenuItem {
	return MenuItem{Label: e.words(word), Icon: e.icon(word), Disabled: !can, OnClick: func() { e.editTable(do()) }}
}

// rowItems are what the menu of the row of table b that p is in offers.
func (e *BlockEditor) rowItems(b richtext.Block, p richtext.Pos) []MenuItem {
	at, d := b.CellAt(p.Offset).Row, e.doc
	return []MenuItem{
		e.tableItem(BlockWordRowBelow, true, func() (richtext.Doc, richtext.Pos, bool) { return d.InsertRow(p) }),
		e.tableItem(BlockWordRowUp, at > 0, func() (richtext.Doc, richtext.Pos, bool) { return d.MoveRow(p, at-1) }),
		e.tableItem(BlockWordRowDown, at < b.Rows()-1, func() (richtext.Doc, richtext.Pos, bool) { return d.MoveRow(p, at+1) }),
		e.tableItem(BlockWordDeleteRow, true, func() (richtext.Doc, richtext.Pos, bool) { return d.DeleteRow(p) }),
	}
}

// columnItems are what the menu of the column of table b that p is in offers.
func (e *BlockEditor) columnItems(b richtext.Block, p richtext.Pos) []MenuItem {
	at, d := b.CellAt(p.Offset).Column, e.doc
	items := []MenuItem{
		e.tableItem(BlockWordColumnAfter, true, func() (richtext.Doc, richtext.Pos, bool) { return d.InsertColumn(p) }),
		e.tableItem(BlockWordColumnLeft, at > 0, func() (richtext.Doc, richtext.Pos, bool) { return d.MoveColumn(p, at-1) }),
		e.tableItem(BlockWordColumnRight, at < len(b.Columns)-1, func() (richtext.Doc, richtext.Pos, bool) { return d.MoveColumn(p, at+1) }),
		e.tableItem(BlockWordDeleteColumn, true, func() (richtext.Doc, richtext.Pos, bool) { return d.DeleteColumn(p) }),
		MenuSeparator(),
	}
	for _, a := range [...]struct {
		word  BlockWord
		align richtext.Align
	}{{BlockWordAlignLeft, richtext.AlignLeft}, {BlockWordAlignCenter, richtext.AlignCenter}, {BlockWordAlignRight, richtext.AlignRight}} {
		items = append(items, MenuItem{Label: e.words(a.word), Icon: e.icon(a.word), Kind: ItemRadio, Checked: b.Columns[at] == a.align, OnClick: func() {
			if d, ok := e.doc.AlignColumn(p, a.align); ok {
				e.restyle(d)
			}
		}})
	}
	return items
}
