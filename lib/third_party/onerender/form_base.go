package onerender

import (
	"math"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// The basic appearance of form controls (CSS Forms 1, section 2 and the
// basic appearance style sheet in its appendix). A control whose author
// wrote appearance: base is drawn from its style rather than from the native
// face, and takes the look below wherever the author has not styled the
// property: the colour and font of its parent, a thin border in the text
// colour, no background, and, for buttons, padding and rounded corners. The
// sizes and corner radii follow what browsers show for the sheet today (as
// observed, they differ a little from the draft's wording).

// authoredAppearance returns the author's last appearance value for a
// control, lower-cased, or "" when the author wrote none. A later
// `all: revert` takes it back.
func authoredAppearance(styles *onehtml.Styles, n onehtml.Node) string {
	v := ""
	visit := func(name, value string) {
		switch name {
		case "appearance", "-webkit-appearance":
			v = asciiLower(value)
		case "all":
			if asciiLower(value) == "revert" {
				v = ""
			}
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
	return v
}

// baseKind groups the controls the basic appearance restyles.
type baseKind uint8

const (
	baseNone baseKind = iota
	baseText
	baseButton
	baseColor
	baseBar
)

func baseKindOf(n onehtml.Node) baseKind {
	switch n.Name() {
	case "textarea":
		return baseText
	case "button":
		return baseButton
	case "progress", "meter":
		return baseBar
	case "input":
		t := ""
		if a, ok := n.Attribute("type"); ok {
			t = asciiLower(trimSpace(a.Value()))
		}
		switch t {
		case "button", "submit", "reset":
			return baseButton
		case "color":
			return baseColor
		case "checkbox", "radio", "range", "file", "image", "hidden":
			return baseNone
		}
		return baseText
	}
	return baseNone
}

// applyBase gives a control with appearance: base its basic look. ps is the
// parent's style.
func applyBase(st *Style, ps *Style, n onehtml.Node, styles *onehtml.Styles) {
	if !isFormControlName(n.Name()) {
		return
	}
	k := baseKindOf(n)
	if k == baseNone || authoredAppearance(styles, n) != "base" {
		return
	}
	st.nat.off, st.nat.base = true, true
	sets := func(match func(string) bool) bool {
		return authorOnlySets(styles, n, func(p, _ string) bool { return match(p) })
	}
	isRadius := func(p string) bool { return hasPrefix(p, "border") && len(p) > 7 && p[len(p)-7:] == "-radius" }
	if ps != nil {
		if !sets(propIs("color")) {
			st.Color = ps.Color
		}
		if !sets(func(p string) bool { return hasPrefix(p, "font") || p == "line-height" }) {
			st.FontFamily, st.FontSize, st.FontWeight = ps.FontFamily, ps.FontSize, ps.FontWeight
			st.FontStyle, st.FontObliqueAngle, st.FontStretch = ps.FontStyle, ps.FontObliqueAngle, ps.FontStretch
			st.LineHeight, st.LineHeightNormal, st.LineHeightNumber = ps.LineHeight, ps.LineHeightNormal, ps.LineHeightNumber
		}
	}
	if !sets(propIs("box-sizing")) {
		st.BoxSizing = BoxSizingBorder
	}
	if !sets(func(p string) bool { return hasPrefix(p, "background") }) {
		st.BackgroundColor = Color{}
	}
	isColorProp := func(p string) bool { return p == "border" || len(p) > 6 && p[len(p)-6:] == "-color" }
	if !sets(func(p string) bool { return hasPrefix(p, "border") && !isRadius(p) && !isColorProp(p) || p == "border" }) {
		setBorderAll(st, 1, BorderSolid, nil)
	}
	if !sets(func(p string) bool { return hasPrefix(p, "border") && !isRadius(p) && isColorProp(p) }) {
		for i := range st.BorderColor {
			st.BorderColor[i] = st.Color
		}
	}
	setPad := func(block, inline float64) {
		if sets(func(p string) bool { return hasPrefix(p, "padding") }) {
			return
		}
		st.Padding = [4]Length{PxLength(block), PxLength(inline), PxLength(block), PxLength(inline)}
	}
	setRadius := func(r float64) {
		if sets(isRadius) {
			return
		}
		for i := range st.BorderRadius {
			st.BorderRadius[i] = [2]Length{PxLength(r), PxLength(r)}
		}
	}
	switch k {
	case baseText:
		setPad(0, 0)
	case baseButton:
		setPad(0.25*st.FontSize, 0.5*st.FontSize)
		setRadius(0.5 * st.FontSize)
	case baseColor:
		setPad(0, 0)
		setRadius(0.5 * st.FontSize)
		if !sets(propIs("width", "inline-size")) {
			st.Width = PxLength(24)
		}
		if !sets(propIs("height", "block-size")) {
			st.Height = PxLength(24)
		}
	case baseBar:
		setPad(0, 0)
		if !sets(propIs("width", "inline-size")) {
			st.Width = PercentLength(100)
		}
		if !sets(propIs("height", "block-size")) {
			// A meter is one em high including its border; a progress bar
			// is an em of track inside its border (as observed).
			h := st.FontSize
			if n.Name() == "progress" {
				h += st.BorderWidth[EdgeTop] + st.BorderWidth[EdgeBottom]
			}
			st.Height = PxLength(h)
		}
	}
}

// paintBaseFace paints the part of a basic-appearance control that its style
// does not: the value of a progress bar or meter, filling the content box
// from the inline-start side, and the swatch of a colour input.
func (q *painter) paintBaseFace(c *ctl, f *Fragment, g *boxGeom, st *Style) {
	node := f.Node
	fc := &faceCtx{q: q, node: node, st: st, g: g}
	cb := g.cb
	if !(cb.W > 0 && cb.H > 0) {
		return
	}
	fill := func(frac float64, col Color) {
		if !(frac > 0) {
			return
		}
		w := float64(cb.W * math.Min(frac, 1))
		x0, x1 := cb.X, cb.X+w
		if st.Direction == DirectionRTL {
			x0, x1 = cb.X+cb.W-w, cb.X+cb.W
		}
		d := q.dpr
		x0, x1 = math.Round(x0*d)/d, math.Round(x1*d)/d
		fc.rrect(Rect{x0, cb.Y, x1 - x0, cb.H}, 0, col)
	}
	switch c.kind {
	case ckText:
		if c.typ == "color" {
			// The swatch fills the padding box, inside the rounded border.
			if col, ok := cssColor(trimSpace(c.value), st.Color); ok {
				rad := 0.0
				if len(st.BorderRadius) > 0 && st.BorderRadius[0][0].Kind == LengthPx {
					rad = math.Max(0, st.BorderRadius[0][0].Px-math.Max(st.BorderWidth[0], 1))
				}
				// The swatch is clipped to the padding box's rounded corners.
				q.l.SetNode(node)
				if q.l.PushClipRoundedRect(q.uid(node, partControl, 60), g.cb, uniformRadii(rad)) == nil {
					fc.rrect(g.cb, 0, col)
					q.l.PopClip()
				}
			}
		}
	case ckProgress:
		// An indeterminate bar has no fill.
		fill(progressFraction(q.p.tree, node), st.Color)
	case ckMeter:
		col := rgb8(0, 128, 0)
		switch meterRegion(q.p.tree, node) {
		case ControlPartMeterSuboptimum:
			col = rgb8(255, 165, 0)
		case ControlPartMeterEvenLess:
			col = rgb8(255, 0, 0)
		}
		fill(meterFraction(q.p.tree, node), col)
	}
}
