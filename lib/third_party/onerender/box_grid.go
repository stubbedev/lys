package onerender

// gridItemKind is kindFor for a child of a grid container: items are
// blockified and never float (CSS Grid 2 section 6); out-of-flow children
// are not items.
func gridItemKind(st *Style) (BoxKind, bool, bool) {
	return BoxBlock, false, st.Position == PositionAbsolute || st.Position == PositionFixed
}

// buildGridChildren regenerates the children of a grid container: every
// in-flow child element is a grid item, and each run of text that is not
// only white space is wrapped in an anonymous item (CSS Grid 2 section 6).
func (p *Page) buildGridChildren(a *Box) {
	t := p.tree
	var out []*Box
	var run []*Box
	maxBoxes := p.limits.MaxBoxes
	flush := func() {
		if len(run) == 0 {
			return
		}
		visible := false
		for _, r := range run {
			// Text of only white space is not rendered, preserved or not (CSS
			// Grid 2 section 6).
			if !isBlankText(r.Text) {
				visible = true
			}
		}
		if visible {
			anon := &Box{Kind: BoxBlock, Anonymous: true, Style: anonStyle(a.Style, DisplayBlock), Parent: a, Children: run, built: true}
			for _, r := range run {
				r.Parent = anon
			}
			out = append(out, anon)
		}
		run = nil
	}
	type frame struct{ cur NodeID }
	stack := []frame{{cur: t.nodes[a.Node].first}}
	depthLimit := p.limits.MaxBoxDepth
	count := 0
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.cur == NoNode {
			stack = stack[:len(stack)-1]
			continue
		}
		cid := f.cur
		cn := &t.nodes[cid]
		f.cur = cn.next
		count++
		if maxBoxes > 0 && count > maxBoxes {
			p.limitHit("boxes")
			break
		}
		if cn.kind == NodeText {
			if cn.text != "" {
				st := t.nodes[p.styleOwner(cid)].style
				run = append(run, &Box{Kind: BoxText, Node: cid, Style: st, Text: cn.text})
			}
			continue
		}
		st := cn.style
		if st == nil {
			continue
		}
		switch st.Display {
		case DisplayNone:
			p.dropBoxes(cid)
			continue
		case DisplayContents:
			p.dropBoxes(cid)
			if !unboxedByContents(cn.tag) && len(stack) < depthLimit {
				stack = append(stack, frame{cur: cn.first})
			}
			continue
		}
		if cn.tag == "br" && st.Display == DisplayInline {
			p.dropBoxes(cid)
			continue
		}
		flush()
		kind, _, oof := gridItemKind(st)
		if p.isReplacedNode(cid) {
			kind = BoxReplaced
		}
		b := p.boxOf[cid]
		if b == nil || b.Kind != kind || b.Atomic || b.OutOfFlow != oof || b.Anonymous {
			b = &Box{Kind: kind, Node: cid, Style: st, OutOfFlow: oof}
			p.boxOf[cid] = b
		} else {
			b.Style = st
			b.markDirty()
		}
		b.fieldset = cn.tag == "fieldset"
		b.control = cn.tag == "input" || cn.tag == "select" || cn.tag == "textarea" || cn.tag == "button"
		b.Continuation = false
		if kind == BoxReplaced {
			b.built = true
			b.Children = nil
		}
		b.Parent = a
		out = append(out, b)
		if b.Kind == BoxBlock && !b.built {
			p.queueRebuildIfNeeded(b)
		}
	}
	flush()
	a.Children = out
	a.built = true
	a.markKids()
}
