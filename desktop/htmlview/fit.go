package htmlview

import (
	"context"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onerender"
)

// ReadableZoom is the least zoom of a view that pans sideways: 14 px text,
// a message's usual size, is then 9.8 px, small print that still reads. A
// newsletter 640 px wide in its margins shows whole down to a view 450 px
// wide, narrower than a reading pane gets.
const ReadableZoom = 0.7

// overflowSlack is how far, in CSS px, content may reach past the
// viewport before the document is fitted to it: rounding, not content.
const overflowSlack = 0.5

// overflown reports whether content that reaches right overflows v.
func (v Viewport) overflown(right float64) bool { return right > v.Width+overflowSlack }

// zoomed is the viewport a document of content wider than v is laid out at:
// as wide as the content, or as v at its least zoom where that is narrower,
// its CSS px drawn smaller so it fills v's device width.
func (v Viewport) zoomed(content float64) Viewport {
	if v.LeastZoom > 0 {
		content = min(content, v.Width/v.LeastZoom)
	}
	v.Width, v.DPR = content, v.DPR*v.Width/content
	return v
}

// photo is a picture of the document as written, by its element: a box w by h
// with margins beside it, which needs a viewport need wide to show it whole
// alone on a line.
type photo struct {
	element            int
	w, h, beside, need float64
}

// span is how wide a viewport the content needs, where the document's own is
// narrower. Content that no view scrolls to is shown whole.
type span struct {
	width float64
	whole bool
}

// zoomed is the viewport content that needs s is laid out at in v.
func (s span) zoomed(v Viewport) Viewport {
	if !v.overflown(s.width) {
		return v
	}
	if s.whole {
		v.LeastZoom = 0
	}
	return v.zoomed(s.width)
}

// fit lays the document out for at: as written; where its content overflows
// the viewport, with its wide pictures fitted to that; and where that
// overflows still, zoomed out. The width the content needs is remembered, so
// at every viewport narrower than that the document is laid out zoomed out at
// once. It measures what it laid out.
func (l *layout) fit(ctx context.Context, at Viewport) error {
	if err := l.dress(at); err != nil {
		return err
	}
	l.at = at
	for laid, again := l.spans[l.state(at)].zoomed(at), true; again; {
		if err := l.lay(ctx, laid); err != nil {
			return err
		}
		laid, again = l.settle()
	}
	return l.measure()
}

// state names what the width the content needs at a viewport depends on: what
// the document's styles read of it, and which pictures are fitted.
func (l *layout) state(at Viewport) string {
	return fmt.Sprint(l.page.ViewportState(at.Width, at.tileCSS()), " ", len(l.wide(at)))
}

// wide are the pictures too wide for the viewport at.
func (l *layout) wide(at Viewport) []photo {
	var wide []photo
	for _, p := range l.photos {
		if at.overflown(p.need) {
			wide = append(wide, p)
		}
	}
	return wide
}

// settle is the viewport the document just laid out is to be laid out at
// again, if any.
func (l *layout) settle() (Viewport, bool) {
	key := l.state(l.at)
	if _, known := l.spans[key]; known {
		return l.laid, false
	}
	e := l.reach(nil)
	need := l.overflow(e)
	if l.laid == l.at && (need.width > 0 || e.left < -overflowSlack) {
		if found := l.findPhotos(); len(found) > 0 {
			return l.overflow(l.reach(l.holders(found))).zoomed(l.at), true
		}
	}
	if need.width == 0 {
		if l.laid == l.at {
			return l.laid, false
		}
		need.width = l.laid.Width
	}
	if l.spans == nil {
		l.spans = map[string]span{}
	}
	l.spans[key] = need
	laid := need.zoomed(l.at)
	return laid, laid != l.laid
}

// overflow is what content that reaches e needs, nothing where it fits. The
// content of a page written right to left overflows to the left, where no
// view reaches it.
func (l *layout) overflow(e extent) span {
	if m, ok := l.page.ScrollMetrics(l.page.Tree().Root()); ok && m.MinScrollLeft < -overflowSlack {
		return span{width: e.right - e.left, whole: true}
	}
	if l.laid.overflown(e.right) {
		return span{width: e.right}
	}
	return span{}
}

// findPhotos measures the pictures not measured yet, for the page laid out at
// the viewport as written, and returns those found too wide for it, alone on
// a line of what holds them. Every other picture keeps its size, and a table
// column the width it takes from one: a width that follows the column's leaves
// the column none of its own. A picture as wide as what holds it is one only
// while it is too wide.
func (l *layout) findPhotos() []onerender.NodeID {
	tree := l.page.Tree()
	insets := map[onerender.NodeID]float64{onerender.NoNode: 0}
	var found []onerender.NodeID
	for f, holds := range l.content(nil) {
		if holds || f.Kind != onerender.FragBox || tree.Tag(f.Node) != "img" {
			continue
		}
		element, st := l.page.DOMNode(f.Node).Index(), tree.Style(f.Node)
		if slices.ContainsFunc(l.photos, func(p photo) bool { return p.element == element }) {
			continue
		}
		beside := l.margins(st)
		p := photo{element: element, w: f.W, h: f.H, beside: beside, need: f.W + beside + l.inset(tree.Parent(f.Node), insets)}
		wide := l.at.overflown(p.need)
		if !wide && (st.Width.HasPercent() || st.MaxWidth.HasPercent()) {
			continue
		}
		l.photos = append(l.photos, p)
		if wide {
			found = append(found, f.Node)
		}
	}
	if len(found) > 0 {
		l.spans = nil
	}
	return found
}

// holders are the elements whose width can follow that of the photos: the
// outermost around each that is as wide as its content.
func (l *layout) holders(photos []onerender.NodeID) map[onerender.NodeID]bool {
	tree := l.page.Tree()
	held := map[onerender.NodeID]bool{}
	for _, id := range photos {
		holder := id
		for n := tree.Parent(id); n != onerender.NoNode; n = tree.Parent(n) {
			if hugs(tree.Style(n)) {
				holder = n
			}
		}
		held[holder] = true
	}
	return held
}

// hugs reports whether a box may be as wide as its content.
func hugs(st *onerender.Style) bool {
	switch st.Display {
	case onerender.DisplayBlock, onerender.DisplayInline, onerender.DisplayListItem:
		return st.Float != onerender.FloatNone || st.Position == onerender.PositionAbsolute || st.Position == onerender.PositionFixed
	default:
		return true
	}
}

// fitPhotos fits the wide pictures to laid, and has every other as written; it
// reports whether that changed any.
func (l *layout) fitPhotos(laid Viewport) (bool, error) {
	if len(l.photos) == 0 {
		return false, nil
	}
	var fitting []onehtml.Edit
	for _, p := range l.wide(l.at) {
		fitting = append(fitting, p.fit(l.colours.doc.NodeAt(p.element), laid.Width)...)
	}
	fitted, _, err := l.colours.doc.Apply(fitting...)
	if err != nil {
		return false, fmt.Errorf("htmlview: fitting the document's pictures: %w", err)
	}
	doc := l.shownDocument()
	var edits []onehtml.Edit
	for _, p := range l.photos {
		is := doc.NodeAt(p.element)
		have, _ := is.Get(styleAttribute)
		want, styled := fitted.NodeAt(p.element).Get(styleAttribute)
		switch {
		case have == want:
		case styled:
			edits = append(edits, onehtml.SetAttribute(is, styleAttribute, want))
		default:
			edits = append(edits, onehtml.RemoveAttribute(is, styleAttribute))
		}
	}
	if len(edits) == 0 {
		return false, nil
	}
	if _, _, err := edited(l.page, doc, edits); err != nil {
		return false, fmt.Errorf("htmlview: fitting the document's pictures: %w", err)
	}
	return true, nil
}

// inset is how much of the viewport's width the box of id and those around
// it take from what id holds, known the insets found so far.
func (l *layout) inset(id onerender.NodeID, known map[onerender.NodeID]float64) float64 {
	if in, ok := known[id]; ok {
		return in
	}
	st := l.page.Tree().Style(id)
	in := l.margins(st) + l.inset(l.page.Tree().Parent(id), known)
	for _, side := range sides {
		in += st.BorderWidth[side] + l.edge(st.Padding[side])
	}
	known[id] = in
	return in
}

// sides are the edges that take from a line's width.
var sides = [...]onerender.Edge{onerender.EdgeLeft, onerender.EdgeRight}

func (l *layout) margins(st *onerender.Style) float64 {
	return l.edge(st.Margin[onerender.EdgeLeft]) + l.edge(st.Margin[onerender.EdgeRight])
}

// edge is an edge's length, none for a margin that takes what is left over.
func (l *layout) edge(e onerender.Length) float64 {
	if e.IsAuto() {
		return 0
	}
	return e.Resolve(l.at.Width)
}

// photoClaim is how much of a wide picture a column makes room for, in CSS
// px, as much as of a long word: its own width would crowd out the columns
// beside it, and none would let them crowd it out.
const photoClaim = wordClaim

// fit are the edits that fit img, p's element, to the line it stands on in a
// viewport width wide, in its proportions.
func (p photo) fit(img onehtml.Node, width float64) []onehtml.Edit {
	edits := []onehtml.Edit{
		style(img, "box-sizing", "border-box"),
		style(img, "width", fmt.Sprintf("%vpx", min(width, p.w))),
		style(img, "min-width", fmt.Sprintf("%vpx", photoClaim)),
		style(img, "max-width", fmt.Sprintf("calc(100%% - %vpx)", p.beside)),
	}
	if p.h > 0 {
		edits = append(edits, style(img, "height", "auto"), style(img, "aspect-ratio", fmt.Sprintf("%v / %v", p.w, p.h)))
	}
	return edits
}

func style(n onehtml.Node, property, value string) onehtml.Edit {
	return onehtml.SetStyle(n, property, value, true)
}
