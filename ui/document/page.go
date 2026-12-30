package document

import (
	"image"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// What lays a page out: the least overscan, past the view, rows are laid
// out within; how many rows keep their layout before those farthest
// from the view let theirs go; a quote's bar's width; the alphabet a
// character's mean width is measured over; a code plate's radius when
// the stylesheet paints none; and the width the code plate's height is
// measured at.
const (
	overscanMin = 128
	heldBudget  = 192
	quoteBarPx  = 3
	meanOver    = "abcdefghijklmnopqrstuvwxyz"
	plateRadius = 6
	sampleWidth = 400
)

// metrics are what the page's estimates and layouts read from the
// stylesheet and the font: the space between blocks, the indent a list
// or quote steps in by, a line of text's height and a character's mean
// width, a code block's height with one line and each line after, a
// table cell's padding and the gap between a list marker and its item.
type metrics struct {
	spacing, indent     int
	lineH               int
	charW               float64
	bodyPx              float64
	codeFirst, codeLine int
	// codeBar is how much taller a block of code in a language is, which the
	// bar over it names.
	codeBar            int
	cellPad, markerGap int
	// chip is the ground inline code sets on, 0 for none.
	chip render.Color
}

// layout is a row laid out: its content's height, the widgets it shows,
// each at its place from the row's content top-left, the ones assistive
// technology reads, and its code block's lines and plate; fresh until
// it is first placed.
type layout struct {
	height int
	parts  []part
	a11y   []widget.Widget
	code   *widget.CodeLines
	patch  *widget.Patch
	plate  *widget.Box
	// sel are the parts a selection addresses, in reading order, each
	// with its rune span in the row's text.
	sel   []selPart
	fresh bool
	// fold is a section's line, and actions one of Actions, nil for any other
	// row.
	fold    *foldLine
	actions *widget.Box
}

// part is a widget a row shows and where, from the row's left and its
// content's top.
type part struct {
	w  widget.Widget
	at render.Rect
}

// page is the widget a View scrolls: it lays the document's rows out on
// demand and places the widgets of the rows near the view.
type page struct {
	widget.Base
	host     *widget.Scroll
	font     render.Font
	px       float64
	charW    float64
	class    string
	variants widget.VariantFunc
	onLink   func(string)
	naturalW int

	doc     *Document
	heights heights
	layouts []*layout
	sel     selection
	// held are the rows holding a layout, laid counts the rows laid out
	// since the document was set.
	held []int
	laid int
	// m and width are the metrics and the content width the layouts and
	// estimates hold for, width -1 before any.
	m     metrics
	width int
	// anchor is the first row in view and how far into it the view
	// starts, which hold across a correction; anchorOff is the offset
	// they were taken at, a scroll elsewhere taking them anew, and hold
	// keeps them through the next settle whatever the offset (a width
	// change). pending is an offset the page asked the scroll for, which
	// a stale extent may have clamped, -1 for none.
	anchor, within, anchorOff int
	anchored, hold            bool
	pending                   int
	// origin is where the page's top stands on screen: its arranged top,
	// less what a correction moved the offset by that the scroll has not
	// taken yet, so what is read stays put. corrected owes the next
	// arrange a repaint, as the scroll moves pixels the page left put.
	origin    int
	corrected bool
	// measured is the extent the page tells its scroll, which holds while
	// rows newly laid out change the height table so a scroll can still
	// move the pixels on show, and takes the table's total on a frame
	// that lays nothing out; lastOff is the offset the frame before was
	// arranged at; estW and estTotal are the last estimate at another
	// width.
	measured, lastOff int
	estW, estTotal    int
	// laidTo is how far down the document the rows laid out reach.
	laidTo    int
	shownFrom int
	shownTo   int
	kids      []widget.Widget

	space, list *widget.Box
	text        *widget.RichLabel
	codeProbes  [len(codeSamples)]*widget.Box
	codeSamples [len(codeSamples)]*widget.CodeLines
	codeClass   string
	schemeProbe widget.Widget
	readScheme  func() (widget.TextScheme, bool)
	scheme      widget.TextScheme

	// groups are the lists and items assistive technology reads, by
	// container and item, kept across reads so each keeps its identity.
	groups map[groupKey]*a11yGroup
	top    []widget.Widget

	// insetProbes and insets are the plate and the padding of each kind of
	// section, by kind; plates are those behind the sections placed, by
	// name, and shownPlates the same in reading order; hugs are the widths
	// of the hugging sections measured.
	insetProbes map[string]insetProbe
	insets      map[string]render.Insets
	plates      map[string]*widget.Box
	shownPlates []*widget.Box
	hugs        map[*Section]int
	// folds are the sections the user folded or unfolded, by name, and
	// folding is the one moving.
	folds     map[string]bool
	folding   folding
	onFold    func(section string, folded bool)
	mark      Mark
	marked    markedPart
	onSection func(Mark)
	// onAction hears of a button of Actions, and pointed is the section the
	// pointer is over, "" for none.
	onAction  func(section, id string)
	pointed   string
	codeBar   CodeBar
	diffWords widget.DiffWords
	chips     bool
	// pictureMax is the tallest a picture shows, 0 for any height at the
	// page's width.
	pictureMax int
	// keepsFocus leaves the keyboard focus where it is as a press lands in
	// the page.
	keepsFocus bool
	// insetsChanged is a section's padding changed since the rows were
	// laid out.
	insetsChanged bool
	// stoodAtEnd is the view having stood at the document's end when it was
	// last arranged, which it keeps to as it grows shorter.
	stoodAtEnd bool
	// toEnd is the end asked for, which the next arrange finds: the view may
	// have no size yet, or another by then.
	toEnd bool
}

func newPage(tf widget.TextFace, class string) *page {
	font, px := tf.Font, tf.Px
	p := &page{font: font, px: px, class: class, width: -1, pending: -1, charW: font.Shape(meanOver, px).Advance() / float64(len(meanOver))}
	th := widget.Current()
	p.space = widget.NewBox(widget.Column, 0, 0)
	p.space.AddClass(class + "-block")
	p.space.SetPadding(render.Insets{Top: th.Spacing})
	p.list = widget.NewBox(widget.Row, 0, 0)
	p.list.AddClass(class + "-list")
	p.list.SetPadding(render.Insets{Left: int(math.Round(px * 1.5))})
	p.text = widget.NewRichLabel(tf, "", 0)
	p.text.AddClass(class + "-paragraph")
	p.text.SetRuns([]widget.MarkupRun{{Text: "Ag"}})
	p.probeCode()
	for _, w := range []interface{ SetVisible(bool) }{p.space, p.list, p.text} {
		w.SetVisible(false)
	}
	p.setKids()
	return p
}

// codeSamples are the blocks a code block's height is measured over: a line,
// two, and a line in a language.
var codeSamples = [...]codeRow{{source: "0"}, {source: "0\n0"}, {source: "0", language: "0"}}

// probeCode makes the plates of codeSamples anew.
func (p *page) probeCode() {
	for i, c := range codeSamples {
		p.codeSamples[i] = widget.NewCodeLines(widget.TextFace{Font: p.font, Px: p.px}, widget.NewCodeText(c.source, nil))
		p.codeProbes[i], _ = p.plate(p.codeSamples[i], c)
		p.codeProbes[i].SetVisible(false)
	}
}

// plate is c's plate holding lines, which take the code class, under the
// code bar when there is one, whose button it returns: over the lines where c
// is in no language that the bar would name.
func (p *page) plate(lines *widget.CodeLines, c codeRow) (*widget.Box, *widget.Button) {
	if p.codeClass != "" {
		lines.AddClass(p.codeClass)
	}
	b, body := widget.NewBox(widget.Column, 0, 0), widget.NewBox(widget.Column, 0, p.platePad())
	b.AddClass(p.class + "-code")
	body.AddClass(p.class + "-code-body")
	var button *widget.Button
	switch {
	case p.codeBar.Run == nil:
		body.Append(lines, true)
	case c.language == "":
		button = p.copyButton(c.source)
		body.Append(widget.NewOverlay().Append(lines).AppendAligned(button, widget.AlignEnd, widget.AlignStart), true)
	default:
		var bar *widget.Box
		bar, button = p.strip(c.language, c.source)
		b.Append(bar, false)
		body.Append(lines, true)
	}
	b.Append(body, true)
	p.leaveFocus(b, body, lines)
	widget.SetParents(p, b)
	return b, button
}

// platePad is the space around the code in a plate.
func (p *page) platePad() int { return int(math.Round(p.px / 2)) }

func (p *page) setDocument(d *Document) {
	p.stopFold()
	p.folds = nil
	p.doc = d
	n := 0
	if d != nil {
		n = len(d.rows)
	}
	p.layouts = make([]*layout, n)
	p.heights.reset(make([]int, n))
	p.held, p.laid = p.held[:0], 0
	p.width, p.estW = -1, -1
	p.measured, p.lastOff = 0, 0
	p.anchor, p.within, p.anchorOff, p.anchored, p.hold, p.pending = 0, 0, 0, false, false, -1
	p.stoodAtEnd, p.toEnd = false, false
	p.shownFrom, p.shownTo = 0, 0
	p.sel = selection{}
	p.groups, p.plates, p.shownPlates, p.hugs = nil, nil, nil, nil
	p.resolveMark()
	p.probeKinds()
	p.setKids()
	p.InvalidateLayout()
}

func (p *page) setVariants(v widget.VariantFunc) {
	p.variants = v
	p.width = -1
	p.InvalidateLayout()
}

func (p *page) setCodeScheme(probe widget.Widget, read func() (widget.TextScheme, bool)) {
	p.schemeProbe, p.readScheme, p.scheme = probe, read, nil
	p.setKids()
}

func (p *page) setCodeClass(class string) {
	p.codeClass = class
	for _, c := range p.codeSamples {
		c.AddClass(class)
	}
	p.InvalidateLayout()
}

func (p *page) rows() []row {
	if p.doc == nil {
		return nil
	}
	return p.doc.rows
}

// metricsNow reads the metrics from the probes and the font.
func (p *page) metricsNow() metrics {
	first := p.codeProbes[0].Measure(widget.Column, sampleWidth).Nat
	return metrics{
		spacing:   p.space.Measure(widget.Column, widget.Unknown).Nat,
		indent:    p.list.Measure(widget.Row, widget.Unknown).Nat,
		lineH:     p.text.Measure(widget.Column, widget.Unknown).Nat,
		charW:     p.charW,
		bodyPx:    p.px,
		codeFirst: first,
		codeLine:  p.codeProbes[1].Measure(widget.Column, sampleWidth).Nat - first,
		codeBar:   p.codeProbes[2].Measure(widget.Column, sampleWidth).Nat - first,
		cellPad:   int(math.Round(p.px / 4)),
		markerGap: int(math.Round(p.px / 2)),
		chip:      p.chip(),
	}
}

// left is how far from the page's left row r's content starts: an
// indent for each frame it stands in.
func (m metrics) left(r row) int { return m.indent * len(r.frames) }

// gap is the space before row r, half a block's under the line that a section
// folds under.
func (m metrics) gap(r row) int {
	switch {
	case !r.spaced:
		return 0
	case r.opens && r.section.apart == ApartTurn:
		return turnSpace * m.spacing
	case r.nth == 1 && r.section != nil && r.section.folds():
		return m.spacing / 2
	}
	return m.spacing
}

// textHeight is how tall runes of text set at scale against the body's
// size stand when they wrap at width.
func (m metrics) textHeight(runes int, width, scale float64) int {
	lines := max(1, int(math.Ceil(float64(runes)*m.charW*scale/max(width, 1))))
	return lines * int(math.Round(float64(m.lineH)*scale))
}

// estimate is row r's height at content width w before it is laid out:
// a code block's and a rule's exactly, a picture's from its pixels'
// size, text's from its runes at the mean character width, a table
// row's from its fullest cell in its narrowest column.
func (p *page) estimate(r row, w int) int {
	_, cw := p.column(r, w)
	switch c := r.content.(type) {
	case pictureRow:
		if c.image != nil {
			_, h := p.pictureSize(c.size, cw)
			return p.before(r) + h + p.after(r)
		}
	case galleryRow:
		return p.before(r) + tallest(p.gallerySizes(c, cw)) + p.after(r)
	}
	return p.before(r) + r.content.estimate(p.m, r.runes, float64(cw)) + p.after(r)
}

func (c textRow) estimate(m metrics, runes int, cw float64) int {
	return m.textHeight(runes, cw, c.kind.scale())
}

func (c codeRow) estimate(m metrics, _ int, _ float64) int {
	h := m.codeFirst + (c.text.Lines()-1)*m.codeLine
	if c.language != "" {
		h += m.codeBar
	}
	return h
}

func (ruleRow) estimate(m metrics, _ int, _ float64) int { return m.lineH }

func (c pictureRow) estimate(m metrics, runes int, cw float64) int {
	if c.image != nil {
		return pictureHeight(c.size, cw)
	}
	return m.textHeight(runes, cw, 1)
}

func (c sampleRow) estimate(m metrics, runes int, cw float64) int {
	return m.textHeight(runes, cw, sampleScale(m.bodyPx, c.px))
}

func (c tableRow) estimate(m metrics, runes int, cw float64) int {
	narrowest := 1.0
	for _, s := range c.columns.shares {
		narrowest = min(narrowest, s)
	}
	pad := 2 * m.cellPad
	return m.textHeight(runes, float64(max(1, int(narrowest*cw)-pad)), 1) + pad
}

// pictureHeight is how tall a picture of size shows at width, its
// aspect ratio kept.
func pictureHeight(size image.Point, width float64) int {
	if size.X <= 0 || size.Y <= 0 {
		return 1
	}
	return max(1, int(math.Round(width*float64(size.Y)/float64(size.X))))
}

// pictureSize is how large a picture of size shows in a column width
// wide: across it, or no taller than pictureMax and no larger than its
// own size when the view limits pictures.
func (p *page) pictureSize(size image.Point, width int) (w, h int) {
	if p.pictureMax > 0 && size.X > 0 && size.Y > 0 {
		width = max(1, min(width, size.X, p.pictureMax*size.X/size.Y))
	}
	return width, pictureHeight(size, float64(width))
}

// sampleScale is how much larger than the body's a line set at px is.
func sampleScale(body, px float64) float64 {
	if body <= 0 || px <= 0 {
		return 1
	}
	return px / body
}

// estimateTotal is the document's estimated height at width w.
func (p *page) estimateTotal(w int) int {
	if w == p.estW {
		return p.estTotal
	}
	p.probeInsets()
	held := p.m
	p.m = p.metricsNow()
	total := 0
	for _, r := range p.rows() {
		total += p.extent(r, p.estimate(r, w))
	}
	p.m = held
	p.estW, p.estTotal = w, total
	return total
}

// Measure asks for the natural width set, and down for the document's
// height: its rows' as laid out or estimated at the width the layouts
// hold for, estimated at any other. It lays nothing out.
func (p *page) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Row {
		return widget.Sizes{Nat: p.naturalW}
	}
	if forSize == p.width && forSize >= 0 {
		return widget.FixedSizes(p.measured)
	}
	if forSize < 0 {
		forSize = p.naturalW
	}
	return widget.FixedSizes(p.estimateTotal(forSize))
}

// reflow makes every row an estimate again at width w under m, the
// anchor held. It reuses the height table's arrays.
func (p *page) reflow(w int, m metrics) {
	p.width, p.m, p.hugs, p.insetsChanged = w, m, nil, false
	vals := p.heights.vals[:0]
	for i, r := range p.rows() {
		vals = append(vals, p.extent(r, p.estimate(r, w)))
		p.layouts[i] = nil
	}
	p.held = p.held[:0]
	p.heights.reset(vals)
	p.measured, p.laidTo = p.heights.total(), 0
	if p.anchored {
		p.within = min(p.within, max(p.heights.height(p.anchor)-1, 0))
		p.hold = true
	}
}

// Arrange lays out the rows near the view, holding what is read in
// place across the heights that changed, and places their widgets.
func (p *page) Arrange(r render.Rect) {
	p.ArrangeSelf(r)
	p.origin = r.Y
	if len(p.rows()) == 0 {
		p.shownFrom, p.shownTo = 0, 0
		p.setKids()
		return
	}
	p.probeInsets()
	if m := p.metricsNow(); p.insetsChanged || m != p.m || r.W != p.width {
		p.reflow(r.W, m)
	}
	rng := p.host.AxisRange(widget.Column)
	laid := p.laid
	moved := p.settle(rng.Offset, rng.Page, r.H)
	p.origin = r.Y - moved
	if moved != 0 || p.corrected {
		p.Invalidate()
	}
	p.corrected = moved != 0
	p.place(r, rng.Page)
	p.release()
	rest := rng.Offset == p.lastOff && p.laid == laid
	p.lastOff = rng.Offset
	p.report(rest)
}

// report takes the height table's total as the extent the page tells its
// scroll once the view stands where the frame before left it, so the
// rows a scroll lays out while it moves do not change the extent under
// it, and the scrollbar takes the laid-out height when it comes to rest.
func (p *page) report(atRest bool) {
	total := p.heights.total()
	switch {
	case total == p.measured:
		return
	case !atRest:
		widget.Rearrange(p)
		return
	}
	p.measured = total
	p.InvalidateLayout()
}

// end is the offset the document's end stands at, and asks the scroll
// for it: the height table's total becomes the extent at once, so the
// end lands on this frame and nothing corrects it after.
func (p *page) end() int {
	view := p.host.AxisRange(widget.Column).Page
	if p.width >= 0 {
		p.layOutEnd(view + overscan(view))
	}
	p.extend()
	p.pending, p.toEnd = max(0, p.measured-view), true
	return p.pending
}

// extend has the next frame arrange the page, whose height table changed. One
// as tall as it was owes no more pixels than the rows laid out anew.
func (p *page) extend() {
	total := p.heights.total()
	if total == p.measured {
		widget.Rearrange(p)
		return
	}
	p.measured = total
	p.InvalidateLayout()
}

// overscan is how far past the view rows are laid out.
func overscan(view int) int { return max(view, 2*overscanMin) }

// settle lays out the rows near the view at off, the offset the page
// was arranged at, and holds what is read in place: the anchor row and
// how far into it the view starts, or the document's end, laid out from
// its last row up, when the view stood at it. It asks the scroll for
// the offset that holds it and reports how far that is from off.
func (p *page) settle(off, view, extent int) int {
	arranged := off
	if p.pending >= 0 {
		if off != p.pending {
			off = min(p.pending, max(0, p.heights.total()-view))
		}
		p.pending = -1
	}
	atEnd := p.toEnd || off > 0 && (off+view >= extent || p.stoodAtEnd && off == p.anchorOff)
	p.toEnd = false
	if !p.anchored || off != p.anchorOff && !p.hold {
		p.anchor = p.rowAt(off)
		p.within = off - p.heights.top(p.anchor)
		p.anchored = true
	}
	p.hold = false
	var want int
	g := widget.DeviceGrid(p.host)
	if atEnd {
		p.layOutEnd(view + overscan(view))
		want = (max(0, p.heights.total()-view) + g - 1) / g * g
		p.anchor = p.rowAt(want)
		p.within = want - p.heights.top(p.anchor)
	} else {
		for {
			y := p.heights.top(p.anchor) + p.within
			hi := y + view + overscan(view)
			// The rows past the view hold a margin already: the view's
			// own rows are all there, so nothing need be laid out until
			// the margin is half spent, and the frame moves the pixels
			// on show instead of laying out what a scroll would.
			if p.laidTo >= y+view+overscan(view)/2 {
				hi = y + view
			}
			if p.layOut(y-overscan(view), hi) == 0 {
				break
			}
		}
		want = (p.heights.top(p.anchor) + p.within + g/2) / g * g
	}
	p.anchorOff, p.stoodAtEnd = want, want+view >= p.heights.total()
	if want != p.host.AxisRange(widget.Column).Offset {
		x, _ := p.host.Offset()
		p.host.SetOffset(x, want)
		if p.host.AxisRange(widget.Column).Offset != want {
			p.pending = want
		}
	}
	return want - arranged
}

// layOut lays out the rows from lo to hi not laid out yet, and reports
// how many it laid out.
func (p *page) layOut(lo, hi int) int {
	n := 0
	for i := p.rowAt(max(lo, 0)); i < p.heights.len() && p.heights.top(i) < hi; i = p.next(i) {
		if p.layouts[i] == nil {
			p.layoutRow(i)
			n++
		}
	}
	return n
}

// layOutEnd lays out the last rows, up from the last, until they stand
// at least span tall.
func (p *page) layOutEnd(span int) {
	for i, h := p.heights.len()-1, 0; i >= 0 && h < span; i-- {
		i = p.shownRow(i)
		if p.layouts[i] == nil {
			p.layoutRow(i)
		}
		h += p.heights.height(i)
	}
}

// layoutRow lays row i out at the page's width: its widgets made and
// measured, its height replacing its estimate.
func (p *page) layoutRow(i int) {
	r := p.doc.rows[i]
	m := p.m
	x0, cw := p.laidColumn(r)
	l := &layout{fresh: true}
	r.content.layout(p, l, r, x0, cw)
	p.hears(i, l)
	if r.marker.kind != noMarker {
		mk := p.markerWidget(r)
		mw := mk.Measure(widget.Row, widget.Unknown).Nat
		mh := mk.Measure(widget.Column, mw).Nat
		// What is no text stands in the middle of the first line.
		l.parts = append(l.parts, part{w: mk, at: render.Rect{X: x0 - mw - m.markerGap, Y: max(0, (m.lineH-mh)/2), W: mw, H: mh}})
		l.height = max(l.height, mh)
	}
	p.layouts[i] = l
	p.heights.set(i, p.extent(r, p.natural(i)))
	p.laidTo = max(p.laidTo, p.heights.top(i)+p.heights.height(i))
	p.held = append(p.held, i)
	p.laid++
	p.applySelection(i, l)
}

// addLabel gives the layout lab across cw from x0 as its one part,
// showing span of the row's text.
func (l *layout) addLabel(lab *widget.RichLabel, x0, cw int, sp span) {
	l.height = lab.Measure(widget.Column, cw).Nat
	l.parts = append(l.parts, part{w: lab, at: render.Rect{X: x0, W: cw, H: l.height}})
	l.a11y = append(l.a11y, lab)
	l.sel = append(l.sel, selPart{w: lab, span: sp})
}

func (c textRow) layout(p *page, l *layout, r row, x0, cw int) {
	l.addLabel(p.label(c.runs, c.kind, r), x0, cw, wholeSpan(runsText(c.runs)))
}

func (c sampleRow) layout(p *page, l *layout, r row, x0, cw int) {
	l.addLabel(p.labelIn(widget.TextFace{Font: c.face, Px: c.px}, c.runs, sampleText{dim: c.dim}, row{section: r.section}), x0, cw, wholeSpan(runsText(c.runs)))
}

func (c codeRow) layout(p *page, l *layout, _ row, x0, cw int) {
	l.code = widget.NewCodeLines(widget.TextFace{Font: p.font, Px: p.px}, c.text)
	l.code.SetScheme(p.scheme)
	l.code.SetSelectionController(p)
	var button *widget.Button
	l.plate, button = p.plate(l.code, c)
	l.height = l.plate.Measure(widget.Column, cw).Nat
	l.parts = append(l.parts, part{w: l.plate, at: render.Rect{X: x0, W: cw, H: l.height}})
	l.a11y = append(l.a11y, l.code)
	if button != nil {
		l.a11y = append(l.a11y, button)
	}
	l.sel = append(l.sel, selPart{w: l.code, span: wholeSpan(c.text.DisplayText())})
}

func (ruleRow) layout(p *page, l *layout, _ row, _, _ int) { l.height = p.m.lineH }

// layout lays a table row's cells out across cw from x0, each column
// its share of the width, the last the rest, each cell a part a
// selection addresses.
func (c tableRow) layout(p *page, l *layout, r row, x0, cw int) {
	spans := c.cellSpans()
	pad := p.m.cellPad
	x := x0
	for k, cell := range c.cells {
		colW := int(c.columns.shares[k] * float64(cw))
		if k == len(c.cells)-1 {
			colW = x0 + cw - x
		}
		lab := p.label(cell, cellText{header: c.header}, row{section: r.section})
		lab.SetAlignment([...]render.Alignment{AlignStart: render.AlignStart, AlignCenter: render.AlignCenter, AlignEnd: render.AlignEnd}[c.columns.align[k]])
		w := max(1, colW-2*pad)
		h := lab.Measure(widget.Column, w).Nat
		l.parts = append(l.parts, part{w: lab, at: render.Rect{X: x + pad, Y: pad, W: w, H: h}})
		l.a11y = append(l.a11y, lab)
		l.sel = append(l.sel, selPart{w: lab, span: spans[k]})
		l.height = max(l.height, h+2*pad)
		x += colW
	}
	l.height = max(l.height, p.m.lineH+2*pad)
}

// layout lays a picture out across cw from x0: its pixels at the width
// with their aspect ratio, named to assistive technology by its
// description, or its description alone when it could not be loaded,
// which a selection addresses.
func (c pictureRow) layout(p *page, l *layout, r row, x0, cw int) {
	if c.image == nil {
		l.addLabel(p.label(c.text, pictureText{}, row{section: r.section}), x0, cw, wholeSpan(runsText(c.text)))
		return
	}
	w, h := p.pictureSize(c.size, cw)
	p.addPicture(l, c, render.Rect{X: x0, W: w, H: h})
}

// addPicture shows c at at in the row laid out.
func (p *page) addPicture(l *layout, c pictureRow, at render.Rect) {
	im := widget.NewImage(c.image)
	im.SetScale(widget.ImageFit)
	im.AddClass(p.class + "-picture")
	if c.description != "" {
		im.SetAccessibleName(c.description)
	}
	p.leaveFocus(im)
	widget.SetParents(p, im)
	l.height = max(l.height, at.H)
	l.parts = append(l.parts, part{w: im, at: at})
	l.a11y = append(l.a11y, im)
}

// bulletEms is the room of a list's bullet in ems of the text.
const bulletEms = 0.6

// markerWidget is what shows r's marker, drawn but for a number, as the font may
// have no bullet or box.
func (p *page) markerWidget(r row) widget.Widget {
	class := p.class + "-marker"
	switch r.marker.kind {
	case taskMarker:
		box := widget.NewCheckButton(r.marker.done)
		box.AddClass(class)
		mark := &taskMark{box: box}
		widget.SetParents(mark, box)
		widget.SetParents(p, mark)
		return mark
	case bulletMarker:
		dot := widget.NewSymbol(widget.ListSymbol(r.marker.n), int(math.Round(p.px*bulletEms)))
		dot.AddClass(class)
		if r.quoted() {
			dot.AddClass(css.DimLabel)
		}
		widget.SetParents(p, dot)
		return dot
	}
	return p.label([]widget.MarkupRun{{Text: strconv.Itoa(r.marker.n) + "."}}, markerText{}, row{section: r.section})
}

// taskMark is the check box of a task as it stands in the text: what the pointer
// and the keyboard do passes it by.
type taskMark struct {
	widget.Base
	box *widget.CheckButton
}

// Measure implements widget.Widget.
func (m *taskMark) Measure(axis widget.Axis, forSize int) widget.Sizes {
	return m.box.Measure(axis, forSize)
}

// Arrange implements widget.Widget.
func (m *taskMark) Arrange(r render.Rect) {
	m.Base.Arrange(r)
	widget.ArrangeOwn(m.box, r)
}

// Paint implements widget.Widget.
func (m *taskMark) Paint(cv *render.Canvas) { widget.PaintChild(cv, m.box) }

// HitTest implements widget.Widget.
func (*taskMark) HitTest(widget.Point) widget.Widget { return nil }

// markerText is the number of a list's item, cellText a table cell's,
// pictureText a picture's description's and sampleText a specimen
// line's; they lay out as text rows do but are no rows of their own.
type markerText struct{ bodySize }

type cellText struct {
	bodySize
	header bool
}

type pictureText struct{ bodySize }

type sampleText struct {
	bodySize
	dim bool
}

// bodySize is the scale of text set at the body's size.
type bodySize struct{}

func (bodySize) scale() float64 { return 1 }

func (h headingText) scale() float64 { return widget.HeadingScale(h.level) }

func (paragraphText) style(l *widget.RichLabel, class string) {
	l.AddClass(class + "-paragraph")
	l.SetAccessibleRole(widget.RoleParagraph, 0)
}

func (h headingText) style(l *widget.RichLabel, class string) {
	l.AddClass(class+"-heading", class+"-h"+strconv.Itoa(h.level))
	l.SetAccessibleRole(widget.RoleHeading, h.level)
}

func (noteText) style(l *widget.RichLabel, _ string) {
	l.AddClass(css.Caption, css.DimLabel)
	l.SetAccessibleRole(widget.RoleParagraph, 0)
}

func (markerText) style(l *widget.RichLabel, class string) { l.AddClass(class + "-marker") }

func (c cellText) style(l *widget.RichLabel, class string) {
	l.AddClass(class + "-cell")
	if c.header {
		l.AddClass(class + "-header")
	}
}

func (pictureText) style(l *widget.RichLabel, class string) {
	l.AddClass(class + "-paragraph")
	l.SetAccessibleRole(widget.RoleParagraph, 0)
}

func (s sampleText) style(l *widget.RichLabel, class string) {
	l.AddClass(class + "-sample")
	if s.dim {
		l.AddClass(css.DimLabel)
	}
}

// label is a wrapping label of runs styled as kind, dim in a quote,
// parented at once so the stylesheet reaches it before it measures. A
// heading reads to assistive technology as a heading of its level, a
// paragraph and the note as paragraphs. It sets in the page's font at
// the size kind takes.
func (p *page) label(runs []widget.MarkupRun, kind textKind, r row) *widget.RichLabel {
	return p.labelIn(widget.TextFace{Font: p.font, Px: p.px * kind.scale()}, runs, kind, r)
}

// labelIn is label set in tf.
func (p *page) labelIn(tf widget.TextFace, runs []widget.MarkupRun, kind textKind, r row) *widget.RichLabel {
	l := widget.NewRichLabel(tf, "", 0)
	l.SetSelectionController(p)
	kind.style(l, p.class)
	if r.quoted() {
		l.AddClass(p.class+"-quote", css.DimLabel)
	}
	if r.section != nil {
		l.AddClass(p.class + "-" + r.section.kind + "-text")
	}
	if p.variants != nil {
		l.SetVariants(p.variants)
	}
	l.SetWrap(true)
	l.OnLinkClick = func(dest string) {
		if p.onLink != nil {
			p.onLink(dest)
		}
	}
	l.SetRuns(p.onChips(runs))
	p.leaveFocus(l)
	widget.SetParents(p, l)
	return l
}

// shownRange is the rows from the one at the view's top less the
// overscan to the one at its bottom plus it.
func (p *page) shownRange(view int) (from, to int) {
	off := p.anchorOff
	return p.rowAt(max(off-overscan(view), 0)), p.rowAt(off+view+overscan(view)) + 1
}

// place arranges the widgets of the rows near the view, a row laid out
// since it was last placed owing its paint.
func (p *page) place(r render.Rect, view int) {
	p.shownFrom, p.shownTo = p.shownRange(view)
	for i := p.shownFrom; i < p.shownTo; i = p.next(i) {
		l := p.layouts[i]
		if l == nil {
			continue
		}
		row := p.rowRect(r, i)
		for _, pt := range l.parts {
			widget.ArrangeOwn(pt.w, render.Rect{X: r.X + pt.at.X, Y: row.Y + pt.at.Y, W: pt.at.W, H: pt.at.H})
		}
		if l.fresh {
			l.fresh = false
			p.InvalidateRect(render.Rect{X: r.X, Y: p.origin + p.heights.top(i), W: r.W, H: p.heights.height(i)})
		}
	}
	p.placePlates(r)
	p.showActions()
	p.setKids()
}

// rowRect is row i's content box on the page at r, from the page's
// origin: below the space before it, as tall as its layout.
func (p *page) rowRect(r render.Rect, i int) render.Rect {
	above, below := p.before(p.doc.rows[i]), p.after(p.doc.rows[i])
	return render.Rect{X: r.X, Y: p.origin + p.heights.top(i) + above, W: r.W, H: p.heights.height(i) - above - below}
}

// release lets the layouts farthest from the view go while more rows
// than heldBudget hold one; their heights stay as laid out.
func (p *page) release() {
	if len(p.held) <= heldBudget {
		return
	}
	mid := (p.shownFrom + p.shownTo) / 2
	keep := p.held[:0]
	for _, i := range p.held {
		if i >= p.shownFrom && i < p.shownTo || abs(i-mid) < heldBudget/2 {
			keep = append(keep, i)
			continue
		}
		p.layouts[i] = nil
	}
	p.held = keep
}

func abs(v int) int { return max(v, -v) }

// focusTaker is a widget a press gives the keyboard focus unless told not
// to.
type focusTaker interface{ SetFocusOnClick(on bool) }

// leaveFocus has a press on ws leave the keyboard focus where it is when
// the view keeps it.
func (p *page) leaveFocus(ws ...focusTaker) {
	if !p.keepsFocus {
		return
	}
	for _, w := range ws {
		w.SetFocusOnClick(false)
	}
}

// setKids makes the probes and the widgets of the rows placed the page's
// children.
func (p *page) setKids() {
	p.kids = append(p.kids[:0], p.space, p.list, p.text, p.codeProbes[0], p.codeProbes[1], p.codeProbes[2])
	if p.schemeProbe != nil {
		p.kids = append(p.kids, p.schemeProbe)
	}
	for _, kind := range slices.Sorted(maps.Keys(p.insetProbes)) {
		p.kids = append(p.kids, p.insetProbes[kind].plate)
	}
	for _, plate := range p.shownPlates {
		p.kids = append(p.kids, plate)
	}
	for i := p.shownFrom; i < p.shownTo && i < len(p.layouts); i = p.next(i) {
		if l := p.layouts[i]; l != nil {
			for _, pt := range l.parts {
				p.kids = append(p.kids, pt.w)
			}
		}
	}
	widget.SetParents(p, p.kids...)
}

// Children are the probes and the widgets of the rows placed.
func (p *page) Children() []widget.Widget { return p.kids }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (p *page) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, p.Children()...)
}

// pageStep is how far a page key scrolls: the view's height but a line.
func (p *page) pageStep() int {
	view := p.host.AxisRange(widget.Column).Page
	return max(view-p.m.lineH, p.m.lineH)
}

// Paint paints the rows the canvas's clip reaches: their quote bars,
// rules, table lines and code plates, then their widgets.
func (p *page) Paint(cv *render.Canvas) {
	if len(p.rows()) == 0 || p.width < 0 {
		return
	}
	p.restyleCode()
	r := p.Bounds()
	prev := cv.PushClip(r)
	defer cv.PopClip(prev)
	shown := cv.UnmapRect(prev.Intersect(cv.MapRect(r)))
	if shown.Empty() {
		return
	}
	th := widget.Current()
	for _, plate := range p.shownPlates {
		widget.PaintChild(cv, plate)
	}
	for i := max(p.rowAt(shown.Y-p.origin-1), p.shownFrom); i < min(p.shownTo, p.heights.len()); i = p.next(i) {
		row := p.rowRect(r, i)
		above := p.before(p.doc.rows[i])
		slot := render.Rect{X: row.X, Y: row.Y - above, W: row.W, H: row.H + above}
		if slot.Y >= shown.Y+shown.H {
			break
		}
		l := p.layouts[i]
		if l == nil {
			continue
		}
		clip := cv.Clip()
		sliding := p.sliding(p.doc.rows[i])
		if sliding {
			clip = cv.PushClip(slot)
		}
		p.paintFrames(cv, i, slot, th.Border)
		x0, cw := p.laidColumn(p.doc.rows[i])
		p.doc.rows[i].content.paint(cv, render.Rect{X: r.X + x0, Y: row.Y, W: cw, H: row.H}, th, l)
		if p.marks(i, PicturePart) {
			ring := l.parts[p.marked.part.nth].at
			cv.RoundedRect(render.Rect{X: r.X + ring.X - quoteBarPx, Y: row.Y + ring.Y - quoteBarPx, W: ring.W + 2*quoteBarPx, H: ring.H + 2*quoteBarPx}, plateRadius, th.Accent)
		}
		for _, pt := range l.parts {
			widget.PaintChild(cv, pt.w)
		}
		if sliding {
			cv.PopClip(clip)
		}
	}
}

func (textRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout)    {}
func (sampleRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout)  {}
func (pictureRow) paint(*render.Canvas, render.Rect, *widget.Theme, *layout) {}

func (ruleRow) paint(cv *render.Canvas, area render.Rect, th *widget.Theme, _ *layout) {
	cv.FillRect(render.Rect{X: area.X, Y: area.Y + area.H/2, W: area.W, H: 1}, th.Border)
}

func (tableRow) paint(cv *render.Canvas, area render.Rect, th *widget.Theme, _ *layout) {
	cv.FillRect(render.Rect{X: area.X, Y: area.Y + area.H - 1, W: area.W, H: 1}, th.Border)
}

func (codeRow) paint(cv *render.Canvas, area render.Rect, th *widget.Theme, l *layout) {
	if !widget.StylesBackground(l.plate) {
		cv.RoundedRect(area, plateRadius, th.MutedColor())
	}
}

// paintFrames paints the bars of the quotes row i stands in down its
// slot, through the space above it while the row before stands in the
// same quote.
func (p *page) paintFrames(cv *render.Canvas, i int, slot render.Rect, col render.Color) {
	rows := p.doc.rows
	cur := rows[i]
	x0, _ := p.laidColumn(cur)
	x0 -= p.m.left(cur)
	for k, f := range cur.frames {
		if f.kind != quoteFrame {
			continue
		}
		bar := slot
		if gap := p.before(cur); gap > 0 && (i == 0 || !sameFrame(rows[i-1], cur, k)) {
			bar.Y, bar.H = bar.Y+gap, bar.H-gap
		}
		cv.FillRect(render.Rect{X: slot.X + x0 + k*p.m.indent + p.m.indent/4, Y: bar.Y, W: quoteBarPx, H: bar.H}, col)
	}
}

// sameFrame reports whether rows a and b stand in the same container at
// depth k.
func sameFrame(a, b row, k int) bool {
	return a.section == b.section && len(a.frames) > k && len(b.frames) > k && a.frames[k].id == b.frames[k].id
}

// restyleCode reads the code scheme and gives the code blocks laid out a
// changed one.
func (p *page) restyleCode() {
	if p.readScheme == nil {
		return
	}
	s, changed := p.readScheme()
	if !changed && p.scheme != nil {
		return
	}
	p.scheme = s
	for _, i := range p.held {
		if c := p.layouts[i].code; c != nil {
			c.SetScheme(s)
		}
		if d := p.layouts[i].patch; d != nil {
			d.SetScheme(s)
		}
	}
}

// HitTest is the widget of a row placed under pt, else the page.
func (p *page) HitTest(pt widget.Point) widget.Widget {
	if !p.Bounds().Contains(pt.X, pt.Y) {
		return nil
	}
	for i := p.shownFrom; i < p.shownTo && i < len(p.layouts); i = p.next(i) {
		if l := p.layouts[i]; l != nil {
			for _, part := range l.parts {
				if hit := widget.HitChild(part.w, pt); hit != nil {
					return hit
				}
			}
		}
	}
	return p.HitLeaf(p, pt)
}

// Role implements widget.Roleer: the page reads as a document.
func (p *page) Role() widget.Role { return widget.RoleDocument }

// groupKey names a list (item 0) or an item of it (its index plus one).
type groupKey struct {
	section    *Section
	list, item int
}

// a11yGroup is a list or a list item as assistive technology reads it:
// no widget of the tree, its children those of the rows in it, its
// bounds theirs.
type a11yGroup struct {
	widget.Base
	role   widget.Role
	kids   []widget.Widget
	bounds render.Rect
}

// Role implements widget.Roleer.
func (g *a11yGroup) Role() widget.Role { return g.role }

// AppendAccessibleChildren implements widget.AccessibleParent.
func (g *a11yGroup) AppendAccessibleChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, g.kids...)
}

// Bounds are the bounds of the rows in the group.
func (g *a11yGroup) Bounds() render.Rect { return g.bounds }

// HitTest finds nothing: the group stands in no tree.
func (g *a11yGroup) HitTest(widget.Point) widget.Widget { return nil }

// Measure asks for nothing, Arrange keeps nothing and Paint paints
// nothing: the group stands in no tree.
func (g *a11yGroup) Measure(widget.Axis, int) widget.Sizes { return widget.Sizes{} }

func (g *a11yGroup) Arrange(render.Rect) {}

func (g *a11yGroup) Paint(*render.Canvas) {}

// AppendAccessibleChildren implements widget.AccessibleParent: the headings,
// paragraphs, code and table cells of the rows placed, in the lists and
// items they stand in. List markers and the probes read as nothing.
func (p *page) AppendAccessibleChildren(buf []widget.Widget) []widget.Widget {
	if p.groups == nil {
		p.groups = map[groupKey]*a11yGroup{}
	}
	p.top = p.top[:0]
	var open []*a11yGroup
	var openKeys []groupKey
	for i := p.shownFrom; i < p.shownTo && i < len(p.layouts); i = p.next(i) {
		l := p.layouts[i]
		if l == nil {
			continue
		}
		var want []groupKey
		for _, f := range p.doc.rows[i].frames {
			if f.kind == listFrame {
				s := p.doc.rows[i].section
				want = append(want, groupKey{section: s, list: f.id}, groupKey{section: s, list: f.id, item: f.item + 1})
			}
		}
		same := 0
		for same < len(want) && same < len(openKeys) && want[same] == openKeys[same] {
			same++
		}
		open, openKeys = open[:same], openKeys[:same]
		for _, k := range want[same:] {
			g := p.group(k)
			g.kids, g.bounds = g.kids[:0], render.Rect{}
			p.adopt(open, g)
			open, openKeys = append(open, g), append(openKeys, k)
		}
		for _, w := range l.a11y {
			p.adopt(open, w)
		}
	}
	return append(buf, p.top...)
}

// group is the list or item k names, made on first asking.
func (p *page) group(k groupKey) *a11yGroup {
	g, ok := p.groups[k]
	if !ok {
		g = &a11yGroup{role: widget.RoleList}
		if k.item > 0 {
			g.role = widget.RoleListItem
		}
		p.groups[k] = g
	}
	return g
}

// adopt makes w a child of the innermost group open, or of the page,
// and grows the open groups' bounds over it.
func (p *page) adopt(open []*a11yGroup, w widget.Widget) {
	if len(open) == 0 {
		p.top = append(p.top, w)
		return
	}
	inner := open[len(open)-1]
	inner.kids = append(inner.kids, w)
	b, ok := w.(interface{ Bounds() render.Rect })
	if !ok {
		return
	}
	for _, g := range open {
		g.bounds = g.bounds.Union(b.Bounds())
	}
}
