package widget

import (
	"math"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/internal/style"
)

// diffRow is a row of a diff: a line of the old text, of the new one, or
// of both. In one that changed the versions differ.
type diffRow struct {
	old, new int
	changed  bool
}

// stacked is the line a row with the versions stacked shows.
func (r diffRow) stacked() DiffLine {
	if r.new == diff.Alone {
		return DiffLine{DiffOld, r.old}
	}
	return DiffLine{DiffNew, r.new}
}

// diffLines is a run of lines of a DiffView: a hunk, or the unchanged
// lines between two.
type diffLines struct {
	node
	view *DiffView
	hunk diff.Hunk
	// change is the number of the hunk's first change.
	change int
	folded *Revealer
	// layouts are the rows, stacked and side by side, once asked for.
	layouts [2][]diffRow
	split   bool
	// at is the row the keyboard is on.
	at    int
	press struct {
		unit   selectUnit
		line   DiffLine
		number bool
		moved  bool
	}
	hovered bool
	// overNumber is whether the pointer rests on a number to press.
	overNumber bool

	// spanFace is schemeFace, held so that a paint makes no closure.
	spanFace func(SchemeStyle) render.Font
	// inkFor is legibleInk, held for the same.
	inkFor func(render.Color) render.Color
	// ground is what the row being painted has behind its text.
	ground render.Color
	parts  [2]diffPart
	sel    *TextSelection
}

// diffPart is the node a changed line of a side takes its colors from,
// and the one under it for its changed words.
type diffPart struct{ line, word *stylePart }

func newDiffLines(v *DiffView, h diff.Hunk, change int) *diffLines {
	b := &diffLines{view: v, hunk: h, change: change}
	b.self, b.spanFace, b.inkFor = b, b.schemeFace, b.legibleInk
	for side, name := range [2]string{DiffOld: "removed", DiffNew: "added"} {
		part := diffPart{line: &stylePart{}, word: &stylePart{}}
		part.line.SetElement(name)
		part.word.SetElement("mark")
		setParents(b, part.line)
		setParents(part.line, part.word)
		b.parts[side] = part
	}
	b.sel = NewTextSelection(b)
	b.SetOnPointer(func(e PointerEvent) bool {
		b.press.unit = selectUnit((e.Clicks - 1) % (int(selectLines) + 1)) //nolint:gosec // one of three
		return false
	})
	return b
}

func (b *diffLines) elementName() (Widget, string) { return b, "lines" }

func (b *diffLines) appendStyleKids(buf []Widget) []Widget {
	return append(buf, b.parts[DiffOld].line, b.parts[DiffNew].line, b.sel)
}

// Role implements Roleer: read-only text of many lines.
func (b *diffLines) Role() Role { return RoleTextArea }

func (b *diffLines) a11yContent(st A11yState) A11yState {
	var s strings.Builder
	st.Multiline = true
	for n, row := range b.stacked() {
		if n > 0 {
			s.WriteByte('\n')
		}
		if n == b.at {
			st.Caret = len([]rune(s.String()))
		}
		line := row.stacked()
		if row.changed {
			s.WriteString(diffMarks[line.Side])
			s.WriteByte(' ')
		}
		s.WriteString(b.view.text.side[line.Side].cut(line.Line, 0, -1))
	}
	st.Text = s.String()
	return st
}

// rows are the rows as they are laid out.
func (b *diffLines) rows() []diffRow {
	if b.split {
		return b.beside()
	}
	return b.stacked()
}

func (b *diffLines) stacked() []diffRow {
	return b.layout(&b.layouts[0], func(rows []diffRow, _ int, c diff.Change) []diffRow {
		for i := c.Old.From; i < c.Old.To; i++ {
			rows = append(rows, diffRow{old: i, new: diff.Alone, changed: true})
		}
		for i := c.New.From; i < c.New.To; i++ {
			rows = append(rows, diffRow{old: diff.Alone, new: i, changed: true})
		}
		return rows
	})
}

func (b *diffLines) beside() []diffRow {
	return b.layout(&b.layouts[1], func(rows []diffRow, n int, _ diff.Change) []diffRow {
		for _, p := range b.view.text.pairs[n] {
			rows = append(rows, diffRow{old: p.Old, new: p.New, changed: true})
		}
		return rows
	})
}

func (b *diffLines) layout(held *[]diffRow, add func(rows []diffRow, n int, c diff.Change) []diffRow) []diffRow {
	if *held != nil {
		return *held
	}
	h := b.hunk
	rows := make([]diffRow, 0, max(h.Old.Len(), h.New.Len()))
	old, now := h.Old.From, h.New.From
	same := func(to int) {
		for ; old < to; old, now = old+1, now+1 {
			rows = append(rows, diffRow{old: old, new: now})
		}
	}
	for i, c := range h.Changes {
		same(c.Old.From)
		rows = add(rows, b.change+i, c)
		old, now = c.Old.To, c.New.To
	}
	same(h.Old.To)
	*held = rows
	return rows
}

// lineAt is the line row shows of side, or, with the versions stacked,
// the one it shows; false for none.
func (b *diffLines) lineAt(row diffRow, side DiffSide) (DiffLine, bool) {
	if !b.split {
		return row.stacked(), true
	}
	at := DiffLine{side, row.new}
	if side == DiffOld {
		at.Line = row.old
	}
	return at, at.Line != diff.Alone
}

func (b *diffLines) px() float64 { return fontPx(b.style(b), b.view.face.Px) }

func (b *diffLines) faceAt(weight int) render.Font {
	return monoFace(b.view.face.Font, b.style(b), weight, b.px())
}

func (b *diffLines) schemeFace(st SchemeStyle) render.Font {
	if st.Bold {
		return b.faceAt(weightBold)
	}
	return b.faceAt(0)
}

// legibleInk is ink as it can be read in the row being painted, over the
// strongest tint of its text.
func (b *diffLines) legibleInk(ink render.Color) render.Color { return b.view.inks.on(ink, b.ground) }

func (b *diffLines) lineHeight() int { return b.faceAt(0).ShapeRune('0', b.px()).LineHeight() }

func (b *diffLines) columnWidth() float64 { return b.faceAt(0).ShapeRune('0', b.px()).Advance() }

// splits reports whether the versions stand side by side in width.
func (b *diffLines) splits(width int) bool {
	return b.view.config.SideBySide && float64(width) >= diffSplitColumns*b.columnWidth()
}

// Measure asks for no width and for every row's height.
func (b *diffLines) Measure(axis Axis, forSize int) Sizes {
	if s, ok := b.measureHit(axis, forSize); ok {
		return s
	}
	v := b.style(b)
	return b.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, inner int) Sizes {
		if axis == Row {
			return Sizes{}
		}
		rows := b.stacked
		if inner != Unknown && b.splits(inner) {
			rows = b.beside
		}
		return FixedSizes(len(rows()) * b.lineHeight())
	}))
}

// Arrange records the block's rect and whether its width sets the
// versions side by side.
func (b *diffLines) Arrange(r render.Rect) {
	border, _ := boxRects(boxOf(b.style(b), render.Insets{}), r)
	b.node.Arrange(border)
	if split := b.splits(b.content().W); split != b.split {
		b.split = split
		b.at = min(b.at, max(len(b.rows())-1, 0))
		b.view.selection.on = false
	}
	b.view.pan.x = min(b.view.pan.x, b.panMax())
}

func (b *diffLines) content() render.Rect {
	box := boxOf(b.style(b), render.Insets{})
	return box.padding.Shrink(box.border.Shrink(b.bounds))
}

// diffPane is where a block shows lines: one across it, or one for each
// side. Its first gutter columns hold the numbers and the mark.
type diffPane struct {
	side    DiffSide
	at      render.Rect
	numbers int
	gutter  int
	text    render.Rect
}

// numberWidth is the width of a column of line numbers.
func (b *diffLines) numberWidth() int {
	t, digits := b.view.text, 0
	for n := max(t.above[DiffOld]+len(t.diff.Old), t.above[DiffNew]+len(t.diff.New), 10); n > 0; n /= 10 {
		digits++
	}
	return int(math.Ceil(float64(digits)*b.columnWidth())) + 2*atScale(gutterPad)
}

// diffTextPad is the space between the gutter and the text, at scale 1.
const diffTextPad = 2 * gutterPad

// markColumns is the room for the mark of a changed line.
const markColumns = 2

func (b *diffLines) panes() (panes [2]diffPane, n int) {
	box := b.content()
	number, mark := b.numberWidth(), int(math.Ceil(markColumns*b.columnWidth()))
	pane := func(side DiffSide, at render.Rect, numbers int) diffPane {
		if b.view.config.Unnumbered {
			numbers = 0
		}
		gutter := numbers*number + mark
		text := gutter + atScale(diffTextPad)
		return diffPane{side: side, at: at, numbers: numbers, gutter: gutter, text: render.Rect{X: at.X + text, Y: at.Y, W: max(at.W-text, 0), H: at.H}}
	}
	if !b.split {
		return [2]diffPane{pane(DiffNew, box, 2)}, 1
	}
	half := box.W / 2
	return [2]diffPane{
		pane(DiffOld, render.Rect{X: box.X, Y: box.Y, W: half, H: box.H}, 1),
		pane(DiffNew, render.Rect{X: box.X + half, Y: box.Y, W: box.W - half, H: box.H}, 1),
	}, 2
}

func (b *diffLines) paneAt(p Point) diffPane {
	panes, n := b.panes()
	if n == 2 && p.X >= panes[1].at.X {
		return panes[1]
	}
	return panes[0]
}

func (b *diffLines) panMax() int {
	panes, _ := b.panes()
	t := b.view.text
	widest := float64(max(t.side[DiffOld].Columns(), t.side[DiffNew].Columns())) * b.columnWidth()
	return max(0, int(math.Ceil(widest))-panes[0].text.W)
}

func (b *diffLines) rowAt(y int) int {
	return min(max((y-b.content().Y)/max(b.lineHeight(), 1), 0), max(len(b.rows())-1, 0))
}

// placeAt is the place of the selection's side nearest p; the block is
// number i.
func (b *diffLines) placeAt(i int, p Point) diffPlace {
	at := diffPlace{block: i, row: b.rowAt(p.Y)}
	rows := b.rows()
	if len(rows) == 0 {
		return at
	}
	line, ok := b.lineAt(rows[at.row], b.view.selection.side)
	if !ok {
		return at
	}
	panes, n := b.panes()
	pane := panes[0]
	if n == 2 && b.view.selection.side == DiffNew {
		pane = panes[1]
	}
	h := b.shaped(line)
	at.column = caretIn(h.shaped, float64(pane.text.X-b.view.pan.x), p.X)
	return at
}

func (b *diffLines) shaped(l DiffLine) *heldLine {
	return b.view.cursor[l.Side].line(l.Line, TextFace{Font: b.faceAt(0), Px: b.px()})
}

// diffMarks are what stands before a changed line, beside its color.
var diffMarks = [2]string{DiffOld: "−", DiffNew: "+"}

// How strongly the color of a side tints its lines, the numbers beside
// them and the words that changed, and how strongly the text's color
// tints the room where a version has no line.
const (
	diffLineAlpha   = 0.13
	diffNumberAlpha = 0.22
	diffWordAlpha   = 0.34
	diffEmptyAlpha  = 0.04
)

// sideColors are what the changed lines of a side are painted with.
type sideColors struct{ mark, line, number, word render.Color }

func (b *diffLines) colorsOf(side DiffSide) sideColors {
	own := Current().SuccessColor()
	if side == DiffOld {
		own = Current().DestructiveColor()
	}
	part := b.parts[side]
	line, word := part.line.style(part.line), part.word.style(part.word)
	if line.Declares(style.PropColor) {
		own = line.Color
	}
	return sideColors{
		mark:   own,
		line:   pickc(0, line, style.PropBackgroundColor, scaleAlpha(own, diffLineAlpha)),
		number: scaleAlpha(own, diffNumberAlpha),
		word:   pickc(0, word, style.PropBackgroundColor, scaleAlpha(own, diffWordAlpha)),
	}
}

// Paint draws the rows the clip reaches.
func (b *diffLines) Paint(cv *render.Canvas) {
	v := b.style(b)
	if bg := pickc(0, v, style.PropBackgroundColor, 0); bg != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, b.bounds, radiusOr(v, 0), borderOf(v), bg)
	}
	box, lineH := b.content(), b.lineHeight()
	prev := cv.PushClip(box)
	defer cv.PopClip(prev)
	shown := cv.UnmapRect(cv.Clip()).Intersect(box)
	if lineH <= 0 || shown.Empty() {
		return
	}
	p := diffPainter{b: b, lineH: lineH, colors: [2]sideColors{b.colorsOf(DiffOld), b.colorsOf(DiffNew)}, ink: textInk(0, v)}
	if st, ok := b.view.scheme["text"]; ok && st.Color != 0 {
		p.ink = st.Color
	}
	p.ground = pickc(0, v, style.PropBackgroundColor, 0)
	if p.ground == 0 {
		p.ground = Current().Bg
	}
	p.number = scaleAlpha(p.ink, diffNumberInk)
	p.from, p.to, p.selects = b.view.selected()
	p.fill, p.over = b.sel.Colors()
	panes, n := b.panes()
	rows := b.rows()
	last := min((shown.Y+shown.H-1-box.Y)/lineH, len(rows)-1)
	for i := (shown.Y - box.Y) / lineH; i <= last; i++ {
		for _, pane := range panes[:n] {
			p.row(cv, pane, i, rows[i])
		}
	}
	if b.focused {
		bar := lengths().Px(caretLineW)
		cv.FillRect(render.Rect{X: box.X, Y: box.Y + b.at*lineH, W: bar, H: lineH}, Current().Accent)
	}
	if b.hovered {
		for _, pane := range panes[:n] {
			b.view.pan.paintBar(cv, pane.text, b.panMax(), p.ink)
		}
	}
}

// diffNumberInk is how strongly line numbers show the text's color.
const diffNumberInk = 0.55

type diffPainter struct {
	b           *diffLines
	lineH       int
	colors      [2]sideColors
	ink, number render.Color
	ground      render.Color
	from, to    diffPlace
	selects     bool
	fill, over  render.Color
}

func (p *diffPainter) row(cv *render.Canvas, pane diffPane, i int, row diffRow) {
	b, v := p.b, p.b.view
	at := render.Rect{X: pane.at.X, Y: pane.at.Y + i*p.lineH, W: pane.at.W, H: p.lineH}
	line, ok := b.lineAt(row, pane.side)
	if !ok {
		cv.FillRect(at, scaleAlpha(p.ink, diffEmptyAlpha))
		return
	}
	h := b.shaped(line)
	baseline := at.Y + h.baseline(p.lineH)
	number, mark := p.number, p.colors[line.Side]
	if row.changed {
		cv.FillRect(render.Rect{X: at.X, Y: at.Y, W: pane.gutter, H: at.H}, mark.number)
		cv.FillRect(render.Rect{X: at.X + pane.gutter, Y: at.Y, W: at.W - pane.gutter, H: at.H}, mark.line)
		number = p.ink
	}
	p.numbers(cv, pane, row, line, baseline, number)
	if row.changed {
		sh := b.faceAt(weightBold).Shape(diffMarks[line.Side], b.px())
		sh.Draw(cv, pane.at.X+pane.gutter-int(math.Round(float64(markColumns*b.columnWidth()/2)+float64(sh.Advance()/2))), baseline, b.view.inks.on(mark.mark, flattened(mark.number, p.ground)))
	}

	prev := cv.PushClip(render.Rect{X: pane.text.X, Y: at.Y, W: pane.text.W, H: at.H})
	defer cv.PopClip(prev)
	start := Point{X: pane.text.X - v.pan.x, Y: at.Y}
	if mate := v.text.mates[line.Side][line.Line]; row.changed && mate != diff.Alone {
		pair := diff.Pair{Old: line.Line, New: mate}
		if line.Side == DiffNew {
			pair = diff.Pair{Old: mate, New: line.Line}
		}
		for _, w := range v.changedWords(pair)[line.Side] {
			cv.FillRect(h.band(w.From, w.To, start, p.lineH), mark.word)
		}
	}
	b.ground = p.ground
	if row.changed {
		b.ground = flattened(mark.word, flattened(mark.line, p.ground))
	}
	band := h.band(0, 0, start, p.lineH)
	if lo, hi := p.selected(line, i, len(h.runes)); lo < hi {
		band = h.band(lo, hi, start, p.lineH)
		cv.FillRect(band, p.fill)
	}
	text := spanRow{
		line: h.runes, to: len(h.runes), spans: h.spans, scheme: v.scheme,
		shaped: h.shaped, x: start.X, baseline: baseline, color: p.ink,
		fade: b.inkFor, face: b.spanFace, px: b.px(),
	}
	text.draw(cv)
	if p.over != 0 && !band.Empty() {
		clip := cv.PushClip(band)
		selected := p.over
		text.color, text.fade = selected, func(render.Color) render.Color { return selected }
		text.draw(cv)
		cv.PopClip(clip)
	}
}

// numbers draws the line's number in each version, in columns of their
// own where the versions are stacked.
func (p *diffPainter) numbers(cv *render.Canvas, pane diffPane, row diffRow, line DiffLine, baseline int, ink render.Color) {
	b := p.b
	width := b.numberWidth()
	put := func(column int, side DiffSide, n int) {
		if n == diff.Alone {
			return
		}
		digits := b.view.digits[:0]
		for d := b.view.text.above[side] + n + 1; d > 0; d /= 10 {
			digits = append(digits, rune('0'+d%10))
		}
		slices.Reverse(digits)
		b.view.digits = digits
		sh := b.faceAt(0).ShapeRunes(digits, b.px())
		sh.Draw(cv, pane.at.X+(column+1)*width-atScale(gutterPad)-int(math.Round(sh.Advance())), baseline, ink)
	}
	switch pane.numbers {
	case 1:
		put(0, line.Side, line.Line)
	case 2:
		put(0, DiffOld, row.old)
		put(1, DiffNew, row.new)
	}
}

// selected are the runes selected of the line in row i, n runes long.
func (p *diffPainter) selected(line DiffLine, i, n int) (from, to int) {
	b := p.b
	if !p.selects || b.split && line.Side != b.view.selection.side {
		return 0, 0
	}
	row := diffPlace{block: b.index(), row: i}
	first, last := p.from, p.to
	first.column, last.column = 0, 0
	if row.before(first) || last.before(row) {
		return 0, 0
	}
	to = n
	if row == first {
		from = p.from.column
	}
	if row == last {
		to = p.to.column
	}
	return from, to
}

func (b *diffLines) index() int {
	for i, k := range b.view.blocks {
		if k == b {
			return i
		}
	}
	return -1
}

// HitTest makes the block the leaf the pointer lands on.
func (b *diffLines) HitTest(p Point) Widget { return b.HitLeaf(b, p) }

// HoverMove implements HoverMover.
func (b *diffLines) HoverMove(p Point) { _, b.overNumber = b.onNumber(p) }

// CursorName is the caret over the text, and the hand over a number whose
// press does something.
func (b *diffLines) CursorName() string {
	if b.overNumber {
		return xcursor.ShapePointer
	}
	return cursorText
}

// onNumber is the line whose number is under p, false where a press on it
// does nothing.
func (b *diffLines) onNumber(p Point) (DiffLine, bool) {
	rows := b.rows()
	if b.view.config.OnLine == nil || len(rows) == 0 || p.X >= b.paneAt(p).text.X {
		return DiffLine{}, false
	}
	return b.lineAt(rows[b.rowAt(p.Y)], b.paneAt(p).side)
}

// PressAt implements PressAter.
func (b *diffLines) PressAt(p Point) {
	b.at = b.rowAt(p.Y)
	b.press.moved = false
	b.press.line, b.press.number = b.onNumber(p)
	if b.press.number {
		b.Invalidate()
		return
	}
	b.view.press(p, b.paneAt(p).side, b.press.unit)
	b.Invalidate()
}

// DragMove implements DragMover.
func (b *diffLines) DragMove(p Point) {
	if !b.press.number {
		b.view.drag(b, p)
	}
}

// PressEnd implements PressEnder.
func (b *diffLines) PressEnd() { b.view.release() }

// ClickAt implements Clicker: a press on a number.
func (b *diffLines) ClickAt(p Point) {
	if line, ok := b.onNumber(p); ok && b.press.number && line == b.press.line {
		b.view.config.OnLine(line)
	}
}

// SelectedText implements SelectedTexter: the view's selection.
func (b *diffLines) SelectedText() (string, bool) { return b.view.SelectedText() }

// SelectAll implements SelectAller.
func (b *diffLines) SelectAll() { b.view.SelectAll() }

// KeyAction implements KeyActionHandler: the arrows walk the lines and
// pan them, and Return is a press on the line's number.
func (b *diffLines) KeyAction(a KeyAction, _ Mods) {
	page := 1
	if s := nearestScroll(b); s != nil {
		page = max(s.viewH/max(b.lineHeight(), 1)-1, 1)
	}
	switch a {
	case KeyUp:
		b.walk(-1)
	case KeyDown:
		b.walk(1)
	case KeyPriorPage:
		b.walk(-page)
	case KeyNextPage:
		b.walk(page)
	case KeyHome:
		b.walk(-len(b.rows()))
	case KeyEnd:
		b.walk(len(b.rows()))
	case KeyLeft:
		b.panBy(-1)
	case KeyRight:
		b.panBy(1)
	case KeyEnter:
		rows := b.rows()
		if b.view.config.OnLine == nil || len(rows) == 0 {
			return
		}
		line, ok := b.lineAt(rows[b.at], b.view.selection.side)
		if !ok {
			line, _ = b.lineAt(rows[b.at], 1-b.view.selection.side)
		}
		b.view.config.OnLine(line)
	case KeyBackspace, KeyDelete, KeyDismiss, KeySpace, KeyContextMenu:
	}
}

func (b *diffLines) walk(by int) {
	b.at = min(max(b.at+by, 0), max(len(b.rows())-1, 0))
	b.showLine()
}

// showLine scrolls the line the keyboard is on into view.
func (b *diffLines) showLine() {
	box, h := b.content(), b.lineHeight()
	RevealRect(b, render.Rect{X: box.X, Y: box.Y + b.at*h, W: box.W, H: h})
	b.Invalidate()
}

func (b *diffLines) panBy(steps int) {
	if b.view.pan.by(steps*atScale(codePanStep), b.panMax()) {
		b.view.repaint()
	}
}

// ScrollBy implements ScrollHandler: sideways pans the lines of every
// block, up and down is for what scrolls the view.
func (b *diffLines) ScrollBy(dx, dy int) {
	b.panBy(dx)
	scrollOuter(b, dy)
}

// ScrollPixels implements PixelScroller.
func (b *diffLines) ScrollPixels(dx, dy float64) {
	if b.view.pan.pixels(dx, b.panMax()) {
		b.view.repaint()
	}
	scrollOuterPixels(b, dy)
}

// ScrollEnd implements ScrollEnder.
func (b *diffLines) ScrollEnd() { endScrollOuter(b) }

// SetHovered shows the pan bar while the pointer is over the block.
func (b *diffLines) SetHovered(on bool) {
	if b.hovered != on {
		b.hovered = on
		b.Invalidate()
	}
}
