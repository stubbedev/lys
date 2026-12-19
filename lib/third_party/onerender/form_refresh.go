package onerender

import (
	"math"
	"regexp"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// formsState is what a page keeps for its form controls and the user's
// interaction with them.
type formsState struct {
	ctls map[NodeID]*ctl
	in   *interaction
	// patterns caches compiled pattern attributes.
	patterns map[string]*regexp.Regexp
	// autofocused is set once the page has looked for an autofocus element.
	autofocused bool
}

func (p *Page) formsOf() *formsState {
	if p.forms == nil {
		p.forms = &formsState{ctls: map[NodeID]*ctl{}}
	}
	return p.forms
}

// control returns the control state of an element, nil when it is not a
// control or has not been seen by a layout yet.
func (p *Page) control(id NodeID) *ctl {
	if p.forms == nil {
		return nil
	}
	return p.forms.ctls[id]
}

// inheritedStyle returns a style with the inherited properties of parent and
// the initial values of the rest: the style of an element the page adds
// inside a control.
func inheritedStyle(parent *Style) *Style {
	s := NewStyle()
	s.Direction, s.Bidi = parent.Direction, UnicodeBidiNormal
	s.Color = parent.Color
	s.FontFamily, s.FontSize, s.FontWeight, s.FontStyle, s.FontStretch = parent.FontFamily, parent.FontSize, parent.FontWeight, parent.FontStyle, parent.FontStretch
	s.FontNoSynthWeight, s.FontNoSynthStyle, s.FontNoKerning, s.FontNoLigatures = parent.FontNoSynthWeight, parent.FontNoSynthStyle, parent.FontNoKerning, parent.FontNoLigatures
	s.FontOpticalNone, s.FontFeatures, s.FontVariations = parent.FontOpticalNone, parent.FontFeatures, parent.FontVariations
	s.FontSizeAdjust = parent.FontSizeAdjust
	s.FontCaps, s.FontNoSynthSmallCaps = parent.FontCaps, parent.FontNoSynthSmallCaps
	s.FontNoSynthPosition = parent.FontNoSynthPosition
	s.TextSpacingTrim, s.TextBoxEdge, s.Emph = parent.TextSpacingTrim, parent.TextBoxEdge, parent.Emph
	s.HangingPunctuation = parent.HangingPunctuation
	s.LineHeightNormal, s.LineHeight, s.LineHeightNumber = parent.LineHeightNormal, parent.LineHeight, parent.LineHeightNumber
	s.LetterSpacing, s.WordSpacing = parent.LetterSpacing, parent.WordSpacing
	s.TextIndent, s.TextAlign, s.Collapse, s.NoWrap = parent.TextIndent, parent.TextAlign, parent.Collapse, parent.NoWrap
	s.OverflowWrap, s.WordBreak, s.LineBreakAnywhere, s.Hyphens = parent.OverflowWrap, parent.WordBreak, parent.LineBreakAnywhere, parent.Hyphens
	s.LineBreak = parent.LineBreak
	s.TextTransform, s.TextFullWidth, s.TextFullSizeKana, s.TabSize, s.TabSizeIsLength = parent.TextTransform, parent.TextFullWidth, parent.TextFullSizeKana, parent.TabSize, parent.TabSizeIsLength
	s.Visible, s.Pointer = parent.Visible, parent.Pointer
	return s
}

// refreshControls brings the page's form controls in line with the styled
// tree: it classifies elements, keeps the synthetic content of each control
// (the value text, the placeholder, a select's label), and works out the
// sizes controls bring to layout. It runs before boxes are made.
func (p *Page) refreshControls() {
	t := p.tree
	fs := p.formsOf()
	for i := 1; i < len(t.nodes); i++ {
		n := &t.nodes[i]
		id := NodeID(i)
		if n.kind != NodeElement || n.removed || n.synth || (id != t.root && n.parent == NoNode) {
			continue
		}
		typ := ""
		if n.tag == "input" {
			typ = inputType(t, id)
		}
		k := controlKind(n.tag, typ, t, id)
		c := fs.ctls[id]
		if k == ckNone {
			if c != nil {
				p.dropSynth(id, c)
				delete(fs.ctls, id)
			}
			continue
		}
		if c != nil && (c.kind != k || c.typ != typ) {
			p.dropSynth(id, c)
			c = nil
			// A control that changed what it is makes another kind of box.
			t.markDirty(id)
			if p.rootBox != nil && len(p.boxOf) > int(id) {
				p.rebuildOwner(id)
			}
		}
		if c == nil {
			c = &ctl{kind: k, typ: typ, selIndex: -1}
			fs.ctls[id] = c
			p.initControl(id, c)
		}
		p.refreshControl(id, c)
	}
}

// dropSynth removes the page-made children of a control.
func (p *Page) dropSynth(id NodeID, c *ctl) {
	t := p.tree
	for _, k := range [...]*NodeID{&c.kidPH, &c.kidText, &c.kidRC} {
		if *k != NoNode && t.valid(*k) {
			t.Remove(*k)
			t.Free(*k)
		}
		*k = NoNode
	}
	c.kidPHT = NoNode
	c.kidRT, c.kidRTh, c.kidRF = NoNode, NoNode, NoNode
	c.shown = ""
}

// initControl reads the state the markup gives a control (HTML Standard
// section 4.10.5.1, value sanitization; section 4.10.18.1 for textarea).
func (p *Page) initControl(id NodeID, c *ctl) {
	t := p.tree
	switch c.kind {
	case ckText:
		v, _ := t.Attr(id, "value")
		c.value = sanitizeText(c.typ, v)
		c.selA, c.selF = 0, 0
	case ckTextarea:
		v, _ := t.Attr(id, "\x00default")
		c.value = normalizeNewlines(v)
	case ckCheckbox, ckRadio:
		c.checked = t.attrBool(id, "checked")
		c.indet = false
	case ckRange:
		v, ok := t.Attr(id, "value")
		c.value = sanitizeRange(t, id, v, ok)
	}
}

// selectOptions lists the option elements of a select in tree order, looking
// through optgroups.
func (p *Page) selectOptions(id NodeID) []NodeID {
	t := p.tree
	var out []NodeID
	for ch := t.FirstChild(id); ch != NoNode; ch = t.NextSibling(ch) {
		switch t.nodes[ch].tag {
		case "option":
			out = append(out, ch)
		case "optgroup":
			for g := t.FirstChild(ch); g != NoNode; g = t.NextSibling(g) {
				if t.nodes[g].tag == "option" {
					out = append(out, g)
				}
			}
		}
	}
	return out
}

// anyShownOption reports whether the select has an option that makes a row:
// one that is not display: none itself nor inside an optgroup that is.
func (p *Page) anyShownOption(id NodeID) bool {
	t := p.tree
	hidden := func(n NodeID) bool {
		st := t.nodes[n].style
		return st != nil && st.Display == DisplayNone
	}
	for ch := t.FirstChild(id); ch != NoNode; ch = t.NextSibling(ch) {
		switch t.nodes[ch].tag {
		case "option":
			if !hidden(ch) {
				return true
			}
		case "optgroup":
			if hidden(ch) {
				continue
			}
			for g := t.FirstChild(ch); g != NoNode; g = t.NextSibling(g) {
				if t.nodes[g].tag == "option" && !hidden(g) {
					return true
				}
			}
		}
	}
	return false
}

// optionLabel is the text of an option: its label attribute, else its
// text with white space stripped and collapsed (HTML Standard section
// 4.10.10).
func (p *Page) optionLabel(id NodeID) string {
	t := p.tree
	if v, ok := t.Attr(id, "label"); ok && v != "" {
		return v
	}
	return collapseSpaces(p.textContent(id))
}

func (p *Page) optionValue(id NodeID) string {
	if v, ok := p.tree.Attr(id, "value"); ok {
		return v
	}
	return collapseSpaces(p.textContent(id))
}

func (p *Page) textContent(id NodeID) string {
	t := p.tree
	var sb strings.Builder
	stack := []NodeID{id}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.nodes[n].kind == NodeText {
			if !t.nodes[n].synth {
				sb.WriteString(t.nodes[n].text)
			}
			continue
		}
		var kids []NodeID
		for ch := t.nodes[n].first; ch != NoNode; ch = t.nodes[ch].next {
			kids = append(kids, ch)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, kids[i])
		}
	}
	return sb.String()
}

func collapseSpaces(s string) string {
	var sb strings.Builder
	sp := false
	for i := 0; i < len(s); i++ {
		if isHTMLSpace(s[i]) {
			sp = true
			continue
		}
		if sp && sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sp = false
		sb.WriteByte(s[i])
	}
	return sb.String()
}

// syncSelect works out which options of a select are selected (HTML
// Standard section 4.10.7, the selectedness setting algorithm).
func (p *Page) syncSelect(id NodeID, c *ctl) {
	t := p.tree
	opts := p.selectOptions(id)
	multi := t.attrBool(id, "multiple")
	if !c.selDirty {
		c.selSet = c.selSet[:0]
		c.selIndex = -1
		for i, o := range opts {
			if t.attrBool(o, "selected") {
				c.selSet = append(c.selSet, i)
				if !multi {
					c.selSet = c.selSet[len(c.selSet)-1:]
				}
			}
		}
		if !multi && len(c.selSet) == 0 && !selectIsList(t, id) {
			for i, o := range opts {
				if !t.attrBool(o, "disabled") {
					c.selSet = append(c.selSet, i)
					break
				}
			}
		}
	}
	// drop stale indexes
	keep := c.selSet[:0]
	for _, i := range c.selSet {
		if i < len(opts) {
			keep = append(keep, i)
		}
	}
	c.selSet = keep
	if len(c.selSet) > 0 {
		c.selIndex = c.selSet[0]
		if !multi {
			c.selIndex = c.selSet[len(c.selSet)-1]
		}
	} else {
		c.selIndex = -1
	}
}

// setSynthText keeps the text node a control shows as its first synthetic
// child: it exists while text is not empty.
func (p *Page) setSynthText(id NodeID, c *ctl, text string) {
	t := p.tree
	if text == "" {
		if c.kidText != NoNode && t.valid(c.kidText) {
			t.Remove(c.kidText)
			t.Free(c.kidText)
		}
		c.kidText, c.shown = NoNode, ""
		return
	}
	if c.kidText == NoNode || !t.valid(c.kidText) {
		c.kidText = t.newTxt(text)
		t.nodes[c.kidText].synth = true
		t.AppendChild(id, c.kidText)
		c.shown = text
		return
	}
	if t.nodes[c.kidText].parent != id {
		t.AppendChild(id, c.kidText)
	}
	t.SetText(c.kidText, text)
	c.shown = text
}

// setPlaceholder shows or hides the placeholder element of a text control.
func (p *Page) setPlaceholder(id NodeID, c *ctl, text string, show bool) {
	t := p.tree
	if !show {
		if c.kidPH != NoNode && t.valid(c.kidPH) {
			t.Remove(c.kidPH)
			t.Free(c.kidPH)
		}
		c.kidPH, c.kidPHT = NoNode, NoNode
		return
	}
	pst := inheritedStyle(t.nodes[id].style)
	pst.Display = DisplayInline
	pst.Color = Color{0x75 / 255.0, 0x75 / 255.0, 0x75 / 255.0, 1}
	if n := p.DOMNode(id); n.Valid() && p.styles != nil {
		// Author rules for ::placeholder (and the user-agent colour) come from
		// the cascade (CSS Pseudo-Elements 4 section 4.3).
		if cs := p.styles.PseudoStyle(n, "placeholder"); cs != nil {
			own := pst
			pst = ComputedFrom(cs, p.opts.DevicePixelRatio)
			pst.Display = DisplayInline
			// The placeholder takes the writing mode of its control whatever
			// a rule says (CSS Pseudo-Elements 4 section 4.3, the properties
			// that do not apply).
			pst.WritingMode, pst.Direction, pst.TextOrientation = own.WritingMode, own.Direction, own.TextOrientation
		}
	}
	if c.kidPH == NoNode || !t.valid(c.kidPH) {
		c.kidPH = t.newElem("span", pst)
		t.nodes[c.kidPH].synth = true
		c.kidPHT = t.newTxt(text)
		t.nodes[c.kidPHT].synth = true
		t.AppendChild(c.kidPH, c.kidPHT)
		t.AppendChild(id, c.kidPH)
		return
	}
	t.SetStyle(c.kidPH, pst)
	t.SetText(c.kidPHT, text)
}

const bullet = "\u2022"

// displayText is what a text control shows for its value.
func (c *ctl) displayText() string {
	if c.typ == "password" {
		return strings.Repeat(bullet, utf16Len(c.value))
	}
	return c.value
}

// refreshControl updates one control: its synthetic content and sizes.
func (p *Page) refreshControl(id NodeID, c *ctl) {
	t := p.tree
	st := t.nodes[id].style
	if st == nil {
		return
	}
	line, m, ff := p.lineBox(st)
	_ = m
	c.autoW, c.autoH, c.w, c.h, c.center, c.innerPad = 0, 0, 0, 0, false, 0
	switch c.kind {
	case ckText:
		if !c.dirty {
			v, _ := t.Attr(id, "value")
			c.value = sanitizeText(c.typ, v)
			c.clampSel()
		}
		ph, _ := t.Attr(id, "placeholder")
		ph = stripNewlines(ph)
		shown := c.visibleText()
		if st.nat.base && c.typ == "color" {
			// A colour field in the basic appearance shows its swatch, not the
			// text of the value.
			shown = ""
		}
		p.setSynthText(id, c, shown)
		p.setPlaceholder(id, c, ph, c.value == "" && ph != "" && c.comp == nil)
		size := 20
		if v, ok := t.Attr(id, "size"); ok {
			if n, ok := hintNonNeg(v); ok && n > 0 {
				size = n
			}
		}
		spin := 0.0
		if c.typ == "number" {
			// A number field with a valid minimum and maximum sizes itself to the
			// longer of the two, plus its spin button (observed in browsers).
			_, hasSize := t.Attr(id, "size")
			_, okMin := t.numAttr(id, "min")
			_, okMax := t.numAttr(id, "max")
			if !hasSize && okMin && okMax {
				size = max(len(trimHTMLSpace(attrOr(t, id, "min"))), len(trimHTMLSpace(attrOr(t, id, "max"))))
				spin = 15
			}
		}
		avg, bbox := avgCharWidths(ff, st.FontSize)
		avg = roundAvg(avg)
		c.autoW = math.Floor(float64(float64(size-1)*avg)+bbox+0.75) + spin
		c.autoH = line
		c.center = true
	case ckTextarea:
		if !c.dirty {
			v, _ := t.Attr(id, "\x00default")
			c.value = normalizeNewlines(v)
			c.clampSel()
		}
		ph, _ := t.Attr(id, "placeholder")
		ph = normalizeNewlines(ph)
		p.setSynthText(id, c, c.visibleText())
		p.setPlaceholder(id, c, ph, c.value == "" && ph != "" && c.comp == nil)
		cols := atoiClamp(attrOr(t, id, "cols"), 20, 1, 1<<20)
		rows := atoiClamp(attrOr(t, id, "rows"), 2, 1, 1<<20)
		avg, _ := avgCharWidths(ff, st.FontSize)
		avg = roundAvg(avg)
		c.autoW = math.Round(float64(cols) * avg)
		if st.OverflowY == OverflowAuto || st.OverflowY == OverflowScroll {
			c.autoW += 15 // room for a scrollbar, hidden or not (observed in browsers)
		}
		c.autoH = float64(rows) * line
	case ckInputButton:
		label, ok := t.Attr(id, "value")
		if !ok || label == "" {
			switch c.typ {
			case "submit":
				label = "Submit"
			case "reset":
				label = "Reset"
			default:
				label = ""
			}
		}
		p.setSynthText(id, c, stripNewlines(label))
		c.center = true
	case ckButton:
		c.center = true
	case ckCheckbox, ckRadio:
		c.w, c.h = 13, 13
		if p.appearanceNone(id) {
			c.w, c.h = 0, 0
		}
	case ckRange:
		c.autoW = 129
		if !c.dirty {
			v, ok := t.Attr(id, "value")
			c.value = sanitizeRange(t, id, v, ok)
		}
		p.syncRangeParts(id, c)
	case ckProgress:
		c.w, c.h = 10*st.FontSize, st.FontSize
		if st.WritingMode.Vertical() {
			c.w, c.h = c.h, c.w // the bar runs along the vertical line
		}
	case ckMeter:
		c.w, c.h = 5*st.FontSize, st.FontSize
		if st.WritingMode.Vertical() {
			c.w, c.h = c.h, c.w
		}
	case ckImage:
		if v, ok := t.Attr(id, "width"); ok {
			if n, ok := hintNonNeg(v); ok {
				c.w = float64(n)
			}
		}
		if v, ok := t.Attr(id, "height"); ok {
			if n, ok := hintNonNeg(v); ok {
				c.h = float64(n)
			}
		}
	case ckSelectMenu:
		p.syncSelect(id, c)
		opts := p.selectOptions(id)
		label := ""
		if c.selIndex >= 0 && c.selIndex < len(opts) {
			label = p.optionLabel(opts[c.selIndex])
		}
		p.setSynthText(id, c, label)
		maxw := 0.0
		for _, o := range opts {
			w := p.measureString(st, p.optionLabel(o))
			if t.nodes[t.nodes[o].parent].tag == "optgroup" {
				w += 15 // options of a group are indented (observed in browsers)
			}
			if w > maxw {
				maxw = w
			}
		}
		if st.Contain&ContainSize != 0 {
			// Size containment sizes it as a select with no options (CSS
			// Containment 2 section 3.1).
			maxw = 0
		}
		bare := p.appearanceNone(id)
		c.autoW = math.Ceil(maxw) + 20
		if bare {
			c.autoW = math.Ceil(maxw) // no arrow to make room for
		}
		// A drop-down's label is one line of the normal height whatever the
		// author's line-height says (observed in browsers).
		normal := *st
		normal.LineHeightNormal = true
		_, nm, _ := p.lineBox(&normal)
		// Whole pixels of ascent and descent, with no line gap.
		c.autoH = math.Round(nm.ascent) + math.Round(nm.descent)
		// The label sits in an inner block that keeps one pixel above and
		// below it whatever padding the author gives the select (observed in
		// browsers).
		if !bare {
			c.autoH += 2
			c.innerPad = 2
		}
		c.center = true
	case ckSelectList:
		p.syncSelect(id, c)
		rows := listRows(t, id)
		oh := math.Max(line, optMinHeight(st.FontSize)) + 1
		// The options of a one-row multiple select draw no boxes of their own
		// (below), so only other listboxes can have all their options hidden.
		_, multi := t.Attr(id, "multiple")
		oneRow := multi && selectSize(t, id) == 1
		if len(p.selectOptions(id)) == 0 || !oneRow && !p.anyShownOption(id) || st.Contain&ContainSize != 0 {
			// The padding below each option is theirs: a listbox with no
			// options reserves rows without it (observed in browsers).
			oh--
		}
		c.autoH = float64(rows) * oh
		if oneRow {
			// A multiple select of one row is sized like a drop-down: wide
			// enough for its longest label and an arrow, and never narrower
			// than 4.58em of text beside the arrow (observed in browsers),
			// and its options draw no boxes of their own.
			maxw := 0.0
			for _, o := range p.selectOptions(id) {
				if st.Contain&ContainSize == 0 {
					maxw = math.Max(maxw, p.measureString(st, p.optionLabel(o)))
				}
			}
			c.autoW = math.Max(math.Ceil(maxw)+20, math.Round(20+float64(55.0/12*st.FontSize)))
		}
	case ckOptgroup:
		p.setOptgroupLabel(id, c)
	}
}

// optMinHeight is the least height of a listbox row: 1.2em, floored (observed
// in browsers); the product is taken to 1/64 px first, as layout units are.
func optMinHeight(fs float64) float64 { return math.Floor(math.Round(1.2*fs*64) / 64) }

func attrOr(t *Tree, id NodeID, name string) string {
	v, _ := t.Attr(id, name)
	return v
}

// visibleText is the text a text control draws for its value, with the
// composition string spliced in while one is open.
func (c *ctl) visibleText() string {
	s := c.displayText()
	if c.comp != nil && c.typ != "password" {
		b := byteOffset(s, c.comp.at)
		return s[:b] + c.comp.text + s[b:]
	}
	return s
}

// clampSel keeps the selection inside the value.
func (c *ctl) clampSel() {
	n := utf16Len(c.value)
	if c.selA > n {
		c.selA = n
	}
	if c.selF > n {
		c.selF = n
	}
}

// setOptgroupLabel keeps the label row an optgroup shows above its options.
func (p *Page) setOptgroupLabel(id NodeID, c *ctl) {
	t := p.tree
	label, _ := t.Attr(id, "label")
	if label == "" {
		if c.kidPH != NoNode && t.valid(c.kidPH) {
			t.Remove(c.kidPH)
			t.Free(c.kidPH)
		}
		c.kidPH, c.kidPHT = NoNode, NoNode
		return
	}
	st := inheritedStyle(t.nodes[id].style)
	st.Display = DisplayBlock
	st.Padding[EdgeLeft], st.Padding[EdgeRight], st.Padding[EdgeBottom] = PxLength(2), PxLength(2), PxLength(1)
	st.MinHeight = PxLength(optMinHeight(st.FontSize))
	if c.kidPH == NoNode || !t.valid(c.kidPH) {
		c.kidPH = t.newElem("div", st)
		t.nodes[c.kidPH].synth = true
		c.kidPHT = t.newTxt(label)
		t.nodes[c.kidPHT].synth = true
		t.AppendChild(c.kidPH, c.kidPHT)
		t.InsertBefore(id, c.kidPH, t.FirstChild(id))
		return
	}
	t.SetStyle(c.kidPH, st)
	t.SetText(c.kidPHT, label)
}

// ctlAutoW is the content width of a box whose element is a control with a
// width of its own, 0 for any other box.
func (p *Page) ctlAutoW(b *Box) float64 {
	if p.forms == nil || b.Node == NoNode || b.Kind == BoxReplaced {
		return 0
	}
	if c := p.forms.ctls[b.Node]; c != nil {
		return c.autoW
	}
	return 0
}

// ctlAutoH is the content height a control takes when its height is auto.
func (p *Page) ctlAutoH(b *Box) float64 {
	if p.forms == nil || b.Node == NoNode || b.Kind == BoxReplaced {
		return 0
	}
	if c := p.forms.ctls[b.Node]; c != nil {
		return c.autoH
	}
	return 0
}

// isLeafControl reports whether an input makes a replaced box: the types
// that draw no text.
func (p *Page) isLeafControl(id NodeID) bool {
	switch inputType(p.tree, id) {
	case "checkbox", "radio", "image":
		return true
	}
	return false
}

// withSynth puts the page-made children of a control in front of the
// children the document gave it, and drops the document's own for the
// controls that draw their value instead.
func (p *Page) withSynth(id NodeID, want []NodeID) []NodeID {
	t := p.tree
	switch t.nodes[id].tag {
	case "input", "textarea", "progress", "meter":
		want = want[:0]
	}
	var synth []NodeID
	for c := t.nodes[id].first; c != NoNode; c = t.nodes[c].next {
		if t.nodes[c].synth {
			synth = append(synth, c)
		}
	}
	if len(synth) == 0 {
		return want
	}
	return append(synth, want...)
}

// domAttrs lists a document element's attributes for the styled tree. A
// textarea also carries its text as the hidden attribute "\x00default": that
// text is its default value, and the control draws its value instead of
// children.
func domAttrs(n onehtml.Node) []Attr {
	var out []Attr
	for a := range n.Attrs() {
		out = append(out, Attr{Name: a.Name(), Value: a.Value()})
	}
	if n.Is("textarea") {
		out = append(out, Attr{Name: "\x00default", Value: n.TextContent()})
	}
	return out
}

// appearanceNone reports whether the element's appearance is none, which
// makes a control an ordinary box.
func (p *Page) appearanceNone(id NodeID) bool {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return false
	}
	cs := p.styles.ComputedStyle(n)
	return cs != nil && cs.Get("appearance") == "none"
}

// resizeNone reports whether the element's resize is none, which takes the
// drag handle off a textarea (CSS UI 4 section 6.1).
func (p *Page) resizeNone(id NodeID) bool {
	n := p.DOMNode(id)
	if !n.Valid() || p.styles == nil {
		return false
	}
	cs := p.styles.ComputedStyle(n)
	return cs != nil && cs.Get("resize") == "none"
}

// ctlShrinks reports whether a control's automatic width is its content
// width even in block flow (a button, text field or select is not stretched
// by its container; observed in browsers).
func (p *Page) ctlShrinks(b *Box) bool {
	if p.forms == nil || b.Node == NoNode {
		return false
	}
	c := p.forms.ctls[b.Node]
	if c == nil {
		return false
	}
	switch c.kind {
	case ckButton, ckInputButton, ckText, ckTextarea, ckSelectMenu, ckSelectList, ckRange:
		return true
	}
	return false
}

// Fraction returns the position of a progress element (0 to 1, -1 when it
// has no value, as the position attribute) or the filled share of a meter.
func (p *Page) Fraction(id NodeID) (float64, bool) {
	switch p.tree.Tag(id) {
	case "progress":
		return progressFraction(p.tree, id), true
	case "meter":
		return meterFraction(p.tree, id), true
	}
	return 0, false
}

// carryForms keeps the user's interaction with the controls across a reload
// of the same document: focus, hover, the drag state and the control values
// follow their DOM nodes into the new styled tree. A different document
// starts clean. old is the previous forms state and oldDOM the previous
// mapping from styled nodes to DOM indexes.
func (p *Page) carryForms(old *formsState, oldDOM []int32) {
	if old == nil {
		return
	}
	remap := func(id NodeID) NodeID {
		if id == NoNode || id < 0 || int(id) >= len(oldDOM) || oldDOM[id] < 0 {
			return NoNode
		}
		n := p.doc.NodeAt(int(oldDOM[id]))
		if !n.Valid() || n.Index() >= len(p.domNode) {
			return NoNode
		}
		return p.domNode[n.Index()]
	}
	fs := &formsState{ctls: map[NodeID]*ctl{}, patterns: old.patterns, autofocused: old.autofocused}
	for id, c := range old.ctls {
		if nid := remap(id); nid != NoNode {
			c.kidText, c.kidPH, c.kidPHT, c.shown = NoNode, NoNode, NoNode, ""
			fs.ctls[nid] = c
		}
	}
	if in := old.in; in != nil {
		in.focus, in.hover, in.active = remap(in.focus), remap(in.hover), remap(in.active)
		in.downTarget, in.drag, in.dragRange, in.open = remap(in.downTarget), remap(in.drag), remap(in.dragRange), remap(in.open)
		fv := map[NodeID]string{}
		for id, v := range in.focusValue {
			if nid := remap(id); nid != NoNode {
				fv[nid] = v
			}
		}
		la := map[NodeID]int{}
		for id, v := range in.lineAnchor {
			if nid := remap(id); nid != NoNode {
				la[nid] = v
			}
		}
		in.focusValue, in.lineAnchor = fv, la
		fs.in = in
	}
	p.forms = fs
}

// applyAutofocus gives focus to the first element with an autofocus
// attribute that can take it, once per document, after the first layout
// (HTML Standard section 6.6.4, "autofocus processing"). Browsers show the
// focus ring on an element focused this way.
func (p *Page) applyAutofocus() {
	if p.doc == nil {
		return
	}
	fs := p.formsOf()
	if fs.autofocused {
		return
	}
	fs.autofocused = true
	t := p.tree
	for i := 1; i < len(t.nodes); i++ {
		n := &t.nodes[i]
		id := NodeID(i)
		if n.kind != NodeElement || n.removed || n.synth || (id != t.root && n.parent == NoNode) {
			continue
		}
		if !t.attrBool(id, "autofocus") || !p.Focusable(id) {
			continue
		}
		p.Focus(id, FocusOptions{FromKeyboard: true})
		return
	}
}
