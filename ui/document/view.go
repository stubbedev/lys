package document

import (
	"github.com/stubbedev/lys/ui/widget"
)

// View shows a Document in a scrolling viewport whose cost follows what
// it shows: a row of the document (a paragraph, a heading, a code block,
// a table row) is shaped, wrapped and measured when it first comes
// within the view and an overscan margin of it, and is otherwise an
// estimated height in a table, so the scroll extent and the scrollbar
// stand from the first frame. A row laid out replaces its estimate; the
// first row in view and how far into it the view starts hold across
// the correction, so what is being read does not move. It scrolls as a
// widget.Scroll does (wheel, touchpad with its glide, the bar, the
// keys a host routes to it), and moves the pixels on show on a scroll,
// painting only what came into view.
//
// To assistive technology it is a document: the headings, paragraphs,
// code and table cells of the rows laid out near the view, in the lists
// and list items they stand in.
//
// Its parts style from the stylesheet under the class it is made with:
// the view carries the class, and its parts the class with -paragraph,
// -heading and -h1 to -h6 (a heading's font-size overrides its scale),
// -fold (the line a section folds under) with -fold-icon, -fold-text (its
// text, or -fold- and the look of a part of it) and -fold-chevron,
// -quote (text in a quote, dim), -marker (a list item's bullet or
// number), -cell and -header (a table's), -code (a code block's plate:
// its background, padding and radius), -diff (a diff's), -list (its padding-left is the
// indent a list item or quote steps in by) and -block (its padding-top
// is the space between blocks).
type View struct {
	scroll *widget.Scroll
	column *widget.Clamp
	// inside is what the scroll moves without laying out the page again.
	inside *widget.Box
	page   *page
}

// New is a view showing nothing, its text in tf and its parts
// styled under class.
func New(tf widget.TextFace, class string) *View {
	v := &View{page: newPage(tf, class)}
	v.inside = widget.NewBox(widget.Column, 0, 0).Append(v.page, true)
	v.column = widget.NewClamp(0, v.inside)
	v.scroll = widget.NewScroll(v.column)
	v.scroll.AddClass(class)
	v.scroll.ShowBars, v.scroll.VerticalOnly, v.scroll.FillY = true, true, true
	v.page.host = v.scroll
	return v
}

// Widget is the view's widget, to place in a tree.
func (v *View) Widget() widget.Widget { return v.scroll }

// Scroll is the scroll the view moves in.
func (v *View) Scroll() *widget.Scroll { return v.scroll }

// SetDocument shows d from its top; nil shows nothing.
func (v *View) SetDocument(d *Document) {
	v.page.setDocument(d)
	v.scroll.SetOffset(0, 0)
}

// Update shows d in place of the document shown without going back to
// its top: the rows the two start with alike keep their layout, what is
// read stays where it is, and a view at the end of its document follows
// the end, as a document that is still being written wants.
func (v *View) Update(d *Document) { v.page.update(d) }

// Mark shows a section or one of its parts marked, as a list shows its
// selected row; the zero Mark marks nothing. The plate of what is marked,
// a section or a block of code, takes the :selected state.
func (v *View) Mark(m Mark) { v.page.setMark(m) }

// Reveal scrolls the least that brings what m names into view, its start
// when it is taller than the view, and reports whether the view moves. A
// part folded away unfolds first.
func (v *View) Reveal(m Mark) bool {
	from, to := v.page.doc.sectionRows(m.Section)
	if m.Part >= 0 && from < to {
		if parts := v.page.doc.Parts(m.Section); m.Part < len(parts) {
			from, to = parts[m.Part].row, parts[m.Part].row+1
			v.SetFolded(m.Section, false)
			v.page.finishFold()
		}
	}
	return v.page.reveal(from, to)
}

// SetFolded folds the section named away under its summary, or unfolds it,
// and reports whether that changed it: a section without a summary does
// not fold. A view remembers it across an Update, for a section that comes
// back too, until SetDocument.
func (v *View) SetFolded(section string, on bool) bool { return v.page.fold(section, on) }

// Folded reports whether the section named is folded, its blocks hidden.
func (v *View) Folded(section string) bool {
	from, to := v.page.doc.sectionRows(section)
	return from < to && v.page.folded(v.page.doc.rows[from].section)
}

// OnFold runs with a section folded or unfolded, by the user or by
// SetFolded.
func (v *View) OnFold(fn func(section string, folded bool)) { v.page.onFold = fn }

// Span is where the section named stands, from its top to its bottom in
// pixels below the view's top, and how tall the view is; false for a
// section the document has not.
func (v *View) Span(section string) (span Span, ok bool) {
	from, to := v.page.doc.sectionRows(section)
	if from == to || v.page.width < 0 {
		return Span{}, false
	}
	return v.page.spanOf(from, to), true
}

// SectionAt is what a click at at, in the root's coordinates, marks: the
// section there, or the code or picture in it, and the zero Mark beside
// every section.
func (v *View) SectionAt(at widget.Point) Mark { return v.page.sectionAt(at) }

// KeepFocus has a press in the view leave the keyboard focus where it is,
// for a view beside the field that is typed in. Set it before a document
// shows.
func (v *View) KeepFocus() {
	v.page.keepsFocus = true
	v.page.leaveFocus(v.page, v.inside, v.scroll)
}

// Place is where in a document a view stands, whatever its size and that of
// the document.
type Place struct {
	section     string
	nth, within int
}

// Place is where the view stands, to GoTo later. It is false at the end of
// the document, which a view goes to by End, and before the first layout.
func (v *View) Place() (Place, bool) { return v.page.standsAt() }

// GoTo has the view stand at p, also before its document is laid out, and
// reports whether the document still has that place.
func (v *View) GoTo(p Place) bool { return v.page.goTo(p) }

// ScrollBy scrolls dy pixels down and reports whether the view moves.
func (v *View) ScrollBy(dy int) bool { return v.page.scrollTo(v.page.offset() + dy) }

// OnSectionClick runs with the section, or the block of code or picture
// in it, that a click landed on without selecting text.
func (v *View) OnSectionClick(fn func(Mark)) { v.page.onSection = fn }

// OnAction runs with a section and the ID of the button of its Actions that was
// pressed. Set it before a document shows.
func (v *View) OnAction(fn func(section, id string)) {
	v.page.onAction = fn
	v.page.SetOnHoverWithin(func(on bool) {
		if !on {
			v.page.pointAt("")
		}
	})
}

// SetCodeBar puts bar over each block of code. Set it once, before a
// document shows.
func (v *View) SetCodeBar(bar CodeBar) {
	v.page.codeBar = bar
	v.page.probeCode()
	v.page.setKids()
}

// SetDiffWords has diffs name their lines in words.
func (v *View) SetDiffWords(words widget.DiffWords) { v.page.diffWords = words }

// SetCodeSpanGround sets inline code on a faint ground of its own.
func (v *View) SetCodeSpanGround() { v.page.chips = true }

// SetPictureLimit shows a picture no larger than its own size and no
// taller than h, rather than as wide as the page.
func (v *View) SetPictureLimit(h int) { v.page.pictureMax = h }

// SelectedText is the text selected with the pointer, and whether any is.
func (v *View) SelectedText() (string, bool) { return v.page.SelectedText() }

// Document is the document shown, nil for none.
func (v *View) Document() *Document { return v.page.doc }

// SetVariants sets the faces strong and emphasized text shape with,
// the family's own bold and italic.
func (v *View) SetVariants(variants widget.VariantFunc) { v.page.setVariants(variants) }

// SetCodeScheme colors code blocks through the scheme read returns,
// asking it again at each paint and reporting whether it changed since;
// probe is the widget that read takes its colors from, which the view
// places in its tree for the stylesheet to reach.
func (v *View) SetCodeScheme(probe widget.Widget, read func() (widget.TextScheme, bool)) {
	v.page.setCodeScheme(probe, read)
}

// SetCodeClass gives code blocks' lines class too, the class a
// stylesheet sets code in elsewhere (its font family, say), so code in
// the document sets as code does there. Set it once, before a document
// shows.
func (v *View) SetCodeClass(class string) { v.page.setCodeClass(class) }

// SetReadingWidth has the document no wider than w pixels, in the middle of a
// view that is, whose bar then takes no width; 0 has it as wide as the view.
func (v *View) SetReadingWidth(w int) {
	v.column.SetMaximum(w)
	v.scroll.Overlay = w > 0
}

// SetNaturalWidth is the width the view asks for, in pixels.
func (v *View) SetNaturalWidth(w int) {
	v.page.naturalW = w
	v.page.InvalidateLayout()
}

// OnLinkClick runs with a link's destination when a link is clicked;
// nil, the default, makes links inert.
func (v *View) OnLinkClick(fn func(destination string)) { v.page.onLink = fn }

// Laid is how many rows the view has laid out since its document was
// set: the work showing it took, which tests gate.
func (v *View) Laid() int { return v.page.laid }

// Held is how many rows hold their layout now.
func (v *View) Held() int { return len(v.page.held) }

// Shown is the rows placed near the view, from the first to one past
// the last.
func (v *View) Shown() (from, to int) { return v.page.shownFrom, v.page.shownTo }

// CodeWork is how many lines the code blocks holding their layout have
// shaped, and handed their highlighters, since they were laid out: the
// work showing code took, which tests gate.
func (v *View) CodeWork() (shaped, lexed int) {
	for _, i := range v.page.held {
		if c := v.page.layouts[i].code; c != nil {
			shaped += c.Shaped()
			lexed += c.Lexed()
		}
	}
	return shaped, lexed
}

// PageDown scrolls a view's height but a line down, PageUp up, each
// reporting whether the view moved.
func (v *View) PageDown() bool { return v.leaveFor(v.page.offset() + v.page.pageStep()) }

// PageUp scrolls a view's height but a line up.
func (v *View) PageUp() bool { return v.leaveFor(v.page.offset() - v.page.pageStep()) }

// Home scrolls to the document's top.
func (v *View) Home() bool { return v.leaveFor(0) }

// End scrolls to the document's end.
func (v *View) End() bool { return v.scrollTo(v.page.end()) }

func (v *View) offset() int { return v.scroll.AxisRange(widget.Column).Offset }

// leaveFor scrolls to y in place of wherever the view was still to go or to
// stay.
func (v *View) leaveFor(y int) bool {
	p := v.page
	p.pending, p.toEnd = -1, false
	if p.hold {
		p.hold, p.anchored = false, false
	}
	return v.scrollTo(y)
}

func (v *View) scrollTo(y int) bool {
	before := v.offset()
	x, _ := v.scroll.Offset()
	v.scroll.SetOffset(x, y)
	return v.offset() != before
}
