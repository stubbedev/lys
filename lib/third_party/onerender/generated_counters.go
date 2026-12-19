package onerender

import "strconv"

// Counter styles (CSS Counter Styles 3): the predefined styles list markers
// and counter() use. Most are defined by @counter-style rules in
// generated_predefined.go; the bullets and disclosure marks are written
// here.

type additiveTerm struct {
	w int
	s string
}

// symbolStyleText is what counter() writes for the bullet styles; markers in
// these styles are drawn as shapes by the painter.
func isSymbolStyle(name string) bool {
	switch name {
	case "disc", "circle", "square", "disclosure-open", "disclosure-closed":
		return true
	}
	return false
}

// counterValueText writes a counter value in a predefined style, falling back
// to decimal outside the style's range or for unknown styles (CSS Counter
// Styles 3 section 2: fallback). ok is false for the style none. Styles the
// document defines with @counter-style go through [counterStyleSet.text].
func counterValueText(n int, style string) (text string, ok bool) {
	return counterValueTextFor(n, style, orientHoriz)
}

// orient is the direction and writing mode of the element a counter is
// written for. The disclosure styles' triangles point along it.
type orient uint8

const (
	orientHoriz orient = 0
	orientRTL   orient = 1
	orientVLR   orient = 2 // vertical-lr
	orientVRL   orient = 4 // vertical-rl
)

// orientOf reads the orientation off a computed style.
func orientOf(st *Style) orient {
	var o orient
	if st == nil {
		return o
	}
	if st.Direction == DirectionRTL {
		o |= orientRTL
	}
	switch st.WritingMode {
	case WritingModeVerticalLr:
		o |= orientVLR
	case WritingModeVerticalRl:
		o |= orientVRL
	}
	return o
}

// counterValueTextFor is counterValueText for an element with orientation o.
func counterValueTextFor(n int, style string, o orient) (text string, ok bool) {
	style = asciiLower(style)
	if style == "none" {
		return "", false
	}
	if t, ok := symbolRepr(n, style, o); ok && isSymbolStyle(style) {
		return t, true
	}
	if b := builtinCounterStyles(); b.lookup(style) != nil {
		return b.textDepth(n, style, 0, o)
	}
	return decimalText(n), true
}

// symbolRepr writes n in the bullet styles, and in decimal, which a style
// extending a cycle or an unknown name ends in. ok is false for any other
// style.
func symbolRepr(n int, style string, o orient) (text string, ok bool) {
	switch style {
	case "disc":
		return "\u2022", true
	case "circle":
		return "\u25E6", true
	case "square":
		return "\u25AA", true
	case "disclosure-open":
		// Open points along the block direction: down in horizontal text,
		// across to where the next line goes in vertical text.
		switch {
		case o&orientVLR != 0:
			return "\u25B8", true
		case o&orientVRL != 0:
			return "\u25C2", true
		}
		return "\u25BE", true
	case "disclosure-closed":
		// Closed points along the inline direction.
		vertical := o&(orientVLR|orientVRL) != 0
		switch {
		case vertical && o&orientRTL != 0:
			return "\u25B4", true
		case vertical:
			return "\u25BE", true
		case o&orientRTL != 0:
			return "\u25C2", true
		}
		return "\u25B8", true
	case "decimal":
		return decimalText(n), true
	}
	return "", false
}

func decimalText(n int) string { return strconv.Itoa(n) }

// markerSuffix is what follows the counter in a list marker of a style that
// sets no suffix of its own.
func markerSuffix(style string) string {
	if isSymbolStyle(style) {
		// Bullets and disclosure triangles are followed by one space (CSS
		// Counter Styles 3 section 6.3).
		return " "
	}
	return ". "
}
