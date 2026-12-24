package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"recursiveai.org/go/oneimage"
)

// svgCamelTags restores the case HTML parsing folds away from SVG element
// names, which are case sensitive.
var svgCamelTags = map[string]string{
	"clippath": "clipPath", "lineargradient": "linearGradient", "radialgradient": "radialGradient",
	"textpath": "textPath", "foreignobject": "foreignObject", "femerge": "feMerge", "femergenode": "feMergeNode",
	"fegaussianblur": "feGaussianBlur", "fecolormatrix": "feColorMatrix", "feoffset": "feOffset",
	"feblend": "feBlend", "fecomposite": "feComposite", "feflood": "feFlood", "femorphology": "feMorphology",
	"feturbulence": "feTurbulence", "fedropshadow": "feDropShadow", "feimage": "feImage", "fetile": "feTile",
	"fecomponenttransfer": "feComponentTransfer", "feconvolvematrix": "feConvolveMatrix",
	"fediffuselighting": "feDiffuseLighting", "fespecularlighting": "feSpecularLighting",
	"fedisplacementmap": "feDisplacementMap", "fefunca": "feFuncA", "fefuncr": "feFuncR",
	"fefuncg": "feFuncG", "fefuncb": "feFuncB", "animatetransform": "animateTransform",
	"animatemotion": "animateMotion", "fedistantlight": "feDistantLight", "fepointlight": "fePointLight",
	"fespotlight": "feSpotLight", "altglyph": "altGlyph",
}

// svgMarkupStyled serialises the SVG element id and its descendants as markup for
// the display list's SVG item, restoring tag case and declaring the SVG
// namespace on the root. ok is false when the subtree is too large.
// The styler returns, for each element, declarations to add as its style
// attribute and a transform attribute; they stand for what the page's style
// sheets did to it.
func svgMarkupStyled(t *Tree, id NodeID, styler func(NodeID) (string, string), clipper func(NodeID) (string, string)) (string, bool) {
	var b strings.Builder
	type frame struct {
		n     NodeID
		close bool
	}
	stack := []frame{{id, false}}
	var kids []NodeID
	count := 0
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := &t.nodes[fr.n]
		if fr.close {
			b.WriteString("</")
			b.WriteString(svgTagName(n.tag))
			b.WriteByte('>')
			continue
		}
		if count++; count > 1<<16 || b.Len() > maxSVGMarkup {
			return "", false
		}
		switch n.kind {
		case NodeText:
			svgEscape(&b, n.text, false)
			continue
		case NodeElement:
			if t.hostPictures && svgPicture[n.tag] {
				continue
			}
		default:
			continue
		}
		clipRef := ""
		if clipper != nil && fr.n != id {
			var defs string
			if defs, clipRef = clipper(fr.n); defs != "" {
				b.WriteString(defs)
			}
		}
		extra, xform := "", ""
		if styler != nil {
			extra, xform = styler(fr.n)
		}
		if fr.n != id && styler != nil && strings.Contains(";"+extra+";", ";display:contents;") {
			// display: contents generates no box for the element but leaves its
			// children (CSS Display 3 section 2.5): its own opacity, filter and
			// the like do not apply. Elements that draw by themselves, text and
			// shapes, compute to none (unbox-svg).
			switch n.tag {
			case "g", "svg", "a", "tspan", "switch", "symbol":
				for c, k := n.first, 0; c != NoNode; c = t.nodes[c].next {
					k++
					if k > 1<<16 {
						break
					}
					kids = append(kids, c)
				}
				for i := len(kids) - 1; i >= 0; i-- {
					stack = append(stack, frame{kids[i], false})
				}
				kids = kids[:0]
				continue
			case "use":
				extra = "display:inline;opacity:1"
			default:
				continue
			}
		}
		b.WriteByte('<')
		b.WriteString(svgTagName(n.tag))
		if fr.n == id {
			b.WriteString(` xmlns="http://www.w3.org/2000/svg"`)
		}
		for _, a := range n.attrs {
			if a.Name == "xmlns" && fr.n == id {
				continue
			}
			if a.Name == "transform" && xform != "" {
				continue
			}
			if clipRef != "" && a.Name == "clip-path" {
				continue
			}
			if a.Name == "transform" && xform == "" && !validTransformAttr(a.Value) {
				// An attribute that is not in the transform grammar is an
				// error, and the element is not transformed.
				continue
			}
			if a.Name == "transform-origin" && !validOriginKeywords(a.Value) {
				// An invalid presentation attribute is ignored.
				continue
			}
			if a.Name == "style" && extra != "" {
				// the cascade already holds what the attribute declares
				continue
			}
			b.WriteByte(' ')
			b.WriteString(a.Name)
			b.WriteString(`="`)
			if a.Name == "style" && styler != nil {
				// The transform of a style declaration is written as the
				// transform attribute above, or dropped when it is invalid
				// and the attribute stands (CSS Transforms 1 section 15).
				v := withoutDecl(a.Value, "transform")
				if clipRef != "" {
					v = withoutDecl(v, "clip-path")
				}
				svgEscape(&b, v, true)
			} else if clipRef != "" && a.Name == "style" {
				svgEscape(&b, withoutDecl(a.Value, "clip-path"), true)
			} else {
				svgEscape(&b, a.Value, true)
			}
			b.WriteByte('"')
		}
		if clipRef != "" {
			b.WriteString(` clip-path="`)
			svgEscape(&b, clipRef, true)
			b.WriteByte('"')
		}
		if xform != "" {
			b.WriteString(` transform="`)
			svgEscape(&b, xform, true)
			b.WriteByte('"')
		}
		if extra != "" {
			b.WriteString(` style="`)
			svgEscape(&b, extra, true)
			b.WriteByte('"')
		}
		b.WriteByte('>')
		stack = append(stack, frame{fr.n, true})
		for c := n.first; c != NoNode; c = t.nodes[c].next {
			kids = append(kids, c)
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, frame{kids[i], false})
		}
		kids = kids[:0]
	}
	return b.String(), true
}

func svgTagName(tag string) string {
	if c, ok := svgCamelTags[tag]; ok {
		return c
	}
	return tag
}

func svgEscape(b *strings.Builder, s string, attr bool) {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '&':
			b.WriteString("&amp;")
		case c == '<':
			b.WriteString("&lt;")
		case c == '>':
			b.WriteString("&gt;")
		case c == '"' && attr:
			b.WriteString("&quot;")
		default:
			b.WriteByte(c)
		}
	}
}

// paintSVG draws an inline svg element as one SVG item over its content box,
// with the element's color as currentColor.
func (q *painter) paintSVG(f *Fragment, op *paintOp) {
	st := f.Box.Style
	g := q.geomOf(f, op.x, op.y)
	if !(g.cb.W > 0 && g.cb.H > 0) {
		return
	}
	markup, ok := svgMarkupStyled(q.p.tree, f.Node, q.p.svgCascade, q.p.svgClipDefs)
	if !ok {
		return
	}
	q.l.SetNode(f.Node)
	markup = q.withExternalClipDefs(markup)
	rect := g.cb
	if z := st.effZoom(); z != 1 && !strings.Contains(asciiLower(markup[:min(len(markup), 1024)]), "viewbox=") {
		// Under zoom the drawing's user units are zoomed too (CSS Viewport
		// zoom): a view box of the unzoomed size maps them onto the zoomed box
		// and leaves percentages and viewport units at the size the author
		// wrote them for.
		vb := ` viewBox="0 0 ` + strconv.FormatFloat(rect.W/z, 'g', 8, 64) + ` ` + strconv.FormatFloat(rect.H/z, 'g', 8, 64) + `"`
		markup = strings.Replace(markup, "<svg", "<svg"+vb, 1)
	}
	if st.SVGOverflowShown {
		// overflow: visible lets the drawing spill past the viewport (SVG 2
		// section 8.8.2), so the item gets a canvas that reaches past the
		// content box, with the same mapping from user space to the page.
		m := svgOverflowMargin(rect)
		if wide, ok := svgWidenRoot(markup, rect.W, rect.H, m); ok {
			markup = wide
			rect = Rect{rect.X - m, rect.Y - m, rect.W + 2*m, rect.H + 2*m}
		}
	}
	// An axis that is not visible, and both under paint containment, cut
	// the drawing at the overflow clip edge, moved out by
	// overflow-clip-margin where the edge is that of overflow: clip (CSS
	// Overflow 4 section 3.2; CSS Containment 2 section 3.3).
	pc := st.Contain&ContainPaint != 0
	cx, cy := st.OverflowX != OverflowVisible || pc, st.OverflowY != OverflowVisible || pc
	if st.SVGOverflowShown && (cx || cy) {
		clip := Rect{-ListMaxCoordinate / 2, -ListMaxCoordinate / 2, ListMaxCoordinate, ListMaxCoordinate}
		box := g.pb
		switch st.Paint.ClipMarginBox {
		case AreaBorder:
			box = g.bb
		case AreaContent:
			box = g.cb
		}
		mx, my := 0.0, 0.0
		if clipsLikeClip(st, st.OverflowX) {
			mx = st.Paint.ClipMargin
		}
		if clipsLikeClip(st, st.OverflowY) {
			my = st.Paint.ClipMargin
		}
		if cx {
			clip.X, clip.W = box.X-mx, box.W+2*mx
		}
		if cy {
			clip.Y, clip.H = box.Y-my, box.H+2*my
		}
		if q.l.PushClipRect(q.uid(f.Node, partClip, 161), clip) == nil {
			q.l.DrawSVG(q.uid(f.Node, partImage, 1), rect, st.Color, markup)
			q.l.PopClip()
			return
		}
	}
	q.l.DrawSVG(q.uid(f.Node, partImage, 1), rect, st.Color, markup)
}

// svgOverflowMargin is how far past its content box an inline svg with
// overflow: visible may draw: the canvas is bounded, so what spills further
// is cut.
func svgOverflowMargin(r Rect) float64 {
	return math.Min(256, math.Max(32, math.Max(r.W, r.H)/2))
}

// svgWidenRoot rewrites the root svg element of markup so that a canvas m px
// larger on every side than the w by h viewport shows the same drawing in the
// same place: it replaces viewBox and preserveAspectRatio with the viewBox
// that, scaled without alignment, gives the mapping of SVG 2 section 8.2
// shifted by m. ok is false when the root cannot be read.
func svgWidenRoot(markup string, w, h, m float64) (string, bool) {
	i := strings.Index(markup, "<svg")
	if i < 0 {
		return "", false
	}
	j := i + 4
	var quote byte
	for j < len(markup) {
		ch := markup[j]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
		} else if ch == '"' || ch == '\'' {
			quote = ch
		} else if ch == '>' {
			break
		}
		j++
	}
	if j >= len(markup) {
		return "", false
	}
	tag := markup[i+4 : j]
	selfClose := strings.HasSuffix(tag, "/")
	if selfClose {
		tag = tag[:len(tag)-1]
	}
	vbText, tag := takeSVGAttr(tag, "viewBox")
	par, tag := takeSVGAttr(tag, "preserveAspectRatio")
	vx, vy, vw, vh := 0.0, 0.0, w, h
	sx, sy, ox, oy := 1.0, 1.0, 0.0, 0.0
	if vbText != "" {
		f := strings.FieldsFunc(vbText, func(r rune) bool { return r == ' ' || r == ',' || r == '\t' || r == '\n' || r == '\r' })
		if len(f) != 4 {
			return "", false
		}
		var v [4]float64
		for k := range v {
			x, err := strconv.ParseFloat(f[k], 64)
			if err != nil || math.IsInf(x, 0) || math.IsNaN(x) {
				return "", false
			}
			v[k] = x
		}
		if !(v[2] > 0 && v[3] > 0) {
			return "", false
		}
		vx, vy, vw, vh = v[0], v[1], v[2], v[3]
		sx, sy = w/vw, h/vh
		pf := strings.Fields(par)
		if len(pf) > 0 && pf[0] == "defer" {
			pf = pf[1:]
		}
		align := "xMidYMid"
		if len(pf) > 0 {
			align = pf[0]
		}
		if align != "none" {
			sc := math.Min(sx, sy)
			if len(pf) > 1 && pf[1] == "slice" {
				sc = math.Max(sx, sy)
			}
			sx, sy = sc, sc
			frac := func(a string) float64 {
				switch a {
				case "Min":
					return 0
				case "Max":
					return 1
				}
				return 0.5
			}
			if len(align) == 8 {
				ox = frac(align[1:4]) * (w - float64(vw*sc))
				oy = frac(align[5:8]) * (h - float64(vh*sc))
			}
		}
	}
	nx, ny := vx-(m+ox)/sx, vy-(m+oy)/sy
	nw, nh := (w+2*m)/sx, (h+2*m)/sy
	end := ">"
	if selfClose {
		end = "/>"
	}
	attrs := ` viewBox="` + strconv.FormatFloat(nx, 'g', -1, 64) + " " + strconv.FormatFloat(ny, 'g', -1, 64) + " " +
		strconv.FormatFloat(nw, 'g', -1, 64) + " " + strconv.FormatFloat(nh, 'g', -1, 64) + `" preserveAspectRatio="none"`
	return markup[:i+4] + tag + attrs + end + markup[j+1:], true
}

// takeSVGAttr removes the attribute name from the attribute text of a start
// tag and returns its value.
func takeSVGAttr(tag, name string) (val, rest string) {
	for k := 0; k+len(name) < len(tag); k++ {
		if tag[k] != ' ' && tag[k] != '\t' && tag[k] != '\n' || !strings.HasPrefix(tag[k+1:], name) {
			continue
		}
		e := k + 1 + len(name)
		for e < len(tag) && (tag[e] == ' ' || tag[e] == '\t') {
			e++
		}
		if e >= len(tag) || tag[e] != '=' {
			continue
		}
		e++
		for e < len(tag) && (tag[e] == ' ' || tag[e] == '\t') {
			e++
		}
		if e >= len(tag) || tag[e] != '"' && tag[e] != '\'' {
			continue
		}
		q := tag[e]
		end := strings.IndexByte(tag[e+1:], q)
		if end < 0 {
			continue
		}
		return tag[e+1 : e+1+end], tag[:k] + tag[e+1+end+1:]
	}
	return "", tag
}

type svgClip struct {
	path Path
	rule FillRule
}

// svgClipPath builds the clip shape of the clipPath element with the given id
// (SVG 2 section 14.3, CSS Masking 1 section 5.1): the union of its shape
// children, in the user space of box's origin, or in fractions of box with
// clipPathUnits="objectBoundingBox". ok is false when the element is missing
// or holds no usable shape.
func (q *painter) svgClipPath(id string, box Rect, zoom float64) (svgClip, bool) {
	t := q.p.tree
	var cp NodeID = NoNode
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.removed || n.kind != NodeElement || n.tag != "clippath" {
			continue
		}
		if v, ok := t.Attr(NodeID(i), "id"); ok && v == id {
			cp = NodeID(i)
			break
		}
	}
	if cp == NoNode {
		return svgClip{}, false
	}
	bbox := false
	if v, ok := t.Attr(cp, "clipPathUnits"); ok && v == "objectBoundingBox" {
		bbox = true
	}
	// The transform of a clipPath is in the user units of the clipped element,
	// so zoom, which scales those units, scales its translation (CSS Masking 1
	// section 5.3 with CSS Viewport zoom).
	var xf affine
	hasXf := false
	if v, ok := t.Attr(cp, "transform"); ok {
		if m, ok := parseTransform(v, 0, 0); ok {
			if zoom > 0 {
				m[4], m[5] = m[4]*zoom, m[5]*zoom
			}
			xf, hasXf = m, true
		}
	}
	var pb PathBuilder
	rule := FillNonZero
	shapes := 0
	for c := t.FirstChild(cp); c != NoNode && shapes < 4096; c = t.NextSibling(c) {
		if t.Kind(c) != NodeElement {
			continue
		}
		d := svgShapePathIn(t, c, q.vpW, q.vpH)
		if d == "" {
			continue
		}
		op, err := oneimage.ParsePath(d)
		if err != nil {
			continue
		}
		if bbox {
			op = op.Scale(box.W, box.H)
		}
		op = op.Translate(box.X, box.Y)
		if hasXf {
			op = op.Transform(oneimage.Matrix3x2(xf))
		}
		if !parseSVGPath(op.SVG(), 0, 0, &pb) {
			continue
		}
		if v, _ := t.Attr(c, "clip-rule"); v == "evenodd" && shapes == 0 {
			rule = FillEvenOdd
		}
		shapes++
	}
	if shapes == 0 {
		return svgClip{}, false
	}
	return svgClip{pb.P, rule}, true
}

// svgShapePath returns path data for a basic shape element, "" for anything
// else (including zero-sized shapes, which have no area to clip to).
func svgShapePath(t *Tree, n NodeID) string { return svgShapePathIn(t, n, 0, 0) }

// svgShapePathIn is svgShapePath with the size of the viewport that
// percentages of a shape's geometry resolve against (SVG 2 section 4.2); zero
// leaves a percentage unreadable, as it is where no viewport is known.
func svgShapePathIn(t *Tree, n NodeID, vw, vh float64) string {
	num := func(name string) float64 {
		v, _ := t.Attr(n, name)
		v = trimSpace(v)
		if k := len(v); k > 1 && v[k-1] == '%' && vw > 0 && vh > 0 {
			p, err := strconv.ParseFloat(v[:k-1], 64)
			if err != nil {
				return 0
			}
			switch name {
			case "x", "width", "cx", "rx":
				return p / 100 * vw
			case "y", "height", "cy", "ry":
				return p / 100 * vh
			}
			return p / 100 * math.Sqrt((float64(vw*vw)+float64(vh*vh))/2)
		}
		// A length in px is the same number of user units (SVG 2 section 4.2).
		if len(v) > 2 && asciiLower(v[len(v)-2:]) == "px" {
			v = v[:len(v)-2]
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return 0
		}
		return f
	}
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	switch t.Tag(n) {
	case "rect":
		x, y, w, h := num("x"), num("y"), num("width"), num("height")
		if !(w > 0 && h > 0) {
			return ""
		}
		rx, ry := num("rx"), num("ry")
		if rx <= 0 && ry > 0 {
			rx = ry
		}
		if ry <= 0 && rx > 0 {
			ry = rx
		}
		rx, ry = math.Min(rx, w/2), math.Min(ry, h/2)
		if rx <= 0 || ry <= 0 {
			return "M " + f(x) + " " + f(y) + " L " + f(x+w) + " " + f(y) + " L " + f(x+w) + " " + f(y+h) + " L " + f(x) + " " + f(y+h) + " Z"
		}
		return "M " + f(x+rx) + " " + f(y) + " L " + f(x+w-rx) + " " + f(y) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x+w) + " " + f(y+ry) +
			" L " + f(x+w) + " " + f(y+h-ry) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x+w-rx) + " " + f(y+h) +
			" L " + f(x+rx) + " " + f(y+h) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x) + " " + f(y+h-ry) +
			" L " + f(x) + " " + f(y+ry) + " A " + f(rx) + " " + f(ry) + " 0 0 1 " + f(x+rx) + " " + f(y) + " Z"
	case "circle", "ellipse":
		cx, cy, rx, ry := num("cx"), num("cy"), num("r"), num("r")
		if t.Tag(n) == "ellipse" {
			rx, ry = num("rx"), num("ry")
		}
		if !(rx > 0 && ry > 0) {
			return ""
		}
		return "M " + f(cx-rx) + " " + f(cy) + " A " + f(rx) + " " + f(ry) + " 0 1 0 " + f(cx+rx) + " " + f(cy) + " A " + f(rx) + " " + f(ry) + " 0 1 0 " + f(cx-rx) + " " + f(cy) + " Z"
	case "polygon", "polyline":
		v, _ := t.Attr(n, "points")
		fs := splitSpaces(strings.NewReplacer(",", " ").Replace(v))
		if len(fs) < 4 {
			return ""
		}
		var b strings.Builder
		for i := 0; i+1 < len(fs); i += 2 {
			if i == 0 {
				b.WriteString("M ")
			} else {
				b.WriteString(" L ")
			}
			b.WriteString(fs[i] + " " + fs[i+1])
		}
		b.WriteString(" Z")
		return b.String()
	case "path":
		v, _ := t.Attr(n, "d")
		return v
	}
	return ""
}

// svgInherited and svgOwn list the presentation properties the page's style
// sheets can set on SVG content, with the value of the ones that do not
// inherit when unset. Presentation attributes are not part of the cascade
// the style engine hands over, so a value is passed on only when a rule gave
// it to the element: when it differs from the parent's (inherited
// properties) or from the initial value (the others).
var svgInherited = []string{"fill", "fill-opacity", "fill-rule", "stroke", "stroke-width", "stroke-opacity", "stroke-linecap",
	"stroke-linejoin", "stroke-miterlimit", "stroke-dasharray", "stroke-dashoffset", "clip-rule", "visibility"}

var svgOwn = [][2]string{{"opacity", "1"}, {"stop-color", "black"}, {"stop-opacity", "1"}}

// svgCascade returns the declarations the cascade gave an element inside an
// inline svg that differ from what it would get without the style sheets.
func (p *Page) svgCascade(id NodeID) (string, string) {
	t := p.tree
	n := &t.nodes[id]
	if n.domIndex < 0 || int(n.domIndex) >= len(p.csOf) {
		return "", ""
	}
	cs := p.csOf[n.domIndex]
	if cs == nil {
		return "", ""
	}
	var par *onehtml.ComputedStyle
	if n.parent != NoNode {
		if pi := t.nodes[n.parent].domIndex; pi >= 0 && int(pi) < len(p.csOf) {
			par = p.csOf[pi]
		}
	}
	var b strings.Builder
	add := func(name, v string) {
		if b.Len() > 0 {
			b.WriteByte(';')
		}
		b.WriteString(name)
		b.WriteByte(':')
		b.WriteString(v)
	}
	for _, name := range svgInherited {
		v := cs.Get(name)
		if v == "" {
			continue
		}
		if par != nil && par.Get(name) == v {
			continue
		}
		if par == nil && (v == "black" && name == "fill" || v == "none" && name == "stroke") {
			continue
		}
		add(name, v)
	}
	for _, o := range svgOwn {
		if v := cs.Get(o[0]); v != "" && v != o[1] {
			add(o[0], v)
		}
	}
	if d := cs.Get("display"); d == "none" || d == "contents" {
		add("display", d)
	}
	xf := trimSpace(cs.Get("transform"))
	for _, a := range n.attrs {
		// The cascade echoes the element's own transform attribute. That one
		// keeps the attribute grammar, in which units are an error (CSS
		// Transforms 1 section 15), so only a value a rule set is rewritten.
		if a.Name == "transform" && trimSpace(a.Value) == xf {
			xf = ""
		}
	}
	if _, ok := parseTransform(xf, 0, 0); !ok {
		// An invalid declaration is dropped, so the attribute stands.
		xf = ""
	}
	if vb, ok := p.svgViewBoxTransform(id, cs, xf); ok {
		return b.String(), vb
	}
	// The origin and reference box of a transform a rule gave (CSS
	// Transforms 1 section 6): only when a declaration set them, because the
	// computed defaults are the ones of HTML elements.
	for _, name := range [...]string{"transform-origin", "transform-box"} {
		if src, ok := cs.Source(name); ok && !src.Initial && !src.Inherited {
			add(name, cs.Get(name))
		}
	}
	return b.String(), svgTransformAttr(xf)
}

// validOriginKeywords reports whether two keywords of a transform-origin value
// name different axes: left and right are horizontal, top and bottom vertical,
// so "left right" and "top bottom" are errors (CSS Transforms 1 section 6.1).
// Values with lengths or a single keyword pass.
func validOriginKeywords(v string) bool {
	fs := splitSpaces(asciiLower(v))
	if len(fs) < 2 {
		return true
	}
	axis := func(s string) int {
		switch s {
		case "left", "right":
			return 1
		case "top", "bottom":
			return 2
		}
		return 0
	}
	a, b := axis(fs[0]), axis(fs[1])
	return a == 0 || b == 0 || a != b
}

// svgTransformAttr turns a CSS transform into the unitless form of the
// transform attribute; "" for none or a value it cannot express.
func svgTransformAttr(v string) string {
	v = trimSpace(v)
	if v == "" || v == "none" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if i > 0 && (c == 'p' || c == 'd') && v[i-1] >= '0' && v[i-1] <= '9' {
			if hasPrefix(v[i:], "px") {
				i++
				continue
			}
			if hasPrefix(v[i:], "deg") {
				i += 2
				continue
			}
		}
		b.WriteByte(c)
	}
	if svgAttrFunctionsOnly(b.String()) {
		return b.String()
	}
	// The attribute grammar has only the six SVG functions, so a CSS list
	// with translateY(), rotateZ() or other units is written as the one
	// matrix it multiplies out to.
	if m, ok := parseTransform(v, 0, 0); ok {
		var mb strings.Builder
		mb.WriteString("matrix(")
		for i, x := range m {
			if i > 0 {
				mb.WriteByte(' ')
			}
			mb.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
		}
		mb.WriteByte(')')
		return mb.String()
	}
	return b.String()
}

// validTransformAttr reports whether a transform attribute is in the grammar
// of SVG 2 section 8.5: only the six functions, each with the right number of
// plain numbers, separated by white space or single commas.
func validTransformAttr(v string) bool {
	v = trimSpace(v)
	i := 0
	for i < len(v) {
		for i < len(v) && (isSpaceByte(v[i]) || v[i] == ',') {
			i++
		}
		if i >= len(v) {
			break
		}
		j := i
		for j < len(v) && v[j] != '(' {
			j++
		}
		if j >= len(v) {
			return false
		}
		name := trimSpace(v[i:j])
		k := j + 1
		for k < len(v) && v[k] != ')' {
			k++
		}
		if k >= len(v) {
			return false
		}
		args := trimSpace(v[j+1 : k])
		n := 0
		if args != "" {
			// A comma must sit between two numbers.
			rest := args
			for {
				rest = trimSpace(rest)
				e := 0
				for e < len(rest) && !isSpaceByte(rest[e]) && rest[e] != ',' {
					e++
				}
				if _, err := strconv.ParseFloat(rest[:e], 64); err != nil {
					return false
				}
				n++
				rest = trimSpace(rest[e:])
				if rest == "" {
					break
				}
				if rest[0] == ',' {
					rest = rest[1:]
					if trimSpace(rest) == "" {
						return false
					}
				}
			}
		}
		switch name {
		case "matrix":
			if n != 6 {
				return false
			}
		case "translate", "scale":
			if n != 1 && n != 2 {
				return false
			}
		case "rotate":
			if n != 1 && n != 3 {
				return false
			}
		case "skewX", "skewY":
			if n != 1 {
				return false
			}
		default:
			return false
		}
		i = k + 1
	}
	return true
}

// svgAttrFunctionsOnly reports whether every function of a transform list is
// one the transform attribute knows.
func svgAttrFunctionsOnly(v string) bool {
	i := 0
	for i < len(v) {
		for i < len(v) && (v[i] == ' ' || v[i] == ',') {
			i++
		}
		if i >= len(v) {
			break
		}
		j := i
		for j < len(v) && v[j] != '(' {
			j++
		}
		switch v[i:j] {
		case "matrix", "translate", "scale", "rotate", "skewX", "skewY":
		default:
			return false
		}
		for j < len(v) && v[j] != ')' {
			j++
		}
		i = j + 1
	}
	return true
}

// paintMaskRef draws the mask layer of a mask-image that names a mask element
// of the document (CSS Masking 1 section 6.1): the element is rendered over
// the mask positioning area as an SVG mask applied to an opaque rectangle,
// so the layer's alpha is the mask's luminance, as an SVG mask makes it. A
// reference that names no mask element paints nothing, a transparent black
// layer.
func (q *painter) paintMaskRef(node NodeID, id string, org, clipR Rect, clipRad Radii, idx int) {
	t := q.p.tree
	mk := NoNode
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.removed || n.kind != NodeElement || n.tag != "mask" {
			continue
		}
		if v, ok := t.Attr(NodeID(i), "id"); ok && v == id {
			mk = NodeID(i)
			break
		}
	}
	if mk == NoNode || !(org.W > 0 && org.H > 0) {
		return
	}
	body, ok := svgMarkupStyled(t, mk, q.p.svgCascade, q.p.svgClipDefs)
	if !ok {
		return
	}
	// SVG 2 section 14.4: the mask's own region bounds what it paints, and it
	// can lie outside the box (a box-shadow or other overflow is masked too), so
	// the drawing is not cut to the mask-clip box. The canvas grows to the
	// region, within a bound.
	canvas := org
	if v, ok := t.Attr(mk, "maskUnits"); ok && trimSpace(v) == "userSpaceOnUse" {
		const bound = 4096.0
		canvas = intersectRect(svgMaskRegion(t, mk, org), Rect{org.X - bound, org.Y - bound, org.W + 2*bound, org.H + 2*bound})
	}
	if !(canvas.W > 0 && canvas.H > 0) {
		return
	}
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="`)
	b.WriteString(strconv.FormatFloat(canvas.W, 'f', -1, 64))
	b.WriteString(`" height="`)
	b.WriteString(strconv.FormatFloat(canvas.H, 'f', -1, 64))
	b.WriteString(`" viewBox="`)
	b.WriteString(strconv.FormatFloat(canvas.X-org.X, 'f', -1, 64) + " " + strconv.FormatFloat(canvas.Y-org.Y, 'f', -1, 64) + " " + strconv.FormatFloat(canvas.W, 'f', -1, 64) + " " + strconv.FormatFloat(canvas.H, 'f', -1, 64))
	b.WriteString(`"><defs>`)
	b.WriteString(body)
	b.WriteString(`</defs><rect x="` + strconv.FormatFloat(canvas.X-org.X, 'f', -1, 64) + `" y="` + strconv.FormatFloat(canvas.Y-org.Y, 'f', -1, 64) + `" width="` + strconv.FormatFloat(canvas.W, 'f', -1, 64) + `" height="` + strconv.FormatFloat(canvas.H, 'f', -1, 64) + `" fill="#fff" mask="url(#`)
	svgEscape(&b, id, true)
	b.WriteString(`)"/></svg>`)
	l := q.l
	l.DrawSVG(q.uid(node, partLayer, idx), canvas, Color{}, b.String())
}

// svgMaskRegion is the rectangle a mask element covers for a box at org: its
// x, y, width and height in user units with maskUnits="userSpaceOnUse", else
// fractions of the box (initial -10%, -10%, 120%, 120%); unreadable values
// take those initial ones.
func svgMaskRegion(t *Tree, mk NodeID, org Rect) Rect {
	user := false
	if v, ok := t.Attr(mk, "maskUnits"); ok && trimSpace(v) == "userSpaceOnUse" {
		user = true
	}
	read := func(name string, def, basis float64) float64 {
		v, ok := t.Attr(mk, name)
		if !ok {
			return def
		}
		v = trimSpace(v)
		if k := len(v); k > 1 && v[k-1] == '%' {
			f, err := strconv.ParseFloat(v[:k-1], 64)
			if err != nil {
				return def
			}
			return f / 100 * basis
		}
		if len(v) > 2 && asciiLower(v[len(v)-2:]) == "px" {
			v = v[:len(v)-2]
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return def
		}
		if user {
			return f
		}
		return f * basis
	}
	x, y := read("x", -0.1*org.W, org.W), read("y", -0.1*org.H, org.H)
	w, h := read("width", 1.2*org.W, org.W), read("height", 1.2*org.H, org.H)
	return Rect{org.X + x, org.Y + y, w, h}
}

// withExternalClipDefs adds to the markup of an inline svg the clipPath and
// mask elements its url() references name but that live elsewhere in the
// document, such as in a hidden svg of definitions (SVG 2 section 14.3: a
// reference may name an element of the same document).
func (q *painter) withExternalClipDefs(markup string) string {
	var add strings.Builder
	seen := map[string]bool{}
	for from, n := 0, 0; n < 32; n++ {
		i := strings.Index(markup[from:], "url(#")
		if i < 0 {
			break
		}
		i += from + len("url(#")
		from = i
		j := strings.IndexAny(markup[i:], ")\"'")
		if j <= 0 {
			continue
		}
		id := markup[i : i+j]
		if seen[id] {
			continue
		}
		seen[id] = true
		if strings.Contains(markup, ` id="`+id+`"`) {
			continue
		}
		t := q.p.tree
		for k := range t.nodes {
			nd := &t.nodes[k]
			if nd.removed || nd.kind != NodeElement || nd.tag != "clippath" && nd.tag != "mask" {
				continue
			}
			if v, ok := t.Attr(NodeID(k), "id"); !ok || v != id {
				continue
			}
			if def, ok := svgMarkupStyled(t, NodeID(k), q.p.svgCascade, q.p.svgClipDefs); ok && add.Len()+len(def) < maxSVGMarkup {
				// The definition is a fragment of the svg being drawn, so it
				// takes the namespace of the markup it joins.
				add.WriteString(strings.Replace(def, ` xmlns="http://www.w3.org/2000/svg"`, "", 1))
			}
			break
		}
	}
	if add.Len() == 0 {
		return markup
	}
	end := strings.IndexByte(markup, '>')
	if end < 0 || markup[end-1] == '/' {
		return markup
	}
	return markup[:end+1] + "<defs>" + add.String() + "</defs>" + markup[end+1:]
}
