package onerender

// Run-in boxes (CSS Display 3 section 5): an inline-level box that merges
// into the block following it, becoming the first content of that block
// before anything but its marker. The styled tree is not changed, so
// inheritance still follows the element tree; only the box tree sees the
// element in its new place.

// runInSkippable reports whether a node may sit between a run-in box and the
// block it runs into: white space, boxes that make no box in flow, and
// out-of-flow boxes (section 5: a run-in sequence includes them).
func (p *Page) runInSkippable(id NodeID) bool {
	n := &p.tree.nodes[id]
	if n.kind == NodeText {
		return isBlankText(n.text)
	}
	if n.kind != NodeElement {
		return true
	}
	if n.pseudo == PseudoMarker {
		return true
	}
	st := n.style
	if st == nil || st.Display == DisplayNone {
		return true
	}
	return st.Position == PositionAbsolute || st.Position == PositionFixed || st.Float != FloatNone
}

// isRunIn reports whether a node is a run-in box: an in-flow inline-level
// element declared display: run-in.
func (p *Page) isRunIn(id NodeID) bool {
	n := &p.tree.nodes[id]
	st := n.style
	return n.kind == NodeElement && st != nil && st.RunIn && st.Display == DisplayInline &&
		st.Position != PositionAbsolute && st.Position != PositionFixed && st.Float == FloatNone &&
		p.runInContentFits(id)
}

// runInContentFits reports whether a run-in box holds only inline-level
// content: one with an in-flow block-level descendant (reached through inline
// boxes) or a run-in descendant stays a block of its own (CSS Display 3
// section 5). The scan is bounded, and gives up in favour of running in.
func (p *Page) runInContentFits(id NodeID) bool {
	t := p.tree
	budget := 512
	for x := t.nodes[id].first; x != NoNode; {
		n := &t.nodes[x]
		descend := false
		if n.kind == NodeElement && n.style != nil {
			st := n.style
			if st.Display != DisplayNone && st.Display != DisplayContents && st.Position != PositionAbsolute && st.Position != PositionFixed && st.Float == FloatNone {
				switch st.Display {
				case DisplayBlock, DisplayListItem, DisplayFlowRoot, DisplayFlex, DisplayGrid, DisplayTable:
					return false
				}
				if st.RunIn {
					return false
				}
				descend = st.Display == DisplayInline || st.Display == DisplayInlineListItem
			}
		}
		if budget--; budget < 0 {
			return true
		}
		if descend && n.first != NoNode {
			x = n.first
			continue
		}
		for x != NoNode && x != id && t.nodes[x].next == NoNode {
			x = t.nodes[x].parent
		}
		if x == NoNode || x == id {
			break
		}
		x = t.nodes[x].next
	}
	return true
}

// runInHost reports whether a node is a block that can take a run-in sequence
// into its content: a block or list item that does not start a new block
// formatting context.
func (p *Page) runInHost(id NodeID) bool {
	n := &p.tree.nodes[id]
	st := n.style
	if n.kind != NodeElement || st == nil || st.RunIn || n.pseudo != PseudoNone && n.pseudo != PseudoBefore && n.pseudo != PseudoAfter {
		return false
	}
	if st.Display != DisplayBlock && st.Display != DisplayListItem {
		return false
	}
	if st.Position == PositionAbsolute || st.Position == PositionFixed || st.Float != FloatNone ||
		st.Contain&(ContainLayout|ContainPaint|containQuery) != 0 ||
		st.OverflowX != OverflowVisible && st.OverflowX != OverflowClip || st.OverflowY != OverflowVisible && st.OverflowY != OverflowClip {
		return false
	}
	switch n.tag {
	case "fieldset", "table", "img", "input", "select", "textarea", "button", "video", "audio", "canvas", "iframe", "object", "embed", "svg":
		return false
	}
	return !p.isReplacedNode(id)
}

// runInTarget finds the block a run-in sequence beginning before node from
// merges into: the first following sibling that is not skippable and not
// itself a run-in box, if it is a block that can take it. It is NoNode when
// the sequence is followed by anything else.
func (p *Page) runInTarget(from NodeID) NodeID {
	t := p.tree
	for x := from; x != NoNode; x = t.nodes[x].next {
		if p.runInSkippable(x) || p.isRunIn(x) {
			continue
		}
		if p.runInHost(x) {
			return x
		}
		return NoNode
	}
	return NoNode
}

// pendingRunIns lists, in document order, the run-in boxes that merge into
// the block id: those of the sequence just before it among its siblings, and
// those its parent took in when id is the first content of the parent (the
// merge recurses into the deepest following paragraph). The caller has
// checked that id is a host.
func (p *Page) pendingRunIns(id NodeID) []NodeID {
	t := p.tree
	var chunks [][]NodeID
	for depth := 0; depth < p.limits.MaxBoxDepth+1; depth++ {
		var seq []NodeID
		firstContent := true
		for x := t.nodes[id].prev; x != NoNode; x = t.nodes[x].prev {
			switch {
			case p.isRunIn(x):
				seq = append(seq, x)
			case p.runInSkippable(x):
			default:
				firstContent = false
			}
			if !firstContent {
				break
			}
		}
		// seq runs backwards.
		for i, j := 0, len(seq)-1; i < j; i, j = i+1, j-1 {
			seq[i], seq[j] = seq[j], seq[i]
		}
		if len(seq) > 0 {
			chunks = append(chunks, seq)
		}
		parent := t.nodes[id].parent
		if !firstContent || parent == NoNode || !p.runInHost(parent) {
			break
		}
		id = parent
	}
	if len(chunks) == 0 {
		return nil
	}
	// chunks were found from the innermost block outwards; the outer
	// block's run-ins come first.
	var out []NodeID
	for i := len(chunks) - 1; i >= 0; i-- {
		out = append(out, chunks[i]...)
	}
	return out
}
