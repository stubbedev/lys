// Package pagetext is what a reader does with the text and links a
// document's helper reads off a page (dochelper.Text, dochelper.Link):
// it finds words in it, maps a point to the character under it, selects
// the characters a drag passes over, follows the link under a click,
// and paints its selection and search matches over the drawn page.
// lys-viewer and Quick Look read pages through it alike.
package pagetext

import (
	"math"
	"strings"
	"unicode"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/lib/render"
)

// Page is a page's text in reading order: its characters, the line
// each is on, and the text folded for search, a space between lines,
// with where each folded rune came from (-1 for a line break).
type Page struct {
	chars  []dochelper.Char
	lineOf []int
	folded []rune
	at     []int
}

// New is t as a Page.
func New(t dochelper.Text) Page {
	var p Page
	for l, line := range t.Lines {
		if l > 0 {
			p.folded = append(p.folded, ' ')
			p.at = append(p.at, -1)
		}
		for _, c := range line.Chars {
			p.folded = append(p.folded, unicode.ToLower(c.Rune))
			p.at = append(p.at, len(p.chars))
			p.chars = append(p.chars, c)
			p.lineOf = append(p.lineOf, l)
		}
	}
	return p
}

// Len is how many characters the page has.
func (p Page) Len() int { return len(p.chars) }

// Char is the i'th character of the page in reading order.
func (p Page) Char(i int) dochelper.Char { return p.chars[i] }

// Span is the characters from From up to To.
type Span struct{ From, To int }

// Empty reports a span of no characters.
func (s Span) Empty() bool { return s.To <= s.From }

// Between is the span from character a to character b, both included,
// in either order.
func Between(a, b int) Span { return Span{From: min(a, b), To: max(a, b) + 1} }

// Find is every place query, trimmed, occurs on the page without
// regard to case, a line break matching a space; none for an empty
// query.
func (p Page) Find(query string) []Span {
	q := []rune(strings.ToLower(strings.TrimSpace(query)))
	if len(q) == 0 {
		return nil
	}
	var found []Span
	for i := 0; i+len(q) <= len(p.folded); i++ {
		if !runesAt(p.folded, i, q) {
			continue
		}
		first, last := p.at[i], p.at[i+len(q)-1]
		if first >= 0 && last >= 0 {
			found = append(found, Span{From: first, To: last + 1})
			i += len(q) - 1
		}
	}
	return found
}

func runesAt(s []rune, i int, q []rune) bool {
	for j, r := range q {
		if s[i+j] != r {
			return false
		}
	}
	return true
}

// CharAt is the character nearest the page point x, y: on the nearest
// line, the nearest along it; -1 for a page with no text.
func (p Page) CharAt(x, y float64) int {
	best, bestDist := -1, math.Inf(1)
	for i, c := range p.chars {
		b := c.Box
		dx := max(b.X0-x, 0, x-b.X1)
		dy := max(b.Y0-y, 0, y-b.Y1)
		if d := float64(dy*1e6) + dx; d < bestDist {
			best, bestDist = i, d
		}
	}
	return best
}

// Text is what span s says, a line break between its lines.
func (p Page) Text(s Span) string {
	var b strings.Builder
	for i := s.From; i < s.To; i++ {
		if i > s.From && p.lineOf[i] != p.lineOf[i-1] {
			b.WriteByte('\n')
		}
		b.WriteRune(p.chars[i].Rune)
	}
	return b.String()
}

// Boxes are the boxes of span s's characters.
func (p Page) Boxes(s Span) []dochelper.Box {
	boxes := make([]dochelper.Box, 0, s.To-s.From)
	for i := s.From; i < s.To; i++ {
		boxes = append(boxes, p.chars[i].Box)
	}
	return boxes
}

// Bounds is the box around span s's characters, which must be some.
func (p Page) Bounds(s Span) dochelper.Box {
	u := p.chars[s.From].Box
	for _, c := range p.chars[s.From+1 : s.To] {
		b := c.Box
		u = dochelper.Box{X0: min(u.X0, b.X0), Y0: min(u.Y0, b.Y0), X1: max(u.X1, b.X1), Y1: max(u.Y1, b.Y1)}
	}
	return u
}

// LinkAt is the link of links over the page point x, y.
func LinkAt(links []dochelper.Link, x, y float64) (dochelper.Link, bool) {
	for _, l := range links {
		if l.Box.Contains(x, y) {
			return l, true
		}
	}
	return dochelper.Link{}, false
}

// The pointer shapes over a page: a hand over a link, the text beam
// over a character.
const (
	CursorLink = "pointer"
	CursorText = "text"
)

// Cursor is the pointer's shape over the page point x, y of p, whose
// links are links: CursorLink over a link, CursorText over a
// character, "" elsewhere.
func Cursor(p Page, links []dochelper.Link, x, y float64) string {
	if _, ok := LinkAt(links, x, y); ok {
		return CursorLink
	}
	if i := p.CharAt(x, y); i >= 0 && p.chars[i].Box.Contains(x, y) {
		return CursorText
	}
	return ""
}

// DragSlopPx is how far, in logical pixels, a press moves before it is
// a drag selecting text rather than a click.
const DragSlopPx = 3

// Gesture is one press on a page: where it landed, the character it
// anchors a selection at (-1 for none), and whether it moved past the
// slop into a drag.
type Gesture struct {
	x, y    int
	anchor  int
	pressed bool
	moved   bool
}

// Press starts a gesture at the logical point x, y over character
// anchor (-1 for none).
func (g *Gesture) Press(x, y, anchor int) {
	*g = Gesture{x: x, y: y, anchor: anchor, pressed: true}
}

// Drag moves the gesture to x, y and reports whether it selects: it is
// pressed, has moved past the slop and anchors a selection.
func (g *Gesture) Drag(x, y int) bool {
	if !g.pressed {
		return false
	}
	if !g.moved && max(x-g.x, g.x-x, y-g.y, g.y-y) <= DragSlopPx {
		return false
	}
	g.moved = true
	return g.anchor >= 0
}

// Release ends the press; Moved still says whether it dragged.
func (g *Gesture) Release() { g.pressed = false }

// Anchor is the character the gesture's selection starts at.
func (g *Gesture) Anchor() int { return g.anchor }

// Moved reports a gesture that dragged rather than clicked.
func (g *Gesture) Moved() bool { return g.moved }

// The colors search matches are marked in, the current one stronger.
var (
	MatchColor   = render.RGBA(255, 214, 0, 96)
	CurrentColor = render.RGBA(255, 128, 0, 128)
)

// SelectionColor is the color selected text is marked in under the
// accent color.
func SelectionColor(accent render.Color) render.Color {
	return render.RGBA(accent.R(), accent.G(), accent.B(), 96)
}

// Marks are what is marked over a page: its search matches, the one of
// them that is current (-1 for none) and its selection.
type Marks struct {
	Matches   []Span
	Current   int
	Selection Span
}

// Each calls fn with the box and color of every character marked on p,
// the matches first, the selection, in accent's selection color, over
// them.
func (m Marks) Each(p Page, accent render.Color, fn func(dochelper.Box, render.Color)) {
	for i, s := range m.Matches {
		col := MatchColor
		if i == m.Current {
			col = CurrentColor
		}
		for _, c := range p.chars[s.From:s.To] {
			fn(c.Box, col)
		}
	}
	if m.Selection.Empty() {
		return
	}
	sel := SelectionColor(accent)
	for _, c := range p.chars[m.Selection.From:m.Selection.To] {
		fn(c.Box, sel)
	}
}

// Draw paints m over p onto cv, at mapping a page point to the
// logical point it shows at, which may turn or mirror the page.
func (m Marks) Draw(cv *render.Canvas, p Page, accent render.Color, at func(x, y float64) (float64, float64)) {
	if len(m.Matches) == 0 && m.Selection.Empty() {
		return
	}
	sc := cv.DeviceScale()
	s := float64(sc.Num) / float64(sc.Denom)
	m.Each(p, accent, func(b dochelper.Box, col render.Color) {
		ax, ay := at(b.X0, b.Y0)
		bx, by := at(b.X1, b.Y1)
		x0, y0, x1, y1 := min(ax, bx), min(ay, by), max(ax, bx), max(ay, by)
		r := render.Rect{X: int(math.Floor(x0 * s)), Y: int(math.Floor(y0 * s))}
		r.W, r.H = int(math.Ceil(x1*s))-r.X, int(math.Ceil(y1*s))-r.Y
		cv.FillRectDevice(r, col)
	})
}
