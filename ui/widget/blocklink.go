package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// linkAnchor is a link in the text that a popover hangs from: all of it where it
// stands in one line, and otherwise its part in the first.
type linkAnchor struct {
	*textAnchor
	to richtext.Pos
}

// Bounds implements Boundser.
func (a linkAnchor) Bounds() render.Rect {
	r := a.textAnchor.Bounds()
	row := a.e.places[a.to.Block].row
	if row == nil {
		return r
	}
	x, top, _ := row.body.caretAt(a.to.Offset)
	if top != r.Y {
		b := row.Bounds()
		x = b.X + b.W
	}
	return render.Rect{X: min(r.X, x), Y: r.Y, W: max(r.X-x, x-r.X), H: r.H}
}

// linkAround is the link p is in, and where it is.
func (e *BlockEditor) linkAround(p richtext.Pos) (l richtext.Link, over linkAnchor, ok bool) {
	l, from, to, ok := e.doc.LinkAt(p)
	if !ok {
		return l, over, false
	}
	at, ok := e.anchorAt(from)
	return l, linkAnchor{textAnchor: at, to: to}, ok
}

// LinkAtCaret is the link the caret is in, and where it is.
func (e *BlockEditor) LinkAtCaret() (richtext.Link, Boundser, bool) {
	l, over, ok := e.linkAround(e.caret)
	return l, over, ok
}

// besideLink tells which link the pointer at p is on.
func (e *BlockEditor) besideLink(p Point) {
	if e.OnLinkHovered == nil {
		return
	}
	at := e.posAt(p)
	l, over, ok := e.linkAround(at)
	within := at.Offset > 0 && ok && over.at.Before(at) && at.Before(over.to)
	if !ok || !within && !over.Bounds().Contains(p.X, p.Y) {
		e.leaveLink()
		return
	}
	if e.hoveredLink != nil && e.hoveredLink.at == over.at && e.hoveredLink.to == over.to {
		return
	}
	e.hoveredLink = &over
	e.OnLinkHovered(l, over)
}

// leaveLink tells that the pointer is on no link.
func (e *BlockEditor) leaveLink() {
	if e.hoveredLink == nil {
		return
	}
	e.hoveredLink = nil
	e.OnLinkHovered(richtext.Link{}, nil)
}
