package widget

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

type expandSetting uint8

const (
	expandInherit expandSetting = iota
	expandOn
	expandOff
)

type layoutProps struct {
	hexpand, vexpand expandSetting
	halign, valign   Align
	margin           render.Insets
	// request is the size request, a floor on each axis; 0 leaves the
	// axis to the widget.
	request Size
	// maximum caps each axis's border box; 0 leaves the axis unbounded.
	maximum          Size
	expandValid      bool
	expandH, expandV bool
}

// SetHExpand says whether the widget wants extra horizontal space,
// GTK's hexpand: a row Box gives it a share of its leftover width.
// Unset, a widget wants it when a visible child does.
func (n *node) SetHExpand(on bool) { n.setExpand(&n.layout.hexpand, on) }

// SetVExpand is SetHExpand for vertical space.
func (n *node) SetVExpand(on bool) { n.setExpand(&n.layout.vexpand, on) }

func (n *node) setExpand(s *expandSetting, on bool) {
	want := expandOff
	if on {
		want = expandOn
	}
	if *s == want {
		return
	}
	*s = want
	n.placeChanged()
}

// SetHAlign places the widget horizontally inside the space its parent
// gives it, GTK's halign: AlignFill (the default) stretches it, the
// others keep its natural width at the start, center or end.
func (n *node) SetHAlign(a Align) {
	if n.layout.halign != a {
		n.layout.halign = a
		n.placeChanged()
	}
}

// SetVAlign is SetHAlign for the vertical axis.
func (n *node) SetVAlign(a Align) {
	if n.layout.valign != a {
		n.layout.valign = a
		n.placeChanged()
	}
}

// SetMargin sets the space kept clear around the widget inside its
// parent's allocation, GTK's margin-*. It adds to a stylesheet margin.
func (n *node) SetMargin(m render.Insets) {
	if n.layout.margin != m {
		n.layout.margin = m
		n.placeChanged()
	}
}

// SetSizeRequest sets the widget's minimum size, GTK's
// set_size_request: a container never measures it smaller than w x h
// (its border box: padding and border inside, margin outside). A zero
// axis leaves that axis to the widget; negative values are zero.
func (n *node) SetSizeRequest(w, h int) {
	req := Size{W: max(w, 0), H: max(h, 0)}
	if n.layout.request != req {
		n.layout.request = req
		n.placeChanged()
	}
}

// SizeRequest returns the size request (zero axes unset).
func (n *node) SizeRequest() Size { return n.layout.request }

// SetMaximumSize caps the widget's size, the typed max-width and
// max-height: a container never measures it larger than w x h (its
// border box) and holds a wider slot to it by its alignment, fill
// reading as start. What the content paints past the cap is clipped.
// A zero axis is unbounded; negative values are zero. The size
// request wins where the two cross, so equal values pin an exact size.
func (n *node) SetMaximumSize(w, h int) {
	limit := Size{W: max(w, 0), H: max(h, 0)}
	if n.layout.maximum != limit {
		n.layout.maximum = limit
		n.placeChanged()
	}
}

// MaximumSize returns the size cap (zero axes unbounded).
func (n *node) MaximumSize() Size { return n.layout.maximum }

// capped is the maximum with an unbounded axis indefinite and the size
// request raising a cap below it.
func (l *layoutProps) capped() Size {
	axis := func(limit, req int) int {
		if limit == 0 {
			return indefinite
		}
		return max(limit, req)
	}
	return Size{W: axis(l.maximum.W, l.request.W), H: axis(l.maximum.H, l.request.H)}
}

// HAlign returns the horizontal placement.
func (n *node) HAlign() Align { return n.layout.halign }

// VAlign returns the vertical placement.
func (n *node) VAlign() Align { return n.layout.valign }

// Margin returns the programmatic margin.
func (n *node) Margin() render.Insets { return n.layout.margin }

func (n *node) layoutNode() *node { return n }

type layoutCarrier interface{ layoutNode() *node }

func layoutOf(w Widget) *layoutProps {
	if c, ok := w.(layoutCarrier); ok {
		return &c.layoutNode().layout
	}
	return nil
}

// WantsExpand reports whether w wants extra space on axis: its own
// setting when set, else whether any visible child wants it, GTK's
// computed expand. The result is cached until the subtree's layout
// changes.
func WantsExpand(w Widget, axis Axis) bool {
	l := layoutOf(w)
	if l == nil {
		return false
	}
	if n := nodeOf(w); n != nil {
		n.settleMeasures()
	}
	if !l.expandValid {
		withKidStack(func(s *kidStack) { settleExpand(s, w, l) })
	}
	return l.expands(axis)
}

func (l *layoutProps) expands(axis Axis) bool {
	if axis == Row {
		return l.expandH
	}
	return l.expandV
}

// settleExpand computes w's expand along both axes into l, w's layout,
// walking its children through s, the buffers of one walk.
func settleExpand(s *kidStack, w Widget, l *layoutProps) {
	l.expandH = computeExpand(s, w, l.hexpand, Row)
	l.expandV = computeExpand(s, w, l.vexpand, Column)
	l.expandValid = true
}

func computeExpand(s *kidStack, w Widget, set expandSetting, axis Axis) bool {
	switch set {
	case expandOn:
		return true
	case expandOff:
		return false
	}
	wants := false
	s.each(func(kids []Widget) []Widget { return appendKids(w, kids) }, func(c Widget) {
		if wants || heldBack(c) || !ownVisible(c) {
			return
		}
		l := layoutOf(c)
		if l == nil {
			return
		}
		if n := nodeOf(c); n != nil {
			n.settleMeasures()
		}
		if !l.expandValid {
			settleExpand(s, c, l)
		}
		wants = l.expands(axis)
	})
	return wants
}

func (l *layoutProps) dropExpand() { l.expandValid = false }

func layoutMarginOf(w Widget) render.Insets {
	if l := layoutOf(w); l != nil {
		return l.margin
	}
	return render.Insets{}
}

// measureWithMargin measures a container's child as a flow participant
// along axis at forSize, its margin-box extent across: its margin box,
// CSS sizing included, and nothing for a hidden child, or an absolutely
// or fixed positioned one, which leaves the flow (csspos.go). A plain measure
// knows no containing block, so percentage sizes read as auto.
func measureWithMargin(w Widget, axis Axis, forSize int) Sizes {
	if !ownVisible(w) || outOfFlow(w) {
		return Sizes{}
	}
	return measureOuter(w, axis, forSize, indefiniteSize)
}

// MeasureAsChild measures w as a container measures its child: its
// size request, programmatic margin and CSS sizes apply. A host that
// owns a tree's top (a popover around its content) measures through it
// so the top's own size request counts, as GTK honors a popover's.
func MeasureAsChild(w Widget, axis Axis, forSize int) Sizes {
	return measureWithMargin(w, axis, forSize)
}

// SizeWithinAsChild is SizeWithin for w measured as a child: a host
// sizing a tree's top by MeasureAsChild.
func SizeWithinAsChild(w Widget, avail Size) Size {
	return sizeWithin(func(axis Axis, forSize int) Sizes { return MeasureAsChild(w, axis, forSize) }, avail)
}

// ArrangeAsChild arranges w in r as a container arranges its child:
// inside its margin, held to its CSS bounds. MeasureAsChild's pair.
func ArrangeAsChild(w Widget, r render.Rect) { arrangeChild(w, r) }

// measureMargin is the widget's own Measure inside its programmatic
// margin, held to its size request and maximum, with no CSS sizing
// around it. forSize is the margin-box extent across.
func measureMargin(w Widget, axis Axis, forSize int) Sizes {
	l := layoutOf(w)
	if l == nil || (l.margin.Zero() && l.request == (Size{}) && l.maximum == (Size{})) {
		return measureOwn(w, axis, forSize)
	}
	along, across := insetsAlong(l.margin, axis), insetsAlong(l.margin, otherAxis(axis))
	hi := l.capped()
	if forSize != Unknown {
		forSize = min(max(0, forSize-across), hi.Along(otherAxis(axis)))
	}
	return l.hold(axis, measureOwn(w, axis, forSize)).grow(along)
}

// hold is a request along axis held to the maximum and the size request.
func (l *layoutProps) hold(axis Axis, s Sizes) Sizes {
	if limit := l.capped().Along(axis); finite(limit) {
		s = Sizes{Min: min(s.Min, limit), Nat: min(s.Nat, limit)}
	}
	return s.atLeast(l.request.Along(axis))
}

// measureOwn is w's own Measure, charging what it shapes to w.
func measureOwn(w Widget, axis Axis, forSize int) Sizes {
	n := nodeOf(w)
	if n == nil {
		return w.Measure(axis, forSize)
	}
	prev := n.shapeAs()
	s := w.Measure(axis, forSize)
	n.shapedAs(prev)
	return s
}

// parentBlock is the containing block w's percentages resolve against
// at arrange: its parent's content box, indefinite without a parent.
func parentBlock(w Widget) Size {
	p := parentOf(w)
	if p == nil {
		return indefiniteSize
	}
	box := contentBoxOf(p)
	return Size{W: box.W, H: box.H}
}

// insetsAlong is m's total along axis.
func insetsAlong(m render.Insets, axis Axis) int {
	if axis == Row {
		return m.Left + m.Right
	}
	return m.Top + m.Bottom
}

// arrangeGone takes a hidden child out of the layout, once, until it
// shows: one laid out before is arranged empty, its subtree with it,
// giving up the rects it held; one never laid out only links its
// subtree to its containers, which a focus grab or a host lookup made
// before its first layout follows, its widgets neither styled nor
// arranged until it shows.
func arrangeGone(w Widget) {
	n := nodeOf(w)
	if n != nil && n.gone {
		return
	}
	if n != nil && n.unlaid() {
		n.gone = true
		LinkBelow(w)
		return
	}
	ArrangeOwn(w, render.Rect{})
	if n != nil {
		n.gone = true
	}
}

// LinkBelow records each widget of w's subtree as its container's
// child, as laying it out would. A part built whole links before any of
// it is measured, so a measure reaching across it (a size group's
// peers, an item column's) styles each widget once, under its
// ancestors, instead of once alone and again when its container links
// it.
func LinkBelow(w Widget) { withKidStack(func(s *kidStack) { linkBelow(s, w) }) }

func linkBelow(s *kidStack, w Widget) {
	s.each(func(kids []Widget) []Widget { return appendKids(w, kids) }, func(k Widget) {
		setParents(w, k)
		linkBelow(s, k)
	})
}

// arrangeChild arranges a container's child inside r with its margin
// and alignment: the margin shrinks r, and a non-fill alignment keeps
// the child's natural size, never more than r, at the start, center or
// end of what is left. CSS applies around it: an out-of-flow child is
// placed against its containing block from r's corner (its static
// position), a sized one holds r to its sizes against the parent's
// content box, and a relative or sticky one shifts by its offsets. A
// hidden child leaves the layout as arrangeGone takes it out.
func arrangeChild(w Widget, r render.Rect) {
	if !ownVisible(w) {
		arrangeGone(w)
		return
	}
	n := nodeOf(w)
	var v *style.Values
	if n != nil {
		v = n.style(w)
		if v.Layout.Position.OutOfFlow() && v.Has(style.PropPosition) {
			placeOutOfFlow(w, v, Point{X: r.X, Y: r.Y}, ownContainingBlock(w, v))
			return
		}
	}
	l := layoutOf(w)
	h, va := AlignFill, AlignFill
	if l != nil {
		h, va = l.halign, l.valign
	}
	if v != nil && cssSized(v) {
		r = holdSlot(w, v, r, parentBlock(w), h, va)
	}
	if l == nil || (l.margin.Zero() && l.maximum == (Size{}) && l.halign == AlignFill && l.valign == AlignFill) {
		arrangeAt(w, v, r)
		return
	}
	r = l.margin.Shrink(r)
	if l.maximum != (Size{}) {
		r = fitSlot(r, Size{}, l.capped(), h, va)
	}
	if h != AlignFill || va != AlignFill {
		cb, mw, mh := parentBlock(w), insetsAlong(l.margin, Row), insetsAlong(l.margin, Column)
		nat := Size{W: r.W, H: r.H}
		if h != AlignFill {
			nat.W = min(measureOuter(w, Row, Unknown, cb).Nat-mw, r.W)
		}
		if va != AlignFill {
			nat.H = min(measureOuter(w, Column, nat.W+mw, cb).Nat-mh, r.H)
		}
		if h == AlignBaseline {
			h = AlignStart
		}
		if va == AlignBaseline {
			va = AlignStart
		}
		r = alignRect(r, nat, h, va)
	}
	arrangeAt(w, v, r)
}
