package widget

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

// The TextArea's code-view features, GtkSourceView's: a line-number
// gutter, syntax highlighting through a Highlighter and a TextScheme,
// Enter carrying the line's indentation, and the caret kept in view.

// Highlighter splits lines into styled spans (a GtkSourceView
// language). Highlight styles line given the state the line before it
// ended in (0 before the first line) and returns the state this one
// ends in, so a construct spanning lines — a multi-line string —
// carries on. Spans are rune ranges of the line, in order, not
// overlapping.
type Highlighter interface {
	Highlight(line []rune, state int) (spans []TextSpan, end int)
}

// TextSpan styles runes [Start, End) of a line with the scheme's style
// for Class (a GtkSourceView style id, such as def:string).
type TextSpan struct {
	Start, End int
	Class      string
}

// SchemeStyle is one style of a TextScheme. Zero colors keep what
// the text would paint with; Bold and Italic shape with the faces
// SetVariants gives.
type SchemeStyle struct {
	Color, Background render.Color
	Bold, Italic      bool
}

// TextScheme maps style ids to styles: the highlighter's span classes,
// and "text", "cursor", "selection" and "line-numbers" for the view
// itself (a GtkSourceView style scheme).
type TextScheme map[string]SchemeStyle

// schemeFallback is GtkSourceView's def.lang style map: a style the
// scheme lacks takes the one it maps to (def:decimal to def:number to
// def:constant).
var schemeFallback = map[string]string{
	"def:shebang":          "def:comment",
	"def:doc-comment":      "def:comment",
	"def:character":        "def:constant",
	"def:string":           "def:constant",
	"def:number":           "def:constant",
	"def:floating-point":   "def:number",
	"def:decimal":          "def:number",
	"def:base-n-integer":   "def:number",
	"def:complex":          "def:number",
	"def:special-constant": "def:constant",
	"def:boolean":          "def:special-constant",
	"def:function":         "def:identifier",
	"def:builtin":          "def:identifier",
	"def:operator":         "def:statement",
	"def:keyword":          "def:statement",
	"def:reserved":         "def:error",
	"def:underlined":       "def:net-address",
	// The markup ids (Markdown): a scheme without them still sets
	// headings, code, links and markers apart.
	"def:heading":              "def:keyword",
	"def:inline-code":          "def:preformatted-section",
	"def:preformatted-section": "def:string",
	"def:link-text":            "def:underlined",
	"def:link-destination":     "def:net-address",
	"def:list-marker":          "def:statement",
	"def:blockquote-marker":    "def:statement",
	"def:thematic-break":       "def:statement",
	// The diff ids: a scheme without them still sets added and removed
	// lines apart.
	"def:inserted": "def:type",
	"def:deleted":  "def:error",
}

// Style is class's style, following the def.lang map to the nearest
// style the scheme has; false when none is styled.
func (s TextScheme) Style(class string) (SchemeStyle, bool) {
	for range len(schemeFallback) + 1 {
		if st, ok := s[class]; ok {
			return st, true
		}
		next, ok := schemeFallback[class]
		if !ok {
			break
		}
		class = next
	}
	return SchemeStyle{}, false
}

// hlLine caches one line's spans and the states around them, unstyled
// until the highlighter styles it and again once the line is edited.
type hlLine struct {
	in, out int
	spans   []TextSpan
	styled  bool
}

// lineRange is the logical lines [from, to); empty when from >= to.
type lineRange struct {
	from, to int
}

// SetLineNumbers shows the line-number gutter at the text's left.
func (t *TextArea) SetLineNumbers(on bool) {
	if t.lineNumbers != on {
		t.lineNumbers = on
		t.InvalidateLayout()
	}
}

// LineNumbers reports SetLineNumbers.
func (t *TextArea) LineNumbers() bool { return t.lineNumbers }

// SetAutoIndent makes Enter start the new line with the current line's
// leading whitespace (GtkSourceView's auto-indent).
func (t *TextArea) SetAutoIndent(on bool) { t.autoIndent = on }

// AutoIndent reports SetAutoIndent.
func (t *TextArea) AutoIndent() bool { return t.autoIndent }

// SetHighlighter styles the text with h through scheme; a nil h paints
// it plain.
func (t *TextArea) SetHighlighter(h Highlighter, scheme TextScheme) {
	t.highlighter, t.scheme = h, scheme
	for i := range t.perLine {
		t.perLine[i].hl = hlLine{}
	}
	t.hlDirty = lineRange{0, len(t.lines)}
	t.Invalidate()
}

// SetScheme replaces the scheme, keeping the highlighter (a palette
// change).
func (t *TextArea) SetScheme(scheme TextScheme) {
	t.scheme = scheme
	t.Invalidate()
}

// SetVariants installs the faces bold and italic styles shape with
// (RichLabel's VariantFunc); without, they draw with the regular face.
func (t *TextArea) SetVariants(v VariantFunc) {
	t.variants = v
	t.Invalidate()
}

// gutterPad is the space each side of the line numbers, at scale 1.
const gutterPad = 4

// gutterWidth is the gutter's width: the widest line number and its
// padding, nothing without line numbers.
func (t *TextArea) gutterWidth() int {
	if !t.lineNumbers {
		return 0
	}
	digits := max(len(strconv.Itoa(len(t.lines))), 2)
	return int(float64(float64(digits)*t.font().ShapeRune('0', t.px()).Advance())+0.5) + 2*atScale(gutterPad)
}

// paintGutter draws each line's number, right-aligned in the gutter
// left of the text rect c, on the line's first row.
func (t *TextArea) paintGutter(cv *render.Canvas, c render.Rect, lineH int, fade func(render.Color) render.Color) {
	w := t.gutterWidth()
	if w == 0 {
		return
	}
	g := render.Rect{X: c.X - w - t.textNodeLeft(), Y: t.bounds.Y, W: w, H: t.bounds.H}
	col := Current().Border
	if st, ok := t.scheme["line-numbers"]; ok {
		if st.Background != 0 {
			cv.FillRect(g, st.Background)
		}
		if st.Color != 0 {
			col = st.Color
		}
	}
	prev := cv.PushClip(g)
	defer cv.PopClip(prev)
	numbered := -1
	first, last := visibleRows(cv, c.Y, lineH, len(t.rows), lineH)
	for i := first; i < last; i++ {
		r := t.rows[i]
		if r.line == numbered || r.startCol > 0 {
			continue
		}
		numbered = r.line
		sh := t.font().Shape(strconv.Itoa(r.line+1), t.px())
		y := c.Y + i*lineH
		baseline := y + int(float64((float64(lineH)-float64(sh.LineHeight()))/2)+sh.Ascent()+0.5)
		sh.Draw(cv, g.X+w-atScale(gutterPad)-int(sh.Advance()+0.5), baseline, fade(col))
	}
}

// textNodeLeft is the text node's left margin, border and padding,
// between the gutter and the text.
func (t *TextArea) textNodeLeft() int {
	return boxOf(t.text.style(&t.text), render.Insets{}).outer().Left
}

// restyleLines follows an edit that made lines start through end n
// lines, whose highlights the edit left unstyled: the unstyled range
// moves with the lines after the edit and grows to cover the n.
func (t *TextArea) restyleLines(start, end, n int) {
	d := t.hlDirty
	switch {
	case d.from >= d.to:
		d = lineRange{start, start}
	case d.to > end+1:
		d.to += n - (end + 1 - start)
	case d.to > start:
		d.to = start
	}
	t.hlDirty = lineRange{min(d.from, start), max(d.to, start+n)}
}

// updateHighlight brings the highlights up to the lines: from the first
// unstyled line, a line is styled again when it is unstyled or the
// state it starts in changed, and the walk stops at the first line past
// the unstyled range that starts in the state it was styled with.
func (t *TextArea) updateHighlight() {
	if t.highlighter == nil {
		return
	}
	d := t.hlDirty
	t.hlDirty = lineRange{}
	if d.from >= d.to {
		return
	}
	state := 0
	if d.from > 0 {
		state = t.perLine[d.from-1].hl.out
	}
	for i := d.from; i < len(t.lines); i++ {
		e := &t.perLine[i].hl
		if e.styled && e.in == state {
			if i >= d.to {
				return
			}
			state = e.out
			continue
		}
		spans, out := t.highlighter.Highlight(t.lines[i], state)
		*e = hlLine{in: state, out: out, spans: spans, styled: true}
		t.hlStyled++
		state = out
	}
}

// drawRow draws row r of line: plain, or span by span in the scheme's
// styles. A right-to-left line, and the line holding composing text
// (its columns are not the logical ones), draw plain.
func (t *TextArea) drawRow(cv *render.Canvas, r visualRow, line []rune, sh *render.ShapedText, px float64, rowX, baseline int, textCol render.Color, rtl bool, fade func(render.Color) render.Color) {
	hl := t.perLine[r.line].hl
	if t.highlighter == nil || rtl || !hl.styled || (t.composing() && r.line == t.peAt.line) {
		sh.Draw(cv, rowX, baseline, textCol)
		return
	}
	spanRow{
		line: line, from: r.startCol, to: r.endCol, spans: hl.spans, scheme: t.scheme,
		shaped: sh, x: rowX, baseline: baseline, color: textCol, fade: fade,
		face: t.schemeFace, px: px, dir: t.dir,
	}.draw(cv)
}

// schemeFace is the face a scheme style draws in: its bold or italic
// variant styled by the cascade when SetVariants gave them, else the
// text's own.
func (t *TextArea) schemeFace(st SchemeStyle) render.Font {
	if (st.Bold || st.Italic) && t.variants != nil {
		if f := t.variants(st.Bold, st.Italic); f != nil {
			return styledFaceOf(f, t.style(t), 0, 0)
		}
	}
	return t.font()
}

// enterIndent is what Enter adds after the newline: the current line's
// leading whitespace, up to the caret, with auto-indent on.
func (t *TextArea) enterIndent() string {
	if !t.autoIndent {
		return ""
	}
	c := t.clamp(t.cursor)
	line := t.lines[c.line]
	n := 0
	for n < len(line) && n < c.col && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return string(line[:n])
}

// followCaret pans the caret's line to a caret that moved, and owes the
// arrangement that scrolls it into view (revealCaret).
func (t *TextArea) followCaret() {
	t.panToCaret()
	if t.focused && (!t.revealedOK || t.caretPos() != t.revealed) {
		t.rearrange()
	}
}

// revealCaret keeps the caret showing in the nearest Scroll while the
// area is focused: after the caret moved, the next arrangement scrolls
// it into view (GtkTextView following its cursor). An unmoved caret
// leaves the scroll where the user put it.
func (t *TextArea) revealCaret() {
	if !t.focused || t.face == nil {
		return
	}
	c := t.caretPos()
	if t.revealedOK && c == t.revealed {
		return
	}
	t.revealed, t.revealedOK = c, true
	reveal(t, t.IMECursorRect(), false)
}

// appendStyleKids is the text node (styleKids).
func (t *TextArea) appendStyleKids(buf []Widget) []Widget { return append(buf, &t.text) }

// spanRow is a row of highlighted text to draw: runes [from, to) of
// line, shaped whole as shaped and drawn from x on baseline, span by
// span in the scheme's styles and faces, the runes no span styles in
// color.
type spanRow struct {
	line        []rune
	from, to    int
	spans       []TextSpan
	scheme      TextScheme
	shaped      *render.ShapedText
	x, baseline int
	color       render.Color
	fade        func(render.Color) render.Color
	face        func(SchemeStyle) render.Font
	px          float64
	dir         Direction
}

// ownColor is the fade of text drawn in the colors of its scheme.
func ownColor(c render.Color) render.Color { return c }

// disabledColor is the fade of text in a disabled widget.
func disabledColor(c render.Color) render.Color { return scaleAlpha(c, disabledFade) }

func (r spanRow) draw(cv *render.Canvas) {
	at := r.from
	segment := func(to int, st SchemeStyle) {
		if to <= at {
			return
		}
		col := r.color
		if st.Color != 0 {
			col = r.fade(st.Color)
		}
		x := r.x + int(r.shaped.CaretX(at-r.from)+0.5)
		r.face(st).ShapeDirRunes(r.line[at:to], r.px, r.dir).Draw(cv, x, r.baseline, col)
		at = to
	}
	for _, sp := range r.spans {
		if sp.End <= r.from || sp.Start >= r.to {
			continue
		}
		segment(max(sp.Start, r.from), SchemeStyle{})
		st, _ := r.scheme.Style(sp.Class)
		segment(min(sp.End, r.to), st)
	}
	segment(r.to, SchemeStyle{})
}

// CodeTabWidth is the columns a tab in code advances to the next stop
// of.
const CodeTabWidth = 4

// codeStateEvery is how many lines apart a CodeText keeps its
// highlighter's state.
const codeStateEvery = 64

// ExpandTabs appends s to dst as runes, each tab filled with spaces to
// the next stop of width columns, the columns counted from dst's length
// on entry.
func ExpandTabs(dst []rune, s string, width int) []rune {
	start := len(dst)
	for _, r := range s {
		if r != '\t' {
			dst = append(dst, r)
			continue
		}
		for n := width - (len(dst)-start)%width; n > 0; n-- {
			dst = append(dst, ' ')
		}
	}
	return dst
}

// CodeText is a block of code made ready to show, off the loop: its
// lines found (a newline ending the text ends its last line, and no
// text is one empty line), the widest line's columns, and, with a
// highlighter, the state it stands in at every codeStateEvery-th line,
// so a view styles any line by running the highlighter over fewer than
// codeStateEvery lines before it.
type CodeText struct {
	text string
	// starts are each line's first byte, and one past the text's end
	// plus one: line i is text[starts[i] : starts[i+1]-1].
	starts  []int
	columns int
	hl      Highlighter
	states  []int
}

// NewCodeText reads text as lines styled by hl, nil for plain text.
func NewCodeText(text string, hl Highlighter) *CodeText {
	text = strings.TrimSuffix(text, "\n")
	c := &CodeText{text: text, hl: hl, starts: []int{0}}
	for i := range len(text) {
		if text[i] == '\n' {
			c.starts = append(c.starts, i+1)
		}
	}
	c.starts = append(c.starts, len(text)+1)
	var rs []rune
	state := 0
	for i := range c.Lines() {
		rs = c.appendLine(rs[:0], i)
		c.columns = max(c.columns, len(rs))
		if hl == nil {
			continue
		}
		if i%codeStateEvery == 0 {
			c.states = append(c.states, state)
		}
		_, state = hl.Highlight(rs, state)
	}
	return c
}

// Lines is how many lines the text has, at least one.
func (c *CodeText) Lines() int { return len(c.starts) - 1 }

// Columns is the widest line's length in columns, tabs expanded.
func (c *CodeText) Columns() int { return c.columns }

// Text is the text as given, a newline ending it dropped.
func (c *CodeText) Text() string { return c.text }

// DisplayText is the text as the view shows it: each line's runes, tabs
// expanded and a carriage return dropped, joined by newlines.
func (c *CodeText) DisplayText() string {
	var b strings.Builder
	for i := range c.Lines() {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(string(c.appendLine(nil, i)))
	}
	return b.String()
}

// appendLine appends line i to dst as runes, a carriage return ending
// it dropped and its tabs expanded.
func (c *CodeText) appendLine(dst []rune, i int) []rune {
	return ExpandTabs(dst, strings.TrimSuffix(c.text[c.starts[i]:c.starts[i+1]-1], "\r"), CodeTabWidth)
}

// cut is the part of line i that shows in the columns [from, to), to the
// line's end for a negative to, its tabs as they are.
func (c *CodeText) cut(i, from, to int) string {
	line := strings.TrimSuffix(c.text[c.starts[i]:c.starts[i+1]-1], "\r")
	lo, hi, column := len(line), len(line), 0
	for at, r := range line {
		if column >= from && at < lo {
			lo = at
		}
		if to >= 0 && column >= to {
			hi = at
			break
		}
		column++
		if r == '\t' {
			column += (CodeTabWidth - column%CodeTabWidth) % CodeTabWidth
		}
	}
	return line[min(lo, hi):hi]
}

// codeHeld caps the shaped lines a CodeLines keeps between paints.
const codeHeld = 256

// codePanStep is how far a wheel step pans a CodeLines sideways, at
// scale 1.
const codePanStep = 40

// heldLine is one line a CodeLines shaped: its runes, the highlighter's
// spans over them, and the line shaped whole in face at px.
type heldLine struct {
	line   int
	runes  []rune
	spans  []TextSpan
	shaped *render.ShapedText
	face   render.Font
	px     float64
}

// baseline is how far below the top of a row lineH high the line's text
// stands.
func (h *heldLine) baseline(lineH int) int {
	return int(math.Round(float64(lineH-h.shaped.LineHeight())/2)) + int(math.Round(h.shaped.Ascent()))
}

// band is where the runes [from, to) of the line stand in a row lineH
// high whose text begins at at; empty for none.
func (h *heldLine) band(from, to int, at Point, lineH int) render.Rect {
	if from >= to {
		return render.Rect{}
	}
	cs := h.shaped.CaretPositions()
	x0, x1 := at.X+int(math.Round(cs[from])), at.X+int(math.Round(cs[to]))
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	return render.Rect{X: x0, Y: at.Y, W: x1 - x0, H: lineH}
}

// codeCursor shapes and highlights the lines of a CodeText as they are
// asked for, and keeps the last ones.
type codeCursor struct {
	text     *CodeText
	held     []heldLine
	lexLine  int
	lexState int
	runes    []rune
	// shapes and lexes count the lines shaped and the lines handed to
	// the highlighter: the work a paint does, which tests gate.
	shapes, lexes int
}

func (c *codeCursor) show(text *CodeText) {
	c.text, c.held = text, c.held[:0]
	c.lexLine, c.lexState = 0, 0
}

// line is line i shaped and highlighted, from what the last paints kept
// when it still holds.
func (c *codeCursor) line(i int, tf TextFace) *heldLine {
	face, px := tf.Font, tf.Px
	for k := range c.held {
		if h := &c.held[k]; h.line == i && h.face == face && h.px == px {
			return h
		}
	}
	if len(c.held) >= codeHeld {
		c.held = append(c.held[:0], c.held[codeHeld/2:]...)
	}
	rs := c.text.appendLine(nil, i)
	c.shapes++
	c.held = append(c.held, heldLine{line: i, runes: rs, spans: c.spansOf(i, rs), shaped: face.ShapeDirRunes(rs, px, DirectionLTR), face: face, px: px})
	return &c.held[len(c.held)-1]
}

// spansOf is line i's spans: the highlighter runs on from where it
// stands, or from the nearest state kept at or before i when that is
// nearer.
func (c *codeCursor) spansOf(i int, rs []rune) []TextSpan {
	t := c.text
	if t.hl == nil {
		return nil
	}
	if k := i / codeStateEvery; c.lexLine > i || k*codeStateEvery > c.lexLine {
		c.lexLine, c.lexState = k*codeStateEvery, t.states[k]
	}
	for c.lexLine < i {
		c.runes = t.appendLine(c.runes[:0], c.lexLine)
		c.lexes++
		_, c.lexState = t.hl.Highlight(c.runes, c.lexState)
		c.lexLine++
	}
	c.lexes++
	spans, end := t.hl.Highlight(rs, c.lexState)
	c.lexLine, c.lexState = i+1, end
	return spans
}

// CodeLines shows a CodeText read-only, as a block of code in a page
// shows: a line a row in the monospace family (the stylesheet's
// font-family, else monospace), never wrapping, styled through a
// TextScheme. Its height is its lines' and is known without shaping
// one; a paint shapes and highlights only the lines it reaches, so a
// block of thousands of lines costs what its visible lines cost. It
// asks for no width: a line wider than the block pans sideways under a
// horizontal wheel or touchpad, a bar along its foot while the pointer
// is over it, and up-and-down scrolling goes on to what scrolls the
// block.
type CodeLines struct {
	node
	face    render.Font
	sizePx  float64
	scheme  TextScheme
	pan     sidePan
	hovered bool
	lines   codeCursor
	// selStart/selEnd bound the highlighted rune range of the text as
	// shown (DisplayText) while selOn; selCtl hands the block's presses
	// to a view selecting across its parts.
	selStart, selEnd int
	selOn            bool
	selCtl           SelectionController
	sel              *TextSelection
}

// NewCodeLines shows text in tf's monospace family.
func NewCodeLines(tf TextFace, text *CodeText) *CodeLines {
	face, px := tf.Font, tf.Px
	c := &CodeLines{face: requireFace("widget.NewCodeLines", face), sizePx: px}
	c.sel = NewTextSelection(c)
	c.SetText(text)
	return c
}

func (c *CodeLines) elementName() (Widget, string) { return c, "codelines" }

// SetText shows text, nil for one empty line, panned back to its start.
func (c *CodeLines) SetText(text *CodeText) {
	if text == nil {
		text = NewCodeText("", nil)
	}
	c.lines.show(text)
	c.pan = sidePan{}
	c.InvalidateLayout()
}

// Text is the text shown.
func (c *CodeLines) Text() *CodeText { return c.lines.text }

// SetScheme colors the highlighter's spans through scheme.
func (c *CodeLines) SetScheme(scheme TextScheme) {
	c.scheme = scheme
	c.Invalidate()
}

// Shaped is how many lines the view has shaped, and Lexed how many it
// has handed its highlighter, since it was made.
func (c *CodeLines) Shaped() int { return c.lines.shapes }

// Lexed is how many lines the view has handed its highlighter.
func (c *CodeLines) Lexed() int { return c.lines.lexes }

// Pan is how far the lines are panned sideways.
func (c *CodeLines) Pan() int { return c.pan.x }

func (c *CodeLines) px() float64 { return fontPx(c.style(c), c.sizePx) }

// monospaceFamily is the generic family of text in columns.
const monospaceFamily = "monospace"

// monoFamily is the family code and terminals set in under v: the one
// the stylesheet declares for the widget itself, else monospace.
func monoFamily(v *style.Values) string {
	if v.Declares(style.PropFontFamily) {
		return v.FontFamily
	}
	return monospaceFamily
}

// monoFace is monoFamily's face at weight and px, styled by the cascade;
// base when the family resolves to none.
func monoFace(base render.Font, v *style.Values, weight int, px float64) render.Font {
	if f, ok := resolveFace(monoFamily(v), weight, base); ok {
		base = f
	}
	return styledFaceOf(base, v, weight, int(px))
}

// faceAt is the family's face at weight.
func (c *CodeLines) faceAt(weight int) render.Font {
	return monoFace(c.face, c.style(c), weight, c.px())
}

// schemeFace is the face a scheme style sets in: the family's bold for
// a bold style, its regular face else.
func (c *CodeLines) schemeFace(st SchemeStyle) render.Font {
	if st.Bold {
		return c.faceAt(weightBold)
	}
	return c.faceAt(0)
}

func (c *CodeLines) lineHeight() int { return c.faceAt(0).Shape("lg", c.px()).LineHeight() }

// Measure asks for no width and for every line's height.
func (c *CodeLines) Measure(axis Axis, forSize int) Sizes {
	if s, ok := c.measureHit(axis, forSize); ok {
		return s
	}
	v := c.style(c)
	return c.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, func(axis Axis, _ int) Sizes {
		if axis == Row {
			return Sizes{}
		}
		return FixedSizes(c.lines.text.Lines() * c.lineHeight())
	}))
}

// Arrange records the block's rect, its pan held within its widest
// line.
func (c *CodeLines) Arrange(r render.Rect) {
	border, _ := boxRects(boxOf(c.style(c), render.Insets{}), r)
	c.node.Arrange(border)
	c.pan.x = min(c.pan.x, c.panMax())
}

// content is the box the lines set in.
func (c *CodeLines) content() render.Rect {
	b := boxOf(c.style(c), render.Insets{})
	return b.padding.Shrink(b.border.Shrink(c.bounds))
}

// panMax is how far the widest line pans: its columns at the width of
// a digit, less the block's width.
func (c *CodeLines) panMax() int {
	col := c.faceAt(0).Shape("0", c.px()).Advance()
	return max(0, int(math.Ceil(float64(c.lines.text.Columns())*col))-c.content().W)
}

// Paint draws the lines the canvas's clip reaches, panned, and the pan
// bar while the pointer is over a block that pans.
func (c *CodeLines) Paint(cv *render.Canvas) {
	v := c.style(c)
	if pickc(0, v, style.PropBackgroundColor, 0) != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, c.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, 0))
	}
	box := c.content()
	prev := cv.PushClip(box)
	defer cv.PopClip(prev)
	shown := cv.UnmapRect(prev.Intersect(cv.MapRect(box)))
	lineH := c.lineHeight()
	if lineH <= 0 || shown.Empty() {
		return
	}
	color := textInk(0, v)
	if st, ok := c.scheme["text"]; ok && st.Color != 0 {
		color = st.Color
	}
	face, px := c.faceAt(0), c.px()
	first := max(0, (shown.Y-1-box.Y)/lineH)
	last := min(c.lines.text.Lines()-1, (shown.Y+shown.H+1-box.Y)/lineH)
	selStart, selEnd, selOn := c.selection()
	var fill, ink render.Color
	if selOn {
		fill, ink = c.sel.Colors()
	}
	for i := first; i <= last; i++ {
		h := c.lines.line(i, TextFace{Font: face, Px: px})
		y := box.Y + i*lineH
		baseline := y + h.baseline(lineH)
		var band render.Rect
		if selOn {
			from := c.lineStart(i)
			band = h.band(max(selStart-from, 0), min(selEnd-from, len(h.runes)), Point{X: box.X - c.pan.x, Y: y}, lineH)
			cv.FillRect(band, fill)
		}
		row := spanRow{
			line: h.runes, from: 0, to: len(h.runes), spans: h.spans, scheme: c.scheme,
			shaped: h.shaped, x: box.X - c.pan.x, baseline: baseline, color: color,
			fade: ownColor, face: c.schemeFace, px: px,
		}
		row.draw(cv)
		if ink != 0 && !band.Empty() {
			clip := cv.PushClip(band)
			row.color, row.fade = ink, func(render.Color) render.Color { return ink }
			row.draw(cv)
			cv.PopClip(clip)
		}
	}
	if c.hovered {
		c.pan.paintBar(cv, box, c.panMax(), color)
	}
}

// The pan bar: its thickness at scale 1 and how strongly it shows the
// text color.
const (
	codeBarPx    = 4
	codeBarAlpha = 0.5
)

// sidePan is how far lines wider than their view are panned, which their
// widget does itself while what scrolls it takes up-and-down scrolling.
type sidePan struct {
	x    int
	frac float64
}

// by pans dx pixels on, within most, and reports whether it moved.
func (p *sidePan) by(dx, most int) bool {
	to := min(max(p.x+dx, 0), most)
	moved := to != p.x
	p.x = to
	return moved
}

// pixels pans by a touchpad's pixels.
func (p *sidePan) pixels(dx float64, most int) bool {
	p.frac += dx
	step := int(p.frac)
	p.frac -= float64(step)
	return p.by(step, most)
}

// paintBar draws where the pan stands along the foot of box, nothing
// where all of it shows.
func (p *sidePan) paintBar(cv *render.Canvas, box render.Rect, most int, color render.Color) {
	if most <= 0 {
		return
	}
	bar := lengths().Px(codeBarPx)
	track := render.Rect{X: box.X, Y: box.Y + box.H - bar, W: box.W, H: bar}
	thumbW := max(box.W*box.W/(box.W+most), bar*4)
	thumbX := track.X + (track.W-thumbW)*p.x/most
	cv.RoundedRect(render.Rect{X: thumbX, Y: track.Y, W: thumbW, H: track.H}, bar/2, scaleAlpha(color, codeBarAlpha))
}

// outerScroller is the nearest widget above w that scrolls.
func outerScroller(w Widget) Widget {
	for p := parentOf(w); p != nil; p = parentOf(p) {
		if _, ok := p.(ScrollHandler); ok {
			return p
		}
	}
	return nil
}

// scrollOuter hands wheel steps up or down to what scrolls w.
func scrollOuter(w Widget, dy int) {
	if o, ok := outerScroller(w).(ScrollHandler); ok && dy != 0 {
		o.ScrollBy(0, dy)
	}
}

// scrollOuterPixels hands a touchpad's pixels up or down to what scrolls
// w.
func scrollOuterPixels(w Widget, dy float64) {
	if dy == 0 {
		return
	}
	switch o := outerScroller(w).(type) {
	case PixelScroller:
		o.ScrollPixels(0, dy)
	case ScrollHandler:
		o.ScrollBy(0, int(dy/float64(scrollStep())))
	}
}

// endScrollOuter hands the end of a finger scroll to what scrolls w,
// which glides on.
func endScrollOuter(w Widget) {
	if o, ok := outerScroller(w).(ScrollEnder); ok {
		o.ScrollEnd()
	}
}

// ScrollBy pans the lines by horizontal wheel steps and hands vertical
// ones to what scrolls the block.
func (c *CodeLines) ScrollBy(dx, dy int) {
	if c.pan.by(dx*atScale(codePanStep), c.panMax()) {
		c.Invalidate()
	}
	scrollOuter(c, dy)
}

// ScrollPixels pans the lines by a touchpad's horizontal pixels and
// hands the vertical ones to what scrolls the block.
func (c *CodeLines) ScrollPixels(dx, dy float64) {
	if c.pan.pixels(dx, c.panMax()) {
		c.Invalidate()
	}
	scrollOuterPixels(c, dy)
}

// ScrollEnd hands the end of a finger scroll to what scrolls the block.
func (c *CodeLines) ScrollEnd() { endScrollOuter(c) }

// SetHovered shows the pan bar while the pointer is over the block.
func (c *CodeLines) SetHovered(on bool) {
	if c.hovered != on {
		c.hovered = on
		c.Invalidate()
	}
}

// HitTest makes the block the leaf the pointer lands on.
func (c *CodeLines) HitTest(p Point) Widget { return c.HitLeaf(c, p) }

// Role implements Roleer: read-only text of many lines.
func (c *CodeLines) Role() Role { return RoleTextArea }

// SetSelectionController makes the block's presses, drags, clicks and
// selected text go to ctl, a view holding one selection across its
// parts.
func (c *CodeLines) SetSelectionController(ctl SelectionController) { c.selCtl = ctl }

// PressAt hands the press to the selection controller.
func (c *CodeLines) PressAt(p Point) {
	if c.selCtl != nil {
		c.selCtl.SelectPress(p)
	}
}

// DragMove hands the drag to the selection controller.
func (c *CodeLines) DragMove(p Point) {
	if c.selCtl != nil {
		c.selCtl.SelectDrag(p)
	}
}

// ClickAt hands the click to the selection controller.
func (c *CodeLines) ClickAt(p Point) {
	if c.selCtl != nil {
		c.selCtl.SelectClick(p)
	}
}

// TakesClickAt takes the click only while a controller holds the
// selection.
func (c *CodeLines) TakesClickAt(Point) bool { return c.selCtl != nil }

// SetSelection highlights runes [start, end) of the shown text,
// clamped; an empty range paints nothing.
func (c *CodeLines) SetSelection(start, end int) {
	n := c.runeLen()
	c.selStart, c.selEnd = max(0, min(start, n)), max(0, min(end, n))
	c.selOn = true
	c.Invalidate()
}

// ClearSelection drops the highlight.
func (c *CodeLines) ClearSelection() {
	if !c.selOn {
		return
	}
	c.selOn = false
	c.Invalidate()
}

// selection is the ordered selected range and whether it is non-empty.
func (c *CodeLines) selection() (start, end int, on bool) {
	if !c.selOn {
		return 0, 0, false
	}
	start, end = c.selStart, c.selEnd
	if start > end {
		start, end = end, start
	}
	return start, end, start < end
}

// SelectedText is the selected runes and whether any are selected; the
// controller's text when one holds the selection.
func (c *CodeLines) SelectedText() (string, bool) {
	if c.selCtl != nil {
		return c.selCtl.SelectedText()
	}
	start, end, on := c.selection()
	if !on {
		return "", false
	}
	return string([]rune(c.lines.text.DisplayText())[start:end]), true
}

// RuneAt maps a point to its rune offset in the shown text: the line
// under it, then the caret nearest its x after the pan.
func (c *CodeLines) RuneAt(p Point) int {
	box, lineH := c.content(), c.lineHeight()
	if lineH <= 0 || c.lines.text.Lines() == 0 {
		return 0
	}
	i := min(max((p.Y-box.Y)/lineH, 0), c.lines.text.Lines()-1)
	h := c.lines.line(i, TextFace{Font: c.faceAt(0), Px: c.px()})
	return c.lineStart(i) + caretIn(h.shaped, float64(box.X-c.pan.x), p.X)
}

// lineStart is line i's first rune offset in the shown text.
func (c *CodeLines) lineStart(i int) int {
	n := 0
	for k := range i {
		n += len(c.lines.text.appendLine(nil, k)) + 1
	}
	return n
}

// runeLen is how many runes the shown text holds.
func (c *CodeLines) runeLen() int {
	n := max(c.lines.text.Lines()-1, 0)
	for i := range c.lines.text.Lines() {
		n += len(c.lines.text.appendLine(nil, i))
	}
	return n
}
