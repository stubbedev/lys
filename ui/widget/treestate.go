package widget

import (
	"sync"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/style"
)

type treeState struct {
	shift       shiftState
	shiftBroken bool
	unculled    bool
	culled      int
	// unculling counts the culled subtrees being arranged: their
	// widgets' bounds are those of a cull that left them off the view,
	// never painted there, so a move owes none of the old rects.
	unculling int
	// reading is set while a bounds read places a culled subtree: the
	// scroll that culled it marked its move for assistive technology.
	reading bool
	// verifying is set while a lysdebug build arranges in full what an
	// arrangement holds, to compare the two (verifyHeld).
	verifying  bool
	volatility uint64
	// lazy is the pass of the Scroll laying its content out, which lazy
	// columns hold their children back past (lazy.go).
	lazy *lazyPass

	boxShares   depthStack[int]
	boxReqs     depthStack[Sizes]
	boxExpands  depthStack[bool]
	boxFlows    depthStack[flow]
	boxArranged depthStack[int]
	cssItems    depthStack[cssItem]
	flexLines   depthStack[flexLine]
	gridTracks  depthStack[gridTrack]
	gridCells   depthStack[uint64]
	gridCursors depthStack[int]
	order       []int
	// regionKids is InputRegionOf's walk, the tree's every frame.
	regionKids []Widget

	layers  []style.Layer
	matches map[matchKey]*matchClass
	// settledGen is the style generation settleStyles last restyled
	// the tree under; settling is set while it does, when the restyle of
	// a node behind the generation needs not mark the subtree it changes
	// inheritance for, which is behind too and restyled next anyway.
	settledGen uint64
	settling   bool
	// varsSeen is the variable generation the tree last restyled for,
	// and refreshing is set while settleVars restyles it.
	varsSeen   uint64
	refreshing bool
	root       *node
	work       *styleWork
	styleBusy  bool
	styling    int
	pinnedGen  uint64
	// paints counts the paints of an inspected tree's widgets, nil while
	// none looks (Inspection).
	paints paintCounts
}

type styleWork struct {
	scratch style.Scratch
	self    styleTargeter
	next    style.Values
	pseudo  [len(pseudoNames)]style.Values
}

var styleWorks = sync.Pool{New: func() any { return new(styleWork) }}

type shiftState struct {
	shifted, culling bool
	cull             render.Rect
}

func (t *treeState) pinStyleGen() {
	if t.styling == 0 {
		t.pinnedGen = styleGen.Load()
	}
	t.styling++
}

func (t *treeState) unpinStyleGen() { t.styling-- }

func (t *treeState) styleGenNow() uint64 {
	if t.styling > 0 {
		return t.pinnedGen
	}
	return styleGen.Load()
}

func (n *node) scratch() *treeState {
	if t := n.knownTree(); t != nil {
		return t
	}
	root := n
	for p := parentNodeOf(root); p != nil; p = parentNodeOf(p) {
		root = p
	}
	root.tree = &treeState{root: root, varsSeen: varGen.Load()}
	return n.knownTree()
}

func (t *treeState) styleWork() *styleWork {
	if t.work == nil {
		t.work, _ = styleWorks.Get().(*styleWork)
	}
	return t.work
}

func (t *treeState) endCompute() {
	t.styleBusy = false
	if t.root != nil && t.root.parent == nil && t.root.bounds.Empty() {
		t.releaseWork()
	}
}

func (t *treeState) releaseWork() {
	if t.work != nil {
		styleWorks.Put(t.work)
		t.work = nil
	}
}

func (n *node) culls() bool {
	t := n.knownTree()
	return t == nil || !t.unculled
}

func (n *node) knownTree() *treeState {
	if n.tree != nil {
		return n.tree
	}
	p := parentNodeOf(n)
	if p == nil {
		return nil
	}
	n.tree = p.knownTree()
	return n.tree
}

func (n *node) leaveTree() {
	old := n.tree
	if old == nil {
		return
	}
	n.dropLags(old)
	n.tree = nil
	if old.root == n && !old.styleBusy {
		old.releaseWork()
	}
	if n.culled {
		n.culled = false
		old.culled--
	}
	if n.self == nil {
		return
	}
	withKidStack(func(s *kidStack) { leaveTreeBelow(s, n.self, old) })
}

func leaveTreeBelow(s *kidStack, w Widget, old *treeState) {
	s.each(func(kids []Widget) []Widget { return appendStyleKids(w, kids) }, func(k Widget) {
		kn := nodeOf(k)
		if kn == nil || kn.tree != old {
			return
		}
		kn.dropLags(old)
		kn.tree = nil
		if kn.culled {
			kn.culled = false
			old.culled--
		}
		leaveTreeBelow(s, k, old)
	})
}

var kidStacks = sync.Pool{New: func() any { return new(kidStack) }}

func withKidStack(walk func(s *kidStack)) {
	s, _ := kidStacks.Get().(*kidStack)
	defer kidStacks.Put(s)
	walk(s)
}

// settleStyles restyles the whole tree, once per style generation,
// before any of it answers a measure from its cache: a stylesheet or
// environment change then relayouts and repaints only what the restyle
// changed (restyle's diff invalidates it), instead of every widget by
// stamp. A hidden subtree waits, as a lazy column's child not laid out
// yet does: its nodes keep their stale stamps, and measure and paint
// anew once shown.
func (t *treeState) settleStyles() {
	gen := styleGen.Load()
	if t.settledGen == gen || t.root == nil || t.root.self == nil || t.styling > 0 {
		return
	}
	t.settledGen, t.settling, t.varsSeen = gen, true, varGen.Load()
	withKidStack(func(s *kidStack) { settleBelow(s, t.root.self, gen) })
	t.settling = false
}

func settleBelow(s *kidStack, w Widget, gen uint64) {
	n := nodeOf(w)
	if n != nil {
		if n.hidden {
			return
		}
		n.style(w)
		if n.csGen == gen {
			n.styleDmg = gen
		}
	}
	b, lazy := w.(*Box)
	lazy = lazy && b.holdsBack()
	s.each(func(kids []Widget) []Widget { return appendStyleKids(w, kids) }, func(k Widget) {
		if lazy && !b.laidOut(k) {
			return
		}
		settleBelow(s, k, gen)
	})
}
