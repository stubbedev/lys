package preview

import (
	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/pagetext"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// pageRead is what was read off a page besides its pixels: its text,
// the links on it, and where the search's words are in the text.
type pageRead struct {
	text    pagetext.Page
	links   []dochelper.Link
	matches []pagetext.Span
}

// pageSource reads a page's text and links, off the loop.
type pageSource interface {
	text(page int) pagetext.Page
	links(page int) []dochelper.Link
}

// readPage is what src reads off page.
func readPage(src pageSource, page int) pageRead {
	return pageRead{text: src.text(page), links: src.links(page)}
}

// reading is the text read off what a view shows, a page at a time, as
// a document's pages and a picture's text are read alike: what was read
// off each page, the selection on one of them, the press selecting, and
// the search finding words in them. invalidate repaints what shows a
// page once its marks change.
type reading struct {
	read map[int]pageRead
	// selected is the page holding the selection, -1 for none, and
	// selection the characters selected on it; gesture is the press
	// selecting, on the page pressed.
	selected   int
	selection  pagetext.Span
	gesture    pagetext.Gesture
	pressed    int
	find       *finder
	invalidate func(page int)
}

func newReading(font render.Font, src searched, invalidate func(page int), invoke, spawn func(func())) *reading {
	r := &reading{invalidate: invalidate}
	r.find = newFinder(font, r, src, invoke, spawn)
	r.reset()
	return r
}

// reset forgets what was read and selected, and ends the search.
func (r *reading) reset() {
	r.read = map[int]pageRead{}
	r.selected, r.selection, r.gesture, r.pressed = -1, pagetext.Span{}, pagetext.Gesture{}, -1
	r.find.end()
}

// keepRead keeps what was read off page, finding the search's words on
// it.
func (r *reading) keepRead(page int, pr pageRead) {
	pr.matches = pr.text.Find(r.find.query)
	r.read[page] = pr
	r.invalidate(page)
}

// press starts a gesture on page at the logical point at, the page
// point x, y: what was selected goes.
func (r *reading) press(page int, at widget.Point, x, y float64) {
	anchor := -1
	if pr, ok := r.read[page]; ok {
		anchor = pr.text.CharAt(x, y)
	}
	r.gesture.Press(at.X, at.Y, anchor)
	r.pressed = page
	r.deselect()
}

// deselect lets go of the selection.
func (r *reading) deselect() {
	if r.selected < 0 {
		return
	}
	r.invalidate(r.selected)
	r.selected, r.selection = -1, pagetext.Span{}
}

// drag extends the gesture on the page pressed to the logical point at,
// the page point x, y of that page, selecting from where it started.
func (r *reading) drag(at widget.Point, x, y float64) {
	if r.pressed < 0 || !r.gesture.Drag(at.X, at.Y) {
		return
	}
	r.selected, r.selection = r.pressed, pagetext.Between(r.gesture.Anchor(), r.read[r.pressed].text.CharAt(x, y))
	r.invalidate(r.pressed)
}

// selectAll selects every character read off page; a page without
// text selects nothing.
func (r *reading) selectAll(page int) {
	n := r.read[page].text.Len()
	if n == 0 {
		return
	}
	r.deselect()
	r.selected, r.selection = page, pagetext.Span{From: 0, To: n}
	r.invalidate(page)
}

// selectedText is the text selected, "" for none.
func (r *reading) selectedText() string {
	if r.selected < 0 || r.selection.Empty() {
		return ""
	}
	return r.read[r.selected].text.Text(r.selection)
}

// marks are what is marked over page: the search's matches on it and
// the selection.
func (r *reading) marks(page int) pagetext.Marks {
	m := r.find.marks(page)
	if page == r.selected {
		m.Selection = r.selection
	}
	return m
}
