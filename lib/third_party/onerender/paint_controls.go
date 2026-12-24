package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// Native control faces. Browsers paint form controls themselves rather than
// from the style sheet (HTML Standard section 15.5, "Form controls"); the
// colours and metrics below are those observed in Chrome with the default
// look. A control whose author gave it a background or border, or set
// appearance to none, is painted from its style like any other box.

// Item part numbers of the faces drawn here.
const (
	partControl = 340 // + index: the shapes of one control face
	partPopup   = 350 // the open drop-down of a select and its rows
)

// ItemPartSelectPopup is the part number (see [ItemID.Part]) of the items
// that make up the open drop-down of a select. The box and its border are
// owned by the select; each option row is owned by its option.
const ItemPartSelectPopup = partPopup

// nativeLook is what the painter needs to know about how a control was
// styled: whether its face is the native one, and its accent colour.
type nativeLook struct {
	// css is set when the author styled the background or border: the box
	// paints from its style.
	css bool
	// off is set by appearance: none: no native drawing at all.
	off bool
	// base is set by appearance: base (see form_base.go).
	base      bool
	accent    Color
	hasAccent bool
}

func isFormControlName(name string) bool {
	switch name {
	case "input", "textarea", "select", "button", "progress", "meter":
		return true
	}
	return false
}

// applyNative records how a form control was styled.
func applyNative(st *Style, cs *onehtml.ComputedStyle, n onehtml.Node, styles *onehtml.Styles) {
	st.nat = nativeLook{}
	if !isFormControlName(n.Name()) {
		return
	}
	// Only an author's appearance: none counts; a tree built without the
	// user-agent sheet computes none for every control.
	if cs.Get("appearance") == "none" && authorOnlySets(styles, n, func(p, _ string) bool { return p == "appearance" || p == "-webkit-appearance" }) {
		st.nat.off = true
	}
	// A value of revert gives the property back to the user-agent look, so
	// it does not turn the native face off (CSS Basic User Interface 4
	// section 6.2, appearance-disabling properties).
	st.nat.css = authorOnlySets(styles, n, func(p, v string) bool {
		return (hasPrefix(p, "background") || propPrefix("border")(p)) && asciiLower(v) != "revert"
	})
	// CSS Basic User Interface 4 section 6.2: menulist-button is an alias of
	// auto except on a drop-down select, which keeps its drop-down button but
	// takes color, background and border from CSS instead of the native face.
	if n.Name() == "select" && cs.Get("appearance") == "menulist-button" && !selectIsListbox(n) {
		st.nat.css = true
	}
	if v := cs.Get("accent-color"); v != "" && v != "auto" {
		if c, ok := cssColor(v, st.Color); ok {
			st.nat.accent, st.nat.hasAccent = c, true
		}
	}
}

// selectIsListbox reports whether a select element is a list box rather than
// a drop-down: it allows several choices or asks for more than one row.
func selectIsListbox(n onehtml.Node) bool {
	if _, ok := n.Attribute("multiple"); ok {
		return true
	}
	if a, ok := n.Attribute("size"); ok {
		if v, ok := parseNum(trimSpace(a.Value())); ok && v > 1 {
			return true
		}
	}
	return false
}

// authorOnlySets is like authorSets but ignores the user origin too: the
// form look the page itself supplies must not count as the author's.
func authorOnlySets(styles *onehtml.Styles, n onehtml.Node, match func(prop, value string) bool) bool {
	// Declarations are visited in cascade order. `all: revert` rolls every
	// author declaration back (CSS Cascade 5 section 7.3.2), so what was
	// seen before it no longer counts.
	found := false
	visit := func(name, value string) {
		if name == "all" && asciiLower(value) == "revert" {
			found = false
		} else if match(name, value) {
			found = true
		}
	}
	for _, r := range styles.MatchedRules(n) {
		if r.Origin != onehtml.OriginAuthor {
			continue
		}
		for _, d := range r.Declarations {
			visit(asciiLower(d.Name), trimSpace(d.Value))
		}
	}
	if a, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(a.Value()) {
			visit(d.name, trimSpace(d.value))
		}
	}
	return found
}

func rgb8(r, g, b int) Color {
	return Color{float32(r) / 255, float32(g) / 255, float32(b) / 255, 1}
}

func rgba8(r, g, b int, a float32) Color {
	return Color{float32(r) / 255, float32(g) / 255, float32(b) / 255, a}
}

func uniformRadii(r float64) Radii {
	var rr Radii
	for i := range rr {
		rr[i] = r
	}
	return rr
}

// accentOf is the control's accent colour: accent-color, else the default.
func accentOf(st *Style, dark bool) Color {
	if st.nat.hasAccent {
		return st.nat.accent
	}
	if dark {
		return rgb8(153, 200, 255)
	}
	return rgb8(0, 117, 255)
}

// Colours of the native faces in the dark scheme, as observed in Chrome: a
// field is #3b3b3b inside a #858585 edge, a button #6b6b6b, marks and arrows
// near white, and a disabled control is the same colour at a lower alpha.
var (
	darkField  = rgb8(0x3b, 0x3b, 0x3b)
	darkEdge   = rgb8(0x85, 0x85, 0x85)
	darkButton = rgb8(0x6b, 0x6b, 0x6b)
)

// fieldColors are the face and edge of a text field, a drop-down or a
// checkbox or radio box at rest, in the control's colour scheme.
func (c *faceCtx) fieldColors() (face, edge Color) {
	if c.dark {
		if c.off {
			return rgba8(0x3b, 0x3b, 0x3b, 0.3), rgba8(0x85, 0x85, 0x85, 0.3)
		}
		return darkField, darkEdge
	}
	if c.off {
		return rgba8(239, 239, 239, 0.3), rgba8(118, 118, 118, 0.3)
	}
	return rgb8(255, 255, 255), rgb8(118, 118, 118)
}

func isLight(c Color) bool {
	return float32(0.299*c.R)+float32(0.587*c.G)+float32(0.114*c.B) > 0.75
}

// faceCtx is what the face painters share.
type faceCtx struct {
	q      *painter
	node   NodeID
	st     *Style
	g      *boxGeom
	idx    int
	off    bool
	active bool
	// dark is set when the control's used colour scheme is dark (CSS Color
	// Adjust 1 section 2.1): the faces take the browser's dark colours.
	dark bool
	// turned is set while a face is drawn in the turned frame of a control of
	// a vertical writing mode (see turnedFace); pw and ph are the control's
	// physical size.
	turned bool
	pw, ph float64
}

// turnedFace draws a face that is made for a horizontal control, with its
// length along the inline axis, in the turned frame of a vertical control:
// its inline axis runs down the page and its block axis across it, as the
// text of the control does (CSS Writing Modes 4 section 6.2). draw gets the
// control's box in that frame. A horizontal control is drawn as it is.
func (c *faceCtx) turnedFace(bb Rect, draw func(Rect)) {
	mode := c.st.WritingMode
	if !mode.Vertical() {
		draw(bb)
		return
	}
	q := c.q
	q.l.SetNode(c.node)
	if q.l.PushTransform(q.uid(c.node, partTextTurn, 1<<21+c.idx), turnMatrix(mode, bb.X, bb.Y, bb.W, bb.H)) != nil {
		return
	}
	c.idx++
	c.turned, c.pw, c.ph = true, bb.W, bb.H
	draw(Rect{0, 0, bb.H, bb.W})
	c.turned = false
	_ = q.l.PopTransform()
}

func (c *faceCtx) rrect(r Rect, rad float64, col Color) {
	if !(r.W > 0 && r.H > 0) || col.A <= 0 {
		return
	}
	rad = math.Min(rad, math.Min(r.W, r.H)/2)
	c.q.l.SetNode(c.node)
	c.q.l.FillRoundedRect(c.q.uid(c.node, partControl, c.idx), r, uniformRadii(rad), SolidPaint(col))
	c.idx++
}

func (c *faceCtx) ring(r Rect, rad, w float64, col Color) {
	if col.A <= 0 || !(r.W > 0 && r.H > 0) {
		return
	}
	rad = math.Min(rad, math.Min(r.W, r.H)/2)
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: w, Color: col}
	}
	c.q.l.SetNode(c.node)
	c.q.l.DrawBorder(c.q.uid(c.node, partControl, c.idx), r, uniformRadii(rad), sides)
	c.idx++
}

// stroke fills a thick polyline with butt ends as one path whose segments
// all wind the same way, so overlaps at the joints stay solid.
func (c *faceCtx) stroke(pts [][2]float64, w float64, col Color) {
	var b PathBuilder
	for i := 0; i+1 < len(pts); i++ {
		x0, y0, x1, y1 := pts[i][0], pts[i][1], pts[i+1][0], pts[i+1][1]
		dx, dy := x1-x0, y1-y0
		d := gomath.Hypot(dx, dy)
		if d == 0 {
			continue
		}
		nx, ny := float64(-dy/d*w/2), float64(dx/d*w/2)
		b.MoveTo(x0+nx, y0+ny)
		b.LineTo(x1+nx, y1+ny)
		b.LineTo(x1-nx, y1-ny)
		b.LineTo(x0-nx, y0-ny)
		b.Close()
	}
	if len(b.P.Verbs) == 0 {
		return
	}
	c.q.l.SetNode(c.node)
	c.q.l.FillPath(c.q.uid(c.node, partControl, c.idx), b.P, FillNonZero, SolidPaint(col))
	c.idx++
}

// paintNative paints the native face of a control before its children and
// reports whether it replaced the box's own background and border.
func (q *painter) paintNative(f *Fragment, g *boxGeom, st *Style) bool {
	node := f.Node
	if node == NoNode {
		return false
	}
	p := q.p
	t := p.tree
	if st.nat.off {
		// appearance: none removes the native look but not the parts a
		// progress bar and a slider are made of: the track and value of a
		// bar, the thumb of a slider (HTML Standard section 15.5.7 and 15.5.9).
		if t.Kind(node) == NodeElement {
			if c := p.control(node); c != nil && st.nat.base {
				q.paintBaseFace(c, f, g, st)
			} else if c != nil && (c.kind == ckProgress || c.kind == ckRange) {
				fc := &faceCtx{q: q, node: node, st: st, g: g, off: p.Disabled(node), dark: usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)}
				if c.kind == ckProgress {
					fc.turnedFace(g.bb, fc.plainProgress)
				} else {
					fc.turnedFace(g.bb, func(r Rect) { fc.rangeThumb(r, accentOf(st, fc.dark)) })
				}
			}
		}
		return false
	}
	if t.Kind(node) != NodeElement {
		return false
	}
	c := p.control(node)
	if c == nil {
		return false
	}
	switch c.kind {
	case ckText, ckTextarea, ckButton, ckInputButton, ckSelectMenu, ckSelectList:
		if st.nat.css {
			return false
		}
	case ckCheckbox, ckRadio, ckRange, ckProgress, ckMeter:
	default:
		return false
	}
	fc := &faceCtx{q: q, node: node, st: st, g: g, off: p.Disabled(node), dark: usedDarkScheme(st.ColorScheme, p.opts.DarkScheme)}
	fc.active = p.in().active == node
	bb := g.bb
	switch c.kind {
	case ckText, ckTextarea:
		q.paintShadows(node, st, g)
		face, edge := rgb8(255, 255, 255), rgb8(118, 118, 118)
		if fc.off {
			face, edge = rgba8(235, 235, 235, 0.35), rgba8(118, 118, 118, 0.3)
		}
		if fc.dark {
			face, edge = fc.fieldColors()
		}
		fc.rrect(bb, 2, face)
		fc.ring(bb, 2, 1, edge)
		return true
	case ckSelectMenu, ckSelectList:
		q.paintShadows(node, st, g)
		face, edge := rgb8(255, 255, 255), rgb8(118, 118, 118)
		if fc.off {
			face, edge = rgba8(239, 239, 239, 0.3), rgba8(118, 118, 118, 0.3)
		}
		if fc.dark {
			face, edge = fc.fieldColors()
		}
		fc.rrect(bb, 2, face)
		fc.ring(bb, 2, 1, edge)
		return true
	case ckButton, ckInputButton:
		q.paintShadows(node, st, g)
		face, edge := rgb8(239, 239, 239), rgb8(118, 118, 118)
		switch {
		case fc.off:
			face, edge = rgba8(226, 226, 226, 0.6), rgba8(118, 118, 118, 0.3)
		case fc.active:
			face = rgb8(245, 245, 245)
		}
		if fc.dark {
			face, edge = darkButton, darkButton
			switch {
			case fc.off:
				face, edge = rgba8(0x6b, 0x6b, 0x6b, 0.38), rgba8(0x6b, 0x6b, 0x6b, 0.38)
			case fc.active:
				face, edge = rgb8(0x7b, 0x7b, 0x7b), rgb8(0x7b, 0x7b, 0x7b)
			}
		}
		fc.rrect(bb, 3, face)
		fc.ring(bb, 3, 1, edge)
		return true
	case ckCheckbox:
		fc.checkbox(c, bb)
	case ckRadio:
		fc.radio(c, bb)
	case ckRange:
		fc.turnedFace(bb, fc.rangeFace)
	case ckProgress:
		fc.turnedFace(bb, func(r Rect) {
			// Across a vertical line the bar is eight pixels thick, centred
			// (observed in browsers); a horizontal bar fills the control.
			if fc.st.WritingMode.Vertical() && r.H > 8 {
				r = Rect{r.X, r.Y + math.Floor((r.H-8)/2), r.W, 8}
			}
			fc.progress(r)
		})
	case ckMeter:
		fc.turnedFace(bb, fc.meter)
	}
	return false
}

// paintNativeAfter paints what lies on top of a control's content: the arrow
// of a drop-down and the resize handle of a textarea.
func (q *painter) paintNativeAfter(f *Fragment, g *boxGeom, st *Style) {
	node := f.Node
	if node == NoNode || st.nat.off {
		return
	}
	c := q.p.control(node)
	if c == nil {
		return
	}
	fc := &faceCtx{q: q, node: node, st: st, g: g, off: q.p.Disabled(node), idx: 64, dark: usedDarkScheme(st.ColorScheme, q.p.opts.DarkScheme)}
	bb := g.bb
	switch c.kind {
	case ckSelectMenu:
		col := rgb8(16, 16, 16)
		if fc.off {
			col = rgb8(165, 165, 165)
		}
		if fc.dark {
			col = rgb8(0xeb, 0xeb, 0xeb)
			if fc.off {
				col = rgba8(0xeb, 0xeb, 0xeb, 0.4)
			}
		}
		fc.turnedFace(bb, func(bb Rect) {
			r := bb.X + bb.W
			cy := bb.Y + float64(bb.H/2)
			fc.stroke([][2]float64{{r - 12.68, cy - 2.82}, {r - 9, cy + 1.6}, {r - 5, cy - 3.2}}, 2, col)
		})
	case ckTextarea:
		if q.p.resizeNone(node) {
			return
		}
		r, b := bb.X+bb.W, bb.Y+bb.H
		col := rgb8(102, 102, 102)
		if fc.dark {
			col = rgb8(0xa5, 0xa5, 0xa5)
		}
		fc.stroke([][2]float64{{r - 3.5, b - 9.5}, {r - 9.5, b - 3.5}}, 1, col)
		fc.stroke([][2]float64{{r - 3.5, b - 5.5}, {r - 5.5, b - 3.5}}, 1, col)
	}
}

func (c *faceCtx) checkbox(ctl *ctl, bb Rect) {
	size := math.Min(bb.W, bb.H)
	r := Rect{bb.X + float64((bb.W-size)/2), bb.Y + float64((bb.H-size)/2), size, size}
	k := size / 13
	on := ctl.checked || ctl.indet
	accent := accentOf(c.st, c.dark)
	switch {
	case c.off && on:
		accent = rgb8(209, 209, 209)
	case c.off:
	}
	if on {
		c.rrect(r, 2*k, accent)
	} else {
		face, edge := rgb8(255, 255, 255), rgb8(118, 118, 118)
		if c.off {
			face, edge = rgb8(248, 248, 248), rgb8(209, 209, 209)
		}
		if c.dark {
			face, edge = c.fieldColors()
		}
		c.rrect(r, 2*k, edge)
		c.rrect(Rect{r.X + k, r.Y + k, r.W - 2*k, r.H - 2*k}, math.Max(0, 2*k-k), face)
		return
	}
	mark := rgb8(255, 255, 255)
	switch {
	case c.off:
		mark = rgb8(237, 237, 237)
	case isLight(accent):
		mark = rgb8(0, 0, 0)
	}
	if c.dark && !c.off && isLight(accent) {
		mark = darkField
	}
	if ctl.indet {
		c.rrect(Rect{r.X + float64(3*k), r.Y + float64(5.5*k), 7 * k, 2 * k}, 0, mark)
		return
	}
	pt := func(x, y float64) [2]float64 { return [2]float64{r.X + float64(x*k), r.Y + float64(y*k)} }
	c.stroke([][2]float64{pt(3.2, 6.4), pt(5.5, 8.7), pt(9.7, 2.8)}, 1.9*k, mark)
}

func (c *faceCtx) radio(ctl *ctl, bb Rect) {
	size := math.Min(bb.W, bb.H)
	r := Rect{bb.X + float64((bb.W-size)/2), bb.Y + float64((bb.H-size)/2), size, size}
	k := size / 13
	face, edge := rgb8(255, 255, 255), rgb8(118, 118, 118)
	dot := accentOf(c.st, c.dark)
	if c.off {
		face, edge = rgb8(248, 248, 248), rgb8(209, 209, 209)
		dot = rgb8(209, 209, 209)
	}
	if c.dark {
		face, edge = c.fieldColors()
	}
	if ctl.checked {
		edge = dot
	}
	in := func(d float64) Rect { return Rect{r.X + d, r.Y + d, r.W - float64(2*d), r.H - float64(2*d)} }
	c.rrect(r, size/2, edge)
	c.rrect(in(k), float64(size/2)-k, face)
	if ctl.checked {
		c.rrect(in(float64(3*k)), float64(size/2)-float64(3*k), face)
		c.rrect(in(float64((13-7)/2*k)), 3.5*k, dot)
	}
}

// partRel returns a control part's box relative to the control's own box
// origin, so it can be placed on the box wherever the painter put it.
func (c *faceCtx) partRel(part string, bb Rect) (Rect, bool) {
	p := c.q.p
	r, ok := p.BoundingClientRect(c.node)
	if !ok {
		return Rect{}, false
	}
	pr, ok := p.ControlPart(c.node, part)
	if !ok {
		return Rect{}, false
	}
	dx, dy := pr.X-r.X, pr.Y-r.Y
	if c.turned {
		// The part's box in the turned frame of the control.
		if c.st.WritingMode.flow() == flowSLR {
			return Rect{bb.X + c.ph - dy - pr.H, bb.Y + dx, pr.H, pr.W}, true
		}
		return Rect{bb.X + dy, bb.Y + c.pw - dx - pr.W, pr.H, pr.W}, true
	}
	return Rect{bb.X + dx, bb.Y + dy, pr.W, pr.H}, true
}

func (c *faceCtx) rangeFace(bb Rect) {
	accent := accentOf(c.st, c.dark)
	fill, track, edge := accent, rgb8(239, 239, 239), rgb8(178, 178, 178)
	if c.off {
		fill, track, edge = rgb8(203, 203, 203), rgb8(250, 250, 250), rgb8(210, 210, 210)
	}
	cy := bb.Y + float64(bb.H/2)
	tr := Rect{bb.X + 1, cy - 4, bb.W - 2, 8}
	c.rrect(tr, 4, edge)
	c.rrect(Rect{tr.X + 1, tr.Y + 1, tr.W - 2, tr.H - 2}, 3, track)
	th, ok := c.partRel(ControlPartSliderThumb, bb)
	if !ok {
		th = Rect{bb.X, cy - 8, 16, 16}
	}
	cx := th.X + float64(th.W/2)
	rtl := c.st.Direction == DirectionRTL
	// the part of the track up to the thumb takes the accent colour
	var fr Rect
	if rtl {
		fr = Rect{cx, tr.Y, tr.X + tr.W - cx, tr.H}
	} else {
		fr = Rect{tr.X, tr.Y, cx - tr.X, tr.H}
	}
	if fr.W > 0 {
		q := c.q
		q.l.SetNode(c.node)
		if q.l.PushClipRoundedRect(q.uid(c.node, partControl, c.idx), tr, uniformRadii(4)) == nil {
			c.idx++
			c.rrect(fr, 0, fill)
			q.l.PopClip()
		}
	}
	d := th.W
	c.rrect(Rect{cx - float64(d/2), cy - float64(d/2), d, d}, d/2, fill)
}

// rangeThumb paints only the thumb of a slider, in the frame of the control.
func (c *faceCtx) rangeThumb(bb Rect, fill Color) {
	th, ok := c.partRel(ControlPartSliderThumb, bb)
	if !ok {
		return
	}
	c.rrect(th, th.W/2, fill)
}

// plainProgress paints the track and value of a progress bar whose native
// look is off, filling from the inline-start side.
func (c *faceCtx) plainProgress(bb Rect) {
	frac := progressFraction(c.q.p.tree, c.node)
	c.rrect(bb, 0, rgb8(128, 128, 128))
	if frac <= 0 {
		return
	}
	w := float64(bb.W * frac)
	x := bb.X
	if c.st.Direction == DirectionRTL {
		x = bb.X + bb.W - w
	}
	c.rrect(Rect{x, bb.Y, w, bb.H}, 0, rgb8(0, 128, 0))
}

func (c *faceCtx) progress(bb Rect) {
	frac := progressFraction(c.q.p.tree, c.node)
	h := bb.H
	rad := float64(h / 2)
	c.rrect(bb, rad, rgb8(178, 178, 178))
	c.rrect(Rect{bb.X + 1, bb.Y + 1, bb.W - 2, bb.H - 2}, math.Max(0, rad-1), rgb8(239, 239, 239))
	q := c.q
	w := 0.0
	x := bb.X
	if frac < 0 {
		// indeterminate: a chunk from 0.24 to 0.44 of the width
		x = bb.X + float64(0.24*bb.W)
		w = 0.2 * bb.W
	} else {
		w = float64(bb.W * frac)
		if c.st.Direction == DirectionRTL {
			x = bb.X + bb.W - w
		}
	}
	if w <= 0 {
		return
	}
	q.l.SetNode(c.node)
	if q.l.PushClipRoundedRect(q.uid(c.node, partControl, c.idx), bb, uniformRadii(rad)) == nil {
		c.idx++
		c.rrect(Rect{x, bb.Y, w, bb.H}, 0, accentOf(c.st, c.dark))
		q.l.PopClip()
	}
}

func (c *faceCtx) meter(bb Rect) {
	bar, ok := c.partRel(ControlPartMeterBar, bb)
	if !ok {
		return
	}
	c.rrect(bar, 4, rgb8(203, 203, 203))
	c.rrect(Rect{bar.X + 1, bar.Y + 1, bar.W - 2, bar.H - 2}, 3, rgb8(239, 239, 239))
	var col Color
	region := ""
	switch meterRegion(c.q.p.tree, c.node) {
	case ControlPartMeterOptimum:
		col, region = rgb8(16, 124, 16), ControlPartMeterOptimum
	case ControlPartMeterSuboptimum:
		col, region = rgb8(255, 185, 0), ControlPartMeterSuboptimum
	default:
		col, region = rgb8(216, 59, 1), ControlPartMeterEvenLess
	}
	fr, ok := c.partRel(region, bb)
	if !ok || fr.W <= 0 {
		return
	}
	q := c.q
	q.l.SetNode(c.node)
	inner := Rect{bar.X + 1, bar.Y + 1, bar.W - 2, bar.H - 2}
	if q.l.PushClipRoundedRect(q.uid(c.node, partControl, c.idx), inner, uniformRadii(3)) == nil {
		c.idx++
		c.rrect(fr, 0, col)
		q.l.PopClip()
	}
}

// paintPopup paints the open drop-down of a select in the top layer, after
// everything else and outside every clip (CSS Position 4 section 5.1).
func (q *painter) paintPopup() {
	p := q.p
	sel := p.in().open
	if sel == NoNode || !p.tree.valid(sel) {
		return
	}
	box, rows, ok := p.popupGeometry(sel)
	if !ok || len(rows) == 0 {
		return
	}
	box.X, box.Y = box.X-q.part.X, box.Y-q.part.Y
	st := p.tree.nodes[sel].style
	if st == nil {
		return
	}
	l := q.l
	l.SetNode(sel)
	rad := uniformRadii(2)
	l.FillRoundedRect(q.uid(sel, partPopup, 0), box, rad, SolidPaint(rgb8(255, 255, 255)))
	var sides [4]BorderSide
	for i := range sides {
		sides[i] = BorderSide{Style: BorderSolid, Width: 1, Color: rgb8(118, 118, 118)}
	}
	l.DrawBorder(q.uid(sel, partPopup, 1), box, rad, sides)
	opts := p.selectOptions(sel)
	line, _, _ := p.lineBox(st)
	rowH := line + 4
	hi := p.in().hi
	for i, oi := range rows {
		if oi < 0 || oi >= len(opts) {
			continue
		}
		o := opts[oi]
		row := Rect{box.X + 1, box.Y + 1 + float64(float64(i)*rowH), box.W - 2, rowH}
		col := st.Color
		l.SetNode(o)
		if oi == hi {
			l.FillRect(q.uid(o, partPopup, 0), row, SolidPaint(rgb8(25, 103, 210)))
			col = rgb8(255, 255, 255)
		} else {
			l.FillRect(q.uid(o, partPopup, 0), row, SolidPaint(rgb8(255, 255, 255)))
			if p.Disabled(o) {
				col = rgb8(165, 165, 165)
			}
		}
		label := p.optionLabel(o)
		run := q.shapeEllipsis(label, st)
		if run == nil || len(run.Glyphs) == 0 {
			continue
		}
		xs := make([]float64, len(run.Glyphs))
		cl := make([]int32, len(run.Glyphs))
		w := 0.0
		for k := range run.Glyphs {
			xs[k] = w
			w += run.Advances[k]
			cl[k] = int32(run.Clusters[k])
		}
		_, met, _ := p.lineBox(st)
		base := row.Y + float64((rowH-(met.ascent+met.descent))/2) + met.ascent
		pen := row.X + 4
		l.DrawGlyphRun(q.uid(o, partPopup, 1), GlyphRunSpec{
			Face: p.runFace(run.Face, st), Size: run.Size, Origin: [2]float64{pen, base}, Color: col,
			Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: label,
			Bounds: Rect{pen, base - met.ascent, w, met.ascent + met.descent},
		})
	}
}

// isMenuSelect reports whether a select is a drop-down rather than a listbox.
func (p *Page) isMenuSelect(id NodeID) bool {
	c := p.control(id)
	return c != nil && c.kind == ckSelectMenu
}
