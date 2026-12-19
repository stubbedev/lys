package onerender

import "math"

// The editing commands a menu, a touch toolbar or a shortcut layer calls
// directly. Each does what its keyboard shortcut does on the focused text
// control, with the same events (beforeinput, input, copy, cut, paste) and
// the same clipboard ([Page.SetClipboard]); Copy and SelectAll also work on
// the selected text of the document when no text control has the focus.

// focusedText returns the focused text control, or nil.
func (p *Page) focusedText() (NodeID, *ctl) {
	id := p.in().focus
	c := p.control(id)
	if c == nil || !c.isTextEditable() {
		return NoNode, nil
	}
	return id, c
}

// Undo undoes the last edit of the focused text control (the shortcut is
// Ctrl+Z). It returns false when there is nothing to undo, the control is
// read-only or disabled, or no text control has the focus.
func (p *Page) Undo() bool { return p.history(false) }

// Redo redoes the edit Undo took back (Ctrl+Y or Ctrl+Shift+Z), with the same
// results as Undo.
func (p *Page) Redo() bool { return p.history(true) }

func (p *Page) history(redo bool) bool {
	id, c := p.focusedText()
	if c == nil || !p.editable(c, id) {
		return false
	}
	stack := c.undo
	if redo {
		stack = c.redo
	}
	if len(stack) == 0 {
		return false
	}
	p.undoRedo(id, c, redo)
	return true
}

// SelectAll selects all the text of the focused text control; with no text
// control focused it selects all the text of the document (Ctrl+A).
func (p *Page) SelectAll() {
	if id, c := p.focusedText(); c != nil {
		p.trackSelection(id, c, func() {
			c.lastEdit = ""
			c.setSel(0, utf16Len(c.value))
		})
		p.touchControl(id, c)
		return
	}
	p.selectAllText()
}

// Copy puts the selected text on the clipboard: the selection of the focused
// text control, else the selected text of the document. It returns whether
// text was written; a listener that cancels the copy event, a password field
// and an empty selection write nothing.
func (p *Page) Copy() bool {
	if id, c := p.focusedText(); c != nil {
		return p.copyCut(id, c, false)
	}
	s := p.SelectedText()
	target := p.keyTarget()
	if p.sel != nil {
		if par := p.tree.Parent(p.sel.focus.Node); par != NoNode {
			target = par
		}
	}
	if !p.dispatchTrusted(target, "copy", true, true, nil) || s == "" {
		return false
	}
	p.in().clip.WriteText(s)
	return true
}

// Cut moves the selection of the focused text control to the clipboard (Ctrl+X).
// It returns whether text was written; a read-only control copies but keeps
// its text.
func (p *Page) Cut() bool {
	id, c := p.focusedText()
	if c == nil {
		return false
	}
	return p.copyCut(id, c, true)
}

// Paste replaces the selection of the focused text control with the
// clipboard's text (Ctrl+V). It returns whether the text was inserted.
func (p *Page) Paste() bool {
	id, c := p.focusedText()
	if c == nil {
		return false
	}
	return p.pasteInto(id, c)
}

// ---- composition -----------------------------------------------------------

// Composition describes an input-method composition in progress.
type Composition struct {
	// Start is the UTF-16 offset in the control's value where the
	// composition text begins, and End where it ends: the target range the
	// input method replaces. The composition text is held outside the value
	// until it commits, so End-Start is the length of Text in UTF-16 units.
	Start, End int
	// Text is the composition string shown underlined.
	Text string
	// Caret is the caret's offset inside Text.
	Caret int
}

// Composing reports whether the focused text control has a composition in
// progress.
func (p *Page) Composing() bool { return p.composing(p.in().focus) }

// Composition returns the composition in progress in the focused text
// control.
func (p *Page) Composition() (Composition, bool) {
	id := p.in().focus
	c := p.control(id)
	if c == nil || c.comp == nil {
		return Composition{}, false
	}
	return Composition{Start: c.comp.at, End: c.comp.at + utf16Len(c.comp.text), Text: c.comp.text, Caret: c.comp.caret}, true
}

// CompositionStart begins a composition at the selection of the focused,
// editable text control, replacing selected text, before the first
// preedit string arrives. [Page.CompositionUpdate] opens one by itself when
// none is open; call this to fire compositionstart earlier. It returns false
// when a composition is already open or no editable text control has the
// focus.
func (p *Page) CompositionStart() bool {
	id := p.in().focus
	c := p.control(id)
	if !p.editable(c, id) || c.comp != nil {
		return false
	}
	p.openComposition(id, c)
	return true
}

func (p *Page) openComposition(id NodeID, c *ctl) {
	a, b := c.selRange()
	if a != b {
		p.replaceRange(id, c, a, b, "", "deleteContentBackward", "")
	}
	a, _ = c.selRange()
	c.comp = &composition{at: a}
	p.dispatchTrusted(id, "compositionstart", true, true, func(e *Event) { e.Data = "" })
}

// CompositionRect returns the rectangle of the composition text in viewport
// px, where an input method places its candidate window; with an empty
// composition it is the caret's rectangle.
func (p *Page) CompositionRect() (Rect, bool) {
	id := p.in().focus
	c := p.control(id)
	if c == nil || c.comp == nil {
		return Rect{}, false
	}
	a := p.caretAt(id, c, c.comp.at)
	b := p.caretAt(id, c, c.comp.at+utf16Len(c.comp.text))
	if !a.ok || !b.ok {
		return Rect{}, false
	}
	x0, w := a.x, math.Max(b.x-a.x, 1)
	h := a.h
	if b.y != a.y {
		// the composition wraps: the rectangle covers the lines it spans
		x0, w = math.Min(a.x, b.x), math.Max(math.Abs(b.x-a.x), 1)
		h = b.y + b.h - a.y
	}
	return Rect{x0 - c.scrollL + p.scrollX, a.y + p.scrollY - c.scrollT, w, h}, true
}

// NextCaretBlinkTime returns the host time, at or after now, when the focused
// text control's caret next turns on or off, so a host can sleep until then.
// The caret blinks with a half period of 500 ms from the last edit or caret
// move. It returns +Inf when no text control has the focus.
func (p *Page) NextCaretBlinkTime(now float64) float64 {
	in := p.in()
	if _, c := p.focusedText(); c == nil {
		return math.Inf(1)
	}
	if now < in.caretT {
		return in.caretT
	}
	steps := math.Floor((now-in.caretT)/500) + 1
	return in.caretT + float64(steps*500)
}
