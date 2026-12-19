package onerender

import (
	"math"
	"unicode/utf16"
	"unicode/utf8"

	"recursiveai.org/go/onefont"
)

// ctlKind is the kind of form control an element is (HTML Standard section
// 15.5, "Form controls").
type ctlKind uint8

const (
	ckNone ctlKind = iota
	ckText         // an input whose value is one line of text
	ckTextarea
	ckButton      // the button element
	ckInputButton // input of type button, submit or reset
	ckCheckbox
	ckRadio
	ckRange
	ckProgress
	ckMeter
	ckSelectMenu // a drop-down select
	ckSelectList // a listbox select
	ckOption
	ckOptgroup
	ckFieldset
	ckImage // input of type image
	ckHidden
)

// ctl is what a page keeps about one form control: its kind, the sizes the
// control brings to layout, and the state the user changes.
type ctl struct {
	kind ctlKind
	typ  string // the input type, lower-case, "" for other elements
	// w and h are the natural content size of a leaf control; autoW is the
	// content width of a control whose width is auto, autoH the content
	// height it takes when its height is auto (0 for none).
	w, h         float64
	autoW, autoH float64
	// innerPad is the part of autoH that is blank room around the label.
	innerPad float64
	center   bool // the content is centred in a box taller than it

	// state (HTML Standard section 4.10.5.4, the value sanitization
	// algorithms, and 4.10.18.6 for selection)
	value        string
	dirty        bool // the value was changed, so the attribute no longer supplies it
	checked      bool
	checkedDirty bool
	indet        bool
	indetDirty   bool
	selA, selF   int // the selection's anchor and focus, UTF-16 units into value
	lastEdit     string
	scrollL      float64
	scrollT      float64
	selIndex     int   // select: the selected option, -1 for none (single select)
	selSet       []int // select: the selected options, ascending
	selDirty     bool
	undo, redo   []editState
	comp         *composition

	kidText NodeID // the synthetic text node
	kidPH   NodeID // the synthetic placeholder element
	kidPHT  NodeID // its text node
	shown   string // the text last put in kidText
	// the synthetic parts of a range input
	kidRC, kidRT, kidRTh, kidRF NodeID
}

// controlKind classifies an element by tag and attributes.
func controlKind(tag string, typ string, t *Tree, id NodeID) ctlKind {
	switch tag {
	case "input":
		switch typ {
		case "hidden":
			return ckHidden
		case "checkbox":
			return ckCheckbox
		case "radio":
			return ckRadio
		case "range":
			return ckRange
		case "button", "submit", "reset":
			return ckInputButton
		case "image":
			return ckImage
		}
		return ckText
	case "textarea":
		return ckTextarea
	case "button":
		return ckButton
	case "select":
		if selectIsList(t, id) {
			return ckSelectList
		}
		return ckSelectMenu
	case "option":
		return ckOption
	case "optgroup":
		return ckOptgroup
	case "progress":
		return ckProgress
	case "meter":
		return ckMeter
	case "fieldset":
		return ckFieldset
	}
	return ckNone
}

// selectIsList reports whether a select is a listbox: it allows several
// options or shows more than one row (HTML Standard section 4.10.7).
func selectIsList(t *Tree, id NodeID) bool {
	if _, ok := t.Attr(id, "multiple"); ok {
		return true
	}
	return selectSize(t, id) > 1
}

func selectSize(t *Tree, id NodeID) int {
	if v, ok := t.Attr(id, "size"); ok {
		if n, ok := hintNonNeg(v); ok && n > 0 {
			return n
		}
	}
	return 0
}

// listRows is how many rows a listbox shows: its size, or 4 when it has no
// valid size (HTML Standard section 4.10.7 "display size").
func listRows(t *Tree, id NodeID) int {
	if n := selectSize(t, id); n > 0 {
		return n
	}
	return 4
}

func (c *ctl) isTextEditable() bool { return c.kind == ckText || c.kind == ckTextarea }

// attrBool reports whether a boolean attribute is present.
func (t *Tree) attrBool(id NodeID, name string) bool {
	_, ok := t.Attr(id, name)
	return ok
}

func inputType(t *Tree, id NodeID) string {
	v, _ := t.Attr(id, "type")
	return asciiLower(trimHTMLSpace(v))
}

func trimHTMLSpace(s string) string {
	i, j := 0, len(s)
	for i < j && isHTMLSpace(s[i]) {
		i++
	}
	for j > i && isHTMLSpace(s[j-1]) {
		j--
	}
	return s[i:j]
}

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\f' || b == '\r'
}

// utf16Len returns the length of s in UTF-16 code units.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

// byteOffset converts a UTF-16 offset into a byte offset of s, clamping to
// the string and never splitting a surrogate pair.
func byteOffset(s string, u int) int {
	if u <= 0 {
		return 0
	}
	n := 0
	for i, r := range s {
		if n >= u {
			return i
		}
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return len(s)
}

// unitOffset converts a byte offset into UTF-16 units.
func unitOffset(s string, b int) int {
	if b > len(s) {
		b = len(s)
	}
	return utf16Len(s[:b])
}

var _ = utf16.IsSurrogate
var _ = utf8.RuneError

// avgCharWidths returns the font's average character width and the width of
// its bounding box at size px: what the width of a text field is made from
// (observed in browsers; the HTML Standard leaves the size of a text field
// to the user agent).
func avgCharWidths(ff *FontFace, size float64) (avg, bbox float64) {
	if ff == nil || ff.Face == nil {
		return size * 0.5, size
	}
	upem := float64(ff.Face.UnitsPerEm())
	if upem <= 0 {
		upem = 1000
	}
	k := size / upem
	avg = size * 0.5
	if os2 := ff.Face.Table(onefont.TagOS2); len(os2) >= 4 {
		if v := int16(uint16(os2[2])<<8 | uint16(os2[3])); v > 0 {
			avg = float64(v) * k
		}
	}
	bbox = avg
	if head := ff.Face.Table(onefont.TagHead); len(head) >= 44 {
		xmin := int16(uint16(head[36])<<8 | uint16(head[37]))
		xmax := int16(uint16(head[40])<<8 | uint16(head[41]))
		if xmax > xmin {
			bbox = float64(int(xmax)-int(xmin)) * k
		}
	}
	return
}

// roundAvg keeps the average width unless its fraction is half or more, in
// which case it rounds up (observed in browsers).
func roundAvg(a float64) float64 {
	if a-math.Floor(a) >= 0.5 {
		return math.Ceil(a)
	}
	return a
}

// measureString returns the advance of s set in the style's font, without
// spacing rules beyond letter and word spacing.
func (p *Page) measureString(st *Style, s string) float64 {
	if s == "" {
		return 0
	}
	cc := &layoutCtx{p: p, fonts: p.fonts, ts: p.ts, lim: p.limits}
	defer p.fpool.releasePieces(p.fpool.markPieces())
	ps := []byte(s)
	levels := []onefont.BidiLevel{0}
	ps2 := cc.shapePieces(ps, 0, len(ps), st, levels, func(int) int { return 0 }, nil)
	w := 0.0
	for _, pc := range ps2 {
		w += pc.width
	}
	return w
}

// lineBox returns the used line height and the font metrics of a style.
func (p *Page) lineBox(st *Style) (line float64, m fontMetrics, ff *FontFace) {
	if p.fonts == nil {
		return st.FontSize * 1.15, fontMetrics{ascent: st.FontSize * 0.9, descent: st.FontSize * 0.25}, nil
	}
	chain := p.fonts.resolve(st)
	m = chain.metrics(st.FontSize)
	return lineHeightOf(st, m), m, chain.primary
}

func atoiClamp(s string, def, lo, hi int) int {
	n, ok := hintNonNeg(s)
	if !ok {
		return def
	}
	if n < lo || n > hi {
		return def
	}
	return n
}

// selectLabelInset is the padding, in px, before the label of a drop-down.
const selectLabelInset = 4
