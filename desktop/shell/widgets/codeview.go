package widgets

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// CodeLineClass is the class a line of code sets under: the
// stylesheet's code font.
const CodeLineClass = "code-view-line"

const (
	// codeLineBytes cuts a line longer than this: a pane shows a few
	// hundred characters of one, and a minified file is one line.
	codeLineBytes = 4096
	// codeGutterDigits is the gutter's least width, in digits.
	codeGutterDigits = 2
	// codeWheelLines is the lines a wheel notch scrolls.
	codeWheelLines = 3
)

// codeRole is one color the highlighting paints with, which the
// stylesheet gives through the role's class, and the style ids it
// colors. The ids follow the scheme fallbacks (def:decimal to
// def:number to def:constant), so each names only where a family
// starts.
type codeRole struct {
	class        string
	ids          []string
	bold, italic bool
}

// codeRoles are the palette's roles: comments muted, keywords in the
// accent, types blue, strings green, constants yellow, and escapes,
// preprocessor lines, errors and removed lines red.
var codeRoles = [...]codeRole{
	{class: "hl-comment", ids: []string{"def:comment", "def:net-address", "def:blockquote-marker", "def:thematic-break"}, italic: true},
	{class: "hl-keyword", ids: []string{"def:keyword", "def:statement", "def:heading", "def:list-marker"}, bold: true},
	{class: "hl-type", ids: []string{"def:type", "def:identifier", "def:link-text"}},
	{class: "hl-string", ids: []string{"def:string", "def:character", "def:inline-code", "def:preformatted-section", "def:inserted"}},
	{class: "hl-constant", ids: []string{"def:constant"}},
	{class: "hl-special", ids: []string{"def:special-char", "def:preprocessor", "def:error", "def:deleted"}},
}

// CodeView shows text as bat does: line numbers in a gutter and tokens
// colored from the theme's palette, and scrolls it up and down (wheel,
// touchpad, PageUp and PageDown). Only the lines in view are found,
// highlighted and laid out, so a large file costs a pane's worth; a
// scroll moves the pixels on show and binds only the lines it brings
// into view, the row widgets pooled and rebound as lines come and go.
type CodeView struct {
	widget.Base
	font render.Font
	px   float64
	// text and name are what shows and the file it came from.
	text, name string
	hl         widget.Highlighter
	// lines are the [start, end) byte ranges of the lines found so far,
	// next where finding goes on, -1 past the text's end.
	lines [][2]int
	next  int
	// states are the highlighter's state at the start of each line
	// highlighted so far and the one after it.
	states []int
	// gen counts the text and palette changes a row's binding answers to.
	gen uint64
	// top is the first line in view and into how far it starts above the
	// view, which a scroll moves; pxFrac is touchpad scrolling short of a
	// device grid step, kept for the next.
	top, into int
	pxFrac    float64
	// view is the box the lines lay out in, lineH a line's height, digits
	// the gutter's width in digits, and gutterW, gap and codeW the
	// gutter's, the gap's and the code's widths.
	view                render.Rect
	lineH, digits       int
	gutterW, gap, codeW int
	// bound are the rows on show, of consecutive lines from the top;
	// fresh those bound to lines a scroll brings into view before it lays
	// them out; free the rows bound to no line in view; spare the buffer
	// the next layout's bound fill.
	bound, fresh, free, spare []*codeRow
	shown                     []widget.Widget
	kids                      []widget.Widget
	// scheme reads the roles' colors from the stylesheet, gutter
	// measures the gutter's digits, and more says, after the last line,
	// that the text goes on past what it holds.
	scheme *CodeScheme
	gutter *widget.Label
	more   *widget.Label
	// highlighted counts the lines handed to the highlighter: the work the
	// tests gate.
	highlighted int
	runes       []rune
	markup      []byte
}

// codeRow is one line: its number and its text.
type codeRow struct {
	num  *widget.Label
	code *widget.RichLabel
	line int
	gen  uint64
}

// NewCodeView is an empty code view setting text at px.
func NewCodeView(font render.Font, px float64) *CodeView {
	c := &CodeView{font: font, px: px, next: -1}
	c.AddClass("code-view")
	c.scheme = NewCodeScheme()
	c.gutter = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	c.gutter.AddClass("code-view-gutter")
	c.gutter.SetVisible(false)
	c.more = widget.NewLabel(widget.TextFace{Font: font, Px: px}, "", 0)
	c.more.AddClass(css.Caption, css.DimLabel)
	c.more.SetWrap(true)
	widget.SetParents(c, c.more)
	return c
}

// SetText shows text from its first line, highlighted as the language
// its name, #! line or modeline says, plain when none does.
func (c *CodeView) SetText(text, name string) {
	c.text, c.name = text, name
	c.hl, _ = highlight.Detect(name, text)
	c.lines = c.lines[:0]
	c.next = 0
	c.states = append(c.states[:0], 0)
	c.digits = max(len(strconv.Itoa(strings.Count(text, "\n")+1)), codeGutterDigits)
	c.top, c.into, c.pxFrac = 0, 0, 0
	c.release(c.bound, nil)
	c.bound = c.bound[:0]
	c.gen++
	c.InvalidateLayout()
}

// SetMore shows note after the last line, saying the text goes on past
// what the view holds; "" shows none.
func (c *CodeView) SetMore(note string) {
	if c.more.Text() == note {
		return
	}
	c.more.SetText(note)
	c.InvalidateLayout()
}

// Text is the text shown.
func (c *CodeView) Text() string { return c.text }

// Name is the file name the text was highlighted for.
func (c *CodeView) Name() string { return c.name }

// HexColor is c as a #rrggbb markup color.
func HexColor(c render.Color) string {
	return fmt.Sprintf("#%02x%02x%02x", c.R(), c.G(), c.B())
}

// line is line i's byte range, found as far as i and no further; false
// past the text's end.
func (c *CodeView) line(i int) (start, end int, ok bool) {
	for len(c.lines) <= i && c.next >= 0 {
		start := c.next
		nl := strings.IndexByte(c.text[start:], '\n')
		end := len(c.text)
		c.next = -1
		if nl >= 0 {
			end = start + nl
			c.next = end + 1
		}
		if start == len(c.text) && nl < 0 {
			break
		}
		c.lines = append(c.lines, [2]int{start, end})
	}
	if i >= len(c.lines) {
		return 0, 0, false
	}
	return c.lines[i][0], c.lines[i][1], true
}

// lineRunes is line i as runes, cut to codeLineBytes, a carriage return
// dropped and tabs expanded to their stops.
func (c *CodeView) lineRunes(i int) []rune {
	start, end, _ := c.line(i)
	s := strings.TrimSuffix(c.text[start:end], "\r")
	if len(s) > codeLineBytes {
		s = strings.ToValidUTF8(s[:codeLineBytes], "")
	}
	c.runes = widget.ExpandTabs(c.runes[:0], s, widget.CodeTabWidth)
	return c.runes
}

// lineSpans is line i's runes and their spans. The lines before it are
// highlighted first when they have not been: a construct spanning lines
// carries its state forward.
func (c *CodeView) lineSpans(i int) ([]rune, []widget.TextSpan) {
	if c.hl == nil {
		return c.lineRunes(i), nil
	}
	for k := len(c.states) - 1; k < i; k++ {
		c.highlighted++
		_, end := c.hl.Highlight(c.lineRunes(k), c.states[k])
		c.states = append(c.states, end)
	}
	rs := c.lineRunes(i)
	c.highlighted++
	spans, end := c.hl.Highlight(rs, c.states[i])
	if len(c.states) == i+1 {
		c.states = append(c.states, end)
	}
	return rs, spans
}

// restyle reads the roles' colors from the stylesheet; true when the
// palette changed, which binds every row again.
func (c *CodeView) restyle() bool {
	if _, changed := c.scheme.Read(); !changed {
		return false
	}
	c.gen++
	return true
}

// bind shows line i in row, unless it already shows it for this text
// and palette.
func (c *CodeView) bind(row *codeRow, i int) {
	if row.line == i && row.gen == c.gen {
		return
	}
	row.line, row.gen = i, c.gen
	row.num.SetText(strconv.Itoa(i + 1))
	rs, spans := c.lineSpans(i)
	c.markup = c.appendMarkup(c.markup[:0], rs, spans)
	row.code.SetMarkup(string(c.markup))
}

// appendMarkup is line rs in lys-ui markup, each span in its scheme
// style and the rest in the text's own color.
func (c *CodeView) appendMarkup(dst []byte, rs []rune, spans []widget.TextSpan) []byte {
	at := 0
	plain := func(to int) {
		for _, r := range rs[at:to] {
			dst = appendEscapedRune(dst, r)
		}
		at = to
	}
	for _, sp := range spans {
		plain(sp.Start)
		st, ok := c.scheme.scheme.Style(sp.Class)
		if !ok {
			plain(sp.End)
			continue
		}
		dst = append(dst, "<span"...)
		if st.Color != 0 {
			dst = append(dst, ` foreground="`...)
			dst = append(dst, HexColor(st.Color)...)
			dst = append(dst, '"')
		}
		if st.Bold {
			dst = append(dst, ` weight="bold"`...)
		}
		if st.Italic {
			dst = append(dst, ` style="italic"`...)
		}
		dst = append(dst, '>')
		plain(sp.End)
		dst = append(dst, "</span>"...)
	}
	plain(len(rs))
	return dst
}

// appendEscapedRune appends r escaped for lys-ui markup, as appendEscaped
// does a string.
func appendEscapedRune(dst []byte, r rune) []byte {
	switch r {
	case '&':
		return append(dst, "&amp;"...)
	case '<':
		return append(dst, "&lt;"...)
	case '>':
		return append(dst, "&gt;"...)
	case '\'':
		return append(dst, "&apos;"...)
	case '"':
		return append(dst, "&quot;"...)
	}
	return utf8.AppendRune(dst, r)
}

// newRow is a row bound to no line, parented at once, so the
// stylesheet reaches it before it is first measured.
func (c *CodeView) newRow() *codeRow {
	r := &codeRow{line: -1}
	r.num = widget.NewLabel(widget.TextFace{Font: c.font, Px: c.px}, "", 0)
	r.num.AddClass("code-view-gutter")
	r.num.SetAlignment(render.AlignEnd)
	r.code = widget.NewRichLabel(widget.TextFace{Font: c.font, Px: c.px}, "", 0)
	r.code.AddClass(CodeLineClass)
	r.code.SetWrap(true)
	widget.SetParents(c, r.num, r.code)
	return r
}

// rowFor is the row showing line i, bound now when it was not: the row
// on show for it, one a scroll bound to it already, else a free one.
func (c *CodeView) rowFor(i int) *codeRow {
	r := c.heldRow(i)
	c.bind(r, i)
	return r
}

func (c *CodeView) heldRow(i int) *codeRow {
	if len(c.bound) > 0 {
		if k := i - c.bound[0].line; k >= 0 && k < len(c.bound) {
			return c.bound[k]
		}
	}
	for _, r := range c.fresh {
		if r.line == i {
			return r
		}
	}
	var r *codeRow
	if n := len(c.free); n > 0 {
		r, c.free = c.free[n-1], c.free[:n-1]
	} else {
		r = c.newRow()
	}
	c.fresh = append(c.fresh, r)
	return r
}

// release frees the rows of rows that kept, rows of consecutive lines,
// does not show.
func (c *CodeView) release(rows, kept []*codeRow) {
	first, end := 0, 0
	if len(kept) > 0 {
		first = kept[0].line
		end = first + len(kept)
	}
	for _, r := range rows {
		if r.line < first || r.line >= end {
			c.free = append(c.free, r)
		}
	}
}

// codeItem is what stands at a place in the text's column: a line, the
// note after the last, or nothing.
type codeItem uint8

const (
	codeNone codeItem = iota
	codeLine
	codeMore
)

// item is what stands at place i: line i, or past the last line the
// note, when there is one.
func (c *CodeView) item(i int) codeItem {
	if _, _, ok := c.line(i); ok {
		return codeLine
	}
	if i == len(c.lines) && c.more.Text() != "" {
		return codeMore
	}
	return codeNone
}

// heightAt is the height of what stands at place i, which item reports.
func (c *CodeView) heightAt(i int) int {
	w := widget.Widget(c.more)
	if c.item(i) == codeLine {
		w = c.rowFor(i).code
	}
	return max(w.Measure(widget.Column, c.codeW).Nat, c.lineH)
}

// advance is top and into moved d pixels on, held at the text's start,
// and how far that moved.
func (c *CodeView) advance(top, into, d int) (int, int, int) {
	into += d
	moved := d
	for into < 0 && top > 0 {
		top--
		into += c.heightAt(top)
	}
	if into < 0 {
		moved -= into
		into = 0
	}
	for c.item(top+1) != codeNone {
		h := c.heightAt(top)
		if into < h {
			break
		}
		into -= h
		top++
	}
	return top, into, moved
}

// backOff is top and into moved back so the text's end, when it ends
// above the view's, stands at it, to within a device grid step, and how
// far that moved.
func (c *CodeView) backOff(top, into int) (int, int, int) {
	y := -into
	for i := top; y < c.view.H && c.item(i) != codeNone; i++ {
		y += c.heightAt(i)
	}
	g := widget.DeviceGrid(c)
	short := (c.view.H - y) / g * g
	if short <= 0 {
		return top, into, 0
	}
	return c.advance(top, into, -short)
}

// scrollBy scrolls dy logical pixels on, down the text for a positive
// dy, in whole device grid steps of at most the view's height, held at
// the text's ends, the pixels on show moving with it. It reports
// whether the text moved.
func (c *CodeView) scrollBy(dy int) bool {
	if c.lineH <= 0 || c.text == "" || c.view.H <= 0 {
		return false
	}
	g := widget.DeviceGrid(c)
	dy = max(-c.view.H, min(c.view.H, dy)) / g * g
	if dy == 0 {
		return false
	}
	top, into, moved := c.advance(c.top, c.into, dy)
	top, into, back := c.backOff(top, into)
	if moved += back; moved == 0 {
		return false
	}
	c.ScrollShift(0, -moved, func() {
		c.top, c.into = top, into
		c.layoutRows()
	})
	return true
}

// ScrollBy scrolls codeWheelLines lines a wheel notch.
func (c *CodeView) ScrollBy(_, dy int) { c.scrollBy(dy * codeWheelLines * c.lineH) }

// ScrollPixels scrolls a touchpad's pixels, the part short of a device
// grid step kept for the next.
func (c *CodeView) ScrollPixels(_, dy float64) {
	c.pxFrac += dy
	g := widget.DeviceGrid(c)
	step := int(c.pxFrac) / g * g
	c.pxFrac -= float64(step)
	c.scrollBy(step)
}

// PageDown scrolls a view's height but a line down the text, reporting
// whether it moved.
func (c *CodeView) PageDown() bool { return c.scrollBy(c.page()) }

// PageUp scrolls a view's height but a line up the text, reporting
// whether it moved.
func (c *CodeView) PageUp() bool { return c.scrollBy(-c.page()) }

func (c *CodeView) page() int { return max(c.view.H-c.lineH, c.lineH) }

// Measure is flexible: the pane gives the view its room.
func (c *CodeView) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

// Arrange lays out the lines in view from the scroll's top line, held so
// the text's end does not stand above the view's.
func (c *CodeView) Arrange(r render.Rect) {
	c.ArrangeSelf(r)
	c.SetScrollView(r)
	c.setKids()
	c.restyle()
	c.view = r
	c.lineH = c.gutter.Measure(widget.Column, -1).Nat
	if c.lineH <= 0 || c.text == "" {
		c.release(c.bound, nil)
		c.bound = c.bound[:0]
		c.shown = c.shown[:0]
		c.setKids()
		return
	}
	if len(c.gutter.Text()) != c.digits {
		c.gutter.SetText(strings.Repeat("0", c.digits))
	}
	c.gutterW = c.gutter.Measure(widget.Row, -1).Nat
	c.gap = c.lineH / 2
	c.codeW = max(r.W-c.gutterW-c.gap, 1)
	c.top, c.into, _ = c.backOff(c.top, c.into)
	c.layoutRows()
}

// layoutRows binds and lays out the lines in view, from top, into pixels
// above the view, and the note after the last line when it comes into
// view; the rows no longer in view go free.
func (c *CodeView) layoutRows() {
	r := c.view
	next := c.spare[:0]
	c.shown = c.shown[:0]
	y := r.Y - c.into
	codeX := r.X + c.gutterW + c.gap
	for i := c.top; y < r.Y+r.H; i++ {
		item := c.item(i)
		if item == codeNone {
			break
		}
		h := c.heightAt(i)
		if item == codeMore {
			widget.ArrangeOwn(c.more, render.Rect{X: codeX, Y: y, W: c.codeW, H: h})
			c.shown = append(c.shown, c.more)
			break
		}
		row := c.rowFor(i)
		widget.ArrangeOwn(row.num, render.Rect{X: r.X, Y: y, W: c.gutterW, H: c.lineH})
		widget.ArrangeOwn(row.code, render.Rect{X: codeX, Y: y, W: c.codeW, H: h})
		c.shown = append(c.shown, row.num, row.code)
		next = append(next, row)
		y += h
	}
	c.release(c.bound, next)
	c.release(c.fresh, next)
	c.fresh = c.fresh[:0]
	c.spare, c.bound = c.bound, next
	c.setKids()
}

// setKids makes the rows shown, the scheme's probes and the gutter's
// measure the view's children: every widget the cascade reaches.
func (c *CodeView) setKids() {
	c.kids = append(c.kids[:0], c.shown...)
	c.kids = append(c.kids, c.scheme.Widget(), c.gutter)
	widget.SetParents(c, c.kids...)
}

// ArrangeRoot mirrors Arrange for the root path.
func (c *CodeView) ArrangeRoot(r render.Rect) { c.Arrange(r) }

// Paint paints the rows shown, clipped to the view. A palette that
// changed since they were bound lays them out again for the next frame.
func (c *CodeView) Paint(cv *render.Canvas) {
	if c.restyle() {
		c.InvalidateLayout()
	}
	c.PaintView(cv, func(cv *render.Canvas) {
		for _, w := range c.shown {
			widget.PaintChild(cv, w)
		}
	})
}

// Children are the rows shown, the scheme's probes and the gutter's
// measure.
func (c *CodeView) Children() []widget.Widget { return c.kids }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (c *CodeView) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, c.Children()...)
}

// HitTest makes the view the leaf the pointer lands on.
func (c *CodeView) HitTest(p widget.Point) widget.Widget { return c.HitLeaf(c, p) }

// CodeScheme reads the palette's highlighting roles from the stylesheet
// into the TextScheme code is colored through: hidden probes carrying
// each role's class under a code-view node, which the cascade reaches
// once its widget stands in a tree under the stylesheet. A code view and
// any other code shown under the same stylesheet color alike through it.
type CodeScheme struct {
	box    *widget.Box
	probes [len(codeRoles)]*widget.Box
	linked bool
	colors [len(codeRoles)]render.Color
	scheme widget.TextScheme
}

// NewCodeScheme is a scheme not read yet.
func NewCodeScheme() *CodeScheme {
	s := &CodeScheme{box: widget.NewBox(widget.Row, 0, 0)}
	s.box.AddClass("code-view")
	for i, r := range codeRoles {
		s.probes[i] = widget.NewBox(widget.Row, 0, 0)
		s.probes[i].AddClass(r.class)
		s.probes[i].SetVisible(false)
		s.box.Append(s.probes[i], false)
	}
	return s
}

// Widget is what to place in the tree for the stylesheet to reach the
// probes: it shows nothing and takes no room. Hidden itself, it would
// hide them from the cascade.
func (s *CodeScheme) Widget() widget.Widget { return s.box }

// Read is the scheme the stylesheet gives now, and whether it changed
// since the last read.
func (s *CodeScheme) Read() (widget.TextScheme, bool) {
	if !s.linked {
		for _, p := range s.probes {
			widget.SetParents(s.box, p)
		}
		s.linked = true
	}
	var colors [len(codeRoles)]render.Color
	for i, p := range s.probes {
		colors[i] = widget.CascadeColor(p)
	}
	if colors == s.colors && s.scheme != nil {
		return s.scheme, false
	}
	s.colors = colors
	s.scheme = widget.TextScheme{"def:emphasis": {Italic: true}, "def:strong-emphasis": {Bold: true}}
	for i, r := range codeRoles {
		for _, id := range r.ids {
			s.scheme[id] = widget.SchemeStyle{Color: colors[i], Bold: r.bold && id == r.ids[0], Italic: r.italic}
		}
	}
	return s.scheme, true
}
