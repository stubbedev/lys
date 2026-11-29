package decode

import (
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/ipred"
	"github.com/stubbedev/lys/lib/third_party/dav1d/internal/levels"
)

// edgeNode is one node of dav1d's intra edge tree (EdgeNode with EdgeBranch
// or EdgeTip), derived on the fly from the availability of the top-right
// and bottom-left neighbours instead of being read from a static tree.
type edgeNode struct {
	bl     levels.BlockLevel
	tr, lb bool
	o      ipred.EdgeFlags
	h, v   [2]ipred.EdgeFlags
	h4, v4 ipred.EdgeFlags
	split  [3]ipred.EdgeFlags
}

func newEdgeNode(bl levels.BlockLevel, topHasRight, leftHasBottom bool) edgeNode {
	var flags ipred.EdgeFlags
	if topHasRight {
		flags |= ipred.EdgeAllTopHasRight
	}
	if leftHasBottom {
		flags |= ipred.EdgeAllLeftHasBottom
	}
	n := edgeNode{bl: bl, tr: topHasRight, lb: leftHasBottom, o: flags}
	n.h[0] = flags | ipred.EdgeAllLeftHasBottom
	n.v[0] = flags | ipred.EdgeAllTopHasRight
	if bl == levels.BL8x8 {
		n.h[1] = flags & (ipred.EdgeAllLeftHasBottom | ipred.EdgeI420TopHasRight)
		n.v[1] = flags & (ipred.EdgeAllTopHasRight | ipred.EdgeI420LeftHasBottom | ipred.EdgeI422LeftHasBottom)
		n.split[0] = flags&ipred.EdgeAllTopHasRight | ipred.EdgeI422LeftHasBottom
		n.split[1] = flags | ipred.EdgeI444TopHasRight
		n.split[2] = flags & (ipred.EdgeI420TopHasRight | ipred.EdgeI420LeftHasBottom | ipred.EdgeI422LeftHasBottom)
		return n
	}
	n.h[1] = flags & ipred.EdgeAllLeftHasBottom
	n.v[1] = flags & ipred.EdgeAllTopHasRight
	n.h4 = ipred.EdgeAllLeftHasBottom
	n.v4 = ipred.EdgeAllTopHasRight
	if bl == levels.BL16x16 {
		n.h4 |= flags & ipred.EdgeI420TopHasRight
		n.v4 |= flags & (ipred.EdgeI420LeftHasBottom | ipred.EdgeI422LeftHasBottom)
	}
	return n
}

// child is INTRA_EDGE_SPLIT(node, i).
func (n *edgeNode) child(i int) edgeNode {
	return newEdgeNode(n.bl+1, !(i == 3 || (i == 1 && !n.tr)), i == 0 || (i == 2 && n.lb))
}

func rootEdgeNode(bl levels.BlockLevel) edgeNode { return newEdgeNode(bl, true, false) }
