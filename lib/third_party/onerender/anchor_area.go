package onerender

// position-area (CSS Anchor Positioning 1 section 3.1).

// Axes a position-area keyword can name.
const (
	areaAxisAmb   uint8 = iota // not named: center, span-all, start, end
	areaAxisX                  // the horizontal axis
	areaAxisY                  // the vertical axis
	areaAxisBlock              // the block axis of the writing mode
	areaAxisInline
)

// Which tracks of its axis a keyword selects.
const (
	areaCenter uint8 = iota
	areaAll
	areaStart
	areaEnd
	areaSpanStart
	areaSpanEnd
)

// areaKw is one keyword of a position-area.
type areaKw struct {
	axis uint8
	rel  uint8
	// phys is set for left, right, top and bottom: start is the low side
	// whatever the writing mode.
	phys bool
	// self makes the writing mode the box's own instead of its containing
	// block's.
	self bool
}

// areaSpec is a computed position-area: none (set false) or a keyword for
// each axis.
type areaSpec struct {
	set bool
	k   [2]areaKw
}

// area keyword families: the grammar lets only keywords of one family share a
// value, and center and span-all go with any.
const (
	famAny uint8 = iota
	famPhys
	famLogical
	famStart
)

func parseAreaKw(w string) (kw areaKw, fam uint8, ok bool) {
	span := false
	if len(w) > 5 && w[:5] == "span-" {
		span, w = true, w[5:]
	}
	if w == "all" {
		if !span {
			return kw, 0, false
		}
		return areaKw{rel: areaAll}, famAny, true
	}
	if w == "center" {
		if span {
			return kw, 0, false
		}
		return areaKw{rel: areaCenter}, famAny, true
	}
	if len(w) > 5 && w[:5] == "self-" {
		kw.self, w = true, w[5:]
	}
	rel := func(start bool) uint8 {
		switch {
		case span && start:
			return areaSpanStart
		case span:
			return areaSpanEnd
		case start:
			return areaStart
		}
		return areaEnd
	}
	switch w {
	case "left", "right", "top", "bottom":
		if kw.self {
			return kw, 0, false
		}
		kw.phys, fam = true, famPhys
		kw.axis = areaAxisX
		if w == "top" || w == "bottom" {
			kw.axis = areaAxisY
		}
		kw.rel = rel(w == "left" || w == "top")
	case "x-start", "x-end", "y-start", "y-end":
		fam = famPhys
		kw.axis = areaAxisX
		if w[0] == 'y' {
			kw.axis = areaAxisY
		}
		kw.rel = rel(w[2:] == "start")
	case "block-start", "block-end":
		fam, kw.axis, kw.rel = famLogical, areaAxisBlock, rel(w == "block-start")
	case "inline-start", "inline-end":
		fam, kw.axis, kw.rel = famLogical, areaAxisInline, rel(w == "inline-start")
	case "start", "end":
		fam, kw.axis, kw.rel = famStart, areaAxisAmb, rel(w == "start")
	default:
		return kw, 0, false
	}
	return kw, fam, true
}

// parsePositionArea reads a position-area value; none and anything invalid
// give the zero value.
func parsePositionArea(v string) areaSpec {
	words := splitTokens(asciiLower(trimSpace(v)))
	if len(words) == 0 || len(words) > 2 {
		return areaSpec{}
	}
	var kws [2]areaKw
	var fams [2]uint8
	for i, w := range words {
		k, f, ok := parseAreaKw(w)
		if !ok {
			return areaSpec{}
		}
		kws[i], fams[i] = k, f
	}
	if len(words) == 1 {
		k := kws[0]
		switch {
		case k.axis != areaAxisAmb:
			// An unambiguous keyword stands for itself and span-all.
			kws[1] = areaKw{rel: areaAll, self: k.self}
		default:
			kws[1] = k
			fams[1] = fams[0]
		}
	} else {
		if fams[0] != famAny && fams[1] != famAny && (fams[0] != fams[1] || kws[0].self != kws[1].self) {
			return areaSpec{}
		}
		if fams[0] == famPhys && fams[1] == famPhys && kws[0].axis == kws[1].axis {
			return areaSpec{}
		}
		if fams[0] == famLogical && fams[1] == famLogical && kws[0].axis == kws[1].axis {
			return areaSpec{}
		}
	}
	// Give each ambiguous keyword the axis the other one leaves.
	other := func(a uint8) uint8 {
		switch a {
		case areaAxisX:
			return areaAxisY
		case areaAxisY:
			return areaAxisX
		case areaAxisBlock:
			return areaAxisInline
		}
		return areaAxisBlock
	}
	a0, a1 := kws[0].axis, kws[1].axis
	switch {
	case a0 == areaAxisAmb && a1 == areaAxisAmb:
		kws[0].axis, kws[1].axis = areaAxisBlock, areaAxisInline
	case a0 == areaAxisAmb:
		kws[0].axis = other(a1)
	case a1 == areaAxisAmb:
		kws[1].axis = other(a0)
	}
	// A keyword paired with a self- keyword reads the box's own mode.
	if kws[0].self != kws[1].self && (kws[0].rel == areaCenter || kws[0].rel == areaAll) {
		kws[0].self = kws[1].self
	}
	if kws[0].self != kws[1].self && (kws[1].rel == areaCenter || kws[1].rel == areaAll) {
		kws[1].self = kws[0].self
	}
	// A physical keyword beside a logical axis keyword is not in the grammar,
	// but the axes it gave are all that is left to check: both must differ.
	if (kws[0].axis == areaAxisX || kws[0].axis == areaAxisY) != (kws[1].axis == areaAxisX || kws[1].axis == areaAxisY) {
		// A center or span-all next to a physical keyword got a logical
		// axis; make it physical.
		for i := range kws {
			if kws[i].axis == areaAxisBlock || kws[i].axis == areaAxisInline {
				kws[i].axis = other(kws[1-i].axis)
			}
		}
	}
	return areaSpec{set: true, k: kws}
}

// blockLow reports whether blocks start at the top or left side.
func blockLow(m WritingMode) bool {
	s, _ := blockEdges(m)
	return s == EdgeTop || s == EdgeLeft
}

// inlineLow reports whether lines start at the top or left side.
func inlineLow(m WritingMode, d Direction) bool {
	s, _ := inlineEdges(m)
	low := s == EdgeTop || s == EdgeLeft
	if d == DirectionRTL {
		low = !low
	}
	return low
}

// axisLow reports whether the start of the physical axis (x when isX) is its
// low (left or top) side in a writing mode.
func axisLow(m WritingMode, d Direction, isX bool) bool {
	if isX == m.Vertical() {
		return blockLow(m)
	}
	return inlineLow(m, d)
}

// areaTracks is the rows and columns a position-area selects as the grid
// lines they run between: columns x0..x1 and rows y0..y1, each 0..3.
type areaTracks struct{ x0, x1, y0, y1 int }

// tracks resolves the keywords against the writing modes of the containing
// block and of the box.
func (a areaSpec) tracks(cbMode WritingMode, cbDir Direction, own WritingMode, ownDir Direction, fr WritingMode) areaTracks {
	t := areaTracks{0, 3, 0, 3}
	for _, k := range a.k {
		m, d := cbMode, cbDir
		if k.self {
			m, d = own, ownDir
		}
		var isX bool
		switch k.axis {
		case areaAxisX:
			isX = true
		case areaAxisY:
		case areaAxisBlock:
			isX = m.Vertical()
		default:
			isX = !m.Vertical()
		}
		low := true
		switch {
		case fr.Vertical() && (k.axis == areaAxisX || k.axis == areaAxisY):
			// A physical axis in a vertical frame: the frame's axes are the
			// physical ones swapped, and the start side of the keyword is the
			// left or top edge, which the frame names differently.
			start := EdgeTop
			if isX {
				start = EdgeLeft
			}
			fe := frameEdge(fr, start)
			isX = fe == EdgeLeft || fe == EdgeRight
			if k.phys {
				low = fe == EdgeTop || fe == EdgeLeft
			} else {
				low = axisLow(m, d, isX)
			}
		case !k.phys:
			low = axisLow(m, d, isX)
		}
		lo, hi := 0, 3
		switch k.rel {
		case areaCenter:
			lo, hi = 1, 2
		case areaStart:
			lo, hi = pick(low, 0, 2), pick(low, 1, 3)
		case areaEnd:
			lo, hi = pick(low, 2, 0), pick(low, 3, 1)
		case areaSpanStart:
			lo, hi = pick(low, 0, 1), pick(low, 2, 3)
		case areaSpanEnd:
			lo, hi = pick(low, 1, 0), pick(low, 3, 2)
		}
		if isX {
			t.x0, t.x1 = lo, hi
		} else {
			t.y0, t.y1 = lo, hi
		}
	}
	return t
}

func pick(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}
