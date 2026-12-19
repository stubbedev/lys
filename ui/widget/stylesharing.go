package widget

import (
	"slices"

	"github.com/stubbedev/lys/ui/internal/style"
)

// matchClass stands for the nodes that match the same rules: equal
// facts (element, id, classes, state, role, text, inline style), equal
// revalidated rules (style.Revalidate) and, recursively, a parent of
// the same class. Nodes of one class under the same parent style, the
// same stylesheets and the same environment compute the same style, so
// the first one's is kept for the rest, as a browser's style sharing
// hands one row's style to its identical siblings and cousins.
type matchClass struct {
	key matchKey
	// own marks a class no other node joins: one whose facts the key
	// cannot hold (data attributes, attached stylesheets), which it
	// keeps itself. It keeps no style.
	own *ownFacts
	// kept is the style the class last computed and the inputs beside
	// the match it computed under.
	kept      *style.Values
	keptReads style.VarBloom
	keptUnder sharedInputs
}

// sharedInputs is what a style computes from besides the matched rules.
// The installed stylesheets are gen and vars: a load, an install or a
// removal bumps one. The sheets attached in a node's chain are its
// class's: a node holding sheets has an own class, under which the
// classes of its subtree key. A sheet attached or released elsewhere
// rebuilds the cascade and changes neither, so styles kept in every
// tree outlive it.
type sharedInputs struct {
	parent *style.Values
	env    style.Env
	gen    uint64
	vars   uint64
}

// matchKey is a matchClass's identity. Its state is the node's state
// bits some selector reads on a node of its facts: a bit none reads
// there changes neither its match nor its descendants'.
type matchKey struct {
	parent *matchClass
	// root is the style root itself, which the environment and :root
	// read; nil below it.
	root       *node
	element    string
	id         string
	role       string
	classes    *classSet
	state      style.State
	hasText    bool
	inline     *style.Block
	inlinePrio int
	reval      style.Revalidation
}

// ownFacts are the facts of an own class's node: while they hold, its
// restyles keep the class, so its subtree's classes stay valid.
type ownFacts struct {
	attrs  []style.Attr
	sheets []*Stylesheet
}

// maxMatchClasses bounds one tree's table of classes; a full table
// starts over.
const maxMatchClasses = 4096

// sharingOff reports a cascade whose matches read what a matchKey does
// not hold: :has() reads descendants and counters chain siblings'
// styles.
func (s *sensitivity) sharingOff() bool {
	return s.has || s.counters
}

// queriesUnder reports whether container queries or units of the
// cascade c read the size of pn, the style parent, which a matchKey
// does not hold either: nothing under a query container shares.
func queriesUnder(c *cascade, pn *node) bool {
	v := pn.settled
	return c.sens.containers && v.Has(style.PropContainerType) && v.ContainerType != style.ContainerNormal
}

// matchClassOf returns n's class for a compute against layers, which
// work.self points at n; nil when n shares with nothing nor lets its
// subtree share. pn is n's style parent, nil at the style root, and
// parent its current class; prev is the class n's last restyle found.
func (t *treeState) matchClassOf(c *cascade, n, pn *node, parent *matchClass, work *styleWork, layers []style.Layer, prev *matchClass) *matchClass {
	if c.sens.sharingOff() {
		return nil
	}
	if pn != nil && !sharesUnder(c, pn, parent) {
		return nil
	}
	var tgt style.Target
	work.self.StyleTarget(&tgt)
	rv, ok := work.scratch.Revalidate(layers, &work.self)
	if !ok {
		return &matchClass{own: &ownFacts{}}
	}
	k := matchKey{
		element: tgt.Element, id: tgt.ID, role: tgt.Role, classes: n.classes,
		state: c.sens.stateHolders.Of(tgt.State, tgt.Element, tgt.ID, tgt.Classes), hasText: tgt.HasText, inline: tgt.Inline, inlinePrio: tgt.InlinePriority,
		reval: rv,
	}
	if pn != nil {
		k.parent = parent
	} else {
		k.root = n
	}
	if len(tgt.Attrs) > 0 || len(n.sheetsOf()) > 0 {
		return ownClassOf(prev, k, tgt.Attrs, n.sheetsOf())
	}
	return t.classOf(k)
}

func sharesUnder(c *cascade, pn *node, parent *matchClass) bool {
	return parent != nil && pn.settled != nil && !pn.animatesStyle() && !queriesUnder(c, pn)
}

func (t *treeState) classOf(k matchKey) *matchClass {
	if mc := t.matches[k]; mc != nil {
		return mc
	}
	if t.matches == nil || len(t.matches) >= maxMatchClasses {
		t.matches = make(map[matchKey]*matchClass, len(t.matches))
	}
	mc := &matchClass{key: k}
	t.matches[k] = mc
	return mc
}

// ownClassOf is the own class of a node with key k, data attributes
// attrs and attached sheets: prev while it holds those facts, else a
// new one.
func ownClassOf(prev *matchClass, k matchKey, attrs []style.Attr, sheets []*Stylesheet) *matchClass {
	if prev != nil && prev.own != nil && prev.key == k && slices.Equal(prev.own.attrs, attrs) && slices.Equal(prev.own.sheets, sheets) {
		return prev
	}
	return &matchClass{key: k, own: &ownFacts{attrs: slices.Clone(attrs), sheets: slices.Clone(sheets)}}
}

func (n *node) currentMatch(c *cascade) *matchClass {
	if !n.matchStale {
		return n.match
	}
	n.matchStale = false
	mc := n.match
	if mc == nil || mc.key.root != nil {
		return mc
	}
	pw := styleParentOf(n)
	if pw == nil {
		return mc
	}
	pn := nodeOf(pw)
	if pn == nil {
		return mc
	}
	pn.style(pw)
	parent := pn.currentMatch(c)
	if parent == mc.key.parent {
		return mc
	}
	k := mc.key
	k.parent = parent
	switch {
	case c.sens.sharingOff() || !sharesUnder(c, pn, parent):
		n.match = nil
	case mc.own != nil:
		n.match = &matchClass{key: k, own: mc.own}
	default:
		n.match = n.scratch().classOf(k)
	}
	return n.match
}

// shared returns the style mc keeps for in, nil when it keeps none
// computed under in.
func (mc *matchClass) shared(in sharedInputs) *style.Values {
	if mc == nil || mc.own != nil || mc.kept == nil || mc.keptUnder != in {
		return nil
	}
	return mc.kept
}

// keep stores v, a style computed under in that nothing writes
// through, for the class's other nodes.
func (mc *matchClass) keep(v *style.Values, reads style.VarBloom, in sharedInputs) {
	if mc == nil || mc.own != nil {
		return
	}
	mc.kept, mc.keptReads, mc.keptUnder = v, reads, in
}

// animatesStyle reports a transition or animation running on the
// node: what its children inherit moves from frame to frame.
func (n *node) animatesStyle() bool { return n.transitioning() || n.anims != nil }

// CascadeCount is how many restyles in root's tree ran the cascade
// rather than share a style or keep a fresh one: the work a frame
// gate counts, read before and after the frame.
func CascadeCount(root Widget) int { return sumNodes(root, func(n *node) int { return n.cascades }) }
