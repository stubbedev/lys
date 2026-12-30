package widget

import (
	"math"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// headingScales is how much larger than the text a heading of each level
// sets.
var headingScales = [richtext.HeadingLevels]float64{1.6, 1.4, 1.2, 1.1, 1, 1}

// HeadingScale is how much larger than the text around it a heading of level,
// from 1 to richtext.HeadingLevels, sets unless a stylesheet sizes it.
func HeadingScale(level int) float64 { return headingScales[level-1] }

// listBullets are the marks of the items of a list without numbers, one a
// depth, the first again after the last.
var listBullets = [...]string{"•", "◦", "▪"}

// What a block's row measures in ems of the text: how far a list item, a
// quote and a line of an outline of either stand in, how wide a quote's bar
// is, and, in an editor of Markdown, how far a block stands from the one
// before it.
const (
	blockIndentEms  = 2
	blockQuoteEms   = 1
	blockBarEms     = 1.0 / 7
	blockRingEms    = 1.0 / 8
	blockGapEms     = 0.7
	blockItemGapEms = 0.2
	blockHeadGapEms = 1.6
	// blockPlateGapEms is how much air a plate has over and under it.
	blockPlateGapEms = 1
	// blockUnderHeadEms is how close text comes under its heading, and
	// blockTitleGapEms how far it stays from the title of a page.
	blockUnderHeadEms = 0.4
	blockTitleGapEms  = 0.9
	blockRulePadEms   = 0.5
)

// blockRuleMin is the least width of a quote's bar, a picked picture's ring
// and the caret rectangle the input method reads, at scale 1.
const blockRuleMin = 2

// blockQuoteAlpha is how strongly quoted text shows.
const blockQuoteAlpha = 0.75

// blockElement is the CSS element a block's row styles as.
const blockElement = "block"

// The classes of a block's row and its parts, for the stylesheet.
const (
	blockEditorClass   = "blocks"
	blockMarkerClass   = "marker"
	blockQuoteClass    = "quote"
	blockCodeClass     = "code"
	blockTableClass    = "table"
	blockDoneClass     = "done"
	blockSourceClass   = "source"
	blockCellClass     = "cell"
	blockHeaderClass   = "header"
	blockLastClass     = "last"
	blockFirstClass    = "first"
	blockFoldClass     = "block-fold"
	blockContentsClass = "contents"
	blockUnderPointer  = "under-pointer"
	blockCardClass     = "link-card"
	blockPictureClass  = "block-picture"
)

// composing is what of the caret shows in a block: the text an input method is
// composing, at a rune of it, and the rune the caret stands before, -1 for a
// caret elsewhere.
type composing struct {
	text  []rune
	at    int
	caret int
}

// from is c in a part of the block that starts at rune at of it.
func (c composing) from(at int) composing {
	c.at -= at
	c.caret -= at
	return c
}

func (c composing) on() bool { return c.text != nil }

// blockBody shows the text of one block, whatever it lays it out as.
type blockBody interface {
	// widget is what the body shows by.
	widget() Widget
	// show lays b out, c spliced into its text.
	show(b richtext.Block, c composing)
	// caretAt is where a caret before rune at stands: its x, and its row's top
	// and height. The runes of the composing text count.
	caretAt(at int) (x, top, h int)
	// runeAt is the rune nearest p.
	runeAt(p Point) int
	// rowSpan is where the row rune at stands on starts and ends.
	rowSpan(at int) (start, end int)
	// next is the rune nearest x a row under rune at, or above it for a dir
	// of -1, false past the body's last or first.
	next(at, dir, x int) (int, bool)
	// mark shows the runes from from to to selected, none where they are one.
	mark(from, to int)
	// found shows the runes of at to be what is sought.
	found(at []RuneRange)
	// labels are what sets its text, in the order it is read in.
	labels() []*RichLabel
}

// blockForm is what lays a block out.
type blockForm uint8

const (
	formNone blockForm = iota
	formText
	formCode
	formTable
	formPicture
	formThing
	formHint
	formCard
)

func formOf(b richtext.Block) blockForm {
	switch b.Kind {
	case richtext.Code, richtext.Source:
		return formCode
	case richtext.Table:
		return formTable
	case richtext.Rule, richtext.Callout, richtext.Contents:
		return formThing
	}
	if _, ok := b.Picture(); ok {
		return formPicture
	}
	if _, ok := b.Card(); ok {
		return formCard
	}
	return formText
}

// blockPlace is where a block of the document stands: its row is built once a
// layout reaches it.
type blockPlace struct {
	*Deferred
	block richtext.Block
	// number is a Numbered item's number, lead how far the block stands from
	// the one before it.
	number, lead int
	// quoted is how many of the quotes the block lies in the one before it
	// lies in too.
	quoted int
	// callout is where it stands in one, and hidden that it does in a fold that
	// is closed.
	callout callout
	hidden  bool
	// title is that the block is the title of the page, and hint what stands in
	// it while nothing is written there.
	title bool
	hint  string
	// picked is that the block is picked whole.
	picked bool
	row    *blockRow
	// text is the block's text once something asked for it.
	text []rune
}

// runes is the text of the place's block.
func (p *blockPlace) runes() []rune {
	if p.text == nil {
		p.text = []rune(p.block.Text())
	}
	return p.text
}

// blockRow is a block on show: a bar for each quote it lies in, its marker
// where it is a list item, and its body.
type blockRow struct {
	composite
	e     *BlockEditor
	place *blockPlace
	line  *Box
	// bullet is the marker of an item, check that of a task, and fold that of a
	// fold, which shows chevron.
	bullet  *Label
	check   *CheckButton
	fold    *ToggleButton
	chevron *Symbol
	marker  *Box
	form    blockForm
	body    blockBody
	// picked reports a picture or a thing selected.
	picked bool
	// sel fills a thing selected.
	sel *TextSelection
}

func (e *BlockEditor) newRow(p *blockPlace) *blockRow {
	r := &blockRow{e: e, place: p, line: NewBox(Row, e.ems(blockIndentEms/4.0), 0)}
	r.initComposite(r, r.line)
	r.boxed = true
	r.sel = NewTextSelection(r)
	r.show(e.composingIn(slices.Index(e.places, p)))
	return r
}

func (r *blockRow) elementName() (Widget, string) { return r, blockElement }

// Role implements Roleer.
func (r *blockRow) Role() Role {
	switch {
	case r.place.block.Kind.Level() > 0:
		return RoleHeading
	case r.place.block.Kind.Item():
		return RoleListItem
	}
	return RoleParagraph
}

// AccessibleLevel is the level of a heading, 0 for any other block.
func (r *blockRow) AccessibleLevel() int { return r.place.block.Kind.Level() }

// ems is n ems of the editor's text in pixels.
func (e *BlockEditor) ems(n float64) int { return int(math.Round(e.face.Px * n)) }

// show lays the row's block out with the composing text c in it.
func (r *blockRow) show(c composing) {
	b := r.place.block
	r.showMarker(b)
	f := formOf(b)
	if r.place.hint != "" && b.Len() == 0 && !c.on() {
		f = formHint
	}
	if f != r.form {
		if r.body != nil {
			r.line.Remove(r.body.widget())
		}
		r.form, r.body, r.picked = f, r.newBody(f), false
		r.line.AppendAligned(r.body.widget(), true, AlignStart)
	}
	r.body.show(b, c)
	r.body.found(r.e.soughtIn(b, c))
	r.SetClass(css.Heading, b.Kind.Level() > 0)
	r.SetClass(blockQuoteClass, b.Quotes > 0)
	r.SetClass(blockDoneClass, b.Done)
	r.settle()
}

// settle takes what the blocks before it make of the row's block: its number
// and its distance from them.
func (r *blockRow) settle() {
	p := r.place
	if p.block.Kind == richtext.Numbered {
		r.bullet.SetText(strconv.Itoa(p.number) + ".")
	}
	if t, ok := r.body.(*textBody); ok && p.block.Kind == richtext.Task {
		lineH, _ := t.label.lineBox()
		r.marker.SetPadding(render.Insets{Top: max(0, (lineH-r.check.Measure(Column, Unknown).Nat+1)/2)})
	} else if r.marker != nil {
		r.marker.SetPadding(render.Insets{})
	}
	pad := render.Insets{
		Top:  p.lead,
		Left: p.block.Quotes*r.e.ems(blockQuoteEms) + p.block.Depth*r.e.ems(blockIndentEms),
	}
	if p.callout.alert != richtext.NoThing {
		in := r.e.ems(blockAlertPadEms)
		pad.Right = in
		if p.callout.first {
			pad.Top += in
		}
		if p.callout.last {
			pad.Bottom = in
		}
	}
	r.line.SetPadding(pad)
}

// showMarker shows what marks b as an item of a list, nothing for a block that
// is none.
func (r *blockRow) showMarker(b richtext.Block) {
	if !b.Kind.Holds() {
		if r.marker != nil {
			r.marker.SetVisible(false)
		}
		return
	}
	if r.marker == nil {
		width := r.e.ems(blockIndentEms) - r.e.ems(blockIndentEms/4.0)
		r.bullet = NewLabel(r.e.face, "", r.e.color)
		r.bullet.AddClass(blockMarkerClass)
		r.bullet.SetAlignment(render.AlignEnd)
		r.check = NewCheckButton(false)
		r.check.SetFocusOnClick(false)
		r.check.OnChanged = func(bool) { r.e.toggleDone(r.place) }
		r.fold = r.newFoldButton()
		r.marker = NewBox(Column, 0, 0)
		r.marker.SetSizeRequest(width, 0)
		r.marker.Append(r.bullet, false)
		r.marker.AppendAligned(r.check, false, AlignEnd)
		r.marker.AppendAligned(r.fold, false, AlignEnd)
		r.line.InsertAligned(0, r.marker, false, AlignStart)
	}
	r.marker.SetVisible(true)
	task := b.Kind == richtext.Task
	r.bullet.SetVisible(b.Kind.Item() && !task)
	r.fold.SetVisible(b.Kind == richtext.Fold)
	r.check.SetVisible(task)
	switch b.Kind {
	case richtext.Bullet:
		r.bullet.SetText(listBullets[b.Depth%len(listBullets)])
	case richtext.Fold:
		r.showFold(b)
	case richtext.Task:
		r.check.SetAccessibleName(b.Text())
		if r.check.Checked() != b.Done {
			told := r.check.OnChanged
			r.check.OnChanged = nil
			r.check.SetChecked(b.Done)
			r.check.OnChanged = told
		}
	}
}

func (r *blockRow) newBody(f blockForm) blockBody {
	switch f {
	case formCode:
		return newCodeBody(r.e)
	case formTable:
		return newTableBody(r.e)
	case formPicture:
		return &objectBody{row: r, picture: newBlockPicture(r.e)}
	case formThing:
		return &objectBody{row: r}
	case formHint:
		return &hintBody{newTextBody(r)}
	case formCard:
		return newCardBody(r)
	}
	return newTextBody(r)
}

// Paint draws the row, a bar beside it for each quote it lies in, a ring round
// a picture selected and a fill under a rule selected.
func (r *blockRow) Paint(cv *render.Canvas) {
	object, _ := r.body.(*objectBody)
	r.paintCallout(cv)
	if r.place.picked {
		r.paintPicked(cv)
	}
	if r.picked && object.picture == nil {
		fill, _ := r.sel.Colors()
		cv.FillRect(object.drawn(), fill)
	}
	r.composite.Paint(cv)
	th, e := Current(), r.e
	if tint, any := changeTint(changeAt(r.place.block)); any && object != nil {
		cv.FillRect(object.drawn(), tint)
	}
	bars := r.place.block.Quotes
	if r.place.callout.alert != richtext.NoThing {
		bars--
	}
	for i := range bars {
		top := r.bounds.Y
		if i >= r.place.quoted {
			top += r.place.lead
		}
		cv.FillRect(render.Rect{X: r.bounds.X + i*e.ems(blockQuoteEms), Y: top, W: max(th.Px(blockRuleMin), e.ems(blockBarEms)), H: r.bounds.Y + r.bounds.H - top}, th.Border)
	}
	if r.picked && object.picture != nil {
		cv.RoundedBorder(object.drawn(), render.Corners{}, render.UniformInsets(max(th.Px(blockRuleMin), e.ems(blockRingEms))), th.Accent)
	}
}

// textBody is a block of text as a label wraps it.
type textBody struct {
	e     *BlockEditor
	label *RichLabel
	row   *blockRow
}

func newTextBody(r *blockRow) *textBody { return &textBody{e: r.e, label: r.e.newText(), row: r} }

// newText is an empty label for text of the document.
func (e *BlockEditor) newText() *RichLabel {
	l := NewRichLabel(e.face, "", e.color)
	l.SetWrap(true)
	if e.variants != nil {
		l.SetVariants(e.variants)
	}
	return l
}

func (t *textBody) widget() Widget { return t.label }

func (t *textBody) show(b richtext.Block, c composing) {
	t.label.SetRuns(t.e.runs(t.label, b.Spans, t.base(b), c))
}

// base is how the text of b sets.
func (t *textBody) base(b richtext.Block) TextStyle {
	base := TextStyle{}
	if level := b.Kind.Level(); level > 0 {
		base = withWeight(TextStyle{Scale: HeadingScale(level)}, weightBold)
	}
	if t.row.place.title {
		base.Scale = blockTitleScale
	}
	if b.Quotes > 0 && t.row.place.callout.alert == richtext.NoThing || b.Done {
		base.Alpha = blockQuoteAlpha
	}
	base.Strikethrough = b.Done
	return base
}

func (t *textBody) caretAt(at int) (x, top, h int)  { return t.label.caretAt(at) }
func (t *textBody) runeAt(p Point) int              { return t.label.runeNear(p) }
func (t *textBody) rowSpan(at int) (start, end int) { return t.label.rowSpan(at) }
func (t *textBody) mark(from, to int)               { markLabel(t.label, from, to) }

func (t *textBody) found(at []RuneRange) { t.label.setFound(at) }

func (t *textBody) labels() []*RichLabel { return []*RichLabel{t.label} }

func (t *textBody) next(at, dir, x int) (int, bool) { return t.label.runeInRow(at, dir, x) }

func markLabel(l *RichLabel, from, to int) {
	if from >= to {
		l.ClearSelection()
		return
	}
	l.SetSelection(from, to)
}

// runs are spans as a label sets them over base, misspelled words underlined
// and the text c composes spliced in. The icons l has for the same links stay.
func (e *BlockEditor) runs(l *RichLabel, spans []richtext.Span, base TextStyle, c composing) []MarkupRun {
	runs := make([]MarkupRun, 0, len(spans)+2)
	wrong, tags := e.misspelled(spans, c), e.tagsIn(spans)
	accent := Current().Accent
	composed := func() {
		st := base
		st.Underline = true
		runs = append(runs, MarkupRun{Text: string(c.text), Style: st})
		c.text = nil
	}
	off := 0
	var chip *Icon
	var chips []*Icon
	for i, sp := range spans {
		st := blockSpanStyle(sp.Style, base, accent)
		rs := []rune(sp.Text)
		if i == 0 || sp.Style.Link != spans[i-1].Style.Link {
			if chip = e.chipFor(l, sp.Style.Link, chips); chip != nil {
				chips = append(chips, chip)
			}
		}
		if chip != nil {
			st.Icon, st.Color = chip, base.Color
			for k, r := range rs {
				if r == ' ' {
					rs[k] = noBreakSpace
				}
			}
		}
		for from := 0; from < len(rs); {
			at := off + from
			if c.on() && c.at == at {
				composed()
			}
			to, bad := len(rs), false
			if c.on() && c.at > at {
				to = min(to, c.at-off)
			}
			for _, w := range wrong {
				switch {
				case w.End <= at:
				case w.Start > at:
					to = min(to, w.Start-off)
				default:
					bad, to = true, min(to, w.End-off)
				}
			}
			tagged := false
			for _, w := range tags {
				switch {
				case w.End <= at:
				case w.Start > at:
					to = min(to, w.Start-off)
				default:
					tagged, to = true, min(to, w.End-off)
				}
			}
			run := MarkupRun{Text: string(rs[from:to]), Style: st}
			if tagged {
				run.Style.Color, run.Style.Plate = accent, accent
			}
			if bad {
				run.Style.Underline, run.Style.UnderlineStyle, run.Style.UnderlineColor = true, render.DecorationWavy, Current().Destructive
			}
			runs = append(runs, run)
			from = to
		}
		off += len(rs)
	}
	if c.on() {
		composed()
	}
	return runs
}

// noBreakSpace keeps the text of a chip on one row.
const noBreakSpace = '\u00a0'

// chipFor is the icon that link shows with in l, none of taken: one that l has
// for it already or a new one, nil for a link that is no chip.
func (e *BlockEditor) chipFor(l *RichLabel, link richtext.Link, taken []*Icon) *Icon {
	if link.IsZero() || e.linkIcon == nil {
		return nil
	}
	for _, r := range l.given {
		if icon := r.Style.Icon; icon != nil && r.Style.Href == link.String() && !slices.Contains(taken, icon) {
			return icon
		}
	}
	return e.linkIcon(link)
}

// blockSpanStyle is st over base, links in accent.
func blockSpanStyle(st richtext.Style, base TextStyle, accent render.Color) TextStyle {
	if st.Marks.Has(richtext.Bold) {
		base = withWeight(base, weightBold)
	}
	base.Italic = st.Marks.Has(richtext.Italic)
	base.Underline = st.Marks.Has(richtext.Underline)
	base.Strikethrough = base.Strikethrough || st.Marks.Has(richtext.Strike)
	if st.Marks.Has(richtext.Monospace) {
		base.Family = monospaceFamily
		base.Background = Current().Muted
	}
	if !st.Link.IsZero() {
		base.Href, base.Color = st.Link.String(), accent
	}
	return changed(base, st.Change)
}

// changeAlpha is how strongly what went from a text shows.
const changeAlpha = 0.7

// changed is base for a run that c became of: one that came is tinted, and one
// that went tinted and struck through.
func changed(base TextStyle, c richtext.Change) TextStyle {
	tint, any := changeTint(c)
	if !any {
		return base
	}
	base.Background = tint
	if c == richtext.Removed {
		base.Strikethrough, base.Alpha = true, changeAlpha
	}
	return base
}

// changeTint is the color a change is marked in, as a DiffView marks words;
// false for none.
func changeTint(c richtext.Change) (Color, bool) {
	switch c {
	case richtext.Added:
		return scaleAlpha(Current().SuccessColor(), diffWordAlpha), true
	case richtext.Removed:
		return scaleAlpha(Current().DestructiveColor(), diffWordAlpha), true
	}
	return 0, false
}

// changeAt is what became of a block that is a thing rather than text.
func changeAt(b richtext.Block) richtext.Change {
	if len(b.Spans) == 0 {
		return richtext.Unchanged
	}
	return b.Spans[0].Style.Change
}

// codeBody is code, or text the editor keeps as it is written, on a plate of
// its own in the monospaced face.
type codeBody struct {
	textBody
	plate *Box
}

func newCodeBody(e *BlockEditor) *codeBody {
	c := &codeBody{e: e, label: e.newText(), plate: NewBox(Column, 0, 0)}
	c.plate.AddClass(blockCodeClass)
	c.plate.Append(c.label, false)
	return c
}

func (c *codeBody) widget() Widget { return c.plate }

// show lays the lines of b out, highlighted as its language is.
func (c *codeBody) show(b richtext.Block, comp composing) {
	c.plate.SetClass(blockSourceClass, b.Kind == richtext.Source)
	c.label.SetRuns(c.runs(b, comp))
}

// runs are the runes of code as the label shows them, one for one: its lines
// broken by line breaks, a tab a space as wide as the way to its stop.
func (c *codeBody) runs(b richtext.Block, comp composing) []MarkupRun {
	text := []rune(b.Text())
	styles := c.styles(b, text)
	composed := TextStyle{Underline: true}
	cell := c.label.faceFor(TextStyle{}).Shape("0", c.label.px()).Advance()
	var runs []MarkupRun
	var held []rune
	var style TextStyle
	put := func(st TextStyle, rs ...rune) {
		if st != style && len(held) > 0 {
			runs = append(runs, MarkupRun{Text: string(held), Style: style})
			held = held[:0]
		}
		held, style = append(held, rs...), st
	}
	col := 0
	for i, r := range text {
		if comp.on() && comp.at == i {
			put(composed, comp.text...)
			col += len(comp.text)
		}
		switch r {
		case '\n':
			put(TextStyle{}, richtext.LineBreak)
			col = 0
		case '\t':
			width := CodeTabWidth - col%CodeTabWidth
			st := styles[i]
			st.LetterSpacing = float64(width-1) * cell
			put(st, ' ')
			col += width
		default:
			put(styles[i], r)
			col++
		}
	}
	if comp.on() && comp.at >= len(text) {
		put(composed, comp.text...)
	}
	return append(runs, MarkupRun{Text: string(held), Style: style})
}

// styles are the styles of the runes of text, b's, as its language colours
// them.
func (c *codeBody) styles(b richtext.Block, text []rune) []TextStyle {
	styles := c.colors(b, text)
	at := 0
	for _, s := range b.Spans {
		for range s.Text {
			styles[at] = changed(styles[at], s.Style.Change)
			at++
		}
	}
	return styles
}

func (c *codeBody) colors(b richtext.Block, text []rune) []TextStyle {
	styles := make([]TextStyle, len(text))
	if b.Kind != richtext.Code || c.e.code.Lookup == nil {
		return styles
	}
	highlighter, ok := c.e.code.Lookup(b.Language)
	if !ok {
		return styles
	}
	scheme := c.e.code.Scheme(Current())
	state, off := 0, 0
	for _, line := range splitRunes(text, '\n') {
		var spans []TextSpan
		spans, state = highlighter.Highlight(line, state)
		for _, sp := range spans {
			look, ok := scheme.Style(sp.Class)
			if !ok {
				continue
			}
			st := TextStyle{Color: look.Color, Background: look.Background, Italic: look.Italic}
			if look.Bold {
				st = withWeight(st, weightBold)
			}
			for k := max(sp.Start, 0); k < min(sp.End, len(line)); k++ {
				styles[off+k] = st
			}
		}
		off += len(line) + 1
	}
	return styles
}

// splitRunes is rs cut at every sep.
func splitRunes(rs []rune, sep rune) [][]rune {
	var out [][]rune
	for {
		i := slices.Index(rs, sep)
		if i < 0 {
			return append(out, rs)
		}
		out, rs = append(out, rs[:i]), rs[i+1:]
	}
}

// objectBody is a block of one rune, a picture or a thing: a caret stands
// before or after it.
type objectBody struct {
	row     *blockRow
	picture *blockPicture
	// thing shows what, in box.
	thing Widget
	box   *Box
}

// newThing is what shows t.
func (e *BlockEditor) newThing(t richtext.Thing) Widget {
	switch t {
	case richtext.RuleLine:
		return newBlockRule(e)
	case richtext.ContentsList:
		return newContentsList(e)
	}
	return newBlockAlert(e, t)
}

func newBlockRule(e *BlockEditor) *Box {
	b := NewBox(Column, 0, 0).Append(NewSeparator(Horizontal), false)
	b.SetPadding(render.Insets{Top: e.ems(blockRulePadEms), Bottom: e.ems(blockRulePadEms)})
	return b
}

func (o *objectBody) labels() []*RichLabel { return nil }

func (o *objectBody) widget() Widget {
	if o.picture != nil {
		return o.picture
	}
	if o.box == nil {
		o.box = NewBox(Column, 0, 0)
	}
	return o.box
}

func (o *objectBody) show(b richtext.Block, _ composing) {
	if p, ok := b.Picture(); ok {
		o.picture.show(p)
		return
	}
	o.thing = o.row.e.newThing(b.Thing())
	o.box.Clear()
	o.box.Append(o.thing, false)
}

// drawn is where the object shows.
func (o *objectBody) drawn() render.Rect {
	if o.picture != nil {
		return o.picture.drawn()
	}
	return o.box.Bounds()
}

func (o *objectBody) caretAt(at int) (x, top, h int) {
	b := o.drawn()
	return b.X + min(at, 1)*b.W, b.Y, b.H
}

func (o *objectBody) runeAt(p Point) int {
	if b := o.drawn(); p.X >= b.X+b.W/2 {
		return 1
	}
	return 0
}

func (o *objectBody) rowSpan(int) (start, end int) { return 0, 1 }

func (o *objectBody) next(int, int, int) (int, bool) { return 0, false }

// found implements blockBody: an object has no text to seek.
func (o *objectBody) found([]RuneRange) {}

func (o *objectBody) mark(from, to int) {
	if picked := from < to; picked != o.row.picked {
		o.row.picked = picked
		o.row.Invalidate()
	}
}
