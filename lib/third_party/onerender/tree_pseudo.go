package onerender

// Pseudo names a generated pseudo-element of an element.
type Pseudo uint8

// The pseudo-elements that generate boxes.
const (
	// PseudoNone is an ordinary node.
	PseudoNone Pseudo = iota
	// PseudoBefore is ::before, the first child of its element after the
	// marker.
	PseudoBefore
	// PseudoAfter is ::after, the last child of its element.
	PseudoAfter
	// PseudoMarker is ::marker of a list item, the first child.
	PseudoMarker
	// PseudoScrollMarkerGroup is ::scroll-marker-group of a scroll
	// container, a box beside the container, before or after it (CSS
	// Overflow 5 section 4).
	PseudoScrollMarkerGroup
	// PseudoScrollMarker is ::scroll-marker of an element, a child of the
	// scroll marker group of the nearest scroll container above it.
	PseudoScrollMarker
	// PseudoScrollButtonBlockStart, PseudoScrollButtonInlineStart,
	// PseudoScrollButtonInlineEnd and PseudoScrollButtonBlockEnd are the four
	// ::scroll-button() boxes of an element, in that order, laid out as
	// siblings after it (CSS Overflow 5 section 3.2).
	PseudoScrollButtonBlockStart
	PseudoScrollButtonInlineStart
	PseudoScrollButtonInlineEnd
	PseudoScrollButtonBlockEnd
)

// isScrollButton reports whether p is one of the ::scroll-button() kinds.
func (p Pseudo) isScrollButton() bool {
	return p >= PseudoScrollButtonBlockStart && p <= PseudoScrollButtonBlockEnd
}

var pseudoTags = [...]string{"", "::before", "::after", "::marker", "::scroll-marker-group", "::scroll-marker",
	"::scroll-button(block-start)", "::scroll-button(inline-start)", "::scroll-button(inline-end)", "::scroll-button(block-end)"}

// SetPseudo gives an element a generated pseudo-element with the given
// style, or removes it when style is nil. The pseudo-element's boxes come
// from the style's Content (for ::before and ::after, the value none or
// normal makes no box) and, for ::marker, from the list item's counter.
// Node ids of pseudo-elements are stable while they stay.
func (t *Tree) SetPseudo(owner NodeID, which Pseudo, style *Style) {
	if !t.valid(owner) || t.nodes[owner].kind != NodeElement || which == PseudoNone || int(which) >= len(pseudoTags) {
		return
	}
	if op := t.nodes[owner].pseudo; op != PseudoNone && !(which == PseudoMarker && (op == PseudoBefore || op == PseudoAfter)) {
		// Pseudo-elements have none of their own, except that ::before and
		// ::after can be list items with a ::marker (CSS Pseudo-Elements 4
		// section 4.1).
		return
	}
	slot := t.pseudoSlot(owner, which)
	cur := *slot
	if style == nil {
		if cur != NoNode {
			*slot = NoNode
			if which == PseudoScrollMarkerGroup {
				// The markers in the group belong to their elements.
				for c := t.nodes[cur].first; c != NoNode; c = t.nodes[cur].first {
					t.detach(c)
				}
			}
			t.Remove(cur)
			t.Free(cur)
		}
		return
	}
	if cur != NoNode && t.valid(cur) {
		t.nodes[cur].raw = style
		t.SetStyle(cur, style)
		return
	}
	id := t.alloc(node{kind: NodeElement, tag: pseudoTags[which], style: style, raw: style, pseudo: which, owner: owner})
	// alloc may have grown the node slice, so the slot is looked up again.
	*t.pseudoSlot(owner, which) = id
	switch which {
	case PseudoScrollMarkerGroup, PseudoScrollMarker,
		PseudoScrollButtonBlockStart, PseudoScrollButtonInlineStart, PseudoScrollButtonInlineEnd, PseudoScrollButtonBlockEnd:
		// Placed by the page, which knows the container and its parent.
	case PseudoMarker:
		t.InsertBefore(owner, id, t.nodes[owner].first)
	case PseudoBefore:
		ref := t.nodes[owner].first
		if m := t.nodes[owner].pm; m != NoNode && ref == m {
			ref = t.nodes[m].next
		}
		t.InsertBefore(owner, id, ref)
	default:
		t.InsertBefore(owner, id, NoNode)
	}
}

func (t *Tree) pseudoSlot(owner NodeID, which Pseudo) *NodeID {
	n := &t.nodes[owner]
	switch which {
	case PseudoBefore:
		return &n.pb
	case PseudoAfter:
		return &n.pa
	case PseudoScrollMarkerGroup:
		return &n.psg
	case PseudoScrollMarker:
		return &n.psm
	case PseudoScrollButtonBlockStart, PseudoScrollButtonInlineStart, PseudoScrollButtonInlineEnd, PseudoScrollButtonBlockEnd:
		return &n.psb[which-PseudoScrollButtonBlockStart]
	}
	return &n.pm
}

// PseudoNode returns the pseudo-element node of an element, or NoNode.
func (t *Tree) PseudoNode(owner NodeID, which Pseudo) NodeID {
	if !t.valid(owner) || which == PseudoNone || int(which) >= len(pseudoTags) {
		return NoNode
	}
	return *t.pseudoSlot(owner, which)
}

// PseudoOf reports whether a node is a generated pseudo-element, or a node
// generated inside one, and returns the element it belongs to.
func (t *Tree) PseudoOf(id NodeID) (owner NodeID, which Pseudo) {
	for n := id; t.valid(n); n = t.nodes[n].parent {
		if t.nodes[n].pseudo != PseudoNone {
			return t.nodes[n].owner, t.nodes[n].pseudo
		}
		if t.nodes[n].parent == NoNode {
			break
		}
	}
	return NoNode, PseudoNone
}

// childrenWithPseudos lists the children a DOM-backed element should have:
// its marker and ::before, then kids, then ::after.
func (t *Tree) wantWithPseudos(owner NodeID, kids []NodeID) []NodeID {
	n := &t.nodes[owner]
	out := make([]NodeID, 0, len(kids)+3)
	if n.pm != NoNode && t.valid(n.pm) {
		out = append(out, n.pm)
	}
	if n.pb != NoNode && t.valid(n.pb) {
		out = append(out, n.pb)
	}
	for _, k := range kids {
		// The scroll marker group of a container sits beside it.
		g := NoNode
		if t.nodes[k].kind == NodeElement && t.nodes[k].psg != NoNode && t.valid(t.nodes[k].psg) {
			g = t.nodes[k].psg
		}
		if g != NoNode && !t.nodes[k].grpAfter {
			out = append(out, g)
		}
		out = append(out, k)
		if t.nodes[k].kind == NodeElement {
			// Scroll buttons follow their element (observed behaviour; the
			// specification words it as preceding, which a flex container
			// with a negative margin on the first button contradicts).
			for _, b := range t.nodes[k].psb {
				if b != NoNode && t.valid(b) {
					out = append(out, b)
				}
			}
		}
		if g != NoNode && t.nodes[k].grpAfter {
			out = append(out, g)
		}
	}
	if n.pa != NoNode && t.valid(n.pa) {
		out = append(out, n.pa)
	}
	return out
}

// propagatedForRootPseudo gives a pseudo-element of the root element the
// principal writing mode its parent is laid out in, where the style inherited
// the root's own: the root takes the mode of its body child, and inline content
// beside the body is set in it as well (CSS Writing Modes 4 section 8;
// observed in browsers). A mode the pseudo-element declared itself differs
// from the root's and stays.
func (t *Tree) propagatedForRootPseudo(st *Style) *Style {
	if st.Display != DisplayInline {
		return st // a block keeps the mode it inherited and is its own frame
	}
	rs := t.nodes[t.root].style
	if rs == nil {
		return st
	}
	const stops = ContainSize | ContainLayout | ContainPaint | ContainStyle
	if rs.Contain&stops != 0 {
		return st
	}
	var bs *Style
	for c := t.FirstChild(t.root); c != NoNode; c = t.NextSibling(c) {
		if t.Kind(c) == NodeElement && t.Tag(c) == "body" {
			bs = t.nodes[c].style
			break
		}
	}
	if bs == nil || bs.Contain&stops != 0 {
		return st
	}
	c := *st
	if st.WritingMode == rs.WritingMode {
		c.WritingMode = bs.WritingMode
	}
	if st.Direction == rs.Direction {
		c.Direction = bs.Direction
	}
	if st.TextOrientation == rs.TextOrientation {
		c.TextOrientation = bs.TextOrientation
		if st.CascadedTextOrientation != st.TextOrientation && bs.TextOrientation != TextOrientationSideways {
			// The sideways mode overrode what the style cascaded.
			c.TextOrientation = st.CascadedTextOrientation
		}
	}
	if c.WritingMode == st.WritingMode && c.Direction == st.Direction && c.TextOrientation == st.TextOrientation {
		return st
	}
	return &c
}

// refreshRootPseudos sets the generated content of the root element in the
// principal writing mode again, after the root or the body changed.
func (t *Tree) refreshRootPseudos() {
	if !t.valid(t.root) {
		return
	}
	for _, id := range [2]NodeID{t.nodes[t.root].pb, t.nodes[t.root].pa} {
		if id != NoNode && t.valid(id) && t.nodes[id].raw != nil {
			t.SetStyle(id, t.propagatedForRootPseudo(t.nodes[id].raw))
		}
	}
}
