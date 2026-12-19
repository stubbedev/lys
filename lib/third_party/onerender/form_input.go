package onerender

import (
	"math"
	"sort"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Clipboard is the host's clipboard. The page reads and writes it only for
// the copy, cut and paste commands.
type Clipboard interface {
	ReadText() string
	WriteText(s string)
}

type memClipboard struct{ s string }

func (m *memClipboard) ReadText() string   { return m.s }
func (m *memClipboard) WriteText(s string) { m.s = s }

// interaction is the page's live interaction state: focus, hover, the
// pointer, the open drop-down and the clock.
type interaction struct {
	focus NodeID
	// pframe is the frame element whose document the pointer is in, fframe the
	// one whose document holds focus.
	pframe, fframe NodeID
	focusKeyboard  bool // focus-visible by the way the element got focus
	hover, active  NodeID
	now            float64
	caretT         float64 // when the caret last became visible
	lastKey        bool    // the last input was from the keyboard
	clip           Clipboard
	// pointer
	buttons        int
	downT          float64
	downX          float64
	downY          float64
	downBtn        int
	clicks         int
	downTarget     NodeID
	inPage         bool // the mouse pointer is over the page
	touchDown      bool // a touch pointer is down
	touchTarget    NodeID
	touchX, touchY float64
	pageBlurred    bool   // focus left the page by Tab
	suppressMouse  bool   // a canceled pointerdown keeps mouse events away until release
	drag           NodeID // the text control a selection drag is in
	dragRange      NodeID // the range being dragged
	// drop-down
	open    NodeID
	hi      int
	typeBuf string
	typeT   float64
	// the value of a text control when it got focus, for its change event
	focusValue map[NodeID]string
	// options and limits
	dblInterval float64
	dblDist     float64
	opts        InputOptions
	lineAnchor  map[NodeID]int // listbox selection anchor
}

func (p *Page) in() *interaction {
	f := p.formsOf()
	if f.in == nil {
		f.in = &interaction{dblInterval: 500, dblDist: 5, opts: DefaultInputOptions(), lastKey: true, focusValue: map[NodeID]string{}, lineAnchor: map[NodeID]int{}, clip: &memClipboard{}}
	}
	return f.in
}

// SetClipboard sets the clipboard the copy, cut and paste commands use. The
// default is a private in-memory one.
func (p *Page) SetClipboard(c Clipboard) {
	if c != nil {
		p.in().clip = c
	}
}

// SetDoubleClick sets the interval in ms and the distance in px within
// which two presses make a double click (defaults 500 and 5).
func (p *Page) SetDoubleClick(interval, distance float64) {
	p.in().dblInterval, p.in().dblDist = interval, distance
}

// SetTime sets the host time in ms. It stamps events, drives the caret's
// blinking and moves transitions and animations, whose events are delivered
// before it returns; time never goes back.
func (p *Page) SetTime(ms float64) {
	in := p.in()
	if ms > in.now {
		in.now = ms
	}
	p.animAdvance()
	p.advanceFrames(in.now)
}

// Time returns the host time in ms.
func (p *Page) Time() float64 { return p.in().now }

// Advance moves the host clock forward by ms.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) Advance(ms float64) Change {
	m := p.markFrame()
	p.advance(ms)
	return p.changeSince(m)
}

func (p *Page) advance(ms float64) {
	if ms > 0 {
		p.in().now += ms
	}
	p.animAdvance()
	p.advanceFrames(p.in().now)
}

// Focused returns the focused element, or NoNode. While focus is inside the
// document of an iframe, object or embed, it is that frame element, as
// document.activeElement is; the nested page's own Focused names the element
// inside. Sequential navigation ([Page.KeyDown] with Tab) passes through the
// focusable elements of a nested document at the frame element's place in
// the order.
func (p *Page) Focused() NodeID {
	if p.forms == nil || p.forms.in == nil {
		return NoNode
	}
	if f := p.forms.in.fframe; f != NoNode {
		// The frame element stands for the focus inside its document.
		return f
	}
	return p.forms.in.focus
}

// styleInteraction folds the live interaction state into the style context.
func (p *Page) styleInteraction(ctx *onehtml.StyleContext) {
	if p.forms == nil || p.forms.in == nil || p.doc == nil {
		return
	}
	in := p.forms.in
	if in.focus != NoNode {
		ctx.Focus = p.DOMNode(in.focus)
		ctx.FocusSource = onehtml.FocusPointer
		if p.FocusVisible(in.focus) {
			ctx.FocusSource = onehtml.FocusKeyboard
		}
	}
	if in.hover != NoNode {
		ctx.Hover = p.DOMNode(in.hover)
	}
	if in.active != NoNode {
		ctx.Active = p.DOMNode(in.active)
	}
	var fs onehtml.FormStates
	ids := make([]NodeID, 0, len(p.forms.ctls))
	for id := range p.forms.ctls {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		c := p.forms.ctls[id]
		n := p.DOMNode(id)
		if !n.Valid() {
			continue
		}
		switch c.kind {
		case ckCheckbox, ckRadio:
			if c.checkedDirty {
				fs = fs.WithChecked(n, c.checked)
			}
			if c.indet {
				fs = fs.WithIndeterminate(n, true)
			} else if c.kind == ckCheckbox && c.indetDirty {
				fs = fs.WithIndeterminate(n, false)
			}
		case ckSelectMenu, ckSelectList:
			if c.selDirty {
				for i, o := range p.selectOptions(id) {
					on := false
					for _, s := range c.selSet {
						if s == i {
							on = true
						}
					}
					if od := p.DOMNode(o); od.Valid() {
						fs = fs.WithChecked(od, on)
					}
				}
			}
		}
	}
	ctx.Forms = fs
}

// restyleInteraction recomputes styles after the interaction state changed
// (hover, focus, checkedness).
func (p *Page) restyleInteraction() {
	if p.doc == nil || p.styles == nil {
		p.tree.dirty = true
		return
	}
	ns, touched, all := p.styles.WithInteraction(p.styleContext())
	if ns == nil {
		return
	}
	p.styles = ns
	if !all {
		// Pseudo-element rules can match on the state too, and the cascade
		// reports only changes of the element's own style.
		p.restyleTouched(touched, p.pseudoRules)
		return
	}
	var extra map[int]bool
	if p.pseudoRules {
		// Pseudo-element rules can match on the state too, and the cascade
		// reports only changes of the element's own style.
		extra = make(map[int]bool, len(p.domNode))
		for idx := 1; idx < len(p.domNode); idx++ {
			extra[idx] = true
		}
	}
	p.restyleChanged(false, extra)
}

// dispatchTrusted builds and dispatches an event the page made.
func (p *Page) dispatchTrusted(target NodeID, typ string, bubbles, cancelable bool, fill func(*Event)) bool {
	if p.evt == nil || p.evt.observer == nil && len(p.evt.byTarget) == 0 {
		return true
	}
	ev := &Event{Type: typ, Bubbles: bubbles, Cancelable: cancelable, Trusted: true, Composed: true, Time: p.in().now, iface: eventInterfaceOf(typ)}
	if fill != nil {
		fill(ev)
	}
	switch ev.iface {
	case "PointerEvent", "MouseEvent", "WheelEvent":
		// A host has no window position: screen coordinates sit a constant
		// offset from the client ones.
		ev.ScreenX, ev.ScreenY = ev.ClientX+100, ev.ClientY+200
	}
	return p.DispatchEvent(target, ev)
}

// controlOf maps a node to the control it belongs to: the node itself, or
// the control around an inner part.
func (p *Page) controlOf(id NodeID) NodeID {
	t := p.tree
	for n := id; n != NoNode && t.valid(n); n = t.nodes[n].parent {
		if !t.nodes[n].synth && p.control(n) != nil {
			switch p.control(n).kind {
			case ckOption, ckOptgroup:
				continue
			}
			return n
		}
	}
	return id
}

// Disabled reports whether a control is disabled: it has the disabled
// attribute or sits in a disabled fieldset, outside that fieldset's first
// legend (HTML Standard section 4.10.18.5).
func (p *Page) Disabled(id NodeID) bool {
	t := p.tree
	if !t.valid(id) {
		return false
	}
	switch t.nodes[id].tag {
	case "input", "button", "select", "textarea", "fieldset", "option", "optgroup":
	default:
		return false
	}
	if t.attrBool(id, "disabled") {
		return true
	}
	if t.nodes[id].tag == "option" {
		if g := t.nodes[id].parent; g != NoNode && t.nodes[g].tag == "optgroup" && t.attrBool(g, "disabled") {
			return true
		}
		if s := p.optionSelect(id); s != NoNode && t.attrBool(s, "disabled") {
			return true
		}
	}
	prev := id
	for a := t.nodes[id].parent; a != NoNode; prev, a = a, t.nodes[a].parent {
		if t.nodes[a].tag == "fieldset" && t.attrBool(a, "disabled") {
			// controls inside the first legend child stay enabled
			first := NoNode
			for ch := t.nodes[a].first; ch != NoNode; ch = t.nodes[ch].next {
				if t.nodes[ch].tag == "legend" && !t.nodes[ch].synth {
					first = ch
					break
				}
			}
			if first != NoNode && first == prev {
				continue
			}
			return true
		}
	}
	return false
}

func (p *Page) optionSelect(id NodeID) NodeID {
	t := p.tree
	for a := t.nodes[id].parent; a != NoNode; a = t.nodes[a].parent {
		if t.nodes[a].tag == "select" {
			return a
		}
	}
	return NoNode
}

// visibleBox reports whether an element has a box and is visible, which
// focusing needs.
func (p *Page) visibleBox(id NodeID) bool {
	p.Layout()
	if _, ok := p.BoundingClientRect(id); !ok {
		return false
	}
	for a := id; a != NoNode; a = p.tree.nodes[a].parent {
		if st := p.tree.nodes[a].style; st != nil && st.Visible != VisibilityVisible && a == id {
			return false
		}
	}
	return true
}

// Focusable reports whether an element can take focus: an enabled control,
// a link with an href, or an element with a tabindex, that is rendered.
func (p *Page) Focusable(id NodeID) bool {
	t := p.tree
	if !t.valid(id) || t.nodes[id].kind != NodeElement {
		return false
	}
	if p.Disabled(id) {
		return false
	}
	ok := false
	if c := p.control(id); c != nil {
		switch c.kind {
		case ckText, ckTextarea, ckButton, ckInputButton, ckCheckbox, ckRadio, ckRange, ckSelectMenu, ckSelectList:
			ok = true
		}
	}
	switch t.nodes[id].tag {
	case "a", "area":
		ok = ok || t.attrBool(id, "href")
	case "summary":
		ok = true
	}
	if _, has := t.Attr(id, "tabindex"); has {
		ok = true
	}
	return ok && p.visibleBox(id)
}

func tabIndexOf(t *Tree, id NodeID) int {
	if v, ok := t.Attr(id, "tabindex"); ok {
		v = trimHTMLSpace(v)
		neg := false
		if len(v) > 0 && (v[0] == '-' || v[0] == '+') {
			neg = v[0] == '-'
			v = v[1:]
		}
		if n, ok := hintNonNeg(v); ok && len(v) > 0 && v[0] >= '0' && v[0] <= '9' {
			if neg {
				return -n
			}
			return n
		}
	}
	return 0
}

// TabOrder returns the elements in sequential focus order (HTML Standard
// section 6.6.3): positive tabindex values ascending, then the rest in tree
// order; a radio button group is one stop, at its checked button.
func (p *Page) TabOrder() []NodeID { return p.tabOrder(false) }

// tabOrder is TabOrder, with the frame elements that lead into nested
// documents as stops when frames is set.
func (p *Page) tabOrder(frames bool) []NodeID {
	p.Layout()
	t := p.tree
	var pos, zero []NodeID
	var walk func(NodeID)
	stack := []NodeID{t.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !t.valid(n) {
			continue
		}
		if t.nodes[n].kind == NodeElement && !t.nodes[n].synth && (p.Focusable(n) || frames && p.isFrameStop(n)) {
			ti := tabIndexOf(t, n)
			if ti >= 0 {
				if ti > 0 {
					pos = append(pos, n)
				} else {
					zero = append(zero, n)
				}
			}
		}
		var kids []NodeID
		for ch := t.nodes[n].first; ch != NoNode; ch = t.nodes[ch].next {
			if !t.nodes[ch].synth {
				kids = append(kids, ch)
			}
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	_ = walk
	sort.SliceStable(pos, func(i, j int) bool { return tabIndexOf(t, pos[i]) < tabIndexOf(t, pos[j]) })
	all := append(pos, zero...)
	// radio groups: only the checked button (or the first, when none is
	// checked) is a stop
	var out []NodeID
	for _, n := range all {
		if c := p.control(n); c != nil && c.kind == ckRadio && p.radioGroupName(n) != "" {
			g := p.radioGroup(n)
			stop := NoNode
			for _, m := range g {
				if p.control(m).checked {
					stop = m
				}
			}
			if stop == NoNode {
				stop = g[0]
				for _, m := range g {
					if p.Focusable(m) {
						stop = m
						break
					}
				}
			}
			if n != stop {
				continue
			}
		}
		out = append(out, n)
	}
	return out
}

func (p *Page) radioGroupName(id NodeID) string {
	v, _ := p.tree.Attr(id, "name")
	return v
}

// formOwner returns the form element a control belongs to.
func (p *Page) formOwner(id NodeID) NodeID {
	t := p.tree
	if v, ok := t.Attr(id, "form"); ok && v != "" {
		for i := 1; i < len(t.nodes); i++ {
			if t.nodes[i].tag == "form" && !t.nodes[i].removed {
				if idv, _ := t.Attr(NodeID(i), "id"); idv == v {
					return NodeID(i)
				}
			}
		}
		return NoNode
	}
	for a := t.nodes[id].parent; a != NoNode; a = t.nodes[a].parent {
		if t.nodes[a].tag == "form" {
			return a
		}
	}
	return NoNode
}

// radioGroup returns the radio buttons in id's group in tree order: same
// form owner and name (HTML Standard section 4.10.5.1.18).
func (p *Page) radioGroup(id NodeID) []NodeID {
	name := p.radioGroupName(id)
	if name == "" {
		return []NodeID{id}
	}
	form := p.formOwner(id)
	var out []NodeID
	stack := []NodeID{p.tree.root}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if !p.tree.valid(n) {
			continue
		}
		if c := p.control(n); c != nil && c.kind == ckRadio && p.radioGroupName(n) == name && p.formOwner(n) == form {
			out = append(out, n)
		}
		var kids []NodeID
		for ch := p.tree.nodes[n].first; ch != NoNode; ch = p.tree.nodes[ch].next {
			kids = append(kids, ch)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	return out
}

// FocusOptions are the options of Focus.
type FocusOptions struct {
	// SelectAll also selects the control's text, as select() does.
	SelectAll bool
	// FromKeyboard marks focus reached by keyboard navigation, which shows
	// the focus ring on every control.
	FromKeyboard bool
	// FromPointer marks focus given by a pointer press.
	FromPointer bool
}

// Focus moves focus to an element (HTML Standard section 6.6.4, the focusing
// steps), firing blur, focusout, focus and focusin, and a change event on a
// text control that lost focus with an edited value. It reports whether the
// element is now focused. A script's focus() shows the focus ring on text
// controls, and on others only after a key press.
func (p *Page) Focus(id NodeID, opt FocusOptions) bool {
	p.refreshControls()
	if p.tree.valid(id) && isFrameTag(p.tree.nodes[id].tag) && p.hasFrameDoc(id) && !p.Focusable(id) {
		// Focusing a frame element focuses its document.
		if child := p.FrameDocument(id); child != nil {
			p.focusFrame(id, child)
			return true
		}
		return false
	}
	if !p.Focusable(id) {
		return false
	}
	in := p.in()
	if in.focus == id && in.fframe == NoNode {
		return true
	}
	p.blurFrames()
	old := in.focus
	if old != NoNode {
		p.blurNode(old, id)
	}
	in.focus = id
	switch {
	case opt.FromKeyboard:
		in.focusKeyboard = true
	case opt.FromPointer:
		in.focusKeyboard = false
	default:
		in.focusKeyboard = in.lastKey
	}
	in.caretT = in.now
	if c := p.control(id); c != nil && c.isTextEditable() {
		p.sel = nil // the selection moves into the control
		in.focusValue[id] = c.reported()
		if opt.SelectAll {
			c.setSel(0, utf16Len(c.value))
		}
	}
	p.dispatchTrusted(id, "focus", false, false, func(e *Event) { e.RelatedTarget = old })
	p.dispatchTrusted(id, "focusin", true, false, func(e *Event) { e.RelatedTarget = old })
	if c := p.control(id); c != nil && c.isTextEditable() {
		if opt.SelectAll && c.selA != c.selF {
			p.dispatchTrusted(id, "select", true, false, nil)
		}
		p.dispatchTrusted(id, "selectionchange", true, false, nil)
	}
	p.restyleInteraction()
	return in.focus == id
}

func (p *Page) blurNode(old, next NodeID) {
	in := p.in()
	if c := p.control(old); c != nil {
		if c.comp != nil {
			p.compositionEnd(old, c, "", false)
		}
		if c.isTextEditable() {
			if in.focusValue[old] != c.reported() {
				p.dispatchTrusted(old, "change", true, false, nil)
			}
			delete(in.focusValue, old)
		}
		if old == in.open {
			in.open = NoNode
		}
	}
	in.focus = NoNode
	p.dispatchTrusted(old, "blur", false, false, func(e *Event) { e.RelatedTarget = next })
	p.dispatchTrusted(old, "focusout", true, false, func(e *Event) { e.RelatedTarget = next })
}

// Blur removes focus from the focused element.
func (p *Page) Blur() {
	in := p.in()
	p.blurFrames()
	if in.focus == NoNode {
		return
	}
	old := in.focus
	p.blurNode(old, NoNode)
	p.restyleInteraction()
}

// ElementState is what a host may read about a form control's state.
type ElementState struct {
	// Value is the control's value (a select's selected option value).
	Value string
	// Checked, Indeterminate are the state of a checkbox or radio button.
	Checked, Indeterminate bool
	// SelectionStart and SelectionEnd are the selection in UTF-16 units.
	SelectionStart, SelectionEnd int
	// SelectedIndex is the selected option of a select, -1 for none;
	// SelectedIndexes lists all selected options.
	SelectedIndex   int
	SelectedIndexes []int
	// Open is true while a select's drop-down is open.
	Open bool
	// ScrollLeft and ScrollTop are the scroll offsets of a text control.
	ScrollLeft, ScrollTop float64
}

// State returns the state of a control; ok is false for other elements.
func (p *Page) State(id NodeID) (ElementState, bool) {
	p.refreshControls()
	c := p.control(id)
	if c == nil {
		return ElementState{}, false
	}
	s := ElementState{Value: c.reported(), Checked: c.checked, Indeterminate: c.indet, SelectedIndex: -1}
	switch c.kind {
	case ckText, ckTextarea:
		s.SelectionStart, s.SelectionEnd = c.selRange()
		s.ScrollLeft, s.ScrollTop = c.scrollL, c.scrollT
		if c.comp != nil {
			// the preedit text is part of the value while it is composed
			b := byteOffset(c.value, c.comp.at)
			s.Value = c.value[:b] + c.comp.text + c.value[b:]
			s.SelectionStart = c.comp.at + c.comp.caret
			s.SelectionEnd = s.SelectionStart
		}
	case ckSelectMenu, ckSelectList:
		opts := p.selectOptions(id)
		s.SelectedIndex = c.selIndex
		s.SelectedIndexes = append([]int(nil), c.selSet...)
		if c.selIndex >= 0 && c.selIndex < len(opts) {
			s.Value = p.optionValue(opts[c.selIndex])
		} else {
			s.Value = ""
		}
		s.Open = p.in().open == id
	}
	return s, true
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
