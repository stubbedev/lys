package onerender

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---- editing commands on text controls -------------------------------------

func (p *Page) editable(c *ctl, id NodeID) bool {
	return c != nil && c.isTextEditable() && !p.Disabled(id) && !p.tree.attrBool(id, "readonly")
}

func (p *Page) maxLength(id NodeID) int {
	if v, ok := p.tree.Attr(id, "maxlength"); ok {
		if n, ok := hintNonNeg(v); ok {
			return n
		}
	}
	return -1
}

// replaceRange puts text in place of [a,b) of the value and fires the input
// events (UI Events: beforeinput, then input). kind groups edits for undo;
// the caret ends after the inserted text. It reports whether the value
// changed.
func (p *Page) replaceRange(id NodeID, c *ctl, a, b int, text, inputType, kind string) bool {
	text = c.filterInsert(text)
	if c.kind == ckText && c.typ == "number" && text != "" {
		// keep only the characters that leave a number-shaped text
		cur := c.value[:byteOffset(c.value, a)]
		tail := c.value[byteOffset(c.value, b):]
		kept := make([]rune, 0, len(text))
		for _, r := range text {
			if numberPrefixValid(cur + string(kept) + string(r) + tail) {
				kept = append(kept, r)
			}
		}
		text = string(kept)
	}
	typed := utf16Len(text)
	if ml := p.maxLength(id); ml >= 0 && text != "" {
		room := ml - (utf16Len(c.value) - (b - a))
		if room < 0 {
			room = 0
		}
		text = truncateUnits(text, room)
	}
	if text == "" && a == b {
		return false
	}
	dataNull := text == "" || inputType == "insertLineBreak"
	if !p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType, e.Data, e.DataNull = inputType, text, dataNull }) {
		return false
	}
	c.pushUndo(kind)
	ba, bb := byteOffset(c.value, a), byteOffset(c.value, b)
	c.value = c.value[:ba] + text + c.value[bb:]
	c.dirty = true
	pos := a + utf16Len(text)
	if typed > utf16Len(text) {
		// After an insertion cut short by maxlength the caret still lands
		// after everything that was typed, as far as the value reaches
		// (observed in browsers).
		pos = min(a+typed, utf16Len(c.value))
	}
	c.setSel(pos, pos)
	c.noteAfter()
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(e *Event) { e.InputType, e.Data, e.DataNull = inputType, text, dataNull })
	return true
}

// touchControl brings a control's drawn content and caret up to date after
// its value or selection changed.
func (p *Page) touchControl(id NodeID, c *ctl) {
	p.in().caretT = p.in().now
	p.refreshControl(id, c)
	p.tree.mark(id, dirtyAttrs)
	p.Layout()
	p.keepCaretVisible(id, c)
}

// InsertText inserts text into the focused text control as an input method
// or a paste would, with no key events.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) InsertText(s string) Change {
	m := p.markFrame()
	p.insertText(s)
	return p.changeSince(m)
}

func (p *Page) insertText(s string) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.insertText(s) })
		return
	}
	id := p.in().focus
	c := p.control(id)
	if !p.editable(c, id) {
		return
	}
	if c.comp != nil {
		p.compositionEnd(id, c, "", false)
	}
	a, b := c.selRange()
	if c.kind == ckText {
		// Text handed to a single-line field by an input method has its line
		// breaks turned into spaces (observed in browsers).
		s = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(s)
	}
	p.replaceRange(id, c, a, b, s, "insertText", "typing")
}

func (p *Page) deleteSel(id NodeID, c *ctl, inputType string) bool {
	a, b := c.selRange()
	if a == b {
		return false
	}
	return p.replaceRange(id, c, a, b, "", inputType, "")
}

// moveCaret sets the caret or extends the selection to f.
func (c *ctl) moveCaret(f int, extend bool) {
	c.lastEdit = ""
	if extend {
		c.setSel(c.selA, f)
	} else {
		c.setSel(f, f)
	}
}

// textKey handles a key in a text control; it reports whether it did.
func (p *Page) textKey(id NodeID, c *ctl, key string, mods Modifiers) bool {
	ctrl := mods&(ModControl|ModMeta) != 0
	alt := mods&ModAlt != 0
	shift := mods&ModShift != 0
	edit := p.editable(c, id)
	n := utf16Len(c.value)
	bs := graphemeBounds(c.value)
	a, b := c.selRange()
	multi := c.kind == ckTextarea
	switch {
	case ctrl && !alt && (key == "a" || key == "A"):
		c.lastEdit = ""
		c.setSel(0, n)
		return true
	case ctrl && !alt && (key == "c" || key == "C" || key == "x" || key == "X"):
		p.copyCut(id, c, key == "x" || key == "X")
		return true
	case ctrl && !alt && (key == "v" || key == "V") && !shift:
		p.pasteInto(id, c)
		return true
	case ctrl && !alt && (key == "z" || key == "Z") && !shift, ctrl && !alt && (key == "y" || key == "Y"), ctrl && shift && (key == "z" || key == "Z"):
		if !edit {
			return true
		}
		redo := key == "y" || key == "Y" || shift
		p.undoRedo(id, c, redo)
		return true
	case key == "ArrowLeft" || key == "ArrowRight":
		left := key == "ArrowLeft"
		f := c.selF
		if ctrl || alt {
			if left {
				f = wordStartBefore(c.value, f)
			} else {
				f = wordEndAfter(c.value, f)
			}
			c.moveCaret(f, shift)
			return true
		}
		if !shift && a != b {
			if left {
				f = a
			} else {
				f = b
			}
		} else if left {
			f = prevBound(bs, f)
		} else {
			f = nextBound(bs, f, n)
		}
		c.moveCaret(f, shift)
		return true
	case key == "Home" || key == "End":
		home := key == "Home"
		f := c.selF
		switch {
		case ctrl || !multi:
			if home {
				f = 0
			} else {
				f = n
			}
		default:
			ls, le := p.visualLine(id, c, f)
			if home {
				f = ls
			} else {
				f = le
			}
		}
		c.moveCaret(f, shift)
		return true
	case key == "ArrowUp" || key == "ArrowDown":
		if !multi {
			f := 0
			if key == "ArrowDown" {
				f = n
			}
			if !shift && a != b {
				if key == "ArrowUp" {
					f = a
				} else {
					f = b
				}
			}
			c.moveCaret(f, shift)
			return true
		}
		c.moveCaret(p.verticalMove(id, c, key == "ArrowDown"), shift)
		return true
	case key == "PageUp" || key == "PageDown":
		if multi {
			c.moveCaret(map[bool]int{true: n, false: 0}[key == "PageDown"], shift)
		} else {
			c.moveCaret(map[bool]int{true: n, false: 0}[key == "PageDown"], shift)
		}
		return true
	case key == "Backspace" && edit:
		if a != b {
			p.deleteSel(id, c, "deleteContentBackward")
			return true
		}
		if a == 0 {
			// Input Events: the request fires even when it changes nothing
			p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType = "deleteContentBackward" })
			return true
		}
		from := prevBound(bs, a)
		if r := lastRuneBefore(c.value, a); from < a-1 && isCombiningMark(r) {
			// Backspace takes a combining mark off its base letter one code
			// point at a time (observed in browsers).
			from = a - utf16Len(string(r))
		}
		if ctrl || alt {
			from = wordStartBefore(c.value, a)
		}
		p.replaceRange(id, c, from, a, "", "deleteContentBackward", "deleting")
		return true
	case key == "Delete" && edit:
		if a != b {
			p.deleteSel(id, c, "deleteContentForward")
			return true
		}
		if a == n {
			p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType = "deleteContentForward" })
			return true
		}
		to := nextBound(bs, a, n)
		if ctrl || alt {
			to = wordEndAfter(c.value, a)
		}
		p.replaceRange(id, c, a, to, "", "deleteContentForward", "deleting")
		return true
	case key == "Enter":
		if multi && edit {
			p.replaceRange(id, c, a, b, "\n", "insertLineBreak", "typing")
		} else if !multi {
			if !p.dispatchTrusted(id, "beforeinput", true, true, func(e *Event) { e.InputType = "insertLineBreak" }) {
				return true
			}
			if edit && p.in().focusValue[id] != c.reported() {
				// the value is committed, as a change event reports
				p.dispatchTrusted(id, "change", true, false, nil)
				p.in().focusValue[id] = c.reported()
			}
			p.implicitSubmit(id)
		}
		return true
	}
	if !ctrl && !alt && len([]rune(key)) == 1 && edit {
		p.replaceRange(id, c, a, b, key, "insertText", "typing")
		return true
	}
	return false
}

// copyCut is the copy or cut command on a text control: the event fires even
// with nothing selected, and a cancelled one leaves the clipboard as it was.
// A password field never gives its text away.
func (p *Page) copyCut(id NodeID, c *ctl, cut bool) bool {
	typ := "copy"
	if cut {
		typ = "cut"
	}
	a, b := c.selRange()
	if !p.dispatchTrusted(id, typ, true, true, nil) || c.typ == "password" || a == b {
		return false
	}
	s := c.value[byteOffset(c.value, a):byteOffset(c.value, b)]
	p.in().clip.WriteText(s)
	if cut && p.editable(c, id) {
		p.deleteSel(id, c, "deleteByCut")
	}
	return true
}

// pasteInto is the paste command on an editable text control.
func (p *Page) pasteInto(id NodeID, c *ctl) bool {
	if !p.editable(c, id) || !p.dispatchTrusted(id, "paste", true, true, nil) {
		return false
	}
	a, b := c.selRange()
	return p.replaceRange(id, c, a, b, p.in().clip.ReadText(), "insertFromPaste", "")
}

func (p *Page) undoRedo(id NodeID, c *ctl, redo bool) {
	from, to := &c.undo, &c.redo
	if redo {
		from, to = &c.redo, &c.undo
	}
	if len(*from) == 0 {
		return
	}
	e := (*from)[len(*from)-1]
	*from = (*from)[:len(*from)-1]
	if redo {
		// the entry being redone becomes undoable again, and undoing it
		// leaves the selection the redo restores
		*to = append(*to, editState{value: c.value, selA: c.selA, selF: c.selF, afterA: e.selA, afterF: e.selF, hasAfter: true})
	} else {
		// the redo entry returns to the selection the edit left
		a, f := c.selA, c.selF
		if e.hasAfter {
			a, f = e.afterA, e.afterF
		}
		*to = append(*to, editState{value: c.value, selA: a, selF: f})
	}
	typ := "historyUndo"
	if redo {
		typ = "historyRedo"
	}
	if !p.dispatchTrusted(id, "beforeinput", true, true, func(ev *Event) { ev.InputType = typ }) {
		return
	}
	c.value = e.value
	c.dirty = true
	c.lastEdit = ""
	c.setSel(e.selA, e.selF)
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(ev *Event) { ev.InputType = typ })
}

func (p *Page) implicitSubmit(id NodeID) {
	form := p.formOwner(id)
	if form == NoNode {
		return
	}
	for i := 1; i < len(p.tree.nodes); i++ {
		n := NodeID(i)
		if p.tree.nodes[n].removed || p.formOwner(n) != form {
			continue
		}
		if c := p.control(n); c != nil && (c.kind == ckButton && attrOr(p.tree, n, "type") != "button" && attrOr(p.tree, n, "type") != "reset" || c.kind == ckInputButton && c.typ == "submit") {
			if !p.Disabled(n) {
				p.Activate(n)
			}
			return
		}
	}
}

// ---- caret geometry --------------------------------------------------------

type caretPos struct {
	x, y, h float64
	ok      bool
}

// textFrags returns the text fragments of the control's drawn text, in
// order, with their viewport positions.
func (p *Page) textFrags(c *ctl) []fragRect {
	if c.kidText == NoNode || int(c.kidText) >= len(p.fragIndex()) {
		return nil
	}
	var out []fragRect
	for _, fr := range p.fragIndex()[c.kidText] {
		if fr.text {
			s := fr
			sh := p.shifted(fr)
			s.r = sh
			out = append(out, s)
		}
	}
	return out
}

// caretAt returns the position of the caret at UTF-16 offset off of the
// control's drawn text: x, the top and the height of its line, in viewport
// px.
func (p *Page) caretAt(id NodeID, c *ctl, off int) caretPos {
	p.Layout()
	frags := p.textFrags(c)
	st := p.tree.nodes[id].style
	if len(frags) == 0 {
		r, ok := p.BoundingClientRect(id)
		if !ok {
			return caretPos{}
		}
		f := p.boxFragment(id)
		pl, pt := 0.0, 0.0
		if f != nil {
			pl, pt = f.padL, f.padT
		}
		line, _, _ := p.lineBox(st)
		y := r.Y + pt
		if f != nil && c.kind == ckText {
			y += float64((f.contH - line) / 2)
		}
		return caretPos{r.X + pl, y, line, true}
	}
	// find the fragment that holds off; at a soft wrap the caret belongs to
	// the start of the next line
	for i, fr := range frags {
		f := fr.f
		m := textSourceMap(f.Box.Text, f.Box.Style, f.psFlags)
		lo := int(m[min(f.psOff, len(m)-1)])
		hi := int(m[min(f.psOff+len(f.Text), len(m)-1)])
		if off < lo || off > hi || (off == hi && i < len(frags)-1 && hi > lo) {
			continue
		}
		k := 0
		for k < len(f.Text) && int(m[min(f.psOff+k, len(m)-1)]) < off {
			k++
		}
		w := p.measureString(f.Box.Style, f.Text[:k])
		y, h := fr.r.Y, fr.r.H
		if f.parent != nil && f.parent.Kind == FragLine {
			y, h = fr.r.Y-f.Y, f.parent.H
		}
		return caretPos{fr.r.X + w, y, h, true}
	}
	last := frags[len(frags)-1]
	f := last.f
	w := p.measureString(f.Box.Style, strings.TrimSuffix(f.Text, "\n"))
	y, h := last.r.Y, last.r.H
	if f.parent != nil && f.parent.Kind == FragLine {
		y, h = last.r.Y-f.Y, f.parent.H
	}
	if strings.HasSuffix(c.visibleText(), "\n") && off >= utf16Len(c.visibleText()) {
		return caretPos{frags[0].r.X - (frags[0].f.X), y + h, h, true}
	}
	return caretPos{last.r.X + w, y, h, true}
}

// visualLine returns the offsets of the start and end of the visual line
// holding off.
func (p *Page) visualLine(id NodeID, c *ctl, off int) (int, int) {
	pos := p.caretAt(id, c, off)
	if !pos.ok {
		return lineBounds(c.value, off)
	}
	n := utf16Len(c.value)
	start, end := off, off
	for start > 0 {
		q := p.caretAt(id, c, start-1)
		if math.Abs(q.y-pos.y) > 0.5 {
			break
		}
		start--
	}
	for end < n {
		q := p.caretAt(id, c, end+1)
		if math.Abs(q.y-pos.y) > 0.5 {
			break
		}
		end++
	}
	return start, end
}

// verticalMove moves the caret one visual line, keeping the horizontal
// position.
func (p *Page) verticalMove(id NodeID, c *ctl, down bool) int {
	pos := p.caretAt(id, c, c.selF)
	n := utf16Len(c.value)
	if !pos.ok {
		return c.selF
	}
	targetY := pos.y - float64(pos.h/2)
	if down {
		targetY = pos.y + float64(pos.h*1.5)
	}
	best, bestD := c.selF, math.Inf(1)
	for o := 0; o <= n; o++ {
		q := p.caretAt(id, c, o)
		if math.Abs(q.y-(targetY-float64(pos.h/2))) > pos.h/2 {
			continue
		}
		if d := math.Abs(q.x - pos.x); d < bestD {
			best, bestD = o, d
		}
	}
	if bestD == math.Inf(1) {
		if down {
			return n
		}
		return 0
	}
	return best
}

// CaretRect returns the caret rectangle of the focused text control in page
// px (one px wide, one line high), and whether there is one.
func (p *Page) CaretRect() (Rect, bool) {
	id := p.in().focus
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		return Rect{}, false
	}
	off := c.selF
	if c.comp != nil {
		off = c.comp.at + c.comp.caret
	}
	q := p.caretAt(id, c, off)
	if !q.ok {
		return Rect{}, false
	}
	return Rect{q.x - c.scrollL + p.scrollX, q.y + p.scrollY - c.scrollT, 1, q.h}, true
}

// CaretVisible reports whether the caret is drawn now: the focused text
// control blinks with a half period of 500 ms from the last edit or caret
// move (HTML rendering, observed in browsers).
func (p *Page) CaretVisible() bool {
	in := p.in()
	c := p.control(in.focus)
	if c == nil || !c.isTextEditable() {
		return false
	}
	phase := math.Mod(in.now-in.caretT, 1000)
	return phase < 500
}

// keepCaretVisible scrolls a text control so its caret shows.
func (p *Page) keepCaretVisible(id NodeID, c *ctl) {
	f := p.boxFragment(id)
	r, ok := p.BoundingClientRect(id)
	if f == nil || !ok || !c.isTextEditable() {
		return
	}
	off := c.selF
	if c.comp != nil {
		off = c.comp.at + c.comp.caret
	}
	q := p.caretAt(id, c, off)
	if !q.ok {
		return
	}
	cx := r.X + f.padL
	cw := f.contW
	if c.kind == ckTextarea {
		// vertical: keep the caret line inside the box
		ch := f.contH
		cy := r.Y + f.padT
		rel := q.y - cy + c.scrollT
		if rel < c.scrollT {
			c.scrollT = rel
		} else if rel+q.h > c.scrollT+ch {
			c.scrollT = rel + q.h - ch
		}
		if c.scrollT < 0 {
			c.scrollT = 0
		}
		return
	}
	rel := q.x - cx + c.scrollL
	if rel < c.scrollL {
		c.scrollL = rel
	} else if rel > c.scrollL+cw {
		// The caret may overhang the content edge into the padding: browsers
		// scroll to the text's end and snap the offset down to a whole pixel
		// (observed in browsers).
		c.scrollL = math.Floor(rel - cw)
	}
	if c.scrollL < 0 {
		c.scrollL = 0
	}
}

// ---- composition -----------------------------------------------------------

// CompositionUpdate sets the input-method composition of the focused text
// control: text is the preedit string and caret the caret's offset in it.
// The first call opens the composition at the selection, replacing the
// selected text.
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) CompositionUpdate(text string, caret int) Change {
	m := p.markFrame()
	p.compositionUpdate(text, caret)
	return p.changeSince(m)
}

func (p *Page) compositionUpdate(text string, caret int) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.compositionUpdate(text, caret) })
		return
	}
	id := p.in().focus
	c := p.control(id)
	if !p.editable(c, id) {
		return
	}
	start := false
	if c.comp == nil {
		p.openComposition(id, c)
		start = true
	}
	c.comp.text = c.filterInsert(text)
	c.comp.caret = caret
	if c.comp.caret < 0 || c.comp.caret > utf16Len(c.comp.text) {
		c.comp.caret = utf16Len(c.comp.text)
	}
	_ = start
	p.dispatchTrusted(id, "compositionupdate", true, true, func(e *Event) { e.Data = text })
	p.dispatchTrusted(id, "beforeinput", true, false, func(e *Event) { e.InputType, e.Data, e.IsComposing = "insertCompositionText", text, true })
	p.touchControl(id, c)
	p.dispatchTrusted(id, "input", true, false, func(e *Event) { e.InputType, e.Data, e.IsComposing = "insertCompositionText", text, true })
}

// CompositionCommit ends the composition, inserting text (an empty string
// cancels it).
//
// It returns what the call changed, so a host loop can skip painting after a
// [ChangeNone].
func (p *Page) CompositionCommit(text string) Change {
	m := p.markFrame()
	p.compositionCommit(text)
	return p.changeSince(m)
}

func (p *Page) compositionCommit(text string) {
	if c := p.focusedFrame(); c != nil {
		p.routeToChild(c, func() { c.compositionCommit(text) })
		return
	}
	id := p.in().focus
	c := p.control(id)
	if c == nil || c.comp == nil {
		return
	}
	p.compositionEnd(id, c, text, true)
}

func (p *Page) compositionEnd(id NodeID, c *ctl, text string, commit bool) {
	comp := c.comp
	if comp == nil {
		return
	}
	text = c.filterInsert(text)
	if commit {
		// the input method's last update names the final text (UI Events
		// section 5.7; observed in browsers)
		p.dispatchTrusted(id, "compositionupdate", true, true, func(e *Event) { e.Data = text })
		p.dispatchTrusted(id, "beforeinput", true, false, func(e *Event) { e.InputType, e.Data, e.IsComposing = "insertCompositionText", text, true })
	}
	c.comp = nil
	c.setSel(comp.at, comp.at)
	if ml := p.maxLength(id); ml >= 0 {
		text = truncateUnits(text, ml-utf16Len(c.value))
	}
	if text != "" {
		c.pushUndo("")
		bo := byteOffset(c.value, comp.at)
		c.value = c.value[:bo] + text + c.value[bo:]
		c.dirty = true
		pos := comp.at + utf16Len(text)
		c.setSel(pos, pos)
		c.noteAfter()
	}
	p.touchControl(id, c)
	if text != "" || commit {
		p.dispatchTrusted(id, "input", true, false, func(e *Event) {
			e.InputType, e.Data, e.DataNull, e.IsComposing = "insertCompositionText", text, text == "", commit
		})
	}
	p.dispatchTrusted(id, "compositionend", true, true, func(e *Event) { e.Data = text })
}

// lastRuneBefore returns the code point that ends at UTF-16 offset u of s.
func lastRuneBefore(s string, u int) rune {
	bo := byteOffset(s, u)
	r, _ := utf8.DecodeLastRuneInString(s[:bo])
	return r
}

// isCombiningMark reports whether r is a nonspacing or enclosing mark other
// than a variation selector, which belongs to the character before it.
func isCombiningMark(r rune) bool {
	if r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE01EF {
		return false
	}
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r)
}
