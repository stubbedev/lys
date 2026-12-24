package onerender

import (
	"math"
	"strconv"
)

// hasAttr reports whether an element has an attribute.
func (p *Page) hasAttr(id NodeID, name string) bool {
	_, ok := p.tree.Attr(id, name)
	return ok
}

// embedFramed reports whether an embed with no source still makes a box: one
// whose type is a document type a browser shows in a nested browsing context
// (HTML Standard section 4.8.6) keeps the size its attributes give it.
func (p *Page) embedFramed(id NodeID) bool {
	t, _ := p.tree.Attr(id, "type")
	t = asciiLower(trimSpace(t))
	return hasPrefix(t, "text/") || hasPrefix(t, "application/xml") || hasPrefix(t, "application/xhtml") || len(t) > 4 && t[len(t)-4:] == "+xml"
}

// isReplacedNode reports whether an element makes a replaced box (HTML
// Standard section 15.4: embedded content). A broken image that shows its
// alternative text or nothing is not replaced.
func (p *Page) isReplacedNode(id NodeID) bool {
	t := p.tree
	n := &t.nodes[id]
	if n.pseudo != PseudoNone && n.tag != "img" {
		return false
	}
	switch n.tag {
	case "img":
		return !n.altMode
	case "svg", "video", "iframe":
		return true
	case "object":
		// An object with no resource shows its fallback content like any
		// other element (HTML Standard section 4.8.7); with neither, it is an
		// empty replaced box of the default size.
		v, _ := p.tree.Attr(id, "data")
		return trimSpace(v) != "" || n.first == NoNode
	case "canvas":
		return p.opts.Scripting
	case "embed":
		return p.embeddedImage(id) || p.hasFrameDoc(id)
	case "audio":
		return p.hasAttr(id, "controls")
	case "input":
		return p.isLeafControl(id)
	case "progress", "meter":
		return true
	}
	if _, _, ok := p.elementContentImage(id); ok {
		return true
	}
	return p.elementContentGradient(id)
}

// embeddedImage reports whether an embed, object or video element shows an
// image resource: the one its src, data or poster attribute names, when that
// loads as an image.
func (p *Page) embeddedImage(id NodeID) bool {
	switch p.tree.nodes[id].tag {
	case "embed", "object", "video":
	default:
		return false
	}
	if src, _ := p.imgSource(id); src == "" {
		return false
	}
	return !p.imageInfo(id).broken
}

// imageInfo returns the natural size of the image an img element names,
// read once for each src.
func (p *Page) imageInfo(id NodeID) *replacedInfo {
	t := p.tree
	n := &t.nodes[id]
	src, density := p.imgSource(id)
	stored := n.style != nil && n.style.ImageOrientationNone && !isFrameTag(n.tag)
	key := src
	if density != 1 {
		key += "\x00" + strconv.FormatFloat(density, 'g', -1, 64)
	}
	if stored {
		key += "\x00stored"
	}
	if n.img != nil && n.imgSrc == key {
		return n.img
	}
	info := &replacedInfo{}
	n.img, n.imgSrc = info, key
	// A natural size a builder gave stands in for content that cannot be read:
	// the image's own size wins when it loads.
	broken := func() *replacedInfo {
		if !n.hasNat {
			info.broken = true
			return info
		}
		info.w, info.h = n.natW, n.natH
		info.hasW, info.hasH, info.ratio = true, true, n.natW/n.natH
		return info
	}
	if src == "" {
		return broken()
	}
	if hi, found := p.hostImage(src); found {
		info.w, info.h = hi.w, hi.h
		info.hasW, info.hasH, info.ratio = true, true, hi.w/hi.h
		return info
	}
	if p.opts.Pictures != nil {
		pic, found := p.picture(src, stored)
		if !found {
			p.noteUnreadableImage(src)
			return broken()
		}
		w, h := pic.Size()
		nat := rasterNatural(float64(w), float64(h))
		info.w, info.h = nat.w/density, nat.h/density
		info.hasW, info.hasH, info.ratio = nat.hasW, nat.hasH, nat.ratio
		return info
	}
	data, mime, ok := p.resource(src)
	if !ok {
		p.noteMissing(src)
		return broken()
	}
	nat, ok := imageNatural(data, mime, stored)
	if !ok {
		p.noteUnreadableImage(src)
		return broken()
	}
	if !nat.hasW && !nat.hasH && nat.ratio == 0 && n.parent != NoNode {
		// An svg with no size and no ratio is, as a marker image, one em
		// square, like a gradient (observed in browsers).
		if pn := &t.nodes[n.parent]; pn.pseudo == PseudoMarker && pn.style != nil {
			nat = naturalDims{w: pn.style.FontSize, h: pn.style.FontSize, hasW: true, hasH: true, ratio: 1}
		}
	}
	// An image chosen for a density is that many image pixels per CSS px
	// (HTML Standard, section 4.8.4.3.1). A natural dimension an SVG lacks
	// stays missing: the box takes its size from the ratio or the default
	// object size (CSS Images 3 section 5.1, CSS 2.2 section 10.3.2).
	info.w, info.h = nat.w/density, nat.h/density
	info.hasW, info.hasH, info.ratio = nat.hasW, nat.hasH, nat.ratio
	if t.nodes[id].tag == "object" && !nat.hasW && (mime == "image/svg+xml" || svgLike(data)) {
		info.pctW = svgPctWidth(data)
	}
	return info
}

// replacedInfoOf returns the natural size of a replaced element: an image's
// from its data, an inline svg's from its width, height and viewBox, and the
// default object size of other embedded content (CSS Images 3 section 5.1,
// HTML Standard section 15.4).
func (p *Page) replacedInfoOf(id NodeID) *replacedInfo {
	t := p.tree
	switch t.nodes[id].tag {
	case "img":
		return p.imageInfo(id)
	case "svg":
		return p.svgInfo(id)
	case "audio":
		return &replacedInfo{w: 300, h: 54, hasW: true, hasH: true}
	case "canvas":
		// The bitmap's size, from the width and height attributes: valid
		// non-negative integers, else 300 by 150 (HTML Standard section
		// 4.12.5). Its ratio is that size's; there is no drawing, so the
		// bitmap is transparent.
		w, h := p.canvasAttr(id, "width", 300), p.canvasAttr(id, "height", 150)
		info := &replacedInfo{w: w, h: h, hasW: true, hasH: true}
		if w > 0 && h > 0 {
			info.ratio = w / h
		}
		return info
	case "input", "progress", "meter":
		// A control's natural size (HTML Standard section 15.5, form
		// controls; observed in browsers).
		if c := p.control(id); c != nil {
			return &replacedInfo{w: c.w, h: c.h, hasW: true, hasH: true}
		}
		return &replacedInfo{w: 129, h: 16, hasW: true, hasH: true}
	}
	switch t.nodes[id].tag {
	case "video", "iframe", "object", "embed":
		// Embedded content that is an image has that image's size.
		if p.embeddedImage(id) {
			return p.imageInfo(id)
		}
	default:
		// An element replaced by its content image has that image's size.
		if _, _, ok := p.elementContentImage(id); ok {
			return p.imageInfo(id)
		}
	}
	// video, iframe and object without content: 300 by 150. Only video
	// keeps that shape when one side is set; frames and objects have no
	// intrinsic ratio (observed in browsers).
	info := &replacedInfo{w: 300, h: 150, hasW: true, hasH: true}
	if t.nodes[id].tag == "iframe" {
		if h, ok := p.responsiveFrameHeight(id); ok {
			info.h = h
		}
	}
	if t.nodes[id].tag == "video" {
		info.ratio = 2
	}
	return info
}

// canvasAttr reads a canvas size attribute: the integer it holds, or def
// when it is missing, malformed or negative.
func (p *Page) canvasAttr(id NodeID, name string, def float64) float64 {
	v, ok := p.tree.Attr(id, name)
	if !ok {
		return def
	}
	n := 0
	i := 0
	for i < len(v) && (v[i] == ' ' || v[i] == '\t' || v[i] == '\n' || v[i] == '\r' || v[i] == '\f') {
		i++
	}
	start := i
	for i < len(v) && v[i] >= '0' && v[i] <= '9' && n < 1<<30 {
		n = n*10 + int(v[i]-'0')
		i++
	}
	if i == start {
		return def
	}
	return float64(n)
}

func (p *Page) svgInfo(id NodeID) *replacedInfo {
	t := p.tree
	var n naturalDims
	var vbw, vbh float64
	if v, ok := t.Attr(id, "width"); ok {
		n.w, n.hasW = svgLengthPx(v)
	}
	if v, ok := t.Attr(id, "height"); ok {
		n.h, n.hasH = svgLengthPx(v)
	}
	if vb, ok := t.Attr(id, "viewBox"); ok {
		if v := parseNumbers(vb, 4); len(v) == 4 && v[2] > 0 && v[3] > 0 {
			vbw, vbh = v[2], v[3]
		}
	}
	// A zero or negative dimension leaves that one without a natural size, so
	// a degenerate width and height do not make a degenerate ratio (SVG 2
	// section 8.2).
	if n.hasW && !(n.w > 0) {
		n.hasW = false
	}
	if n.hasH && !(n.h > 0) {
		n.hasH = false
	}
	switch {
	case n.hasW && n.hasH:
		n.ratio = n.w / n.h
	case vbw > 0:
		n.ratio = vbw / vbh
	}
	return &replacedInfo{w: n.w, h: n.h, hasW: n.hasW, hasH: n.hasH, ratio: n.ratio}
}

// parseNumbers reads up to max numbers separated by spaces or commas.
func parseNumbers(s string, max int) []float64 {
	var out []float64
	start := -1
	flush := func(end int) {
		if start >= 0 && len(out) < max {
			if f, err := strconv.ParseFloat(s[start:end], 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				out = append(out, f)
			}
		}
		start = -1
	}
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', ',', '\t', '\n', '\r':
			flush(i)
		default:
			if start < 0 {
				start = i
			}
		}
	}
	flush(len(s))
	return out
}

// replacedSpecified returns the width and height that size a replaced
// element: its style's, or for an svg without them its width and height
// attributes, which are presentation attributes for the svg root (SVG 2
// section 8.2), percentages included.
func (p *Page) replacedSpecified(b *Box, vertical bool) (w, h Length) {
	st := b.Style
	w, h = st.Width, st.Height
	if b.Node != NoNode && p.tree.nodes[b.Node].tag == "canvas" {
		// The width and height attributes of a canvas give the size of its
		// bitmap, which is its natural size, not a CSS size (HTML Standard
		// section 4.12.5). The cascade turns them into lengths, so a length
		// equal to the attribute is taken to be that and left out; with no
		// attribute there is nothing to leave out, whatever a rule declares.
		if _, has := p.tree.Attr(b.Node, "width"); has && w.Kind == LengthPx && w.Px == p.canvasAttr(b.Node, "width", 300) {
			w = Length{}
		}
		if _, has := p.tree.Attr(b.Node, "height"); has && h.Kind == LengthPx && h.Px == p.canvasAttr(b.Node, "height", 150) {
			h = Length{}
		}
		return
	}
	if b.Node != NoNode {
		if cc := p.control(b.Node); cc != nil && cc.kind == ckImage {
			// The width and height attributes of an image input are
			// presentational hints, so box-sizing applies to them like
			// to a declared size (HTML Standard section 15.5.3).
			if w.Kind == LengthAuto && cc.w > 0 {
				w = PxLength(cc.w)
			}
			if h.Kind == LengthAuto && cc.h > 0 {
				h = PxLength(cc.h)
			}
			return
		}
	}
	return
}

// syncImageFallback decides how an image element that cannot be shown
// appears (HTML Standard section 15.4.4, the img element: alternative text).
// With non-empty alt text it is an inline element holding an icon and the
// text; with none, it is an empty inline element unless both its width and
// height are given, in which case it keeps its box.
func (p *Page) syncImageFallback(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	info := p.imageInfo(id)
	alt, hasAlt := t.Attr(id, "alt")
	mode, empty := false, false
	if info.broken {
		st := n.style
		mode = alt != ""
		// Width and height attributes count as dimensions the element
		// already has (HTML Standard section 15.4.4).
		empty = !mode && !(st.Width.Kind != LengthAuto && st.Height.Kind != LengthAuto) && (hasAlt || p.attrRatio(id) == 0)
	}
	if mode != n.altMode || empty != n.emptyImg {
		n.altMode, n.emptyImg = mode, empty
		t.mark(id, dirtyAttrs)
	}
	var want []genPart
	if mode && alt != "" {
		want = []genPart{{image: "icon"}, {text: alt}}
	}
	sig := ""
	for _, g := range want {
		if g.image != "" {
			sig += "i"
		} else {
			sig += "t"
		}
	}
	if n.gen.set && n.gen.sig == sig {
		if len(want) == 2 {
			t.SetText(n.last, alt)
		}
		return
	}
	for c := n.first; c != NoNode; {
		nx := t.nodes[c].next
		t.Remove(c)
		t.Free(c)
		c = nx
	}
	n.gen.sig, n.gen.set = sig, true
	if len(want) == 0 {
		return
	}
	ist := NewStyle()
	ist.InheritFrom(n.style)
	ist.Display = DisplayInlineBlock
	ist.Width, ist.Height = PxLength(16), PxLength(16)
	ist.VerticalAlign = VerticalAlign{Kind: VerticalAlignMiddle}
	icon := t.newElem("::icon", ist)
	t.AppendChild(id, icon)
	t.AppendChild(id, t.newTxt(alt))
}

// svgShapes adds a fragment for each basic shape inside an inline svg, its
// box the shape's bounding box mapped through the viewBox (SVG 2 section
// 8.2: the default preserveAspectRatio, xMidYMid meet). Transforms and
// strokes are not applied.
func (c *layoutCtx) svgShapes(b *Box, f *Fragment) {
	t := c.p.tree
	vx, vy, vw, vh := 0.0, 0.0, f.contW, f.contH
	if v, ok := t.Attr(b.Node, "viewBox"); ok {
		if n := parseNumbers(v, 4); len(n) == 4 && n[2] > 0 && n[3] > 0 {
			vx, vy, vw, vh = n[0], n[1], n[2], n[3]
		}
	}
	if vw <= 0 || vh <= 0 {
		return
	}
	s := math.Min(f.contW/vw, f.contH/vh)
	ox, oy := float64((f.contW-float64(vw*s))/2), float64((f.contH-float64(vh*s))/2)
	num := func(id NodeID, name string) float64 {
		v, _ := t.Attr(id, name)
		f, _ := strconv.ParseFloat(trimSpace(v), 64)
		return f
	}
	var visit func(id NodeID, depth int) (x0, y0, x1, y1 float64, ok bool)
	visit = func(id NodeID, depth int) (x0, y0, x1, y1 float64, ok bool) {
		n := &t.nodes[id]
		switch n.tag {
		case "rect":
			x0, y0 = num(id, "x"), num(id, "y")
			x1, y1 = x0+num(id, "width"), y0+num(id, "height")
			ok = true
		case "circle":
			cx, cy, r := num(id, "cx"), num(id, "cy"), num(id, "r")
			x0, y0, x1, y1, ok = cx-r, cy-r, cx+r, cy+r, true
		case "ellipse":
			cx, cy, rx, ry := num(id, "cx"), num(id, "cy"), num(id, "rx"), num(id, "ry")
			x0, y0, x1, y1, ok = cx-rx, cy-ry, cx+rx, cy+ry, true
		case "line":
			a, b2, c2, d := num(id, "x1"), num(id, "y1"), num(id, "x2"), num(id, "y2")
			x0, y0, x1, y1, ok = math.Min(a, c2), math.Min(b2, d), math.Max(a, c2), math.Max(b2, d), true
		case "polygon", "polyline":
			v, _ := t.Attr(id, "points")
			pts := parseNumbers(v, 4096)
			for i := 0; i+1 < len(pts); i += 2 {
				if !ok {
					x0, y0, x1, y1, ok = pts[i], pts[i+1], pts[i], pts[i+1], true
				}
				x0, y0 = math.Min(x0, pts[i]), math.Min(y0, pts[i+1])
				x1, y1 = math.Max(x1, pts[i]), math.Max(y1, pts[i+1])
			}
		}
		if n.kind != NodeElement || n.style == nil {
			return
		}
		var kids []*Fragment
		for ch := n.first; ch != NoNode && depth < c.lim.MaxBoxDepth; ch = t.nodes[ch].next {
			if t.nodes[ch].kind != NodeElement {
				continue
			}
			a0, b0, a1, b1, cok := visit(ch, depth+1)
			if cok {
				if !ok {
					x0, y0, x1, y1, ok = a0, b0, a1, b1, true
				}
				x0, y0, x1, y1 = math.Min(x0, a0), math.Min(y0, b0), math.Max(x1, a1), math.Max(y1, b1)
			}
			_ = kids
		}
		if ok && depth > 0 || ok && n.tag != "svg" {
			fr := &Fragment{Kind: FragBox, Node: id, Box: &Box{Kind: BoxBlock, Node: id, Style: n.style, Anonymous: false}, parent: f}
			fr.X = f.padL + float64((x0-vx)*s) + ox
			fr.Y = f.padT + float64((y0-vy)*s) + oy
			fr.W, fr.H = (x1-x0)*s, (y1-y0)*s
			f.Children = append(f.Children, fr)
		}
		return
	}
	for ch := t.nodes[b.Node].first; ch != NoNode; ch = t.nodes[ch].next {
		if t.nodes[ch].kind == NodeElement {
			visit(ch, 1)
		}
	}
}

// unboxedByContents reports whether display: contents on the element makes
// it generate nothing, content included, as display: none does: elements
// that are replaced or have a widget of their own (CSS Display 3 section
// 2.5.1, "unbox-html").
func unboxedByContents(tag string) bool {
	switch tag {
	case "br", "wbr", "meter", "progress", "canvas", "embed", "object", "audio", "iframe", "img", "video", "input", "textarea", "select", "svg":
		return true
	}
	return false
}
