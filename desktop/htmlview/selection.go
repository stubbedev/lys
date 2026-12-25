package htmlview

import (
	"image"
	"slices"
	"unicode"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

const (
	wordClicks      = 2
	paragraphClicks = 3
)

// lineEndInset is how far inside the document's right edge a point beside
// the end of a line lies: the page finds no caret at its edge.
const lineEndInset = 1

// Motion is a step a key extending the selection moves its focus, as
// it moves the caret of a text area.
type Motion int

// The motions: by a grapheme cluster, a word or a line either way, to
// either end of the line or of the document.
const (
	ClusterBack Motion = iota
	ClusterForward
	WordBack
	WordForward
	LineUp
	LineDown
	LineStart
	LineEnd
	DocumentStart
	DocumentEnd
)

// selecting is a document's selection state beyond the page's own: how
// it is painted, the text nodes the keys step through, and the x a run
// of line steps keeps to.
type selecting struct {
	paint onerender.SelectionPaint
	texts []onerender.NodeID
	mark  textMark
	goal  float64
	goes  bool
}

// SetSelectionColors paints selected text as a text widget's
// selection is painted: fill under it, and ink its glyphs, a zero ink
// leaving them their own colour.
func (d *Document) SetSelectionColors(fill, ink render.Color) error {
	p := onerender.SelectionPaint{Fill: colorOf(fill), Ink: colorOf(ink)}
	if p == d.sel.paint {
		return nil
	}
	d.sel.paint = p
	return d.redraw(d.bandOf(d.selected()))
}

func colorOf(c render.Color) onerender.Color {
	s := c.Straight()
	return onerender.Color{R: float32(s[0]) / 255, G: float32(s[1]) / 255, B: float32(s[2]) / 255, A: float32(s[3]) / 255}
}

// Press is a primary press at the document point (x, y), the clicks-th
// of a run of presses: the first places the caret there, or with
// extend moves the selection's focus there; the second selects the
// word there, the words an entry's double click selects; a third
// selects the paragraph.
func (d *Document) Press(x, y float64, clicks int, extend bool) error {
	d.sel.goes, d.pressed = false, true
	vx, vy := d.atPoint(x, y)
	in := onerender.PointerInput{Action: onerender.PointerDown, X: vx, Y: vy, ClickCount: 1}
	if extend {
		in.Modifiers = onerender.ModShift
	}
	if clicks >= paragraphClicks {
		in.ClickCount = paragraphClicks
	}
	return d.point(in, func() {
		if clicks == wordClicks {
			d.selectWord()
		}
	})
}

// Drag moves the focus of the selection a press began to the document
// point (x, y).
func (d *Document) Drag(x, y float64) error { return d.pointer(onerender.PointerMove, x, y) }

// Release ends a press at the document point (x, y), and lets a layout made
// during it land.
func (d *Document) Release(x, y float64) error {
	d.pressed = false
	if d.reflow != nil && d.reflow.over() {
		d.news.tell()
	}
	return d.pointer(onerender.PointerUp, x, y)
}

func (d *Document) pointer(action onerender.PointerAction, x, y float64) error {
	vx, vy := d.atPoint(x, y)
	return d.point(onerender.PointerInput{Action: action, X: vx, Y: vy, ClickCount: 1}, func() {})
}

// point gives the page the input in, then does then, and redraws the lines
// whose highlight that changed and the elements it restyled: those the pointer
// came to or left, those pressed or let go, and those that got the focus or
// lost it.
func (d *Document) point(in onerender.PointerInput, then func()) error {
	from, active, focused := d.hover, d.active, d.page.Focused()
	d.hover, _ = d.page.Under(in.X, in.Y)
	switch in.Action {
	case onerender.PointerDown:
		d.active = d.hover
	case onerender.PointerUp:
		d.active = onerender.NoNode
	default:
		if d.hover == from {
			return d.input(func() onerender.Change { return d.page.Pointer(in) })
		}
	}
	before := d.selected()
	change, err := d.recoloured(func() onerender.Change {
		repaints := d.page.RepaintCount()
		change := d.page.Pointer(in)
		then()
		if change < onerender.ChangeRelayout && d.page.RepaintCount() == repaints {
			return onerender.ChangeNone
		}
		return change
	})
	switch {
	case err != nil:
		return err
	case change >= onerender.ChangeRelayout:
		return d.relayOut()
	}
	band := d.reselected(before)
	if change >= onerender.ChangePatch {
		band = band.Union(d.pathBand(from, d.hover))
		if active != d.active {
			band = band.Union(d.pathBand(active, d.active))
		}
		if to := d.page.Focused(); to != focused {
			band = band.Union(d.pathBand(focused, to))
		}
	}
	return d.redraw(band)
}

// input applies an input to the page and redraws the lines whose highlight it
// changed, or lays the document out again when it asks to.
func (d *Document) input(apply func() onerender.Change) error {
	if err := d.halt(); err != nil {
		return err
	}
	before := d.selected()
	if change := apply(); change >= onerender.ChangeRelayout {
		return d.relayOut()
	}
	return d.redraw(d.reselected(before))
}

// reselected is the band whose highlight changed since before was selected.
func (d *Document) reselected(before passage) image.Rectangle {
	after := d.selected()
	if before.anchor == after.anchor {
		// The highlight changes between the old and the new focus alone.
		return d.bandOf(passage{before.focus, after.focus})
	}
	return d.bandOf(before).Union(d.bandOf(after))
}

// passage is the text from one position to another, either of which may come
// first; the zero passage is no text.
type passage struct{ anchor, focus onerender.TextPosition }

func (d *Document) selected() passage {
	anchor, focus, _ := d.page.Selection()
	return passage{anchor, focus}
}

func (d *Document) selectWord() {
	at, _, ok := d.page.Selection()
	if !ok {
		return
	}
	start := d.stepped(at, func(rs []rune, r int) int { start, _ := text.WordRun(rs, r); return start })
	end := d.stepped(at, func(rs []rune, r int) int { _, end := text.WordRun(rs, r); return end })
	d.page.SetSelection(start, end)
}

// SelectAll selects all the text of the document.
func (d *Document) SelectAll() error {
	return d.input(func() onerender.Change {
		d.page.SelectAll()
		return onerender.ChangeNone
	})
}

// Extend moves the focus of the selection by m, its anchor staying; a
// document with no selection has no focus to move.
func (d *Document) Extend(m Motion) error {
	anchor, focus, ok := d.page.Selection()
	if !ok {
		return nil
	}
	if m != LineUp && m != LineDown {
		d.sel.goes = false
	}
	return d.input(func() onerender.Change {
		to, ok := d.moved(focus, m)
		if !ok {
			to = focus
		}
		d.page.SetSelection(anchor, to)
		return onerender.ChangeNone
	})
}

func (d *Document) moved(at onerender.TextPosition, m Motion) (onerender.TextPosition, bool) {
	switch m {
	case ClusterBack:
		return d.stepCluster(at, -1)
	case ClusterForward:
		return d.stepCluster(at, 1)
	case WordBack:
		return d.stepWord(at, -1)
	case WordForward:
		return d.stepWord(at, 1)
	case DocumentStart:
		texts := d.textNodes()
		if len(texts) == 0 {
			return at, false
		}
		return onerender.TextPosition{Node: texts[0]}, true
	case DocumentEnd:
		texts := d.textNodes()
		if len(texts) == 0 {
			return at, false
		}
		return d.endOf(texts[len(texts)-1]), true
	}
	caret, ok := d.caretRect(at)
	if !ok {
		return at, false
	}
	mid := caret.Y + float64(caret.H/2)
	switch m {
	case LineStart:
		return d.caretAt(0, mid)
	case LineEnd:
		return d.caretAt(d.width-lineEndInset, mid)
	case LineUp:
		return d.caretAt(d.goalX(caret.X), mid-caret.H)
	default:
		return d.caretAt(d.goalX(caret.X), mid+caret.H)
	}
}

func (d *Document) goalX(x float64) float64 {
	if !d.sel.goes {
		d.sel.goal, d.sel.goes = x, true
	}
	return d.sel.goal
}

func (d *Document) stepCluster(at onerender.TextPosition, dir int) (onerender.TextPosition, bool) {
	step := clusterStep(dir)
	if to := d.stepped(at, step); to != at {
		return to, true
	}
	next, ok := d.neighbour(at.Node, dir)
	if !ok {
		return at, false
	}
	return d.stepped(d.enter(next, dir), step), true
}

// clusterStep steps over a cluster, and over all of the white space it crosses
// that a document lays out as one space.
func clusterStep(dir int) func(rs []rune, r int) int {
	return func(rs []rune, r int) int {
		for {
			next := text.NextCluster(rs, r)
			if dir < 0 {
				next = text.PrevCluster(rs, r)
			}
			if next == r || !collapses(rs, next, dir) {
				return next
			}
			r = next
		}
	}
}

// collapses reports whether the white space a step crossed to r runs on
// past it, as the white space a document lays out as one space does.
func collapses(rs []rune, r, dir int) bool {
	if dir < 0 {
		return r > 0 && r < len(rs) && unicode.IsSpace(rs[r]) && unicode.IsSpace(rs[r-1])
	}
	return r > 0 && r < len(rs) && unicode.IsSpace(rs[r-1]) && unicode.IsSpace(rs[r])
}

func (d *Document) stepWord(at onerender.TextPosition, dir int) (onerender.TextPosition, bool) {
	step := text.WordEnd
	if dir < 0 {
		step = text.WordStart
	}
	for {
		if to := d.stepped(at, step); to != at {
			return to, true
		}
		next, ok := d.neighbour(at.Node, dir)
		if !ok {
			return at, true
		}
		at = d.enter(next, dir)
	}
}

// enter is where a step in dir comes into a text node.
func (d *Document) enter(node onerender.NodeID, dir int) onerender.TextPosition {
	if dir < 0 {
		return d.endOf(node)
	}
	return onerender.TextPosition{Node: node}
}

func (d *Document) neighbour(node onerender.NodeID, dir int) (onerender.NodeID, bool) {
	texts := d.textNodes()
	i := slices.Index(texts, node)
	if i < 0 || i+dir < 0 || i+dir >= len(texts) {
		return onerender.NoNode, false
	}
	return texts[i+dir], true
}

func (d *Document) textNodes() []onerender.NodeID {
	if d.sel.texts != nil {
		return d.sel.texts
	}
	tree := d.page.Tree()
	texts := []onerender.NodeID{}
	for n := tree.Root(); n != onerender.NoNode; n = nextInOrder(tree, n) {
		if tree.Kind(n) == onerender.NodeText && len(d.page.TextBoxes(n)) > 0 {
			texts = append(texts, n)
		}
	}
	d.sel.texts = texts
	return texts
}

func nextInOrder(tree *onerender.Tree, n onerender.NodeID) onerender.NodeID {
	if c := tree.FirstChild(n); c != onerender.NoNode {
		return c
	}
	for ; n != onerender.NoNode; n = tree.Parent(n) {
		if s := tree.NextSibling(n); s != onerender.NoNode {
			return s
		}
	}
	return onerender.NoNode
}

// caretRect is the caret at at, in laid CSS px from the document's top left:
// the edge of the glyph beside it, measured as the highlight of selecting that
// glyph.
func (d *Document) caretRect(at onerender.TextPosition) (onerender.Rect, bool) {
	for c := range d.page.RangeRects(at, d.stepped(at, text.NextCluster)) {
		c.W = 0
		return c, true
	}
	for c := range d.page.RangeRects(d.stepped(at, text.PrevCluster), at) {
		c.X, c.W = c.X+c.W, 0
		return c, true
	}
	return onerender.Rect{}, false
}

// caretAt is the caret position in text nearest the point (x, y), in
// laid CSS px from the document's top left.
func (d *Document) caretAt(x, y float64) (onerender.TextPosition, bool) {
	c, ok := d.page.CaretFromPoint(x, max(y, 0))
	if !ok || !c.InText {
		return onerender.TextPosition{}, false
	}
	return onerender.TextPosition{Node: c.Text, Offset: c.Offset}, true
}

// Focus is the caret at the focus of the selection, in CSS px of the
// document, for a view to keep in sight.
func (d *Document) Focus() (x, y, h float64, ok bool) {
	_, focus, ok := d.page.Selection()
	if !ok {
		return 0, 0, 0, false
	}
	c, ok := d.caretRect(focus)
	if !ok {
		return 0, 0, 0, false
	}
	z := d.zoom()
	return c.X * z, c.Y * z, c.H * z, true
}

// bandOf is the device rows of the document the highlight of s covers.
func (d *Document) bandOf(s passage) image.Rectangle {
	var band image.Rectangle
	for r := range d.page.RangeRects(s.anchor, s.focus) {
		band = band.Union(d.rows(r))
	}
	return band
}

// redraw draws band, device rows of the document, again in the tiles
// drawn so far.
func (d *Document) redraw(band image.Rectangle) error {
	if band.Empty() {
		return nil
	}
	if err := d.halt(); err != nil {
		return err
	}
	for _, p := range d.held() {
		t := d.tiles[p]
		region := band.Sub(d.origin(p)).Intersect(t.pix.Rect)
		if region.Empty() {
			continue
		}
		if err := d.draw(p, t, region); err != nil {
			return err
		}
	}
	d.pictures.start()
	return nil
}

// SelectedText is the text the selection covers.
func (d *Document) SelectedText() (string, bool) {
	text := d.page.SelectedText()
	return text, text != ""
}
