package widget

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/transfer"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// RichEditor edits formatted text: a richtext.Doc of paragraphs, a
// heading, quoted lines and list items, its runs bold, italic,
// underlined or linked, and pictures on lines of their own. Every block
// of text lays out as a wrapped RichLabel after its list marker, and a
// picture as its pixels, which SetPictureImage hands it, scaled into the
// text's width; the editor holds the caret and the selection in
// document places, and every edit, a change of style included, is one
// step of its undo history. A picture is one rune of the text: it
// selects and deletes whole, and a press on it selects it. It reads
// paste as HTML where the clipboard offers it, else as text, and copies
// the selection as plain text.
type RichEditor struct {
	composite
	body     *Box
	rows     []*richRow
	face     TextFace
	color    render.Color
	variants VariantFunc

	doc           richtext.Doc
	rev           uint64
	revs          uint64
	caret, anchor richtext.Pos
	// images are the pixels of the pictures, by content id.
	images map[string]image.Image
	// typing is the style the next rune typed takes where it is set: a
	// mark switched on or off with nothing selected.
	typing *richtext.Style
	// prefX is the x vertical motion keeps to, while hasPref.
	prefX   int
	hasPref bool
	hist    undoStack[stateEdit[richState]]
	blink   CaretBlink
	// pe is the input method's composing text, shown at the caret with
	// its own caret peCur runes into it (-1 hidden).
	pe    []rune
	peCur int

	// OnChanged fires after the document changes, whatever changed it.
	OnChanged func()
	// OnSelectionChanged fires after the caret or the selection moved, or
	// the style typing takes there changed: what a toolbar showing the
	// style at the caret follows.
	OnSelectionChanged func()
}

// richState is the editor as one step of its history leaves it.
type richState struct {
	doc           richtext.Doc
	rev           uint64
	caret, anchor richtext.Pos
}

func (s richState) same(o richState) bool {
	return s.rev == o.rev && s.caret == o.caret && s.anchor == o.anchor
}

// richRow is one block on show: its marker and its text, or the
// picture it is, its label then hidden.
type richRow struct {
	box     *Box
	marker  *Label
	label   *RichLabel
	picture *richPicture
	block   richtext.Block
	shown   []rune
}

// richMarkerChars is how many characters wide a list marker's column
// is.
const richMarkerChars = 3

// richRuleMin is the least width of a quote's rule, a picked picture's
// ring and the caret rectangle the input method reads, at scale 1.
const richRuleMin = 2

// richHeadingScale is how much larger a heading sets than the text.
const richHeadingScale = 1.35

// NewRichEditor returns an empty editor setting its text in tf and
// color.
func NewRichEditor(tf TextFace, color render.Color) *RichEditor {
	e := &RichEditor{face: TextFace{Font: requireFace("widget.NewRichEditor", tf.Font), Px: tf.Px}, color: color, peCur: -1, images: map[string]image.Image{}}
	e.body = NewBox(Column, 0, 0)
	e.initComposite(e, e.body)
	e.boxed = true
	e.blink.Bind(e, e.repaintCaret)
	e.show(richtext.Doc{})
	return e
}

func (e *RichEditor) elementName() (Widget, string) { return e, "textview" }

// Role implements Roleer.
func (e *RichEditor) Role() Role { return RoleTextArea }

func (e *RichEditor) a11yContent(st A11yState) A11yState {
	st.Editable = IsEnabled(e)
	st.Multiline = true
	st.Text = e.Text()
	start, end := e.Selection()
	st.Caret = e.doc.Offset(e.caret)
	st.SelStart, st.SelEnd, st.HasSelection = e.doc.Offset(start), e.doc.Offset(end), start != end
	return st
}

// SetVariants sets the faces bold and italic text shape with.
func (e *RichEditor) SetVariants(v VariantFunc) {
	e.variants = v
	for _, r := range e.rows {
		r.label.SetVariants(v)
	}
}

// Document is the document being edited.
func (e *RichEditor) Document() richtext.Doc { return e.doc }

// SetDocument replaces the document, the caret at its start and the
// history empty: a document the application sets is no edit to undo.
func (e *RichEditor) SetDocument(d richtext.Doc) {
	e.pe, e.peCur = nil, -1
	e.hist.reset()
	e.apply(richState{doc: d, rev: e.nextRev()})
}

// Text is the document's text, its blocks joined by line breaks: what
// the offsets of SetCaret and Select count.
func (e *RichEditor) Text() string { return e.doc.Text() }

// SetText replaces the document with plain text, a paragraph a line.
func (e *RichEditor) SetText(s string) { e.SetDocument(richtext.FromPlain(s)) }

// Selection is the selection in document order, start equal to end
// when nothing is selected.
func (e *RichEditor) Selection() (start, end richtext.Pos) {
	return richtext.Order(e.caret, e.anchor)
}

// SetCaret implements TextSelector.
func (e *RichEditor) SetCaret(offset int) { e.Select(offset, offset) }

// Select implements TextSelector.
func (e *RichEditor) Select(start, end int) {
	e.moveTo(e.snap(e.doc.PosAt(end)), e.snap(e.doc.PosAt(start)))
}

// snap is p at the start of the grapheme cluster it falls in.
func (e *RichEditor) snap(p richtext.Pos) richtext.Pos {
	p.Offset = text.SnapCluster(e.runes(p.Block), p.Offset)
	return p
}

// runes is block i's text.
func (e *RichEditor) runes(i int) []rune { return e.rows[i].shown }

func (e *RichEditor) nextRev() uint64 {
	e.revs++
	return e.revs
}

func (e *RichEditor) state() richState {
	return richState{doc: e.doc, rev: e.rev, caret: e.caret, anchor: e.anchor}
}

// apply shows s: its document and its caret.
func (e *RichEditor) apply(s richState) {
	changed := s.rev != e.rev
	e.doc, e.rev = s.doc, s.rev
	e.show(s.doc)
	e.caret, e.anchor = s.doc.Clamp(s.caret), s.doc.Clamp(s.anchor)
	e.typing, e.hasPref = nil, false
	e.selectionMoved()
	if changed && e.OnChanged != nil {
		e.OnChanged()
	}
}

// edit lands d with the caret at caret as one step of the history.
func (e *RichEditor) edit(d richtext.Doc, caret richtext.Pos) {
	before := e.state()
	e.apply(richState{doc: d, rev: e.nextRev(), caret: caret, anchor: caret})
	e.hist.record(stateEdit[richState]{before: before, after: e.state()})
}

// restyle lands d with the caret and selection where they are.
func (e *RichEditor) restyle(d richtext.Doc) {
	before := e.state()
	e.apply(richState{doc: d, rev: e.nextRev(), caret: e.caret, anchor: e.anchor})
	e.hist.record(stateEdit[richState]{before: before, after: e.state()})
}

// editable reports whether edits land: the editor enabled.
func (e *RichEditor) editable() bool { return IsEnabled(e) }

// Undo implements Undoer.
func (e *RichEditor) Undo() bool {
	if !e.editable() {
		return false
	}
	e.pe, e.peCur = nil, -1
	return e.hist.undo(func(s stateEdit[richState]) { e.apply(s.before) })
}

// Redo implements Undoer.
func (e *RichEditor) Redo() bool {
	if !e.editable() {
		return false
	}
	e.pe, e.peCur = nil, -1
	return e.hist.redo(func(s stateEdit[richState]) { e.apply(s.after) })
}

// show lays d out: a row a block, rebuilding only the rows whose block
// changed, and the list markers renumbered.
func (e *RichEditor) show(d richtext.Doc) {
	n := d.Len()
	keep := 0
	for keep < min(n, len(e.rows)) && e.rows[keep].block.Equal(d.Block(keep)) {
		keep++
	}
	tail := 0
	for tail < min(n, len(e.rows))-keep && e.rows[len(e.rows)-1-tail].block.Equal(d.Block(n-1-tail)) {
		tail++
	}
	for range len(e.rows) - keep - tail {
		e.body.RemoveAt(keep)
	}
	fresh := make([]*richRow, 0, n-keep-tail)
	for i := keep; i < n-tail; i++ {
		r := e.newRow()
		e.body.InsertAt(i, r.box, false)
		fresh = append(fresh, r)
	}
	e.rows = slices.Concat(e.rows[:keep], fresh, e.rows[len(e.rows)-tail:])
	for i, r := range e.rows {
		if i >= keep && i < n-tail {
			e.fill(r, d.Block(i), nil, 0)
		}
	}
	e.number()
	e.showPreedit()
}

func (e *RichEditor) newRow() *richRow {
	r := &richRow{box: NewBox(Row, int(math.Round(e.face.Px/2)), 0)}
	r.marker = NewLabel(e.face, "", e.color)
	r.marker.SetWidthChars(richMarkerChars)
	r.marker.SetAlignment(render.AlignEnd)
	r.label = NewRichLabel(e.face, "", e.color)
	r.label.SetWrap(true)
	if e.variants != nil {
		r.label.SetVariants(e.variants)
	}
	r.box.AppendAligned(r.marker, false, AlignStart)
	r.box.AppendAligned(r.label, true, AlignStart)
	return r
}

// fill shows block b in r, with the composing text pe spliced in at
// rune at, or the picture b is.
func (e *RichEditor) fill(r *richRow, b richtext.Block, pe []rune, at int) {
	r.block, r.shown = b, []rune(b.Text())
	r.box.SetPadding(render.Insets{Left: b.Quotes * e.quoteIndent()})
	r.marker.SetVisible(b.Kind == richtext.Bullet || b.Kind == richtext.Numbered)
	p, ok := b.Picture()
	r.label.SetVisible(!ok)
	if !ok {
		r.label.SetRuns(richRuns(b, pe, at))
		return
	}
	if r.picture == nil {
		r.picture = newRichPicture(p, e.images[p.ID()], e.face, e.color)
		r.box.AppendAligned(r.picture, true, AlignStart)
	}
}

// quoteIndent is how far each quote moves what lies in it in.
func (e *RichEditor) quoteIndent() int { return int(math.Round(e.face.Px)) }

// SetPictureImage hands the editor the pixels of the picture with
// content id id, which it shows that picture by; nil takes them back,
// the picture showing its name.
func (e *RichEditor) SetPictureImage(id string, img image.Image) {
	if img == nil {
		delete(e.images, id)
	} else {
		e.images[id] = img
	}
	for _, r := range e.rows {
		if r.picture != nil && r.picture.pic.ID() == id {
			r.picture.setImage(img)
		}
	}
}

// InsertPicture puts p in place of the selection, on a line of its own,
// as one step of the history.
func (e *RichEditor) InsertPicture(p richtext.Picture) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, at := e.doc.InsertPicture(start, end, p)
	e.edit(d, at)
}

// SelectedPicture is the picture the selection is, false where it is
// anything else.
func (e *RichEditor) SelectedPicture() (richtext.Picture, bool) {
	start, end := e.Selection()
	if start.Block != end.Block || start.Offset != 0 || end.Offset != 1 {
		return richtext.Picture{}, false
	}
	return e.doc.Block(start.Block).Picture()
}

// RemovePictures takes the pictures drop reports out of the document,
// as one step of the history.
func (e *RichEditor) RemovePictures(drop func(richtext.Picture) bool) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	d := e.doc.WithoutPictures(drop)
	if d.Equal(e.doc) {
		return
	}
	start, _ := e.Selection()
	e.edit(d, start)
}

// richRuns are b's runs as a label sets them, pe spliced in underlined
// at rune at.
func richRuns(b richtext.Block, pe []rune, at int) []MarkupRun {
	runs := make([]MarkupRun, 0, len(b.Spans)+2)
	base := TextStyle{}
	if b.Kind == richtext.Heading {
		base = withWeight(TextStyle{Scale: richHeadingScale}, weightBold)
	}
	if b.Quotes > 0 {
		base.Alpha = 0.75
	}
	off := 0
	put := func(s string, st richtext.Style) {
		if s == "" {
			return
		}
		ts := base
		if st.Marks.Has(richtext.Bold) {
			ts = withWeight(ts, weightBold)
		}
		ts.Italic = st.Marks.Has(richtext.Italic)
		ts.Underline = st.Marks.Has(richtext.Underline)
		if !st.Link.IsZero() {
			ts.Href = st.Link.String()
			ts.Color = Current().Accent
		}
		runs = append(runs, MarkupRun{Text: s, Style: ts})
	}
	for _, sp := range b.Spans {
		n := utf8.RuneCountInString(sp.Text)
		if pe != nil && at >= off && at <= off+n {
			rs := []rune(sp.Text)
			put(string(rs[:at-off]), sp.Style)
			composing := base
			composing.Underline = true
			runs = append(runs, MarkupRun{Text: string(pe), Style: composing})
			put(string(rs[at-off:]), sp.Style)
			pe = nil
		} else {
			put(sp.Text, sp.Style)
		}
		off += n
	}
	if pe != nil {
		composing := base
		composing.Underline = true
		runs = append(runs, MarkupRun{Text: string(pe), Style: composing})
	}
	return runs
}

// number sets each list marker: a bullet, or the item's number in its
// run of numbered items.
func (e *RichEditor) number() {
	n := 0
	for _, r := range e.rows {
		mark := ""
		switch r.block.Kind {
		case richtext.Numbered:
			n++
			mark = strconv.Itoa(n) + "."
		case richtext.Bullet:
			mark = "•"
		}
		if r.block.Kind != richtext.Numbered {
			n = 0
		}
		if r.marker.Text() != mark {
			r.marker.SetText(mark)
		}
	}
}

// showPreedit splices the composing text into the caret's row.
func (e *RichEditor) showPreedit() {
	if e.pe == nil {
		return
	}
	r := e.rows[e.caret.Block]
	r.label.SetRuns(richRuns(r.block, e.pe, e.caret.Offset))
}

// clearPreedit drops the composing text.
func (e *RichEditor) clearPreedit() {
	if e.pe == nil {
		return
	}
	e.pe, e.peCur = nil, -1
	r := e.rows[e.caret.Block]
	e.fill(r, r.block, nil, 0)
}

// moveTo puts the caret at caret and the anchor at anchor.
func (e *RichEditor) moveTo(caret, anchor richtext.Pos) {
	e.clearPreedit()
	e.caret, e.anchor = e.doc.Clamp(caret), e.doc.Clamp(anchor)
	e.typing = nil
	e.selectionMoved()
}

// selectionMoved shows the selection where it is now and tells
// OnSelectionChanged.
func (e *RichEditor) selectionMoved() {
	start, end := e.Selection()
	for i, r := range e.rows {
		switch {
		case r.picture != nil:
		case i < start.Block || i > end.Block || start == end:
			r.label.ClearSelection()
		default:
			from, to := 0, len(r.shown)
			if i == start.Block {
				from = start.Offset
			}
			if i == end.Block {
				to = end.Offset
			}
			r.label.SetSelection(from, to)
		}
	}
	if e.focused {
		e.blink.Restart()
	}
	e.revealCaret()
	e.Invalidate()
	if e.OnSelectionChanged != nil {
		e.OnSelectionChanged()
	}
}

// revealCaret scrolls the caret into view.
func (e *RichEditor) revealCaret() {
	if !e.focused {
		return
	}
	if r, ok := e.caretRect(); ok {
		reveal(e, r, false)
	}
}

// caretGeom is where a caret before rune at of row r stands: its x, and
// its visual row's top and height.
func (e *RichEditor) caretGeom(r *richRow, at int) (x, top, h int) {
	if r.picture != nil {
		b := r.picture.drawn()
		return b.X + at*b.W, b.Y, b.H
	}
	l := r.label
	if l.lines == nil {
		lineH, _ := l.lineBox()
		return l.content.X, l.content.Y, lineH
	}
	row := 0
	for i, s := range l.lineStarts {
		if s <= at {
			row = i
		}
	}
	lineX, _ := l.rowGeom(row)
	first, lineH, _ := l.rowStack()
	k := at - l.lineStarts[row]
	px := lineX
	runs := l.lines[row].runs
	for _, run := range runs {
		n := utf8.RuneCountInString(run.sh.Text())
		if k <= n {
			return int(math.Round(px + run.sh.CaretPositions()[k])), first + row*lineH, lineH
		}
		px += run.sh.Advance()
		k -= n
	}
	if k > 0 {
		st := TextStyle{}
		if len(runs) > 0 {
			st = runs[len(runs)-1].style
		}
		px += float64(float64(k) * l.faceFor(st).Shape(" ", l.runPx(st)).Advance())
	}
	return int(math.Round(px)), first + row*lineH, lineH
}

// visualRow is the row of r's label a caret before rune at stands on,
// and that row's first rune and its end.
func visualRowOf(r *richRow, at int) (row, start, end int) {
	l := r.label
	if l.lines == nil {
		return 0, 0, len(r.shown)
	}
	for i, s := range l.lineStarts {
		if s <= at {
			row = i
		}
	}
	start, end = l.lineStarts[row], len(r.shown)
	if row+1 < len(l.lineStarts) {
		end = l.lineStarts[row+1]
		for end > start && (r.shown[end-1] == ' ' || r.shown[end-1] == '\t') {
			end--
		}
	}
	return row, start, end
}

// caretRect is the caret's rect, false while nothing has the keyboard
// or the input method hides it.
func (e *RichEditor) caretRect() (render.Rect, bool) {
	if !e.focused || e.pe != nil && e.peCur < 0 || len(e.rows) == 0 {
		return render.Rect{}, false
	}
	at := e.caret.Offset
	if e.pe != nil {
		at += e.peCur
	}
	x, top, h := e.caretGeom(e.rows[e.caret.Block], at)
	return caretShapeRect(x, top, h, 0, false, e.style(e).CaretShape), true
}

// Paint draws the blocks, a bar beside quoted lines for each quote they lie
// in, a ring round a
// picture selected, and the caret.
func (e *RichEditor) Paint(cv *render.Canvas) {
	e.composite.Paint(cv)
	th := Current()
	for _, r := range e.rows {
		b := r.box.Bounds()
		for i := range r.block.Quotes {
			cv.FillRect(render.Rect{X: b.X + i*e.quoteIndent(), Y: b.Y, W: max(th.Px(richRuleMin), int(math.Round(e.face.Px/7))), H: b.H}, th.Border)
		}
	}
	start, end := e.Selection()
	for i, r := range e.rows {
		if r.picture == nil || (richtext.Pos{Block: i}).Before(start) || end.Before(richtext.Pos{Block: i, Offset: 1}) {
			continue
		}
		ring := max(th.Px(richRuleMin), int(math.Round(e.face.Px/8)))
		cv.RoundedBorder(r.picture.drawn(), render.Corners{}, render.Insets{Left: ring, Top: ring, Right: ring, Bottom: ring}, th.Accent)
	}
	if rect, ok := e.caretRect(); ok && !e.blink.Hidden() {
		col := textInk(e.color, e.style(e))
		if v := e.style(e); v.Has(style.PropCaretColor) {
			col = v.CaretColor
		}
		cv.FillRect(rect, col)
	}
}

// RestartBlink implements CaretBlinker.
func (e *RichEditor) RestartBlink() { e.blink.Restart() }

// StopBlink implements CaretBlinker.
func (e *RichEditor) StopBlink() { e.blink.Stop() }

func (e *RichEditor) detach() { e.StopBlink() }

func (e *RichEditor) repaintCaret() {
	if r, ok := e.caretRect(); ok {
		e.repaintRect(r)
	}
}

// Arrange lays the blocks out and keeps the caret in view.
func (e *RichEditor) Arrange(r render.Rect) {
	e.composite.Arrange(r)
	e.revealCaret()
}

// HitTest takes every point inside the editor: its blocks are its own.
func (e *RichEditor) HitTest(p Point) Widget { return e.HitLeaf(e, p) }

// CursorName reports the text caret while hovered.
func (e *RichEditor) CursorName() string { return cursorText }

// posAt is the place nearest p.
func (e *RichEditor) posAt(p Point) richtext.Pos {
	for i, r := range e.rows {
		b := r.box.Bounds()
		if p.Y < b.Y+b.H || i == len(e.rows)-1 {
			return e.snap(richtext.Pos{Block: i, Offset: e.runeAt(r, p)})
		}
	}
	return richtext.Pos{}
}

// runeAt is the rune of row r nearest p: a picture's start or end, by
// the half of it p is over.
func (e *RichEditor) runeAt(r *richRow, p Point) int {
	if r.picture == nil {
		return min(r.label.RuneAt(p), len(r.shown))
	}
	if b := r.picture.drawn(); p.X >= b.X+b.W/2 {
		return 1
	}
	return 0
}

// PressAt implements PressAter: the caret goes where the press landed,
// and a press on a picture selects it.
func (e *RichEditor) PressAt(p Point) {
	if i := e.posAt(p).Block; e.rows[i].picture != nil && e.rows[i].picture.drawn().Contains(p.X, p.Y) {
		e.selectPicture(i)
		return
	}
	e.CaretTo(p)
}

// CaretTo puts the caret at the place nearest p, nothing selected.
func (e *RichEditor) CaretTo(p Point) {
	at := e.posAt(p)
	e.hasPref = false
	e.moveTo(at, at)
}

// selectPicture selects the picture of block i.
func (e *RichEditor) selectPicture(i int) {
	e.hasPref = false
	e.moveTo(richtext.Pos{Block: i, Offset: 1}, richtext.Pos{Block: i})
}

// DragMove implements DragMover: the selection runs to the pointer.
func (e *RichEditor) DragMove(p Point) {
	e.hasPref = false
	e.moveTo(e.posAt(p), e.anchor)
}

// DoubleClickAt implements DoubleClicker: the word under the pointer is
// selected.
func (e *RichEditor) DoubleClickAt(p Point) {
	at := e.posAt(p)
	rs := e.runes(at.Block)
	if len(rs) == 0 {
		e.moveTo(at, at)
		return
	}
	start, end := text.WordRun(rs, min(at.Offset, len(rs)-1))
	e.moveTo(richtext.Pos{Block: at.Block, Offset: end}, richtext.Pos{Block: at.Block, Offset: start})
}

// SelectAll implements SelectAller.
func (e *RichEditor) SelectAll() { e.moveTo(e.doc.End(), richtext.Pos{}) }

// SelectedText implements SelectedTexter: the selection as plain text.
func (e *RichEditor) SelectedText() (string, bool) {
	start, end := e.Selection()
	if start == end {
		return "", false
	}
	return e.doc.Slice(start, end).Plain(), true
}

// style is the style text typed now takes.
func (e *RichEditor) typingStyle() richtext.Style {
	if e.typing != nil {
		return *e.typing
	}
	start, _ := e.Selection()
	return e.doc.TypingStyle(start)
}

// Marks are the marks of the selection, or what typing takes with none.
func (e *RichEditor) Marks() richtext.Marks {
	start, end := e.Selection()
	if start == end {
		return e.typingStyle().Marks
	}
	return e.doc.MarksIn(start, end)
}

// ToggleMarks sets m on the selection, or takes it off where all of it
// holds it; with nothing selected, on what is typed next.
func (e *RichEditor) ToggleMarks(m richtext.Marks) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	if start == end {
		st := e.typingStyle()
		if e.Marks().Has(m) {
			st.Marks &^= m
		} else {
			st.Marks |= m
		}
		e.typing = &st
		if e.OnSelectionChanged != nil {
			e.OnSelectionChanged()
		}
		return
	}
	e.restyle(e.doc.ToggleMarks(start, end, m))
}

// Kind is the kind of every block the selection touches, false where
// they differ.
func (e *RichEditor) Kind() (richtext.Kind, bool) {
	start, end := e.Selection()
	return e.doc.KindIn(start, end)
}

// ToggleKind makes the blocks the selection touches blocks of kind k,
// or paragraphs where every one is one already.
func (e *RichEditor) ToggleKind(k richtext.Kind) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	e.restyle(e.doc.ToggleKind(start, end, k))
}

// Quoted reports whether every block the selection touches lies in a quote.
func (e *RichEditor) Quoted() bool { return e.doc.QuotedIn(e.Selection()) }

// ToggleQuote quotes the blocks the selection touches, or takes them out of
// their quotes where every one lies in one.
func (e *RichEditor) ToggleQuote() {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	e.restyle(e.doc.ToggleQuote(e.Selection()))
}

// outdent takes the block at is in out of its list or its quotes, reporting
// false for a paragraph in none.
func (e *RichEditor) outdent(at richtext.Pos) bool {
	d, ok := e.doc.Outdent(at)
	if ok {
		e.restyle(d)
	}
	return ok
}

// Link is the link of the selection's start or of the caret, and the
// text it links; false for none.
func (e *RichEditor) Link() (richtext.Link, string, bool) {
	start, _ := e.Selection()
	l, from, to, ok := e.doc.LinkAt(start)
	if !ok {
		return richtext.Link{}, "", false
	}
	return l, e.doc.Slice(from, to).Text(), true
}

// SetLink links the selection to l, or, with nothing selected, the
// link the caret is in, or inserts l's address linked to itself; the
// zero Link unlinks.
func (e *RichEditor) SetLink(l richtext.Link) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	if start != end {
		e.restyle(e.doc.SetLink(start, end, l))
		return
	}
	if _, from, to, ok := e.doc.LinkAt(start); ok {
		e.restyle(e.doc.SetLink(from, to, l))
		return
	}
	if l.IsZero() {
		return
	}
	st := e.typingStyle()
	st.Link = l
	d, at := e.doc.InsertText(start, end, linkText(l), st)
	e.edit(d, at)
}

// linkText is the text a link inserted without any shows: its address,
// a mail address without its scheme.
func linkText(l richtext.Link) string {
	s := l.String()
	if addr, ok := strings.CutPrefix(s, urischeme.Mailto); ok {
		return addr
	}
	return s
}

// InsertRune implements RuneHandler: typed runes coalesce into one
// step of the history, as a text area's do.
func (e *RichEditor) InsertRune(r rune) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	before := e.state()
	d, at := e.doc.InsertText(start, end, string(r), e.typingStyle())
	typing := e.typing
	e.apply(richState{doc: d, rev: e.nextRev(), caret: at, anchor: at})
	if typing != nil {
		e.typing = typing
	}
	e.hist.recordTyping(stateEdit[richState]{before: before, after: e.state()}, r, typedAt(e))
}

// Insert implements TextInserter: s replaces the selection as plain
// text in the style typing takes, one step of the history.
func (e *RichEditor) Insert(s string) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, at := e.doc.InsertText(start, end, s, e.typingStyle())
	e.edit(d, at)
}

// InsertDocument puts frag in place of the selection, its formatting
// and all, as one step of the history.
func (e *RichEditor) InsertDocument(frag richtext.Doc) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, at := e.doc.Replace(start, end, frag)
	e.edit(d, at)
}

// PasteMimes implements ContentPaster: formatted text first, then
// plain.
func (e *RichEditor) PasteMimes() []string {
	return append([]string{mediatype.HTML}, transfer.TextMimes()...)
}

// PasteContent implements ContentPaster: HTML pastes formatted, any
// other text plain.
func (e *RichEditor) PasteContent(mime string, data []byte) {
	if mime != mediatype.HTML {
		e.Insert(string(data))
		return
	}
	frag, err := richtext.ParseHTML(string(data))
	if err != nil {
		e.Insert(string(data))
		return
	}
	e.InsertDocument(frag)
}

// remove deletes from start to end as one step of the history; where
// that leaves the document as it was, a line joined onto a picture, the
// caret only moves across the range.
func (e *RichEditor) remove(start, end richtext.Pos) {
	if start == end {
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

// before is the place one cluster, or with word one word, before p,
// across a block's start.
func (e *RichEditor) before(p richtext.Pos, word bool) richtext.Pos {
	if p.Offset == 0 {
		if p.Block == 0 {
			return p
		}
		return richtext.Pos{Block: p.Block - 1, Offset: len(e.runes(p.Block - 1))}
	}
	rs := e.runes(p.Block)
	if word {
		return richtext.Pos{Block: p.Block, Offset: text.WordStart(rs, p.Offset)}
	}
	return richtext.Pos{Block: p.Block, Offset: text.PrevCluster(rs, p.Offset)}
}

// after is the place one cluster, or with word one word, after p,
// across a block's end.
func (e *RichEditor) after(p richtext.Pos, word bool) richtext.Pos {
	rs := e.runes(p.Block)
	if p.Offset >= len(rs) {
		if p.Block+1 >= len(e.rows) {
			return p
		}
		return richtext.Pos{Block: p.Block + 1}
	}
	if word {
		return richtext.Pos{Block: p.Block, Offset: text.WordEnd(rs, p.Offset)}
	}
	return richtext.Pos{Block: p.Block, Offset: text.NextCluster(rs, p.Offset)}
}

// vertical is the place a row up (dir -1) or down (dir 1) from the
// caret, at the x vertical motion keeps to.
func (e *RichEditor) vertical(dir int) richtext.Pos {
	r := e.rows[e.caret.Block]
	x, top, h := e.caretGeom(r, e.caret.Offset)
	if !e.hasPref {
		e.prefX, e.hasPref = x, true
	}
	row, _, _ := visualRowOf(r, e.caret.Offset)
	rowsIn := max(len(r.label.lines), 1)
	i := e.caret.Block
	y := top + h/2 + dir*h
	switch {
	case dir < 0 && row == 0:
		if i == 0 {
			return richtext.Pos{}
		}
		i--
		b := e.rows[i].box.Bounds()
		y = b.Y + b.H - 1
	case dir > 0 && row == rowsIn-1:
		if i+1 >= len(e.rows) {
			return e.doc.End()
		}
		i++
		y = e.rows[i].box.Bounds().Y + 1
	}
	return e.snap(richtext.Pos{Block: i, Offset: e.runeAt(e.rows[i], Point{X: e.prefX, Y: y})})
}

// step moves the caret to p, the anchor along with shift.
func (e *RichEditor) step(p richtext.Pos, shift bool) {
	keep := e.prefX
	pref := e.hasPref
	anchor := p
	if shift {
		anchor = e.anchor
	}
	e.moveTo(p, anchor)
	e.prefX, e.hasPref = keep, pref
}

// KeyAction implements KeyActionHandler: the editing and motion keys,
// ctrl making the arrows and deletions word-wise and Home and End go to
// the document's ends.
func (e *RichEditor) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(e) {
		return
	}
	if a == KeyBackspace && mods&(ModCtrl|ModAlt) == 0 && e.pe != nil {
		if len(e.pe) <= 1 {
			e.clearPreedit()
			return
		}
		e.pe = e.pe[:len(e.pe)-1]
		e.peCur = min(e.peCur, len(e.pe))
		e.showPreedit()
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
		case start.Offset == 0 && start.Block > 0 && e.rows[start.Block-1].picture != nil:
			e.selectPicture(start.Block - 1)
		default:
			e.remove(e.before(start, word), start)
		}
	case KeyDelete:
		switch {
		case start != end:
			e.remove(start, end)
		case start.Offset == len(e.runes(start.Block)) && start.Block+1 < len(e.rows) && e.rows[start.Block+1].picture != nil:
			e.selectPicture(start.Block + 1)
		default:
			e.remove(start, e.after(start, word))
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
		if ctrl {
			e.step(richtext.Pos{}, shift)
			return
		}
		_, from, _ := visualRowOf(e.rows[e.caret.Block], e.caret.Offset)
		e.step(richtext.Pos{Block: e.caret.Block, Offset: from}, shift)
	case KeyEnd:
		if ctrl {
			e.step(e.doc.End(), shift)
			return
		}
		_, _, to := visualRowOf(e.rows[e.caret.Block], e.caret.Offset)
		e.step(richtext.Pos{Block: e.caret.Block, Offset: to}, shift)
	case KeyEnter:
		if e.editable() {
			d, at := e.doc.Break(start, end, e.typingStyle())
			e.edit(d, at)
		}
	}
}

// IMEPreedit implements IMEClient: the composing text shows at the
// caret, in place of the selection.
func (e *RichEditor) IMEPreedit(s string, cursorBegin, cursorEnd int) {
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
	e.pe, e.peCur = []rune(s), imePreeditCaret(s, cursorBegin, cursorEnd)
	e.showPreedit()
	e.Invalidate()
}

// lines are the blocks' texts, as the input method's helpers read
// them.
func (e *RichEditor) lines() [][]rune {
	out := make([][]rune, len(e.rows))
	for i, r := range e.rows {
		out[i] = r.shown
	}
	return out
}

func toPos(p richtext.Pos) pos { return pos{line: p.Block, col: p.Offset} }

func fromPos(p pos) richtext.Pos { return richtext.Pos{Block: p.line, Offset: p.col} }

// IMEDelete implements IMEClient.
func (e *RichEditor) IMEDelete(before, after int) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	lines := e.lines()
	at := toPos(e.caret)
	e.remove(fromPos(imeSpan(lines, at, before, imePrev)), fromPos(imeSpan(lines, at, after, imeNext)))
}

// IMECommit implements IMEClient.
func (e *RichEditor) IMECommit(s string) {
	e.clearPreedit()
	if s != "" {
		e.Insert(s)
	}
}

// IMERevision implements IMETracker.
func (e *RichEditor) IMERevision() IMERevision {
	return IMERevision{text: e.rev, cursor: toPos(e.caret), anchor: toPos(e.anchor)}
}

// IMESurrounding implements IMETracker.
func (e *RichEditor) IMESurrounding(limit int) (string, int, int) {
	return imeWindow(e.lines(), toPos(e.caret), toPos(e.anchor), limit)
}

// IMECursorRect implements IMETracker.
func (e *RichEditor) IMECursorRect() render.Rect {
	x, top, h := e.caretGeom(e.rows[e.caret.Block], e.caret.Offset)
	return render.Rect{X: x, Y: top, W: atScale(richRuleMin), H: h}
}

// IMEContent implements IMETracker.
func (e *RichEditor) IMEContent() IMEContent { return IMEContentMultiline }
