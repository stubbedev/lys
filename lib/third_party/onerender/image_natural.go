package onerender

import (
	"math"
	"strconv"
)

// naturalDims is what an image says about its own size (CSS Images 3 section
// 5.1): a natural width and height, either of which may be missing, and a
// natural aspect ratio, which may be missing too. A raster image has all
// three. An SVG has the dimensions its root element declares as absolute
// lengths and the ratio of its viewBox, or of its width and height when it
// has no viewBox (SVG 2 section 8.2).
type naturalDims struct {
	w, h       float64
	hasW, hasH bool
	ratio      float64
	// empty marks an SVG whose viewBox has a zero or negative side: such a
	// document disables rendering (SVG 2 section 8.3.1) and draws nothing.
	empty bool
	// vbW and vbH are the size of a valid viewBox, the unit the vector
	// document's own coordinates are in.
	vbW, vbH float64
}

// complete reports whether the image has both a natural width and height.
func (n naturalDims) complete() bool { return n.hasW && n.hasH }

// rasterNatural is the natural size of an image with fixed pixels.
func rasterNatural(w, h float64) naturalDims {
	n := naturalDims{w: w, h: h, hasW: w > 0, hasH: h > 0}
	if w > 0 && h > 0 {
		n.ratio = w / h
	}
	return n
}

// defaultSize is the CSS Images 3 section 5.3 default sizing algorithm for an
// object whose width and height are both auto: dw by dh is the default object
// size, which stands in for any dimension the image does not have.
func (n naturalDims) defaultSize(dw, dh float64) (w, h float64) {
	switch {
	case n.hasW && n.hasH:
		return n.w, n.h
	case n.hasW:
		if n.ratio > 0 {
			return n.w, n.w / n.ratio
		}
		return n.w, dh
	case n.hasH:
		if n.ratio > 0 {
			return n.h * n.ratio, n.h
		}
		return dw, n.h
	case n.ratio > 0:
		// Only a ratio: the largest box of that ratio inside the default
		// object size (the contain constraint rectangle).
		return fitRatio(n.ratio, dw, dh, false)
	}
	return dw, dh
}

// fitRatio returns the largest (contain) or smallest (cover) box of the given
// ratio that fits in, or covers, w by h.
func fitRatio(ratio, w, h float64, cover bool) (float64, float64) {
	if !(ratio > 0) {
		return w, h
	}
	rw, rh := w, w/ratio
	if (rh > h) != cover {
		rw, rh = h*ratio, h
	}
	return rw, rh
}

// svgNatural reads the natural dimensions of an SVG document from its root
// element. A percentage or missing width or height is not a natural
// dimension; a viewBox with a positive width and height gives the ratio.
func svgNatural(d []byte) naturalDims {
	if len(d) > 1<<16 {
		d = d[:1<<16]
	}
	tag, ok := svgRootTag(d)
	var n naturalDims
	if !ok {
		return n
	}
	var vbw, vbh float64
	for _, a := range tagAttrs(tag) {
		switch a.name {
		case "width":
			n.w, n.hasW = svgLengthPx(a.value)
		case "height":
			n.h, n.hasH = svgLengthPx(a.value)
		case "viewBox":
			if v := parseNumbers(a.value, 4); len(v) == 4 {
				if v[2] > 0 && v[3] > 0 {
					vbw, vbh = v[2], v[3]
				} else if v[2] >= 0 && v[3] >= 0 {
					n.empty = true
				}
			}
		}
	}
	// A zero or negative size is an error that leaves the dimension absent.
	if n.hasW && !(n.w > 0) {
		n.hasW = false
	}
	if n.hasH && !(n.h > 0) {
		n.hasH = false
	}
	// A width and a height give the ratio; a viewBox gives it when they do
	// not (SVG 2 section 8.2).
	n.vbW, n.vbH = vbw, vbh
	switch {
	case n.hasW && n.hasH:
		n.ratio = n.w / n.h
	case vbw > 0:
		n.ratio = vbw / vbh
	}
	return n
}

// svgLengthPx reads an absolute SVG length as px; percentages and unreadable
// text are not a natural dimension.
func svgLengthPx(v string) (float64, bool) {
	v = trimSpace(v)
	i := 0
	for i < len(v) && (v[i] >= '0' && v[i] <= '9' || v[i] == '.' || v[i] == '-' || v[i] == '+' || v[i] == 'e' || v[i] == 'E') {
		// An "e" that starts a unit (em, ex) ends the number.
		if (v[i] == 'e' || v[i] == 'E') && i+1 < len(v) && (v[i+1] == 'm' || v[i+1] == 'x' || v[i+1] == 'M' || v[i+1] == 'X') {
			break
		}
		i++
	}
	f, err := strconv.ParseFloat(v[:i], 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	var unit string
	for _, c := range []byte(v[i:]) {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		unit += string(rune(c))
	}
	switch unit {
	case "", "px":
		return f, true
	case "pt":
		return f * 4 / 3, true
	case "pc":
		return f * 16, true
	case "in":
		return f * 96, true
	case "cm":
		return f * 96 / 2.54, true
	case "mm":
		return f * 96 / 25.4, true
	case "q":
		return f * 96 / 101.6, true
	case "em":
		return f * 16, true
	case "ex":
		return f * 8, true
	}
	return 0, false
}

type tagAttr struct{ name, value string }

// svgRootTag returns the start tag of the root svg element, without the
// angle brackets. Comments, the XML declaration and the doctype before it are
// skipped; quoted attribute values may hold a ">".
func svgRootTag(d []byte) (string, bool) {
	tag, _, ok := svgRootTagAt(d)
	return tag, ok
}

// svgRootTagAt is svgRootTag that also says where in d the tag starts.
func svgRootTagAt(d []byte) (string, int, bool) {
	s := string(d)
	i := 0
	for i < len(s) {
		j := indexFrom(s, "<", i)
		if j < 0 {
			return "", 0, false
		}
		switch {
		case hasPrefixAt(s, j, "<!--"):
			e := indexFrom(s, "-->", j+4)
			if e < 0 {
				return "", 0, false
			}
			i = e + 3
			continue
		case hasPrefixAt(s, j, "<?"), hasPrefixAt(s, j, "<!"):
			// A doctype can hold an internal subset in brackets.
			depth := 0
			k := j + 2
			for k < len(s) && !(s[k] == '>' && depth == 0) {
				if s[k] == '[' {
					depth++
				} else if s[k] == ']' && depth > 0 {
					depth--
				}
				k++
			}
			i = k + 1
			continue
		}
		// The first element: the root, svg or not (an svg in another
		// namespace prefix is matched by its local name).
		k := j + 1
		var quote byte
		for k < len(s) {
			c := s[k]
			if quote != 0 {
				if c == quote {
					quote = 0
				}
			} else if c == '"' || c == '\'' {
				quote = c
			} else if c == '>' {
				break
			}
			k++
		}
		tag := s[j+1 : k]
		name := tag
		for e := 0; e < len(tag); e++ {
			if isSpaceByte(tag[e]) || tag[e] == '/' {
				name = tag[:e]
				break
			}
		}
		if c := indexByteStr(name, ':'); c >= 0 {
			name = name[c+1:]
		}
		if name != "svg" {
			return "", 0, false
		}
		return tag, j + 1, true
	}
	return "", 0, false
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func indexByteStr(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

func indexFrom(s, sub string, from int) int {
	if from > len(s) {
		return -1
	}
	if i := indexOf(s[from:], sub); i >= 0 {
		return i + from
	}
	return -1
}

func hasPrefixAt(s string, i int, p string) bool {
	return i+len(p) <= len(s) && s[i:i+len(p)] == p
}

// tagAttrs splits a start tag into its attributes, in order. Names keep
// their case (viewBox); malformed pieces are skipped.
func tagAttrs(tag string) []tagAttr {
	var out []tagAttr
	i := 0
	// skip the element name
	for i < len(tag) && !isSpaceByte(tag[i]) {
		i++
	}
	for i < len(tag) && len(out) < 256 {
		for i < len(tag) && (isSpaceByte(tag[i]) || tag[i] == '/') {
			i++
		}
		s := i
		for i < len(tag) && !isSpaceByte(tag[i]) && tag[i] != '=' && tag[i] != '/' {
			i++
		}
		name := tag[s:i]
		for i < len(tag) && isSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			continue
		}
		i++
		for i < len(tag) && isSpaceByte(tag[i]) {
			i++
		}
		if i >= len(tag) || (tag[i] != '"' && tag[i] != '\'') {
			continue
		}
		q := tag[i]
		i++
		vs := i
		for i < len(tag) && tag[i] != q {
			i++
		}
		if name != "" {
			out = append(out, tagAttr{name, tag[vs:i]})
		}
		i++
	}
	return out
}

// svgAtSize rewrites the root element of an SVG document so that the image
// is w by h: the document's own width and height give way to the concrete
// object size, and the viewBox stays so the picture is placed by its
// preserveAspectRatio (SVG 2 section 8.2). A document with a natural size
// but no viewBox gets one of that size, so it scales with the image instead
// of being cut off.
func svgAtSize(data []byte, w, h float64, nat naturalDims, stretch bool) []byte {
	const scan = 1 << 16
	head := data
	if len(head) > scan {
		head = head[:scan]
	}
	tag, start, ok := svgRootTagAt(head)
	if !ok {
		return data
	}
	end := start + len(tag)
	selfClose := len(tag) > 0 && tag[len(tag)-1] == '/'
	attrs := tagAttrs(tag)
	hasVB := false
	for _, a := range attrs {
		if a.name == "viewBox" {
			hasVB = true
		}
	}
	// Keep the element name and every attribute but width and height.
	nameEnd := 0
	for nameEnd < len(tag) && !isSpaceByte(tag[nameEnd]) && tag[nameEnd] != '/' {
		nameEnd++
	}
	out := make([]byte, 0, len(data)+96)
	out = append(out, data[:start]...)
	out = append(out, tag[:nameEnd]...)
	for _, a := range attrs {
		if a.name == "width" || a.name == "height" || stretch && a.name == "preserveAspectRatio" {
			continue
		}
		out = append(out, ' ')
		out = append(out, a.name...)
		out = append(out, "=\""...)
		out = append(out, xmlAttrEscape(a.value)...)
		out = append(out, '"')
	}
	out = append(out, " width=\""...)
	out = strconv.AppendFloat(out, w, 'f', -1, 64)
	out = append(out, "\" height=\""...)
	out = strconv.AppendFloat(out, h, 'f', -1, 64)
	out = append(out, '"')
	if stretch {
		out = append(out, " preserveAspectRatio=\"none\""...)
	}
	if !hasVB && nat.hasW && nat.hasH {
		out = append(out, " viewBox=\"0 0 "...)
		out = strconv.AppendFloat(out, nat.w, 'f', -1, 64)
		out = append(out, ' ')
		out = strconv.AppendFloat(out, nat.h, 'f', -1, 64)
		out = append(out, '"')
	}
	if selfClose {
		out = append(out, '/')
	}
	return append(out, data[end:]...)
}

// xmlAttrEscape escapes the quote that would end an attribute value.
func xmlAttrEscape(v string) string {
	if indexByteStr(v, '"') < 0 {
		return v
	}
	var b []byte
	for i := 0; i < len(v); i++ {
		if v[i] == '"' {
			b = append(b, "&quot;"...)
		} else {
			b = append(b, v[i])
		}
	}
	return string(b)
}

// svgPctWidth returns the percentage of its container's width an SVG
// document's root width asks for: 100 when the width is missing (SVG 2
// section 8.2), the number of a percentage width, and 0 for an absolute or
// unreadable one.
func svgPctWidth(d []byte) float64 {
	if len(d) > 1<<16 {
		d = d[:1<<16]
	}
	tag, ok := svgRootTag(d)
	if !ok {
		return 0
	}
	for _, a := range tagAttrs(tag) {
		if a.name != "width" {
			continue
		}
		v := trimSpace(a.value)
		if len(v) > 1 && v[len(v)-1] == '%' {
			if f, err := strconv.ParseFloat(trimSpace(v[:len(v)-1]), 64); err == nil && f > 0 && f < 1e6 {
				return f
			}
		}
		return 0
	}
	return 100
}
