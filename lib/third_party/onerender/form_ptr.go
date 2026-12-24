package onerender

import (
	"math"
	"sort"
	"strings"
)

func isAncestorOrSelf(t *Tree, anc, n NodeID) bool {
	for a := n; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		if a == anc {
			return true
		}
	}
	return false
}

// Hovered, Active and FocusVisible report the interaction pseudo-classes of
// an element.
func (p *Page) Hovered(id NodeID) bool {
	in := p.in()
	return in.hover != NoNode && isAncestorOrSelf(p.tree, id, in.hover)
}

// Active reports whether :active matches an element.
func (p *Page) Active(id NodeID) bool {
	in := p.in()
	return in.active != NoNode && isAncestorOrSelf(p.tree, id, in.active)
}

// FocusVisible reports whether :focus-visible matches an element.
func (p *Page) FocusVisible(id NodeID) bool {
	in := p.in()
	if in.focus != id || id == NoNode {
		return false
	}
	if in.focusKeyboard {
		return true
	}
	// A press focuses a text field or a listbox with the ring visible:
	// they take keyboard input (observed in browsers).
	c := p.control(id)
	return c != nil && (c.isTextEditable() || c.kind == ckSelectList)
}

// Activate does what element.click() does: it dispatches a click with no
// pointer events and runs the element's activation behaviour.
func (p *Page) Activate(id NodeID) {
	p.refreshControls()
	if !p.tree.valid(id) {
		return
	}
	ctl := p.controlOf(id)
	if c := p.control(ctl); c != nil && p.Disabled(ctl) {
		return
	}
	pre := p.preActivate(ctl)
	ok := p.dispatchTrusted(id, "click", true, true, func(e *Event) {
		e.Trusted = false
		if from := p.clickFrom; from != nil {
			// a click a label forwards keeps the position and modifiers of the
			// click that caused it
			e.ClientX, e.ClientY = math.Trunc(from.in.X), math.Trunc(from.in.Y)
			e.PageX, e.PageY = e.ClientX+p.scrollX, e.ClientY+p.scrollY
			e.Modifiers = from.in.Modifiers
			e.Detail = from.detail
		}
	})
	p.postActivate(ctl, pre, ok)
	if ok {
		p.clickDefault(id, false)
	}
}

type activation struct {
	checked, indet bool
	group          []NodeID
	prev           []bool
	kind           ctlKind
}

// preActivate runs the legacy-pre-activation behaviour: a checkbox or radio
// button changes before click listeners run and is put back when one
// cancels the click (HTML Standard section 4.10.5.1.15).
func (p *Page) preActivate(id NodeID) *activation {
	c := p.control(id)
	if c == nil || (c.kind != ckCheckbox && c.kind != ckRadio) {
		return nil
	}
	a := &activation{checked: c.checked, indet: c.indet, kind: c.kind}
	switch c.kind {
	case ckCheckbox:
		c.checked = !c.checked
		c.indet = false
		c.indetDirty = true
		c.checkedDirty = true
	case ckRadio:
		a.group = p.radioGroup(id)
		for _, m := range a.group {
			a.prev = append(a.prev, p.control(m).checked)
		}
		for _, m := range a.group {
			mc := p.control(m)
			mc.checked = m == id
			mc.checkedDirty = true
		}
	}
	return a
}

func (p *Page) postActivate(id NodeID, a *activation, ok bool) {
	if a == nil {
		return
	}
	c := p.control(id)
	if !ok {
		c.checked, c.indet = a.checked, a.indet
		for i, m := range a.group {
			p.control(m).checked = a.prev[i]
		}
	} else {
		changed := a.kind == ckCheckbox || !a.checked
		if changed {
			p.dispatchTrusted(id, "input", true, false, nil)
			p.dispatchTrusted(id, "change", true, false, nil)
		}
	}
	p.restyleInteraction()
}

// clickDefault runs what a click does to the element it reached.
func (p *Page) clickDefault(target NodeID, fromPointer bool) {
	t := p.tree
	ctl := p.controlOf(target)
	c := p.control(ctl)
	if fromPointer && c != nil {
		switch c.kind {
		case ckCheckbox, ckRadio:
			pre := p.preActivate(ctl)
			// the click already ran; apply the activation after it, as the
			// listeners could not see the change (pointer clicks run
			// pre-activation before dispatch in browsers, so this path is
			// only taken for synthesized ordering)
			p.postActivate(ctl, pre, true)
			return
		}
	}
	if c != nil {
		switch c.kind {
		case ckButton, ckInputButton:
			p.buttonActivation(ctl, c)
			return
		}
	}
	// a label forwards the click to its control
	for a := target; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		if t.nodes[a].tag == "label" {
			if lc := p.labelControl(a); lc != NoNode && lc != ctl && !isAncestorOrSelf(t, lc, target) {
				if p.Focusable(lc) {
					p.Focus(lc, FocusOptions{FromPointer: fromPointer})
				}
				p.Activate(lc)
			}
			return
		}
	}
}

// labelControl returns the control a label labels: its for attribute's
// target, else its first labelable descendant.
func (p *Page) labelControl(label NodeID) NodeID {
	t := p.tree
	labelable := func(n NodeID) bool {
		switch t.nodes[n].tag {
		case "input":
			return inputType(t, n) != "hidden"
		case "button", "select", "textarea", "meter", "progress":
			return true
		}
		return false
	}
	if v, ok := t.Attr(label, "for"); ok {
		for i := 1; i < len(t.nodes); i++ {
			n := NodeID(i)
			if !t.nodes[n].removed && t.nodes[n].kind == NodeElement && !t.nodes[n].synth {
				if id, _ := t.Attr(n, "id"); id == v && isAncestorOrSelf(t, t.root, n) {
					if labelable(n) {
						return n
					}
					return NoNode
				}
			}
		}
		return NoNode
	}
	stack := []NodeID{}
	for ch := t.nodes[label].last; ch != NoNode; ch = t.nodes[ch].prev {
		stack = append(stack, ch)
	}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.nodes[n].kind == NodeElement && labelable(n) {
			return n
		}
		for ch := t.nodes[n].last; ch != NoNode; ch = t.nodes[ch].prev {
			stack = append(stack, ch)
		}
	}
	return NoNode
}

func (p *Page) buttonActivation(id NodeID, c *ctl) {
	typ := "submit"
	if c.kind == ckButton {
		if v, ok := p.tree.Attr(id, "type"); ok {
			switch asciiLower(trimHTMLSpace(v)) {
			case "button":
				typ = "button"
			case "reset":
				typ = "reset"
			}
		}
	} else {
		typ = c.typ
	}
	form := p.formOwner(id)
	if form == NoNode {
		return
	}
	switch typ {
	case "submit":
		if !p.tree.attrBool(form, "novalidate") && !p.tree.attrBool(id, "formnovalidate") {
			bad := false
			for i := 1; i < len(p.tree.nodes); i++ {
				n := NodeID(i)
				if p.tree.nodes[n].removed || p.control(n) == nil || p.formOwner(n) != form {
					continue
				}
				if v, _ := p.Validity(n); !v {
					bad = true
					p.dispatchTrusted(n, "invalid", false, true, nil)
				}
			}
			if bad {
				// interactive validation focuses the first field that failed
				// (HTML Standard section 4.10.21.3.2)
				for i := 1; i < len(p.tree.nodes); i++ {
					n := NodeID(i)
					if p.tree.nodes[n].removed || p.control(n) == nil || p.formOwner(n) != form {
						continue
					}
					if v, _ := p.Validity(n); !v {
						if p.Focusable(n) {
							p.Focus(n, FocusOptions{})
						}
						break
					}
				}
				return
			}
		}
		p.dispatchTrusted(form, "submit", true, true, func(e *Event) { e.Submitter = id })
	case "reset":
		if p.dispatchTrusted(form, "reset", true, true, nil) {
			p.resetForm(form)
		}
	}
}

// resetForm restores the default state of a form's controls.
func (p *Page) resetForm(form NodeID) {
	for i := 1; i < len(p.tree.nodes); i++ {
		n := NodeID(i)
		c := p.control(n)
		if p.tree.nodes[n].removed || c == nil || p.formOwner(n) != form {
			continue
		}
		fresh := &ctl{kind: c.kind, typ: c.typ, selIndex: -1, kidText: c.kidText, kidPH: c.kidPH, kidPHT: c.kidPHT}
		p.forms.ctls[n] = fresh
		p.initControl(n, fresh)
	}
	p.refreshControls()
	p.restyleInteraction()
}

// ---- text pressing and dragging --------------------------------------------

func (p *Page) offsetAtPoint(id NodeID, c *ctl, x, y float64) int {
	cp, ok := p.CaretFromPoint(x, y)
	if ok && cp.InText && cp.Text == c.kidText {
		return cp.Offset
	}
	// beside the text: before it or after it
	r, ok := p.BoundingClientRect(id)
	if ok && c.value != "" {
		if x > r.X+float64(r.W/2) || c.kind == ckTextarea && y > r.Y+float64(r.H/2) {
			return utf16Len(c.value)
		}
	}
	return 0
}

func (p *Page) pressText(id NodeID, c *ctl, in PointerInput, count int) {
	st := p.in()
	if c.comp != nil {
		p.compositionEnd(id, c, "", false)
	}
	off := p.offsetAtPoint(id, c, in.X, in.Y)
	n := utf16Len(c.value)
	c.lastEdit = ""
	switch {
	case in.Modifiers&ModShift != 0 && count == 1:
		c.setSel(c.selA, off)
	case count == 2:
		a, b := wordAt(c.value, off)
		c.setSel(a, b)
	case count >= 3:
		if c.kind == ckTextarea {
			// A triple click selects the paragraph with its line break, as
			// browsers do.
			a, b := lineBounds(c.value, off)
			if b < n {
				b++
			}
			c.setSel(a, b)
		} else {
			c.setSel(0, n)
		}
	default:
		c.setSel(off, off)
	}
	st.caretT = st.now
	st.drag = id
	p.keepCaretVisible(id, c)
}

func (p *Page) dragSelect(in PointerInput) {
	st := p.in()
	id := st.drag
	c := p.control(id)
	if c == nil {
		return
	}
	off := p.offsetAtPoint(id, c, in.X, in.Y)
	c.setSel(c.selA, off)
	p.keepCaretVisible(id, c)
}

// ---- range -----------------------------------------------------------------

func (p *Page) rangeFromPointer(id NodeID, x float64, input bool) {
	c := p.control(id)
	r, ok := p.BoundingClientRect(id)
	if c == nil || !ok || p.Disabled(id) {
		return
	}
	min, max, _, _ := rangeBounds(p.tree, id)
	th := 16.0
	frac := clamp((x-r.X-float64(th/2))/math.Max(r.W-th, 1), 0, 1)
	if p.styleDirRTL(id) {
		frac = 1 - frac
	}
	v := min + float64(frac*(max-min))
	p.setRangeValue(id, c, sanitizeRange(p.tree, id, formatFloat(v), true), true)
}

func (p *Page) styleDirRTL(id NodeID) bool {
	st := p.tree.nodes[id].style
	return st != nil && st.Direction == DirectionRTL
}

func (p *Page) setRangeValue(id NodeID, c *ctl, v string, fire bool) {
	if v == c.value {
		return
	}
	c.value = v
	c.dirty = true
	if fire {
		p.dispatchTrusted(id, "input", true, false, nil)
	}
	p.tree.mark(id, dirtyAttrs)
}

// ---- select ----------------------------------------------------------------

// chooseOption selects option i of a select as a user does and fires input
// and change when the selection changed.
func (p *Page) chooseOption(sel NodeID, i int) {
	c := p.control(sel)
	if c == nil {
		return
	}
	opts := p.selectOptions(sel)
	if i < 0 || i >= len(opts) || p.Disabled(opts[i]) {
		return
	}
	if len(c.selSet) == 1 && c.selSet[0] == i {
		return
	}
	c.selSet = []int{i}
	c.selIndex = i
	c.selDirty = true
	p.in().lineAnchor[sel] = i
	p.afterSelect(sel, c, true)
}

func (p *Page) afterSelect(sel NodeID, c *ctl, fire bool) {
	p.refreshControl(sel, c)
	p.tree.mark(sel, dirtyAttrs)
	if fire {
		p.dispatchTrusted(sel, "input", true, false, nil)
		p.dispatchTrusted(sel, "change", true, false, nil)
	}
	p.restyleInteraction()
}

func (p *Page) pressListbox(sel NodeID, c *ctl, hit NodeID, in PointerInput) {
	opts := p.selectOptions(sel)
	idx := -1
	for i, o := range opts {
		if isAncestorOrSelf(p.tree, o, hit) {
			idx = i
		}
	}
	if idx < 0 || p.Disabled(opts[idx]) {
		return
	}
	multi := p.tree.attrBool(sel, "multiple")
	anchor, has := p.in().lineAnchor[sel]
	if !has {
		anchor = idx
	}
	var set []int
	switch {
	case multi && in.Modifiers&ModShift != 0:
		a, b := anchor, idx
		if a > b {
			a, b = b, a
		}
		for i := a; i <= b; i++ {
			if !p.Disabled(opts[i]) {
				set = append(set, i)
			}
		}
	case multi && in.Modifiers&(ModControl|ModMeta) != 0:
		on := false
		for _, s := range c.selSet {
			if s == idx {
				on = true
			} else {
				set = append(set, s)
			}
		}
		if !on {
			set = append(set, idx)
		}
		sort.Ints(set)
		p.in().lineAnchor[sel] = idx
	default:
		set = []int{idx}
		p.in().lineAnchor[sel] = idx
	}
	if equalInts(set, c.selSet) {
		return
	}
	c.selSet = set
	c.selDirty = true
	c.selIndex = -1
	if len(set) > 0 {
		c.selIndex = set[0]
	}
	p.afterSelect(sel, c, true)
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// popupGeometry returns the open drop-down's box and the options it shows,
// top to bottom: under the select and as wide as it, above it when there is
// no room below, inside the viewport (HTML Standard section 4.10.7 leaves the
// popup to the user agent).
func (p *Page) popupGeometry(sel NodeID) (Rect, []int, bool) {
	r, ok := p.BoundingClientRect(sel)
	c := p.control(sel)
	if !ok || c == nil {
		return Rect{}, nil, false
	}
	opts := p.selectOptions(sel)
	line, _, _ := p.lineBox(p.tree.nodes[sel].style)
	rowH := line + 4
	vw, vh := p.Viewport()
	if p.opts.Whole && p.root.scr != nil {
		vh = max(vh, p.root.scr.sh)
	}
	n := len(opts)
	full := float64(float64(n)*rowH) + 2
	below := vh - (r.Y + r.H)
	above := r.Y
	h := full
	y := r.Y + r.H
	if full > below && above > below {
		y = r.Y - math.Min(full, above)
		h = math.Min(full, above)
	} else if full > below {
		h = below
	}
	rows := int(math.Max(0, math.Floor((h-2)/rowH)))
	if rows > n {
		rows = n
	}
	h = float64(float64(rows)*rowH) + 2
	if y+h > vh && y > 0 {
		y = math.Max(0, vh-h)
	}
	w := r.W
	x := math.Min(r.X, math.Max(0, vw-w))
	var idx []int
	for i := 0; i < rows; i++ {
		idx = append(idx, i)
	}
	return Rect{x, y, w, h}, idx, true
}

// SelectPopup returns the drop-down of an open select: its box and the
// indexes of the options it shows, top to bottom.
func (p *Page) SelectPopup(sel NodeID) (Rect, []int, bool) {
	if p.in().open != sel || sel == NoNode {
		return Rect{}, nil, false
	}
	p.Layout()
	return p.popupGeometry(sel)
}

// popupAt returns the option row of the open drop-down at a point.
func (p *Page) popupAt(x, y float64) (int, bool) {
	in := p.in()
	if in.open == NoNode {
		return 0, false
	}
	r, idx, ok := p.popupGeometry(in.open)
	if !ok || x < r.X || x >= r.X+r.W || y < r.Y || y >= r.Y+r.H {
		return 0, false
	}
	line, _, _ := p.lineBox(p.tree.nodes[in.open].style)
	row := int((y - r.Y - 1) / (line + 4))
	if row < 0 || row >= len(idx) {
		return 0, false
	}
	return idx[row], true
}

// selectKey handles a key on a select; it reports whether it did.
func (p *Page) selectKey(id NodeID, c *ctl, key string, mods Modifiers) bool {
	in := p.in()
	opts := p.selectOptions(id)
	n := len(opts)
	if n == 0 {
		return false
	}
	enabled := func(i int) bool { return i >= 0 && i < n && !p.Disabled(opts[i]) }
	step := func(from, d int) int {
		for i := from + d; i >= 0 && i < n; i += d {
			if enabled(i) {
				return i
			}
		}
		return from
	}
	cur := c.selIndex
	if in.open == id {
		cur = in.hi
	}
	var target int
	moved := true
	switch key {
	case "ArrowDown":
		if cur < 0 {
			target = step(-1, 1)
		} else {
			target = step(cur, 1)
		}
	case "ArrowUp":
		if cur < 0 {
			target = step(-1, 1)
		} else {
			target = step(cur, -1)
		}
	case "Home", "PageUp":
		target = step(-1, 1)
	case "End", "PageDown":
		target = step(n, -1)
	default:
		moved = false
	}
	if p.tree.nodes[id].tag == "select" && c.kind == ckSelectMenu {
		if in.open == id {
			switch key {
			case "Escape":
				in.open = NoNode
				return true
			case "Enter", " ":
				p.chooseOption(id, in.hi)
				in.open = NoNode
				return true
			case "Tab":
				in.open = NoNode
				return false
			}
		} else if key == " " {
			in.open, in.hi = id, max(c.selIndex, 0)
			return true
		}
		if moved {
			in.hi = target
			p.chooseOption(id, target)
			return true
		}
		if len([]rune(key)) == 1 && mods&(ModControl|ModAlt|ModMeta) == 0 {
			return p.typeahead(id, c, key, opts)
		}
		return false
	}
	// listbox
	multi := p.tree.attrBool(id, "multiple")
	if multi && mods&ModControl != 0 && (key == "a" || key == "A") {
		var set []int
		for i := range opts {
			if enabled(i) {
				set = append(set, i)
			}
		}
		c.selSet, c.selDirty = set, true
		c.selIndex = -1
		if len(set) > 0 {
			c.selIndex = set[0]
		}
		p.afterSelect(id, c, true)
		return true
	}
	if moved {
		anchor, has := in.lineAnchor[id]
		if !has {
			anchor = max(cur, 0)
		}
		var set []int
		if multi && mods&ModShift != 0 {
			if !has && cur < 0 {
				anchor = target
			}
			a, b := anchor, target
			if a > b {
				a, b = b, a
			}
			for i := a; i <= b; i++ {
				if enabled(i) {
					set = append(set, i)
				}
			}
		} else {
			set = []int{target}
			in.lineAnchor[id] = target
		}
		if !equalInts(set, c.selSet) {
			c.selSet, c.selDirty = set, true
			c.selIndex = -1
			if len(set) > 0 {
				c.selIndex = set[0]
				if !multi {
					c.selIndex = set[len(set)-1]
				}
			}
			p.afterSelect(id, c, true)
		}
		return true
	}
	if len([]rune(key)) == 1 && mods&(ModControl|ModAlt|ModMeta) == 0 {
		return p.typeahead(id, c, key, opts)
	}
	return false
}

// typeahead moves the selection to the next option whose label starts with
// the characters typed in the last second.
func (p *Page) typeahead(id NodeID, c *ctl, key string, opts []NodeID) bool {
	in := p.in()
	if in.now-in.typeT > 1000 {
		in.typeBuf = ""
	}
	in.typeT = in.now
	in.typeBuf += asciiLower(key)
	start := c.selIndex + 1
	if len([]rune(in.typeBuf)) > 1 {
		start = max(c.selIndex, 0)
	}
	n := len(opts)
	for k := 0; k < n; k++ {
		i := (start + k) % n
		if p.Disabled(opts[i]) {
			continue
		}
		if strings.HasPrefix(asciiLower(p.optionLabel(opts[i])), in.typeBuf) {
			if c.kind == ckSelectMenu && in.open == id {
				in.hi = i
			}
			p.chooseOption(id, i)
			return true
		}
	}
	return true
}

// ---- keyboard ---------------------------------------------------------------

func defaultCode(key string) string {
	if len([]rune(key)) == 1 {
		r := []rune(key)[0]
		switch {
		case r >= 'a' && r <= 'z':
			return "Key" + asciiUpper(key)
		case r >= 'A' && r <= 'Z':
			return "Key" + key
		case r >= '0' && r <= '9':
			return "Digit" + key
		case r == ' ':
			return "Space"
		}
		return ""
	}
	return key
}

// controlKey runs a key's default action on the focused form control and
// reports whether the control used the key, so the page does not scroll
// with it.
func (p *Page) controlKey(k KeyInput) bool {
	st := p.in()
	id := st.focus
	c := p.control(id)
	if c == nil || p.Disabled(id) {
		return false
	}
	switch c.kind {
	case ckText, ckTextarea:
		p.trackSelection(id, c, func() {
			p.textKey(id, c, k.Key, k.Modifiers)
			p.touchControl(id, c)
		})
		st.caretT = st.now
		return true
	case ckCheckbox:
		return k.Key == " "
	case ckRadio:
		var d int
		switch k.Key {
		case "ArrowDown", "ArrowRight":
			d = 1
		case "ArrowUp", "ArrowLeft":
			d = -1
		}
		if d != 0 {
			g := p.radioGroup(id)
			for i, m := range g {
				if m == id {
					for j := 1; j <= len(g); j++ {
						n := g[((i+d*j)%len(g)+len(g))%len(g)]
						if !p.Disabled(n) && p.visibleBox(n) {
							p.Focus(n, FocusOptions{FromKeyboard: true})
							p.Activate(n)
							return true
						}
					}
				}
			}
			return true
		}
		return k.Key == " "
	case ckButton, ckInputButton:
		if k.Key == "Enter" {
			p.Activate(id)
		}
		return k.Key == " " || k.Key == "Enter"
	case ckRange:
		p.rangeKey(id, c, k)
		switch k.Key {
		case "ArrowRight", "ArrowUp", "ArrowLeft", "ArrowDown", "PageUp", "PageDown", "Home", "End":
			return true
		}
	case ckSelectMenu, ckSelectList:
		p.selectKey(id, c, k.Key, k.Modifiers)
		switch k.Key {
		case "ArrowDown", "ArrowUp", "Home", "End", "PageUp", "PageDown", " ":
			return true
		}
	}
	return false
}

func (p *Page) rangeKey(id NodeID, c *ctl, k KeyInput) {
	min, max, step, any := rangeBounds(p.tree, id)
	if any {
		step = 1
	}
	cur, _ := parseValidFloat(c.value)
	v := cur
	switch k.Key {
	case "ArrowRight", "ArrowUp":
		v = cur + step
	case "ArrowLeft", "ArrowDown":
		v = cur - step
	case "PageUp":
		v = cur + math.Max(step, (max-min)/10)
	case "PageDown":
		v = cur - math.Max(step, (max-min)/10)
	case "Home":
		v = min
	case "End":
		v = max
	default:
		return
	}
	nv := sanitizeRange(p.tree, id, formatFloat(v), true)
	if nv != c.value {
		p.setRangeValue(id, c, nv, true)
		p.dispatchTrusted(id, "change", true, false, nil)
	}
}

func (p *Page) insertionIndex(order []NodeID, id NodeID, back bool) int {
	pos := func(n NodeID) int { return int(n) }
	best := -1
	for i, n := range order {
		if pos(n) <= pos(id) {
			best = i
		}
	}
	if back {
		return best + 1
	}
	return best
}

// ---- script-style setters ---------------------------------------------------

// SetValue sets a control's value as script does: the caret moves to the end
// and no events fire.
func (p *Page) SetValue(id NodeID, v string) {
	p.refreshControls()
	c := p.control(id)
	if c == nil {
		return
	}
	switch c.kind {
	case ckText:
		c.value = sanitizeText(c.typ, v)
	case ckTextarea:
		c.value = normalizeNewlines(v)
	case ckRange:
		c.value = sanitizeRange(p.tree, id, v, true)
	case ckSelectMenu, ckSelectList:
		for i, o := range p.selectOptions(id) {
			if p.optionValue(o) == v {
				c.selSet, c.selIndex, c.selDirty = []int{i}, i, true
				p.afterSelect(id, c, false)
				return
			}
		}
		c.selSet, c.selIndex, c.selDirty = nil, -1, true
		p.afterSelect(id, c, false)
		return
	default:
		return
	}
	c.dirty = true
	c.lastEdit = ""
	n := utf16Len(c.value)
	c.selA, c.selF = n, n
	p.touchControl(id, c)
}

// SetChecked sets the checkedness of a checkbox or radio button as script
// does.
func (p *Page) SetChecked(id NodeID, v bool) {
	p.refreshControls()
	c := p.control(id)
	if c == nil || (c.kind != ckCheckbox && c.kind != ckRadio) {
		return
	}
	if c.kind == ckRadio && v {
		for _, m := range p.radioGroup(id) {
			mc := p.control(m)
			mc.checked, mc.checkedDirty = m == id, true
		}
	} else {
		c.checked, c.checkedDirty = v, true
	}
	p.restyleInteraction()
}

// SetIndeterminate sets the indeterminate state of a checkbox.
func (p *Page) SetIndeterminate(id NodeID, v bool) {
	p.refreshControls()
	if c := p.control(id); c != nil && c.kind == ckCheckbox {
		c.indet, c.indetDirty = v, true
		p.restyleInteraction()
	}
}

// SetSelectedIndex selects one option of a select as script does.
func (p *Page) SetSelectedIndex(id NodeID, i int) {
	p.refreshControls()
	c := p.control(id)
	if c == nil || (c.kind != ckSelectMenu && c.kind != ckSelectList) {
		return
	}
	opts := p.selectOptions(id)
	if i < 0 || i >= len(opts) {
		c.selSet, c.selIndex = nil, -1
	} else {
		c.selSet, c.selIndex = []int{i}, i
	}
	c.selDirty = true
	p.afterSelect(id, c, false)
}

// SetSelectionRange sets the selection of a text control as
// setSelectionRange does; backward puts the anchor at the end.
func (p *Page) SetSelectionRange(id NodeID, start, end int, backward bool) {
	p.refreshControls()
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		return
	}
	if end < start {
		start = end
	}
	n := utf16Len(c.value)
	start, end = min(max(start, 0), n), min(max(end, 0), n)
	if backward {
		c.setSel(end, start)
	} else {
		c.setSel(start, end)
	}
	c.lastEdit = ""
	p.in().caretT = p.in().now
	p.keepCaretVisible(id, c)
}

// ---- validity ----------------------------------------------------------------

// ValidityFlags is the set of ValidityState flags that are true for a control
// (HTML Standard section 4.10.20). The zero value is none: the control is
// valid.
type ValidityFlags uint16

// The ValidityState flags, in the alphabetical order of their DOM names.
const (
	ValidityBadInput ValidityFlags = 1 << iota
	ValidityPatternMismatch
	ValidityRangeOverflow
	ValidityRangeUnderflow
	ValidityStepMismatch
	ValidityTooLong
	ValidityTooShort
	ValidityTypeMismatch
	ValidityValueMissing
)

var validityNames = [...]string{"badInput", "patternMismatch", "rangeOverflow", "rangeUnderflow", "stepMismatch", "tooLong", "tooShort", "typeMismatch", "valueMissing"}

// Has reports whether every flag in f2 is set.
func (f ValidityFlags) Has(f2 ValidityFlags) bool { return f&f2 == f2 }

// Names returns the DOM names of the flags that are set, sorted: "badInput",
// "patternMismatch", "rangeOverflow", "rangeUnderflow", "stepMismatch",
// "tooLong", "tooShort", "typeMismatch" and "valueMissing".
func (f ValidityFlags) Names() []string {
	var out []string
	for i, n := range validityNames {
		if f&(1<<uint(i)) != 0 {
			out = append(out, n)
		}
	}
	return out
}

// String returns the names of the flags set, joined by commas; "valid" for
// none.
func (f ValidityFlags) String() string {
	if f == 0 {
		return "valid"
	}
	return strings.Join(f.Names(), ",")
}

// Validity returns whether a control satisfies its constraints and the
// ValidityState flags that are true (HTML Standard section 4.10.20). valid is
// true exactly when flags is zero. A control that is disabled, read-only or
// not a constrained kind is valid.
func (p *Page) Validity(id NodeID) (valid bool, flags ValidityFlags) {
	p.refreshControls()
	c := p.control(id)
	t := p.tree
	if c == nil {
		return true, 0
	}
	if p.Disabled(id) || t.attrBool(id, "readonly") && c.isTextEditable() {
		return true, 0
	}
	add := func(f ValidityFlags) { flags |= f }
	required := t.attrBool(id, "required")
	switch c.kind {
	case ckText:
		v := c.value
		if required && v == "" {
			add(ValidityValueMissing)
		}
		if v != "" {
			switch c.typ {
			case "email":
				if !validEmail(v) {
					add(ValidityTypeMismatch)
				}
			case "url":
				if !validURL(v) {
					add(ValidityTypeMismatch)
				}
			case "number":
				f, ok := parseValidFloat(v)
				if !ok {
					add(ValidityBadInput)
				} else {
					if mn, ok := t.numAttr(id, "min"); ok && f < mn {
						add(ValidityRangeUnderflow)
					}
					if mx, ok := t.numAttr(id, "max"); ok && f > mx {
						add(ValidityRangeOverflow)
					}
					if sv, ok := t.Attr(id, "step"); !ok || asciiLower(sv) != "any" {
						step := 1.0
						if ok {
							if f2, ok := parseValidFloat(sv); ok && f2 > 0 {
								step = f2
							}
						}
						base, _ := t.numAttr(id, "min")
						if r := math.Mod(f-base, step); math.Abs(r) > 1e-9 && math.Abs(r-step) > 1e-9 {
							add(ValidityStepMismatch)
						}
					}
				}
			}
			if pat, ok := t.Attr(id, "pattern"); ok && c.typ != "number" {
				if !p.formsOf().patternMatches(pat, v) {
					add(ValidityPatternMismatch)
				}
			}
			if c.dirty {
				if ml := p.maxLength(id); ml >= 0 && utf16Len(v) > ml {
					add(ValidityTooLong)
				}
				if v2, ok := t.Attr(id, "minlength"); ok {
					if mn, ok := hintNonNeg(v2); ok && utf16Len(v) < mn {
						add(ValidityTooShort)
					}
				}
			}
		}
	case ckTextarea:
		if required && c.value == "" {
			add(ValidityValueMissing)
		}
	case ckCheckbox:
		if required && !c.checked {
			add(ValidityValueMissing)
		}
	case ckRadio:
		if required {
			any := false
			for _, m := range p.radioGroup(id) {
				if p.control(m).checked {
					any = true
				}
			}
			if !any {
				add(ValidityValueMissing)
			}
		}
	case ckSelectMenu, ckSelectList:
		if required {
			opts := p.selectOptions(id)
			missing := true
			for _, i := range c.selSet {
				if i < len(opts) && p.optionValue(opts[i]) != "" {
					missing = false
				}
			}
			if c.kind == ckSelectMenu && c.selIndex >= 0 && c.selIndex < len(opts) {
				// a placeholder label option is the first option with an
				// empty value
				if p.optionValue(opts[c.selIndex]) == "" && c.selIndex == 0 {
					missing = true
				}
			}
			if missing {
				add(ValidityValueMissing)
			}
		}
	case ckRange:
		// the value is always sanitized into range
	default:
		return true, 0
	}
	return flags == 0, flags
}

func validEmail(v string) bool {
	at := strings.IndexByte(v, '@')
	if at <= 0 || at != strings.LastIndexByte(v, '@') || at == len(v)-1 {
		return false
	}
	domain := v[at+1:]
	return !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".") && !strings.ContainsAny(v, " ,")
}

func validURL(v string) bool {
	i := strings.Index(v, ":")
	if i <= 0 {
		return false
	}
	for k := 0; k < i; k++ {
		ch := v[k]
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || k > 0 && (ch >= '0' && ch <= '9' || ch == '+' || ch == '-' || ch == '.')) {
			return false
		}
	}
	return !strings.ContainsAny(v, " ")
}
