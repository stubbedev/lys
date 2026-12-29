package widget

import (
	"slices"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// What a callout and a contents list measure: how far the text of a callout
// stays from its edges, in ems, and how round and how strongly tinted it is.
const (
	blockAlertPadEms = 0.6
	blockAlertRound  = 8
	blockAlertAlpha  = 0.1
	blockContentsGap = 2
)

// alertWord is what a callout says it is.
var alertWord = map[richtext.Thing]BlockWord{
	richtext.NoteAlert:      BlockWordNote,
	richtext.TipAlert:       BlockWordTip,
	richtext.ImportantAlert: BlockWordImportant,
	richtext.WarningAlert:   BlockWordWarning,
	richtext.CautionAlert:   BlockWordCaution,
}

// alertColor is what a callout is tinted in.
func alertColor(a richtext.Thing) Color {
	switch a {
	case richtext.TipAlert:
		return Current().SuccessColor()
	case richtext.WarningAlert:
		return Current().WarningColor()
	case richtext.CautionAlert:
		return Current().DestructiveColor()
	}
	return Current().Accent
}

// newBlockAlert is the line at the head of a callout.
func newBlockAlert(e *BlockEditor, a richtext.Thing) *Box {
	word := alertWord[a]
	b := NewBox(Row, e.ems(blockIndentEms/4.0), 0)
	if icon := e.icon(word); icon != nil {
		icon.SetTint(alertColor(a))
		b.AppendAligned(icon, false, AlignCenter)
	}
	said := NewLabel(e.face, e.words(word), alertColor(a))
	said.AddClass(css.Heading)
	b.AppendAligned(said, false, AlignCenter)
	return b
}

// contentsList is the headings of the document, each a line that leads to it.
type contentsList struct {
	*Box
	headings []richtext.Headed
	lines    []*Label
	// under is the line under the pointer, nil for none.
	under *Label
}

func newContentsList(e *BlockEditor) *contentsList {
	c := &contentsList{Box: NewBox(Column, atScale(blockContentsGap), 0)}
	c.AddClass(blockContentsClass)
	c.show(e)
	return c
}

func (c *contentsList) show(e *BlockEditor) {
	c.Clear()
	c.headings, c.lines, c.under = e.contents, nil, nil
	add := func(text string, under int) *Label {
		l := NewLabel(e.face, text, e.color)
		l.SetEllipsize(EllipsizeEnd)
		line := NewBox(Row, 0, 0).Append(l, true)
		line.SetPadding(render.Insets{Left: under * e.ems(blockIndentEms)})
		c.Append(line, false)
		return l
	}
	for _, h := range c.headings {
		c.lines = append(c.lines, add(h.Text, h.Under))
	}
	if len(c.lines) == 0 {
		add(e.words(BlockWordNoHeadings), 0).AddClass(css.DimLabel)
	}
}

// setUnder shows l, nil for none, as the line under the pointer.
func (c *contentsList) setUnder(l *Label) {
	if c.under == l {
		return
	}
	if c.under != nil {
		c.under.RemoveClass(blockUnderPointer)
	}
	if c.under = l; l != nil {
		l.AddClass(blockUnderPointer)
	}
}

// besideContents shows which line of a contents list the pointer at p is on.
func (e *BlockEditor) besideContents(p Point) {
	var now *contentsList
	if i := e.blockAt(p); i >= 0 {
		now = e.contentsAt(i)
	}
	if e.hoveredList != nil && e.hoveredList != now {
		e.hoveredList.setUnder(nil)
	}
	e.hoveredList = now
	if now == nil {
		return
	}
	var line *Label
	if i := now.lineAt(p); i >= 0 {
		line = now.lines[i]
	}
	now.setUnder(line)
}

// leaveContents takes the mark from the line the pointer was on.
func (e *BlockEditor) leaveContents() {
	if e.hoveredList != nil {
		e.hoveredList.setUnder(nil)
		e.hoveredList = nil
	}
}

// contentsAt is the contents list that block i shows, nil for none.
func (e *BlockEditor) contentsAt(i int) *contentsList {
	if row := e.places[i].row; row != nil {
		if o, ok := row.body.(*objectBody); ok {
			c, _ := o.thing.(*contentsList)
			return c
		}
	}
	return nil
}

// lineAt is the line of a heading that p is on, -1 for none.
func (c *contentsList) lineAt(p Point) int {
	return slices.IndexFunc(c.lines, func(l *Label) bool { return l.Bounds().Contains(p.X, p.Y) })
}

// headingAt is the heading whose line p is on.
func (c *contentsList) headingAt(p Point) (richtext.Headed, bool) {
	i := c.lineAt(p)
	if i < 0 {
		return richtext.Headed{}, false
	}
	return c.headings[i], true
}

// settleContents has the contents lists show the headings as they are now.
func (e *BlockEditor) settleContents() {
	if !slices.ContainsFunc(e.places, func(p *blockPlace) bool { return p.block.Kind == richtext.Contents }) {
		return
	}
	now := e.doc.Headings()
	if slices.Equal(now, e.contents) {
		return
	}
	e.contents = now
	for i := range e.places {
		if c := e.contentsAt(i); c != nil {
			c.show(e)
		}
	}
}

// contentsItems are the headings to go to.
func (e *BlockEditor) contentsItems() []MenuItem {
	var out []MenuItem
	for _, h := range e.contents {
		out = append(out, MenuItem{Label: h.Text, OnClick: func() { e.Reveal(richtext.Pos{Block: h.Block}) }})
	}
	return out
}

// callout is where a block stands in a callout: NoThing for one in none.
type callout struct {
	alert       richtext.Thing
	first, last bool
}

// calloutAt is where block i stands in a callout, before that of the block
// above it.
func (e *BlockEditor) calloutAt(i int, before callout) callout {
	b := e.doc.Block(i)
	c := callout{}
	switch {
	case b.Kind == richtext.Callout:
		c = callout{alert: b.Thing(), first: true}
	case before.alert != richtext.NoThing && b.Quotes == e.doc.Block(i-1).Quotes:
		c.alert = before.alert
	default:
		return c
	}
	c.last = i+1 >= e.doc.Len() || e.doc.Block(i+1).Quotes != b.Quotes || e.doc.Block(i+1).Kind == richtext.Callout
	return c
}

// paintCallout tints the row where it stands in a callout.
func (r *blockRow) paintCallout(cv *render.Canvas) {
	c := r.place.callout
	if c.alert == richtext.NoThing {
		return
	}
	round := atScale(blockAlertRound)
	b, corners := r.bounds, render.Corners{}
	in := (r.place.block.Quotes - 1) * r.e.ems(blockQuoteEms)
	b.X, b.W = b.X+in, b.W-in
	if c.first {
		b.Y, b.H = b.Y+r.place.lead, b.H-r.place.lead
		corners.TopLeft, corners.TopRight = round, round
	}
	if c.last {
		corners.BottomLeft, corners.BottomRight = round, round
	}
	cv.RoundedRectCorners(b, corners, scaleAlpha(alertColor(c.alert), blockAlertAlpha))
}

// newFoldButton opens and closes the fold of the row.
func (r *blockRow) newFoldButton() *ToggleButton {
	r.chevron = NewSymbol(SymbolChevronRight, atScale(blockChevronSize))
	b := NewToggleButton(r.chevron, 0, 0)
	b.AddClass(css.Flat, blockFoldClass)
	b.SetFocusOnClick(false)
	b.OnClick = func() { r.e.toggleFold(slices.Index(r.e.places, r.place)) }
	return b
}

// showFold has the button of a fold show b.
func (r *blockRow) showFold(b richtext.Block) {
	kind := SymbolChevronRight
	if b.Open {
		kind = SymbolChevronDown
	}
	r.chevron.SetKind(kind)
	r.fold.SetActive(b.Open)
	r.fold.SetAccessibleName(b.Text())
}

// toggleFold opens the fold block i is, or closes it: in a text that is only
// read too. A caret in it goes to its line.
func (e *BlockEditor) toggleFold(i int) {
	b := e.doc.Block(i)
	if b.Kind != richtext.Fold {
		return
	}
	e.clearPreedit()
	d := e.doc.SetOpen(i, !b.Open)
	whole := d.Whole(richtext.Blocks{From: i, To: i + 1})
	out := func(p richtext.Pos) richtext.Pos {
		if b.Open && p.Block > i && whole.Has(p.Block) {
			return richtext.Pos{Block: i, Offset: b.Len()}
		}
		return p
	}
	was := e.standing()
	e.land(d, out(e.caret), out(e.anchor))
	e.slide(func(at int) render.Rect {
		if head := was[i]; was[at] == (render.Rect{}) && whole.Has(at) {
			return render.Rect{X: head.X, Y: head.Y + head.H, W: head.W}
		}
		return was[at]
	})
}

// shownFrom is block i, or the next one that shows in dir, i itself where none
// does.
func (e *BlockEditor) shownFrom(i, dir int) int {
	for at := i; at >= 0 && at < len(e.places); at += dir {
		if !e.places[at].hidden {
			return at
		}
	}
	return i
}

// throughHidden is the last block that is hidden right after block i, or i.
func (e *BlockEditor) throughHidden(i int) int {
	for i+1 < len(e.places) && e.places[i+1].hidden {
		i++
	}
	return i
}

// bare opens the folds block i stands in, so that it shows.
func (e *BlockEditor) bare(i int) {
	if e.places[i].hidden {
		e.restyle(e.doc.Shown(i))
	}
}

// opensInstead opens the fold whose closed end lies from start to end, which a
// key would have deleted without it being seen, and reports whether there is
// one.
func (e *BlockEditor) opensInstead(start, end richtext.Pos) bool {
	if start.Block == end.Block || e.throughHidden(start.Block) == start.Block {
		return false
	}
	e.restyle(e.doc.Shown(start.Block + 1))
	return true
}

// makeAlert has what is selected say that it is the note a says.
func (e *BlockEditor) makeAlert(a richtext.Thing) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, more := e.doc.Alerted(start, end, a)
	down := func(p richtext.Pos) richtext.Pos { return richtext.Pos{Block: p.Block + more, Offset: p.Offset} }
	e.land(d, down(e.caret), down(e.anchor))
}

// alertItems change what the callout over block i says it is.
func (e *BlockEditor) alertItems(i int) []MenuItem {
	at, ok := e.doc.AlertOver(i)
	if !ok {
		return nil
	}
	now := e.doc.Block(at).Thing()
	var items []MenuItem
	for _, a := range richtext.Alerts() {
		items = append(items, MenuItem{Label: e.words(alertWord[a]), Icon: e.icon(alertWord[a]), Kind: ItemRadio, Checked: a == now, OnClick: func() {
			d, _ := e.doc.Alerted(richtext.Pos{Block: at}, richtext.Pos{Block: at}, a)
			e.restyle(d)
		}})
	}
	return []MenuItem{{Label: e.words(BlockWordCallout), Icon: e.icon(BlockWordCallout), Items: items}}
}

// cardBody is a link as a card: its text as a title, and the site it leads to.
type cardBody struct {
	*textBody
	card *Box
	site *Label
}

func newCardBody(r *blockRow) *cardBody {
	c := &cardBody{textBody: newTextBody(r), card: NewBox(Column, atScale(blockContentsGap), 0), site: NewLabel(r.e.face, "", r.e.color)}
	c.site.AddClass(css.DimLabel, css.Caption)
	c.site.SetEllipsize(EllipsizeEnd)
	c.card.AddClass(blockCardClass)
	under := NewBox(Row, r.e.ems(blockIndentEms/4.0), 0)
	if icon := r.e.icon(BlockWordLink); icon != nil {
		icon.AddClass(css.DimLabel)
		under.AppendAligned(icon, false, AlignCenter)
	}
	under.AppendAligned(c.site, true, AlignCenter)
	c.card.Append(c.label, false).Append(under, false)
	return c
}

func (c *cardBody) widget() Widget { return c.card }

func (c *cardBody) show(b richtext.Block, comp composing) {
	l, _ := b.Card()
	c.site.SetText(l.Site())
	title := make([]richtext.Span, len(b.Spans))
	for i, sp := range b.Spans {
		sp.Style.Link = richtext.Link{}
		title[i] = sp
	}
	c.label.SetRuns(c.e.runs(c.label, title, withWeight(c.base(b), weightBold), comp))
}
