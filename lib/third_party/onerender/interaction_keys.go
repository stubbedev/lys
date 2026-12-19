package onerender

import "math"

// KeyInput is a key event from the host.
type KeyInput struct {
	// Key is the KeyboardEvent.key value, Code the key's code.
	Key, Code string
	// Modifiers are the modifier keys held.
	Modifiers Modifiers
	// Repeat marks an auto-repeated press; Location is the key's location
	// (UI Events section 3.7.3: 0 standard, 1 left, 2 right, 3 numpad).
	Repeat   bool
	Location int
}

// keyTarget is where key events go: the focused element, else the body (or
// the root element of a document with none).
func (p *Page) keyTarget() NodeID {
	if f := p.in().focus; f != NoNode {
		return f
	}
	t := p.tree
	if t.valid(t.root) {
		for ch := t.nodes[t.root].first; ch != NoNode; ch = t.nodes[ch].next {
			if t.nodes[ch].tag == "body" && !t.nodes[ch].synth {
				return ch
			}
		}
	}
	if t.valid(t.root) {
		return t.root
	}
	return NodeDocument
}

// KeyDown delivers a key press. The page dispatches keydown at the focused
// element (or the body) and, unless a listener cancels it, keypress for a key
// that makes a character and then does what the key does: moves focus on Tab,
// edits text, toggles a checkbox or radio button, steps a slider, changes a
// select's selection, scrolls the page, and so on (UI Events section 3.7).
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) KeyDown(k KeyInput) Change {
	m := p.markFrame()
	p.keyDown(k)
	return p.changeSince(m)
}

func (p *Page) keyDown(k KeyInput) {
	if c := p.focusedFrame(); c != nil {
		// Keys go to the document that holds focus.
		p.routeToChild(c, func() { c.keyDown(k) })
		return
	}
	st := p.in()
	st.lastKey = true
	if k.Code == "" {
		k.Code = defaultCode(k.Key)
	}
	target := p.keyTarget()
	fill := func(e *Event) {
		e.Key, e.Code, e.Modifiers, e.Repeat, e.Location = k.Key, k.Code, k.Modifiers, k.Repeat, k.Location
		e.IsComposing = p.composing(st.focus)
	}
	ok := p.dispatchTrusted(target, "keydown", true, true, fill)
	p.restyleInteraction()
	if !ok {
		return
	}
	if c := p.control(st.focus); c != nil && c.comp != nil {
		return // keys during a composition belong to the input method
	}
	if makesCharacter(k) && !p.dispatchTrusted(target, "keypress", true, true, fill) {
		return
	}
	p.keyDefault(k)
}

// makesCharacter reports whether a key press produces a character, and so a
// keypress event: a one-character key without Control, Alt or Meta, and
// Enter.
func makesCharacter(k KeyInput) bool {
	if k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return false
	}
	return k.Key == "Enter" || len([]rune(k.Key)) == 1
}

func (p *Page) composing(id NodeID) bool {
	c := p.control(id)
	return c != nil && c.comp != nil
}

// KeyUp delivers a key release (and the activation a Space or Enter key
// performs on release).
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) KeyUp(k KeyInput) Change {
	m := p.markFrame()
	p.keyUp(k)
	return p.changeSince(m)
}

func (p *Page) keyUp(k KeyInput) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.keyUp(k) })
		return
	}
	st := p.in()
	if k.Code == "" {
		k.Code = defaultCode(k.Key)
	}
	ok := p.dispatchTrusted(p.keyTarget(), "keyup", true, true, func(e *Event) {
		e.Key, e.Code, e.Modifiers, e.Location = k.Key, k.Code, k.Modifiers, k.Location
		e.IsComposing = p.composing(st.focus)
	})
	if !ok || st.focus == NoNode {
		return
	}
	c := p.control(st.focus)
	if c == nil || k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return
	}
	if k.Key == " " {
		switch c.kind {
		case ckCheckbox, ckRadio, ckButton, ckInputButton:
			if !(c.kind == ckRadio && c.checked) {
				p.Activate(st.focus)
			}
		}
	}
}

func (p *Page) keyDefault(k KeyInput) {
	if k.Key == "Tab" && k.Modifiers&(ModControl|ModAlt|ModMeta) == 0 {
		p.tabFocus(k.Modifiers&ModShift != 0)
		return
	}
	if p.controlKey(k) {
		return
	}
	if k.Modifiers&(ModControl|ModMeta) != 0 && k.Modifiers&(ModAlt|ModShift) == 0 {
		switch k.Key {
		case "a", "A":
			p.SelectAll()
			return
		case "c", "C":
			p.Copy()
			return
		}
	}
	p.keyScroll(k)
}

// keyScroll scrolls with a key the focused element did not use: the arrows by
// one line, PageUp, PageDown and Space by a page, Home and End to the ends.
// The nearest scroll container of the focused element scrolls first and what
// it cannot scroll passes to its ancestors, ending at the viewport.
func (p *Page) keyScroll(k KeyInput) {
	if k.Modifiers&(ModControl|ModAlt|ModMeta) != 0 {
		return
	}
	opt := p.in().opts
	var dxLine, dyLine, dyPage float64
	toEnd := 0
	switch k.Key {
	case "ArrowDown":
		dyLine = 1
	case "ArrowUp":
		dyLine = -1
	case "ArrowRight":
		dxLine = 1
	case "ArrowLeft":
		dxLine = -1
	case "PageDown":
		dyPage = 1
	case "PageUp":
		dyPage = -1
	case " ":
		dyPage = 1
		if k.Modifiers&ModShift != 0 {
			dyPage = -1
		}
	case "Home":
		toEnd = -1
	case "End":
		toEnd = 1
	default:
		return
	}
	if (k.Key == "Home" || k.Key == "End" || k.Key == " ") && k.Modifiers&ModShift != 0 && k.Key != " " {
		return
	}
	for n := p.keyTarget(); n != NoNode && p.tree.valid(n); n = p.tree.nodes[n].parent {
		f := p.boxFragment(n)
		if f == nil || f.scr == nil {
			continue
		}
		sd := f.scr
		ox, oy := p.scrollOf(n, sd)
		var nx, ny float64 = ox, oy
		switch {
		case toEnd != 0 && sd.userY:
			if toEnd < 0 {
				ny = sd.loY
			} else {
				ny = sd.hiY
			}
		case dyPage != 0 && sd.userY:
			ny = oy + float64(dyPage*math.Round(opt.PageScrollFraction*sd.ch))
		case dyLine != 0 && sd.userY:
			ny = oy + float64(dyLine*opt.LineScrollPixels)
		case dxLine != 0 && sd.userX:
			nx = ox + float64(dxLine*opt.LineScrollPixels)
		}
		ny, nx = sd.clampY(ny), sd.clampX(nx)
		if nx == ox && ny == oy {
			continue
		}
		p.scrollToRaw(n, nx, ny)
		p.snapAfterScroll(n, nx-ox, ny-oy, true)
		return
	}
	p.keyScrollRoot(dxLine, dyLine, dyPage, toEnd, opt)
}

// keyScrollRoot scrolls the viewport when no element above the focus could.
func (p *Page) keyScrollRoot(dxLine, dyLine, dyPage float64, toEnd int, opt InputOptions) {
	root := p.tree.root
	f := p.boxFragment(root)
	if f == nil || f.scr == nil {
		return
	}
	sd := f.scr
	ox, oy := p.scrollOf(root, sd)
	nx, ny := ox, oy
	switch {
	case toEnd != 0 && sd.userY:
		if toEnd < 0 {
			ny = sd.loY
		} else {
			ny = sd.hiY
		}
	case dyPage != 0 && sd.userY:
		ny = oy + float64(dyPage*math.Round(opt.PageScrollFraction*sd.ch))
	case dyLine != 0 && sd.userY:
		ny = oy + float64(dyLine*opt.LineScrollPixels)
	case dxLine != 0 && sd.userX:
		nx = ox + float64(dxLine*opt.LineScrollPixels)
	}
	ny, nx = sd.clampY(ny), sd.clampX(nx)
	if nx != ox || ny != oy {
		p.scrollToRaw(root, nx, ny)
		p.snapAfterScroll(root, nx-ox, ny-oy, true)
	}
}

// tabFocus moves sequential focus (HTML Standard section 6.6.3). Leaving the
// first or last stop takes focus out of the page, which the window sees as a
// blur; the next Tab comes back in. With InputOptions.WrapTabNavigation the
// ends wrap round instead.
func (p *Page) tabFocus(back bool) { p.tabStepFrom(p.in().focus, back) }

// tabStepFrom moves focus to the next stop after an element (or the previous
// one when back is set), going through the nested documents of frame elements
// on the way. A nested document that runs out of stops hands the step to its
// embedder.
func (p *Page) tabStepFrom(from NodeID, back bool) {
	st := p.in()
	order := p.tabOrder(true)
	if len(order) == 0 {
		if p.host != nil {
			p.exitToEmbedder(back)
		}
		return
	}
	cur := -1
	for i, n := range order {
		if n == from {
			cur = i
		}
	}
	if cur < 0 && from != NoNode {
		// a focus outside the order (a radio group member): continue from its
		// position in tree order
		cur = p.insertionIndex(order, from, back)
	}
	for steps := 0; steps <= len(order); steps++ {
		var next int
		switch {
		case cur < 0 && !back:
			next = 0
		case cur < 0:
			next = len(order) - 1
		case back:
			next = cur - 1
		default:
			next = cur + 1
		}
		if next < 0 || next >= len(order) {
			if st.opts.WrapTabNavigation {
				next = (next + len(order)) % len(order)
			} else {
				if p.host != nil {
					p.exitToEmbedder(back)
					return
				}
				p.leavePage()
				if !back {
					return
				}
				// Backwards, the browser's own controls hand focus straight back
				// to the last stop (observed in headless browsers).
				next = len(order) - 1
			}
		}
		p.enterPage()
		if p.focusStop(order[next], back) {
			return
		}
		// A frame with nothing to focus is passed over.
		cur = next
	}
}

// leavePage takes focus out of the page: the focused element blurs and the
// window loses focus.
func (p *Page) leavePage() {
	st := p.in()
	p.Blur()
	if !st.pageBlurred {
		st.pageBlurred = true
		p.dispatchTrusted(NodeWindow, "blur", false, false, nil)
	}
}

// enterPage gives the window focus back when the page had lost it.
func (p *Page) enterPage() {
	st := p.in()
	if st.pageBlurred {
		st.pageBlurred = false
		p.dispatchTrusted(NodeWindow, "focus", false, false, nil)
	}
}

// trackSelection runs an operation on a text control's selection and, when
// the selection changed, dispatches the events that follow: select for a
// non-empty selection and selectionchange (UI Events; HTML Standard section
// 4.10.5.5).
func (p *Page) trackSelection(id NodeID, c *ctl, op func()) {
	a0, f0 := c.selA, c.selF
	op()
	if c.selA == a0 && c.selF == f0 {
		return
	}
	if c.selA != c.selF {
		p.dispatchTrusted(id, "select", true, false, nil)
	}
	p.dispatchTrusted(id, "selectionchange", true, false, nil)
}
