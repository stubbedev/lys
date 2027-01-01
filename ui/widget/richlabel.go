package widget

import (
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/text/grapheme"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// VariantFunc returns the face a bold or italic run shapes with. It
// must never return nil; returning the base face for a variant the
// platform lacks is the expected downgrade and renders fine.
type VariantFunc func(bold, italic bool) *render.Typeface

// BaseVariants serves base for every style. Use it when only one face
// is loaded: markup bold and italic then render with the base face.
// lys-ui never synthesizes faux bold or italic outlines. Apps that load
// real variants wire them here, e.g. via internal/sysfont's Variant.
func BaseVariants(base *render.Typeface) VariantFunc {
	return func(bool, bool) *render.Typeface { return base }
}

// RichLabel paints a single line of styled text driven by the minimal
// markup subset ParseMarkup accepts; see that function for the grammar
// and the escaping rules. Input ParseMarkup rejects renders literally,
// tags and all, so malformed markup can never panic or break a layout.
//
// Text is shaped once per run and drawn on one shared baseline; the
// line height is the maximum over the runs, so a taller face grows the
// box instead of misaligning its neighbors. Links (<a href=...>) are
// opt-in: they underline in the run's color, and installing
// OnLinkClick makes them clickable with a hand cursor.
type RichLabel struct {
	node
	// sel is the `selection` node whose background fills the selected
	// runs.
	sel *TextSelection
	// runsInk is what Paint draws for the runs as Arrange last laid them
	// out (inkExtent), for the label's ink.
	runsInk  render.Rect
	base     render.Font
	variants VariantFunc
	markup   string
	// given are the runs SetRuns set, which stand for the markup while
	// they are not nil.
	given  []MarkupRun
	sizePx float64
	// shapedPx is the font size the runs were shaped at: the cascade's,
	// else sizePx. Measure re-shapes when the cascade moved it.
	shapedPx float64
	epoch    uint64
	color    render.Color
	align    render.Alignment
	dir      Direction

	// runs is the parsed (or literal fallback) run list; shaped
	// mirrors it with per-run shaping and metrics.
	runs   []MarkupRun
	shaped []*richRun
	// lineAsc and lineDesc are the line's max ascent and descent,
	// advance the total line width, runes the rune count of text.
	lineAsc, lineDesc, advance float64
	runes                      int
	text                       string
	// breaks reports line breaks in the text of a label that wraps
	// (richtext.LineBreak), each of which starts a row.
	breaks bool
	// rtl is text's base direction under dir.
	rtl     bool
	natural Size
	// content is the arranged content box the text lays out in: the
	// border box less the CSS border and padding.
	content render.Rect

	// selStart/selEnd bound the highlighted rune range while selOn.
	selStart, selEnd int
	selOn            bool
	// found are the ranges shown to be what is sought, in order and apart.
	found []RuneRange
	// selectable lets a press drag a selection across the text (a
	// readout the user copies); selAnchor is the pressed rune, selDrag
	// whether a drag extends it.
	selectable bool
	selAnchor  int
	selDrag    bool
	// selCtl holds the selection across a view's parts, a document's
	// rows say; set, it takes the label's presses and selected text.
	selCtl SelectionController

	// hoverP is the last pointer position while hovered; hoverValid
	// gates link cursor lookups.
	hoverP     Point
	hoverValid bool

	// OnLinkClick fires when a press-release lands on a link run.
	OnLinkClick func(href string)

	// role and level are what assistive technology reads the label as,
	// RoleNone for a label (SetAccessibleRole).
	role  Role
	level int

	// ell is the truncation mode; fitW the width the shaped runs were
	// last fitted to, -1 while they hold the whole line.
	ell  EllipsizeMode
	fitW int
	// maxChars caps the natural width at n approximate characters
	// (GTK's max-width-chars), 0 unset.
	maxChars int

	// wrap breaks the line at words to the arranged width; maxLines
	// caps a wrapping, ellipsizing label at that many rows. lines holds
	// the laid-out rows in wrap mode (nil: single-line, shaped above).
	wrap     bool
	maxLines int
	lines    []*richLine
	// linePaints counts the wrapped lines painted.
	linePaints int
	// lineStarts are the wrapped rows' first rune offsets in the text.
	lineStarts []int
	// chips are the icons among the runs.
	chips []*Icon
}

// richLine is one laid-out row: the shaped runs in visual order and
// the row's advance.
type richLine struct {
	runs    []*richRun
	advance float64
}

// richRun is one shaped markup run.
type richRun struct {
	sh    *render.ShapedText
	face  render.Font
	style TextStyle
	start int // rune offset of the run's first rune within Text()
	// left and right are the room beside the glyphs for the icon and the ends
	// of a plate, and rtl that the run reads to the left.
	left, right float64
	rtl         bool
}

// NewRichLabel returns a rich label that paints markup with tf
// in color. tf.Font may be a render.Chain for mixed-script
// fallback; it shapes every run until SetVariants provides real
// variants. The argument order is the toolkit-wide constructor order:
// tf, then the content, then colors. A nil tf.Font panics
// here (see requireFace) instead of failing later, in shaping.
func NewRichLabel(tf TextFace, markup string, color render.Color) *RichLabel {
	face, sizePx := tf.Font, tf.Px
	l := &RichLabel{base: requireFace("widget.NewRichLabel", face), markup: markup, sizePx: sizePx, color: color, fitW: -1}
	l.sel = NewTextSelection(l)
	l.retext()
	return l
}

// SetVariants installs the face variants bold and italic runs shape
// with, and re-shapes the label. Plain runs always shape with the base
// face.
func (l *RichLabel) SetVariants(v VariantFunc) {
	l.variants = v
	l.retext()
	l.InvalidateLayout()
}

// SetMarkup replaces the label markup and invalidates its bounds.
// Markup ParseMarkup rejects renders literally.
func (l *RichLabel) SetMarkup(markup string) {
	if l.markup == markup && l.given == nil {
		return
	}
	l.markup, l.given = markup, nil
	l.retext()
	l.InvalidateLayout()
}

// SetRuns replaces the label's text with runs, styled text built by the
// caller rather than markup: nothing is escaped or parsed, and a run with
// an Href is a link as a markup link is. The label keeps runs, which the
// caller must not change after; Markup then reads "".
func (l *RichLabel) SetRuns(runs []MarkupRun) {
	if runs == nil {
		runs = []MarkupRun{}
	}
	if l.given != nil && slices.Equal(runs, l.given) {
		return
	}
	l.markup, l.given = "", runs
	l.retext()
	l.InvalidateLayout()
}

// Markup returns the current markup string.
func (l *RichLabel) Markup() string { return l.markup }

// Text returns the label's decoded plain text: the concatenated run
// text, or the raw input when the markup was rejected.
func (l *RichLabel) Text() string { return l.text }

// SetAlignment selects horizontal placement when the arranged rect is
// wider than the line.
func (l *RichLabel) SetAlignment(a render.Alignment) {
	if l.align == a {
		return
	}
	l.align = a
	l.Invalidate()
}

// Alignment returns the horizontal placement.
func (l *RichLabel) Alignment() render.Alignment { return l.align }

// SetDirection selects the base paragraph direction the line resolves
// and lays out with. DirectionAuto (the default) reads it off the
// line's first strong character; the resolution spans the whole line,
// so styled spans reorder together. Start/end alignment mirrors with
// the resolved direction. Changing the direction re-resolves the line
// and drops the measure cache.
func (l *RichLabel) SetDirection(d Direction) {
	if l.dir == d {
		return
	}
	l.dir = d
	l.retext()
	l.InvalidateLayout()
}

// Direction returns the base paragraph direction the line resolves
// with.
func (l *RichLabel) Direction() Direction { return l.dir }

// px is the effective font size: the cascade's font-size, else the
// constructor's. It reads the style the label last computed, so shaping
// while a label is built, before any container links it, takes no
// cascade: its first style lands with the layout that reaches it (#577).
func (l *RichLabel) px() float64 { return fontPx(l.lastStyle(), l.sizePx) }

// runPx is the size a run shapes at: its absolute size, else the
// label's, times its scale.
func (l *RichLabel) runPx(st TextStyle) float64 {
	px := l.shapedPx
	if st.SizePx > 0 {
		px = st.SizePx
	}
	if st.Scale > 0 {
		px *= st.Scale
	}
	return px
}

// faceFor resolves the face a run shapes with: a run in another family
// resolves that family at its weight, as every run does when the
// cascade names a font-family (a plain label's rule); otherwise bold
// and italic runs use the variants when one is installed, and every
// other run - and any variant the provider cannot supply - uses the
// base face. The run's weight, letter spacing and features then apply.
func (l *RichLabel) faceFor(st TextStyle) render.Font {
	f := l.base
	family := false
	name := st.Family
	v := l.lastStyle()
	if name == "" && v.Has(style.PropFontFamily) {
		name = v.FontFamily
	}
	if name != "" {
		if rf, ok := resolveFace(name, st.Weight, f); ok {
			f, family = rf, true
		}
	}
	if !family && l.variants != nil && (st.Bold || st.Italic) {
		if vf := l.variants(st.Bold, st.Italic); vf != nil {
			f = vf
		}
	}
	return runFace(styledFaceOf(f, v, st.Weight, int(l.runPx(st))), st)
}

// runFace is f with a run's own letter spacing and OpenType features.
func runFace(f render.Font, st TextStyle) render.Font {
	if st.LetterSpacing == 0 && st.Features == "" {
		return f
	}
	base, sp := render.SpacingOf(f)
	sp.Letter = st.LetterSpacing
	return render.WithSpacing(render.WithFeatureSpec(base, st.Features), sp)
}

// styleRestyled implements styleRestyler: a changed letter spacing or
// face setting or font family reshapes the runs.
func (l *RichLabel) styleRestyled(old, new style.Values) {
	if old.LetterSpacing != new.LetterSpacing || old.Variations != new.Variations || old.Features != new.Features || old.FontFamily != new.FontFamily {
		l.retext()
		if !l.unlaid() {
			l.InvalidateLayout()
		}
	}
}

// directionReads counts the texts read for their base direction; tests
// use it to pin that a label reads its text once, not once a line.
var directionReads atomic.Uint64

// retext re-parses the markup, resolves the line's directional runs
// over the whole text, and reshapes every styled span the runs touch.
// The line resolves once — a bold Hebrew word and its plain Latin
// neighbor reorder together — and each visual piece keeps its span's
// face and style; inside a right-to-left run the spans draw in reverse,
// so the pieces' slice is already the visual order. Runs rejected by
// the parser render literally.
func (l *RichLabel) retext() {
	spans := l.given
	if spans == nil {
		parsed, ok := ParseMarkup(l.markup)
		if !ok {
			parsed = []MarkupRun{{Text: l.markup}}
		}
		spans = parsed
	}
	l.runs = spans
	l.gatherChips()
	l.fitW = -1
	l.shapedPx = l.px()
	line, runes := spansText(spans)
	l.text = line
	l.rtl = text.RTL(line, l.dir)
	directionReads.Add(1)
	l.runes = runes
	l.shapeSpans(spans)
	l.breaks = l.wrap && strings.ContainsRune(line, richtext.LineBreak)
	if l.breaks {
		l.advance = 0
		rows, _ := l.wrapSpans(math.MaxInt32)
		for _, row := range rows {
			line, _, _ := l.shapeOne(row)
			l.advance = max(l.advance, line.advance)
		}
	}
	l.natural = Size{W: int(math.Ceil(l.advance)), H: int(math.Ceil(l.lineAsc + l.lineDesc))}
	l.epoch = faceEpoch.Load()
}

// spansText is the spans' joined text and its rune count.
func spansText(spans []MarkupRun) (string, int) {
	if len(spans) == 1 {
		return spans[0].Text, utf8.RuneCountInString(spans[0].Text)
	}
	var sb strings.Builder
	for _, r := range spans {
		sb.WriteString(r.Text)
	}
	return sb.String(), utf8.RuneCountInString(sb.String())
}

// shapeSpans resolves the line's directional runs over the spans'
// whole text and shapes every styled span the runs touch into l.shaped,
// with the line's ascent, descent, and advance.
func (l *RichLabel) shapeSpans(spans []MarkupRun) {
	line, asc, desc := l.shapeOne(spans)
	l.shaped = line.runs
	l.lineAsc, l.lineDesc, l.advance = asc, desc, line.advance
}

// shapeOne shapes one row of spans: the directional runs intersect the
// styled spans, each visual piece keeping its span's face and style.
// The row's metrics ride along; an empty row still reserves the font's
// line height, like Label.
func (l *RichLabel) shapeOne(spans []MarkupRun) (*richLine, float64, float64) {
	line, _ := spansText(spans)
	out := &richLine{runs: make([]*richRun, 0, len(spans))}
	// Span rune spans, to intersect the styled spans with the
	// directional runs.
	spanStart := make([]int, len(spans)+1)
	for i, r := range spans {
		spanStart[i+1] = spanStart[i] + utf8.RuneCountInString(r.Text)
	}
	asc, desc, adv := 0.0, 0.0, 0.0
	for _, br := range text.BidiRuns(line, l.dir) {
		dir := DirectionLTR
		if br.RTL {
			dir = DirectionRTL
		}
		for i := range spans {
			k := i
			if br.RTL {
				k = len(spans) - 1 - i // visual order inside the run
			}
			lo, hi := max(br.Start, spanStart[k]), min(br.End, spanStart[k+1])
			if lo >= hi {
				continue
			}
			face := l.faceFor(spans[k].Style)
			px := l.runPx(spans[k].Style)
			piece := spans[k].Text
			if at := spanStart[k]; lo > at || hi < spanStart[k+1] {
				piece = string([]rune(piece)[lo-at : hi-at])
			}
			settleFaces(face, piece)
			sh := face.ShapeDir(piece, px, dir)
			l.noteShaped(sh)
			rise := float64(spans[k].Style.Shift * px)
			asc = math.Max(asc, sh.Ascent()+rise)
			desc = math.Max(desc, sh.Descent()-rise)
			adv += sh.Advance()
			out.runs = append(out.runs, &richRun{sh: sh, face: face, style: spans[k].Style, start: lo, rtl: br.RTL})
		}
	}
	if len(out.runs) == 0 {
		// Empty text still reserves the font's line height, like
		// Label.
		sh := l.faceFor(TextStyle{}).Shape("", l.shapedPx)
		asc, desc = sh.Ascent(), sh.Descent()
	}
	out.advance = adv + plate(out.runs)
	return out, asc, desc
}

// SetEllipsize sets how a line wider than its box truncates: Start,
// Middle, or End trade runes for an ellipsis, in the style of the run
// it stands beside, until the line fits; None (the default) lets it
// overflow. The natural width stays the whole line's.
func (l *RichLabel) SetEllipsize(mode EllipsizeMode) {
	if l.ell == mode {
		return
	}
	l.ell = mode
	l.retext()
	l.InvalidateLayout()
}

// Ellipsize returns the truncation mode.
func (l *RichLabel) Ellipsize() EllipsizeMode { return l.ell }

// SetWrap toggles word wrapping at the arranged width: Measure reports
// the widest wrapped row and one line height per row, and Paint lays
// the rows out with the alignment. Changing it relayouts.
func (l *RichLabel) SetWrap(on bool) {
	if l.wrap == on {
		return
	}
	l.wrap = on
	l.lines = nil
	l.retext()
	l.InvalidateLayout()
}

// Wrap reports whether the label wraps at the arranged width.
func (l *RichLabel) Wrap() bool { return l.wrap }

// SetMaxLines caps a wrapping, ellipsizing label at n rows: past that
// the rows merge into the last and the truncation mode ellipsizes it.
// 0, the default, is no cap.
func (l *RichLabel) SetMaxLines(n int) {
	n = max(n, 0)
	if l.maxLines == n {
		return
	}
	l.maxLines = n
	l.fitW = -1
	l.lines = nil
	l.InvalidateLayout()
}

// MaxLines returns the row cap, 0 for none.
func (l *RichLabel) MaxLines() int { return l.maxLines }

// SetMaxWidthChars caps the label's natural width at n approximate
// character widths, GTK's max-width-chars: a wrapping label lays its
// text out wrapped at the cap and asks for its widest row, a single
// line truncates by the ellipsize mode; a shorter text keeps its own
// width. n <= 0 removes the cap.
func (l *RichLabel) SetMaxWidthChars(n int) {
	n = max(n, 0)
	if l.maxChars == n {
		return
	}
	l.maxChars = n
	l.InvalidateLayout()
}

// MaxWidthChars returns the natural-width cap in characters, 0 when
// unset.
func (l *RichLabel) MaxWidthChars() int { return l.maxChars }

// Arrange records the border box inside r, the margin box, and fits
// the line to the content box's width.
func (l *RichLabel) Arrange(r render.Rect) {
	v := l.style(l)
	if l.px() != l.shapedPx || l.epoch != faceEpoch.Load() {
		l.retext()
	}
	border, content := boxRects(boxOf(v, render.Insets{}), r)
	l.content = content
	if l.wrap {
		l.reflow(content.W)
	} else {
		l.fit(content.W)
	}
	l.runsInk = l.inkExtent(border)
	l.node.Arrange(border)
	l.placeChips()
}

// inkExtent is what Paint draws for the runs laid out in border: each
// run's glyph box at its shifted baseline, which its background fills,
// grown by its size for overhanging glyphs and decorations, and the
// selection bands across the border box's height.
func (l *RichLabel) inkExtent(border render.Rect) render.Rect {
	var ink render.Rect
	line := func(runs []*richRun, lineX float64, baseline int) {
		x := lineX
		for _, r := range runs {
			px := l.runPx(r.style)
			y := baseline - int(math.Round(r.style.Shift*px))
			top := y - int(math.Ceil(r.sh.Ascent()))
			box := render.Rect{X: int(math.Round(x)), Y: top, W: int(math.Ceil(r.advance())), H: y + int(math.Ceil(r.sh.Descent())) - top}
			ink = ink.Union(render.UniformInsets(int(math.Ceil(px))).Grow(box))
			ink = ink.Union(render.Rect{X: box.X, Y: border.Y, W: box.W, H: border.H})
			x += r.advance()
		}
	}
	if l.wrap && l.lines != nil {
		for i, ln := range l.lines {
			x, baseline := l.rowGeom(i)
			line(ln.runs, x, baseline)
		}
		return ink
	}
	if lineX, baseline, ok := l.lineGeom(); ok {
		line(l.shaped, lineX, baseline)
	}
	return ink
}

// reflow lays the wrapped rows out to width w: the whole text on one
// row when it fits, else word-wrapped rows, capped at maxLines with
// the overflow merged into an ellipsized last row.
func (l *RichLabel) reflow(w int) {
	if l.fitW == w && l.lines != nil {
		return
	}
	rows, starts := l.wrapSpans(w)
	if n := l.maxLines; n > 0 && l.ell != EllipsizeNone && len(rows) > n {
		merged := sliceSpans(l.runs, starts[n-1], l.runes)
		rows = append(rows[:n-1], merged)
		rows[n-1] = l.fitLine(rows[n-1], w)
	}
	l.lines = make([]*richLine, 0, len(rows))
	for _, row := range rows {
		line, _, _ := l.shapeOne(row)
		l.lines = append(l.lines, line)
	}
	l.lineStarts = starts[:len(rows)]
	l.fitW = w
}

// wrapSpans breaks the spans into rows of at most w pixels, as text.Wrapper
// breaks a line: a word in several styles is one word. A line break in the
// text (richtext.LineBreak) ends its row, and starts an empty one at the
// text's end. starts are the rows' first rune offsets in the text.
func (l *RichLabel) wrapSpans(w int) (rows [][]MarkupRun, starts []int) {
	if l.runes == 0 {
		return [][]MarkupRun{l.runs}, []int{0}
	}
	line := []rune(l.text)
	room := l.spanRoom(len(line), float64(w))
	var wrap text.Wrapper
	starts = append(starts, 0)
	for from := 0; from < len(line); {
		to, next := len(line), len(line)
		if i := slices.Index(line[from:], richtext.LineBreak); i >= 0 {
			to, next = from+i, from+i+1
		}
		first := len(starts)
		starts = wrap.AppendBreaks(starts, line[from:to], func(a, b int) bool { return room.fits(from+a, from+b) })
		for i := first; i < len(starts); i++ {
			starts[i] += from
		}
		if next > to {
			starts = append(starts, next)
		}
		from = next
	}
	rows = make([][]MarkupRun, len(starts))
	row, from := 0, 0
	for _, span := range l.runs {
		to := from + utf8.RuneCountInString(span.Text)
		for from < to {
			for row+1 < len(starts) && starts[row+1] <= from {
				row++
			}
			end := to
			if row+1 < len(starts) {
				end = min(to, starts[row+1])
			}
			rows[row] = append(rows[row], MarkupRun{Text: string(line[from:end]), Style: span.Style})
			from = end
		}
	}
	for i := range rows {
		rows[i] = trimRowEnd(rows[i])
	}
	return rows, starts
}

// spanRoom tells what fits a row of a text in several styles.
type spanRoom struct {
	// ends are what the runes before each index take.
	ends  render.Advances
	chips []chipSpan
	width float64
}

// chipSpan is what a chip adds to every row that holds some of its runes.
type chipSpan struct {
	start, end int
	extra      float64
}

func (l *RichLabel) spanRoom(runes int, width float64) spanRoom {
	r := spanRoom{ends: make(render.Advances, 1, runes+1), width: width}
	for _, span := range l.runs {
		start, n := len(r.ends)-1, utf8.RuneCountInString(span.Text)
		r.ends = l.faceFor(span.Style).Shape(span.Text, l.runPx(span.Style)).AppendAdvances(r.ends, n)
		if extra := chipExtra(span.Style); extra > 0 {
			r.chips = append(r.chips, chipSpan{start, start + n, extra})
		}
	}
	return r
}

func (r spanRoom) fits(a, b int) bool {
	wide := r.ends.Between(a, b)
	for _, c := range r.chips {
		if a < c.end && c.start < b {
			wide += c.extra
		}
	}
	return wide <= r.width
}

// rowEndRunes are the runes a break swallows.
const rowEndRunes = " \t" + string(richtext.LineBreak)

func isRowEnd(r rune) bool { return strings.ContainsRune(rowEndRunes, r) }

// trimRowEnd drops the spaces a row ends with, which a break swallows.
func trimRowEnd(row []MarkupRun) []MarkupRun {
	for len(row) > 0 {
		last := &row[len(row)-1]
		last.Text = strings.TrimRight(last.Text, rowEndRunes)
		if last.Text != "" {
			break
		}
		row = row[:len(row)-1]
	}
	return row
}

// fitLine is one row ellipsized to w, the truncation mode placing the
// marks; a row already inside w comes back untouched.
func (l *RichLabel) fitLine(spans []MarkupRun, w int) []MarkupRun {
	line, _, _ := l.shapeOne(spans)
	if line.advance <= float64(w) || l.ell == EllipsizeNone {
		return spans
	}
	n := 0
	for _, run := range spans {
		n += utf8.RuneCountInString(run.Text)
	}
	width := func(keep int) float64 {
		cut, _, _ := l.shapeOne(cutWithin(spans, keep))
		return cut.advance
	}
	lo, hi := 0, n-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if width(mid) <= float64(w) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return cutWithin(spans, lo)
}

// cutWithin is the spans with keep runes kept and the ellipsis after
// them, in the last kept span's style (a wrapped last row always cuts
// toward its end).
func cutWithin(spans []MarkupRun, keep int) []MarkupRun {
	n := 0
	for _, run := range spans {
		n += utf8.RuneCountInString(run.Text)
	}
	if keep >= n {
		return spans
	}
	st := TextStyle{}
	if len(spans) > 0 {
		st = spans[len(spans)-1].Style
	}
	out := sliceSpans(spans, 0, keep)
	return append(out, MarkupRun{Text: render.Ellipsis, Style: st})
}

// fit shapes the line for width w: the whole line when it fits or
// truncation is off, else the longest cut that fits with the ellipsis.
func (l *RichLabel) fit(w int) {
	if l.ell == EllipsizeNone || l.natural.W <= w {
		if l.fitW != -1 {
			l.shapeSpans(l.runs)
			l.fitW = -1
		}
		return
	}
	if l.fitW == w {
		return
	}
	width := func(keep int) float64 {
		l.shapeSpans(l.cutSpans(keep))
		return l.advance
	}
	// The largest kept rune count that fits; 0 is the bare ellipsis.
	lo, hi := 0, l.runes-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if width(mid) <= float64(w) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	l.shapeSpans(l.cutSpans(lo))
	l.fitW = w
}

// cutSpans is the line with keep runes kept and the ellipsis where the
// mode puts it.
func (l *RichLabel) cutSpans(keep int) []MarkupRun {
	n := l.runes
	switch l.ell {
	case EllipsizeStart:
		tail := sliceSpans(l.runs, n-keep, n)
		return append([]MarkupRun{{Text: render.Ellipsis, Style: styleAt(l.runs, n-keep)}}, tail...)
	case EllipsizeMiddle:
		head, tail := (keep+1)/2, keep/2
		out := sliceSpans(l.runs, 0, head)
		out = append(out, MarkupRun{Text: render.Ellipsis, Style: styleAt(l.runs, max(head-1, 0))})
		return append(out, sliceSpans(l.runs, n-tail, n)...)
	}
	out := sliceSpans(l.runs, 0, keep)
	return append(out, MarkupRun{Text: render.Ellipsis, Style: styleAt(l.runs, max(keep-1, 0))})
}

// sliceSpans is the spans' runes [lo, hi), each piece keeping its
// span's style.
func sliceSpans(spans []MarkupRun, lo, hi int) []MarkupRun {
	var out []MarkupRun
	at := 0
	for _, s := range spans {
		rs := []rune(s.Text)
		a, b := max(lo-at, 0), min(hi-at, len(rs))
		if a < b {
			out = append(out, MarkupRun{Text: string(rs[a:b]), Style: s.Style})
		}
		at += len(rs)
	}
	return out
}

// styleAt is the style of the span holding rune i.
func styleAt(spans []MarkupRun, i int) TextStyle {
	at := 0
	for _, s := range spans {
		at += utf8.RuneCountInString(s.Text)
		if i < at {
			return s.Style
		}
	}
	if len(spans) > 0 {
		return spans[len(spans)-1].Style
	}
	return TextStyle{}
}

// Measure reports the line inside the CSS box: across its total
// advance, needing the ellipsis when it ellipsizes, else its widest
// token when it wraps, else all of it, max-width-chars holding the
// advance of one that can narrow; down one line height - the maximum
// over the runs - per row it wraps into at the width given.
func (l *RichLabel) Measure(axis Axis, forSize int) Sizes {
	if s, ok := l.measureHit(axis, forSize); ok {
		return s
	}
	v := l.style(l)
	if l.px() != l.shapedPx || l.epoch != faceEpoch.Load() {
		l.retext()
	}
	return l.measureStore(axis, forSize, measureBox(v, boxOf(v, render.Insets{}), axis, forSize, l.measureText))
}

// measureText is Measure inside the CSS box.
func (l *RichLabel) measureText(axis Axis, forSize int) Sizes {
	lineH, _ := l.lineBox()
	if axis == Column {
		width := forSize
		if width == Unknown {
			width = l.measureText(Row, Unknown).Nat
		}
		if !l.wrap || l.text == "" || width >= l.natural.W && !l.breaks {
			return FixedSizes(lineH)
		}
		l.reflow(width)
		return FixedSizes(len(l.lines) * lineH)
	}
	req := FixedSizes(l.natural.W)
	switch {
	case l.ell != EllipsizeNone:
		ell := l.faceFor(TextStyle{}).Shape(render.Ellipsis, l.shapedPx).Advance()
		req.Min = min(int(math.Ceil(ell)), req.Nat)
	case l.wrap && l.text != "":
		req.Min = min(int(math.Ceil(l.widestCluster())), req.Nat)
	}
	if c := l.widthCap(); c > 0 && req.Min < req.Nat {
		req.Nat = max(min(req.Nat, c), req.Min)
	}
	return req
}

// widestCluster is how wide the widest row is where every grapheme cluster
// has one of its own: the least a wrapping text can be laid out in.
func (l *RichLabel) widestCluster() float64 {
	widest := 0.0
	for _, span := range l.runs {
		face, px, extra := l.faceFor(span.Style), l.runPx(span.Style), chipExtra(span.Style)
		for cluster := range grapheme.Clusters(span.Text) {
			if cluster = strings.TrimRight(cluster, rowEndRunes); cluster != "" {
				widest = math.Max(widest, face.Shape(cluster, px).Advance()+extra)
			}
		}
	}
	return widest
}

// lineBox is a row's height and its baseline's depth below the row's
// top, as a plain label's: under a CSS line-height a unitless number
// gives each run a box that many times its own size, centered on its
// glyphs, and the row spans them all on the shared baseline; a length
// is the row's height, the glyphs centered in it; with neither the
// row is the glyphs' ascent plus descent.
func (l *RichLabel) lineBox() (int, float64) {
	glyphs := l.lineAsc + l.lineDesc
	h := float64(l.natural.H)
	if v := l.style(l); v.Has(style.PropLineHeight) {
		if f := v.LineHeightFactor; f > 0 {
			above, below := 0.0, 0.0
			for i, r := range l.shaped {
				asc, desc := r.sh.Ascent(), r.sh.Descent()
				lead := float64((float64(f*l.runPx(r.style)) - (asc + desc)) / 2)
				if i == 0 || asc+lead > above {
					above = asc + lead
				}
				if i == 0 || desc+lead > below {
					below = desc + lead
				}
			}
			if len(l.shaped) == 0 {
				lead := float64((float64(f*l.shapedPx) - glyphs) / 2)
				above, below = l.lineAsc+lead, l.lineDesc+lead
			}
			return int(math.Ceil(above + below)), above
		}
		if v.LineHeight > 0 {
			h = math.Ceil(v.LineHeight)
		}
	}
	return int(h), float64((h-glyphs)/2) + l.lineAsc
}

// widthCap is the max-width-chars cap in pixels: n approximate
// character widths, 0 when unset.
func (l *RichLabel) widthCap() int {
	if l.maxChars <= 0 {
		return 0
	}
	return int(math.Ceil(approxCharPx(TextFace{Font: l.faceFor(TextStyle{}), Px: l.shapedPx}) * float64(l.maxChars)))
}

// CharsWithin is how many approximate character widths fit in px, the
// max-width-chars that holds the label's natural width to px.
func (l *RichLabel) CharsWithin(px int) int {
	l.style(l)
	if l.px() != l.shapedPx {
		l.retext()
	}
	return int(float64(px) / approxCharPx(TextFace{Font: l.faceFor(TextStyle{}), Px: l.shapedPx}))
}

// sideAlign is the alignment with start at the left and end at the right:
// a right-to-left text starts at the right.
func (l *RichLabel) sideAlign() render.Alignment {
	switch {
	case l.rtl && l.align == render.AlignStart:
		return render.AlignEnd
	case l.rtl && l.align == render.AlignEnd:
		return render.AlignStart
	}
	return l.align
}

// lineGeom resolves the aligned line origin and the runs' shared
// baseline, mirroring start and end for a right-to-left line. ok is
// false when the arranged box cannot hold one line, the same guard a
// plain label's DrawAligned applies.
func (l *RichLabel) lineGeom() (lineX float64, baseline int, ok bool) {
	lineH, depth := l.lineBox()
	if l.content.H < lineH {
		return 0, 0, false
	}
	switch l.sideAlign() {
	case render.AlignCenter:
		lineX = float64(l.content.X) + float64((float64(l.content.W)-l.advance)/2)
	case render.AlignEnd:
		lineX = float64(l.content.X) + float64(l.content.W) - l.advance
	default:
		lineX = float64(l.content.X)
	}
	baseline = l.content.Y + int(math.Round(float64(float64(l.content.H-lineH)/2)+depth))
	return lineX, baseline, true
}

// rowGeom is row i's aligned origin and baseline in wrap mode: rows
// align individually, the block centers in the bounds.
func (l *RichLabel) rowGeom(i int) (float64, int) {
	line := l.lines[i]
	var x float64
	switch l.sideAlign() {
	case render.AlignCenter:
		x = float64(l.content.X) + float64((float64(l.content.W)-line.advance)/2)
	case render.AlignEnd:
		x = float64(l.content.X) + float64(l.content.W) - line.advance
	default:
		x = float64(l.content.X)
	}
	top, lineH, baseline := l.rowStack()
	return x, top + i*lineH + int(math.Round(baseline))
}

// rowStack is where the wrapped lines stack: the first's top, centered
// in the content box, each line's height and its baseline within it.
func (l *RichLabel) rowStack() (top, lineH int, baseline float64) {
	lineH, baseline = l.lineBox()
	return l.content.Y + max(0, (l.content.H-len(l.lines)*lineH)/2), lineH, baseline
}

// appendStyleKids is the selection node (styleKids).
func (l *RichLabel) appendStyleKids(buf []Widget) []Widget { return append(buf, l.sel) }

// Paint draws the selection highlight, then each run: its background,
// its variant face off its baseline shift, its color (a span color wins
// over the label color, faded by its alpha), and an underline for link
// runs. Wrap mode lays one row per baseline.
func (l *RichLabel) Paint(cv *render.Canvas) {
	v := l.style(l)
	if pickc(0, v, style.PropBackgroundColor, 0) != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, l.bounds, radiusOr(v, 0), borderOf(v), pickc(0, v, style.PropBackgroundColor, 0))
	}
	ink, css := textInk(l.color, v), cssDecoration(v)
	if start, end, on := l.selection(); on {
		hl, _ := l.sel.Colors()
		for _, b := range l.SelectionBands(start, end) {
			cv.FillRect(b, hl)
		}
	}
	defer l.markFound(cv)()
	defer func() {
		for _, icon := range l.chips {
			PaintChild(cv, icon)
		}
	}()
	if l.wrap && l.lines != nil {
		top, lineH, _ := l.rowStack()
		first, last := visibleRows(cv, top, lineH, len(l.lines), lineH)
		for i := first; i < last; i++ {
			x, baseline := l.rowGeom(i)
			l.linePaints++
			l.paintLine(cv, l.lines[i].runs, x, baseline, ink, css)
		}
		return
	}
	lineX, baseline, ok := l.lineGeom()
	if !ok {
		return
	}
	l.paintLine(cv, l.shaped, lineX, baseline, ink, css)
}

// foundWash is how much of the accent lies under a match that is not selected.
const foundWash = 0.18

// markFound fills under what was found, and returns what draws the lines about
// it over the text: a ring round the match that is selected, a line under every
// other.
func (l *RichLabel) markFound(cv *render.Canvas) (lines func()) {
	if len(l.found) == 0 {
		return func() {}
	}
	th := Current()
	line, w := th.markOver(th.Accent), th.Px(1)
	start, end, on := l.selection()
	var rings, under []render.Rect
	for _, r := range l.found {
		bands := rowBands(l.SelectionBands(r.Start, r.End))
		if on && r == (RuneRange{Start: start, End: end}) {
			rings = append(rings, bands...)
			continue
		}
		for _, b := range bands {
			cv.FillRect(b, scaleAlpha(th.Accent, foundWash))
			under = append(under, render.Rect{X: b.X, Y: b.Y + b.H - w, W: b.W, H: w})
		}
	}
	return func() {
		for _, b := range under {
			cv.FillRect(b, line)
		}
		for _, b := range rings {
			cv.RoundedBorder(b, render.Corners{}, render.UniformInsets(2*w), line)
		}
	}
}

// rowBands is bands with those that go on from one another on a row as one.
func rowBands(bands []render.Rect) []render.Rect {
	out := bands[:0]
	for _, b := range bands {
		if n := len(out) - 1; n >= 0 && out[n].Y == b.Y {
			out[n].W = max(out[n].X+out[n].W, b.X+b.W) - out[n].X
			continue
		}
		out = append(out, b)
	}
	return out
}

// setFound shows at to be what is sought.
func (l *RichLabel) setFound(at []RuneRange) {
	if slices.Equal(at, l.found) {
		return
	}
	l.found = at
	l.Invalidate()
}

// paintLine draws the runs on one baseline: each its variant face, its
// color over ink, and its decorations (the stylesheet's css, an
// underline for link and <u> runs, a line through <s> runs).
func (l *RichLabel) paintLine(cv *render.Canvas, runs []*richRun, lineX float64, baseline int, ink render.Color, css render.Decoration) {
	if len(l.chips) > 0 {
		l.paintPlates(cv, runs, lineX, baseline-int(math.Ceil(l.lineAsc)), baseline+int(math.Ceil(l.lineDesc)), ink)
	}
	x := lineX
	for _, r := range runs {
		dx := int(math.Round(x + r.left))
		col := ink
		if r.style.Color != 0 {
			col = r.style.Color
		}
		if r.style.Alpha > 0 {
			col = scaleAlpha(col, r.style.Alpha)
		}
		y := baseline - int(math.Round(r.style.Shift*l.runPx(r.style)))
		if r.style.Background != 0 {
			top := y - int(math.Ceil(r.sh.Ascent()))
			cv.FillRect(render.Rect{X: dx, Y: top, W: int(math.Ceil(r.sh.Advance())), H: y + int(math.Ceil(r.sh.Descent())) - top}, r.style.Background)
		}
		r.face.Draw(cv, r.sh, dx, y, col)
		deco := css
		if r.style.Href != "" && r.style.Icon == nil || r.style.Underline {
			deco.Lines |= render.Underline
		}
		if r.style.Underline {
			deco.Style = r.style.UnderlineStyle
		}
		if r.style.Strikethrough {
			deco.Lines |= render.LineThrough
		}
		if r.style.Underline && r.style.UnderlineColor != 0 {
			r.sh.DrawDecoration(cv, dx, y, render.Decoration{Lines: render.Underline, Style: deco.Style, Color: r.style.UnderlineColor}, col)
			deco.Lines &^= render.Underline
		}
		r.sh.DrawDecoration(cv, dx, y, deco, col)
		x += r.advance()
	}
}

// selection returns the ordered, clamped selected range and whether
// one is active.
func (l *RichLabel) selection() (start, end int, on bool) {
	if !l.selOn {
		return 0, 0, false
	}
	start, end = l.selStart, l.selEnd
	if start > end {
		start, end = end, start
	}
	start = max(0, min(start, l.runes))
	end = max(0, min(end, l.runes))
	return start, end, start < end
}

// SetSelection highlights the rune range [start, end) of Text(),
// clamped; an empty range paints nothing.
func (l *RichLabel) SetSelection(start, end int) {
	if l.selOn && start == l.selStart && end == l.selEnd {
		return
	}
	l.selStart, l.selEnd, l.selOn = start, end, true
	l.Invalidate()
}

// ClearSelection drops the highlight.
func (l *RichLabel) ClearSelection() {
	if !l.selOn {
		return
	}
	l.selOn = false
	l.Invalidate()
}

// SelectionBands returns the selection rectangles covering runes
// [start, end) of Text(), in root coordinates: one band per run the
// range touches, spanning the widget's full height. Rich labels have
// no editing caret; bands are the whole of their selection geometry.
func (l *RichLabel) SelectionBands(start, end int) []render.Rect {
	start = max(0, min(start, l.runes))
	end = max(0, min(end, l.runes))
	if start >= end {
		return nil
	}
	if l.wrap && l.lines != nil {
		lineH, _ := l.lineBox()
		top := l.content.Y + max(0, (l.content.H-len(l.lines)*lineH)/2)
		var bands []render.Rect
		for i, line := range l.lines {
			from := l.lineStarts[i]
			n := 0
			for _, r := range line.runs {
				n += utf8.RuneCountInString(r.sh.Text())
			}
			lo, hi := max(start-from, 0), min(end-from, n)
			if lo >= hi {
				continue
			}
			x, _ := l.rowGeom(i)
			bands = append(bands, lineBands(line.runs, x, lo, hi, render.Rect{Y: top + i*lineH, H: lineH})...)
		}
		return bands
	}
	lineX, _, ok := l.lineGeom()
	if !ok {
		return nil
	}
	return lineBands(l.shaped, lineX, start, end, l.content)
}

// lineBands is the selection rectangles covering runes [start, end) of
// one shaped row, laid from lineX in box, one per run the range touches.
func lineBands(runs []*richRun, lineX float64, start, end int, box render.Rect) []render.Rect {
	var bands []render.Rect
	x := lineX
	for _, r := range runs {
		n := utf8.RuneCountInString(r.sh.Text())
		runX := x
		x += r.advance()
		// Clamp the range into the run's rune span.
		lo := min(max(start, r.start), r.start+n) - r.start
		hi := min(max(end, r.start), r.start+n) - r.start
		if lo >= hi {
			continue
		}
		x0 := int(math.Round(runX + r.caret(lo)))
		x1 := int(math.Round(runX + r.caret(hi)))
		if x1 < x0 {
			x0, x1 = x1, x0 // an RTL piece's caret table runs backwards
		}
		if x1 <= x0 {
			continue
		}
		bands = append(bands, render.Rect{X: x0, Y: box.Y, W: x1 - x0, H: box.H})
	}
	return bands
}

// linkAt returns the href of the link run under p, in root
// coordinates.
func (l *RichLabel) linkAt(p Point) (string, bool) {
	if !l.bounds.Contains(p.X, p.Y) {
		return "", false
	}
	if l.wrap && l.lines != nil {
		lineH, _ := l.lineBox()
		top := l.content.Y + max(0, (l.content.H-len(l.lines)*lineH)/2)
		row := (p.Y - top) / lineH
		if row < 0 || row >= len(l.lines) {
			return "", false
		}
		x, _ := l.rowGeom(row)
		for _, r := range l.lines[row].runs {
			w := r.advance()
			if r.style.Href != "" && float64(p.X) >= x && float64(p.X) < x+w {
				return r.style.Href, true
			}
			x += w
		}
		return "", false
	}
	lineX, _, ok := l.lineGeom()
	if !ok {
		return "", false
	}
	x := lineX
	for _, r := range l.shaped {
		w := r.advance()
		if r.style.Href != "" && float64(p.X) >= x && float64(p.X) < x+w {
			return r.style.Href, true
		}
		x += w
	}
	return "", false
}

// SetSelectable lets a press drag a text selection across the label,
// the readout a user copies; ctrl+c copies it through SelectedText.
func (l *RichLabel) SetSelectable(on bool) {
	if l.selectable == on {
		return
	}
	l.selectable = on
	if !on {
		l.ClearSelection()
	}
}

// Selectable reports whether the label takes drag selections.
func (l *RichLabel) Selectable() bool { return l.selectable }

// SetSelectionController makes the label's presses, drags, clicks and
// selected text go to ctl, a view holding one selection across its
// parts; nil keeps the label's own selection.
func (l *RichLabel) SetSelectionController(ctl SelectionController) { l.selCtl = ctl }

// PressAt starts a drag selection at the pressed rune, or hands the
// press to the selection controller. user-select none never starts
// one; all selects the whole text.
func (l *RichLabel) PressAt(p Point) {
	if l.selCtl != nil {
		l.selCtl.SelectPress(p)
		return
	}
	if !l.selectable {
		return
	}
	switch userSelectOf(l) {
	case style.SelectNone:
		return
	case style.SelectAll:
		l.selDrag = true
		l.SetSelection(0, len([]rune(l.Text())))
		return
	}
	l.selAnchor = l.RuneAt(p)
	l.selDrag = true
	l.SetSelection(l.selAnchor, l.selAnchor)
}

// DragMove extends the drag selection to the pointer, or hands the
// drag to the selection controller.
func (l *RichLabel) DragMove(p Point) {
	if l.selCtl != nil {
		l.selCtl.SelectDrag(p)
		return
	}
	if !l.selDrag || userSelectOf(l) == style.SelectNone {
		return
	}
	l.SetSelection(l.selAnchor, l.RuneAt(p))
}

// SelectedText is the selected runes and whether any are selected, the
// copy path's source; a selection controller's text when one holds it.
func (l *RichLabel) SelectedText() (string, bool) {
	if l.selCtl != nil {
		return l.selCtl.SelectedText()
	}
	start, end, on := l.selection()
	if !on {
		return "", false
	}
	return string([]rune(l.text)[start:end]), true
}

// RuneAt maps a point to its rune offset: the row under it, then the
// caret table of the run under its x.
func (l *RichLabel) RuneAt(p Point) int {
	if l.wrap && l.lines != nil {
		lineH, _ := l.lineBox()
		top := l.content.Y + max(0, (l.content.H-len(l.lines)*lineH)/2)
		row := max(0, (p.Y-top)/lineH)
		if row >= len(l.lines) {
			return l.runes
		}
		x, _ := l.rowGeom(row)
		idx := caretIndex(l.lines[row].runs, x, p.X)
		return min(l.lineStarts[row]+idx, l.runes)
	}
	lineX, _, ok := l.lineGeom()
	if !ok {
		return 0
	}
	return caretIndex(l.shaped, lineX, p.X)
}

// caretIndex is the rune offset inside the run list a pointer sits at:
// the nearest caret position of the run under x.
func caretIndex(runs []*richRun, lineX float64, px int) int {
	x := lineX
	for _, r := range runs {
		w := r.advance()
		if float64(px) < x+w || r == runs[len(runs)-1] {
			return r.start + caretIn(r.sh, x+r.left, px)
		}
		x += w
	}
	return 0
}

// caretIn is the rune offset nearest px in one shaped line starting at
// lineX.
func caretIn(sh *render.ShapedText, lineX float64, px int) int {
	cs := sh.CaretPositions()
	best := 0
	for i := 1; i < len(cs); i++ {
		if math.Abs(cs[i]+lineX-float64(px)) < math.Abs(cs[best]+lineX-float64(px)) {
			best = i
		}
	}
	return best
}

// TakesClickAt takes a click on a link run something opens, and every
// click of a selectable label, which drops its selection; any other
// click goes on to the SetOnClickWithin hook above, as a notification
// card's open does.
func (l *RichLabel) TakesClickAt(p Point) bool {
	if _, ok := l.linkAt(p); ok && l.OnLinkClick != nil {
		return true
	}
	return l.selectable || l.selCtl != nil
}

// ClickAt fires OnLinkClick when the click lands on a link run; a
// selectable label's plain click drops the selection, and a controller
// settles it where the click landed.
func (l *RichLabel) ClickAt(p Point) {
	if href, ok := l.linkAt(p); ok && l.OnLinkClick != nil {
		l.OnLinkClick(href)
		return
	}
	if l.selCtl != nil {
		l.selCtl.SelectClick(p)
		return
	}
	if l.selectable {
		l.selDrag = false
		l.ClearSelection()
	}
}

// HoverMove records the pointer position for link lookups.
func (l *RichLabel) HoverMove(p Point) {
	l.hoverP, l.hoverValid = p, true
}

// SetHovered forgets the pointer position on leave.
func (l *RichLabel) SetHovered(on bool) {
	if !on && l.hoverValid {
		l.hoverValid = false
		l.invalidateState(style.Hover)
	}
}

// CursorName asks for the pointing hand while the pointer sits on a
// link run.
func (l *RichLabel) CursorName() string {
	if l.hoverValid {
		if _, ok := l.linkAt(l.hoverP); ok {
			return "hand1"
		}
	}
	return ""
}

// Role implements Roleer: a label, unless SetAccessibleRole named
// another.
func (l *RichLabel) Role() Role {
	if l.role != RoleNone {
		return l.role
	}
	return RoleLabel
}

// SetAccessibleRole makes the label read to assistive technology as
// role at level (a heading of a document at its level, a paragraph at
// 0) rather than as a label; RoleNone restores the label.
func (l *RichLabel) SetAccessibleRole(role Role, level int) {
	if l.role == role && l.level == level {
		return
	}
	l.role, l.level = role, level
	MarkA11yChanged()
}

// AccessibleLevel implements AccessibleLeveler: the level
// SetAccessibleRole gave.
func (l *RichLabel) AccessibleLevel() int { return l.level }

// HitTest returns the label when p is inside its bounds.
func (l *RichLabel) HitTest(p Point) Widget {
	return l.HitLeaf(l, p)
}

func (l *RichLabel) hoverState() style.State { return stateIf(l.hoverValid, style.Hover) }

func (l *RichLabel) hasTextContent() bool { return l.text != "" }

func (l *RichLabel) elementName() (Widget, string) { return l, "label" }
