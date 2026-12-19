package onerender

import (
	"encoding/base64"
	"math"
	"strconv"

	"recursiveai.org/go/oneimage"
)

// loadReplaced reads the natural size of a replaced element (CSS Images 3
// section 5; HTML Standard section 4.8.4 img).
func (c *layoutCtx) replacedInfo(b *Box) *replacedInfo {
	info := c.replacedInfoRaw(b)
	if b.Style.Contain&ContainSize == 0 {
		if info.broken && info.ratio == 0 && b.Node != NoNode {
			// An image that cannot be shown still has the aspect ratio its
			// width and height attributes give (HTML Standard section 15.4.3).
			if r := c.p.attrRatio(b.Node); r > 0 {
				if c.frame.Vertical() {
					r = 1 / r
				}
				if b.replacedA == nil || b.replacedASrc != info || b.replacedA.ratio != r {
					v := *info
					v.ratio = r
					b.replacedA, b.replacedASrc = &v, info
				}
				return b.replacedA
			}
		}
		return info
	}
	// Size containment on a replaced element suppresses its natural size and
	// aspect ratio: the natural size is zero, or what contain-intrinsic-size
	// gives (CSS Containment 2 section 3.1).
	w, h := b.Style.ContainIntrinsicW, b.Style.ContainIntrinsicH
	if c.frame.Vertical() {
		w, h = h, w
	}
	if b.replacedC == nil || b.replacedCSrc != info || b.replacedC.w != w || b.replacedC.h != h {
		// The width and height attributes of an image still give it an
		// aspect ratio (HTML Standard section 15.4.3), and so do those of a canvas.
		// Without both attributes there is no ratio: a canvas that only has the
		// default bitmap size must let min-width and min-height decide.
		ratio := 0.0
		tag := ""
		if b.Node != NoNode {
			tag = c.p.tree.nodes[b.Node].tag
		}
		if tag == "img" || tag == "canvas" {
			aw, okw := c.p.tree.Attr(b.Node, "width")
			ah, okh := c.p.tree.Attr(b.Node, "height")
			if okw && okh {
				fw, errw := strconv.ParseFloat(trimSpace(aw), 64)
				fh, errh := strconv.ParseFloat(trimSpace(ah), 64)
				if errw == nil && errh == nil && fw > 0 && fh > 0 && !math.IsInf(fw/fh, 0) {
					ratio = fw / fh
					if c.frame.Vertical() {
						ratio = 1 / ratio
					}
				}
			}
		}
		b.replacedC = &replacedInfo{w: w, h: h, hasW: true, hasH: true, ratio: ratio}
		b.replacedCSrc = info
	}
	return b.replacedC
}

func (c *layoutCtx) replacedInfoRaw(b *Box) *replacedInfo {
	if b.replaced == nil {
		b.replaced = c.p.replacedInfoOf(b.Node)
	}
	info := b.replaced
	if z := b.Style.effZoom(); z != 1 && info != nil {
		// A natural size is zoomed with the rest of the element (CSS Viewport
		// zoom).
		if b.replacedZ == nil || b.replacedZSrc != info || b.replacedZk != z {
			v := *info
			v.w, v.h = float64(v.w*z), float64(v.h*z)
			b.replacedZ, b.replacedZSrc, b.replacedZk = &v, info, z
		}
		info = b.replacedZ
	}
	if !c.frame.Vertical() {
		return info
	}
	// A picture is not turned by a vertical writing mode, so in the logical
	// frame its natural width is its natural height.
	if b.replacedV == nil || b.replacedVSrc != info {
		src := info
		v := *src
		v.w, v.h = src.h, src.w
		v.hasW, v.hasH = src.hasH, src.hasW
		if src.ratio > 0 {
			v.ratio = 1 / src.ratio
		}
		b.replacedV, b.replacedVSrc = &v, src
	}
	return b.replacedV
}

// resource returns the bytes a url names: data: URLs are decoded in place,
// anything else asks the host.
func (p *Page) resource(u string) (data []byte, mime string, ok bool) {
	if d, found := p.store[u]; found {
		return d, "image/png", true
	}
	if !(len(u) > 5 && u[:5] == "data:") {
		u = p.resolveURL(u)
		if d, found := p.store[u]; found {
			return d, "image/png", true
		}
	}
	if len(u) > 5 && u[:5] == "data:" {
		rest := u[5:]
		comma := -1
		for i := 0; i < len(rest); i++ {
			if rest[i] == ',' {
				comma = i
				break
			}
		}
		if comma < 0 {
			return nil, "", false
		}
		meta, body := rest[:comma], rest[comma+1:]
		isB64 := false
		if len(meta) >= 7 && meta[len(meta)-7:] == ";base64" {
			isB64 = true
			meta = meta[:len(meta)-7]
		}
		mime = meta
		for i := 0; i < len(mime); i++ {
			if mime[i] == ';' {
				mime = mime[:i]
				break
			}
		}
		if isB64 {
			raw := percentDecode(body)
			d, err := base64.StdEncoding.DecodeString(raw)
			if err != nil {
				d, err = base64.RawStdEncoding.DecodeString(raw)
				if err != nil {
					return nil, "", false
				}
			}
			return d, mime, true
		}
		return []byte(percentDecode(body)), mime, true
	}
	if d, ok := p.fetch(u); ok {
		return d, "", true
	}
	return nil, "", false
}

// imageNatural returns the natural dimensions of an image file in CSS px.
func imageNatural(data []byte, mime string, stored bool) (naturalDims, bool) {
	if len(data) > 0 && (mime == "image/svg+xml" || svgLike(data)) {
		return svgNatural(data), true
	}
	info, err := oneimage.IdentifyBytes(data)
	if err != nil || info.Width <= 0 || info.Height <= 0 {
		return naturalDims{}, false
	}
	w, h := float64(info.Width), float64(info.Height)
	// The natural size is the upright one unless image-orientation: none
	// asks for the stored pixels (CSS Images 3 section 5.2): the Exif
	// orientations 5 to 8 turn the image a quarter.
	if o := info.Metadata.EffectiveOrientation(); !stored && o >= 5 && o <= 8 {
		w, h = h, w
	}
	return rasterNatural(w, h), true
}

func svgLike(d []byte) bool {
	for i := 0; i+4 <= len(d) && i < 512; i++ {
		if d[i] == '<' && (d[i+1] == 's' || d[i+1] == '?' || d[i+1] == '!') {
			if d[i+1] == 's' && d[i+2] == 'v' && d[i+3] == 'g' {
				return true
			}
			if d[i+1] == '?' || d[i+1] == '!' {
				continue
			}
		}
	}
	return false
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func (c *layoutCtx) replacedIntrinsicWidth(b *Box) float64 {
	w := c.replacedIntrinsicWidthBase(b, false)
	st := b.Style
	info := c.replacedInfo(b)
	sw, _ := c.p.replacedSpecified(b, c.frame.Vertical())
	ratio := info.ratio
	if st.AspectRatio > 0 && (ratio == 0 || !st.AspectAuto) {
		ratio = st.AspectRatio
	}
	if ratio <= 0 || sw.Kind == LengthPx || c.frame.Vertical() {
		return w
	}
	// A maximum or minimum height that resolves limits the width through the
	// ratio (CSS Sizing 4 section 5.1).
	bpV := edgeSetNoPercent(st).bpV()
	limit := func(l Length) (float64, bool) {
		switch {
		case isFixedLength(l):
			return contentFromSpecified(l.Resolve(0), st, bpV), true
		case l.HasPercent():
			if cbh, ok := c.definiteHeightAbove(b); ok {
				return contentFromSpecified(l.Resolve(cbh), st, bpV), true
			}
		}
		return 0, false
	}
	if v, ok := limit(st.MaxHeight); ok {
		w = math.Min(w, v*ratio)
	}
	if v, ok := limit(st.MinHeight); ok {
		w = math.Max(w, v*ratio)
	}
	return w
}

// replacedIntrinsicWidthBase is the intrinsic width of a replaced box; with
// ignoreW the specified width does not decide it, which is what a content
// keyword on a limit names.
func (c *layoutCtx) replacedIntrinsicWidthBase(b *Box, ignoreW bool) float64 {
	info := c.replacedInfo(b)
	st := b.Style
	w, h := c.p.replacedSpecified(b, c.frame.Vertical())
	if w.Kind == LengthPx && !ignoreW {
		return contentFromSpecified(w.Px, st, edgeSetNoPercent(st).bpH())
	}
	ratio := info.ratio
	if st.AspectRatio > 0 && (ratio == 0 || !st.AspectAuto) {
		ratio = st.AspectRatio
	}
	if h.HasPercent() && ratio > 0 {
		// A percentage height that resolves against a definite height gives
		// the width through the ratio, which a percentage that cannot
		// resolve does not (CSS Sizing 3 section 5.2.1).
		if cbh, ok := c.definiteHeightAbove(b); ok {
			for a := b; a != nil; a = a.Parent {
				a.pctDesc = true
			}
			return contentFromSpecified(h.Resolve(cbh), st, edgeSetNoPercent(st).bpV()) * ratio
		}
	}
	if info.hasW && !(h.Kind == LengthPx && ratio > 0) {
		return info.w
	}
	switch {
	case h.Kind == LengthPx && ratio > 0:
		return contentFromSpecified(h.Px, st, edgeSetNoPercent(st).bpV()) * ratio
	case info.hasH && ratio > 0:
		return info.h * ratio
	case ratio > 0:
		// A ratio and no natural width contributes nothing, unless a
		// percentage width stands in for it: then the default object width
		// does (CSS Sizing 3 section 5.2.2).
		if w.HasPercent() {
			return 300
		}
		return 0
	case !info.broken:
		// No natural width and no ratio: the default object size (CSS 2.2
		// section 10.3.2).
		return 300
	}
	return 0
}

// hidesSVGOverflow reports whether the box is an inline svg element that has
// the default hidden overflow: no author rule left an axis visible.
func (c *layoutCtx) hidesSVGOverflow(b *Box) bool {
	return b.Node != NoNode && c.p.tree.nodes[b.Node].tag == "svg" && !b.Style.SVGOverflowShown
}

func (c *layoutCtx) replacedWidth(b *Box, e *edgeSet, in *flowIn) float64 {
	w, _ := c.replacedSize(b, e, in.cbW, in.cbH, in.cbHDef)
	return w
}

// replacedSize returns the used content size of a replaced box (CSS 2.2
// sections 10.3.2, 10.6.2 and the min/max table of section 10.4).
func (c *layoutCtx) replacedSize(b *Box, e *edgeSet, cbW, cbH float64, cbHDef bool) (w, h float64) {
	st := b.Style
	info := c.replacedInfo(b)
	if b.Node != NoNode && c.p.tree.nodes[b.Node].emptyImg {
		return 0, 0
	}
	bpH, bpV := e.bpH(), e.bpV()
	var sw, sh float64
	hasW, hasH := false, false
	swl, shl := c.p.replacedSpecified(b, c.frame.Vertical())
	if swl.Kind == LengthStretch && cbW >= 0 {
		// The margin box fills the containing block (CSS Sizing 4 section 4.1).
		sw, hasW = math.Max(0, cbW-e.ml-e.mr-bpH), true
	} else if v, ok := c.specifiedSizeW(swl, cbW, cbW >= 0); ok {
		sw, hasW = contentFromSpecified(v, st, bpH), true
	}
	if shl.HasPercent() && !cbHDef {
		c.softPct++ // a table cell with a height of its own lays out again at its final height
	}
	if shl.Kind == LengthStretch && cbHDef {
		sh, hasH = math.Max(0, cbH-bpV), true
	} else if v, ok := c.specifiedSize(shl, cbH, cbHDef); ok {
		sh, hasH = contentFromSpecified(v, st, bpV), true
	}
	ratio := info.ratio
	ratioBB := false
	if st.AspectRatio > 0 && (ratio == 0 || !st.AspectAuto) {
		ratio = st.AspectRatio
		// A declared ratio relates border boxes under box-sizing: border-box
		// (CSS Sizing 4 section 5.1), so padding and borders are taken out
		// of the converted size.
		ratioBB = st.ratioInBorderBox()
	}
	toH := func(cw float64) float64 {
		if ratioBB {
			return math.Max(0, (cw+bpH)/ratio-bpV)
		}
		return cw / ratio
	}
	toW := func(ch float64) float64 {
		if ratioBB {
			return math.Max(0, float64((ch+bpV)*ratio)-bpH)
		}
		return ch * ratio
	}
	nw, nh := info.w, info.h
	switch {
	case hasW && hasH:
		w, h = sw, sh
	case hasW:
		w = sw
		if ratio > 0 {
			h = toH(w)
		} else if info.hasH {
			h = nh
		} else if info.broken {
			h = 0 // a broken image has no natural size
		} else {
			h = 150
		}
	case hasH:
		h = sh
		if ratio > 0 {
			w = toW(h)
		} else if info.hasW {
			w = nw
		} else if info.broken {
			w = 0
		} else {
			w = 300
		}
	default:
		switch {
		case info.hasW && info.hasH && ratio > 0 && info.ratio > 0 && ratio != info.ratio:
			// A declared ratio replaces the natural one; the natural width
			// stays (CSS Sizing 4 section 5.1).
			w, h = nw, toH(nw)
		case info.hasW && info.hasH:
			w, h = nw, nh
		case info.hasW && ratio > 0:
			w, h = nw, toH(nw)
		case info.hasH && ratio > 0:
			w, h = toW(nh), nh
		case info.hasW:
			w, h = nw, 150
		case info.hasH:
			w, h = 300, nh
		case info.pctW > 0 && ratio == 0 && !info.broken && cbW >= 0:
			// An embedded document asking for a percentage of the containing
			// block's width, with no ratio to derive a height from, gets that
			// width and the default object height (CSS 2.2 section 10.3.2).
			w, h = math.Max((cbW-e.ml-e.mr)*info.pctW/100, 0), 150
		default:
			w, h = 0, 0
			if ratio > 0 && !info.broken {
				// No natural size but a ratio: as wide as the containing block
				// leaves room for, margins included (CSS 2.2 section 10.3.3).
				w = math.Max(cbW-bpH-e.ml-e.mr, 0)
				h = toH(w)
			} else if !info.broken {
				w, h = 300, 150
			}
		}
	}
	// min and max with the aspect ratio preserved (CSS 2.2 section 10.4).
	minW, maxW := 0.0, math.Inf(1)
	minH, maxH := 0.0, math.Inf(1)
	stretchW := math.Max(0, cbW-e.ml-e.mr-bpH)
	isKeyword := func(l Length) bool {
		return l.Kind == LengthMinContent || l.Kind == LengthMaxContent || l.Kind == LengthFitContent
	}
	if isKeyword(st.MinWidth) {
		// A content keyword on a replaced element is its intrinsic width,
		// transferred from a specified height through the ratio (CSS Sizing
		// 3 section 5.1 and Sizing 4 section 5.1).
		minW = c.replacedIntrinsicWidthBase(b, true)
	} else if st.MinWidth.Kind == LengthStretch && cbW >= 0 {
		minW = stretchW
	} else if v, ok := c.specifiedSizeW(st.MinWidth, cbW, true); ok {
		minW = contentFromSpecified(v, st, bpH)
	}
	if isKeyword(st.MaxWidth) {
		maxW = c.replacedIntrinsicWidthBase(b, true)
	} else if st.MaxWidth.Kind == LengthStretch && cbW >= 0 {
		maxW = stretchW
	} else if v, ok := c.specifiedSizeW(st.MaxWidth, cbW, true); ok {
		maxW = contentFromSpecified(v, st, bpH)
	}
	// A content keyword on a replaced element's height is its natural
	// height (CSS Sizing 3 section 5.1: the intrinsic size of a replaced
	// element is its natural size).
	natH := func(l Length) (float64, bool) {
		switch l.Kind {
		case LengthMinContent, LengthMaxContent, LengthFitContent:
			// With a ratio the block size follows the used width (CSS
			// Sizing 4 section 5.1: a size transferred through the ratio).
			if ratio > 0 && w > 0 {
				return toH(w), true
			}
			if info.hasH {
				return info.h, true
			}
		}
		return 0, false
	}
	if v, ok := c.specifiedSize(st.MinHeight, cbH, cbHDef); ok {
		minH = contentFromSpecified(v, st, bpV)
	} else if v, ok := natH(st.MinHeight); ok {
		minH = v
	}
	if v, ok := c.specifiedSize(st.MaxHeight, cbH, cbHDef); ok {
		maxH = contentFromSpecified(v, st, bpV)
	} else if v, ok := natH(st.MaxHeight); ok {
		maxH = v
	}
	if maxW < minW {
		maxW = minW
	}
	if maxH < minH {
		maxH = minH
	}
	if !(hasW && hasH) && ratio > 0 && (!hasW && !hasH || hasW != hasH) {
		w0, h0 := w, h
		// A size of zero in either direction carries no proportion, so the
		// ratio itself gives the scale (CSS 2.2 section 10.4 reads the
		// proportion off the box's ratio).
		scaleH := func(x float64) float64 {
			if w0 > 0 && h0 > 0 {
				return x * h0 / w0
			}
			return toH(x)
		}
		scaleW := func(y float64) float64 {
			if w0 > 0 && h0 > 0 {
				return y * w0 / h0
			}
			return toW(y)
		}
		switch {
		case w0 > maxW && h0 > maxH:
			if maxW*h0 <= maxH*w0 {
				w, h = maxW, math.Max(minH, scaleH(maxW))
			} else {
				w, h = math.Max(minW, scaleW(maxH)), maxH
			}
		case w0 < minW && h0 < minH:
			if minW*h0 <= minH*w0 {
				w, h = math.Min(maxW, scaleW(minH)), minH
			} else {
				w, h = minW, math.Min(maxH, scaleH(minW))
			}
		case w0 > maxW:
			w, h = maxW, math.Max(scaleH(maxW), minH)
		case w0 < minW:
			w, h = minW, math.Min(scaleH(minW), maxH)
		case h0 > maxH:
			w, h = math.Max(scaleW(maxH), minW), maxH
		case h0 < minH:
			w, h = math.Min(scaleW(minH), maxW), minH
		}
	} else {
		w, h = clampSize(w, minW, maxW), clampSize(h, minH, maxH)
	}
	if w < 0 || math.IsNaN(w) || math.IsInf(w, 0) {
		w = 0
	}
	if h < 0 || math.IsNaN(h) || math.IsInf(h, 0) {
		h = 0
	}
	return w, h
}

// percentDecode decodes %XX escapes; a malformed escape stays as written.
func percentDecode(s string) string {
	hasPct := false
	for i := 0; i < len(s); i++ {
		if s[i] == '%' {
			hasPct = true
			break
		}
	}
	if !hasPct {
		return s
	}
	hex := func(c byte) int {
		switch {
		case c >= '0' && c <= '9':
			return int(c - '0')
		case c >= 'a' && c <= 'f':
			return int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			return int(c-'A') + 10
		}
		return -1
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) && hex(s[i+1]) >= 0 && hex(s[i+2]) >= 0 {
			out = append(out, byte(hex(s[i+1])<<4|hex(s[i+2])))
			i += 2
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}

// definiteHeightAbove returns the content height of the containing block of
// b when the style sheet alone makes it definite: a length, or a percentage
// of a definite height further up.
func (c *layoutCtx) definiteHeightAbove(b *Box) (float64, bool) {
	if b == c.basisBox {
		return c.basisH, true
	}
	p := b.Parent
	for p != nil && p.Kind == BoxInline {
		p = p.Parent
	}
	return c.definiteHeightOf(p, 0)
}

// definiteHeightOf is the content height of block p when its style makes it
// definite without the layout's help.
func (c *layoutCtx) definiteHeightOf(p *Box, depth int) (float64, bool) {
	if p == nil || p.Style == nil || p.Kind == BoxInline || depth > 32 {
		return 0, false
	}
	st := p.Style
	e := edgeSetNoPercent(st)
	if pw := p.Parent; pw != nil && pw.Style != nil && (st.Padding[EdgeTop].HasPercent() || st.Padding[EdgeBottom].HasPercent()) {
		// A percentage padding resolves against the containing block's
		// width, which is known when the style sheet fixes it.
		if w, ok := definiteWidthOf(pw); ok {
			e = resolveEdges(st, w)
		}
	}
	switch {
	case st.Height.Kind == LengthPx || st.Height.Kind == LengthCalc && !st.Height.HasPercent():
		return contentFromSpecified(st.Height.Resolve(0), st, e.bpV()), true
	case st.Height.Kind == LengthAuto && st.AspectRatio > 0 && p.Kind != BoxReplaced && isFixedLength(st.Width):
		// A width and a preferred ratio fix the height (CSS Sizing 4
		// section 5.1), which percentages below can resolve against.
		return contentFromAspect(st, contentFromSpecified(st.Width.Resolve(0), st, e.bpH()), &e), true
	case p.OutOfFlow && st.Float == FloatNone && (st.Position == PositionAbsolute || st.Position == PositionFixed) && st.Height.Kind == LengthAuto &&
		isFixedLength(st.Inset[EdgeTop]) && isFixedLength(st.Inset[EdgeBottom]):
		// Both offsets given: the height fills what they leave in a
		// containing block whose height is definite (CSS 2.2 section
		// 10.6.4), which makes it definite itself.
		cb := p.Parent
		for cb != nil && cb.Style != nil && cb.Style.Position == PositionStatic {
			cb = cb.Parent
		}
		if cb == nil || cb.Style == nil {
			return 0, false
		}
		ch, ok := c.definiteHeightOf(cb, depth+1)
		if !ok {
			return 0, false
		}
		ce := edgeSetNoPercent(cb.Style)
		h := ch + ce.pt + ce.pb - st.Inset[EdgeTop].Resolve(0) - st.Inset[EdgeBottom].Resolve(0) - e.mt - e.mb
		return contentFromSpecified(h, st, e.bpV()), true
	case st.Display == DisplayTableCell:
		// A cell's height is resolved after its row; percentages below it
		// have no basis while sizing (CSS Tables 3 section 3.10.2).
		return 0, false
	case st.Height.HasPercent() && p.OutOfFlow && st.Float == FloatNone && (st.Position == PositionAbsolute || st.Position == PositionFixed):
		// A percentage height of a positioned box refers to the padding box
		// of its containing block (CSS 2.2 section 10.5).
		cb := p.Parent
		for cb != nil && cb.Style != nil && cb.Style.Position == PositionStatic {
			cb = cb.Parent
		}
		if cb == nil || cb.Style == nil {
			return 0, false
		}
		if cb.phys == nil && cb.Style.WritingMode.Vertical() != c.frame.Vertical() {
			// The containing block lies outside the frame the box is measured
			// in and runs the other way: the box's block size is a share of
			// the block's width, not of its height (CSS Writing Modes 4
			// section 7.3; CSS 2.2 section 10.5).
			cw, ok := definiteWidthOf(cb)
			if !ok {
				return 0, false
			}
			ce := edgeSetNoPercent(cb.Style)
			return contentFromSpecified(st.Height.Resolve(cw+ce.pl+ce.pr), st, e.bpV()), true
		}
		ch, ok := c.definiteHeightOf(cb, depth+1)
		if !ok {
			return 0, false
		}
		ce := edgeSetNoPercent(cb.Style)
		if pw := cb.Parent; pw != nil && pw.Style != nil && (cb.Style.Padding[EdgeTop].HasPercent() || cb.Style.Padding[EdgeBottom].HasPercent()) {
			if w, ok := definiteWidthOf(pw); ok {
				ce = resolveEdges(cb.Style, w)
			}
		}
		return contentFromSpecified(st.Height.Resolve(ch+ce.pt+ce.pb), st, e.bpV()), true
	case st.Height.HasPercent() && p == c.p.rootBox:
		// The root element's percentage height is a share of the viewport
		// (CSS 2.2 section 10.5).
		return contentFromSpecified(st.Height.Resolve(c.vh), st, e.bpV()), true
	case st.Height.HasPercent() || st.Height.Kind == LengthAuto && p.Parent != nil:
		// A block with an automatic height passes the question up: for an
		// intrinsic width, a percentage looks for the nearest definite
		// height around it (observed in browsers).
		q := p.Parent
		for q != nil && q.Kind == BoxInline {
			q = q.Parent
		}
		up, ok := c.definiteHeightOf(q, depth+1)
		if p == c.basisBox {
			up, ok = c.basisH, true
		}
		if !ok {
			return 0, false
		}
		if st.Height.Kind == LengthAuto {
			return up, true
		}
		return contentFromSpecified(st.Height.Resolve(up), st, e.bpV()), true
	}
	return 0, false
}

// isFixedLength reports whether l is a length that needs no percentage basis.
func isFixedLength(l Length) bool {
	return l.Kind == LengthPx || l.Kind == LengthCalc && !l.HasPercent()
}

// definiteWidthOf is the content width of block p when a length in its style
// fixes it.
func definiteWidthOf(p *Box) (float64, bool) {
	if p == nil || p.Style == nil || p.Kind == BoxInline {
		return 0, false
	}
	st := p.Style
	if !isFixedLength(st.Width) {
		return 0, false
	}
	return contentFromSpecified(st.Width.Resolve(0), st, edgeSetNoPercent(st).bpH()), true
}

// attrRatio is the aspect ratio the width and height attributes of an img
// element give, or 0 when either is missing or not a positive number
// (HTML Standard section 15.4.3).
func (p *Page) attrRatio(id NodeID) float64 {
	if p.tree.nodes[id].tag != "img" {
		return 0
	}
	aw, okw := p.tree.Attr(id, "width")
	ah, okh := p.tree.Attr(id, "height")
	if !okw || !okh {
		return 0
	}
	fw, errw := strconv.ParseFloat(trimSpace(aw), 64)
	fh, errh := strconv.ParseFloat(trimSpace(ah), 64)
	if errw != nil || errh != nil || !(fw > 0) || !(fh > 0) || math.IsInf(fw/fh, 0) {
		return 0
	}
	return fw / fh
}
