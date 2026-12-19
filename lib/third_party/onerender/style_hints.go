package onerender

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// Presentational attributes that HTML maps to style (HTML Standard section
// 15, "Rendering"): cellspacing, cellpadding and border on tables, height on
// rows, width on columns, margins on body, and hspace, vspace and border on
// images. The cascade leaves these out, so they are applied to the computed
// style here, below anything the author's style sheets declare: a hint
// applies only when no author rule or style attribute sets the property.

// hintNonNeg parses an HTML non-negative integer: digits, optionally
// followed by anything that is not a digit (the legacy rules are lenient).
func hintNonNeg(s string) (int, bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\f' || s[i] == '\r') {
		i++
	}
	n, digits := 0, 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		if n < 1<<24 {
			n = n*10 + int(s[i]-'0')
		}
		digits++
		i++
	}
	if digits == 0 {
		return 0, false
	}
	return n, true
}

// hintLength parses a legacy dimension: digits with an optional fraction;
// ok is false for anything else, percentages included (isPct reports those).
func hintDimension(s string) (v float64, isPct, ok bool) {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\f' || s[i] == '\r') {
		i++
	}
	start := i
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		v = float64(v*10) + float64(s[i]-'0')
		i++
	}
	if i == start {
		return 0, false, false
	}
	if i < len(s) && s[i] == '.' {
		i++
		f := 0.1
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			v += float64(f * float64(s[i]-'0'))
			f /= 10
			i++
		}
	}
	return v, i < len(s) && s[i] == '%', true
}

// authorSets reports whether an author rule or the style attribute declares
// any property for which match returns true.
func authorSets(styles *onehtml.Styles, n onehtml.Node, match func(prop string) bool) bool {
	for _, r := range styles.MatchedRules(n) {
		if r.Origin == onehtml.OriginUserAgent {
			continue
		}
		for _, d := range r.Declarations {
			if match(asciiLower(d.Name)) {
				return true
			}
		}
	}
	if a, has := n.Attribute("style"); has {
		for _, d := range splitDeclarations(a.Value()) {
			if match(d.name) {
				return true
			}
		}
	}
	return false
}

func propIs(names ...string) func(string) bool {
	return func(p string) bool {
		for _, n := range names {
			if p == n {
				return true
			}
		}
		return false
	}
}

func propPrefix(prefix string, except ...string) func(string) bool {
	return func(p string) bool {
		if !hasPrefix(p, prefix) {
			return false
		}
		if prefix == "border" && (p == "border-radius" || len(p) > 7 && p[len(p)-7:] == "-radius") {
			// Corner radii do not touch the border's width, style or colour.
			return false
		}
		for _, e := range except {
			if p == e {
				return false
			}
		}
		return true
	}
}

var hintGray = Color{128.0 / 255, 128.0 / 255, 128.0 / 255, 1}

func setBorderAll(st *Style, w float64, style BorderStyle, c *Color) {
	for i := 0; i < 4; i++ {
		st.BorderWidth[i] = w
		st.BorderStyle[i] = style
		if c != nil {
			st.BorderColor[i] = *c
		}
	}
}

// tableAncestor returns the table element a cell, row or group belongs to.
func tableAncestor(n onehtml.Node) (onehtml.Node, bool) {
	p := n.Parent()
	for i := 0; i < 4 && p.Valid(); i++ {
		if p.Is("table") {
			return p, true
		}
		p = p.Parent()
	}
	return onehtml.Node{}, false
}

// hintBorderAttr reads a table's border attribute: whether it sets a border
// and its width in px. An empty or malformed value means 1 (observed in
// browsers).
func hintBorderAttr(t onehtml.Node) (w int, present bool) {
	v, has := t.Get("border")
	if !has {
		return 0, false
	}
	if n, ok := hintNonNeg(v); ok {
		return n, true
	}
	return 1, true
}

// svgSizeHint reads the width or height attribute of an svg element: a
// non-negative length or percentage, auto when it is anything else.
func svgSizeHint(v string) Length {
	v = trimSpace(v)
	if l, ok := ParseLength(v); ok && (l.Kind == LengthPx || l.Kind == LengthPercent) && l.Px >= 0 && l.Pct >= 0 {
		return l
	}
	if px, ok := svgLengthPx(v); ok && px >= 0 {
		return PxLength(px)
	}
	return Length{}
}

// applyHints applies the presentational attributes of an element.
func applyHints(st *Style, n onehtml.Node, styles *onehtml.Styles, dpr float64) {
	if st.ContentHidden {
		// An element hidden until found keeps its size and is searchable, so
		// its contents are not skipped by the default sheet's
		// content-visibility (HTML Standard section 15.3.1; observed in
		// browsers). An author's own content-visibility is left alone.
		if v, ok := n.Get("hidden"); ok && asciiLower(v) == "until-found" && !authorSets(styles, n, propIs("content-visibility")) {
			st.ContentHidden = false
			st.Contain &^= ContainSize
		}
	}
	switch name := n.Name(); name {
	case "svg":
		// The width and height attributes of an svg element are presentational
		// hints for the width and height properties (SVG 2 section 8.2): any
		// declaration of the author, even auto, wins over them.
		if par := n.Parent(); par.Valid() && par.Kind() == onehtml.ElementNode && par.Name() == "svg" {
			return
		}
		if v, ok := n.Get("width"); ok && st.Width.Kind == LengthAuto && !authorSets(styles, n, propIs("width")) {
			st.Width = svgSizeHint(v)
		}
		if v, ok := n.Get("height"); ok && st.Height.Kind == LengthAuto && !authorSets(styles, n, propIs("height")) {
			st.Height = svgSizeHint(v)
		}
	case "marquee":
		// A marquee fills the line it is on when it has no width of its own
		// (observed in browsers: the default sheet gives it the stretch size).
		if st.Width.Kind == LengthAuto && !authorSets(styles, n, propIs("width")) {
			st.Width = Length{Kind: LengthStretch}
		}
	case "hr":
		// HTML Standard section 15.3.3 (the hr element): width, size and align.
		if v, ok := n.Get("width"); ok && !authorSets(styles, n, propIs("width")) {
			if px, isPct, ok := hintDimension(v); ok {
				st.Width = PxLength(px)
				if isPct {
					st.Width = PercentLength(px)
				}
			}
		}
		if v, ok := n.Get("size"); ok && !authorSets(styles, n, propIs("height")) {
			if px, _, ok := hintDimension(v); ok && px > 1 {
				st.Height = PxLength(px - 2) // the two borders make up the rest
			}
		}
		if v, ok := n.Get("align"); ok && !authorSets(styles, n, propPrefix("margin")) {
			switch asciiLower(trimSpace(v)) {
			case "left":
				st.Margin[EdgeLeft], st.Margin[EdgeRight] = PxLength(0), Length{}
			case "right":
				st.Margin[EdgeLeft], st.Margin[EdgeRight] = Length{}, PxLength(0)
			case "center":
				st.Margin[EdgeLeft], st.Margin[EdgeRight] = Length{}, Length{}
			}
		}
	case "table":
		if v, ok := n.Get("cellspacing"); ok {
			if px, isPct, ok := hintDimension(v); ok && !isPct && !authorSets(styles, n, propIs("border-spacing")) {
				st.Table.SpacingH, st.Table.SpacingV = px, px
			}
		}
		if w, ok := hintBorderAttr(n); ok && !authorSets(styles, n, propPrefix("border", "border-spacing", "border-collapse", "border-image")) {
			setBorderAll(st, snapBorder(float64(w), dpr), BorderOutset, &hintGray)
		}
	case "td", "th":
		t, ok := tableAncestor(n)
		if !ok {
			return
		}
		if v, ok := t.Get("cellpadding"); ok {
			if px, isPct, ok := hintDimension(v); ok && !authorSets(styles, n, propPrefix("padding")) {
				l := PxLength(px)
				if isPct {
					l = PercentLength(px)
				}
				for i := range st.Padding {
					st.Padding[i] = l
				}
			}
		}
		if w, ok := hintBorderAttr(t); ok {
			// The cell's border comes from the table's border attribute on
			// each side the author's rules leave alone; a zero border
			// attribute gives the cells none.
			for i, side := range [4]string{"top", "right", "bottom", "left"} {
				side := side
				if authorSets(styles, n, func(p string) bool {
					switch p {
					case "border", "border-width", "border-style", "border-color":
						return true
					}
					return hasPrefix(p, "border-"+side) && p != "border-"+side+"-radius"
				}) {
					continue
				}
				if w == 0 {
					st.BorderWidth[i], st.BorderStyle[i] = 0, BorderNone
				} else {
					st.BorderWidth[i], st.BorderStyle[i], st.BorderColor[i] = snapBorder(1, dpr), BorderInset, hintGray
				}
			}
		}
	case "tr", "tbody", "thead", "tfoot":
		if v, ok := n.Get("height"); ok && !authorSets(styles, n, propIs("height")) {
			if px, isPct, ok := hintDimension(v); ok {
				st.Height = PxLength(px)
				if isPct {
					st.Height = PercentLength(px)
				}
			}
		}
	case "col", "colgroup":
		if v, ok := n.Get("width"); ok && !authorSets(styles, n, propIs("width")) {
			if px, isPct, ok := hintDimension(v); ok {
				st.Width = PxLength(px)
				if isPct {
					st.Width = PercentLength(px)
				}
			}
		}
	case "body":
		if authorSets(styles, n, propPrefix("margin")) {
			return
		}
		for a := range n.Attrs() {
			v, ok := hintNonNeg(a.Value())
			if !ok {
				continue
			}
			px := PxLength(float64(v))
			switch asciiLower(a.Name()) {
			case "leftmargin":
				st.Margin[EdgeLeft] = px
			case "rightmargin":
				st.Margin[EdgeRight] = px
			case "topmargin":
				st.Margin[EdgeTop] = px
			case "bottommargin":
				st.Margin[EdgeBottom] = px
			case "marginwidth":
				st.Margin[EdgeLeft], st.Margin[EdgeRight] = px, px
			case "marginheight":
				st.Margin[EdgeTop], st.Margin[EdgeBottom] = px, px
			}
		}
	case "iframe":
		// frameborder=0 (or no) takes the border the user agent sheet gives
		// a frame away; an author border stays.
		if v, ok := n.Get("frameborder"); ok && !authorSets(styles, n, propPrefix("border")) {
			switch asciiLower(trimSpace(v)) {
			case "0", "no":
				setBorderAll(st, 0, BorderNone, nil)
			}
		}
	case "img":
		if v, ok := n.Get("hspace"); ok && !authorSets(styles, n, propPrefix("margin")) {
			if px, _, ok := hintDimension(v); ok {
				st.Margin[EdgeLeft], st.Margin[EdgeRight] = PxLength(px), PxLength(px)
			}
		}
		if v, ok := n.Get("vspace"); ok && !authorSets(styles, n, propPrefix("margin")) {
			if px, _, ok := hintDimension(v); ok {
				st.Margin[EdgeTop], st.Margin[EdgeBottom] = PxLength(px), PxLength(px)
			}
		}
		if v, ok := n.Get("border"); ok && !authorSets(styles, n, propPrefix("border")) {
			if b, ok := hintNonNeg(v); ok && b > 0 {
				setBorderAll(st, snapBorder(float64(b), dpr), BorderSolid, &st.Color)
			}
		}
		if v, ok := n.Get("align"); ok && !authorSets(styles, n, propIs("vertical-align")) {
			// HTML Standard section 15.4.3 (images): the absolute middle keywords
			// centre the image on the line; middle centres it on the baseline
			// (-webkit-baseline-middle, observed in browsers).
			switch asciiLower(trimSpace(v)) {
			case "bottom":
				// bottom sits on the baseline; the line's bottom is absbottom.
				st.VerticalAlign = VerticalAlign{Kind: VerticalAlignBaseline}
			case "absbottom":
				st.VerticalAlign = VerticalAlign{Kind: VerticalAlignBottom}
			case "middle":
				st.VerticalAlign = VerticalAlign{Kind: VerticalAlignBaselineMiddle}
			case "absmiddle", "abscenter":
				st.VerticalAlign = VerticalAlign{Kind: VerticalAlignMiddle}
			}
		}
	}
}

// fixWebkitAlign sets Style.WebkitAlign: from the computed text-align when it
// is one of the -webkit- keywords, from the align attribute of a table cell
// (HTML Standard section 15.3.10, which maps it to those keywords), or
// inherited from the parent, since text-align inherits.
func fixWebkitAlign(st *Style, cs *onehtml.ComputedStyle, parent *Style, styles *onehtml.Styles, n onehtml.Node) {
	set := func(k WebkitAlign) {
		st.WebkitAlign = k
		st.WebkitOwn = true
		switch k {
		case WebkitAlignLeft:
			st.TextAlign = TextAlignLeft
		case WebkitAlignRight:
			st.TextAlign = TextAlignRight
		case WebkitAlignCenter:
			st.TextAlign = TextAlignCenter
		}
	}
	switch cs.Get("text-align") {
	case "-webkit-left":
		set(WebkitAlignLeft)
		return
	case "-webkit-right":
		set(WebkitAlignRight)
		return
	case "-webkit-center":
		set(WebkitAlignCenter)
		return
	}
	if name := n.Name(); name == "td" || name == "th" {
		if v, ok := n.Get("align"); ok && !authorSets(styles, n, propIs("text-align")) {
			switch asciiLower(trimSpace(v)) {
			case "left":
				set(WebkitAlignLeft)
				return
			case "right":
				set(WebkitAlignRight)
				return
			case "center", "middle":
				set(WebkitAlignCenter)
				return
			}
		}
	}
	// A table starts text-align over (observed in browsers), so the keyword
	// reaches nothing below a table nested in an aligned cell.
	if src, ok := cs.Source("text-align"); ok && src.Inherited && parent != nil && parent.WebkitAlign != 0 && n.Name() != "table" {
		set(parent.WebkitAlign)
		st.WebkitOwn = false
	}
}

// webkitShift returns how far a block-level box moves in the free space of
// its container when the container's text-align is a -webkit- keyword and the
// box has no auto margins (observed in browsers). free is the container width
// less the box and its margins.
func webkitShift(parent *Box, e *edgeSet, free float64) float64 {
	if parent == nil || parent.Style == nil || !parent.Style.WebkitOwn || free <= 0 || e.mlAuto || e.mrAuto {
		return 0
	}
	switch parent.Style.WebkitAlign {
	case WebkitAlignCenter:
		return free / 2
	case WebkitAlignRight:
		return free
	}
	return 0
}

func parentWebkit(b *Box) WebkitAlign {
	if b.Parent != nil && b.Parent.Style != nil {
		if b.Parent.Style.WebkitOwn {
			return b.Parent.Style.WebkitAlign
		}
	}
	return 0
}
