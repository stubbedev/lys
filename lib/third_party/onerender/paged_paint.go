package onerender

import "errors"

// ErrNoSuchPage is returned by [PagedDocument.PaintPage] for a page index
// outside the document.
var ErrNoSuchPage = errors.New("onerender: no such page")

// PaintPage paints page i of the paginated document into l, which it clears
// first. The list is in the page's own coordinates (origin at the page box's
// top-left corner, margins included), CSS px, and covers the page box's
// background, the background the root element or body propagates to the
// canvas, the margin boxes and the page's share of the content, in that
// order (CSS Paged Media 3 section 3.3, CSS Backgrounds 3 section 2.11.2).
// It returns an error when i is out of range or a list limit stops the
// painting (the list then holds what fit and is valid). Blank pages paint
// only their own and the margin boxes' backgrounds and text.
func (d *PagedDocument) PaintPage(l *DisplayList, i int, opts PaintOptions) error {
	l.Clear()
	if d == nil || d.p == nil || i < 0 || i >= len(d.Pages) {
		return ErrNoSuchPage
	}
	p := d.p
	pb := d.Pages[i]
	// Print media shows no scrollbars.
	defer func(m ScrollbarMode) { p.opts.Scrollbars = m }(p.opts.Scrollbars)
	p.opts.Scrollbars = ScrollbarsHidden
	if p.root == nil || p.root.Box == nil || p.root.Box.Style.Display == DisplayNone {
		// A document whose root generates no box prints blank pages.
		return nil
	}
	// The page's paint pool keeps the working memory from one page to the
	// next, so painting a long document does not allocate it per page.
	if p.ppool == nil {
		p.ppool = &paintPool{}
	}
	q := &painter{p: p, l: l, dpr: p.opts.DevicePixelRatio, tags: opts.Tags, sel: opts.Selection, pool: p.ppool}
	if q.dpr <= 0 {
		q.dpr = 1
	}
	q.pool.begin(q, p.tree.Len()+1)
	q.facts = p.factsOf()
	q.vpW, q.vpH = pb.Size[0], pb.Size[1]
	q.pageRoot = pb.Content
	q.pageBox = pb
	turned := false
	if pb.Rotation == 90 || pb.Rotation == 270 {
		// The page is drawn upright and the sheet turned: a quarter turn about
		// the page box's corner, then moved back onto the sheet.
		m := Matrix{0, 1, -1, 0, pb.Size[1], 0}
		if pb.Rotation == 270 {
			m = Matrix{0, -1, 1, 0, 0, pb.Size[0]}
		}
		turned = l.PushTransform(q.uid(NoNode, partClip, 1<<24+i), m) == nil
	}
	box := Rect{0, 0, pb.Size[0], pb.Size[1]}
	// visibility on the page context hides its own background and border,
	// not the content (CSS Paged Media 3 section 3.3).
	hidden := false
	if v, ok := lastDecl(pb.style.decls, "visibility"); ok {
		v = asciiLower(trimSpace(v))
		hidden = v == "hidden" || v == "collapse"
	}
	if pb.Background.A > 0 && !hidden {
		l.SetNode(NoNode)
		l.FillRect(q.uid(NoNode, partBackdrop, i), box, SolidPaint(pb.Background))
	}
	if !pb.Blank {
		// The canvas is the page box inside its margins: the root element's
		// background reaches under the border and padding but not into the
		// margins (CSS Paged Media 3 section 3.3; observed in browsers).
		q.paintCanvasIn(Rect{pb.Margin[3], pb.Margin[0], pb.Size[0] - pb.Margin[1] - pb.Margin[3], pb.Size[1] - pb.Margin[0] - pb.Margin[2]})
	}
	if pb.BorderColor.A > 0 && !hidden {
		// The border sits inside the margin edge.
		bx, by := pb.Margin[3], pb.Margin[0]
		bw, bh := pb.Size[0]-pb.Margin[3]-pb.Margin[1], pb.Size[1]-pb.Margin[0]-pb.Margin[2]
		b := pb.Border
		var sides [4]BorderSide
		for k := range sides {
			st := pb.BorderStyle[k]
			if st == BorderNone {
				st = BorderSolid
			}
			sides[k] = BorderSide{Style: st, Width: b[k], Color: pb.BorderColor}
		}
		l.SetNode(NoNode)
		l.DrawBorder(q.uid(NoNode, partBorder, 0), Rect{bx, by, bw, bh}, Radii{}, sides)
	}
	if pb.Outline > 0 && !hidden {
		// The outline sits outside the border edge, pushed out by the offset
		// (CSS UI 4 section 3.1).
		o := pb.Outline
		bx, by := pb.Margin[3]-pb.OutlineOffset-o, pb.Margin[0]-pb.OutlineOffset-o
		bw := pb.Size[0] - pb.Margin[3] - pb.Margin[1] + 2*(pb.OutlineOffset+o)
		bh := pb.Size[1] - pb.Margin[0] - pb.Margin[2] + 2*(pb.OutlineOffset+o)
		side := BorderSide{Style: pb.OutlineStyle, Width: o, Color: pb.OutlineColor}
		l.SetNode(NoNode)
		l.DrawBorder(q.uid(NoNode, partBorder, 1), Rect{bx, by, bw, bh}, Radii{}, [4]BorderSide{side, side, side, side})
	}
	for k := range pb.MarginBoxes {
		mb := &pb.MarginBoxes[k]
		if mb.Background.A > 0 && mb.Rect.W > 0 && mb.Rect.H > 0 {
			l.SetNode(NoNode)
			l.FillRect(q.uid(NoNode, partBackground, k), mb.Rect, SolidPaint(mb.Background))
		}
		if mb.Content != nil && mb.Content.Box != nil {
			q.pageRoot = nil
			q.paintContext(mb.Content, mb.Rect.X, mb.Rect.Y, nil)
			q.settle()
		}
	}
	q.pageRoot = pb.Content
	if pb.Content != nil && pb.Content.Box != nil {
		// The content is clipped to the page area, as in print, on the device
		// pixel grid like every other clip.
		l.PushClipRect(q.uid(NoNode, partClip, i), q.snapRect(pb.Area.X, pb.Area.Y, pb.Area.W, pb.Area.H))
		q.paintContext(pb.Content, pb.Area.X, pb.Area.Y, nil)
		q.settle()
		l.PopClip()
	}
	if turned {
		l.PopTransform()
	}
	return l.settleErr()
}

// settle closes the scopes a painted context left open.
func (q *painter) settle() {
	for len(q.open) > 0 {
		q.popOpen()
	}
}
