package onehtml

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

// Matching selectors across shadow boundaries (CSS Shadow 1, section 3.2).

// containingRoot returns the shadow root of the tree element id is in, or -1
// for the document, a fragment or template contents.
func (m *matcher) containingRoot(id int32) int32 {
	nodes := m.d.nodes
	for nodes[id].parent >= 0 {
		id = nodes[id].parent
	}
	if nodes[id].kind == ShadowRootNode {
		return id
	}
	return -1
}

// hostAncestor matches compound j of c, and everything to its left, on the
// shadow host h seen from inside its tree. The host has no ancestors or
// siblings there, so only the first compound of the selector can be left.
func (m *matcher) hostAncestor(c *cComplex, j int, h int32) bool {
	return j == 0 && m.compound(&c.comps[j], h)
}

// featureless matches compound c against the shadow host of the tree the
// selector is evaluated in. The host is featureless there (Selectors 4,
// "featureless"; CSS Shadow 1, 3.2.2): a type, class, id, attribute or other
// pseudo-class never matches it, only the host forms do.
func (m *matcher) featureless(c *cCompound, id int32) bool {
	isHost := false
	for i := range c.simples {
		isHost = isHost || c.simples[i].hostForm
	}
	for i := range c.simples {
		s := &c.simples[i]
		// :host:has(x) and :has(x):host: the host is matched against its
		// shadow tree (hasInternal).
		if isHost && s.Kind == selector.KindPseudoClass && s.Class == selector.PseudoHas {
			if !m.hasInternal(s) {
				return false
			}
			continue
		}
		// :scope stays available: in @scope (:host) the host is the scoping
		// root, and the selector asks which element that is, not what the
		// host looks like.
		// :is() and :where() only forward to their argument, which is
		// matched featureless in turn (@scope's nesting stand-in is one).
		scope := s.Kind == selector.KindPseudoClass && (s.Class == selector.PseudoScope || s.Class == selector.PseudoIs || s.Class == selector.PseudoWhere)
		if !(s.hostForm || scope) || !m.pseudo(s, id) {
			return false
		}
	}
	return true
}

// hostPseudo matches :host, :host() and :host-context() on element id, which
// is the host of the tree the selector is evaluated in.
func (m *matcher) hostPseudo(s *cSimple, id int32) bool {
	if m.treeRoot < 0 || id != m.d.nodes[m.treeRoot].aux {
		return false // in any other context they match nothing
	}
	saved := m.treeRoot
	defer func() { m.treeRoot = saved }()
	switch s.Class {
	case selector.PseudoHost:
		if s.sub == nil {
			return true
		}
		// The argument is matched against the host in its own context.
		m.treeRoot = m.containingRoot(id)
		return m.list(s.sub, id)
	case selector.PseudoHostContext:
		// The host or one of its shadow-including ancestors matches.
		nodes := m.d.nodes
		for a := id; a >= 0; {
			m.treeRoot = m.containingRoot(a)
			if nodes[a].kind == ElementNode && m.list(s.sub, a) {
				return true
			}
			p := nodes[a].parent
			if p >= 0 && nodes[p].kind == ShadowRootNode {
				p = nodes[p].aux
			}
			a = p
		}
	}
	return false
}

// hasSlotted matches :has-slotted and :has-slotted(<selector>) (CSS Shadow 1,
// 3.2.5): a slot whose flattened assigned nodes include one, whitespace text
// included, or with an argument one element that matches it. Flattening means
// a slot assigned to the slot stands for what it holds in turn, so an empty
// nested slot counts for nothing. The argument is matched against the
// assigned element in its own tree, as selectors in that tree would be.
func (m *matcher) hasSlotted(s *cSimple, id int32) bool {
	n := Node{m.d, id}
	if !n.IsSlot() {
		return false
	}
	saved := m.treeRoot
	defer func() { m.treeRoot = saved }()
	try := func(a Node) bool {
		if s.sub == nil {
			return true
		}
		if m.d.nodes[a.id].kind != ElementNode {
			return false
		}
		m.treeRoot = m.containingRoot(a.id)
		return m.list(s.sub, a.id)
	}
	// The slot's own fallback content is not assigned, so it never counts;
	// an assigned slot is replaced by what it flattens to.
	for a := range n.AssignedNodes(false) {
		if a.IsSlot() {
			for f := range a.AssignedNodes(true) {
				if try(f) {
					return true
				}
			}
		} else if try(a) {
			return true
		}
	}
	return false
}

// hasInternal evaluates a :has() that shares a compound with :host, on the
// host id seen from inside its tree. There the host's contents are the shadow
// tree, so the relative selector looks through the shadow root's children; the
// host has no siblings in that tree, so sibling combinators find nothing.
func (m *matcher) hasInternal(s *cSimple) bool {
	if m.treeRoot < 0 {
		return false
	}
	for _, c := range s.sub.items {
		if !c.never && m.rel(c, 0, m.treeRoot) {
			return true
		}
	}
	return false
}

// matchItemTree is MatchesItem for a selector that comes from the style sheets
// of the shadow tree whose root is treeRoot (-1 for the document).
func (mt *Matcher) matchItemTree(s *Selector, i int, n Node, treeRoot int32) bool {
	if mt == nil || i < 0 || i >= s.Len() || !mt.prepare(n) {
		return false
	}
	mt.m.treeRoot = treeRoot
	ok := mt.m.top(s.items[i], n.id)
	mt.m.treeRoot = -1
	return ok
}

// matchItemScopedTree is matchItemScoped for a selector from the sheets of the
// shadow tree whose root is treeRoot, so :host and the host as an ancestor
// work inside @scope.
func (mt *Matcher) matchItemScopedTree(s *Selector, i int, n Node, scope, treeRoot int32) bool {
	if mt == nil || i < 0 || i >= s.Len() || !mt.prepare(n) {
		return false
	}
	old := mt.m.scope
	mt.m.scope, mt.m.treeRoot = scope, treeRoot
	ok := mt.m.top(s.items[i], n.id)
	mt.m.scope, mt.m.treeRoot = old, -1
	return ok
}

// matchCompoundIn matches the compiled list against element n in the tree
// whose root is treeRoot.
func (mt *Matcher) matchListIn(l *cList, n Node, treeRoot int32) bool {
	if mt == nil || l == nil || !mt.prepare(n) {
		return false
	}
	mt.m.treeRoot = treeRoot
	mt.m.work = 0
	ok := mt.m.list(l, n.id)
	mt.m.treeRoot = -1
	return ok
}
