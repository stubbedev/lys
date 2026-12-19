package onerender

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"recursiveai.org/go/oneimage"
)

// The SVG renderer clips with clipPath elements and does not read a basic
// shape written in clip-path (CSS Masking 1 section 5.1). When the markup of
// an inline svg is built, the shape on a graphics element is turned into a
// clipPath element of its own, drawn in the element's user space against its
// reference box, and the element refers to it by url().

// svgClipDefs returns, for a basic shape element of an inline svg whose
// clip-path is a basic shape, the clipPath element that stands for it and the
// url() reference to put on the element. Both are empty for any other
// element or value.
func (p *Page) svgClipDefs(id NodeID) (defs, ref string) {
	t := p.tree
	if int(id) >= len(t.nodes) || t.nodes[id].kind != NodeElement {
		return "", ""
	}
	d := svgShapePath(t, id)
	group := false
	switch t.nodes[id].tag {
	case "g", "a", "switch":
		group = d == ""
	}
	if d == "" && !group {
		return "", ""
	}
	n := &t.nodes[id]
	v, declared := "", false
	var cs *onehtml.ComputedStyle
	if n.domIndex >= 0 && int(n.domIndex) < len(p.csOf) && p.csOf[n.domIndex] != nil {
		c := p.csOf[n.domIndex]
		cs = c
		if src, ok := c.Source("clip-path"); ok && !src.Initial && !src.Inherited {
			v, declared = c.Get("clip-path"), true
		}
	}
	if !declared {
		// A presentation attribute is part of the cascade only through the
		// element's own value here.
		v, _ = t.Attr(id, "clip-path")
	}
	sh := parseClipPath(v)
	if sh == nil || sh.Kind == ClipShapeURL || sh.Kind == ClipShapeNone {
		return "", ""
	}
	var box Rect
	if group {
		// A container has no geometry of its own: its fill box is the union of
		// what its descendants draw, in the container's user space (SVG 2
		// section 8.10, bounding box of a container element).
		var ok bool
		if box, ok = svgGroupBounds(t, id); !ok {
			return "", ""
		}
	} else {
		op, err := oneimage.ParsePath(d)
		if err != nil {
			return "", ""
		}
		bb, ok := op.Bounds()
		if !ok {
			return "", ""
		}
		box = Rect{bb.Min.X, bb.Min.Y, bb.Width(), bb.Height()}
	}
	// SVG elements have no CSS boxes: content-box and padding-box stand for
	// the fill box, border-box and margin-box for the stroke box, which is
	// also the default (CSS Masking 1 section 5.1.1).
	if sh.ViewBox {
		// CSS Masking 1 section 5.1.1: view-box is the nearest SVG viewport,
		// placed at the origin of the element's own user space.
		if vx, vy, vw, vh, ok := svgViewBox(t, id); ok {
			box = Rect{vx, vy, vw, vh}
		}
	} else if sh.Box != AreaContent && sh.Box != AreaPadding {
		if sw := svgStrokeWidth(t, id, cs); sw > 0 {
			box = Rect{box.X - float64(sw/2), box.Y - float64(sw/2), box.W + sw, box.H + sw}
		}
	}
	var pb PathBuilder
	if !clipShapePath(&pb, sh, box) || len(pb.P.Verbs) == 0 {
		return "", ""
	}
	var b strings.Builder
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	k := 0
	for _, vb := range pb.P.Verbs {
		if k > 0 {
			b.WriteByte(' ')
		}
		c := pb.P.Coords[k:]
		switch vb {
		case VerbMove:
			b.WriteString("M " + f(c[0]) + " " + f(c[1]))
		case VerbLine:
			b.WriteString("L " + f(c[0]) + " " + f(c[1]))
		case VerbQuad:
			b.WriteString("Q " + f(c[0]) + " " + f(c[1]) + " " + f(c[2]) + " " + f(c[3]))
		case VerbCubic:
			b.WriteString("C " + f(c[0]) + " " + f(c[1]) + " " + f(c[2]) + " " + f(c[3]) + " " + f(c[4]) + " " + f(c[5]))
		case VerbClose:
			b.WriteString("Z")
		}
		k += vb.Coords()
	}
	name := "_orclip" + strconv.Itoa(int(id))
	rule := ""
	if sh.EvenOdd {
		rule = ` clip-rule="evenodd"`
	}
	return `<clipPath id="` + name + `"><path d="` + b.String() + `"` + rule + `/></clipPath>`, "url(#" + name + ")"
}

// svgStrokeWidth is the width of the stroke an element draws, zero when it
// has none; the stroke and its width come from a rule or the element's
// presentation attributes.
func svgStrokeWidth(t *Tree, id NodeID, cs *onehtml.ComputedStyle) float64 {
	get := func(name string) string {
		if cs != nil {
			if src, ok := cs.Source(name); ok && !src.Initial && !src.Inherited {
				return cs.Get(name)
			}
		}
		v, _ := t.Attr(id, name)
		return v
	}
	if s := trimSpace(get("stroke")); s == "" || s == "none" {
		return 0
	}
	w := trimSpace(get("stroke-width"))
	if w == "" {
		return 1
	}
	if l, ok := ParseLength(w); ok && l.Kind == LengthPx && l.Px >= 0 {
		return l.Px
	}
	return 1
}

// withoutDecl returns the text of a style attribute without the declarations
// of one property.
func withoutDecl(style, name string) string {
	var b strings.Builder
	for _, d := range splitDeclarations(style) {
		if d.name == name {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(';')
		}
		b.WriteString(d.name + ":" + d.value)
	}
	return b.String()
}

// filterElement finds the filter element with the given id, or NoNode.
func (q *painter) filterElement(id string) NodeID {
	t := q.p.tree
	for i := range t.nodes {
		n := &t.nodes[i]
		if n.removed || n.kind != NodeElement || n.tag != "filter" {
			continue
		}
		if v, ok := t.Attr(NodeID(i), "id"); ok && v == id {
			return NodeID(i)
		}
	}
	return NoNode
}

// svgFilterOp makes the filter operation that runs the SVG filter element
// named id over the content of an element whose border box is box. The
// region it reports holds the filter region (Filter Effects 1 section 4.3:
// the default is 10% beyond the box on each side), so an element that paints
// nothing still gets a layer to draw the filter's output in.
func (q *painter) svgFilterOp(id string, box Rect) (FilterOp, bool) {
	t := q.p.tree
	fe := q.filterElement(id)
	if fe == NoNode {
		return FilterOp{}, false
	}
	body, ok := svgMarkupStyled(t, fe, q.p.svgCascade, nil)
	if !ok {
		return FilterOp{}, false
	}
	reg := Rect{box.X - float64(0.1*box.W), box.Y - float64(0.1*box.H), 1.2 * box.W, 1.2 * box.H}
	user, _ := t.Attr(fe, "filterUnits")
	userSpace := trimSpace(user) == "userSpaceOnUse"
	fs := 16.0
	if v, ok := t.Attr(fe, "font-size"); ok {
		if l, ok := ParseLength(trimSpace(v)); ok && l.Kind == LengthPx && l.Px > 0 {
			fs = l.Px
		}
	}
	// The filter region's numbers are read here, so that percentages, font
	// units and calc() mean what Filter Effects 1 section 4.3 says for an
	// element with a CSS box: objectBoundingBox values are fractions of the
	// box (a length counts as its px value, unitless), and userSpaceOnUse
	// percentages are of the reference box.
	var v [4]float64
	var have [4]bool
	vals := map[string]string{}
	for i, name := range [...]string{"x", "y", "width", "height"} {
		s, has := t.Attr(fe, name)
		if !has {
			continue
		}
		basis := 1.0
		if userSpace {
			basis = box.W
			if i&1 == 1 {
				basis = box.H
			}
		}
		m, ok := evalMathPct(trimSpace(s), unitCtx{fs: fs, rootFs: 16}, basis, true)
		if !ok && strings.HasSuffix(trimSpace(s), "%") {
			continue
		}
		if ok && (m.dim == dimNumber || m.dim == dimLength) && !math.IsInf(m.v, 0) {
			v[i], have[i] = m.v, true
			vals[name] = strconv.FormatFloat(m.v, 'f', -1, 64)
		}
	}
	if len(vals) > 0 {
		body = setFilterAttrs(body, vals)
	}
	if have[0] && have[1] && have[2] && have[3] {
		var r Rect
		if userSpace {
			r = Rect{box.X + v[0], box.Y + v[1], v[2], v[3]}
		} else {
			r = Rect{box.X + float64(v[0]*box.W), box.Y + float64(v[1]*box.H), v[2] * box.W, v[3] * box.H}
		}
		reg = unionRect(reg, r)
	}
	if !(reg.W > 0 && reg.H > 0) || reg.W > 1<<14 || reg.H > 1<<14 {
		reg = box
	}
	return FilterOp{Kind: FilterSVG, Ref: id, Defs: body, Box: box, Region: reg}, true
}

// paintEmptyFilter draws what a filter element makes of an element that paints
// nothing, such as a box with no size: with filterUnits="userSpaceOnUse" and
// a region in numbers, the filter still produces output there, with the
// element's border box origin as the origin of user space (Filter Effects 1
// section 4.3). A filter on an element that does paint needs the filter run
// over its pixels, which the display list has no operation for.
func (q *painter) paintEmptyFilter(f *Fragment, id string, x, y float64) {
	t := q.p.tree
	fe := q.filterElement(id)
	if fe == NoNode {
		return
	}
	if v, _ := t.Attr(fe, "filterUnits"); v != "userSpaceOnUse" {
		return
	}
	var r [4]float64
	for i, name := range [...]string{"x", "y", "width", "height"} {
		v, ok := t.Attr(fe, name)
		if !ok {
			return
		}
		n, ok := parseNum(trimSpace(v))
		if !ok {
			return
		}
		r[i] = n
	}
	if !(r[2] > 0 && r[3] > 0) || r[2] > 16384 || r[3] > 16384 {
		return
	}
	body, ok := svgMarkupStyled(t, fe, q.p.svgCascade, nil)
	if !ok {
		return
	}
	num := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	var b strings.Builder
	b.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="` + num(r[2]) + `" height="` + num(r[3]) + `" viewBox="` + num(r[0]) + ` ` + num(r[1]) + ` ` + num(r[2]) + ` ` + num(r[3]) + `"><defs>`)
	b.WriteString(body)
	b.WriteString(`</defs><g filter="url(#`)
	svgEscape(&b, id, true)
	b.WriteString(`)"/></svg>`)
	q.l.SetNode(f.Node)
	q.l.DrawSVG(q.uid(f.Node, partImage, 2), Rect{x + r[0], y + r[1], r[2], r[3]}, Color{}, b.String())
}

// insideSVG reports whether an element is a descendant of an svg element. The
// SVG drawing handles the filters of those itself.
func (t *Tree) insideSVG(id NodeID) bool {
	if id == NoNode {
		return false
	}
	for p, n := t.Parent(id), 0; p != NoNode && n < 4096; p, n = t.Parent(p), n+1 {
		if t.nodes[p].kind == NodeElement && t.nodes[p].tag == "svg" {
			return true
		}
	}
	return false
}

// setFilterAttrs replaces the named attributes on the first element of an SVG
// markup string with the given values, adding those it does not have.
func setFilterAttrs(markup string, vals map[string]string) string {
	end := strings.IndexByte(markup, '>')
	if end < 0 {
		return markup
	}
	tag := markup[:end]
	self := strings.HasSuffix(tag, "/")
	if self {
		tag = tag[:len(tag)-1]
	}
	// Drop the attributes being replaced.
	var out strings.Builder
	i := strings.IndexAny(tag, " \t\r\n")
	if i < 0 {
		return markup
	}
	out.WriteString(tag[:i])
	rest := tag[i:]
	for len(rest) > 0 {
		j := 0
		for j < len(rest) && (rest[j] == ' ' || rest[j] == '\t' || rest[j] == '\r' || rest[j] == '\n') {
			j++
		}
		k := j
		for k < len(rest) && rest[k] != '=' {
			k++
		}
		if k >= len(rest) || k+1 >= len(rest) {
			break
		}
		name := rest[j:k]
		q := rest[k+1]
		m := strings.IndexByte(rest[k+2:], q)
		if (q != '"' && q != '\'') || m < 0 {
			break
		}
		attr := rest[j : k+2+m+1]
		if _, replaced := vals[name]; !replaced {
			out.WriteByte(' ')
			out.WriteString(attr)
		}
		rest = rest[k+2+m+1:]
	}
	for _, name := range [...]string{"x", "y", "width", "height"} {
		if v, ok := vals[name]; ok {
			out.WriteString(" " + name + `="` + v + `"`)
		}
	}
	if self {
		out.WriteByte('/')
	}
	return out.String() + markup[end:]
}

// svgGroupBounds returns the union of the shapes below a container element,
// each carried into the container's user space by the transforms between.
// A transform that cannot be read leaves its subtree untransformed. The walk
// is iterative and bounded.
func svgGroupBounds(t *Tree, id NodeID) (Rect, bool) {
	type item struct {
		n NodeID
		m affine
	}
	stack := []item{{id, identityAffine}}
	var x0, y0, x1, y1 float64
	found := false
	for steps := 0; len(stack) > 0 && steps < 1<<14; steps++ {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := t.FirstChild(it.n); c != NoNode; c = t.NextSibling(c) {
			if t.Kind(c) != NodeElement {
				continue
			}
			m := it.m
			if v, ok := t.Attr(c, "transform"); ok {
				if cm, ok := parseTransform(v, 0, 0); ok {
					m = m.mul(cm)
				}
			}
			if d := svgShapePath(t, c); d != "" {
				op, err := oneimage.ParsePath(d)
				if err != nil {
					continue
				}
				bb, ok := op.Transform(oneimage.Matrix3x2(m)).Bounds()
				if !ok {
					continue
				}
				if !found {
					x0, y0, x1, y1, found = bb.Min.X, bb.Min.Y, bb.Max.X, bb.Max.Y, true
				} else {
					x0, y0, x1, y1 = math.Min(x0, bb.Min.X), math.Min(y0, bb.Min.Y), math.Max(x1, bb.Max.X), math.Max(y1, bb.Max.Y)
				}
				continue
			}
			stack = append(stack, item{c, m})
		}
	}
	return Rect{x0, y0, x1 - x0, y1 - y0}, found
}
