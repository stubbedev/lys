package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// markChords are the keys that switch a mark, with Ctrl.
var markChords = [...]struct {
	sym  xkb.Keysym
	mods Mods
	mark richtext.Marks
}{
	{'b', ModCtrl, richtext.Bold},
	{'i', ModCtrl, richtext.Italic},
	{'u', ModCtrl, richtext.Underline},
	{'x', ModCtrl | ModShift, richtext.Strike},
	{'e', ModCtrl, richtext.Monospace},
}

const (
	linkChord        = xkb.Keysym('k')
	headingChordMods = ModCtrl | ModAlt
)

// HoldMods implements ModsFollower: a press with Ctrl held opens the link it
// lands on.
func (e *BlockEditor) HoldMods(mods Mods) { e.held = mods }

// PressAt implements PressAter: the caret goes where the press landed,
// a press on a picture or a thing selects it, and one on a link with Ctrl held
// opens it.
func (e *BlockEditor) PressAt(p Point) {
	if e.pressHandle(p) {
		return
	}
	at := e.posAt(p)
	if e.held&ModCtrl != 0 && e.openLinkAt(at) {
		return
	}
	if e.object(at.Block) {
		if o, ok := e.places[at.Block].row.body.(*objectBody); ok && o.drawn().Contains(p.X, p.Y) {
			if c, ok := o.thing.(*contentsList); ok {
				if h, ok := c.headingAt(p); ok {
					e.Reveal(richtext.Pos{Block: h.Block})
					return
				}
			}
			e.selectObject(at.Block)
			return
		}
	}
	e.CaretTo(p)
}

// openLinkAt opens the link at is in, false where it is in none or nothing
// opens links.
func (e *BlockEditor) openLinkAt(at richtext.Pos) bool {
	l, _, _, ok := e.doc.LinkAt(at)
	if !ok || e.OnOpenLink == nil {
		return false
	}
	e.OnOpenLink(l)
	return true
}

// PressEnd implements PressEnder: the bar opens over what the press selected.
func (e *BlockEditor) PressEnd() {
	if e.handles.pressed != noHandle {
		e.releaseHandle()
		return
	}
	e.openBar()
}

// CaretTo puts the caret at the place nearest p, nothing selected.
func (e *BlockEditor) CaretTo(p Point) {
	at := e.posAt(p)
	e.hasPref = false
	e.moveTo(at, at)
}

// selectObject selects the picture or the thing block i is.
func (e *BlockEditor) selectObject(i int) {
	e.hasPref = false
	e.moveTo(richtext.Pos{Block: i, Offset: 1}, richtext.Pos{Block: i})
}

// DragMove implements DragMover: the selection runs to the pointer.
func (e *BlockEditor) DragMove(p Point) {
	if e.handles.pressed != noHandle {
		e.dragHandle(p)
		return
	}
	e.hasPref = false
	e.moveTo(e.posAt(p), e.anchor)
}

// DoubleClickAt implements DoubleClicker: the word under the pointer is
// selected.
func (e *BlockEditor) DoubleClickAt(p Point) {
	if e.handles.pressed != noHandle {
		return
	}
	at := e.posAt(p)
	if len(e.runes(at.Block)) == 0 {
		e.moveTo(at, at)
		return
	}
	start, end := e.wordAt(at)
	e.moveTo(end, start)
	e.openBar()
}

// wordAt is the word, or the run between words, the rune after at is in.
func (e *BlockEditor) wordAt(at richtext.Pos) (start, end richtext.Pos) {
	rs := e.runes(at.Block)
	from, to := text.WordRun(rs, min(at.Offset, len(rs)-1))
	return richtext.Pos{Block: at.Block, Offset: from}, richtext.Pos{Block: at.Block, Offset: to}
}

// toggleDone marks the task at p done, or takes the mark off.
func (e *BlockEditor) toggleDone(p *blockPlace) {
	i := slices.Index(e.places, p)
	if !e.editable() {
		e.refill(i)
		return
	}
	e.clearPreedit()
	e.restyle(e.doc.ToggleDone(i))
}

// InsertRune implements RuneHandler: typed runes coalesce into one
// step of the history, as a text area's do. In an editor of Markdown a rune
// that completes some formats it, as a step of its own.
func (e *BlockEditor) InsertRune(r rune) {
	if !e.editable() || e.whole {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	before := e.state()
	d, at := e.doc.InsertText(start, end, string(r), e.typingStyle())
	typing := e.typing
	e.apply(blockState{doc: d, rev: e.nextRev(), caret: at, anchor: at})
	e.typing = typing
	e.hist.recordTyping(stateEdit[blockState]{before: before, after: e.state()}, r, typedAt(e))
	if e.markdown {
		if t, ok := e.doc.TypedAt(e.caret); ok {
			e.format(t)
		}
	}
	e.offerAtCaret()
}

// format lands Markdown typed as what it says.
func (e *BlockEditor) format(t richtext.Typed) {
	e.edit(t.Doc, t.At)
	style := t.Style
	e.typing = &style
}

// remove deletes from start to end as one step of the history; where
// that leaves the document as it was, a line joined onto a picture, the
// caret only moves across the range.
func (e *BlockEditor) remove(start, end richtext.Pos) {
	if !e.editable() || start == end {
		return
	}
	d, at := e.doc.Delete(start, end)
	if d.Equal(e.doc) {
		if e.caret == start {
			at = end
		}
		e.moveTo(at, at)
		return
	}
	e.edit(d, at)
}

// Delete deletes the selection.
func (e *BlockEditor) Delete() {
	e.clearPreedit()
	e.remove(e.Selection())
}

func (e *BlockEditor) selectionActive() bool { return e.caret != e.anchor }

func (e *BlockEditor) hasTextContent() bool { return e.doc.Len() > 1 || e.doc.Block(0).Len() > 0 }

// before is the place one cluster, or with word one word, before p,
// across a block's start.
func (e *BlockEditor) before(p richtext.Pos, word bool) richtext.Pos {
	if p.Offset == 0 {
		if p.Block == 0 {
			return p
		}
		above := e.shownFrom(p.Block-1, -1)
		return richtext.Pos{Block: above, Offset: len(e.runes(above))}
	}
	rs := e.runes(p.Block)
	if word {
		return richtext.Pos{Block: p.Block, Offset: text.WordStart(rs, p.Offset)}
	}
	return richtext.Pos{Block: p.Block, Offset: text.PrevCluster(rs, p.Offset)}
}

// after is the place one cluster, or with word one word, after p,
// across a block's end.
func (e *BlockEditor) after(p richtext.Pos, word bool) richtext.Pos {
	rs := e.runes(p.Block)
	if p.Offset >= len(rs) {
		if p.Block+1 >= len(e.places) {
			return p
		}
		if below := e.shownFrom(p.Block+1, 1); !e.places[below].hidden {
			return richtext.Pos{Block: below}
		}
		return p
	}
	if word {
		return richtext.Pos{Block: p.Block, Offset: text.WordEnd(rs, p.Offset)}
	}
	return richtext.Pos{Block: p.Block, Offset: text.NextCluster(rs, p.Offset)}
}

// vertical is the place a row up (dir -1) or down (dir 1) from the
// caret, at the x vertical motion keeps to.
func (e *BlockEditor) vertical(dir int) richtext.Pos {
	x, _, _, ok := e.caretShown()
	if !ok {
		return e.caret
	}
	if !e.hasPref {
		e.prefX, e.hasPref = x, true
	}
	i := e.caret.Block
	if to, ok := e.places[i].row.body.next(e.caret.Offset, dir, e.prefX); ok {
		return e.snap(richtext.Pos{Block: i, Offset: to})
	}
	if i += dir; i >= 0 && i < len(e.places) {
		if i = e.shownFrom(i, dir); e.places[i].hidden {
			return e.caret
		}
	}
	switch {
	case i < 0:
		return richtext.Pos{}
	case i >= len(e.places):
		return e.doc.End()
	}
	r := e.places[i].row
	if r == nil {
		return richtext.Pos{Block: i}
	}
	w, ok := r.body.widget().(Boundser)
	if !ok {
		return richtext.Pos{Block: i}
	}
	return e.snap(richtext.Pos{Block: i, Offset: r.body.runeAt(edgeOf(w, dir, e.prefX))})
}

// rowSpan is where the row the caret stands on starts and ends.
func (e *BlockEditor) rowSpan() (start, end richtext.Pos) {
	from, to := 0, len(e.runes(e.caret.Block))
	if r := e.places[e.caret.Block].row; r != nil {
		from, to = r.body.rowSpan(e.caret.Offset)
	}
	return richtext.Pos{Block: e.caret.Block, Offset: from}, richtext.Pos{Block: e.caret.Block, Offset: to}
}

// step moves the caret to p, the anchor along with shift.
func (e *BlockEditor) step(p richtext.Pos, shift bool) {
	keep := e.prefX
	pref := e.hasPref
	anchor := p
	if shift {
		anchor = e.anchor
	}
	e.moveTo(p, anchor)
	e.prefX, e.hasPref = keep, pref
}

// TakeKey implements KeyTaker: the keys of what a mark typed offers, and the
// chords that format.
func (e *BlockEditor) TakeKey(sym xkb.Keysym, mods Mods) bool {
	if !e.editable() {
		return false
	}
	mods, folded := accelHeld(mods), AccelKeysym(sym)
	if mods == 0 && e.offerKey(sym) || e.pickedKey(sym, mods) {
		return true
	}
	for _, c := range markChords {
		if c.sym == folded && c.mods == mods {
			e.ToggleMarks(c.mark)
			return true
		}
	}
	a, _ := KeyActionForSym(sym)
	switch {
	case folded == linkChord && mods == ModCtrl && e.OnAskLink != nil:
		e.OnAskLink()
		return true
	case a == KeyEnter && mods == ModCtrl && e.doc.Block(e.caret.Block).Kind == richtext.Task:
		e.clearPreedit()
		e.restyle(e.doc.ToggleDone(e.caret.Block))
		return true
	case a == KeyEnter && mods == ModCtrl && e.doc.Block(e.caret.Block).Kind == richtext.Fold:
		e.toggleFold(e.caret.Block)
		return true
	case mods == headingChordMods && folded == '0':
		e.setKind(richtext.Paragraph)
		return true
	case mods == headingChordMods && folded > '0' && folded <= '0'+xkb.Keysym(richtext.HeadingLevels):
		e.setKind(richtext.HeadingOf(int(folded - '0')))
		return true
	}
	return false
}

// TrapTab implements TabTrapper: Tab takes what a mark typed offers, or does
// what it does in the block the caret is in.
func (e *BlockEditor) TrapTab(dir FocusDirection) bool {
	if !e.editable() {
		return false
	}
	if e.offer.open() && dir == FocusForward {
		e.offer.list.pick()
		return true
	}
	return e.tab(dir == FocusBackward)
}

// tab moves the items the selection touches deeper, or with back out, goes to
// the next cell of a table, or the one before, and in code types one. It is
// false in text of none of these, whose Tab moves the focus.
func (e *BlockEditor) tab(back bool) bool {
	e.clearPreedit()
	start, end := e.Selection()
	b := e.doc.Block(start.Block)
	switch {
	case b.Kind == richtext.Table && start.Block == end.Block:
		e.tabCell(b, back)
	case formOf(b) == formCode && start.Block == end.Block:
		if back {
			return false
		}
		e.InsertRune('\t')
	case b.Kind.Holds() || b.Depth > 0:
		shift := e.doc.Indent
		if back {
			shift = e.doc.Unindent
		}
		if d, ok := shift(start, end); ok {
			e.restyle(d)
		}
	default:
		return false
	}
	return true
}

// tabCell goes to the cell after the caret's, a new row's past the last, or to
// the one before it.
func (e *BlockEditor) tabCell(b richtext.Block, back bool) {
	cells, at := b.Cells(), b.CellAt(e.caret.Offset)
	i := at.Row*len(b.Columns) + at.Column + 1
	if back {
		i -= 2
	}
	switch {
	case i < 0:
		return
	case i >= len(cells):
		if d, p, ok := e.doc.InsertRow(e.caret); ok {
			e.edit(d, p)
		}
		return
	}
	e.moveTo(richtext.Pos{Block: e.caret.Block, Offset: cells[i].To}, richtext.Pos{Block: e.caret.Block, Offset: cells[i].From})
}

// enter breaks the block at the selection: a line of Markdown that is a whole
// block formats, and in a table the caret goes to the cell below, or past the
// last row to a paragraph under the table.
func (e *BlockEditor) enter(start, end richtext.Pos) {
	if !e.editable() {
		return
	}
	if start.Block == end.Block && e.doc.Block(start.Block).Kind == richtext.Table {
		b := e.doc.Block(start.Block)
		at := b.CellAt(start.Offset)
		if at.Row+1 < b.Rows() {
			to := b.Cells()[(at.Row+1)*len(b.Columns)+at.Column]
			p := richtext.Pos{Block: start.Block, Offset: to.To}
			e.moveTo(p, p)
			return
		}
		d, p := e.doc.Below(start.Block)
		e.edit(d, p)
		return
	}
	if at, ok := e.underTitle(start); ok && start == end {
		e.moveTo(at, at)
		return
	}
	if start == end && e.markdown {
		if t, ok := e.doc.TypedLine(start); ok {
			e.format(t)
			return
		}
	}
	d, at := e.doc.Break(start, end, e.typingStyle())
	e.edit(d, at)
}

// KeyAction implements KeyActionHandler: the editing and motion keys,
// ctrl making the arrows and deletions word-wise and Home and End go to
// the document's ends, and shift breaking the line on Enter, not the block.
func (e *BlockEditor) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(e) {
		return
	}
	if a == KeyBackspace && mods&(ModCtrl|ModAlt) == 0 && e.comp.on() {
		if len(e.comp.text) <= 1 {
			e.clearPreedit()
			return
		}
		e.comp.text = e.comp.text[:len(e.comp.text)-1]
		e.peCur = min(e.peCur, len(e.comp.text))
		e.showPreedit()
		return
	}
	if !e.editable() && (a == KeyBackspace || a == KeyDelete || a == KeyEnter) {
		return
	}
	e.clearPreedit()
	shift, ctrl := mods&ModShift != 0, mods&ModCtrl != 0
	word := ctrl || mods&ModAlt != 0
	start, end := e.Selection()
	if a != KeyUp && a != KeyDown {
		e.hasPref = false
	}
	switch a {
	case KeyBackspace:
		switch {
		case start != end:
			e.remove(start, end)
		case start.Offset == 0 && e.outdent(start):
		case start.Offset == 0 && start.Block > 0 && e.object(start.Block-1):
			e.selectObject(start.Block - 1)
		default:
			if from := e.before(start, word); !e.opensInstead(from, start) {
				e.remove(from, start)
			}
		}
		e.offerAtCaret()
	case KeyDelete:
		switch {
		case start != end:
			e.remove(start, end)
		case start.Offset == len(e.runes(start.Block)) && start.Block+1 < len(e.places) && e.object(start.Block+1):
			e.selectObject(start.Block + 1)
		default:
			if to := e.after(start, word); !e.opensInstead(start, to) {
				e.remove(start, to)
			}
		}
	case KeyLeft:
		if start != end && !shift {
			e.step(start, false)
			return
		}
		e.step(e.before(e.caret, word), shift)
	case KeyRight:
		if start != end && !shift {
			e.step(end, false)
			return
		}
		e.step(e.after(e.caret, word), shift)
	case KeyUp:
		e.step(e.vertical(-1), shift)
	case KeyDown:
		e.step(e.vertical(1), shift)
	case KeyHome:
		to, _ := e.rowSpan()
		if ctrl {
			to = richtext.Pos{}
		}
		e.step(to, shift)
	case KeyEnd:
		_, to := e.rowSpan()
		if ctrl {
			to = e.doc.End()
		}
		e.step(to, shift)
	case KeyEnter:
		if shift && formOf(e.doc.Block(start.Block)) == formText {
			e.Insert(string(richtext.LineBreak))
			return
		}
		e.enter(start, end)
	}
}

// IMEPreedit implements IMEClient: the composing text shows at the
// caret, in place of the selection.
func (e *BlockEditor) IMEPreedit(s string, cursorBegin, cursorEnd int) {
	if s == "" {
		e.clearPreedit()
		return
	}
	if !e.editable() {
		return
	}
	if start, end := e.Selection(); start != end {
		e.remove(start, end)
	}
	e.comp, e.peCur = composing{text: []rune(s)}, imePreeditCaret(s, cursorBegin, cursorEnd)
	e.showPreedit()
	e.Invalidate()
}

// imeBlocks is how many blocks either side of the caret an input method reads
// at most: it asks for a few words around it, whatever the document holds.
const imeBlocks = 16

// near are the texts of the blocks around the caret, as the input method's
// helpers read them, and the first of them.
func (e *BlockEditor) near() (lines [][]rune, first int) {
	first = max(e.caret.Block-imeBlocks, 0)
	for i := first; i < min(e.caret.Block+imeBlocks+1, len(e.places)); i++ {
		lines = append(lines, e.runes(i))
	}
	return lines, first
}

// IMEDelete implements IMEClient.
func (e *BlockEditor) IMEDelete(before, after int) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	lines, first := e.near()
	at := pos{line: e.caret.Block - first, col: e.caret.Offset}
	place := func(p pos) richtext.Pos { return richtext.Pos{Block: first + p.line, Offset: p.col} }
	e.remove(place(imeSpan(lines, at, before, imePrev)), place(imeSpan(lines, at, after, imeNext)))
}

// IMECommit implements IMEClient.
func (e *BlockEditor) IMECommit(s string) {
	e.clearPreedit()
	if s != "" {
		e.Insert(s)
		e.offerAtCaret()
	}
}

// IMERevision implements IMETracker.
func (e *BlockEditor) IMERevision() IMERevision {
	return IMERevision{text: e.rev, cursor: pos{line: e.caret.Block, col: e.caret.Offset}, anchor: pos{line: e.anchor.Block, col: e.anchor.Offset}}
}

// IMESurrounding implements IMETracker.
func (e *BlockEditor) IMESurrounding(limit int) (string, int, int) {
	lines, first := e.near()
	anchor := pos{line: e.anchor.Block - first, col: e.anchor.Offset}
	switch {
	case anchor.line < 0:
		anchor = pos{}
	case anchor.line >= len(lines):
		anchor = pos{line: len(lines) - 1, col: len(lines[len(lines)-1])}
	}
	return imeWindow(lines, pos{line: e.caret.Block - first, col: e.caret.Offset}, anchor, limit)
}

// IMECursorRect implements IMETracker.
func (e *BlockEditor) IMECursorRect() render.Rect {
	x, top, h, _ := e.caretShown()
	return render.Rect{X: x, Y: top, W: atScale(blockRuleMin), H: h}
}

// IMEContent implements IMETracker.
func (e *BlockEditor) IMEContent() IMEContent { return IMEContentMultiline }
