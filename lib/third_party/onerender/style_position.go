package onerender

import "github.com/stubbedev/lys/lib/third_party/onehtml"

// ScrollbarWidth is the computed scrollbar-width (CSS Scrollbars 1 section
// 2.1).
type ScrollbarWidth uint8

// The scrollbar-width values. The zero value is auto.
const (
	// ScrollbarWidthAuto is the platform's regular bar.
	ScrollbarWidthAuto ScrollbarWidth = iota
	// ScrollbarWidthThin is the thinner bar.
	ScrollbarWidthThin
	// ScrollbarWidthNone shows no bar; the box still scrolls.
	ScrollbarWidthNone
)

// ScrollbarGutter is the computed scrollbar-gutter (CSS Overflow 4 section
// 3): bit 0 is stable, bit 1 is both-edges.
type ScrollbarGutter uint8

// The scrollbar-gutter bits.
const (
	// ScrollbarGutterStable reserves the bar's room even when no bar shows.
	ScrollbarGutterStable ScrollbarGutter = 1 << iota
	// ScrollbarGutterBothEdges mirrors the reserved room on the other side.
	ScrollbarGutterBothEdges
)

// parseComputedPosition reads the properties of positioning, overflow and
// scrolling that parseComputed leaves to this file.
func parseComputedPosition(st *Style, get func(string) string) {
	// Overflow pairing (CSS Overflow 3 section 3.1): a visible axis beside a
	// scrollable one computes to auto, and clip beside anything but visible
	// or clip computes to hidden.
	x, y := st.OverflowX, st.OverflowY
	scrollish := func(o Overflow) bool { return o != OverflowVisible && o != OverflowClip }
	if scrollish(x) || scrollish(y) {
		if x == OverflowVisible {
			x = OverflowAuto
		}
		if y == OverflowVisible {
			y = OverflowAuto
		}
		if x == OverflowClip {
			x = OverflowHidden
		}
		if y == OverflowClip {
			y = OverflowHidden
		}
	}
	st.OverflowX, st.OverflowY = x, y

	switch get("scrollbar-width") {
	case "thin":
		st.ScrollbarWidth = ScrollbarWidthThin
	case "none":
		st.ScrollbarWidth = ScrollbarWidthNone
	}
	for _, w := range splitWords(get("scrollbar-gutter")) {
		switch w {
		case "stable":
			st.ScrollbarGutter |= ScrollbarGutterStable
		case "both-edges":
			st.ScrollbarGutter |= ScrollbarGutterBothEdges
		}
	}
	st.ContainsFixed = makesFixedContainingBlock(st, get)
	st.BackdropRoot = willChangeBackdropRoot(get)
	st.WillChangeFixed = willChangeFixed(get)
	for _, w := range splitWords(get("will-change")) {
		switch w {
		case "position":
			st.WillChangePos = true
			st.WillChangeContain = true
		case "z-index":
			st.WillChangeZ = true
		case "contain", "isolation", "transform", "translate", "rotate", "scale",
			"perspective", "-webkit-perspective", "transform-style", "offset-path", "view-transition-name":
			// Naming a property that would make a stacking context if set
			// makes one (CSS Will Change 1 section 3); like containment, a
			// non-atomic inline box takes no part.
			st.WillChangeContain = true
		}
	}
}

// makesFixedContainingBlock reports whether the style makes the box the
// containing block of its fixed and absolutely positioned descendants
// without being positioned (CSS Transforms 1 section 2, Filter Effects 1
// section 5, CSS Containment 2 sections 3.2 and 3.3, will-change).
func makesFixedContainingBlock(st *Style, get func(string) string) bool {
	if st.Transform != "" {
		return true
	}
	for _, p := range []string{"translate", "rotate", "scale", "perspective", "filter", "backdrop-filter"} {
		if v := get(p); v != "" && v != "none" {
			return true
		}
	}
	for _, w := range splitWords(get("will-change")) {
		switch w {
		case "filter", "backdrop-filter":
			return true
		}
	}
	// container-type applies no layout containment (CSS Containment 3 section
	// 3), so a query container is not a containing block for descendants.
	return false
}

// willChangeFixed reports whether will-change names a property that would make
// the box a containing block for fixed and absolute descendants. A non-atomic
// inline box cannot be transformed or contain, so it ignores these (CSS
// Will Change 1 section 3; CSS Transforms 1 section 2).
func willChangeFixed(get func(string) string) bool {
	for _, w := range splitWords(get("will-change")) {
		switch w {
		case "transform", "translate", "rotate", "scale", "perspective", "-webkit-perspective",
			"transform-style", "offset-path", "contain":
			return true
		}
	}
	return false
}

// willChangeBackdropRoot reports whether will-change names a property that
// would form a backdrop root were it set (Filter Effects 2 section 3.1).
func willChangeBackdropRoot(get func(string) string) bool {
	for _, w := range splitWords(get("will-change")) {
		switch w {
		case "opacity", "filter", "backdrop-filter", "mask", "mask-image", "mask-border", "clip-path", "mix-blend-mode":
			return true
		}
	}
	return false
}

// splitWords splits a computed value at spaces and commas into lower-case
// words.
func splitWords(s string) []string {
	var out []string
	start := -1
	for i := 0; i <= len(s); i++ {
		if i == len(s) || s[i] == ' ' || s[i] == ',' || s[i] == '\t' {
			if start >= 0 {
				out = append(out, asciiLower(s[start:i]))
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return out
}

// isFixedContainingBlock reports whether a box is the containing block of
// fixed-position descendants other than the viewport.
func isFixedContainingBlock(st *Style) bool {
	return st.ContainsFixed || st.WillChangeFixed || st.Transform != "" || st.Contain&(ContainLayout|ContainPaint) != 0
}

// inlineIsContainingBlock reports whether an inline box is the containing
// block of its absolutely positioned (or, when fixed is set, fixed)
// descendants. A non-atomic inline box ignores layout and paint containment
// (CSS Containment 2 sections 3.2 and 3.3), so only positioning and the
// other properties that contain fixed boxes count for it.
func inlineIsContainingBlock(b *Box, fixed bool) bool {
	st := b.Style
	if b.Kind != BoxInline {
		if fixed {
			return isFixedContainingBlock(st)
		}
		return isAbsContainingBlock(st)
	}
	other := st.ContainsFixed || st.Transform != ""
	return other || !fixed && (st.Position != PositionStatic || st.WillChangePos)
}

// fixOriginalDisplay records whether an out-of-flow box was written as an
// inline-level box before its display computed to block: its static position
// is then where an inline box would have gone (CSS 2.2 section 9.7 computes
// display after the box is taken out of the flow; browsers place the static
// position by the specified display, observed in browsers).
func fixOriginalDisplay(st *Style, cs *onehtml.ComputedStyle) {
	if !(st.Position == PositionAbsolute || st.Position == PositionFixed || st.Float != FloatNone) || st.Display.IsInlineLevel() {
		return
	}
	src, ok := cs.Source("display")
	if !ok {
		return
	}
	if src.Initial {
		// The cascade reports an undeclared display of such a box as the
		// blockified value, so the initial inline is recorded here.
		st.OriginalInline = true
		return
	}
	if src.Inherited {
		return
	}
	var d Display = parseDisplay(asciiLower(trimSpace(cs.SpecifiedDisplay())))
	st.OriginalInline = d.IsInlineLevel()
}
