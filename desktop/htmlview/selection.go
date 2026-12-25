package htmlview

import (
	"image"
	"slices"
	"unicode"
	"unicode/utf16"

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
	return d.redraw(d.selectionBand())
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
	return d.input(func() onerender.Change {
		vx, vy := d.atPoint(x, y)
		in := onerender.PointerInput{Action: onerender.PointerDown, X: vx, Y: vy, ClickCount: 1}
		if extend {
			in.Modifiers = onerender.ModShift
		}
		if clicks >= paragraphClicks {
			in.ClickCount = paragraphClicks
		}
		change := d.page.Pointer(in)
		if clicks == wordClicks {
			d.selectWord()
		}
		return change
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
	return d.input(func() onerender.Change {
		vx, vy := d.atPoint(x, y)
		return d.page.Pointer(onerender.PointerInput{Action: action, X: vx, Y: vy, ClickCount: 1})
	})
}

// input applies an input to the page and redraws what the selection it
// changed covers, or lays the document out again when it asks to.
func (d *Document) input(apply func() onerender.Change) error {
	if err := d.halt(); err != nil {
		return err
	}
	before := d.selectionBand()
	change := apply()
	if change >= onerender.ChangeRelayout {
		return d.relayOut()
	}
	after := d.selectionBand()
	if change < onerender.ChangeRepaint && after == before {
		return nil
	}
	return d.redraw(before.Union(after))
}

func (d *Document) selectWord() {
	at, _, ok := d.page.Selection()
	if !ok {
		return
	}
	rs := []rune(d.page.Tree().Text(at.Node))
	start, end := text.WordRun(rs, runeAt(rs, at.Offset))
	d.page.SetSelection(onerender.TextPosition{Node: at.Node, Offset: unitsTo(rs, start)}, onerender.TextPosition{Node: at.Node, Offset: unitsTo(rs, end)})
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
		last := texts[len(texts)-1]
		rs := d.runes(last)
		return onerender.TextPosition{Node: last, Offset: unitsTo(rs, len(rs))}, true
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
	rs := d.runes(at.Node)
	r := runeAt(rs, at.Offset)
	if dir < 0 && r == 0 || dir > 0 && r == len(rs) {
		next, ok := d.neighbour(at.Node, dir)
		if !ok {
			return at, false
		}
		rs, at.Node = d.runes(next), next
		r = 0
		if dir < 0 {
			r = len(rs)
		}
	}
	for {
		r = clusterStep(rs, r, dir)
		if !collapses(rs, r, dir) {
			return onerender.TextPosition{Node: at.Node, Offset: unitsTo(rs, r)}, true
		}
	}
}

func clusterStep(rs []rune, r, dir int) int {
	if dir < 0 {
		return text.PrevCluster(rs, r)
	}
	return text.NextCluster(rs, r)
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
	node, rs := at.Node, d.runes(at.Node)
	r := runeAt(rs, at.Offset)
	for {
		to := text.WordEnd(rs, r)
		if dir < 0 {
			to = text.WordStart(rs, r)
		}
		if to != r {
			return onerender.TextPosition{Node: node, Offset: unitsTo(rs, to)}, true
		}
		next, ok := d.neighbour(node, dir)
		if !ok {
			return onerender.TextPosition{Node: node, Offset: unitsTo(rs, r)}, true
		}
		node, rs = next, d.runes(next)
		r = 0
		if dir < 0 {
			r = len(rs)
		}
	}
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

func (d *Document) runes(node onerender.NodeID) []rune { return []rune(d.page.Tree().Text(node)) }

// caretRect is the caret at at, in laid CSS px from the document's top left:
// the edge of the glyph beside it, measured as the highlight of
// selecting that glyph, the selection put back after.
func (d *Document) caretRect(at onerender.TextPosition) (onerender.Rect, bool) {
	anchor, focus, had := d.page.Selection()
	defer func() {
		if had {
			d.page.SetSelection(anchor, focus)
			return
		}
		d.page.ClearSelection()
	}()
	rs := d.runes(at.Node)
	r := runeAt(rs, at.Offset)
	if r < len(rs) {
		after := onerender.TextPosition{Node: at.Node, Offset: unitsTo(rs, text.NextCluster(rs, r))}
		if c, ok := d.glyphRect(at, after); ok {
			c.W = 0
			return c, true
		}
	}
	if r > 0 {
		before := onerender.TextPosition{Node: at.Node, Offset: unitsTo(rs, text.PrevCluster(rs, r))}
		if c, ok := d.glyphRect(before, at); ok {
			c.X, c.W = c.X+c.W, 0
			return c, true
		}
	}
	return onerender.Rect{}, false
}

func (d *Document) glyphRect(from, to onerender.TextPosition) (onerender.Rect, bool) {
	if !d.page.SetSelection(from, to) {
		return onerender.Rect{}, false
	}
	rects := d.page.SelectionRects()
	if len(rects) == 0 {
		return onerender.Rect{}, false
	}
	return rects[0], true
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

// selectionBand is the device rows of the document the selection's
// highlight covers.
func (d *Document) selectionBand() image.Rectangle {
	var band image.Rectangle
	for _, r := range d.page.SelectionRects() {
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

func runeAt(rs []rune, units int) int {
	n := 0
	for i, r := range rs {
		if n >= units {
			return i
		}
		n += utf16.RuneLen(r)
	}
	return len(rs)
}

func unitsTo(rs []rune, i int) int {
	n := 0
	for _, r := range rs[:i] {
		n += utf16.RuneLen(r)
	}
	return n
}
