package onerender

import (
	"math"
	"strconv"
	"strings"
)

// ContinueMode is the continue property (CSS Overflow 4 section 5.3).
type ContinueMode uint8

// The values of continue. ContinueWebkitLegacy is -webkit-legacy, which
// collapses only on a vertical -webkit-box.
const (
	ContinueNormal ContinueMode = iota
	ContinueDiscard
	ContinueCollapse
	ContinueWebkitLegacy
)

// parseBlockEllipsis reads a block-ellipsis value: no-ellipsis (and the empty
// string) give no ellipsis, ellipsis the horizontal ellipsis character and a
// string itself (CSS Overflow 4 section 4.2). ok is false for anything else.
func parseBlockEllipsis(v string) (text string, ok bool) {
	v = trimSpace(v)
	switch asciiLower(v) {
	case "no-ellipsis", "none":
		return "", true
	case "ellipsis", "auto":
		return "…", true
	}
	if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
		return collapseBreaks(v[1 : len(v)-1]), true
	}
	return "", false
}

// collapseBreaks turns the forced line breaks of an ellipsis string into
// spaces (CSS Overflow 4 section 4.2: they are collapsed as segment breaks).
func collapseBreaks(s string) string {
	if !strings.ContainsAny(s, "\n\r\u0085\u2028\u2029") {
		return s
	}
	return collapseOverflowString(s)
}

// parseLineClamp reads the longhands max-lines, block-ellipsis and continue
// (CSS Overflow 4 sections 4.2 and 5). The cascade expands line-clamp and
// -webkit-line-clamp into them, so the declaration that comes last in cascade
// order has already decided all three.
func parseLineClamp(st *Style, get func(string) string) {
	n, auto := 0, true
	cont := ContinueNormal
	if v := trimSpace(get("max-lines")); v != "" && asciiLower(v) != "auto" && asciiLower(v) != "none" {
		auto = false
		for _, w := range appendSpaces(make([]string, 0, 2), v) {
			if k, err := strconv.Atoi(w); err == nil && k > 0 {
				n = k
			} else if asciiLower(w) == "auto" {
				auto = true
			}
		}
		if n == 0 {
			auto = true
		}
	}
	switch asciiLower(trimSpace(get("continue"))) {
	case "collapse":
		cont = ContinueCollapse
	case "discard":
		cont = ContinueDiscard
	case "-webkit-legacy":
		cont = ContinueWebkitLegacy
	}
	ell, _ := parseBlockEllipsis(get("block-ellipsis"))
	st.LineClamp, st.LineClampAuto, st.Continue, st.LineClampEllipsis = n, auto, cont, ell
}

// legacyBox maps the legacy flexible box (display: -webkit-box and
// -webkit-inline-box with -webkit-box-orient, -pack, -align and -flex) onto
// the flex container and item properties, as browsers do. A -webkit-box
// with a vertical orient and a continue other than normal is a block
// container that establishes a formatting context instead (CSS Overflow 4
// section 5.3). It also decides whether the box is a line-clamp container.
func legacyBox(st *Style, get func(string) string) {
	if g := get("-webkit-box-flex"); g != "" && st.Flex.Grow == 0 {
		if n := numOr(g, 0); n > 0 {
			st.Flex.Grow = n
		}
	}
	d := asciiLower(trimSpace(get("display")))
	legacy := d == "-webkit-box" || d == "-webkit-inline-box"
	vertical := false
	switch asciiLower(trimSpace(get("-webkit-box-orient"))) {
	case "vertical", "block-axis":
		vertical = true
	}
	switch st.Continue {
	case ContinueCollapse:
		st.Clamp = !legacy || vertical
	case ContinueWebkitLegacy:
		st.Clamp = legacy && vertical
	}
	if !legacy {
		return
	}
	if vertical && st.Continue != ContinueNormal {
		st.Display = DisplayFlowRoot
		if d == "-webkit-inline-box" {
			st.Display = DisplayInlineBlock
		}
		return
	}
	st.Display = DisplayFlex
	if d == "-webkit-inline-box" {
		st.Display = DisplayInlineFlex
	}
	f := &st.Flex
	if vertical {
		f.Direction = FlexColumn
		if asciiLower(trimSpace(get("-webkit-box-direction"))) == "reverse" {
			f.Direction = FlexColumnReverse
		}
	} else if asciiLower(trimSpace(get("-webkit-box-direction"))) == "reverse" {
		f.Direction = FlexRowReverse
	}
	if j := get("justify-content"); j == "" || j == "normal" {
		switch asciiLower(trimSpace(get("-webkit-box-pack"))) {
		case "center":
			f.JustifyContent = parseAlignment("center")
		case "end":
			f.JustifyContent = parseAlignment("flex-end")
		case "justify":
			f.JustifyContent = parseAlignment("space-between")
		}
	}
	if a := get("align-items"); a == "" || a == "normal" {
		switch asciiLower(trimSpace(get("-webkit-box-align"))) {
		case "center":
			f.AlignItems = parseAlignment("center")
		case "end":
			f.AlignItems = parseAlignment("flex-end")
		case "start":
			f.AlignItems = parseAlignment("flex-start")
		case "baseline":
			f.AlignItems = parseAlignment("baseline")
		}
	}
}

func inlineModeVertical(st *Style) bool { return st.WritingMode.Vertical() }

// clampPoint is a place a line-clamp container may be cut: the start of the
// container, the bottom of an in-flow line box, or the bottom of a block-level
// box that has no lines of its own to show (CSS Overflow 4 section 5.3.1).
type clampPoint struct {
	y     float64   // block-axis position, in the coordinates the children hold
	line  *Fragment // the line box the point follows, nil for the other kinds
	owner *Box      // the block that holds that line
	leaf  *Box      // the block-level box a point without a line follows
	start bool      // the point is the start of the container
	ord   int       // the line's place among the owner's line boxes
	tail  float64   // the bottom margin, border and padding of the open blocks around it
	cap   float64   // the content bottom of the lowest-ending open block around it
}

// clampPoints lists the clamp opportunities of a line-clamp container in
// document order. Lines are taken from the container's own formatting
// context and from descendant blocks that share it; a block that makes an
// independent formatting context, such as a table, is one opportunity after
// it and none inside it.
func (c *layoutCtx) clampPoints(boxFrag *Fragment, self *Box, top0 float64, pts []clampPoint) []clampPoint {
	type frame struct {
		f     *Fragment
		top   float64
		next  int
		lines int
		mark  int     // len(pts) when the frame was opened
		bp    float64 // bottom border and padding
		mb    float64 // bottom margin
		cap   float64 // content bottom of the open block that ends highest
	}
	// closing is what the open blocks, innermost first, add below a point:
	// their bottom border and padding, and bottom margins that collapse while
	// no border or padding separates them (CSS 2.2 section 8.3.1). The
	// container itself is a formatting context root, so its child margins
	// stay inside it.
	closing := func(st []frame) float64 {
		t, m := 0.0, 0.0
		for k := len(st) - 1; k >= 1; k-- {
			fr := &st[k]
			if fr.bp > 0 {
				t += m + fr.bp
				m = fr.mb
			} else {
				m = collapseMargins(m, fr.mb)
			}
		}
		return t + m
	}
	pts = append(pts[:0], clampPoint{y: top0, start: true, cap: math.Inf(1)})
	stack := make([]frame, 0, 16)
	stack = append(stack, frame{f: boxFrag, mark: 1, cap: math.Inf(1)})
	for len(stack) > 0 {
		fr := &stack[len(stack)-1]
		if fr.next >= len(fr.f.Children) {
			n := len(stack)
			mark, f, top, nlines := fr.mark, fr.f, fr.top, fr.lines
			fr.bp = 0
			if f.H <= 0 {
				fr.mb = 0
			}
			tl := closing(stack)
			stack = stack[:n-1]
			if n > 1 && len(pts) == mark && nlines == 0 {
				// A block with nothing to cut inside is an opportunity at its
				// bottom.
				pts = append(pts, clampPoint{y: top + f.H, leaf: f.Box, tail: tl, cap: stack[n-2].cap})
			}
			continue
		}
		ch := fr.f.Children[fr.next]
		fr.next++
		top := fr.top + ch.Y
		if fr.f == boxFrag {
			top = ch.absY
		}
		switch ch.Kind {
		case FragLine:
			if phantomLine(ch) {
				// A line box with no content is no clamp opportunity (CSS 2.2
				// section 9.4.2: it is treated as if it did not exist). It still
				// takes its place in the block's line order.
				fr.lines++
				continue
			}
			own := fr.f.Box
			if fr.f == boxFrag {
				own = self
			}
			pts = append(pts, clampPoint{y: top + ch.H, line: ch, owner: own, ord: fr.lines, tail: closing(stack), cap: fr.cap})
			fr.lines++
		case FragBox:
			if ch.Box == nil || ch.Box.OutOfFlow {
				continue
			}
			if ch.Box.Kind == BoxBlock && !isBFCRoot(ch.Box, false) && len(stack) < 256 {
				stack = append(stack, frame{f: ch, top: top, mark: len(pts), bp: math.Max(0, ch.H-ch.padT-ch.contH), mb: resolveEdges(ch.Box.Style, fr.f.contW).mb, cap: math.Min(fr.cap, top+ch.padT+ch.contH)})
			} else {
				pts = append(pts, clampPoint{y: top + ch.H, leaf: ch.Box, tail: closing(stack) + leafMargin(ch, fr.f.contW), cap: fr.cap})
			}
		}
	}
	return pts
}

// chooseClamp picks the clamp point of a container with n lines to show
// (0 for none) and, with auto, the last opportunity that keeps the content
// within limit (CSS Overflow 4 section 5.2). The earlier of the two wins. ok
// is false when the container has no clamp point. Points without anything
// after them are not opportunities.
//
// With trimEnd set, a line chosen as the end of the clamped content loses the
// space below the text-box-edge at distance under from its baseline, so it
// fits when only that trimmed end is within limit (CSS Inline 3 section 6.1).
func chooseClamp(pts []clampPoint, n int, auto bool, limit, contentBottom float64, trimEnd bool, under float64) (pt clampPoint, ok bool) {
	idx := -1
	if n > 0 {
		seen := 0
		for i := range pts {
			if pts[i].line == nil {
				continue
			}
			seen++
			if seen == n {
				if i+1 < len(pts) {
					idx = i
				}
				break
			}
		}
	}
	if auto && !math.IsInf(limit, 1) && contentBottom > limit+1e-6 {
		for i := len(pts) - 2; i >= 0; i-- {
			end := math.Min(pts[i].y, pts[i].cap) + pts[i].tail
			if trimEnd && pts[i].line != nil {
				end -= pts[i].line.H - pts[i].line.baseline - under
			}
			if end <= limit+1e-6 {
				if idx < 0 || i < idx {
					idx = i
				}
				break
			}
		}
	}
	if idx < 0 {
		return clampPoint{}, false
	}
	return pts[idx], true
}

// clampable reports whether a box is a block container that line-clamp
// applies to.
func (c *layoutCtx) clampable(b *Box) bool {
	if b == nil || b.Kind != BoxBlock {
		return false
	}
	switch b.Style.Display {
	case DisplayBlock, DisplayFlowRoot, DisplayInlineBlock, DisplayListItem:
		return true
	}
	return false
}

// lastTextLeaf returns the last text fragment of a line, nil when it has
// none.
func lastTextLeaf(line *Fragment) *Fragment {
	var last *Fragment
	stack := []*Fragment{line}
	for len(stack) > 0 && last == nil {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragText {
			if strings.Trim(f.Text, " \t\n\r") != "" {
				last = f
			}
			continue
		}
		if f.Kind == FragBox {
			continue
		}
		stack = append(stack, f.Children...)
	}
	return last
}

// clampedAbs appends the absolutely positioned boxes inside the hidden
// subtree root whose containing block is not inside it. The walk keeps its
// own stack, so a deep subtree costs no recursion.
func clampedAbs(root *Box, out []*Box) []*Box {
	type frame struct {
		b          *Box
		absIn, fix bool // a box on the way down contains absolute or fixed boxes
	}
	stack := []frame{{root, inlineIsContainingBlock(root, false), inlineIsContainingBlock(root, true)}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range f.b.Children {
			if ch.Style.Display == DisplayNone {
				continue
			}
			if ch.OutOfFlow && ch.Style.Float == FloatNone {
				if ch.Style.Position == PositionFixed && !f.fix || ch.Style.Position != PositionFixed && !f.absIn {
					out = append(out, ch)
				}
				continue
			}
			stack = append(stack, frame{ch, f.absIn || inlineIsContainingBlock(ch, false), f.fix || inlineIsContainingBlock(ch, true)})
		}
	}
	return out
}

// clampWords splits a line-clamp value at white space outside quoted strings,
// so an ellipsis string may contain spaces.
func clampWords(out []string, s string) []string {
	start := -1
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
			continue
		case c == '"' || c == '\'':
			quote = c
		case c == ' ' || c == '\t' || c == '\n':
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// phantomLine tells whether a line box is only a zero-height shell around
// empty inline boxes with no edges: nothing of it shows, so it is no line for
// line-clamp to count.
func phantomLine(ln *Fragment) bool {
	if ln.H > 0 {
		return false
	}
	stack := []*Fragment{ln}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, ch := range f.Children {
			if ch.Kind != FragInline || ch.W != 0 {
				return false
			}
			stack = append(stack, ch)
		}
	}
	return true
}

// collapseMargins is the margin two adjoining margins make: the larger of the
// positive ones plus the most negative (CSS 2.2 section 8.3.1).
func collapseMargins(a, b float64) float64 {
	return math.Max(a, math.Max(b, 0)) + math.Min(a, math.Min(b, 0))
}

// leafMargin is the bottom margin a block-level box closes with below its
// clamp point. A box with no height of its own has its margins collapsed
// into the position it already sits at (CSS 2.2 section 8.3.1).
func leafMargin(ch *Fragment, w float64) float64 {
	if ch.H <= 0 {
		return 0
	}
	return resolveEdges(ch.Box.Style, w).mb
}
