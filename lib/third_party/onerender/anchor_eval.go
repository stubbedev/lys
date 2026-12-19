package onerender

import (
	"math"
	"strconv"
	"strings"
)

// Evaluating anchor() and anchor-size() (CSS Anchor Positioning 1 sections
// 3.2 and 5.1) against the anchor boxes of a containing block.

// anchorRect is an anchor box: its edges in the coordinates of the fragment
// of the positioned box's containing block.
type anchorRect struct{ x0, y0, x1, y1 float64 }

func (r anchorRect) w() float64 { return r.x1 - r.x0 }
func (r anchorRect) h() float64 { return r.y1 - r.y0 }

// anchorEnv is what resolving the anchor references of one positioned box
// needs.
type anchorEnv struct {
	c      *layoutCtx
	b      *Box
	own    *Style // the box's own style, whose writing mode self-* keywords read
	cbFrag *Fragment
	cbMode WritingMode
	cbDir  Direction
	// fr is the logical frame the layout runs in; the box's own writing mode
	// reads as horizontal in it when it has the frame's flow (ownMode).
	fr      WritingMode
	ownMode WritingMode
	idx     *anchorIndex
	u       unitCtx
	// cb is the containing block anchor() offsets are measured from: the
	// area of position-area when there is one.
	cb Rect
	// pos is the position-anchor in effect.
	pos posAnchor
	// area is set when position-area picks a region of the default anchor.
	def     *anchorRect
	defDone bool
	look    map[string]*anchorRect
	// used records that a function resolved to an anchor; missed that one
	// found no anchor and had no fallback.
	used, missed bool
	// invalid is set when a function or the position-area named an anchor
	// that does not exist, even if a fallback value made up for it.
	invalid bool
	// scrollX and scrollY are the scroll safety sides of the containing
	// block, per axis.
	scrollX, scrollY uint8
}

// frameEdge maps a physical edge to the edge of the logical frame fr the
// layout runs in (CSS Writing Modes 4 section 6.2): in a vertical frame the
// boxes and the anchor rectangles are in frame coordinates, so physical
// sides and axes named by the style are renamed to the frame's.
func frameEdge(fr WritingMode, ed Edge) Edge {
	if !fr.Vertical() {
		return ed
	}
	le := &logicalEdge[fr.flow()]
	for i := range le {
		if le[i] == ed {
			return Edge(i)
		}
	}
	return ed
}

// frameProp is frameEdge for the properties of a position option: insets and
// margins follow their edge, and the sizes swap axes.
func frameProp(fr WritingMode, p anchorProp) anchorProp {
	if !fr.Vertical() {
		return p
	}
	switch {
	case p <= apLeft:
		return anchorProp(frameEdge(fr, Edge(p)))
	case p >= apMarginT && p <= apMarginL:
		return apMarginT + anchorProp(frameEdge(fr, Edge(p-apMarginT)))
	case p >= apWidth && p <= apMaxH:
		return apWidth + (p - apWidth) ^ 1
	}
	return p
}

// frameRaw renames the physical keywords of the anchor functions in a value
// to the frame's: the sides of anchor() and width and height in anchor-size().
func frameRaw(raw string, fr WritingMode) string {
	if !fr.Vertical() {
		return raw
	}
	var out strings.Builder
	pos := 0
	for n := 0; n < 64; n++ {
		_, open, size, ok := anchorFnAt(raw, pos)
		if !ok {
			break
		}
		end := anchorParenEnd(raw, open)
		if end < 0 {
			break
		}
		out.WriteString(raw[pos:open])
		args := raw[open:end]
		first, rest := args, ""
		if i := strings.IndexByte(args, ','); i >= 0 {
			first, rest = args[:i], args[i:]
		}
		ws := splitTokens(strings.TrimSpace(first))
		for i, w := range ws {
			lw := asciiLower(w)
			switch {
			case isDashedIdent(w):
			case size && lw == "width":
				ws[i] = "height"
			case size && lw == "height":
				ws[i] = "width"
			case !size && isSide(lw):
				ws[i] = edgeSide[frameEdge(fr, sideEdge[lw])]
			}
		}
		out.WriteString(strings.Join(ws, " "))
		out.WriteString(rest)
		out.WriteString(")")
		pos = end + 1
	}
	out.WriteString(raw[pos:])
	return out.String()
}

// lookup finds the target anchor element of a name and returns its box.
func (e *anchorEnv) lookup(name string) *anchorRect {
	if r, ok := e.look[name]; ok {
		return r
	}
	var r *anchorRect
	if bx := e.idx.find(e.b, name); bx != nil {
		r = e.idx.rectOf(bx, e.cbFrag)
	}
	if e.look == nil {
		e.look = map[string]*anchorRect{}
	}
	e.look[name] = r
	return r
}

// defaultAnchor returns the default anchor box of the positioned box, or nil.
func (e *anchorEnv) defaultAnchor() *anchorRect {
	if e.defDone {
		return e.def
	}
	e.defDone = true
	switch e.pos.kind {
	case paName:
		e.def = e.lookup(e.pos.name)
	case paAuto:
		e.def = e.implicit()
	case paNormal:
		if a := e.own.anchor; a != nil && a.area.set {
			e.def = e.implicit()
		}
	}
	return e.def
}

// implicit finds the implicit anchor element: the originating element of a
// pseudo-element.
func (e *anchorEnv) implicit() *anchorRect {
	bx := e.idx.implicitOf(e.b)
	if bx == nil {
		return nil
	}
	return e.idx.rectOf(bx, e.cbFrag)
}

// anchorFnAt finds the next anchor() or anchor-size() in s at or after from.
// It returns the start of the name, the offset after the opening
// parenthesis and whether it is anchor-size.
func anchorFnAt(s string, from int) (start, open int, size bool, ok bool) {
	for i := from; i+7 <= len(s); i++ {
		if s[i] != 'a' && s[i] != 'A' {
			continue
		}
		if i > 0 {
			if c := s[i-1]; isAlpha(c) || c == '-' || c == '_' || c >= '0' && c <= '9' {
				continue
			}
		}
		rest := asciiLower(s[i:min(len(s), i+13)])
		switch {
		case strings.HasPrefix(rest, "anchor-size("):
			return i, i + 12, true, true
		case strings.HasPrefix(rest, "anchor("):
			return i, i + 7, false, true
		}
	}
	return 0, 0, false, false
}

// anchorParenEnd returns the index of the parenthesis closing the one before
// from, or -1.
func anchorParenEnd(s string, from int) int {
	depth := 1
	for i := from; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// subst replaces the anchor functions of a value with the lengths they
// resolve to. ok is false when one cannot resolve and has no fallback, which
// makes the whole declaration invalid at computed-value time.
func (e *anchorEnv) subst(prop anchorProp, s string, depth int) (string, bool) {
	if depth > 8 {
		return "", false
	}
	var out strings.Builder
	pos := 0
	for n := 0; n < 64; n++ {
		st, open, size, ok := anchorFnAt(s, pos)
		if !ok {
			break
		}
		end := anchorParenEnd(s, open)
		if end < 0 {
			return "", false
		}
		out.WriteString(s[pos:st])
		args := s[open:end]
		first, fb, hasFb := args, "", false
		if parts := splitTopCommas(args); len(parts) > 1 {
			first = parts[0]
			fb = strings.TrimSpace(args[strings.IndexByte(args, ',')+1:])
			hasFb = true
		}
		v, ok := e.evalFn(prop, strings.TrimSpace(first), size)
		if !ok && !strings.Contains(first, "--") {
			// Only a reference to the default anchor makes the box invalid
			// (section 6, anchors-valid); a named anchor that is missing
			// just uses the fallback.
			e.invalid = true
		}
		switch {
		case ok:
			e.used = true
			out.WriteString(strconv.FormatFloat(v, 'f', -1, 64) + "px")
		case hasFb && fb != "":
			f, ok := e.subst(prop, fb, depth+1)
			if !ok {
				return "", false
			}
			out.WriteString(f)
		default:
			e.missed = true
			return "", false
		}
		pos = end + 1
	}
	out.WriteString(s[pos:])
	return out.String(), true
}

// evalFn resolves one anchor function from its first argument.
func (e *anchorEnv) evalFn(prop anchorProp, args string, size bool) (float64, bool) {
	var name, kw string
	for _, w := range splitTokens(args) {
		switch {
		case isDashedIdent(w):
			if name != "" {
				return 0, false
			}
			name = w
		case kw == "":
			kw = asciiLower(w)
		default:
			return 0, false
		}
	}
	var t *anchorRect
	if name != "" {
		t = e.lookup(name)
	} else {
		t = e.defaultAnchor()
	}
	if t == nil {
		return 0, false
	}
	if size {
		return e.sizeOf(prop, kw, t)
	}
	if prop > apLeft || kw == "" {
		return 0, false
	}
	return e.sideOf(Edge(prop), kw, t)
}

func (e *anchorEnv) sizeOf(prop anchorProp, kw string, t *anchorRect) (float64, bool) {
	var horiz bool // the width of the anchor
	switch kw {
	case "":
		switch prop {
		case apHeight, apMinH, apMaxH, apTop, apBottom, apMarginT, apMarginB:
			horiz = false
		default:
			horiz = true
		}
	case "width":
		horiz = true
	case "height":
	case "block":
		horiz = e.cbMode.Vertical()
	case "inline":
		horiz = !e.cbMode.Vertical()
	case "self-block":
		horiz = e.ownMode.Vertical()
	case "self-inline":
		horiz = !e.ownMode.Vertical()
	default:
		return 0, false
	}
	if horiz {
		return t.w(), true
	}
	return t.h(), true
}

// sideOf resolves an anchor-side keyword to the inset that puts the edge of
// the containing block the property measures from on that side of the anchor.
func (e *anchorEnv) sideOf(edge Edge, kw string, t *anchorRect) (float64, bool) {
	isX := edge == EdgeLeft || edge == EdgeRight
	a0, a1 := t.y0, t.y1
	if isX {
		a0, a1 = t.x0, t.x1
	}
	var c float64
	pct := func(f float64, m WritingMode, d Direction) {
		low := axisLow(m, d, isX)
		s, en := a0, a1
		if !low {
			s, en = a1, a0
		}
		c = s + float64(f*(en-s))
	}
	lowEdge := edge == EdgeTop || edge == EdgeLeft
	switch kw {
	case "top", "bottom":
		if isX {
			return 0, false
		}
		c = a0
		if kw == "bottom" {
			c = a1
		}
	case "left", "right":
		if !isX {
			return 0, false
		}
		c = a0
		if kw == "right" {
			c = a1
		}
	case "inside", "outside":
		lo := lowEdge == (kw == "inside")
		c = a1
		if lo {
			c = a0
		}
	case "start", "end":
		low := axisLow(e.cbMode, e.cbDir, isX) == (kw == "start")
		c = a1
		if low {
			c = a0
		}
	case "self-start", "self-end":
		low := axisLow(e.ownMode, e.own.Direction, isX) == (kw == "self-start")
		c = a1
		if low {
			c = a0
		}
	case "center":
		pct(0.5, e.cbMode, e.cbDir)
	default:
		if len(kw) < 2 || kw[len(kw)-1] != '%' {
			return 0, false
		}
		f, err := strconv.ParseFloat(kw[:len(kw)-1], 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		pct(f/100, e.cbMode, e.cbDir)
	}
	switch edge {
	case EdgeTop:
		return c - e.cb.Y, true
	case EdgeLeft:
		return c - e.cb.X, true
	case EdgeBottom:
		return e.cb.Y + e.cb.H - c, true
	}
	return e.cb.X + e.cb.W - c, true
}

// evalLength reads the value of a property written as text, resolving anchor
// functions. ok is false when the declaration is invalid.
func (e *anchorEnv) evalLength(prop anchorProp, raw string) (Length, bool) {
	s, ok := e.subst(prop, raw, 0)
	if !ok {
		return Length{}, false
	}
	l, ok := ParseLength(pxify(s, e.u, true))
	return l, ok
}
