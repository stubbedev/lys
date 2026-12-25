package widget

import (
	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/render"
)

// arrangement is what a container last placed its children for, by which
// its Arrange returns at once when nothing it reads changed: the same
// rect under the same styles and theme, and no mark that its own layout
// went stale (node.arrangeStale); what is owed below it is arranged in
// the place it has (arrangeBelow). A container's Arrange opens
// with holds and brackets the rest with begin and end.
//
// It holds for as long as every change of state an Arrange below it
// reads marks the layout: InvalidateLayout for what the widget measures,
// Rearrange for what its Arrange alone reads. Invalidate marks neither.
type arrangement struct {
	rect  render.Rect
	style uint64
	theme uint64
	// volatile: a widget in the subtree places itself by what lies
	// outside it, which follows from none of the rest.
	volatile bool
}

func arrangementIn(r render.Rect) arrangement {
	return arrangement{rect: r, style: styleGen.Load(), theme: themeGen.Load()}
}

// holds reports whether w, the container a is of, stands arranged for r:
// its Arrange then owes nothing but the ink the container carries up,
// which holds hands on, a parent arranging anew having dropped it.
func (a *arrangement) holds(w Widget, r render.Rect) bool {
	n := nodeOf(w)
	n.settleMeasures()
	if n.arrangeStale || n.arranges == 0 || *a != arrangementIn(r) {
		return false
	}
	if n.culled {
		n.culled = false
		n.scratch().culled--
	}
	switch {
	case n.subArrange:
		if !a.placesBelow(w, n) {
			return false
		}
	case debug.Enabled && !verifyHeld(w, n, r):
		return false
	}
	n.bubbleInk()
	return true
}

// placesBelow arranges what is owed below w, whose own arrangement holds,
// and keeps what the new arrangements hold it to. It reports whether the
// arrangement holds still: an arrange below may have moved it, a caret
// scrolled into view.
func (a *arrangement) placesBelow(w Widget, n *node) bool {
	t := n.scratch()
	volatility := t.volatility
	if !n.arrangeBelow(w) {
		return false
	}
	a.volatile = a.volatile || t.volatility != volatility
	return !n.arrangeStale
}

// movesWhole reports whether everything placed for a stands where it
// would under any rect of the same size, moved with it.
func (a *arrangement) movesWhole() bool {
	return !a.volatile && a.style == styleGen.Load() && a.theme == themeGen.Load()
}

// begin records that n is placing its children for r.
func (a *arrangement) begin(n *node, r render.Rect) arranging {
	n.arrangeStale, n.subArrange = false, false
	*a = arrangementIn(r)
	t := n.scratch()
	return arranging{of: a, tree: t, volatility: t.volatility}
}

// arranging is a container's Arrange under way.
type arranging struct {
	of         *arrangement
	tree       *treeState
	volatility uint64
}

// end records what the children placed since begin hold the arrangement
// to.
func (p arranging) end() {
	p.of.volatile = p.tree.volatility != p.volatility
}
