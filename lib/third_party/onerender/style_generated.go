package onerender

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// ObjectFit is the computed object-fit (CSS Images 3 section 5.5).
type ObjectFit uint8

// The object-fit values.
const (
	// ObjectFitFill stretches the content to the content box.
	ObjectFitFill ObjectFit = iota
	// ObjectFitContain scales the content to fit inside, keeping its ratio.
	ObjectFitContain
	// ObjectFitCover scales the content to cover the box, keeping its ratio.
	ObjectFitCover
	// ObjectFitNone draws the content at its natural size.
	ObjectFitNone
	// ObjectFitScaleDown is the smaller of none and contain.
	ObjectFitScaleDown
)

// parseGeneratedStyle reads the properties of generated content, counters,
// lists and replaced-content fitting from the cascade's computed values.
func parseGeneratedStyle(st *Style, cs *onehtml.ComputedStyle, get func(string) string) {
	st.Quotes = get("quotes")
	st.CounterReset = get("counter-reset")
	st.CounterResetUA = false
	if src, ok := cs.Source("counter-reset"); ok && !src.Initial && !src.Inherited && src.Origin == onehtml.OriginUserAgent {
		st.CounterResetUA = true
	}
	st.CounterIncrement = get("counter-increment")
	st.CounterSet = get("counter-set")
	if v := get("list-style-image"); v != "none" {
		st.ListStyleImage = v
	}
	st.ColorScheme = get("color-scheme")
	st.FrameSizing = get("frame-sizing")
	st.ImageOrientationNone = get("image-orientation") == "none"
	st.ObjectFit = ObjectFit(enumIndex(get("object-fit"), "fill", "contain", "cover", "none", "scale-down"))
	var opBuf [6]string
	if op := appendSpaces(opBuf[:0], get("object-position")); len(op) > 0 {
		fu := unitCtx{fs: st.FontSize, rootFs: 16}
		for i := 0; i < 2; i++ {
			// A pair of keywords may come in either order; the normal
			// two-token forms are x then y.
			if i < len(op) {
				st.ObjectPosition[i] = originLength(pxify(op[i], fu, false), i)
			}
		}
		if len(op) == 1 {
			st.ObjectPosition[1] = PercentLength(50)
		}
		if len(op) >= 2 && (op[0] == "top" || op[0] == "bottom") && (op[1] == "left" || op[1] == "right" || op[1] == "center") {
			st.ObjectPosition[0], st.ObjectPosition[1] = st.ObjectPosition[1], st.ObjectPosition[0]
		}
	}
}
