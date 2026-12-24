package app

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// WindowRoot is root as every window hosts it, for a harness that draws
// a tree headless the way a window draws it.
func WindowRoot(root widget.Widget) widget.Widget { return windowRoot(root) }

// windowRoot is root as a window hosts it. The tree styles as its own
// root: the host node and the morph above it are layout plumbing, never a
// style ancestor.
func windowRoot(root widget.Widget) *rootHost {
	widget.SetStyleRoot(root)
	r := &rootHost{root: root}
	r.SetInkBounds(render.Insets{})
	r.SetPaintsOnlyChildren(true)
	return r
}

// rootHost holds a window's tree and passes everything through to it:
// measure, arrange, hit test, damage and scroll moves. It is a node in
// the parent chain, so the root's invalidations climb through it to the
// window's caches, which a parentless root would cut off. A nil root
// passes through as an empty widget.
type rootHost struct {
	widget.Base
	root widget.Widget
	kids [1]widget.Widget
}

// Children exposes the root, so tree walks (damage collection, focus
// traversal) see the real tree.
func (h *rootHost) Children() []widget.Widget {
	if h.root == nil {
		return nil
	}
	h.kids[0] = h.root
	return h.kids[:]
}

// AppendChildren appends Children onto buf, the buffered tree walks'
// form.
func (h *rootHost) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, h.Children()...)
}

// Measure implements widget.Widget.
func (h *rootHost) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if h.root == nil {
		return widget.Sizes{}
	}
	return h.root.Measure(axis, forSize)
}

// Arrange implements widget.Widget, parenting the root before arranging
// it: what its arrangement starts (a spinner's rotation) finds the
// window's clock.
func (h *rootHost) Arrange(r render.Rect) {
	h.ArrangeSelf(r)
	if h.root == nil {
		return
	}
	widget.SetParents(h, h.root)
	widget.ArrangeOwn(h.root, r)
}

// HitTest implements widget.Widget: input lands on the tree's widgets,
// never on their host.
func (h *rootHost) HitTest(p widget.Point) widget.Widget {
	if h.root == nil {
		return nil
	}
	return h.root.HitTest(p)
}

// Paint implements widget.Widget.
func (h *rootHost) Paint(cv *render.Canvas) {
	if h.root != nil {
		widget.PaintChild(cv, h.root)
	}
}
