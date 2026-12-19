package onerender

import (
	"context"
	"sort"
)

// Interaction with nested documents. A frame element's document is a Page of
// its own with its own listeners, hover, focus and scroll state. The
// embedding page routes input that falls inside a frame's content box to that
// page, translated into its viewport, the way a browser routes input to the
// child navigable (HTML Standard section 7.1; UI Events: an event is
// dispatched in the document of its target and never propagates out of it).

// frameHost places a nested page in the page that embeds it.
type frameHost struct {
	parent *Page
	el     NodeID
}

// frameList returns the live nested pages of this page's frame elements in
// slot order.
func (p *Page) frameList() []*frameDoc {
	if len(p.frames) == 0 {
		return nil
	}
	out := make([]*frameDoc, 0, len(p.frames))
	for _, fd := range p.frames {
		if fd.page != nil {
			out = append(out, fd)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].slot < out[j].slot })
	return out
}

// FrameDocument returns the page of the document an iframe, object or embed
// element shows, laid out, or nil when the element is not a frame or shows no
// document. The nested page answers every query and takes every call a page
// does, in its own coordinates and with its own node numbers; a node of it is
// never a node of the embedder. See [Page.Embedder] and
// [Page.ClientToRoot] to relate the two.
func (p *Page) FrameDocument(id NodeID) *Page {
	p.Layout()
	if p.tree == nil || !p.tree.valid(id) || !isFrameTag(p.tree.nodes[id].tag) {
		return nil
	}
	fd := p.frameDocOf(p.boxFragment(id), context.Background())
	if fd == nil {
		return nil
	}
	return fd.page
}

// Embedder returns the page that embeds this one and the frame element of
// that page showing it. A top-level page returns nil and NoNode.
func (p *Page) Embedder() (*Page, NodeID) {
	if p.host == nil {
		return nil, NoNode
	}
	return p.host.parent, p.host.el
}

// ClientToRoot maps a point in this page's viewport coordinates to the
// viewport coordinates of the top-level page, adding the content-box origin of
// each frame element on the way up. Transforms on a frame element or its
// ancestors are not applied: a transformed frame maps as if it were not.
func (p *Page) ClientToRoot(x, y float64) (float64, float64) {
	for depth := 0; p.host != nil && depth <= maxFrameDepth; depth++ {
		ox, oy, ok := p.host.parent.frameOrigin(p.host.el)
		if !ok {
			break
		}
		x, y = x+ox, y+oy
		p = p.host.parent
	}
	return x, y
}

// frameOrigin is the top-left corner of a frame element's content box in the
// viewport of this page.
func (p *Page) frameOrigin(id NodeID) (x, y float64, ok bool) {
	f := p.boxFragment(id)
	if f == nil {
		return 0, 0, false
	}
	r, ok := p.BoundingClientRect(id)
	if !ok {
		return 0, 0, false
	}
	return r.X + f.padL, r.Y + f.padT, true
}

// hasFrameElements reports whether the document has an iframe, object or
// embed element showing a nested document; the answer is kept until the next
// layout.
func (p *Page) hasFrameElements() bool {
	if p.tree == nil {
		return false
	}
	if p.fscanOK && p.fscanLayouts == p.layouts {
		return p.fscanHas
	}
	p.fscanOK, p.fscanLayouts, p.fscanHas = true, p.layouts, false
	if p.fdepth >= maxFrameDepth {
		return false
	}
	for i := 1; i < len(p.tree.nodes); i++ {
		n := &p.tree.nodes[i]
		if n.removed || n.kind != NodeElement || n.pseudo != PseudoNone || !isFrameTag(n.tag) {
			continue
		}
		if p.hasFrameDoc(NodeID(i)) {
			p.fscanHas = true
			break
		}
	}
	return p.fscanHas
}

// frameUnder finds the nested document under a point of this page: the page,
// its frame element, and the point in the nested viewport. child is nil when
// the point is over no frame.
func (p *Page) frameUnder(x, y float64) (child *Page, el NodeID, cx, cy float64) {
	p.Layout()
	if !p.hasFrameElements() {
		return nil, NoNode, 0, 0
	}
	res, ok := p.hitLocal(x, y)
	if !ok || res.Element == NoNode || !p.tree.valid(res.Element) || !isFrameTag(p.tree.nodes[res.Element].tag) {
		return nil, NoNode, 0, 0
	}
	f := p.boxFragment(res.Element)
	fd := p.frameDocOf(f, context.Background())
	if fd == nil {
		return nil, NoNode, 0, 0
	}
	cx, cy = res.LocalX-f.padL, res.LocalY-f.padT
	if cx < 0 || cy < 0 || cx >= f.contW || cy >= f.contH {
		return nil, NoNode, 0, 0
	}
	return fd.page, res.Element, cx, cy
}

// routeToChild runs an operation on a nested page and folds what it changed
// into the change the embedder reports.
func (p *Page) routeToChild(child *Page, op func()) {
	m := child.markFrame()
	op()
	c := child.changeSince(m)
	if c == ChangeRelayout || c == ChangePatch {
		c = ChangeRepaint // the embedder's display list holds the frame's items
	}
	if c > p.childChange {
		p.childChange = c
	}
}

// pointerFrames routes a pointer input that belongs to a nested document. It
// reports true when the embedder has nothing more to do with it.
func (p *Page) pointerFrames(in PointerInput) bool {
	st := p.in()
	leaving := in.Action == PointerLeave || in.Action == PointerCancel
	if st.pframe == NoNode && !p.hasFrameElements() {
		return false
	}
	var child *Page
	var el NodeID
	var cx, cy float64
	if st.pframe != NoNode {
		if fd := p.frames[st.pframe]; fd != nil && fd.page != nil && !leaving && fd.page.in().buttons != 0 {
			// A press that began in the frame keeps the pointer until the
			// buttons are released, as pointer capture does.
			if ox, oy, ok := p.frameOrigin(st.pframe); ok {
				child, el, cx, cy = fd.page, st.pframe, in.X-ox, in.Y-oy
			}
		}
	}
	if child == nil && !leaving {
		if _, popup := p.popupAt(in.X, in.Y); !popup {
			child, el, cx, cy = p.frameUnder(in.X, in.Y)
		}
	}
	if st.pframe != NoNode && (child == nil || el != st.pframe) {
		// The pointer left the frame the last input was in.
		if fd := p.frames[st.pframe]; fd != nil && fd.page != nil {
			old := fd.page
			p.routeToChild(old, func() { old.pointer(PointerInput{Action: PointerLeave, PointerType: in.PointerType}) })
		}
		st.pframe = NoNode
	}
	if child == nil {
		return false
	}
	st.pframe = el
	switch in.Action {
	case PointerMove:
		// The embedder sees the pointer enter and leave the frame element and
		// hover it, but no move events: those belong to the nested document.
		if st.hover != el {
			old := st.hover
			st.hover = el
			e := ptrEvent{in: in, button: -1, pointer: 1, buttons: st.buttons}
			p.crossing(old, el, e, 3)
			p.restyleInteraction()
		}
		st.inPage = true
	case PointerDown:
		p.focusFrame(el, child)
	}
	c := in
	c.X, c.Y = cx, cy
	p.routeToChild(child, func() { child.pointer(c) })
	return true
}

// focusFrame gives focus to the document of a frame element: the embedder's
// own focused element blurs and its window loses focus, the nested window
// gains it (HTML Standard section 6.6.4, focus update steps).
func (p *Page) focusFrame(el NodeID, child *Page) {
	st := p.in()
	if st.fframe == el {
		return
	}
	p.blurFrames()
	p.leavePage()
	st.fframe = el
	child.enterPage()
}

// blurFrames takes focus out of the nested document that holds it, if any.
func (p *Page) blurFrames() {
	st := p.in()
	if st.fframe == NoNode {
		return
	}
	el := st.fframe
	st.fframe = NoNode
	if fd := p.frames[el]; fd != nil && fd.page != nil {
		c := fd.page
		p.routeToChild(c, func() {
			c.blurFrames()
			c.leavePage()
		})
	}
	p.enterPage()
}

// focusedFrame returns the nested page that holds focus, or nil.
func (p *Page) focusedFrame() *Page {
	if p.forms == nil || p.forms.in == nil || p.forms.in.fframe == NoNode {
		return nil
	}
	if fd := p.frames[p.forms.in.fframe]; fd != nil {
		return fd.page
	}
	return nil
}

// isFrameStop reports whether an element is a place the sequential focus
// order passes through into a nested document.
func (p *Page) isFrameStop(n NodeID) bool {
	t := p.tree
	nd := &t.nodes[n]
	if nd.kind != NodeElement || nd.synth || !isFrameTag(nd.tag) || tabIndexOf(t, n) < 0 {
		return false
	}
	return p.hasFrameDoc(n) && p.visibleBox(n)
}

// enterFrame moves focus into the nested document of a frame element, to its
// first stop or, going backwards, its last. It reports false when the
// document has nothing to focus.
func (p *Page) enterFrame(el NodeID, back bool) bool {
	f := p.boxFragment(el)
	fd := p.frameDocOf(f, context.Background())
	if fd == nil {
		return false
	}
	child := fd.page
	order := child.tabOrder(true)
	if len(order) == 0 {
		return false
	}
	st := p.in()
	if st.fframe != el {
		p.blurFrames()
		p.leavePage()
		st.fframe = el
	}
	child.enterPage()
	n := order[0]
	if back {
		n = order[len(order)-1]
	}
	ok := false
	p.routeToChild(child, func() { ok = child.focusStop(n, back) })
	return ok
}

// focusStop focuses a stop of the sequential order: an element, or a frame
// element, whose nested document then takes the focus.
func (p *Page) focusStop(n NodeID, back bool) bool {
	if p.isFrameStop(n) && !p.Focusable(n) {
		return p.enterFrame(n, back)
	}
	sel := false
	if c := p.control(n); c != nil && c.kind == ckText {
		sel = true
	}
	return p.Focus(n, FocusOptions{FromKeyboard: true, SelectAll: sel})
}

// exitToEmbedder hands sequential focus from a nested document to the
// embedder, which goes on from the frame element.
func (p *Page) exitToEmbedder(back bool) {
	h := p.host
	p.blurFrames()
	p.leavePage()
	h.parent.in().fframe = NoNode
	h.parent.enterPage()
	h.parent.tabStepFrom(h.el, back)
}

// wheelFrames sends a wheel turn over a frame to its document. It reports
// whether the turn is used up: the document's listeners cancelled it or its
// scrollers moved. A turn the document cannot use chains to the embedder's
// scrollers from the frame element.
func (p *Page) wheelFrames(in WheelInput) (handled, consumed bool, el NodeID) {
	child, el, cx, cy := p.frameUnder(in.X, in.Y)
	if child == nil {
		return false, false, NoNode
	}
	c := in
	c.X, c.Y = cx, cy
	p.routeToChild(child, func() { consumed = child.wheel(c) })
	return true, consumed, el
}

// advanceFrames moves the clock of the nested documents to the embedder's.
func (p *Page) advanceFrames(ms float64) {
	for _, fd := range p.frameList() {
		fd.page.SetTime(ms)
	}
}
