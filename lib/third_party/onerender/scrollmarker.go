package onerender

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Scroll markers (CSS Overflow 5 section 4): a scroll container whose
// scroll-marker-group is before or after gets a ::scroll-marker-group box
// beside it, before or after the container in its parent, and every element
// below it with a ::scroll-marker gets that marker as a child of the group,
// in document order. Markers of an element belong to the nearest scroll
// container above it that has a group.
//
// The group and the markers are pseudo-element nodes owned by the container
// and the element. The group is placed when the container's style is
// synchronised and by the parent's child list; the markers are gathered into
// their groups by syncScrollMarkers before every layout, so a change anywhere
// in the container's subtree reaches the group without a separate set of
// invalidation rules, and an edited document gives what a fresh load gives.

// scrollMarkerGroupSide reads the scroll-marker-group value of a computed
// style: whether a group is made, and whether it follows the container.
func scrollMarkerGroupSide(v string) (made, after bool) {
	for _, w := range splitFields(asciiLower(v)) {
		switch w {
		case "before":
			return true, false
		case "after":
			return true, true
		}
	}
	return false, false
}

// syncScrollMarkerPseudos brings the ::scroll-marker-group and
// ::scroll-marker of element id in line with the cascade.
func (p *Page) syncScrollMarkerPseudos(id NodeID, n onehtml.Node, ost *Style) {
	t := p.tree
	cs := p.styles.ComputedStyle(n)
	if cs == nil || ost == nil {
		return
	}
	made, after := scrollMarkerGroupSide(cs.Get("scroll-marker-group"))
	// Only a scroll container makes a group (CSS Overflow 5 section 4.1).
	if made && ost.OverflowX == OverflowVisible && ost.OverflowY == OverflowVisible {
		made = false
	}
	var gs *Style
	if made {
		if pcs := p.styles.PseudoStyle(n, "scroll-marker-group"); pcs != nil {
			gs = ComputedFrom(pcs, p.opts.DevicePixelRatio)
			parseGridStyle(gs, pcs, nil, onehtml.Node{}, unitCtx{fs: gs.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
		} else {
			gs = NewStyle()
			gs.InheritFrom(ost)
		}
		// The group never takes its size from its markers: the user-agent
		// sheet gives it size containment, important (CSS Overflow 5
		// section 3.1.4).
		if gs.Display == DisplayInline {
			// The default group is a row of its markers.
			gs.Display = DisplayFlex
		}
		gs.Contain |= ContainSize & containApplies(gs.Display)
	}
	t.SetPseudo(id, PseudoScrollMarkerGroup, gs)
	if made {
		t.nodes[id].grpAfter = after
		p.noteScrollGroup(t.nodes[id].psg)
		p.placeScrollGroup(id)
	}
	var ms *Style
	if pcs := p.styles.PseudoStyle(n, "scroll-marker"); pcs != nil {
		ms = ComputedFrom(pcs, p.opts.DevicePixelRatio)
		parseGridStyle(ms, pcs, nil, onehtml.Node{}, unitCtx{fs: ms.FontSize, rootFs: 16, vw: p.opts.Width, vh: p.opts.Height})
		if c := trimSpace(ms.Content); c == "none" || c == "normal" || c == "" {
			ms = nil
		} else if ms.Display == DisplayInline {
			ms.Display = DisplayInlineBlock
		}
	}
	t.SetPseudo(id, PseudoScrollMarker, ms)
}

// noteScrollGroup records a group node so that syncScrollMarkers visits it.
func (p *Page) noteScrollGroup(g NodeID) {
	for _, h := range p.scrollGroups {
		if h == g {
			return
		}
	}
	p.scrollGroups = append(p.scrollGroups, g)
}

// placeScrollGroup puts the group of container id next to it in its parent,
// where the parent's child list will also keep it.
func (p *Page) placeScrollGroup(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	g := n.psg
	parent := n.parent
	if g == NoNode || !t.valid(g) || !t.valid(parent) {
		return
	}
	gn := &t.nodes[g]
	if n.grpAfter {
		// A group after its container follows the container's scroll
		// buttons too.
		anchor := id
		for _, b := range n.psb {
			if b != NoNode && t.valid(b) && t.nodes[b].parent == parent {
				anchor = b
			}
		}
		if gn.parent == parent && gn.prev == anchor {
			return
		}
		t.InsertBefore(parent, g, t.nodes[anchor].next)
		return
	}
	if gn.parent == parent && gn.next == id {
		return
	}
	t.InsertBefore(parent, g, id)
}

// syncScrollMarkers gathers, for every live group, the markers of the
// elements it serves, in document order, and drops groups whose container is
// gone.
func (p *Page) syncScrollMarkers() {
	p.placeScrollButtonOwners()
	if len(p.scrollGroups) == 0 {
		return
	}
	t := p.tree
	live := p.scrollGroups[:0]
	var dropped []NodeID
	for _, g := range p.scrollGroups {
		if !t.valid(g) || t.nodes[g].pseudo != PseudoScrollMarkerGroup {
			continue
		}
		s := t.nodes[g].owner
		if !t.valid(s) || t.nodes[s].psg != g || !p.attached(s) {
			// The container left the tree or lost its group: so does the
			// group, and its markers go back to their elements.
			for c := t.nodes[g].first; c != NoNode; c = t.nodes[g].first {
				t.detach(c)
				dropped = append(dropped, c)
			}
			t.Remove(g)
			t.Free(g)
			if t.valid(s) && t.nodes[s].psg == g {
				t.nodes[s].psg = NoNode
			}
			continue
		}
		live = append(live, g)
		p.placeScrollGroup(s)
		dropped = p.gatherMarkers(g, s, dropped)
	}
	p.scrollGroups = live
	for _, d := range dropped {
		if !t.valid(d) || t.nodes[d].parent != NoNode {
			continue // taken by another group
		}
		if o := t.nodes[d].owner; !t.valid(o) || t.nodes[o].psm != d {
			t.Free(d)
		}
	}
}

// attached reports whether a node is in the tree under the root.
func (p *Page) attached(id NodeID) bool {
	t := p.tree
	for a, n := id, 0; t.valid(a) && n <= len(t.nodes); a, n = t.nodes[a].parent, n+1 {
		if a == t.root {
			return true
		}
	}
	return false
}

// gatherMarkers makes the children of group g the markers of the elements
// under container s, in document order, and appends the markers it took out
// to dropped.
func (p *Page) gatherMarkers(g, s NodeID, dropped []NodeID) []NodeID {
	t := p.tree
	var want []NodeID
	maxDepth := p.limits.MaxBoxDepth
	stack := []NodeID{t.nodes[s].first}
	for len(stack) > 0 {
		top := &stack[len(stack)-1]
		c := *top
		if c == NoNode {
			stack = stack[:len(stack)-1]
			continue
		}
		*top = t.nodes[c].next
		cn := &t.nodes[c]
		if cn.kind != NodeElement || cn.pseudo != PseudoNone || cn.style == nil || cn.style.Display == DisplayNone {
			continue
		}
		if cn.psm != NoNode && t.valid(cn.psm) {
			want = append(want, cn.psm)
		}
		// Below an element with a group of its own, the markers are that
		// group's.
		if cn.psg != NoNode && t.valid(cn.psg) {
			continue
		}
		if len(stack) < maxDepth {
			stack = append(stack, cn.first)
		}
	}
	cur := t.nodes[g].first
	for _, w := range want {
		if cur == w {
			cur = t.nodes[cur].next
			continue
		}
		t.InsertBefore(g, w, cur)
	}
	for cur != NoNode {
		nx := t.nodes[cur].next
		t.detach(cur)
		dropped = append(dropped, cur)
		cur = nx
	}
	return dropped
}
