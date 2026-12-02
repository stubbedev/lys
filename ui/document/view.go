package document

import (
	"github.com/stubbedev/lys/lib/render"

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
// -quote (text in a quote, dim), -marker (a list item's bullet or
// number), -cell and -header (a table's), -code (a code block's plate:
// its background, padding and radius), -list (its padding-left is the
// indent a list item or quote steps in by) and -block (its padding-top
// is the space between blocks).
type View struct {
	scroll *widget.Scroll
	column *widget.Box
	page   *page
}

// New is a view showing nothing, its text in font at px and its parts
// styled under class.
func New(font render.Font, px float64, class string) *View {
	v := &View{page: newPage(font, px, class)}
	v.column = widget.NewBox(widget.Column, 0, 0)
	v.column.Append(v.page, true)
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
func (v *View) PageDown() bool { return v.scrollTo(v.offset() + v.page.pageStep()) }

// PageUp scrolls a view's height but a line up.
func (v *View) PageUp() bool { return v.scrollTo(v.offset() - v.page.pageStep()) }

// Home scrolls to the document's top.
func (v *View) Home() bool { return v.scrollTo(0) }

// End scrolls to the document's end.
func (v *View) End() bool { return v.scrollTo(v.page.end()) }

func (v *View) offset() int { return v.scroll.AxisRange(widget.Column).Offset }

func (v *View) scrollTo(y int) bool {
	before := v.offset()
	x, _ := v.scroll.Offset()
	v.scroll.SetOffset(x, y)
	return v.offset() != before
}
