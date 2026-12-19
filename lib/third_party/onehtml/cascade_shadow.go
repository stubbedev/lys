package onehtml

import (
	"iter"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

// Shadow trees in the cascade (CSS Shadow 1; CSS Cascade 5, section 6.1).

// shadowIncluding iterates over the nodes of the document in shadow-including
// tree order: a shadow root, with its tree, comes right after its host and
// before the host's light children. Shadow roots are yielded themselves.
// It uses an explicit stack.
func (d *Document) shadowIncluding() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if d.empty() {
			return
		}
		stack := []int32{d.nodes[0].first}
		if d.slots == nil {
			for n := range d.Root().Descendants() {
				if !yield(n) {
					return
				}
			}
			return
		}
		stack = stack[:0]
		for c := d.nodes[0].last; c >= 0; c = d.nodes[c].prev {
			stack = append(stack, c)
		}
		for len(stack) > 0 {
			x := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !yield(Node{d, x}) {
				return
			}
			for c := d.nodes[x].last; c >= 0; c = d.nodes[c].prev {
				stack = append(stack, c)
			}
			if d.nodes[x].kind == ElementNode {
				if r := d.rootID(x); r >= 0 {
					stack = append(stack, r) // popped first: the root precedes the light children
				}
			}
		}
	}
}

// shadowPlace returns the shadow root of the tree element id is in (-1 for
// the document) and the root id hosts (-1 for none).
func (s *Styles) shadowPlace(id int32) (root, host int32) {
	if !s.eng.shadow {
		return -1, -1
	}
	nodes := s.doc.nodes
	x := id
	for nodes[x].parent >= 0 {
		x = nodes[x].parent
	}
	root = -1
	if nodes[x].kind == ShadowRootNode {
		root = x
	}
	return root, s.doc.rootID(id)
}

// setApplies reports whether the rules of set rs reach an element that is in
// the tree of root nr and hosts the root host: a tree's rules apply to its own
// elements, and its :host rules to the host. User agent and user rules apply
// everywhere.
func (s *Styles) setApplies(rs *ruleSet, nr, host int32) bool {
	if !s.eng.shadow || rs.origin != OriginAuthor {
		return true
	}
	return rs.root == nr || rs.root >= 0 && rs.root == host
}

// flatParent returns the parent of element x in the flat tree, which style
// inheritance follows, or -1.
func (s *Styles) flatParent(x int32) int32 {
	d := s.doc
	if d.slots == nil {
		return d.nodes[x].parent
	}
	n := (Node{d, x}).FlatParent()
	if !n.Valid() {
		return -1
	}
	return n.id
}

// treeRank is the rank of the tree element id is in.
func (s *Styles) treeRank(id int32) int32 {
	if !s.eng.shadow {
		return 0
	}
	nr, _ := s.shadowPlace(id)
	if nr < 0 {
		return 0
	}
	return s.eng.rootRank[nr]
}

// ctxRank is the context rank of a declaration from the tree of the given
// rank: the earlier tree wins for normal declarations, the later for
// important ones (Cascade 5, section 6.1).
func (e *engine) ctxRank(tree int32, important bool) int32 {
	if !e.shadow {
		return 0
	}
	if important {
		return tree
	}
	return e.ntree - tree
}

func (e *engine) ctxRankOf(tree int32, important bool) int32 { return e.ctxRank(tree, important) }

// shadowSetOf returns the author set of the shadow tree with the given root.
func (g *gather) shadowSetOf(root int32) *ruleSet {
	for _, set := range g.shadowSets {
		if set.root == root {
			return set
		}
	}
	return g.author
}

// maxShadowHops bounds the climb over nested shadow trees and slots.
const maxShadowHops = 1 << 16

// matchCross adds the rules of set rs that select n through ::slotted() or
// ::part().
func (s *Styles) matchCross(rs *ruleSet, n Node, nr int32, base int, gen int32, stamp []int32) {
	for k := range rs.cross {
		e := &rs.cross[k]
		c := e.r.sel.items[e.item]
		var ok bool
		if c.slotted != nil {
			ok = s.slottedMatch(rs, e, c, n, nr)
		} else {
			ok = nr >= 0 && s.partMatch(rs, e, c, n, nr)
		}
		if !ok {
			continue
		}
		if stamp[e.r.idx] == gen {
			j := s.findMatched(base, e.r)
			if e.spec.Compare(s.matched[j].spec) > 0 {
				s.matched[j].spec = e.spec
			}
			continue
		}
		stamp[e.r.idx] = gen
		s.matched = append(s.matched, matchedRule{e.r, e.spec, noScope})
	}
}

// slottedMatch tests X::slotted(Y): the elements assigned, after flattening,
// to a slot that X matches in the tree of the rule, and that Y matches.
func (s *Styles) slottedMatch(rs *ruleSet, e *entry, c *cComplex, n Node, nr int32) bool {
	if c.slottedArg == nil || n.Kind() != ElementNode {
		return false
	}
	for slot, hops := n.AssignedSlot(), 0; slot.Valid() && hops < maxShadowHops; slot, hops = slot.AssignedSlot(), hops+1 {
		root, _ := s.shadowPlace(slot.id)
		if root != rs.root {
			continue
		}
		if s.matcher.matchItemTree(e.r.sel, int(e.item), slot, root) && s.matcher.matchListIn(c.slottedArg, n, nr) {
			return true
		}
	}
	return false
}

// partMatch tests X::part(a b): n is in the tree of a host that X matches in
// the tree of the rule, and has every named part, itself or forwarded up
// through the exportparts of the hosts in between.
func (s *Styles) partMatch(rs *ruleSet, e *entry, c *cComplex, n Node, nr int32) bool {
	if n.Kind() != ElementNode || len(c.part.Args) == 0 {
		return false
	}
	names := partTokens(n, "part")
	for root, hops := nr, 0; root >= 0 && len(names) > 0 && hops < maxShadowHops; hops++ {
		host := s.doc.nodes[root].aux
		upper, _ := s.shadowPlace(host)
		if (rs.root == upper || rs.root == root) && hasAllParts(c.part.Args, names) &&
			s.matcher.matchItemTree(e.r.sel, int(e.item), Node{s.doc, host}, rs.root) {
			return true
		}
		names = forwardParts(Node{s.doc, host}, names)
		root = upper
	}
	return false
}

func hasAllParts(args []selector.Arg, names []string) bool {
	for _, a := range args {
		found := false
		for _, nm := range names {
			if nm == a.Value {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// partTokens splits an attribute into its space-separated tokens.
func partTokens(n Node, attr string) []string {
	v, ok := n.Get(attr)
	if !ok {
		return nil
	}
	return strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '\f' || r == '\r' })
}

// forwardParts maps part names through the exportparts attribute of host
// (CSS Shadow 1, 5.3 and 5.6): "inner" and "inner: outer" forward the part
// named inner under the outer name; anything else is ignored.
func forwardParts(host Node, names []string) []string {
	v, ok := host.Get("exportparts")
	if !ok {
		return nil
	}
	var out []string
	for _, m := range strings.Split(v, ",") {
		inner, outer, hasColon := strings.Cut(m, ":")
		inner, outer = strings.TrimSpace(inner), strings.TrimSpace(outer)
		if inner == "" || strings.ContainsAny(inner, " \t\n\f\r") || strings.HasPrefix(inner, "::") {
			continue
		}
		if !hasColon {
			outer = inner
		} else if outer == "" || strings.ContainsAny(outer, " \t\n\f\r:") {
			continue
		}
		for _, nm := range names {
			if nm == inner {
				out = append(out, outer)
				break
			}
		}
	}
	return out
}
