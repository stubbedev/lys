package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// The handles beside a block at scale 1: how large each is, how far they stand
// from the text, and how thick the line is that shows where blocks land.
const (
	blockHandleSize = 24
	blockHandleGap  = 4
	blockLandingW   = 3
	// blockDragSlop is how far the pointer goes before a press on the grip
	// drags.
	blockDragSlop = 4
)

// blockPickedAlpha is how strongly blocks picked whole are tinted.
const blockPickedAlpha = 0.18

// blockHandlesClass is the handles of a block, for the stylesheet.
const blockHandlesClass = "block-handles"

// The chords of whole blocks, but for those of blocks that are picked.
const (
	duplicateChord = xkb.Keysym('d')
	moveChordMods  = ModCtrl | ModShift
)

// blockHandle is one of the handles of a block.
type blockHandle uint8

const (
	noHandle blockHandle = iota
	addHandle
	gripHandle
	rowHandle
	columnHandle
)

// blockHandles stand in the margin beside the block the pointer is on: one adds
// a block under it, and the grip drags it and opens its menu. The editor has
// their gestures, so that it keeps the focus.
type blockHandles struct {
	on   bool
	row  *Box
	add  *Button
	grip *Button
	// at is the block they stand beside, -1 for none.
	at int
	// over is the one under the pointer, pressed the one held.
	over, pressed blockHandle
	from          Point
	drag          *blockDrag
	cells         tableHandles
	scroll        EdgeScroll
}

// blockDrag is blocks on their way.
type blockDrag struct {
	blocks richtext.Blocks
	to     richtext.Landing
	at     Point
}

// SetHandles sets whether blocks are picked and moved whole: by the handles
// beside them, which stand in the editor's padding where it has room, with
// Escape, and by the menu of the blocks picked.
func (e *BlockEditor) SetHandles(on bool) {
	if on == e.handles.on {
		return
	}
	e.handles.on = on
	e.leaveBlock()
	e.besideCell(Point{X: -1, Y: -1})
	if e.handles.row != nil || !on {
		return
	}
	button := func(word BlockWord, glyph string, do func()) *Button {
		var face Widget = NewLabel(e.face, glyph, 0)
		if icon := e.icon(word); icon != nil {
			face = icon
		}
		b := NewButton(NewBox(Row, 0, 0).AppendAligned(face, false, AlignCenter), 0, 0)
		b.AddClass(css.Flat)
		b.SetAccessibleName(e.words(word))
		b.OnClick = do
		return b
	}
	h := &e.handles
	h.add, h.grip = button(BlockWordAddBelow, "+", e.addBelow), button(BlockWordGrip, "⋮", e.gripMenu)
	h.row = NewBox(Row, 0, 0)
	h.row.AddClass(blockHandlesClass)
	h.row.Append(h.add, true).Append(h.grip, true)
	setParents(e, h.row)
}

// handlesWidth is the room the handles take beside the text.
func handlesWidth() int { return atScale(2*blockHandleSize + blockHandleGap) }

// handlesRoom reports whether the handles have room beside the text.
func (e *BlockEditor) handlesRoom() bool {
	return e.handles.on && e.editable() && e.body.Bounds().X-e.bounds.X >= handlesWidth()
}

// besideBlock puts the handles beside block i.
func (e *BlockEditor) besideBlock(i int) {
	h := &e.handles
	if i < 0 || i >= len(e.places) || e.places[i].row == nil || !e.handlesRoom() {
		e.leaveBlock()
		return
	}
	size := atScale(blockHandleSize)
	b := e.places[i].Bounds()
	top, lineH := b.Y+e.places[i].lead, min(b.H-e.places[i].lead, size)
	if _, ok := e.places[i].row.body.(*objectBody); !ok {
		_, top, lineH = e.places[i].row.body.caretAt(0)
	}
	r := render.Rect{X: e.body.Bounds().X - handlesWidth(), Y: top + (lineH-size)/2, W: 2 * size, H: size}
	if h.at == i && h.row.Bounds() == r {
		return
	}
	e.repaintHandles()
	h.at = i
	ArrangeOwn(h.row, r)
	e.repaintHandles()
	e.tellHovered(i)
}

func (e *BlockEditor) tellHovered(i int) {
	if e.OnBlockHovered != nil {
		e.OnBlockHovered(i)
	}
}

func (e *BlockEditor) repaintHandles() {
	if h := &e.handles; h.row != nil && h.at >= 0 {
		e.InvalidateRect(h.row.Bounds())
	}
}

// leaveBlock takes the handles away.
func (e *BlockEditor) leaveBlock() {
	h := &e.handles
	if h.at < 0 {
		return
	}
	e.repaintHandles()
	h.at = -1
	e.overHandle(noHandle)
	e.tellHovered(-1)
}

// overHandle shows which handle is under the pointer.
func (e *BlockEditor) overHandle(which blockHandle) {
	h := &e.handles
	if h.over == which || h.row == nil {
		return
	}
	h.over = which
	h.add.SetHovered(which == addHandle)
	h.grip.SetHovered(which == gripHandle)
	e.repaintCells()
	e.repaintHandles()
}

// handleAt is the handle p is on.
func (e *BlockEditor) handleAt(p Point) blockHandle {
	h := &e.handles
	if which := h.cells.at(p); which != noHandle || h.at < 0 {
		return which
	}
	switch {
	case h.add.Bounds().Contains(p.X, p.Y):
		return addHandle
	case h.grip.Bounds().Contains(p.X, p.Y):
		return gripHandle
	}
	return noHandle
}

// HoverMove implements HoverMover: the handles follow the pointer.
func (e *BlockEditor) HoverMove(p Point) {
	if e.handles.pressed != noHandle {
		return
	}
	e.besideBlock(e.blockAt(p))
	e.besideCell(p)
	e.overHandle(e.handleAt(p))
	e.besideLink(p)
	e.besideContents(p)
}

// SetHovered implements HoverSetter: the handles go with the pointer.
func (e *BlockEditor) SetHovered(on bool) {
	if !on {
		e.leaveLink()
		e.leaveContents()
	}
	if !on && e.handles.pressed == noHandle {
		e.leaveBlock()
		e.repaintCells()
		e.handles.cells = tableHandles{}
		e.overHandle(noHandle)
	}
}

// TooltipText is what the handle under the pointer does.
func (e *BlockEditor) TooltipText() string {
	switch e.handles.over {
	case addHandle:
		return e.words(BlockWordAddBelow)
	case gripHandle, rowHandle, columnHandle:
		return e.words(BlockWordGrip)
	}
	return e.node.TooltipText()
}

// CursorName is the cursor over the text and over the handles.
func (e *BlockEditor) CursorName() string {
	switch {
	case e.handles.drag != nil, e.handles.cells.dragging:
		return xcursor.ShapeGrabbing
	case e.handles.over != noHandle && e.handles.over != addHandle:
		return xcursor.ShapeGrab
	case e.handles.over == addHandle:
		return xcursor.ShapePointer
	}
	return cursorText
}

// pressHandle takes a press on a handle.
func (e *BlockEditor) pressHandle(p Point) bool {
	h := &e.handles
	h.pressed, h.from = e.handleAt(p), p
	return h.pressed != noHandle
}

// dragHandle follows a press on a handle to p: past a few pixels the grip takes
// its block along, or all that are picked with it.
func (e *BlockEditor) dragHandle(p Point) {
	h := &e.handles
	if h.pressed == addHandle {
		return
	}
	if h.drag == nil && !h.cells.dragging {
		slop := atScale(blockDragSlop)
		if d := (Point{X: p.X - h.from.X, Y: p.Y - h.from.Y}); d.X*d.X+d.Y*d.Y < slop*slop {
			return
		}
	}
	if h.pressed != gripHandle {
		e.aimCell(h.pressed, p)
		return
	}
	if h.drag == nil {
		r := e.takenAt(h.at)
		h.drag = &blockDrag{blocks: r, to: richtext.Landing{Before: r.From, Depth: e.doc.Block(r.From).Depth}}
		e.Invalidate()
	}
	h.drag.at = p
	h.scroll.Drag(e, p)
	e.aim()
}

// takenAt picks the blocks a handle beside block i is for: all that are picked
// where it is one of them, else it with what stands in it.
func (e *BlockEditor) takenAt(i int) richtext.Blocks {
	if r, ok := e.PickedBlocks(); !ok || !r.Has(i) {
		r = e.doc.Whole(richtext.Blocks{From: i, To: i + 1})
		e.pickBlocks(r.From, r.To-1)
	}
	r, _ := e.PickedBlocks()
	return r
}

// aim finds where the blocks being dragged would land.
func (e *BlockEditor) aim() {
	drag := e.handles.drag
	i := e.blockAt(drag.at)
	if i < 0 {
		return
	}
	b := e.places[i].Bounds()
	before := i
	if drag.at.Y >= b.Y+(b.H+e.places[i].lead)/2 {
		before = e.throughHidden(i) + 1
	}
	least, most := e.doc.Depths(drag.blocks, before)
	depth := (drag.at.X - e.body.Bounds().X) / e.ems(blockIndentEms)
	to := richtext.Landing{Before: before, Depth: min(max(depth, least), most)}
	if to != drag.to {
		drag.to = to
		e.Invalidate()
	}
}

// landingRect is the line that shows where blocks land.
func (e *BlockEditor) landingRect(to richtext.Landing) render.Rect {
	b, h := e.body.Bounds(), atScale(blockLandingW)
	y := b.Y
	if to.Before > 0 {
		above := e.places[e.shownFrom(to.Before-1, -1)].Bounds()
		y = above.Y + above.H
	}
	if to.Before < len(e.places) {
		y += e.places[to.Before].lead / 2
	}
	x := to.Depth * e.ems(blockIndentEms)
	return render.Rect{X: b.X + x, Y: y - h/2, W: b.W - x, H: h}
}

// releaseHandle ends a press on a handle: what was dragged lands, and a press
// that went nowhere does what the handle is for.
func (e *BlockEditor) releaseHandle() {
	h := &e.handles
	pressed, drag := h.pressed, h.drag
	if pressed == rowHandle || pressed == columnHandle {
		e.releaseCell(pressed)
	}
	h.pressed, h.drag = noHandle, nil
	h.scroll.Stop()
	switch {
	case drag != nil:
		e.moveBlocks(drag.blocks, drag.to)
		e.HoverMove(drag.at)
	case pressed == addHandle:
		h.add.OnClick()
	case pressed == gripHandle:
		h.grip.OnClick()
	}
	e.Invalidate()
}

// moveBlocks lands r at to, picked still.
func (e *BlockEditor) moveBlocks(r richtext.Blocks, to richtext.Landing) {
	d, at := e.doc.Move(r, to)
	if d.Equal(e.doc) {
		return
	}
	was := e.standing()
	e.landPicked(d, at)
	e.slideMoved(was, r, at)
}

// slideMoved has the blocks slide after those of from became those of to.
func (e *BlockEditor) slideMoved(was []render.Rect, from, to richtext.Blocks) {
	e.slide(func(i int) render.Rect { return was[cameFrom(i, from.From, to.From, from.Len())] })
}

// landPicked lands d as one step of the history, with r picked.
func (e *BlockEditor) landPicked(d richtext.Doc, r richtext.Blocks) {
	e.asOne(func() {
		e.apply(blockState{doc: d, rev: e.nextRev(), caret: richtext.Pos{Block: r.From}, anchor: richtext.Pos{Block: r.From}})
		e.pickBlocks(r.From, r.To-1)
	})
}

// addBelow puts a paragraph under the block the handles are beside, or takes
// that block where there is nothing in it, and opens the menu of what it can be.
func (e *BlockEditor) addBelow() {
	i := e.handles.at
	if i < 0 || !e.editable() {
		return
	}
	e.asOne(func() {
		at := richtext.Pos{Block: i}
		if b := e.doc.Block(i); b.Kind != richtext.Paragraph || b.Len() > 0 {
			d, below := e.doc.Below(e.doc.Whole(richtext.Blocks{From: i, To: i + 1}).To - 1)
			e.edit(d, below)
			at = below
		}
		e.moveTo(at, at)
		e.InsertRune('/')
	})
}

// gripMenu picks the block the handles are beside and opens its menu.
func (e *BlockEditor) gripMenu() {
	if e.handles.at < 0 || !e.editable() {
		return
	}
	e.takenAt(e.handles.at)
	e.openPickedMenu(e.handles.grip)
}

// PickedBlocks are the blocks picked whole, false for none.
func (e *BlockEditor) PickedBlocks() (richtext.Blocks, bool) {
	if !e.whole {
		return richtext.Blocks{}, false
	}
	start, end := e.Selection()
	return richtext.Blocks{From: start.Block, To: end.Block + 1}, true
}

// pickBlocks picks the blocks from the one at anchor to the one at caret whole,
// whichever is first.
func (e *BlockEditor) pickBlocks(anchor, caret int) {
	if caret < anchor {
		anchor = e.throughHidden(anchor)
	} else {
		caret = e.throughHidden(caret)
	}
	from, to := richtext.Pos{Block: anchor}, richtext.Pos{Block: caret, Offset: e.doc.Block(caret).Len()}
	if caret < anchor {
		from.Offset, to.Offset = e.doc.Block(anchor).Len(), 0
	}
	e.hasPref = false
	e.stand(to, from, true)
}

// unpick puts the caret into the block it is at.
func (e *BlockEditor) unpick() {
	at := richtext.Pos{Block: e.caret.Block, Offset: e.doc.Block(e.caret.Block).Len()}
	e.moveTo(at, at)
}

// pickedKey does what sym does in blocks picked whole, or picks the one the
// caret is in.
func (e *BlockEditor) pickedKey(sym xkb.Keysym, mods Mods) bool {
	if !e.handles.on {
		return false
	}
	a, _ := KeyActionForSym(sym)
	vertical := map[KeyAction]int{KeyUp: -1, KeyDown: 1}[a]
	r, whole := e.PickedBlocks()
	if !whole {
		start, end := e.Selection()
		r = e.doc.Whole(richtext.Blocks{From: start.Block, To: end.Block + 1})
	}
	switch {
	case mods == moveChordMods && vertical != 0:
		e.stepBlocks(r, vertical)
	case mods == ModCtrl && AccelKeysym(sym) == duplicateChord:
		e.duplicate(r)
	case !whole && mods == 0 && a == KeyDismiss:
		e.closeBar()
		e.pickBlocks(r.From, r.To-1)
	case !whole:
		return false
	case mods == 0 && a == KeyDismiss:
		e.unpick()
	case mods&^ModShift == 0 && vertical != 0:
		e.pickNext(vertical, mods == ModShift)
	case mods == 0 && (a == KeyEnter || sym == ' '):
		e.openPickedMenu(e.pickedAnchor())
	case mods == 0 && (a == KeyBackspace || a == KeyDelete):
		e.removeBlocks(r)
	default:
		return false
	}
	return true
}

// pickNext picks the block after or before the ones picked, or adds it to them.
func (e *BlockEditor) pickNext(dir int, extend bool) {
	r, _ := e.PickedBlocks()
	at := e.caret.Block + dir
	if !extend {
		if at = r.From - 1; dir > 0 {
			at = r.To
		}
	}
	if at = e.shownFrom(min(max(at, 0), len(e.places)-1), dir); e.places[at].hidden {
		return
	}
	anchor := at
	if extend {
		anchor = e.anchor.Block
	}
	e.pickBlocks(anchor, at)
}

// stepBlocks moves r a block up or down.
func (e *BlockEditor) stepBlocks(r richtext.Blocks, dir int) {
	to, ok := e.doc.Step(r, dir)
	if !ok || !e.editable() {
		return
	}
	if e.whole {
		e.moveBlocks(r, to)
		return
	}
	d, at := e.doc.Move(r, to)
	by := at.From - r.From
	moved := func(p richtext.Pos) richtext.Pos { return richtext.Pos{Block: p.Block + by, Offset: p.Offset} }
	was := e.standing()
	e.land(d, moved(e.caret), moved(e.anchor))
	e.slideMoved(was, r, at)
}

func (e *BlockEditor) duplicate(r richtext.Blocks) {
	if !e.editable() {
		return
	}
	d, at := e.doc.Duplicate(r)
	e.landPicked(d, at)
}

// removeBlocks takes r out, the block after it picked, or the last one.
func (e *BlockEditor) removeBlocks(r richtext.Blocks) {
	if !e.editable() {
		return
	}
	d := e.doc.Without(r)
	at := min(r.From, d.Len()-1)
	e.landPicked(d, richtext.Blocks{From: at, To: at + 1})
}

// pickedAnchor is where the menu of the blocks picked hangs from the keyboard.
func (e *BlockEditor) pickedAnchor() Boundser {
	r, _ := e.PickedBlocks()
	anchor, ok := e.anchorAt(richtext.Pos{Block: r.From})
	if !ok {
		return e
	}
	return anchor
}

// openPickedMenu opens the menu of the blocks picked at anchor.
func (e *BlockEditor) openPickedMenu(anchor Boundser) {
	r, ok := e.PickedBlocks()
	if !ok || !e.editable() {
		return
	}
	OpenMenu(e, anchor, e.face, e.pickedItems(r), MenuOptions{Gap: PopoverGap()})
}

// pickedItems are what the menu of the blocks r offers.
func (e *BlockEditor) pickedItems(r richtext.Blocks) []MenuItem {
	item := func(word BlockWord, accel string, do func()) MenuItem {
		return MenuItem{Label: e.words(word), Icon: e.icon(word), Accel: accel, OnClick: do}
	}
	step := func(word BlockWord, sym xkb.Keysym, dir int) MenuItem {
		it := item(word, AccelLabel(sym, moveChordMods), func() { e.stepBlocks(r, dir) })
		_, ok := e.doc.Step(r, dir)
		it.Disabled = !ok
		return it
	}
	turn := item(BlockWordTurnInto, "", nil)
	turn.Items = e.turnItems()
	items := []MenuItem{turn, item(BlockWordDuplicate, AccelLabel(duplicateChord, ModCtrl), func() { e.duplicate(r) })}
	if e.OnCopyBlockLink != nil && r.Len() == 1 {
		items = append(items, item(BlockWordCopyBlockLink, "", func() { e.OnCopyBlockLink(e.doc.Block(r.From)) }))
	}
	return append(items,
		MenuSeparator(),
		step(BlockWordMoveUp, xkb.KeyUp, -1),
		step(BlockWordMoveDown, xkb.KeyDown, 1),
		MenuSeparator(),
		item(BlockWordDelete, AccelLabel(xkb.KeyDelete, 0), func() { e.removeBlocks(r) }))
}

// paintLanding draws the line where the blocks being dragged land.
func (e *BlockEditor) paintLanding(cv *render.Canvas) {
	if drag := e.handles.drag; drag != nil {
		line := e.landingRect(drag.to)
		cv.RoundedRect(line, line.H/2, Current().Accent)
	}
}

// markPicked has the rows show which blocks are picked.
func (e *BlockEditor) markPicked() {
	r, _ := e.PickedBlocks()
	for _, i := range [...]richtext.Blocks{e.shown, r} {
		for at := i.From; at < min(i.To, len(e.places)); at++ {
			p := e.places[at]
			if on := r.Has(at); p.picked != on {
				p.picked = on
				if p.row != nil {
					p.row.Invalidate()
				}
			}
		}
	}
	e.shown = r
}

// paintPicked tints the row, but for its distance from the one before it.
func (r *blockRow) paintPicked(cv *render.Canvas) {
	th, out := Current(), atScale(blockHandleGap)
	b := render.Rect{X: r.bounds.X - out, Y: r.bounds.Y + r.place.lead, W: r.bounds.W + 2*out, H: r.bounds.H - r.place.lead}
	cv.RoundedRect(b, th.Px(blockRuleMin), scaleAlpha(th.Accent, blockPickedAlpha))
}
