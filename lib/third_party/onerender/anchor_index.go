package onerender

// The anchor boxes of one containing block: the fragments of the boxes that
// have an anchor-name, found once and kept while the boxes placed in the
// block are resolved.

type anchorIndex struct {
	p     *Page
	frag  *Fragment
	kids  int // how many children of frag were walked
	boxes []*Box
	frags map[*Box][]*Fragment
	// split marks inline anchor boxes that blocks split.
	split map[*Box]bool
	// prim is the first box met for an inline element: the one anchor name
	// queries answer with, whatever piece of it they meet.
	prim map[NodeID]*Box
}

// anchorsOf returns the index of the anchors under a containing block
// fragment, bringing it up to date with the boxes placed since.
func (c *layoutCtx) anchorsOf(cbFrag *Fragment) *anchorIndex {
	ix := c.aidx
	if ix == nil || ix.frag != cbFrag {
		ix = &anchorIndex{p: c.p, frag: cbFrag, frags: map[*Box][]*Fragment{}}
		c.aidx = ix
		ix.register(cbFrag)
	}
	ix.sync()
	return ix
}

func (ix *anchorIndex) register(f *Fragment) {
	if f.Box == nil || f.Box.Style == nil {
		return
	}
	box := f.Box
	// An inline box split around a block is several boxes; the anchor is the
	// first, and its anchor box takes the fragments of all of them and of the
	// blocks it is split around (CSS 2.2 section 9.2.1.1; CSS Anchor
	// Positioning 1 section 2.2: all the fragments of the element).
	if f.Kind == FragInline && box.Node != NoNode {
		if ix.prim == nil {
			ix.prim = map[NodeID]*Box{}
		}
		if pb := ix.prim[box.Node]; pb != nil {
			box = pb
		} else {
			ix.prim[box.Node] = box
		}
	} else if f.Kind == FragBox && !box.Anonymous && len(box.around) > 0 {
		for _, n := range box.around {
			if pb := ix.prim[n]; pb != nil {
				if pb.Style != nil && pb.Style.anchor != nil && len(pb.Style.anchor.names) > 0 {
					if _, ok := ix.frags[pb]; !ok {
						ix.boxes = append(ix.boxes, pb)
					}
					ix.frags[pb] = append(ix.frags[pb], f)
					if ix.split == nil {
						ix.split = map[*Box]bool{}
					}
					ix.split[pb] = true
				}
			}
		}
	}
	if box != f.Box && f.Kind == FragInline {
		if a := box.Style.anchor; a == nil || len(a.names) == 0 {
			return
		}
		if _, ok := ix.frags[box]; !ok {
			ix.boxes = append(ix.boxes, box)
		}
		ix.frags[box] = append(ix.frags[box], f)
		return
	}
	if f.Box == nil || f.Box.Style == nil || (f.Kind != FragBox && f.Kind != FragInline) {
		return
	}
	if a := f.Box.Style.anchor; a == nil || len(a.names) == 0 {
		return
	}
	if _, ok := ix.frags[f.Box]; !ok {
		ix.boxes = append(ix.boxes, f.Box)
	}
	ix.frags[f.Box] = append(ix.frags[f.Box], f)
}

// sync walks the children added to the containing block since the last call.
func (ix *anchorIndex) sync() {
	kids := ix.frag.Children
	var stack []*Fragment
	for i := ix.kids; i < len(kids); i++ {
		stack = append(stack[:0], kids[i])
		for n := 0; len(stack) > 0 && n < 1<<20; n++ {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			ix.register(f)
			for j := len(f.Children) - 1; j >= 0; j-- {
				stack = append(stack, f.Children[j])
			}
		}
	}
	ix.kids = len(kids)
}

// rectOf returns the anchor box of a box: the union of its fragments, in the
// coordinates of the containing block fragment. It is nil when no fragment
// is attached to that fragment.
func (ix *anchorIndex) rectOf(b *Box, cbFrag *Fragment) *anchorRect {
	frags := ix.frags[b]
	if ix.split[b] {
		// The lines around the blocks, which span their block's width, belong
		// to the anchor box as well.
		frags = append([]*Fragment(nil), frags...)
		for _, f := range ix.frags[b] {
			if f.Kind != FragInline {
				continue
			}
			p := f.parent
			for p != nil && p.Kind != FragLine && p.Kind != FragBox {
				p = p.parent
			}
			if p != nil && p.Kind == FragLine {
				frags = append(frags, p)
			}
		}
	}
	return boxRectIn(frags, b, cbFrag)
}

func boxRectIn(frags []*Fragment, b *Box, cbFrag *Fragment) *anchorRect {
	var r anchorRect
	have := false
	for _, f := range frags {
		// The anchor box is the bounding box of the border box after the
		// transforms of the box and of the ancestors up to the containing
		// block (CSS Anchor Positioning 1 section 2.2).
		xs := [4]float64{0, f.W, 0, f.W}
		ys := [4]float64{0, 0, f.H, f.H}
		var zs [4]float64
		ok, unbounded := false, false
		for cur := f; cur != nil; cur = cur.parent {
			if cur == cbFrag {
				ok = true
				break
			}
			for i := range xs {
				xs[i] += cur.X
				ys[i] += cur.Y
			}
			if cur.Box != nil && cur.Kind == FragBox && cur.Box.Style != nil {
				if st := cur.Box.Style; st.Transform != "" && st.Transform != "none" || perspectiveParent(cur) != nil {
					if m, tok := boxMatrix(cur, cur.X, cur.Y); tok {
						for i := range xs {
							px, py, pz, pok := m.point3(xs[i], ys[i], zs[i])
							if !pok {
								unbounded = true
							}
							xs[i], ys[i], zs[i] = px, py, pz
						}
					}
				}
			}
			// Depth survives only inside a preserve-3d parent; otherwise the
			// children are flattened into the parent's plane before its own
			// transform applies (CSS Transforms 2 section 9).
			if cur.parent == nil || cur.parent.Box == nil || cur.parent.Kind != FragBox || !cur.parent.Box.Style.Paint.Preserve3D {
				zs = [4]float64{}
			}
		}
		if !ok || unbounded {
			continue
		}
		fr := anchorRect{min(xs[0], xs[1], xs[2], xs[3]), min(ys[0], ys[1], ys[2], ys[3]), max(xs[0], xs[1], xs[2], xs[3]), max(ys[0], ys[1], ys[2], ys[3])}
		if !have {
			r, have = fr, true
			continue
		}
		r.x0, r.y0 = min(r.x0, fr.x0), min(r.y0, fr.y0)
		r.x1, r.y1 = max(r.x1, fr.x1), max(r.y1, fr.y1)
	}
	if !have {
		return nil
	}
	return &r
}

// scopeRoot is the nearest box at or above b whose anchor-scope covers name.
func scopeRoot(b *Box, name string) *Box {
	for ; b != nil; b = b.Parent {
		if b.Style != nil && b.Style.anchor.coversName(name) {
			return b
		}
	}
	return nil
}

// find returns the target anchor element for a box and an anchor name: the
// nearest ancestor with the name, else the last one in tree order (CSS Anchor
// Positioning 1 section 2.3).
func (ix *anchorIndex) find(q *Box, name string) *Box {
	var last *Box
	cand := map[*Box]bool{}
	qroot := scopeRoot(q, name)
	for _, a := range ix.boxes {
		if a == q || !a.Style.anchor.hasName(name) || scopeRoot(a, name) != qroot || descendantOf(a, q) {
			continue
		}
		cand[a] = true
		last = a
	}
	if last == nil {
		return nil
	}
	for p := q.Parent; p != nil; p = p.Parent {
		if cand[p] {
			return p
		}
	}
	return last
}

// implicitOf returns the implicit anchor element of a box: a pseudo-element's
// originating element (CSS Anchor Positioning 1 section 2.4). It is nil for a
// box that is not a generated pseudo-element, or whose originating element has
// no fragment inside the containing block.
func (ix *anchorIndex) implicitOf(b *Box) *Box {
	if ix.p == nil || b == nil || b.Node == NoNode || int(b.Node) >= len(ix.p.tree.nodes) {
		return nil
	}
	n := &ix.p.tree.nodes[b.Node]
	if n.pseudo == PseudoNone || n.owner == NoNode || int(n.owner) >= len(ix.p.boxOf) {
		return nil
	}
	owner := ix.p.boxOf[n.owner]
	if owner == nil {
		return nil
	}
	if _, ok := ix.frags[owner]; !ok {
		// The owner has no anchor-name, so the walk of the block did not
		// keep its fragments: collect them now, within the walk's bound.
		var stack []*Fragment
		stack = append(stack, ix.frag)
		for k := 0; len(stack) > 0 && k < 1<<20; k++ {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if f.Box == owner && (f.Kind == FragBox || f.Kind == FragInline) {
				ix.frags[owner] = append(ix.frags[owner], f)
			}
			for j := len(f.Children) - 1; j >= 0; j-- {
				stack = append(stack, f.Children[j])
			}
		}
		if _, ok := ix.frags[owner]; !ok {
			ix.frags[owner] = nil
		}
	}
	if len(ix.frags[owner]) == 0 {
		return nil
	}
	return owner
}

// descendantOf reports whether b is inside q: a box cannot anchor to something
// it contains (CSS Anchor Positioning 1 section 2.3, the anchor must precede
// the positioned box in layout).
func descendantOf(b, q *Box) bool {
	for p, n := b.Parent, 0; p != nil && n < 1<<16; p, n = p.Parent, n+1 {
		if p == q {
			return true
		}
	}
	return false
}
