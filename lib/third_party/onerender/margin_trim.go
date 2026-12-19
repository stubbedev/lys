package onerender

// MarginTrim is the computed margin-trim (CSS Box 4 section 3.3): the sides of
// a container at which the margins of the boxes inside it are discarded. The
// sides are flow-relative, in the container's writing mode. The zero value is
// none.
type MarginTrim uint8

// The margin-trim sides; they combine as flags.
const (
	// MarginTrimBlockStart discards the block-start margin of the first
	// in-flow box, and the margins that collapse with it.
	MarginTrimBlockStart MarginTrim = 1 << iota
	// MarginTrimBlockEnd discards the block-end margin of the last in-flow
	// box, and the margins that collapse with it.
	MarginTrimBlockEnd
	// MarginTrimInlineStart discards the inline-start margin of flex and grid
	// items that adjoin the container's inline-start edge.
	MarginTrimInlineStart
	// MarginTrimInlineEnd discards the inline-end margin of flex and grid
	// items that adjoin the container's inline-end edge.
	MarginTrimInlineEnd
)

// parseMarginTrim reads margin-trim: none | [ block || inline ] |
// [ block-start || block-end || inline-start || inline-end ]. An invalid value
// is none.
func parseMarginTrim(v string) MarginTrim {
	var buf [6]string
	f := appendSpaces(buf[:0], asciiLower(v))
	var m MarginTrim
	for _, w := range f {
		switch w {
		case "none":
		case "block":
			m |= MarginTrimBlockStart | MarginTrimBlockEnd
		case "inline":
			m |= MarginTrimInlineStart | MarginTrimInlineEnd
		case "block-start":
			m |= MarginTrimBlockStart
		case "block-end":
			m |= MarginTrimBlockEnd
		case "inline-start":
			m |= MarginTrimInlineStart
		case "inline-end":
			m |= MarginTrimInlineEnd
		default:
			return 0
		}
	}
	return m
}

// Physical edges as flags for the layout code.
const (
	sideTop uint8 = 1 << iota
	sideRight
	sideBottom
	sideLeft
)

// sides returns the physical edges a container with the given writing mode
// and direction trims.
func (m MarginTrim) sides(st *Style) uint8 {
	if m == 0 {
		return 0
	}
	bs, be := m&MarginTrimBlockStart != 0, m&MarginTrimBlockEnd != 0
	is, ie := m&MarginTrimInlineStart != 0, m&MarginTrimInlineEnd != 0
	if st.Direction == DirectionRTL {
		is, ie = ie, is
	}
	var t, r, b, l bool
	switch {
	case !st.WritingMode.Vertical():
		t, r, b, l = bs, ie, be, is
	case st.WritingMode == WritingModeVerticalRl:
		t, r, b, l = is, bs, ie, be
	default:
		t, r, b, l = is, be, ie, bs
	}
	var s uint8
	if t {
		s |= sideTop
	}
	if r {
		s |= sideRight
	}
	if b {
		s |= sideBottom
	}
	if l {
		s |= sideLeft
	}
	return s
}
