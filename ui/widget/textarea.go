package widget

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/internal/style"
)

// TextArea is a multi-line editor: logical lines split on newlines,
// per-line cursor motion with a sticky preferred column, and a
// selection model shared with Entry. With wrap enabled (the default)
// long logical lines flow across visual rows built from shaped advance
// widths; editing and Text stay logical regardless.
type TextArea struct {
	node
	// blink is the caret's blink phase while focused.
	blink       CaretBlink
	face        render.Font
	sizePx      float64
	color       render.Color
	dir         Direction
	placeholder string
	wrap        bool
	indent      int // spaces per TrapTab insertion; 0 inserts a tab

	lines   [][]rune
	cursor  pos
	anchor  pos
	prefX   int // where in the row vertical motion keeps to
	hasPref bool

	// MaxWidth caps the natural width Measure reports when not
	// wrapping: a long line stops growing the layout at the cap and
	// pans inside it instead — the text widgets' counterpart of
	// Scroll's bounded natural size. Zero (the default) reports the
	// content-hugging width. Set it before the first Measure, or
	// follow with InvalidateLayout.
	MaxWidth int

	// Composing (input-method preedit) display: peText shows at peAt
	// with the composing caret peCur runes into it (-1 hidden). It
	// lives outside the lines until a commit; displayLine splices it
	// in so the row cache and painting see what is on show.
	peText []rune
	peAt   pos
	peCur  int
	// peLine memoizes the composing line's splice; nil until the first
	// read after a preedit change.
	peLine []rune

	// hist is the undo/redo history; every mutation records into it.
	hist    undoStack[areaEdit]
	textRev uint64
	// joined is the contents Text last joined, at revision joinedRev:
	// the empty document at revision 0 until the first edit.
	joined    string
	joinedRev uint64

	// readOnly freezes user edits the same way Entry.readOnly does:
	// typing, paste, composition, delete, and undo/redo no-op, while
	// selection, copy, caret motion, and pan keep working. See Entry
	// .SetReadOnly for the contract; SetText stays programmatic.
	readOnly bool

	// perLine holds each logical line's layout, measured under
	// metricsKey, its directional runs and its pan, line for line: an
	// edit drops only the lines it touched, and the rest move with their
	// lines. lineLayouts counts the line widths and wraps computed,
	// bidiResolves the lines' directional runs.
	perLine      []areaLine
	metricsKey   metricsKey
	lineLayouts  int
	bidiResolves int
	// rowPaints counts the rows painted.
	rowPaints int

	// Visual row cache, built from the line metrics for the wrap width
	// it was built with. rows always covers the document: with wrap off
	// it is the identity mapping (one row per logical line).
	rows      []visualRow
	rowsWidth int
	rowsValid bool
	// wrapper breaks the lines, and ends are the advances of the one it
	// breaks; both keep their storage.
	wrapper text.Wrapper
	ends    []float64

	// text is GtkTextView's text node (`textview > text`), with its
	// selection child.
	text entryText

	// OnChanged fires after the contents change, whatever the source:
	// typing, editing keys, paste, undo and redo, or SetText (GTK's
	// TextBuffer changed). Text reads the new contents.
	OnChanged func()

	// The code view (codeview.go): the line-number gutter, Enter's
	// indent copy, the highlighter with its scheme and styled faces,
	// the lines whose highlights are unstyled and a count of the lines
	// styled, and the caret last revealed.
	lineNumbers bool
	autoIndent  bool
	highlighter Highlighter
	scheme      TextScheme
	variants    VariantFunc
	hlDirty     lineRange
	hlStyled    int
	revealed    pos
	revealedOK  bool

	// bands is the selection/underline scratch the paint reuses across
	// frames, so the render path stays allocation-free in the steady
	// state.
	bands [][2]float64
}

// visualRow maps one painted row to a rune range of a logical line.
type visualRow struct {
	line     int // logical line index
	startCol int // first rune column (inclusive)
	endCol   int // end rune column (exclusive)
}

// areaLine is one logical line's state beside its runes: its layout,
// its highlight, its directional runs under the area's direction, which
// arrow and word motion step through, and its horizontal pan for a line wider than the viewport (only
// possible with wrap off), the display x of the line's first on-show
// pixel. The pan is view state — never an undo entry; wrap-on rows fit
// the width and read it as zero.
type areaLine struct {
	metrics lineMetrics
	hl      hlLine
	bidi    lineBidi
	pan     int
}

// edited drops what an edit of the line's runes invalidates: its
// layout, its highlight and its directional runs, keeping its pan.
func (l *areaLine) edited() {
	l.metrics.stale()
	l.hl = hlLine{}
	l.bidi = lineBidi{}
}

// lineBidi is one logical line's directional runs, once resolved.
type lineBidi struct {
	runs     []text.Run
	resolved bool
}

// lineMetrics is one logical line's layout as on show: its width on
// one row, and the columns its later rows start at wrapped into wrapW.
type lineMetrics struct {
	width   float64
	sized   bool
	breaks  []int
	wrapW   int
	wrapped bool
}

// stale drops the metrics, keeping the breaks' storage.
func (m *lineMetrics) stale() { *m = lineMetrics{breaks: m.breaks[:0]} }

// metricsKey is what every line's metrics were measured with.
type metricsKey struct {
	font  render.Font
	px    float64
	wrap  bool
	dir   Direction
	faces uint64
}

// SetWrap toggles soft wrapping; the default is on.
func (t *TextArea) SetWrap(on bool) {
	if t.wrap == on {
		return
	}
	t.wrap = on
	t.hasPref = false
	t.InvalidateLayout()
}

// Wrap reports whether soft wrapping is on.
func (t *TextArea) Wrap() bool { return t.wrap }

// SetDirection selects the base paragraph direction every line
// resolves and lays out with — each line is one paragraph. DirectionAuto
// (the default) reads it off the line's first strong character;
// DirectionRTL additionally starts short lines at the right edge and
// mirrors the pan. Arrow and word motion always move visually, through
// the same resolution the paint uses, while cursor, anchor, and
// selection stay logical line/column positions. Changing the direction
// drops the row cache and re-pans.
func (t *TextArea) SetDirection(d Direction) {
	if t.dir == d {
		return
	}
	t.dir = d
	for i := range t.perLine {
		t.perLine[i].bidi = lineBidi{}
	}
	t.hasPref = false
	t.followCaret()
	t.InvalidateLayout()
}

// Direction returns the base paragraph direction the area resolves
// with.
func (t *TextArea) Direction() Direction { return t.dir }

// shapeLine shapes line rs under the area's base direction — the one
// text path the caret, selection, and paint share. Rune-keyed in the
// shaping cache, so it never converts the runes to a string per call.
func (t *TextArea) shapeLine(rs []rune) *render.ShapedText {
	return t.shapeIn(TextFace{Font: t.font(), Px: t.px()}, rs)
}

// shapeIn is shapeLine with the face and size resolved once by the
// caller, for a pass over many rows.
func (t *TextArea) shapeIn(tf TextFace, rs []rune) *render.ShapedText {
	f, px := tf.Font, tf.Px
	return f.ShapeDirRunes(rs, px, t.dir)
}

// SetIndent sets how many spaces Tab inserts while focused; zero (the
// default) inserts a tab character.
func (t *TextArea) SetIndent(n int) { t.indent = n }

// Indent returns how many spaces Tab inserts; zero means a tab
// character.
func (t *TextArea) Indent() int { return t.indent }

// TrapTab implements the tab-trap rule: a plain Tab inside the area
// inserts indentation instead of moving focus, and Shift+Tab moves the
// focus back. Read-only and disabled areas decline the trap, so Tab
// moves focus instead.
func (t *TextArea) TrapTab(dir FocusDirection) bool {
	if dir != FocusForward || !t.editable() {
		return false
	}
	if t.indent > 0 {
		t.Insert(strings.Repeat(" ", t.indent))
	} else {
		t.Insert("\t")
	}
	return true
}

// NewTextArea returns an empty area painted with tf. tf.Font
// may be a render.Chain for mixed-script fallback. A nil tf.Font panics
// here (see requireFace) instead of failing later, in shaping.
func NewTextArea(tf TextFace, color render.Color) *TextArea {
	face, sizePx := tf.Font, tf.Px
	t := &TextArea{
		face:    requireFace("widget.NewTextArea", face),
		sizePx:  sizePx,
		color:   color,
		lines:   [][]rune{{}},
		perLine: make([]areaLine, 1),
		wrap:    true,
	}
	t.blink.Bind(t, t.repaintCaret)
	t.text.SetElement("text")
	t.text.placeholder.SetElement("placeholder")
	setParents(t, &t.text)
	setParents(&t.text, &t.text.placeholder)
	t.text.selection = NewTextSelection(&t.text)
	return t
}

// Placeholder returns the text shown when the area is empty.
func (t *TextArea) Placeholder() string { return t.placeholder }

// SetPlaceholder sets the text shown when the area is empty.
func (t *TextArea) SetPlaceholder(s string) {
	if t.placeholder == s {
		return
	}
	t.placeholder = s
	t.Invalidate()
}

// SetReadOnly toggles the read-only mode — the same contract as
// Entry.SetReadOnly: user edits (typing, paste, composition, delete,
// undo/redo, and Tab indentation through TrapTab) no-op, while
// selection, copy, caret motion, and pan keep working. A history built
// before the flip waits untouched. The visual distinguishes itself
// from disabled the same way: normal text, muted caret.
func (t *TextArea) SetReadOnly(ro bool) {
	if t.readOnly == ro {
		return
	}
	t.readOnly = ro
	if ro {
		t.endPreedit()
	}
	t.Invalidate()
}

// ReadOnly reports whether the area is in the read-only mode.
func (t *TextArea) ReadOnly() bool { return t.readOnly }

// editable reports whether user edits may land: enabled throughout
// the ancestor chain and not read-only. Every mutation entry point
// opens with it; SetText is the deliberate exception.
func (t *TextArea) editable() bool { return IsEnabled(t) && !t.readOnly }

// pos is a line/column cursor or anchor position in the logical
// document.
type pos struct {
	line, col int
}

// CursorName reports the text caret shape while hovered.
func (t *TextArea) CursorName() string { return cursorText }

// Text returns the contents, lines joined with newlines, joined once
// per edit: reading an unchanged area again copies nothing.
func (t *TextArea) Text() string {
	if t.joinedRev == t.textRev {
		return t.joined
	}
	n := len(t.lines) - 1
	for _, l := range t.lines {
		for _, r := range l {
			n += utf8.RuneLen(r)
		}
	}
	var b strings.Builder
	b.Grow(n)
	for i, l := range t.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		for _, r := range l {
			b.WriteRune(r)
		}
	}
	t.joined, t.joinedRev = b.String(), t.textRev
	return t.joined
}

// record lands a one-shot edit in the history and reports the change.
func (t *TextArea) record(e areaEdit) {
	t.hist.record(e)
	t.notifyChanged()
}

// notifyChanged fires OnChanged.
func (t *TextArea) notifyChanged() {
	if t.OnChanged != nil {
		t.OnChanged()
	}
}

// SetText replaces the contents, splitting on newlines, and clears the
// selection and composing display. An app-driven replacement is not an
// edit to back out of: the undo history starts fresh.
func (t *TextArea) SetText(s string) {
	if s == t.Text() {
		t.hist.reset()
		return
	}
	t.clearPreedit()
	t.replace(pos{}, t.docEnd(), []rune(s))
	t.cursor = pos{0, 0}
	t.anchor = t.cursor
	t.hasPref = false
	for i := range t.perLine {
		t.perLine[i].pan = 0
	}
	t.hist.reset()
	t.notifyChanged()
}

// docEnd is the position past the last rune.
func (t *TextArea) docEnd() pos {
	last := len(t.lines) - 1
	return pos{last, len(t.lines[last])}
}

// Undo restores the state before the most recent edit — contents,
// caret, and selection included — reporting whether there was anything
// to undo. Composing text drops first, like before any other edit.
// Undo is a user edit: disabled or read-only, it no-ops and returns
// false while the history waits untouched.
func (t *TextArea) Undo() bool {
	if !t.editable() {
		return false
	}
	t.endPreedit()
	return t.hist.undo(t.revert)
}

// Redo reapplies the most recently undone edit, reporting whether
// there was one. Like Undo it is a user edit and no-ops while
// disabled or read-only.
func (t *TextArea) Redo() bool {
	if !t.editable() {
		return false
	}
	t.endPreedit()
	return t.hist.redo(t.reapply)
}

// areaEdit is one edit in the history: the text it removed from at and
// the text it inserted there, and the caret before and after it. Undo
// and redo replay it as a replace of that range alone, so recording an
// edit costs what it changed, not the document.
type areaEdit struct {
	at                pos
	removed, inserted []rune
	before, after     areaCaret
}

// areaCaret is the cursor and the anchor.
type areaCaret struct {
	cursor, anchor pos
}

func (e areaEdit) noop() bool {
	return e.before == e.after && slices.Equal(e.removed, e.inserted)
}

// then extends e by next when next inserts, removing nothing, where e's
// insertion ended with the caret where e left it: a typing run.
func (e areaEdit) then(next areaEdit) (areaEdit, bool) {
	if next.before != e.after || len(next.removed) > 0 || next.at != endOf(e.at, e.inserted) {
		return e, false
	}
	e.inserted = append(e.inserted, next.inserted...)
	e.after = next.after
	return e, true
}

// endOf is where rs ends, put at at.
func endOf(at pos, rs []rune) pos {
	lines, last := 0, -1
	for i, r := range rs {
		if r == '\n' {
			lines, last = lines+1, i
		}
	}
	if lines == 0 {
		return pos{at.line, at.col + len(rs)}
	}
	return pos{at.line + lines, len(rs) - last - 1}
}

// caret is the cursor and anchor as they are.
func (t *TextArea) caret() areaCaret { return areaCaret{t.cursor, t.anchor} }

// change replaces the text from start to end, document positions in
// order, with ins, collapsing the caret where ins ends — snapped forward
// to a grapheme cluster boundary (#57) — and returns the edit for the
// history.
func (t *TextArea) change(start, end pos, ins []rune) areaEdit {
	e := areaEdit{at: start, removed: t.textBetween(start, end), inserted: slices.Clone(ins), before: t.caret()}
	c := t.replace(start, end, ins)
	if len(ins) > 0 {
		c.col = text.SnapClusterForward(t.lines[c.line], c.col)
	}
	t.cursor, t.anchor = c, c
	t.hasPref = false
	t.followCaret()
	e.after = t.caret()
	return e
}

// revert takes e back: its insertion swapped for what it removed, the
// caret as it was before.
func (t *TextArea) revert(e areaEdit) { t.restore(e.at, e.inserted, e.removed, e.before) }

// reapply makes e again: what it removed swapped for its insertion, the
// caret as it left it.
func (t *TextArea) reapply(e areaEdit) { t.restore(e.at, e.removed, e.inserted, e.after) }

// restore swaps out, which sits at at, for in and puts the caret at c,
// repainting the caret and selection it moved from. The pan is not
// restored: it is view state, so it follows the restored caret.
func (t *TextArea) restore(at pos, out, in []rune, c areaCaret) {
	was := t.caret()
	t.replace(at, endOf(at, out), in)
	t.cursor, t.anchor = c.cursor, c.anchor
	t.hasPref = false
	t.followCaret()
	t.repaintMove(t.clamp(was.cursor), t.clamp(was.anchor))
	t.notifyChanged()
}

// SetCursor places the cursor and anchor at a line/column, clearing any
// selection. Columns beyond the line clamp.
func (t *TextArea) SetCursor(line, col int) {
	was := t.standing()
	t.clearPreedit()
	t.cursor = t.clamp(pos{line, col})
	t.anchor = t.cursor
	t.hasPref = false
	t.followCaret()
	if t.standing() != was {
		t.Invalidate()
	}
}

// clamp keeps p inside the document.
func (t *TextArea) clamp(p pos) pos {
	if p.line < 0 {
		p.line = 0
	}
	if p.line >= len(t.lines) {
		p.line = len(t.lines) - 1
	}
	if p.col < 0 {
		p.col = 0
	}
	if p.col > len(t.lines[p.line]) {
		p.col = len(t.lines[p.line])
	}
	return p
}

// ordered returns the selection as start-before-end.
func (t *TextArea) ordered() (pos, pos) {
	if t.cursor.line < t.anchor.line || (t.cursor.line == t.anchor.line && t.cursor.col < t.anchor.col) {
		return t.cursor, t.anchor
	}
	return t.anchor, t.cursor
}

// Selection reports the selected rune range in line/col pairs.
func (t *TextArea) Selection() (start, end pos, active bool) {
	start, end = t.ordered()
	return start, end, start != end
}

func (t *TextArea) selectionActive() bool { return t.cursor != t.anchor }

// SelectedText implements SelectedTexter.
func (t *TextArea) SelectedText() (string, bool) {
	start, end, active := t.Selection()
	if !active {
		return "", false
	}
	return string(t.textBetween(start, end)), true
}

// textBetween is the text from start to end, document positions in
// order, lines joined with newlines; nil when they meet.
func (t *TextArea) textBetween(start, end pos) []rune {
	if start == end {
		return nil
	}
	var out []rune
	for l := start.line; l <= end.line; l++ {
		from, to := 0, len(t.lines[l])
		if l == start.line {
			from = start.col
		}
		if l == end.line {
			to = end.col
		}
		if l > start.line {
			out = append(out, '\n')
		}
		out = append(out, t.lines[l][from:to]...)
	}
	return out
}

// replace swaps the text from start to end, document positions in
// order, for ins, its newlines splitting it into lines, and returns
// where ins ends. It is the one change to the lines: it drops the
// metrics of the lines it rewrote and owes the frame what moved.
func (t *TextArea) replace(start, end pos, ins []rune) pos {
	was := t.layoutSig()
	t.textRev++
	at := t.spliceLines(start, end, ins)
	t.reflow(start.line, at.line, was)
	return at
}

// spliceLines is replace's edit of the lines and their metrics. Within
// one line it edits the line in place; across lines it rebuilds only
// the lines it spans.
func (t *TextArea) spliceLines(start, end pos, ins []rune) pos {
	if start.line == end.line && !slices.Contains(ins, '\n') {
		t.lines[start.line] = slices.Replace(t.lines[start.line], start.col, end.col, ins...)
		t.perLine[start.line].edited()
		t.restyleLines(start.line, start.line, 1)
		return pos{start.line, start.col + len(ins)}
	}
	tail := slices.Clone(t.lines[end.line][end.col:])
	repl := [][]rune{t.lines[start.line][:start.col]}
	for {
		i := slices.Index(ins, '\n')
		if i < 0 {
			break
		}
		repl[len(repl)-1] = append(repl[len(repl)-1], ins[:i]...)
		repl = append(repl, nil)
		ins = ins[i+1:]
	}
	repl[len(repl)-1] = append(repl[len(repl)-1], ins...)
	last := len(repl) - 1
	at := pos{start.line + last, len(repl[last])}
	repl[last] = append(repl[last], tail...)
	t.lines = slices.Replace(t.lines, start.line, end.line+1, repl...)
	t.perLine = slices.Replace(t.perLine, start.line, end.line+1, make([]areaLine, len(repl))...)
	t.restyleLines(start.line, end.line, len(repl))
	return at
}

// layoutSig is what an edit of some lines can change about the rest of
// the area: the rows and lines after them move with the counts, and
// every row with the gutter.
type layoutSig struct {
	rows, lines, gutter int
}

// layoutSig reads the area's layout before an edit; an area never
// arranged has none to keep.
func (t *TextArea) layoutSig() layoutSig {
	if t.bounds.Empty() {
		return layoutSig{}
	}
	t.ensureRows(t.wrapWidth())
	return layoutSig{rows: len(t.rows), lines: len(t.lines), gutter: t.gutterWidth()}
}

// reflow owes the frame lines from through to having changed since the
// layout was: the measure drops, since the area's size may follow, and
// the damage covers the changed lines' rows, through to the bottom when
// the rows or lines after them moved, the whole area when the gutter
// moved every row.
func (t *TextArea) reflow(from, to int, was layoutSig) {
	t.rowsValid = false
	t.dropLayout()
	if t.bounds.Empty() {
		t.Invalidate()
		return
	}
	t.ensureRows(t.wrapWidth())
	if t.gutterWidth() != was.gutter {
		t.Invalidate()
		return
	}
	lineH, c := t.lineHeight(), t.textRect()
	top := c.Y + t.rowOf(pos{from, 0})*lineH
	bottom := t.bounds.Y + t.bounds.H
	if len(t.rows) == was.rows && len(t.lines) == was.lines {
		bottom = c.Y + (t.rowOf(pos{to, len(t.displayLine(to))})+1)*lineH
	}
	t.InvalidateRect(render.Rect{X: t.bounds.X, Y: top, W: t.bounds.W, H: bottom - top})
}

// TextLen returns the number of logical lines, for tests and callers.
func (t *TextArea) TextLen() int { return len(t.lines) }

// visualStep moves column at one visual step along line l — left for
// negative delta, right for positive — the mapping the arrow keys move
// by over mixed-direction lines, through the line's directional runs.
// The column it lands on stays a logical index, snapped to a grapheme
// cluster; ok is false at the line's visual edge.
func (t *TextArea) visualStep(l, at, delta int) (col int, ok bool) {
	return text.VisualStep(t.lines[l], t.lineRuns(l), at, delta)
}

// visualWordStep returns the column one visual word away from at along
// line l: the shared word segmentation walked in visual order, so
// ctrl+arrows land on the word edge the eye sees.
func (t *TextArea) visualWordStep(l, at, delta int) int {
	return text.VisualWordStep(t.lines[l], t.lineRuns(l), at, delta)
}

// lineRuns returns line l's directional runs under the area's
// direction (internal/text), resolving them on the line's first step
// after an edit or a direction change.
func (t *TextArea) lineRuns(l int) []text.Run {
	b := &t.perLine[l].bidi
	if !b.resolved {
		t.bidiResolves++
		b.runs, b.resolved = text.BidiRuns(string(t.lines[l]), t.dir), true
	}
	return b.runs
}

// ensureRows rebuilds the visual row cache for the given available
// width when the text or width changed since the last build, from the
// line metrics: only lines whose metrics dropped wrap anew. With wrap
// off, rows are the identity mapping.
func (t *TextArea) ensureRows(availW int) {
	f, px := t.metricsFace()
	if t.rowsValid && availW == t.rowsWidth {
		return
	}
	t.rows = t.rows[:0]
	for l := range t.lines {
		start := 0
		if t.wrap {
			for _, b := range t.lineBreaks(l, availW, TextFace{Font: f, Px: px}) {
				t.rows = append(t.rows, visualRow{l, start, b})
				start = b
			}
		}
		t.rows = append(t.rows, visualRow{l, start, len(t.displayLine(l))})
	}
	t.rowsWidth = availW
	t.rowsValid = true
}

// metricsFace resolves the face and size the line metrics measure
// with, once per pass, dropping every line's metrics when they were
// measured with others.
func (t *TextArea) metricsFace() (render.Font, float64) {
	f, px := t.font(), t.px()
	k := metricsKey{font: f, px: px, wrap: t.wrap, dir: t.dir, faces: render.FallbackGeneration(f)}
	if k != t.metricsKey {
		t.metricsKey = k
		for i := range t.perLine {
			t.perLine[i].metrics.stale()
		}
		t.rowsValid = false
	}
	return f, px
}

// lineWidth is line l's width on one row as the area lays it out: the
// runes' advances summed as the wrap sums them, the shaped advance when
// it does not wrap.
func (t *TextArea) lineWidth(l int, tf TextFace) float64 {
	f, px := tf.Font, tf.Px
	m := &t.perLine[l].metrics
	if m.sized {
		return m.width
	}
	t.lineLayouts++
	line := t.displayLine(l)
	if t.wrap {
		for _, r := range line {
			m.width += f.ShapeRune(r, px).Advance()
		}
	} else {
		m.width = f.ShapeDirRunes(line, px, t.dir).Advance()
	}
	m.sized = true
	return m.width
}

// lineBreaks returns the columns line l's rows after its first start
// at, wrapped into availW as text.Wrapper does. A row always keeps at
// least one character, so nothing disappears. A line no wider than availW
// has none, read off its width without a walk.
func (t *TextArea) lineBreaks(l, availW int, tf TextFace) []int {
	f, px := tf.Font, tf.Px
	m := &t.perLine[l].metrics
	if m.wrapped && m.wrapW == availW {
		return m.breaks
	}
	m.breaks = m.breaks[:0]
	limit := float64(availW)
	if t.lineWidth(l, tf) > limit {
		t.lineLayouts++
		line := t.displayLine(l)
		x := 0.0
		t.ends = append(t.ends[:0], x)
		for _, r := range line {
			x += f.ShapeRune(r, px).Advance()
			t.ends = append(t.ends, x)
		}
		m.breaks = t.wrapper.AppendBreaks(m.breaks, line, func(start, end int) bool { return t.ends[end]-t.ends[start] <= limit })
	}
	m.wrapW, m.wrapped = availW, true
	return m.breaks
}

// rowOf returns the visual row the caret renders on: at a wrap
// boundary (a column that ends one row and starts the next) it is the
// start of the following row, which keeps downward motion progressing
// and matches the caret rendering.
func (t *TextArea) rowOf(col pos) int {
	first := sort.Search(len(t.rows), func(i int) bool { return t.rows[i].line >= col.line })
	if first == len(t.rows) || t.rows[first].line != col.line {
		return len(t.rows) - 1
	}
	row := first
	for i := first + 1; i < len(t.rows) && t.rows[i].line == col.line && col.col >= t.rows[i].startCol; i++ {
		row = i
	}
	return row
}

// wraps reports whether row ri ends where its line goes on.
func (t *TextArea) wraps(ri int) bool {
	return ri+1 < len(t.rows) && t.rows[ri+1].line == t.rows[ri].line
}

// lastOn is the last column whose caret stands on row ri: one before the
// break, which is the start of the next row.
func (t *TextArea) lastOn(ri int) int {
	r := t.rows[ri]
	if !t.wraps(ri) {
		return r.endCol
	}
	return text.PrevCluster(t.displayLine(r.line), r.endCol)
}

// rowEnd is the column at the end of row ri, before the space that the row
// breaks at.
func (t *TextArea) rowEnd(ri int) int {
	r := t.rows[ri]
	if t.wraps(ri) && text.Hangs(t.displayLine(r.line)[r.endCol-1]) {
		return t.lastOn(ri)
	}
	return r.endCol
}

// insert is the insert primitive: it drops the composing display and
// puts s in place of the selection, or at the caret. History recording
// is the callers' business — Insert lands as one entry, InsertRune as a
// coalescable typing run.
func (t *TextArea) insert(s []rune) areaEdit {
	t.clearPreedit()
	start, end := t.ordered()
	return t.change(t.clamp(start), t.clamp(end), s)
}

// Insert inserts s at the cursor; an active selection is replaced, and
// the whole insertion — a paste, a drop, a committed composition — is
// one undo entry. Blocked while disabled or read-only.
func (t *TextArea) Insert(s string) {
	if !t.editable() {
		return
	}
	t.record(t.insert([]rune(s)))
}

// removeSpan removes the selection, or else the range span gives around
// the caret, as one undo entry; an empty range is no edit. Blocked
// while disabled or read-only.
func (t *TextArea) removeSpan(span func(c pos) (start, end pos)) {
	if !t.editable() {
		return
	}
	t.clearPreedit()
	start, end, active := t.Selection()
	if !active {
		start, end = span(t.clamp(t.cursor))
	}
	if start != end {
		t.record(t.change(start, end, nil))
	}
}

// Delete removes the selection, or one grapheme cluster/line break
// forward (#57); one undo entry per call. Blocked while disabled or
// read-only.
func (t *TextArea) Delete() { t.removeSpan(t.clusterAfter) }

// Backspace removes the selection, or one grapheme cluster/line break
// backward — an emoji family, a flag, a base rune with its marks go as
// one whole (#57); one undo entry per call. Blocked while disabled or
// read-only.
func (t *TextArea) Backspace() { t.removeSpan(t.clusterBefore) }

// DeleteWordBackward removes the word before the cursor — ctrl+
// backspace, with alt+backspace as the macOS alias — or the selection
// when one is active; the whole word is one undo entry. At a line
// start it is a no-op: word deletion stays inside the line, it never
// joins the previous one. Blocked while disabled or read-only.
func (t *TextArea) DeleteWordBackward() { t.removeSpan(t.wordBefore) }

// DeleteWordForward removes the word after the cursor — ctrl+delete —
// or the selection when one is active; the whole word is one undo
// entry. At a line end it is a no-op, the mirror of
// DeleteWordBackward at a line start. Blocked while disabled or
// read-only.
func (t *TextArea) DeleteWordForward() { t.removeSpan(t.wordAfter) }

// clusterBefore is the grapheme cluster, or the line break, before c.
func (t *TextArea) clusterBefore(c pos) (pos, pos) {
	switch {
	case c.col > 0:
		return pos{c.line, text.PrevCluster(t.lines[c.line], c.col)}, c
	case c.line > 0:
		return pos{c.line - 1, len(t.lines[c.line-1])}, c
	}
	return c, c
}

// clusterAfter is the grapheme cluster, or the line break, after c.
func (t *TextArea) clusterAfter(c pos) (pos, pos) {
	line := t.lines[c.line]
	switch {
	case c.col < len(line):
		return c, pos{c.line, text.NextCluster(line, c.col)}
	case c.line < len(t.lines)-1:
		return c, pos{c.line + 1, 0}
	}
	return c, c
}

// wordBefore is the word before c within its line.
func (t *TextArea) wordBefore(c pos) (pos, pos) {
	return pos{c.line, text.WordStart(t.lines[c.line], c.col)}, c
}

// wordAfter is the word after c within its line.
func (t *TextArea) wordAfter(c pos) (pos, pos) {
	return c, pos{c.line, text.WordEnd(t.lines[c.line], c.col)}
}

// CursorPos returns the cursor as line/column.
func (t *TextArea) CursorPos() (line, col int) { return t.cursor.line, t.cursor.col }

// stepHorizontal moves the cursor one visual unit, a grapheme cluster
// mapped through the line's resolved direction so the arrow keys move
// where the eye looks (#57, #68), without touching the anchor when
// extend is set. Past the line's visual edge it crosses to the
// neighbouring line: the previous line's end when the edge is the
// line's logical start side — visual left under a left-to-right base,
// visual right under a right-to-left one — the next line's start
// otherwise. Without extend an active selection collapses to its
// visually-directed edge instead.
func (t *TextArea) stepHorizontal(delta int, extend bool) {
	t.clearPreedit()
	if !extend && t.collapseToEdge(delta) {
		return
	}
	c := t.clamp(t.cursor)
	col, ok := t.visualStep(c.line, c.col, delta)
	switch backward := t.backward(c.line, delta); {
	case ok:
		c.col = col
	case backward && c.line > 0:
		c = pos{c.line - 1, len(t.lines[c.line-1])}
	case !backward && c.line < len(t.lines)-1:
		c = pos{c.line + 1, 0}
	default:
		return
	}
	t.cursor = t.clamp(c)
	if !extend {
		t.anchor = t.cursor
	}
	t.hasPref = false
	t.followCaret()
	t.Invalidate()
}

// moveVertical moves the cursor one visual row up or down, honoring
// the preferred visual column set by a prior horizontal motion or
// click. With wrap on, a visual row is a wrapped segment of a logical
// line.
func (t *TextArea) moveVertical(dline int, extend bool) {
	t.clearPreedit()
	if _, _, active := t.Selection(); active && !extend {
		start, _ := t.ordered()
		t.cursor, t.anchor = start, start
	}
	c := t.clamp(t.cursor)
	t.ensureRows(t.wrapWidth())
	left := t.textRect().X
	if !t.hasPref {
		t.prefX = t.caretX(c.line, c.col) - left + t.linePan(c.line)
		t.hasPref = true
	}
	row := max(min(t.rowOf(c)+dline, len(t.rows)-1), 0)
	l := t.rows[row].line
	t.cursor = pos{l, min(t.colAt(row, left+t.prefX-t.linePan(l)), t.lastOn(row))}
	t.cursor.col = text.SnapCluster(t.lines[t.cursor.line], t.cursor.col)
	if !extend {
		t.anchor = t.cursor
	}
	t.followCaret()
	t.Invalidate()
}

// wordTo moves the cursor to the word edge the visual direction delta
// points at, inside the cursor's line: over the shared word
// segmentation (internal/text) walked in the line's resolved visual
// order — words are runs of grapheme clusters (#56, #57) — so motion,
// deletion, and double-click agree on what a word is while arrows land
// where the eye looks (#68). Word motion stays inside the line — a
// line start or end is a no-op, it never jumps across the line break.
// With extend the selection grows or shrinks from its anchor; without
// it an active selection first collapses to the visually-directed
// edge, the standard first-press behavior.
func (t *TextArea) wordTo(delta int, extend bool) {
	t.clearPreedit()
	if !extend && t.collapseToEdge(delta) {
		return
	}
	c := t.clamp(t.cursor)
	col := t.visualWordStep(c.line, c.col, delta)
	if col == c.col {
		return // line boundary: nothing to step to on this line
	}
	t.cursor = pos{c.line, col}
	if !extend {
		t.anchor = t.cursor
	}
	t.hasPref = false
	t.followCaret()
	t.Invalidate()
}

func (t *TextArea) collapseToEdge(delta int) bool {
	start, end, active := t.Selection()
	if !active {
		return false
	}
	edge := end
	if start.line == end.line {
		sh := t.shapeLine(t.lines[start.line])
		if delta < 0 == (sh.CaretX(start.col) < sh.CaretX(end.col)) {
			edge = start
		}
	} else if t.backward(t.clamp(t.cursor).line, delta) {
		edge = start
	}
	t.cursor, t.anchor = edge, edge
	t.hasPref = false
	t.followCaret()
	t.Invalidate()
	return true
}

func (t *TextArea) backward(line, delta int) bool {
	return delta < 0 != text.RTL(string(t.lines[line]), t.dir)
}

// MoveWord moves the cursor one visual word within its line: the word
// edge the direction points at, gaps (whitespace, punctuation runs)
// skipped whole. An active selection collapses to the visually-
// directed edge first, without moving; the line boundaries are no-ops.
func (t *TextArea) MoveWord(delta int) { t.wordTo(delta, false) }

// MoveWordExtending is MoveWord with shift held: the selection
// extends from its anchor to the word edge.
func (t *TextArea) MoveWordExtending(delta int) { t.wordTo(delta, true) }

// wrapWidth returns the pixel width available for wrapping inside the
// current bounds.
func (t *TextArea) wrapWidth() int {
	return t.textRect().W
}

// OnFirstRow reports whether the caret stands on the first row shown, a
// wrapped line's rows counted each, so that Up has nowhere to take it.
func (t *TextArea) OnFirstRow() bool {
	t.ensureRows(t.wrapWidth())
	return t.rowOf(t.clamp(t.cursor)) == 0
}

// linePan returns line l's horizontal pan, clamped to the line's
// overflow against the current width: shorter text or a wider viewport
// pulls a stale pan back without waiting for the caret to visit.
// Wrapping keeps every row inside the width, so it always reads zero.
func (t *TextArea) linePan(l int) int {
	return t.clampPan(l, t.perLine[l].pan)
}

// clampPan bounds a pan for line l: zero when the line fits the
// viewport, at most the line width plus the caret margin past the
// right edge so a scrolled-to-end caret keeps its margin. The value
// slides the reading window the same way for either direction: an RTL
// line starts flush with the right edge and the pan reveals its
// reading end.
func (t *TextArea) clampPan(l, x int) int {
	avail := t.wrapWidth()
	if t.wrap || avail <= 0 || t.face == nil || l < 0 || l >= len(t.lines) {
		return 0
	}
	lineW := int(t.shapeLine(t.displayLine(l)).Advance() + 0.5)
	return min(max(x, 0), max(0, lineW+atScale(caretPad)-avail))
}

// caretX returns the caret bar's root-space x on line l: the caret's
// visual row's shaped slice — which follows mixed-direction lines
// visually — at the line origin linePan positions.
func (t *TextArea) caretX(l, col int) int {
	t.ensureRows(t.wrapWidth())
	ri := t.rowOf(pos{l, min(max(col, 0), len(t.lines[l]))})
	sh, x := t.rowLayout(ri)
	return t.inRow(x + int(sh.CaretX(col-t.rows[ri].startCol)+0.5))
}

// inRow is x, or the edge past which the spaces at the end of a wrapped
// row hang.
func (t *TextArea) inRow(x int) int {
	if !t.wrap {
		return x
	}
	c := t.textRect()
	return max(min(x, c.X+c.W), c.X)
}

// rowLayout is visual row ri shaped, with the screen x its caret
// offsets count from (the reading edge, pan applied).
func (t *TextArea) rowLayout(ri int) (*render.ShapedText, int) {
	row := t.rows[ri]
	sh := t.shapeLine(t.displayLine(row.line)[row.startCol:row.endCol])
	x := t.textRect().X - t.linePan(row.line)
	if sh.RTL() {
		x += t.wrapWidth() - int(sh.Advance()+0.5)
	}
	return sh, x
}

// panToCaret adjusts the caret line's pan so the caret stays visible:
// flush with the reading's start edge, or caretPad of following text
// inside the far edge — measured from the left for an LTR line, from
// the right for an RTL one. A view mutation — callers own the
// repaint.
func (t *TextArea) panToCaret() {
	if t.wrap {
		return
	}
	c := t.caretPos()
	l := min(max(c.line, 0), len(t.lines)-1)
	avail := t.wrapWidth()
	if avail <= 0 {
		t.setPan(l, 0)
		return
	}
	// The shape carries the line's resolved direction, so neither read
	// converts the runes.
	line := t.displayLine(l)
	sh := t.shapeLine(line)
	cx := int(sh.CaretX(c.col) + 0.5)
	if sh.RTL() {
		cx = int(sh.Advance()+0.5) - cx // the caret's distance from the reading start edge
	}
	p := t.linePan(l)
	switch {
	case cx < p:
		t.setPan(l, cx)
	case cx > p+avail-atScale(caretPad):
		t.setPan(l, cx-avail+atScale(caretPad))
	}
}

// setPan stores line l's pan. The value is clamped, so stale entries
// cannot outlive a text or width change.
func (t *TextArea) setPan(l, x int) {
	t.perLine[l].pan = t.clampPan(l, x)
}

// colAt is the column on row ri whose caret stands nearest the screen x.
func (t *TextArea) colAt(ri, x int) int {
	sh, left := t.rowLayout(ri)
	return t.rows[ri].startCol + sh.CaretAt(float64(x-left))
}

// Measure reports the widest line by the line count, or, when wrapping
// at the width given, the wrapped row count, the text insets (CSS box,
// text node, gutter) around it and the stylesheet's min-* floors under
// it. Composing text counts toward the widest line and the row count.
// MaxWidth caps the wanted width — a long line then stops widening the
// layout at the cap and pans inside it. A wrapping area needs no width
// of its text's: it wraps into what it gets.
func (t *TextArea) Measure(axis Axis, forSize int) Sizes {
	if s, ok := t.measureHit(axis, forSize); ok {
		return s
	}
	v := t.style(t)
	in, m := t.textInsets(), marginOf(v)
	hIn, vIn := in.Left+in.Right, in.Top+in.Bottom
	if axis == Column {
		rows := len(t.lines)
		if t.wrap && forSize != Unknown && forSize-m.Left-m.Right > hIn {
			t.ensureRows(forSize - m.Left - m.Right - hIn)
			rows = len(t.rows)
		}
		h := max(t.lineHeight()*rows+vIn, picki(v, style.PropMinHeight, 0))
		return t.measureStore(axis, forSize, FixedSizes(h+m.Top+m.Bottom))
	}
	f, px := t.metricsFace()
	least := atScale(textAreaMinW)
	w := least
	for l := range t.lines {
		w = max(w, int(math.Ceil(t.lineWidth(l, TextFace{Font: f, Px: px}))))
	}
	w += hIn
	if t.MaxWidth > 0 {
		w = min(w, max(t.MaxWidth, least))
	}
	floor := picki(v, style.PropMinWidth, 0)
	req := FixedSizes(max(w, floor))
	if t.wrap {
		req.Min = min(req.Nat, max(hIn+least, floor))
	}
	return t.measureStore(axis, forSize, req.grow(m.Left+m.Right))
}

// px is the effective text size: the stylesheet's font-size when
// matched, else the constructor's.
func (t *TextArea) px() float64 { return fontPx(t.style(t), t.sizePx) }

// font is the face the text shapes with: that of the font-family the
// stylesheet declares for the area itself, else the constructor's, styled
// by the cascade (letter-spacing, font-variation-settings, tnum).
func (t *TextArea) font() render.Font {
	v, face := t.style(t), t.face
	if v.Declares(style.PropFontFamily) {
		if f, ok := resolveFace(v.FontFamily, 0, face); ok {
			face = f
		}
	}
	return styledFaceOf(face, v, 0, int(t.px()))
}

// textPad is an unstyled area's padding at t's scale.
func textPad(t *Theme) render.Insets {
	return t.InsetsPx(render.Insets{Top: 8, Right: 12, Bottom: 8, Left: 12})
}

// textAreaMinW is the least width of an area's text, textAreaEdge the
// inset of the edges a drag pans past, and textUnderlineLift and
// textUnderline the composing underline's lift above a line's bottom
// and its thickness, at scale 1.
const (
	textAreaMinW      = 16
	textAreaEdge      = 8
	textUnderlineLift = 4
	textUnderline     = 2
)

// textInsets are the text's insets inside the area's bounds: the
// border and padding (textPad where unstyled), the line-number gutter,
// and the text node's margin, border and padding.
func (t *TextArea) textInsets() render.Insets {
	v := t.style(t)
	b, p := borderOf(v), paddingOr(v, textPad(lengths()))
	tx := boxOf(t.text.style(&t.text), render.Insets{}).outer()
	return render.Insets{
		Top:    b.Top + p.Top + tx.Top,
		Right:  b.Right + p.Right + tx.Right,
		Bottom: b.Bottom + p.Bottom + tx.Bottom,
		Left:   b.Left + p.Left + t.gutterWidth() + tx.Left,
	}
}

// textRect is where the rows lay out: the bounds less textInsets.
func (t *TextArea) textRect() render.Rect {
	in := t.textInsets()
	return render.Rect{
		X: t.bounds.X + in.Left, Y: t.bounds.Y + in.Top,
		W: max(t.bounds.W-in.Left-in.Right, 0), H: max(t.bounds.H-in.Top-in.Bottom, 0),
	}
}

// lineHeight returns the integer line height of the font.
func (t *TextArea) lineHeight() int {
	return t.font().Shape("lg", t.px()).LineHeight()
}

// Paint draws the wrapped rows, the selection highlight, the composing
// text with its underline, and the cursor. An unwrapped line wider than
// the viewport pans: its content draws shifted left by its line's pan,
// clipped to the inner rect, per logical line. The placeholder only shows on an empty
// area and never pans. State colors follow Entry: disabled fills with
// the derived disabled surface and fades the text; read-only keeps the
// text and fades only the caret. The stylesheet's background-color,
// color, and border-radius override the theme's.
func (t *TextArea) Paint(cv *render.Canvas) {
	th := Current()
	v := t.style(t)
	enabled := IsEnabled(t)
	bg := th.Surface
	if !enabled {
		bg = th.DisabledSurface()
	}
	bg = pickc(0, v, style.PropBackgroundColor, bg)
	radii := radiusOr(v, th.Radius)
	// The text node's color, its own or the area's it inherits; a
	// scheme's text and cursor styles color it over both.
	textCol := textInk(t.color, t.text.style(&t.text), v)
	if st, ok := t.scheme["text"]; ok && st.Color != 0 {
		textCol = st.Color
	}
	caretCol := caretColor(v, textCol)
	if st, ok := t.scheme["cursor"]; ok && st.Color != 0 {
		caretCol = st.Color
	}
	fade := ownColor
	if !enabled {
		fade = disabledColor
	}
	textCol = fade(textCol)
	if !enabled || t.readOnly {
		caretCol = scaleAlpha(caretCol, disabledFade)
	}
	paintBoxBehind(cv, v, t.bounds, radii, borderOf(v), bg)
	lineH := t.lineHeight()
	start, end, active := t.Selection()
	t.ensureRows(t.wrapWidth())
	c := t.textRect()
	t.paintGutter(cv, c, lineH, fade)

	if t.placeholderShown() {
		t.paintPlaceholder(cv, c, lineH, fade)
	}
	selFill, selFg := t.selectionStyle()
	deco := cssDecoration(v)
	face, px := t.font(), t.px()
	t.updateHighlight()
	prev := cv.PushClip(render.Rect{X: c.X, Y: t.bounds.Y, W: c.W, H: t.bounds.H})
	first, last := visibleRows(cv, c.Y, lineH, len(t.rows), 0)
	for i := first; i < last; i++ {
		r := t.rows[i]
		line := t.displayLine(r.line)
		y := c.Y + i*lineH
		if len(line) == 0 || r.startCol >= r.endCol {
			continue
		}
		t.rowPaints++
		sh := t.shapeIn(TextFace{Font: face, Px: px}, line[r.startCol:r.endCol])
		// The row's line origin: the text rect's left for LTR, slid by
		// the pan; flush right minus the pan for RTL, so short rows hug
		// the edge their reading starts at.
		rowX := c.X - t.linePan(r.line)
		rtl := sh.RTL()
		if rtl {
			rowX += c.W - int(sh.Advance()+0.5)
		}
		box := render.Rect{X: c.X, Y: y, W: c.W, H: lineH}
		// Selection band for the portion of this row inside the
		// selection — one band per visual run, so a span crossing
		// directions highlights disjoint pieces.
		var bands [][2]float64
		if active && start.line <= r.line && r.line <= end.line {
			from, to := r.startCol, r.endCol
			if r.line == start.line {
				from = max(from, start.col)
			}
			if r.line == end.line {
				to = min(to, end.col)
			}
			if from < to {
				bands = sh.AppendCaretBands(t.bands[:0], from-r.startCol, to-r.startCol)
				for _, band := range bands {
					cv.FillRect(bandAt(rowX, band, y, lineH), selFill)
				}
			}
		}
		rowClip := cv.PushClip(box)
		baseline := box.Y + int(math.Round(float64((float64(box.H)-float64(sh.LineHeight()))/2)+sh.Ascent()))
		t.drawRow(cv, r, line, sh, px, rowX, baseline, textCol, rtl, fade)
		if deco.Lines != 0 {
			sh.DrawDecoration(cv, rowX, baseline, deco, textCol)
		}
		if selFg != 0 {
			for _, band := range bands {
				clip := cv.PushClip(bandAt(rowX, band, y, lineH))
				sh.Draw(cv, rowX, baseline, fade(selFg))
				cv.PopClip(clip)
			}
		}
		cv.PopClip(rowClip)
	}
	if t.composing() {
		// Accent underline under the composing range, across every
		// visual row it touches.
		pb, pe := t.peAt.col, t.peAt.col+len(t.peText)
		a := th.Accent
		ul := render.RGBA(a.R(), a.G(), a.B(), 200)
		for i := first; i < last; i++ {
			r := t.rows[i]
			if r.line != t.peAt.line || r.endCol <= pb || r.startCol >= pe {
				continue
			}
			line := t.displayLine(r.line)
			sh := t.shapeIn(TextFace{Font: face, Px: px}, line[r.startCol:r.endCol])
			rowX := c.X - t.linePan(r.line)
			if sh.RTL() {
				rowX += c.W - int(sh.Advance()+0.5)
			}
			for _, band := range sh.AppendCaretBands(t.bands[:0], max(r.startCol, pb)-r.startCol, min(r.endCol, pe)-r.startCol) {
				y, u := c.Y+i*lineH, atScale(textUnderline)
				cv.FillRect(render.Rect{
					X: rowX + int(band[0]+0.5), Y: y + lineH - atScale(textUnderlineLift),
					W: max(int(band[1]+0.5)-int(band[0]+0.5), u), H: u,
				}, ul)
			}
		}
	}
	// Caret in its CSS shape on the caret's visual row, while the area
	// has keyboard focus; hidden while the input method hides its
	// composing caret. Every frame reads the same pan, so a repaint
	// (blink or otherwise) never jumps it.
	if r, ok := t.caretRect(); ok {
		cv.FillRect(r, t.blink.Ink(caretCol))
	}
	cv.PopClip(prev)
}

// placeholderShown reports whether the placeholder shows: the area
// empty and not composing.
func (t *TextArea) placeholderShown() bool {
	return len(t.lines) == 1 && len(t.lines[0]) == 0 && !t.composing() && t.placeholder != ""
}

// paintPlaceholder draws the placeholder on the first row at the
// reading's start edge, where typed text starts, unpanned, in the
// text > placeholder color. The caret paints over it and never moves
// it.
func (t *TextArea) paintPlaceholder(cv *render.Canvas, c render.Rect, lineH int, fade func(render.Color) render.Color) {
	col := Current().Border
	if pv := t.text.placeholder.style(&t.text.placeholder); pv.Declares(style.PropColor) {
		col = pv.Color
	}
	ph := t.font().ShapeDir(t.placeholder, t.px(), t.dir)
	x := c.X
	if text.RTL(t.placeholder, t.dir) {
		x = c.X + c.W - int(ph.Advance()+0.5)
	}
	prev := cv.PushClip(render.Rect{X: c.X, Y: t.bounds.Y, W: c.W, H: t.bounds.H})
	ph.Draw(cv, x, c.Y+int(math.Round(float64((float64(lineH)-float64(ph.LineHeight()))/2)+ph.Ascent())), fade(col))
	cv.PopClip(prev)
}

// caretRect is the caret in its CSS shape on the caret's visual row,
// spanning the font's extents on the row's baseline, while the area has
// keyboard focus; none while the input method hides its composing
// caret.
func (t *TextArea) caretRect() (render.Rect, bool) {
	return t.caretRectAt(t.caretPos())
}

// caretRectAt is caretRect for a caret at caret.
func (t *TextArea) caretRectAt(caret pos) (render.Rect, bool) {
	if !t.focused || (t.composing() && t.peCur < 0) {
		return render.Rect{}, false
	}
	lsh := t.shapeLine(t.lines[caret.line])
	adv, leftward := caretCluster(lsh, t.bands[:0], caret.col)
	lineH := t.lineHeight()
	top := t.textRect().Y + t.rowOf(caret)*lineH
	baseline := top + int(math.Round(float64((float64(lineH)-float64(lsh.LineHeight()))/2)+lsh.Ascent()))
	y, h := caretExtents(lsh, baseline)
	return caretShapeRect(t.caretX(caret.line, caret.col), y, h, adv, leftward, t.style(t).CaretShape), true
}

// RestartBlink implements CaretBlinker.
func (t *TextArea) RestartBlink() {
	t.blink.Restart()
}

// StopBlink implements CaretBlinker.
func (t *TextArea) StopBlink() { t.blink.Stop() }

// detach implements detacher: a field on no surface blinks for nobody.
func (t *TextArea) detach() { t.StopBlink() }

// repaintCaret damages the caret's rect alone.
func (t *TextArea) repaintCaret() {
	if r, ok := t.caretRect(); ok {
		t.repaintRect(r)
	}
}

// bandAt is a selection band's rect on the row at y.
func bandAt(rowX int, band [2]float64, y, lineH int) render.Rect {
	return render.Rect{X: rowX + int(band[0]+0.5), Y: y, W: int(band[1]+0.5) - int(band[0]+0.5), H: lineH}
}

// selectionStyle is the selection's fill and text color: the scheme's
// selection style, else the text node's selection rules, else the
// translucent accent over the text's own color (0).
func (t *TextArea) selectionStyle() (fill, fg render.Color) {
	fill, fg = t.text.selection.Colors()
	if st, ok := t.scheme["selection"]; ok {
		if st.Background != 0 {
			fill = st.Background
		}
		if st.Color != 0 {
			fg = st.Color
		}
	}
	return fill, fg
}

// Arrange pins the rect and re-pans the caret's line: a resize changes
// the visible width, so the caret may need pulling back into view.
// Stale pans on other lines re-clamp when read.
func (t *TextArea) Arrange(r render.Rect) {
	t.node.Arrange(marginOf(t.style(t)).Shrink(r))
	t.panToCaret()
	t.revealCaret()
}

// Role implements Roleer.
func (t *TextArea) Role() Role { return RoleTextArea }

// HitTest returns the area when p is inside its bounds.
func (t *TextArea) HitTest(p Point) Widget { return t.HitLeaf(t, p) }

// posAt maps a root-space point to a document position, resolving
// through the visual rows when wrapping and through the clicked
// line's pan so a click on a half-visible rune lands on that rune,
// snapped to the start of its grapheme cluster (#57).
func (t *TextArea) posAt(p Point) pos {
	lineH := t.lineHeight()
	t.ensureRows(t.wrapWidth())
	c := t.textRect()
	row := max(min((p.Y-c.Y)/lineH, len(t.rows)-1), 0)
	l := t.rows[row].line
	return pos{line: l, col: text.SnapCluster(t.displayLine(l), min(t.colAt(row, p.X), t.rowEnd(row)))}
}

// ClickAt places the cursor (and anchor) at the clicked position,
// dropping the composing display.
func (t *TextArea) ClickAt(p Point) {
	t.clearPreedit()
	defer t.repaintMove(t.cursor, t.anchor)
	t.cursor = t.posAt(p)
	t.anchor = t.cursor
	switch userSelectOf(t) {
	case style.SelectAll:
		t.SelectAll()
		return
	}
	t.hasPref = false
	t.followCaret()
}

// DragMove extends the selection to the dragged position, dropping the
// composing display. A motion past the field's left or right edge
// auto-pans the clicked line one step so the drag can reach text
// outside the viewport.
func (t *TextArea) DragMove(p Point) {
	t.clearPreedit()
	defer t.repaintMove(t.cursor, t.anchor)
	t.autoPan(p)
	t.cursor = t.posAt(p)
	if userSelectOf(t) == style.SelectNone {
		t.anchor = t.cursor
	}
	t.hasPref = false
	t.followCaret()
}

// repaintMove damages what moving the cursor and anchor from cur and
// anc changed: the caret where it was and where it is, and every row a
// selection covers before or after the move.
func (t *TextArea) repaintMove(cur, anc pos) {
	if r, ok := t.caretRectAt(cur); ok {
		t.InvalidateRect(r)
	}
	if r, ok := t.caretRectAt(t.cursor); ok {
		t.InvalidateRect(r)
	}
	if cur == anc && t.cursor == t.anchor {
		return
	}
	lo, hi := cur, cur
	for _, p := range []pos{anc, t.cursor, t.anchor} {
		if p.line < lo.line || p.line == lo.line && p.col < lo.col {
			lo = p
		}
		if p.line > hi.line || p.line == hi.line && p.col > hi.col {
			hi = p
		}
	}
	lineH := t.lineHeight()
	top := t.textRect().Y + t.rowOf(lo)*lineH
	t.InvalidateRect(render.Rect{X: t.bounds.X, Y: top, W: t.bounds.W, H: (t.rowOf(hi) - t.rowOf(lo) + 1) * lineH})
}

// autoPan pans the clicked line one drag step when p passes the
// field's left or right edge.
func (t *TextArea) autoPan(p Point) {
	edge := atScale(textAreaEdge)
	left, right := t.bounds.X+edge, t.bounds.X+edge+t.wrapWidth()
	l := t.posAt(p).line
	t.setPan(l, edgePan(p.X, left, right, t.linePan(l)))
}

// DoubleClickAt selects the same-class run under the pointer, over
// the shared word segmentation — the same words the ctrl+arrows steps
// land on.
func (t *TextArea) DoubleClickAt(p Point) {
	t.clearPreedit()
	if userSelectOf(t) == style.SelectNone {
		t.ClickAt(p)
		return
	}
	at := t.posAt(p)
	line := t.lines[at.line]
	if len(line) == 0 {
		t.cursor, t.anchor = at, at
		t.followCaret()
		return
	}
	start, end := text.WordRun(line, at.col)
	t.cursor, t.anchor = pos{at.line, end}, pos{at.line, start}
	t.hasPref = false
	t.followCaret()
	t.Invalidate()
}

// SelectAll selects the entire document; the pan follows the caret to
// the end of the last line.
func (t *TextArea) SelectAll() {
	t.clearPreedit()
	t.anchor = pos{0, 0}
	t.cursor = pos{len(t.lines) - 1, len(t.lines[len(t.lines)-1])}
	t.hasPref = false
	t.followCaret()
	t.Invalidate()
}

// InsertRune implements RuneHandler. Typed runes coalesce into one
// undo entry until a word boundary, an idle gap, or a different edit
// breaks the run. Blocked while disabled or read-only.
func (t *TextArea) InsertRune(r rune) {
	if !t.editable() {
		return
	}
	t.hist.recordTyping(t.insert([]rune{r}), r, typedAt(t))
	t.notifyChanged()
}

// KeyAction implements KeyActionHandler. Shift-extended motion grows
// the selection from its anchor; ctrl turns arrows and backspace/delete
// word-wise, alt+backspace aliasing ctrl+backspace. The bare keys edit
// one grapheme cluster per press (#57), so emoji and accented pairs
// edit whole. Interaction order: while composing, the input method owns
// the text and the bare backspace unwinds the composing display one
// rune first — that is compose state (#54), orthogonal to committed
// text; after it, ctrl/alt make backspace and delete word-wise over the
// cluster-refined words (#56); the bare keys apply to the contents one
// cluster at a time. A disabled area ignores keys outright; a
// read-only one keeps the motion and selection keys and drops only the
// mutating ones.
func (t *TextArea) KeyAction(a KeyAction, mods Mods) {
	if !IsEnabled(t) {
		return
	}
	shift := mods&ModShift != 0
	ctrl := mods&ModCtrl != 0
	if a == KeyBackspace && mods&(ModCtrl|ModAlt) == 0 && t.composing() && t.editable() {
		if len(t.peText) == 1 {
			t.endPreedit()
			return
		}
		t.peCur = min(t.peCur, len(t.peText)-1)
		t.showPreedit(t.peText[:len(t.peText)-1], t.peAt)
		t.followCaret()
		return
	}
	// Every action except the trim above drops the composing display.
	t.endPreedit()
	switch a {
	case KeyBackspace:
		if t.editable() {
			if ctrl || mods&ModAlt != 0 {
				t.DeleteWordBackward()
			} else {
				t.Backspace()
			}
		}
	case KeyDelete:
		if t.editable() {
			if ctrl {
				t.DeleteWordForward()
			} else {
				t.Delete()
			}
		}
	case KeyLeft:
		if ctrl {
			t.wordTo(-1, shift)
			return
		}
		t.stepHorizontal(-1, shift)
	case KeyRight:
		if ctrl {
			t.wordTo(1, shift)
			return
		}
		t.stepHorizontal(1, shift)
	case KeyUp:
		t.moveVertical(-1, shift)
	case KeyDown:
		t.moveVertical(1, shift)
	case KeyHome:
		if t.wrap {
			t.ensureRows(t.wrapWidth())
			t.cursor.col = t.rows[t.rowOf(t.clamp(t.cursor))].startCol
		} else {
			t.cursor.col = 0
		}
		t.cursor = t.clamp(t.cursor)
		if !shift {
			t.anchor = t.cursor
		}
		t.hasPref = false
		t.followCaret()
		t.Invalidate()
	case KeyEnd:
		if t.wrap {
			t.ensureRows(t.wrapWidth())
			t.cursor.col = t.rowEnd(t.rowOf(t.clamp(t.cursor)))
		} else {
			t.cursor.col = len(t.lines[t.clamp(t.cursor).line])
		}
		t.cursor = t.clamp(t.cursor)
		t.cursor.col = text.SnapCluster(t.lines[t.cursor.line], t.cursor.col)
		if !shift {
			t.anchor = t.cursor
		}
		t.hasPref = false
		t.followCaret()
		t.Invalidate()
	case KeyEnter:
		if t.editable() {
			t.Insert("\n" + t.enterIndent())
		}
	}
}

func (t *TextArea) hasTextContent() bool {
	return len(t.lines) > 1 || len(t.lines) == 1 && len(t.lines[0]) > 0
}

// OpenContextMenu implements ContextMenuOpener with the standard text
// menu.
func (t *TextArea) OpenContextMenu(at Point) { OpenTextMenu(t, t.face, at) }

func (t *TextArea) undoPending() (undo, redo bool) { return t.hist.pending() }

func (t *TextArea) elementName() (Widget, string) { return t, "textview" }
