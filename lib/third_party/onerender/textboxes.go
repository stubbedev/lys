package onerender

// TextBox is one laid-out piece of a text node: the text it shows on one line
// and its rectangle.
type TextBox struct {
	// Text is the text as laid out, after white-space collapsing and
	// text-transform.
	Text string
	// Rect is the box in document coordinates at the current scroll offsets,
	// the same space [Page.TextRects] answers in.
	Rect Rect
}

// TextBoxes returns the pieces of a text node in layout order, one per line
// piece, with the text each shows. A node that is not text, or has no laid-out
// text, has none. The page lays out first when it needs to.
func (p *Page) TextBoxes(id NodeID) []TextBox {
	p.Layout()
	if p.tree.Kind(id) != NodeText || int(id) >= len(p.fragIndex()) {
		return nil
	}
	var out []TextBox
	for _, fr := range p.fragIndex()[id] {
		out = append(out, TextBox{Text: fr.f.Text, Rect: p.shifted(fr)})
	}
	return out
}

// IsSynthetic reports whether a node was made by the page for a form
// control's inner content (the text a control shows, a placeholder, the parts
// of a range) rather than by the document or the caller.
func (t *Tree) IsSynthetic(id NodeID) bool {
	return t.valid(id) && t.nodes[id].synth
}

// PseudoKind returns which generated pseudo-element a node is: PseudoNone for
// any other node, including the nodes generated inside a pseudo-element.
func (t *Tree) PseudoKind(id NodeID) Pseudo {
	if !t.valid(id) {
		return PseudoNone
	}
	return t.nodes[id].pseudo
}
