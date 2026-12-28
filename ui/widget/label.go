package widget

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/internal/style"
)

// EllipsizeMode names where an overflowing label truncates. It is
// render.EllipsizeMode; the alias lets label call sites read against
// the widget package.
type EllipsizeMode = render.EllipsizeMode

const (
	// EllipsizeNone never truncates: long text overflows and clips.
	EllipsizeNone = render.EllipsizeNone
	// EllipsizeStart cuts from the front: "…cated text".
	EllipsizeStart = render.EllipsizeStart
	// EllipsizeMiddle keeps the head and the tail: "trunc…text" - the
	// mode for paths and filenames.
	EllipsizeMiddle = render.EllipsizeMiddle
	// EllipsizeEnd cuts from the back: "truncated te…".
	EllipsizeEnd = render.EllipsizeEnd
)

// Label paints text. It is passive: it hits as itself but has no
// interaction behavior.
//
// The default is one line whose text overflows a narrow arrangement and
// clips. SetWrap turns on word wrapping at the width it is given -
// Measure then reports one line height per wrapped row - and SetEllipsize
// truncates with an ellipsis instead, at the start, middle, or end.
// With both on, wrapping fills rows and the ellipsis applies to the
// final row only (GTK's rule): a lone unbreakable token left
// overflowing there truncates rather than spilling. A label too small
// for its text is the classic tooltip case: keep the full text in
// SetTooltip and let the mode shorten what paints.
type Label struct {
	node
	face   render.Font
	text   string
	sizePx float64
	color  render.Color
	align  render.Alignment
	dir    Direction
	wrap   bool
	ell    EllipsizeMode
	// pretty keeps a wrapped paragraph from ending in a lone word
	// (SetPrettyWrap).
	pretty bool
	// flow narrows the first rows for a float beside them (setFlow);
	// flowShown is the flow the label was last arranged with, which a
	// parent trying another flow on the way to the same one keeps.
	flow, flowShown labelFlow
	// maxChars caps the natural width at that many approximate
	// character widths (GTK max-width-chars); 0 is uncapped.
	maxChars int
	// widthChars floors the natural width at that many approximate
	// character widths (GTK width-chars); 0 is unset.
	widthChars int
	// maxLines caps a wrapping, ellipsizing label at that many rows
	// (GTK lines); 0 is uncapped.
	maxLines int
	// reserved are texts the label measures at least as wide as
	// (SetReservedTexts).
	reserved []string
	shaped   *render.ShapedText
	epoch    uint64
	// rows are the label's last two wraps, the latest first: an item
	// measures its description unflowed and then flowed in one layout,
	// and the two must not evict each other.
	rows [2]wrapMemo
	// retexted is the line the label showed before SetText changed its
	// text, for the damage of the change; zero when it owes none.
	retexted textLine
}

// textLine is a label's single line as its paint draws it: the shaped
// text, its pen and the bounds it lies in.
type textLine struct {
	sh          *render.ShapedText
	x, baseline int
	bounds      render.Rect
}

type wrapKey struct {
	face     render.Font
	text     string
	px       float64
	width    float64
	wrap     bool
	pretty   bool
	flow     labelFlow
	opts     render.WrapOptions
	ell      EllipsizeMode
	maxLines int
	indent   float64
}

// labelFlow is a float's room beside a wrapped label's first rows: the
// first rows rows break cut pixels short of the width, the rest at the
// whole width, as text runs around a float and then under it.
type labelFlow struct{ cut, rows int }

// setFlow lets the label's first rows rows break cut pixels short, the
// rows after them at the whole width: the parent placing a float beside
// those rows (an item's actions) sets it before it measures or arranges
// the label at the whole width. It changes only this label's rows, so
// it drops only this label's measures.
func (l *Label) setFlow(f labelFlow) {
	if f.cut <= 0 || f.rows <= 0 {
		f = labelFlow{}
	}
	if l.flow == f {
		return
	}
	l.flow = f
	l.dropMeasureCache()
}

type wrapMemo struct {
	key   wrapKey
	lines []string
}

// NewLabel returns a label that paints text with tf
// in color. tf.Font may be a render.Chain for mixed-script
// fallback. Constructor argument order is the toolkit-wide one: tf,
// then the content, then colors. A nil tf.Font panics here
// (see requireFace) instead of failing later, in shaping.
func NewLabel(tf TextFace, text string, color render.Color) *Label {
	face, sizePx := tf.Font, tf.Px
	l := &Label{face: requireFace("widget.NewLabel", face), sizePx: sizePx, text: text, color: color}
	l.retext()
	return l
}

// SetText replaces the label text and repaints it. A single line whose
// every cached measure answers the same for the new text (a reading
// held to its reserved width, digits of one width) owes paint alone;
// any other change lays the label's branch out again.
func (l *Label) SetText(text string) {
	if l.text == text {
		return
	}
	if l.retexted.sh == nil {
		l.retexted, _ = l.plainLine()
	}
	oneLine := l.measuredAlongBoth() && !l.multiline(l.style(l))
	l.text = text
	l.retext()
	if oneLine && l.measuresHold() {
		l.resettleInk()
	} else {
		l.dropLayout()
	}
	if l.retexted.sh != nil {
		l.owePaint(damageState)
	} else {
		l.Invalidate()
	}
	liveTextChanged(l, text)
}

// measuresHold reports whether the label, one line, answers every
// measure it cached as it did: no layout above it reads another size.
func (l *Label) measuresHold() bool {
	l.freshFaces()
	v := l.style(l)
	if l.multiline(v) {
		return false
	}
	for _, e := range l.measures {
		if e.ok && l.request(v, e.axis, e.forSize) != e.out {
			return false
		}
	}
	return true
}

// takeDamage owes, for a text change that left the line where it was,
// the pixels of the glyphs that changed (render.TextChange), not the
// whole label: a clock's tick repaints the digits that turned.
func (l *Label) takeDamage() (render.Rect, []render.Rect, bool) {
	if was := l.retexted; was.sh != nil {
		l.retexted = textLine{}
		if r, ok := l.textChange(was); ok {
			l.owe(r)
		} else {
			l.invalid = true
			l.owe(was.overflow())
			if now, ok := l.plainLine(); ok {
				l.owe(now.overflow())
			}
		}
	}
	return l.node.takeDamage()
}

// owe adds r, in root coordinates, to the damage the walk takes.
func (l *Label) owe(r render.Rect) {
	if !r.Empty() {
		st := l.rareState()
		st.extras = append(st.extras, r)
	}
}

// overflow is the logical rect the glyphs of a line wider than the
// label reach past its bounds, which a repaint of the bounds misses;
// empty for a line that fits, and the bounds when a glyph's extents
// are unknown.
func (t textLine) overflow() render.Rect {
	if t.sh.Advance() <= float64(t.bounds.W) {
		return render.Rect{}
	}
	reach, ok := t.sh.InkOverhang()
	if !ok {
		return t.bounds
	}
	ascent, descent := int(math.Ceil(t.sh.Ascent())), int(math.Ceil(t.sh.Descent()))
	return reach.Grow(render.Rect{X: t.x, Y: t.baseline - ascent, W: int(math.Ceil(t.sh.Advance())), H: ascent + descent})
}

// textChange is the rect a text change from the line was repaints:
// false unless the label still lies where it did and draws one plain
// line, whose pixels outside the changed glyphs stay as they were.
func (l *Label) textChange(was textLine) (render.Rect, bool) {
	now, ok := l.plainLine()
	scale := DeviceScaleOf(l)
	if !ok || now.bounds != was.bounds || scale.Num == 0 {
		return render.Rect{}, false
	}
	return render.TextChange(was.sh, was.x, was.baseline, now.sh, now.x, now.baseline, scale)
}

// plainLine is the line Paint draws when the text alone decides its
// pixels: a laid-out, shown label of one line drawn whole, with no
// ellipsis, first letter, pseudo-element, decoration or shadow.
func (l *Label) plainLine() (textLine, bool) {
	if l.unlaid() || l.bounds.Empty() || l.pseudo != nil || !ownVisible(l) {
		return textLine{}, false
	}
	v := l.style(l)
	if l.multiline(v) || v.TextShadow.N > 0 || cssDecoration(v).Lines != 0 {
		return textLine{}, false
	}
	b := boxOf(v, render.Insets{})
	content := b.padding.Shrink(b.border.Shrink(l.bounds))
	face, px := l.effStyleIn(v)
	tp := l.textPaint(v, TextFace{Font: face, Px: px})
	text, line, fl, ellipsized := l.singleLine(v, content, tp)
	if fl != nil || ellipsized || line.H < tp.lineH {
		return textLine{}, false
	}
	sh := tp.face.ShapeDir(text, tp.px, tp.dir)
	x, baseline := render.AlignedPen(sh, line, tp.align, tp.dir)
	return textLine{sh: sh, x: x, baseline: baseline, bounds: l.bounds}, true
}

// Text returns the current label text.
func (l *Label) Text() string {
	return l.text
}

// SetFace swaps the shaping face (a fallback chain works here too);
// the shaped caches drop and the bounds invalidate.
func (l *Label) SetFace(face render.Font) {
	if l.face == face {
		return
	}
	l.face = requireFace("(*Label).SetFace", face)
	l.retext()
	l.InvalidateLayout()
}

// SizePx returns the shaping size in logical pixels.
func (l *Label) SizePx() float64 { return l.sizePx }

// SetSizePx changes the shaping size; the shaped caches drop and the
// bounds invalidate.
func (l *Label) SetSizePx(px float64) {
	if l.sizePx == px {
		return
	}
	l.sizePx = px
	l.retext()
	l.InvalidateLayout()
}

// SetAlignment selects horizontal placement when the arranged rect is
// wider than the text; wrapped rows align individually.
func (l *Label) SetAlignment(a render.Alignment) {
	if l.align == a {
		return
	}
	l.align = a
	l.Invalidate()
}

// Alignment returns the horizontal placement.
func (l *Label) Alignment() render.Alignment { return l.align }

// SetDirection selects the base paragraph direction the text resolves
// and lays out with. DirectionAuto (the default) reads it off the
// text's first strong character, so a Hebrew- or Arabic-first label
// mirrors on its own; DirectionLTR and DirectionRTL force the base,
// and start/end alignment mirrors with it. Changing the direction
// re-resolves the text and drops the measure cache.
func (l *Label) SetDirection(d Direction) {
	if l.dir == d {
		return
	}
	l.dir = d
	l.retext()
	l.InvalidateLayout()
}

// Direction returns the base paragraph direction the label resolves
// with.
func (l *Label) Direction() Direction { return l.dir }

// SetWrap toggles word wrapping at the width the label is given.
// Measure then needs only the widest word and reports one line height
// per row at a width, breaking at
// Unicode UAX #14 opportunities (spaces, hyphens, CJK); a run with no
// opportunity before the width - an unbreakable token - keeps its own
// row and overflows, clipped, never disappearing. Changing the mode
// drops the measure cache.
func (l *Label) SetWrap(on bool) {
	if l.wrap == on {
		return
	}
	l.wrap = on
	l.InvalidateLayout()
}

// SetPrettyWrap wraps as CSS text-wrap: pretty does: when the last row
// would hold one word alone, the rows break narrower, as wide as still
// carries a word down to it in as many rows, so a paragraph never ends
// in an orphan its width could avoid. The rows' count, and so the
// label's height, stay what plain wrapping gives.
func (l *Label) SetPrettyWrap(on bool) {
	if l.pretty == on {
		return
	}
	l.pretty = on
	l.Invalidate()
}

// Wrap reports whether the label wraps at the width it is given.
func (l *Label) Wrap() bool { return l.wrap }

// SetEllipsize selects where an overflowing line truncates with an
// ellipsis: at the end, at the start, in the middle (paths and
// filenames), or not at all. With wrap on, the ellipsis applies to the
// final row only; otherwise it applies to the single line. The label's
// text is never rewritten - pair the mode with SetTooltip to keep the
// whole string reachable. Changing the mode drops the measure cache.
func (l *Label) SetEllipsize(mode EllipsizeMode) {
	if l.ell == mode {
		return
	}
	l.ell = mode
	l.InvalidateLayout()
}

// Ellipsize returns the label's truncation mode.
func (l *Label) Ellipsize() EllipsizeMode { return l.ell }

// SetMaxWidthChars caps the label's natural width at n approximate
// character widths (GTK's max-width-chars): longer text overflows the
// cap and truncates by the ellipsize mode. n <= 0 removes the cap.
func (l *Label) SetMaxWidthChars(n int) {
	n = max(n, 0)
	if l.maxChars == n {
		return
	}
	l.maxChars = n
	l.InvalidateLayout()
}

// MaxWidthChars returns the width cap in characters, 0 when uncapped.
func (l *Label) MaxWidthChars() int { return l.maxChars }

// SetMaxLines limits a wrapping, ellipsizing label to n rows (GTK's
// set_lines): the text past row n folds into the final row, which the
// ellipsize mode truncates. Like GTK it has no effect unless the label
// both wraps and ellipsizes. n <= 0 removes the limit.
func (l *Label) SetMaxLines(n int) {
	n = max(n, 0)
	if l.maxLines == n {
		return
	}
	l.maxLines = n
	l.InvalidateLayout()
}

// MaxLines returns the row limit, 0 when unlimited.
func (l *Label) MaxLines() int { return l.maxLines }

// SetWidthChars floors the label's natural width at n approximate
// character widths (GTK's width-chars): a shorter text still measures
// that wide, so labels of one row line up. n <= 0 restores the text's
// own width.
func (l *Label) SetWidthChars(n int) {
	n = max(n, 0)
	if l.widthChars == n {
		return
	}
	l.widthChars = n
	l.InvalidateLayout()
}

// WidthChars returns the natural-width floor in characters, 0 when
// unset.
func (l *Label) WidthChars() int { return l.widthChars }

// SetReservedTexts makes the label measure at least as wide as each of
// texts would in its face and size: a reading reserving the widest
// value it shows holds its width as the value changes, so a change
// within them lays nothing out again. None restores the text's own
// width.
func (l *Label) SetReservedTexts(texts ...string) {
	if slices.Equal(l.reserved, texts) {
		return
	}
	l.reserved = slices.Clone(texts)
	l.InvalidateLayout()
}

// approxCharSample stands in for pango's per-language sample text: the
// approximate character width is its mean advance.
const approxCharSample = "abcdefghijklmnopqrstuvwxyz0123456789"

// charsWidth is n approximate character widths in pixels: the
// width-chars and max-width-chars unit.
func (l *Label) charsWidth(n int) int {
	face, px := l.effStyle()
	return int(math.Ceil(approxCharPx(TextFace{Font: face, Px: px}) * float64(n)))
}

// CharsWithin is how many approximate character widths fit in px, the
// max-width-chars that holds the label's natural width to px.
func (l *Label) CharsWithin(px int) int {
	face, size := l.effStyle()
	return int(float64(px) / approxCharPx(TextFace{Font: face, Px: size}))
}

// approxCharPx is tf.Font's approximate character width at tf.Px: the mean
// advance of approxCharSample.
func approxCharPx(tf TextFace) float64 {
	face, px := tf.Font, tf.Px
	return face.Shape(approxCharSample, px).Advance() / float64(len(approxCharSample))
}

// effStyleIn resolves the paint parameters one cascade value implies:
// the face (a font-family/font-weight declaration shaped through the
// installed face resolver, else the constructor face - a variable one
// taking the weight on its wght axis), its font-variation-settings and
// tnum twin (styledFace), and the size (font-size, else the
// constructor size).
func (l *Label) effStyleIn(v *style.Values) (render.Font, float64) {
	return styledText(l.face, l.sizePx, v)
}

// styledText is the face and the size the cascade v sets text of base at
// sizePx in.
func styledText(base render.Font, sizePx float64, v *style.Values) (render.Font, float64) {
	px := fontPx(v, sizePx)
	face, weight := base, 0
	if v.Has(style.PropFontWeight) {
		weight = v.FontWeight
	}
	if v.Has(style.PropFontFamily) || weight != 0 {
		family := ""
		if v.Has(style.PropFontFamily) {
			family = v.FontFamily
		}
		if f, ok := resolveFace(family, weight, base); ok {
			face, weight = f, 0 // the resolver served the weight
		}
	}
	return styledFaceOf(face, v, weight, int(px)), px
}

// effStyle is effStyleIn over the widget's current cascade.
func (l *Label) effStyle() (render.Font, float64) { return l.effStyleIn(l.style(l)) }

// styleRestyled implements styleRestyler: a changed effective face,
// size, text transform or white-space collapsing reshapes the cached
// run and drops the measure cache.
func (l *Label) styleRestyled(old, new style.Values) {
	of, opx := l.effStyleIn(&old)
	nf, npx := l.effStyleIn(&new)
	if of != nf || opx != npx || old.TextTransform != new.TextTransform ||
		old.Has(style.PropWhiteSpace) != new.Has(style.PropWhiteSpace) || old.WhiteSpace != new.WhiteSpace ||
		l.effDirection(&old) != l.effDirection(&new) {
		l.retext()
		if !l.unlaid() {
			l.InvalidateLayout()
		}
	}
}

// textColor is the ink: the programmatic color when set, else the
// stylesheet's (direct or inherited), else the constructor value —
// zero paints nothing, the no-stylesheet behavior.
func (l *Label) textColor(v *style.Values) render.Color {
	return textInk(l.color, v)
}

// shown is the text as painted: the stylesheet's text-transform
// applied (uppercase, lowercase, capitalize), then a declared
// white-space's collapsing.
func (l *Label) shown() string {
	v := l.style(l)
	return collapseSpaces(transformText(l.text, v.TextTransform), v)
}

// collapseSpaces applies a declared white-space's collapsing (CSS
// Text 3 §4.1): normal and nowrap collapse spaces and newlines,
// pre-line spaces only; the preserving values, and an undeclared
// white-space (the toolkit's text as written), keep s.
func collapseSpaces(s string, v *style.Values) string {
	if !v.Has(style.PropWhiteSpace) {
		return s
	}
	switch v.WhiteSpace {
	case style.WhiteSpaceNormal, style.WhiteSpaceNowrap:
		return render.CollapseWhiteSpace(s)
	case style.WhiteSpacePreLine:
		return render.CollapseSpaces(s)
	}
	return s
}

// effDirection is the base paragraph direction the label resolves
// with: the CSS direction (and unicode-bidi's overrides, which force
// the base the same way) over the programmatic one.
func (l *Label) effDirection(v *style.Values) Direction {
	if d, ok := cssDirection(v); ok {
		return d
	}
	if v.Has(style.PropUnicodeBidi) && (v.UnicodeBidi == style.BidiOverride || v.UnicodeBidi == style.BidiIsolateOverride) {
		if l.run().RTL() {
			return DirectionRTL
		}
		return DirectionLTR
	}
	return l.dir
}

// alignOf is the horizontal placement: the CSS text-align over the
// programmatic alignment, left and right absolute against the
// resolved direction (start and end mirror with it).
func (l *Label) alignOf(v *style.Values) render.Alignment {
	if !v.Has(style.PropTextAlign) {
		return l.align
	}
	rtl := l.run().RTL()
	switch v.TextAlign {
	case style.AlignEnd:
		return render.AlignEnd
	case style.AlignLeft:
		if rtl {
			return render.AlignEnd
		}
		return render.AlignStart
	case style.AlignRight:
		if rtl {
			return render.AlignStart
		}
		return render.AlignEnd
	case style.AlignCenter:
		return render.AlignCenter
	default: // start, and justify on a single line
		return render.AlignStart
	}
}

// justifies reports whether wrapped rows distribute their leftover
// width across the spaces (text-align justify: everything but the
// final row).
func (l *Label) justifies(v *style.Values) bool {
	return v.Has(style.PropTextAlign) && v.TextAlign == style.AlignJustify
}

// wrapOf is whether rows wrap at the width given: white-space
// nowrap and pre turn wrapping off, pre-wrap, pre-line and
// break-spaces on; normal keeps the programmatic mode.
func (l *Label) wrapOf(v *style.Values) bool {
	if v.Has(style.PropLineClamp) && v.LineClamp > 0 {
		return true
	}
	if !v.Has(style.PropWhiteSpace) {
		return l.wrap
	}
	switch v.WhiteSpace {
	case style.WhiteSpaceNowrap, style.WhiteSpacePre:
		return false
	}
	return true
}

// multiline reports whether the label lays out rows rather than one
// line: it wraps, or a white-space that preserves newlines keeps one.
func (l *Label) multiline(v *style.Values) bool {
	if l.wrapOf(v) {
		return true
	}
	if !v.Has(style.PropWhiteSpace) || v.WhiteSpace == style.WhiteSpaceNormal || v.WhiteSpace == style.WhiteSpaceNowrap {
		return false
	}
	return strings.Contains(l.shown(), "\n")
}

// ellOf is the truncation mode: line-clamp implies an end ellipsis,
// text-overflow ellipsis takes end when nothing stronger is set, and
// clip clears a stylesheet ellipsis.
func (l *Label) ellOf(v *style.Values) EllipsizeMode {
	if v.Has(style.PropLineClamp) && v.LineClamp > 0 {
		return EllipsizeEnd
	}
	if v.Has(style.PropTextOverflow) {
		if v.Overflow == style.TextOverflowEllipsis {
			if l.ell == EllipsizeNone {
				return EllipsizeEnd
			}
			return l.ell
		}
		return EllipsizeNone
	}
	return l.ell
}

// maxLinesOf is the row cap: CSS line-clamp over GTK's lines.
func (l *Label) maxLinesOf(v *style.Values) int {
	if v.Has(style.PropLineClamp) && v.LineClamp > 0 {
		return v.LineClamp
	}
	return l.maxLines
}

// wrapOpts is the CSS wrap configuration the breaker takes: word-break,
// hyphens (manual, the initial value, when undeclared), line-break
// anywhere, overflow-wrap, the white-space family's space
// preservation, and the first row's text-indent.
func (l *Label) wrapOpts(v *style.Values) render.WrapOptions {
	var o render.WrapOptions
	switch v.WordBreak {
	case style.WordBreakBreakAll:
		o.Break = render.WrapWordBreakAll
	case style.WordBreakKeepAll:
		o.Break = render.WrapWordKeepAll
	}
	switch {
	case !v.Has(style.PropHyphens), v.Hyphens == style.HyphensManual:
		o.Hyphens = render.HyphensManual
	case v.Hyphens == style.HyphensAuto:
		o.Hyphens = render.HyphensAuto
	}
	o.Anywhere = v.LineBreak == style.LineBreakAnywhere
	o.BreakWords = v.OverflowWrap != style.OverflowWrapNormal
	switch v.WhiteSpace {
	case style.WhiteSpacePre, style.WhiteSpacePreWrap:
		o.Spaces = render.SpacesPreserve
	case style.WhiteSpaceBreakSpaces:
		o.Spaces = render.SpacesBreak
	}
	o.Indent = l.indentOf(v)
	return o
}

// minContentOpts is the breaking that sets the min-content width: every
// soft wrap opportunity, with overflow-wrap's emergency breaks counting
// only under anywhere (CSS Text 3 §5.5) and no indent.
func (l *Label) minContentOpts(v *style.Values) render.WrapOptions {
	o := l.wrapOpts(v)
	o.BreakWords = v.OverflowWrap == style.OverflowWrapAnywhere
	o.Indent = 0
	return o
}

// indentOf is the first row's indent (text-indent) at the start edge.
func (l *Label) indentOf(v *style.Values) float64 {
	if !v.Has(style.PropTextIndent) {
		return 0
	}
	return v.TextIndent
}

// retext re-resolves and reshapes the run under the label's base
// direction and refreshes the cached natural size.
func (l *Label) retext() {
	l.rows = [2]wrapMemo{}
	l.shaped = nil
}

// run is the text shaped as the label shows it now, shaped on first
// need after a change: a label built and its text set before a
// container parents it styles and shapes once, under the cascade it
// will paint with, not once alone and again in place. A laid-out label
// without a shape is unbounded, and its shape bounds it again (closeInk).
func (l *Label) run() *render.ShapedText {
	if l.shaped != nil && l.epoch == faceEpoch.Load() {
		return l.shaped
	}
	face, px := l.effStyle()
	shown := l.shown()
	settleFaces(face, shown)
	l.epoch = faceEpoch.Load()
	l.rows = [2]wrapMemo{}
	l.shaped = face.ShapeDir(shown, px, l.effDirection(l.style(l)))
	l.noteShaped(l.shaped)
	if !l.inkClosed && l.arranges > 0 {
		l.markBranchDamaged()
	}
	return l.shaped
}

func (l *Label) freshFaces() {
	if l.epoch != faceEpoch.Load() {
		l.retext()
	}
}

// lineBox is the line height the label lays text out at: the CSS
// line-height when the style sets one - a unitless number resolved
// against the size the label paints at, which a cascade without a
// font-size does not know - else the shaped line's natural ascent plus
// descent.
func (l *Label) lineBox(v *style.Values) int {
	if v.Has(style.PropLineHeight) && v.LineHeightFactor > 0 {
		_, px := l.effStyleIn(v)
		return int(math.Ceil(v.LineHeightFactor * px))
	}
	if lh := pickf(v, style.PropLineHeight, 0); lh > 0 {
		return int(math.Ceil(lh))
	}
	return l.run().LineHeight()
}

// Measure reports the text's request inside the CSS box (padding,
// border, margin, min sizes), GTK's label measure. Across: its natural
// width is the text unwrapped; its minimum is the ellipsis when it
// ellipsizes, else the widest word when it wraps, else the whole text,
// so it overflows rather than clip; max-width-chars holds
// the natural width of one that can narrow, and width-chars floors
// both. Down: the rows it lays out
// at the width it is given, or at its natural width before any. Widths
// round up: Paint ellipsizes (and wraps) against the raw advance, so a
// width rounded to nearest would truncate a text laid out at exactly
// its natural size.
func (l *Label) Measure(axis Axis, forSize int) Sizes {
	if s, ok := l.measureHit(axis, forSize); ok {
		return s
	}
	l.freshFaces()
	v := l.style(l)
	return l.measureStore(axis, forSize, l.request(v, axis, forSize))
}

// request is the label's measure along axis at forSize under v, past
// the cache.
func (l *Label) request(v *style.Values, axis Axis, forSize int) Sizes {
	return measureBox(v, boxOf(v, render.Insets{}), axis, forSize, l.textRequest)
}

// textRequest is the content box's request along axis at forSize.
func (l *Label) textRequest(axis Axis, forSize int) Sizes {
	v := l.style(l)
	if axis == Column {
		if !l.multiline(v) {
			return FixedSizes(l.lineBox(v))
		}
		width := forSize
		if width == Unknown {
			width = l.textRequest(Row, Unknown).Nat
		}
		return FixedSizes(len(l.wrapped(float64(width))) * l.lineBox(v))
	}
	face, px := l.effStyle()
	indent := l.indentOf(v)
	natural := l.run().Advance() + indent
	if l.multiline(v) {
		natural = 0
		for i, ln := range l.wrapped(math.Inf(1)) {
			adv := face.Shape(ln, px).Advance()
			if i == 0 {
				adv += indent
			}
			natural = math.Max(natural, adv)
		}
	}
	req := FixedSizes(int(math.Ceil(natural)))
	switch {
	case l.ellOf(v) != EllipsizeNone:
		req.Min = min(int(math.Ceil(face.Shape(render.Ellipsis, px).Advance()+indent)), req.Nat)
	case l.wrapOf(v) && l.text != "":
		widest := 0.0
		for _, tok := range render.WrapTextOpts(face, l.shown(), 1, px, l.minContentOpts(v)) {
			widest = math.Max(widest, face.Shape(tok, px).Advance())
		}
		req.Min = min(int(math.Ceil(widest)), req.Nat)
	}
	if l.maxChars > 0 && req.Min < req.Nat {
		req.Nat = max(min(req.Nat, l.charsWidth(l.maxChars)), req.Min)
	}
	if l.widthChars > 0 {
		req = req.atLeast(l.charsWidth(l.widthChars))
	}
	for _, t := range l.reserved {
		req = req.atLeast(int(math.Ceil(face.Shape(t, px).Advance() + indent)))
	}
	return req
}

// wrapped lays the text out in rows at width - soft-wrapped when the
// label wraps, split only at preserved newlines when it does not -
// ellipsizing the final row when a mode is set: the shared body of
// Measure and Paint, so the label reports and draws the same rows.
func (l *Label) wrapped(width float64) []string {
	k := l.wrapKeyAt(width)
	switch {
	case l.rows[0].lines != nil && l.rows[0].key == k:
	case l.rows[1].lines != nil && l.rows[1].key == k:
		l.rows[0], l.rows[1] = l.rows[1], l.rows[0]
	default:
		l.rows[1], l.rows[0] = l.rows[0], wrapMemo{key: k, lines: wrapRows(k)}
	}
	return l.rows[0].lines
}

// wrapKeyAt is the key of the label's rows at width under its cascade.
func (l *Label) wrapKeyAt(width float64) wrapKey {
	face, px := l.effStyle()
	v := l.style(l)
	return wrapKey{
		face: face, text: l.shown(), px: px, width: width, wrap: l.wrapOf(v), pretty: l.pretty, flow: l.flow, opts: l.wrapOpts(v),
		ell: l.ellOf(v), maxLines: l.maxLinesOf(v), indent: l.indentOf(v),
	}
}

// rowsAt is how many rows the whole text wraps into at width, its first
// rows running around a float as flow says, with no row cap.
func (l *Label) rowsAt(width int, flow labelFlow) int {
	k := l.wrapKeyAt(float64(width))
	k.flow, k.maxLines, k.ell = flow, 0, EllipsizeNone
	if flow.cut <= 0 || flow.rows <= 0 {
		k.flow = labelFlow{}
	}
	return len(wrapRows(k))
}

func wrapRows(k wrapKey) []string {
	breakAt := k.width
	if !k.wrap {
		breakAt = math.Inf(1)
	}
	var lines []string
	switch {
	case k.wrap && k.flow.rows > 0:
		lines = flowRows(k)
	default:
		lines = render.WrapTextOpts(k.face, k.text, breakAt, k.px, k.opts)
		if k.wrap && k.pretty {
			lines = prettyRows(k, lines)
		}
	}
	if k.maxLines > 0 && k.ell != EllipsizeNone && len(lines) > k.maxLines {
		lines = append(lines[:k.maxLines-1], strings.Join(lines[k.maxLines-1:], " "))
	}
	if last := len(lines) - 1; k.ell != EllipsizeNone && lines[last] != "" {
		w := k.width
		if last == 0 {
			w -= k.indent
		}
		if last < k.flow.rows {
			w -= float64(k.flow.cut)
		}
		lines[last] = render.EllipsizeText(k.face, lines[last], k.ell, w, k.px)
	}
	return lines
}

// flowRows breaks k's text around its flow: its first rows short of the
// float, then what is left at the whole width, wrapped pretty when k
// is. Rows the text does not hold where the breaker put them (an
// inserted hyphen) keep the whole text short of the float.
func flowRows(k wrapKey) []string {
	short := render.WrapTextOpts(k.face, k.text, k.width-float64(k.flow.cut), k.px, k.opts)
	if len(short) <= k.flow.rows {
		return short
	}
	at := 0
	for _, row := range short[:k.flow.rows] {
		row = strings.TrimSpace(row)
		i := strings.Index(k.text[at:], row)
		if i < 0 {
			return short
		}
		at += i + len(row)
	}
	rest := k
	rest.text, rest.flow = strings.TrimLeft(k.text[at:], " \t\n"), labelFlow{}
	rest.opts.Indent = 0
	under := render.WrapTextOpts(rest.face, rest.text, rest.width, rest.px, rest.opts)
	if rest.pretty {
		under = prettyRows(rest, under)
	}
	return append(short[:k.flow.rows:k.flow.rows], under...)
}

// prettyRows rewraps lines, k's text at k's width, whose last row is
// one word alone, at the widest narrower width that brings a second word
// down to it without adding a row; lines as they are when none does.
// It searches the width by halves, the rows of a narrower width holding
// at least as many words on the last row and never fewer rows.
func prettyRows(k wrapKey, lines []string) []string {
	n := len(lines)
	if n < 2 || strings.ContainsAny(strings.TrimSpace(lines[n-1]), " \t") || strings.Contains(k.text, "\n") {
		return lines
	}
	wrap := func(w float64) []string { return render.WrapTextOpts(k.face, k.text, w, k.px, k.opts) }
	pretty := func(rows []string) bool {
		return len(rows) == n && strings.ContainsAny(strings.TrimSpace(rows[n-1]), " \t")
	}
	var best []string
	lo, hi := k.width/2, k.width
	for hi-lo > 1 {
		mid := (lo + hi) / 2
		rows := wrap(mid)
		switch {
		case len(rows) > n:
			lo = mid
		case pretty(rows):
			best, lo = rows, mid
		default:
			hi = mid
		}
	}
	if best == nil {
		return lines
	}
	return best
}

// Arrange records the border box inside r, the margin box.
func (l *Label) Arrange(r render.Rect) {
	border, _ := boxRects(boxOf(l.style(l), render.Insets{}), r)
	l.node.Arrange(border)
	if l.flow != l.flowShown {
		l.flowShown = l.flow
		l.Invalidate()
	}
}

// Paint draws the label's CSS layers (when the stylesheet gives it
// any), then the text inside the content box: the rows when the label
// is multiline, the single line ellipsized as configured otherwise.
func (l *Label) Paint(cv *render.Canvas) {
	l.freshFaces()
	v := l.style(l)
	if l.outsideClip(cv) {
		return
	}
	b := boxOf(v, render.Insets{})
	radii := radiusOr(v, 0)
	fx := pushEffects(cv, v, l.bounds, radii)
	cv = fx.cv
	if bg := pickc(0, v, style.PropBackgroundColor, 0); bg != 0 || hasBoxLayers(v) {
		paintBoxBehind(cv, v, l.bounds, radii, b.border, bg)
	}
	paintPseudos(cv, l, nodeOf(l), v)
	content := b.padding.Shrink(b.border.Shrink(l.bounds))
	face, px := l.effStyleIn(v)
	tp := l.textPaint(v, TextFace{Font: face, Px: px})
	if clip, ok := overflowClipOf(v, l.bounds); ok {
		prev := cv.PushClip(clip)
		l.paintText(cv, v, content, tp)
		cv.PopClip(prev)
	} else {
		l.paintText(cv, v, content, tp)
	}
	paintOutline(cv, v, l.bounds, radii)
	fx.pop()
}

// PaintGlyphs draws the label's text alone, laid out as Paint lays it
// out, in col and shifted by (dx, dy) logical pixels: no CSS box,
// shadow or decoration, and no ::first-letter color. It is the glyphs'
// coverage for an effect that fills them with something other than
// ink, drawn onto a canvas of its own.
func (l *Label) PaintGlyphs(cv *render.Canvas, col render.Color, dx, dy int) {
	l.freshFaces()
	v := l.style(l)
	b := boxOf(v, render.Insets{})
	content := b.padding.Shrink(b.border.Shrink(l.bounds))
	content.X += dx
	content.Y += dy
	face, px := l.effStyleIn(v)
	tp := l.textPaint(v, TextFace{Font: face, Px: px})
	tp.col, tp.deco, tp.shadows, tp.inkOnly = col, render.Decoration{}, &style.Shadows{}, true
	l.paintText(cv, v, content, tp)
}

func (l *Label) outsideClip(cv *render.Canvas) bool {
	_, reach, closed := l.ownInk()
	if !closed {
		return false
	}
	clip := cv.Clip()
	return cv.MapRect(l.ink.Grow(reach.Grow(l.bounds))).Intersect(clip).Empty()
}

func hasCombiningMark(s string) bool {
	for _, r := range s {
		if r >= utf8.RuneSelf && unicode.Is(unicode.M, r) {
			return true
		}
	}
	return false
}

// paintText draws the text inside the content box: the rows when the
// label is multiline, the single line ellipsized as configured
// otherwise.
func (l *Label) paintText(cv *render.Canvas, v *style.Values, content render.Rect, tp textPaint) {
	if l.multiline(v) {
		l.paintWrapped(cv, tp, content, v)
		return
	}
	text, line, fl, _ := l.singleLine(v, content, tp)
	if fl != nil {
		l.drawFirstLetter(cv, fl, tp, text, line)
		return
	}
	l.drawLine(cv, tp, text, line, 0)
}

// singleLine is what a one-line label draws inside the content box: the
// text, ellipsized when it overflows (ellipsized), the CSS line box it
// draws in, and the ::first-letter cascade that styles its first
// cluster, nil for none.
func (l *Label) singleLine(v *style.Values, content render.Rect, tp textPaint) (text string, line render.Rect, firstLetter *style.Values, ellipsized bool) {
	text = l.shown()
	line = l.indented(content, l.indentOf(v))
	if ell := l.ellOf(v); ell != EllipsizeNone && l.run().Advance() > float64(line.W) {
		text, ellipsized = render.EllipsizeText(tp.face, text, ell, float64(line.W), tp.px), true
	}
	// The CSS line box, centered in the content box (or overflowing a
	// shorter one), holds the glyphs centered in it: half-leading for a
	// line-height taller than the glyphs, overflow for a smaller one,
	// never a skipped draw. Unstyled labels keep the plain centering
	// draw.
	if v.Has(style.PropLineHeight) {
		if h := l.lineBox(v); h > line.H {
			line.H = h
		} else if h < line.H {
			line.Y += (line.H - h) / 2
			line.H = h
		}
	}
	if fl := PseudoStyle(l, "first-letter"); fl != nil && text != "" &&
		fl.HasAny(style.PropColor, style.PropFontSize, style.PropFontWeight, style.PropFontFamily) {
		firstLetter = fl
	}
	return text, line, firstLetter, ellipsized
}

// textPaint is what one label draw needs beyond the text and its box:
// the face and size, the ink, the decoration and shadows, the
// alignment and direction, and the CSS line box a row needs to draw.
// inkOnly keeps every glyph in col, a ::first-letter's too.
type textPaint struct {
	face    render.Font
	px      float64
	col     render.Color
	deco    render.Decoration
	shadows *style.Shadows
	align   render.Alignment
	dir     Direction
	lineH   int
	inkOnly bool
}

// textPaint gathers the label's draw parameters under v.
func (l *Label) textPaint(v *style.Values, tf TextFace) textPaint {
	face, px := tf.Font, tf.Px
	return textPaint{
		face: face, px: px, col: l.textColor(v), deco: cssDecoration(v), shadows: &v.TextShadow,
		align: l.alignOf(v), dir: l.effDirection(v), lineH: l.lineBox(v),
	}
}

// indented narrows a row by the text indent at its start edge: the
// left in a left-to-right label, the right in a right-to-left one.
func (l *Label) indented(row render.Rect, indent float64) render.Rect {
	if indent == 0 {
		return row
	}
	in := int(math.Round(indent))
	if !l.run().RTL() {
		row.X += in
	}
	row.W -= in
	return row
}

// drawFirstLetter paints the plain single-line draw with the
// ::first-letter cascade applied: the first grapheme cluster in the
// pseudo-element's own face, size, and color at the line start, the
// remainder in the label's style in the box the cluster vacates.
func (l *Label) drawFirstLetter(cv *render.Canvas, fl *style.Values, tp textPaint, line string, box render.Rect) {
	rs := []rune(line)
	_, end := text.ClusterRun(rs, 0)
	first, rest := string(rs[:end]), string(rs[end:])
	fFace, fPx := tp.face, tp.px
	if fl.Has(style.PropFontSize) {
		fPx = fl.FontSize
	}
	if fl.Has(style.PropFontWeight) || fl.Has(style.PropFontFamily) {
		family := ""
		if fl.Has(style.PropFontFamily) {
			family = fl.FontFamily
		}
		weight := 0
		if fl.Has(style.PropFontWeight) {
			weight = fl.FontWeight
		}
		if f, ok := resolveFace(family, weight, tp.face); ok {
			fFace = f
		}
	}
	fCol := tp.col
	if fl.Has(style.PropColor) && !tp.inkOnly {
		fCol = fl.Color
	}
	shF := fFace.Shape(first, fPx)
	if rest == "" {
		shF.Draw(cv, box.X, box.Y+(box.H-shF.LineHeight())/2+int(shF.Ascent()), fCol)
		return
	}
	restBox := box
	if tp.dir == DirectionRTL {
		restBox.W = max(restBox.W-int(shF.Advance()), 0)
	} else {
		restBox.X += int(shF.Advance())
		restBox.W = max(restBox.W-int(shF.Advance()), 0)
	}
	l.drawLine(cv, tp, rest, restBox, 0)
	shF.Draw(cv, restBox.X-int(shF.Advance()), box.Y+(box.H-shF.LineHeight())/2+int(shF.Ascent()), fCol)
}

// drawLine draws one aligned line of text, its shadows under it and
// its decoration over it. A box shorter than the CSS line box (a label
// squeezed below its line) draws nothing; one shorter only than the
// glyphs (a line-height below them) draws them overflowing, centered.
func (l *Label) drawLine(cv *render.Canvas, tp textPaint, text string, box render.Rect, justify float64) {
	if box.H < tp.lineH {
		return
	}
	sh := tp.face.ShapeDir(text, tp.px, tp.dir)
	x, baseline := render.AlignedPen(sh, box, tp.align, tp.dir)
	l.drawShadows(cv, sh, x, baseline, tp, justify)
	drawShaped(cv, sh, x, baseline, tp.col, justify)
	if tp.deco.Lines != 0 {
		sh.DrawDecoration(cv, x, baseline, tp.deco, tp.col)
	}
}

// drawShaped draws a shaped line, justified by gap px per word
// separator when gap is positive.
func drawShaped(cv *render.Canvas, sh *render.ShapedText, x, baseline int, col render.Color, gap float64) {
	if gap > 0 && sh.SeparatorCount() > 0 {
		sh.DrawJustified(cv, x, baseline, col, gap)
		return
	}
	sh.Draw(cv, x, baseline, col)
}

// drawShadows paints the text-shadow layers under a line, the first
// listed on top (CSS Text Decoration 3 §4): a sharp layer is the line
// in the shadow's color at its offset, a blurred one paints through
// the label's offscreen layer and a Gaussian of half the blur radius.
func (l *Label) drawShadows(cv *render.Canvas, sh *render.ShapedText, x, baseline int, tp textPaint, justify float64) {
	layers := tp.shadows.List()
	for _, s := range slices.Backward(layers) {
		if s.Blur <= 0 {
			drawShaped(cv, sh, x+s.X, baseline+s.Y, s.Color, justify)
			continue
		}
		var blur render.Filters
		blur.Append(render.FilterOp{Kind: render.FilterBlur, Amount: float64(s.Blur) / 2})
		ink := render.Rect{
			X: x + s.X, Y: baseline + s.Y - int(math.Ceil(sh.Ascent())),
			W: int(math.Ceil(sh.Advance()+float64(justify*float64(sh.SeparatorCount())))) + 1, H: sh.LineHeight(),
		}
		region := cv.MapRect(blur.Extent().Grow(ink)).Intersect(cv.Rect())
		if region.Empty() {
			continue
		}
		shadow := cv.ScratchLayer(region)
		drawShaped(shadow.Canvas(), sh, x+s.X, baseline+s.Y, s.Color, justify)
		render.ApplyFilters(shadow, region, &blur, render.FilterShape{})
		cv.DrawLayer(shadow, region, render.BlendNormal)
		shadow.Release()
	}
}

// paintWrapped draws the rows, the stack vertically centered in a
// taller rect, each row aligned per the cascade - justify spreads
// everything but the final row across the width, and the first row
// carries the text indent at its start edge.
func (l *Label) paintWrapped(cv *render.Canvas, tp textPaint, box render.Rect, v *style.Values) {
	lines := l.wrapped(float64(box.W))
	y := box.Y
	if extra := box.H - len(lines)*tp.lineH; extra > 0 {
		y += extra / 2
	}
	for i, ln := range lines {
		row, just := render.Rect{X: box.X, Y: y, W: box.W, H: tp.lineH}, 0.0
		if i == 0 {
			row = l.indented(row, l.indentOf(v))
		}
		if l.justifies(v) && i < len(lines)-1 {
			if sh := tp.face.ShapeDir(ln, tp.px, tp.dir); sh.SeparatorCount() > 0 {
				if gap := (float64(row.W) - sh.Advance()) / float64(sh.SeparatorCount()); gap > 0 {
					just = gap
				}
			}
		}
		l.drawLine(cv, tp, ln, row, just)
		y += tp.lineH
	}
}

// transformText applies a CSS text-transform.
func transformText(s string, t style.TextTransform) string {
	switch t {
	case style.TransformUppercase:
		return strings.ToUpper(s)
	case style.TransformLowercase:
		return strings.ToLower(s)
	case style.TransformCapitalize:
		rs := []rune(s)
		start := true
		for i, r := range rs {
			if unicode.IsSpace(r) {
				start = true
				continue
			}
			if start {
				rs[i] = unicode.ToTitle(r)
			}
			start = false
		}
		return string(rs)
	}
	return s
}

// Role implements Roleer.
func (l *Label) Role() Role { return RoleLabel }

func (l *Label) pseudoFace() (render.Font, float64) {
	face, px := l.effStyleIn(l.style(l))
	return face, px
}

// HitTest returns the label when p is inside its bounds.
func (l *Label) HitTest(p Point) Widget {
	return l.HitLeaf(l, p)
}

func (l *Label) hasTextContent() bool { return l.text != "" }

func (l *Label) elementName() (Widget, string) { return l, "label" }
