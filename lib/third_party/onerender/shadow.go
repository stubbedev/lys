package onerender

import (
	"iter"
	"slices"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// scanNodes iterates over the descendants of root, then, when the document
// has shadow roots, the nodes of every shadow tree. The descendants of a node
// stop at a host's shadow root, but a scan for what the document uses (style
// attributes, units, anchor functions) has to see the shadow trees too.
func scanNodes(root onehtml.Node) iter.Seq[onehtml.Node] {
	return func(yield func(onehtml.Node) bool) {
		for n := range root.Descendants() {
			if !yield(n) {
				return
			}
		}
		doc := root.Document()
		if !doc.HasShadowRoots() {
			return
		}
		for sr := range doc.ShadowRoots() {
			for n := range sr.Descendants() {
				if !yield(n) {
					return
				}
			}
		}
	}
}

// shadowEvents reports whether events cross shadow boundaries in this page.
func (p *Page) shadowEvents() bool { return p.doc != nil && p.doc.HasShadowRoots() }

// rootOf returns the shadow root of the tree a styled node's document node
// lives in, or the zero Node for the document tree and for nodes made by
// hand (DOM Standard section 2.5, "root").
func (p *Page) rootOf(id NodeID) onehtml.Node {
	if id == NodeDocument || id == NodeWindow {
		return onehtml.Node{}
	}
	n := p.DOMNode(id)
	if !n.Valid() {
		return onehtml.Node{}
	}
	return n.ContainingShadowRoot()
}

// trimNotComposed cuts an event path that is not composed at the boundary of
// the shadow tree its target is in (DOM Standard section 2.9, dispatch: the
// path stops at a shadow root when the event is not composed and the root is
// the target's own). The path holds flat-tree ancestors, which are the
// shadow-including ancestors minus the shadow roots themselves.
func (p *Page) trimNotComposed(path []NodeID) []NodeID {
	r0 := p.rootOf(path[0])
	if !r0.Valid() {
		return path
	}
	for i := 1; i < len(path); i++ {
		if r := p.rootOf(path[i]); r != r0 {
			return path[:i]
		}
	}
	return path
}

// retargetFor returns what target is, as seen from node (DOM Standard
// section 2.5, "retargeting"): while the target lives in a shadow tree that
// does not contain node (nor is an ancestor tree of it), it is the host of
// that tree.
func (p *Page) retargetFor(target, node NodeID) NodeID {
	var seen []int
	for r := p.rootOf(node); r.Valid(); r = p.rootOf(p.NodeOf(r.Host())) {
		seen = append(seen, r.Index())
		if len(seen) > 64 {
			break
		}
	}
	for hops := 0; hops < 64; hops++ {
		r := p.rootOf(target)
		if !r.Valid() || slices.Contains(seen, r.Index()) {
			return target
		}
		h := p.NodeOf(r.Host())
		if h == NoNode {
			return target
		}
		target = h
	}
	return target
}
