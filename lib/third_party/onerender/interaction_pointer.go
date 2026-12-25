package onerender

import "math"

// PointerAction says what a [PointerInput] does. The zero value is a move.
type PointerAction uint8

// The pointer actions.
const (
	// PointerMove moves the pointer; with a button held it drags.
	PointerMove PointerAction = iota
	// PointerDown presses a button.
	PointerDown
	// PointerUp releases a button.
	PointerUp
	// PointerCancel cancels the touch or pen in progress.
	PointerCancel
	// PointerLeave means the pointer left the window.
	PointerLeave
)

// PointerType is the kind of device a pointer is. The zero value is a mouse.
type PointerType uint8

// The pointer types, as the PointerEvent pointerType attribute names them.
const (
	PointerMouse PointerType = iota
	PointerTouch
	PointerPen
)

// PointerInput is one pointer event from the host. The zero value is a mouse
// move to (0, 0).
type PointerInput struct {
	// Action is what the pointer does.
	Action PointerAction
	// X and Y are the position in viewport px.
	X, Y float64
	// Button is the DOM button number (0 primary, 1 auxiliary, 2 secondary,
	// 3 back, 4 forward).
	Button int
	// Modifiers are the modifier keys held.
	Modifiers Modifiers
	// ClickCount, when not zero, is the click count of a "down"; zero
	// counts by the double-click interval and distance.
	ClickCount int
	// PointerType is the device kind; the zero value is a mouse.
	PointerType PointerType
}

// buttonMask is the bit of MouseEvent.buttons a button sets (UI Events
// section 3.5.1): the middle and secondary buttons swap places against
// the button numbers.
func buttonMask(b int) int {
	switch b {
	case 0:
		return 1
	case 1:
		return 4
	case 2:
		return 2
	case 3:
		return 8
	case 4:
		return 16
	}
	return 0
}

// ptrEvent describes the pointer event being made: the fields the page
// fills the same way for every pointer and mouse event of one input.
type ptrEvent struct {
	in       PointerInput
	button   int // MouseEvent.button for pointer events: -1 for a move
	detail   int
	related  NodeID
	pointer  int     // pointerId
	pressure float64 // pressure while the pointer is down
	buttons  int
}

// Under is the element a pointer at a point in viewport coordinates is over,
// NoNode where it is over none, and whether it is over text of that element.
func (p *Page) Under(x, y float64) (el NodeID, text bool) {
	if !p.opts.Whole && (x >= p.opts.Width || y >= p.opts.Height) {
		return NoNode, false
	}
	el, text = p.topmost(x, y)
	t := p.tree
	for el != NoNode && t.valid(el) && t.nodes[el].synth {
		el = t.nodes[el].parent
	}
	return el, text
}

func (p *Page) hitElement(x, y float64) NodeID {
	el, _ := p.Under(x, y)
	return el
}

func orBody(p *Page, id NodeID) NodeID {
	if id != NoNode {
		return id
	}
	return NodeDocument
}

// fireMouse dispatches a mouse event, or a pointer event for a type that
// starts with "pointer".
func (p *Page) fireMouse(typ string, target NodeID, e ptrEvent, bubbles, cancelable bool) bool {
	isPtr := len(typ) > 7 && typ[:7] == "pointer"
	return p.dispatchTrusted(target, typ, bubbles, cancelable, func(ev *Event) {
		in := e.in
		ev.ClientX, ev.ClientY = in.X, in.Y
		if !isPtr {
			// Browsers give the legacy mouse events whole-pixel coordinates;
			// pointer events keep the fraction (observed in browsers).
			ev.ClientX, ev.ClientY = math.Trunc(in.X), math.Trunc(in.Y)
		}
		ev.PageX, ev.PageY = ev.ClientX+p.scrollX, ev.ClientY+p.scrollY
		ev.Buttons, ev.Modifiers = e.buttons, in.Modifiers
		ev.RelatedTarget = e.related
		if ev.RelatedTarget == 0 {
			ev.RelatedTarget = NoNode
		}
		if isPtr {
			ev.Button = e.button
			ev.PointerID, ev.IsPrimary, ev.PointerType, ev.Pressure = e.pointer, true, in.PointerType.String(), e.pressure
			return
		}
		ev.Button = 0
		if e.button >= 0 {
			ev.Button = e.button
		}
		ev.Detail = e.detail
	})
}

// ancestors returns an element and its ancestors, innermost first.
func (p *Page) ancestors(id NodeID) []NodeID {
	var out []NodeID
	t := p.tree
	for n := id; n != NoNode && t.valid(n) && len(out) < 4096; n = t.nodes[n].parent {
		if t.nodes[n].synth {
			continue
		}
		out = append(out, n)
	}
	if id != NoNode {
		// The document is the outermost ancestor: it gets enter and leave
		// events too, though browsers' recorders usually skip them.
		out = append(out, NodeDocument)
	}
	return out
}

// crossing dispatches the events of the pointer moving from one element to
// another (UI Events section 3.6, mouse event order; Pointer Events section
// 9.1): out and leave at the old element and the ancestors the new one is not
// inside, then over and enter at the new element and its ancestors the old one
// was not inside. kinds is 1 for pointer events, 2 for mouse events, 3 for both. The pointer events of each pair come before the mouse events
// (observed in browsers). A moving pointer ends with a move event.
func (p *Page) crossing(from, to NodeID, e ptrEvent, kinds int) {
	if from == to {
		return
	}
	oldChain, newChain := p.ancestors(from), p.ancestors(to)
	inNew := map[NodeID]bool{}
	for _, n := range newChain {
		inNew[n] = true
	}
	inOld := map[NodeID]bool{}
	for _, n := range oldChain {
		inOld[n] = true
	}
	var leaves, enters []NodeID
	for _, n := range oldChain {
		if !inNew[n] {
			leaves = append(leaves, n)
		}
	}
	for i := len(newChain) - 1; i >= 0; i-- {
		if !inOld[newChain[i]] {
			enters = append(enters, newChain[i])
		}
	}
	for pass := 0; pass < 2; pass++ {
		if kinds&(1<<pass) == 0 {
			continue
		}
		pre, outT, leaveT, overT, enterT := "pointer", "pointerout", "pointerleave", "pointerover", "pointerenter"
		if pass == 1 {
			pre, outT, leaveT, overT, enterT = "mouse", "mouseout", "mouseleave", "mouseover", "mouseenter"
		}
		_ = pre
		if from != NoNode {
			ev := e
			ev.related = to
			p.fireMouse(outT, from, ev, true, true)
			for _, n := range leaves {
				p.fireMouse(leaveT, n, ev, false, false)
			}
		}
		if to != NoNode {
			ev := e
			ev.related = from
			p.fireMouse(overT, to, ev, true, true)
			for _, n := range enters {
				p.fireMouse(enterT, n, ev, false, false)
			}
		}
	}
}

// Pointer delivers a pointer event: movement, a press or a release. The page
// dispatches the pointer events and then the compatibility mouse events (UI
// Events section 3.6; Pointer Events section 9). A press focuses the control
// under it, places the caret, changes a slider, opens a drop-down or selects
// a listbox row; the release that follows on the same element is a click,
// which activates checkboxes, radio buttons and buttons. A touch pointer
// makes its mouse events when it lifts.
//
// Input over an iframe, object or embed that shows a document belongs to that
// document (see [Page.FrameDocument]): its elements get the events with
// coordinates in its own viewport and a press focuses it. The embedder sees
// the pointer enter, leave and hover the frame element, and no other pointer
// event for input inside the frame, as in the DOM an event does not propagate
// out of its document. A press that began inside a frame stays with it until
// the buttons are released.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) Pointer(in PointerInput) Change {
	m := p.markFrame()
	p.pointer(in)
	return p.changeSince(m)
}

func (p *Page) pointer(in PointerInput) {
	if p.pointerFrames(in) {
		return
	}
	st := p.in()
	st.lastKey = false
	touch := in.PointerType != PointerMouse
	e := ptrEvent{in: in, button: -1, pointer: 1, buttons: st.buttons}
	if touch {
		e.pointer = 2
	} else if st.buttons != 0 {
		e.pressure = 0.5
	}
	switch in.Action {
	case PointerLeave, PointerCancel:
		if touch {
			if in.Action == PointerCancel && st.touchDown {
				t := st.touchTarget
				st.touchDown, st.buttons, e.buttons = false, 0, 0
				e.in.X, e.in.Y = st.touchX, st.touchY
				p.fireMouse("pointercancel", t, e, true, false)
				p.touchLeave(t, e)
			}
			st.active = NoNode
			return
		}
		// the pointer leaves the window: browsers report it at (-1, -1)
		e.in.X, e.in.Y = -1, -1
		if st.hover != NoNode {
			old := st.hover
			st.hover = NoNode
			p.crossing(old, NoNode, e, 3)
			p.restyleInteraction()
		}
		st.active = NoNode
		st.inPage = false
	case PointerMove:
		if popup, ok := p.popupAt(in.X, in.Y); ok {
			st.hi = popup
			return
		}
		t := p.hitElement(in.X, in.Y)
		if touch {
			if st.touchDown {
				e.pressure = 1
				p.fireMouse("pointermove", st.hoverPtr(), e, true, true)
			}
			return
		}
		if t != st.hover {
			old := st.hover
			st.hover = t
			p.crossing(old, t, e, 3)
			p.restyleInteraction()
		}
		st.inPage = t != NoNode
		if t == NoNode {
			return
		}
		p.fireMouse("pointermove", t, e, true, true)
		if !st.suppressMouse {
			p.fireMouse("mousemove", t, e, true, true)
		}
		if p.sel != nil && p.sel.dragging {
			if st.buttons&1 == 0 {
				p.sel.dragging = false
			} else {
				p.dragDocSelection(in)
			}
		}
		if st.drag != NoNode {
			if c := p.control(st.drag); c != nil {
				p.trackSelection(st.drag, c, func() { p.dragSelect(in) })
			}
		}
		if st.dragRange != NoNode {
			p.rangeFromPointer(st.dragRange, in.X, true)
		}
	case PointerDown:
		p.pointerDown(in, e, touch)
	case PointerUp:
		p.pointerUp(in, e, touch)
	}
}

// hoverPtr is the element a touch is on, the one it went down on.
func (in *interaction) hoverPtr() NodeID { return in.touchTarget }

// touchLeave dispatches the out and leave events of a touch pointer that is
// removed: the pointer leaves the whole page, so every ancestor gets a leave
// event.
func (p *Page) touchLeave(from NodeID, e ptrEvent) {
	e.related = NoNode
	p.fireMouse("pointerout", from, e, true, true)
	for _, n := range p.ancestors(from) {
		p.fireMouse("pointerleave", n, e, false, false)
	}
}

func (p *Page) pointerDown(in PointerInput, e ptrEvent, touch bool) {
	st := p.in()
	// A press outside every frame takes focus back from a nested document.
	p.blurFrames()
	// an open drop-down takes the press first
	if st.open != NoNode && !touch {
		if row, ok := p.popupAt(in.X, in.Y); ok {
			sel := st.open
			p.chooseOption(sel, row)
			st.open = NoNode
			return
		}
		st.open = NoNode
	}
	t := p.hitElement(in.X, in.Y)
	count := in.ClickCount
	if count == 0 {
		if st.clicks > 0 && in.Button == st.downBtn && st.now-st.downT <= st.dblInterval && math.Abs(in.X-st.downX) <= st.dblDist && math.Abs(in.Y-st.downY) <= st.dblDist {
			count = st.clicks + 1
		} else {
			count = 1
		}
	}
	st.clicks, st.downT, st.downX, st.downY, st.downBtn = count, st.now, in.X, in.Y, in.Button
	st.buttons |= buttonMask(in.Button)
	e.buttons = st.buttons
	e.button = in.Button
	e.pressure = 0.5
	if touch {
		e.pressure = 1
	}
	if t == NoNode {
		st.downTarget = NoNode
		return
	}
	if touch {
		// A touch pointer appears under the finger: over and enter, then down.
		st.touchDown, st.touchTarget, st.touchX, st.touchY = true, t, in.X, in.Y
		p.crossing(NoNode, t, e, 1)
		st.downTarget, st.active = t, t
		p.fireMouse("pointerdown", t, e, true, true)
		p.restyleInteraction()
		return
	}
	if t != st.hover {
		old := st.hover
		st.hover = t
		p.crossing(old, t, e, 3)
	}
	st.inPage = true
	st.downTarget = t
	st.active = t
	st.suppressMouse = false
	if !p.fireMouse("pointerdown", t, e, true, true) {
		// a canceled pointerdown keeps the compatibility mouse events away
		// until the button is released (Pointer Events section 9.1)
		st.suppressMouse = true
	}
	e.detail = count
	allowed := true
	if !st.suppressMouse {
		allowed = p.fireMouse("mousedown", t, e, true, true)
	}
	if in.Button == 2 {
		e.detail = 0
		p.fireMouse("contextmenu", t, e, true, true)
		e.detail = count
	}
	p.restyleInteraction()
	if !allowed || in.Button != 0 {
		return
	}
	p.pressDefault(t, in, count)
}

// pressDefault runs the default action of a primary press (UI Events
// section 3.6, mousedown): focus the nearest focusable element, then the
// control's own press behaviour.
func (p *Page) pressDefault(t NodeID, in PointerInput, count int) {
	st := p.in()
	var f NodeID
	for n := t; n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		if p.Focusable(n) {
			f = n
			break
		}
	}
	if f == NoNode {
		p.Blur()
	} else if st.focus != f {
		p.Focus(f, FocusOptions{FromPointer: true})
	}
	ctl := p.controlOf(t)
	c := p.control(ctl)
	if c == nil {
		p.pressDocument(t, in, count)
		return
	}
	if c.isTextEditable() {
		p.sel = nil
	}
	if p.Disabled(ctl) {
		return
	}
	switch c.kind {
	case ckText, ckTextarea:
		p.trackSelection(ctl, c, func() { p.pressText(ctl, c, in, count) })
	case ckRange:
		st.dragRange = ctl
		p.rangeFromPointer(ctl, in.X, false)
	case ckSelectMenu:
		if st.open == ctl {
			st.open = NoNode
		} else {
			st.open = ctl
			st.hi = c.selIndex
			if st.hi < 0 {
				st.hi = 0
			}
		}
	case ckSelectList:
		p.pressListbox(ctl, c, t, in)
	}
}

func (p *Page) pointerUp(in PointerInput, e ptrEvent, touch bool) {
	st := p.in()
	t := p.hitElement(in.X, in.Y)
	st.buttons &^= buttonMask(in.Button)
	e.buttons = st.buttons
	e.button = in.Button
	e.pressure = 0
	down := st.downTarget
	st.downTarget = NoNode
	if touch {
		p.touchUp(in, e, t, down)
		return
	}
	if t != st.hover && t != NoNode {
		old := st.hover
		st.hover = t
		p.crossing(old, t, e, 3)
	}
	if t == NoNode {
		t = down
	}
	target := orBody(p, t)
	p.fireMouse("pointerup", target, e, true, true)
	e.detail = st.clicks
	if !st.suppressMouse {
		p.fireMouse("mouseup", target, e, true, true)
	}
	if p.sel != nil {
		p.sel.dragging = false
	}
	drag, rg := st.drag, st.dragRange
	st.drag, st.dragRange = NoNode, NoNode
	st.active = NoNode
	if rg != NoNode {
		p.dispatchTrusted(rg, "change", true, false, nil)
	}
	_ = drag
	if !st.suppressMouse && t != NoNode && down != NoNode {
		p.clickTarget(in, e, t, down)
	}
	st.suppressMouse = false
	p.restyleInteraction()
}

// clickTarget sends the click of a press and release: to the nearest common
// ancestor of the two elements (UI Events section 3.6, click).
func (p *Page) clickTarget(in PointerInput, e ptrEvent, t, down NodeID) {
	ct := t
	if down != t {
		ct = NoNode
		for a := down; a != NoNode && p.tree.valid(a); a = p.tree.nodes[a].parent {
			if isAncestorOrSelf(p.tree, a, t) {
				ct = a
				break
			}
		}
	}
	if ct == NoNode {
		return
	}
	st := p.in()
	if in.Button == 0 {
		p.clickAt(ct, in, e, st.clicks)
	} else {
		e.detail = st.clicks
		p.fireMouse("auxclick", ct, e, true, true)
		if in.Button == 1 {
			// On Linux a middle click pastes the primary selection, so the page
			// sees a paste event (observed in browsers).
			p.dispatchTrusted(ct, "paste", true, true, nil)
		}
	}
}

// touchUp ends a touch: pointerup, the pointer's removal, then the mouse
// events a tap makes (Pointer Events section 9.1; observed in browsers).
func (p *Page) touchUp(in PointerInput, e ptrEvent, t, down NodeID) {
	st := p.in()
	target := st.touchTarget
	if target == NoNode {
		target = orBody(p, t)
	}
	st.touchDown = false
	p.fireMouse("pointerup", target, e, true, true)
	p.touchLeave(target, e)
	st.active = NoNode
	if t == NoNode || down == NoNode {
		return
	}
	// compatibility mouse events: the mouse arrives, moves, presses, releases
	m := e
	m.pointer, m.button, m.pressure = 1, 0, 0
	m.in.PointerType = PointerMouse
	m.buttons = 0
	old := st.hover
	st.hover = t
	p.crossing(old, t, m, 2)
	p.fireMouse("mousemove", t, m, true, true)
	m.buttons = buttonMask(0)
	m.detail = st.clicks
	if m.detail == 0 {
		m.detail = 1
	}
	allowed := p.fireMouse("mousedown", t, m, true, true)
	if allowed {
		p.pressDefault(t, PointerInput{Action: PointerDown, X: in.X, Y: in.Y, ClickCount: m.detail}, m.detail)
	}
	m.buttons = 0
	p.fireMouse("mouseup", t, m, true, true)
	p.drag0()
	ct := t
	if down != t {
		ct = down
	}
	p.clickAt(ct, in, m, m.detail)
	p.restyleInteraction()
}

func (p *Page) drag0() {
	st := p.in()
	st.drag, st.dragRange = NoNode, NoNode
}

// clickAt dispatches a click (and dblclick) and runs the default action.
func (p *Page) clickAt(target NodeID, in PointerInput, e ptrEvent, count int) {
	ctl := p.controlOf(target)
	if c := p.control(ctl); c != nil && p.Disabled(ctl) && c.kind != ckOption {
		return
	}
	e.detail = count
	if !p.fireMouse("click", target, e, true, true) {
		return
	}
	p.clickFrom = &e
	p.clickDefault(target, true)
	p.clickFrom = nil
	if count == 2 {
		p.fireMouse("dblclick", target, e, true, true)
	}
}
