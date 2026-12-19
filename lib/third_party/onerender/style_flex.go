package onerender

import "math"

// FlexDirection is the computed flex-direction.
type FlexDirection uint8

// The values of flex-direction.
const (
	FlexRow FlexDirection = iota
	FlexRowReverse
	FlexColumn
	FlexColumnReverse
)

// FlexWrap is the computed flex-wrap.
type FlexWrap uint8

// The values of flex-wrap.
const (
	FlexWrapNowrap FlexWrap = iota
	FlexWrapWrap
	FlexWrapWrapReverse
)

// AlignKind is a value of the box alignment properties (CSS Box Alignment 3
// section 4 and 5): justify-content, align-content, align-items, align-self
// and justify-self.
type AlignKind uint8

// The alignment keywords. AlignNormal is the initial value of every
// alignment property; for align-self and justify-self the initial value is
// AlignAuto.
const (
	AlignNormal AlignKind = iota
	AlignAuto
	AlignStretch
	AlignStart
	AlignEnd
	AlignFlexStart
	AlignFlexEnd
	AlignSelfStart
	AlignSelfEnd
	AlignCenter
	AlignLeft
	AlignRight
	AlignBaseline
	AlignLastBaseline
	AlignSpaceBetween
	AlignSpaceAround
	AlignSpaceEvenly
	// AlignFlowStart and AlignFlowEnd are the grid lanes keywords for the start
	// and end of the stacking direction, which fill-reverse flips (CSS Grid 3
	// section 6). Outside grid lanes they act as start and end.
	AlignFlowStart
	AlignFlowEnd
	// AlignAnchorCenter is anchor-center (CSS Anchor Positioning 1 section
	// 4.2): an absolutely positioned box with a default anchor centres on it.
	// Without one it behaves as center.
	AlignAnchorCenter
)

// Alignment is an alignment keyword with its overflow position.
type Alignment struct {
	Kind AlignKind
	// Safe and Unsafe record an explicit overflow position: a safe
	// alignment falls back to start alignment when the box overflows.
	Safe, Unsafe bool
	// FlexKw records that start or end was written flex-start or flex-end,
	// which a grid lanes container reads as the flow keywords.
	FlexKw bool
}

// FlexStyle holds the flex container and flex item properties.
type FlexStyle struct {
	Direction FlexDirection
	Wrap      FlexWrap
	// Grow and Shrink are flex-grow and flex-shrink; the initial shrink is 1,
	// which NewStyle sets (the zero FlexStyle shrinks nothing).
	Grow, Shrink float64
	// Basis is flex-basis: auto (the zero Length), a length-percentage, or
	// BasisContent.
	Basis        Length
	BasisContent bool
	Order        int
	// JustifyContent, AlignContent, AlignItems, AlignSelf and JustifySelf
	// are the alignment properties; the last two matter to boxes inside a
	// flex container.
	JustifyContent, AlignContent, AlignItems, AlignSelf, JustifySelf Alignment
	// RowGap and ColumnGap are the gutters; auto stands for normal, which is
	// zero in a flex container.
	RowGap, ColumnGap Length
}

func (s *Style) setFlexInitial() {
	s.Flex = FlexStyle{Shrink: 1, AlignSelf: Alignment{Kind: AlignAuto}, JustifySelf: Alignment{Kind: AlignAuto}}
}

// IsFlexContainer reports whether the display makes a flex container.
func (s *Style) IsFlexContainer() bool {
	return s.Display == DisplayFlex || s.Display == DisplayInlineFlex
}

func parseFlexComputed(st *Style, get func(string) string) {
	f := &st.Flex
	switch get("flex-direction") {
	case "row-reverse":
		f.Direction = FlexRowReverse
	case "column":
		f.Direction = FlexColumn
	case "column-reverse":
		f.Direction = FlexColumnReverse
	}
	switch get("flex-wrap") {
	case "wrap":
		f.Wrap = FlexWrapWrap
	case "wrap-reverse":
		f.Wrap = FlexWrapWrapReverse
	}
	f.Grow = factorOr(get("flex-grow"), 0)
	f.Shrink = factorOr(get("flex-shrink"), 1)
	if bareNonZeroNumber(get("flex-basis")) {
		// A number with no unit is not a flex-basis (Flexbox 1 section 7.1.1 allows
		// only a unitless zero), so a flex shorthand that ends in one is invalid
		// as a whole and leaves every flex longhand at its initial value.
		f.Grow, f.Shrink = 0, 1
		orig := get
		get = func(p string) string {
			if p == "flex-basis" {
				return "auto"
			}
			return orig(p)
		}
	}
	// A negative factor is invalid (Flexbox 1 sections 7.2.1 and 7.2.2), which
	// leaves the initial value.
	if f.Grow < 0 {
		f.Grow = 0
	}
	if f.Shrink < 0 {
		f.Shrink = 1
	}
	// Absurd factors would overflow the sums of the algorithm.
	f.Grow, f.Shrink = math.Min(f.Grow, flexHuge), math.Min(f.Shrink, flexHuge)
	if b := get("flex-basis"); b == "content" {
		f.BasisContent = true
	} else {
		f.Basis = lengthOr(b, Length{})
		if f.Basis.Kind != LengthAuto && !f.Basis.IsLengthPercentage() && f.Basis.Kind != LengthMinContent && f.Basis.Kind != LengthMaxContent && f.Basis.Kind != LengthFitContent {
			f.Basis = Length{}
		}
		if negativeLength(f.Basis) {
			// A negative flex-basis is invalid (Flexbox 1 section 7.2.3).
			f.Basis = Length{}
		}
	}
	f.Order = int(numOr(get("order"), 0))
	f.JustifyContent = parseAlignment(get("justify-content"))
	f.AlignContent = parseAlignment(get("align-content"))
	f.AlignItems = parseAlignment(get("align-items"))
	f.AlignSelf = parseAlignment(get("align-self"))
	f.JustifySelf = parseAlignment(get("justify-self"))
	if st.Position != PositionAbsolute && st.Position != PositionFixed {
		f.AlignSelf, f.JustifySelf = demoteAnchorCenter(f.AlignSelf), demoteAnchorCenter(f.JustifySelf)
	}
	if f.AlignSelf.Kind == AlignNormal && asciiLower(trimSpace(get("align-self"))) != "normal" {
		// Only an explicit normal differs from auto: it stretches a flex item
		// whatever align-items says (CSS Box Alignment 3 section 6.2).
		f.AlignSelf.Kind = AlignAuto
	}
	if f.JustifySelf.Kind == AlignNormal {
		f.JustifySelf.Kind = AlignAuto
	}
	f.RowGap = parseGap(get("row-gap"))
	f.ColumnGap = parseGap(get("column-gap"))
}

// bareNonZeroNumber reports whether s is a plain number other than zero, a
// value no length-percentage accepts.
func bareNonZeroNumber(s string) bool {
	if s == "" || (s[len(s)-1] < '0' || s[len(s)-1] > '9') && s[len(s)-1] != '.' {
		return false
	}
	v, ok := parseNumberText(s)
	return ok && v != 0
}

func parseGap(s string) Length {
	l, ok := ParseLength(s)
	if !ok || !l.IsLengthPercentage() {
		return Length{}
	}
	return l
}

// factorOr reads a flex factor: a number, or calc(infinity), which Values 4
// section 10.9 makes the largest value the property accepts.
func factorOr(s string, def float64) float64 {
	if len(s) == 14 && asciiLower(s) == "calc(infinity)" {
		return math.Inf(1)
	}
	return numOr(s, def)
}

func numOr(s string, def float64) float64 {
	l, ok := ParseLength(s)
	if !ok || l.Kind != LengthPx {
		return def
	}
	return l.Px
}

// parseAlignment reads an alignment value as getComputedStyle serializes it:
// an optional overflow position, then a keyword (or "first baseline",
// "last baseline"). An unknown value is normal.
func parseAlignment(s string) Alignment {
	var a Alignment
	var wBuf [6]string
	words := appendSpaces(wBuf[:0], s)
	if len(words) == 0 {
		return a
	}
	i := 0
	switch words[0] {
	case "safe":
		a.Safe, i = true, 1
	case "unsafe":
		a.Unsafe, i = true, 1
	case "last":
		if len(words) > 1 && words[1] == "baseline" {
			a.Kind = AlignLastBaseline
		}
		return a
	case "first":
		if len(words) > 1 && words[1] == "baseline" {
			a.Kind = AlignBaseline
		}
		return a
	}
	if i >= len(words) {
		return Alignment{}
	}
	switch words[i] {
	case "normal":
		a.Kind = AlignNormal
	case "auto":
		a.Kind = AlignAuto
	case "stretch":
		a.Kind = AlignStretch
	case "start":
		a.Kind = AlignStart
	case "end":
		a.Kind = AlignEnd
	case "flex-start", "flow-start":
		// In a flex container flow-start and flow-end act as flex-start and
		// flex-end (CSS Box Alignment 3 section 5).
		a.Kind = AlignFlexStart
	case "flex-end", "flow-end":
		a.Kind = AlignFlexEnd
	case "self-start":
		a.Kind = AlignSelfStart
	case "self-end":
		a.Kind = AlignSelfEnd
	case "center":
		a.Kind = AlignCenter
	case "anchor-center":
		a.Kind = AlignAnchorCenter
	case "left":
		a.Kind = AlignLeft
	case "right":
		a.Kind = AlignRight
	case "baseline":
		a.Kind = AlignBaseline
	case "last-baseline":
		a.Kind = AlignLastBaseline
	case "space-between":
		a.Kind = AlignSpaceBetween
	case "space-around":
		a.Kind = AlignSpaceAround
	case "space-evenly":
		a.Kind = AlignSpaceEvenly
	}
	return a
}

// fixFlexBasis converts a flex-basis the cascade left in font-relative or
// viewport units to px.
func fixFlexBasis(st *Style, cs interface{ Get(string) string }, vw, vh float64) {
	b := cs.Get("flex-basis")
	if b == "" || b == "auto" || b == "content" || bareNonZeroNumber(b) {
		return
	}
	u := unitCtx{fs: st.FontSize, rootFs: 16, vw: vw, vh: vh}
	if l, ok := ParseLength(pxify(b, u, true)); ok && l.IsLengthPercentage() && !negativeLength(l) {
		st.Flex.Basis = l
	}
}

// justifySelfShift returns how far justify-self moves a block-level box
// that is narrower than its containing block (CSS Box Alignment 3 section
// 6.1, as browsers apply it to blocks): free is the room left on the line,
// dir the direction of the containing block. A box that does not fit stays
// at the start.
func justifySelfShift(st *Style, free float64, dir Direction) float64 {
	if free <= 0 {
		return 0
	}
	rtl := dir == DirectionRTL
	own := st.Direction == DirectionRTL
	// target is the offset from the left edge the keyword asks for; a block
	// already sits at the right in a right-to-left container.
	target, base := 0.0, 0.0
	if rtl {
		base = free
		target = free
	}
	switch st.Flex.JustifySelf.Kind {
	case AlignCenter:
		target = free / 2
	case AlignRight:
		target = free
	case AlignLeft:
		target = 0
	case AlignEnd, AlignFlexEnd:
		target = 0
		if !rtl {
			target = free
		}
	case AlignSelfEnd:
		target = 0
		if !own {
			target = free
		}
	case AlignStart, AlignFlexStart:
		target = 0
		if rtl {
			target = free
		}
	case AlignSelfStart:
		target = 0
		if own {
			target = free
		}
	}
	return target - base
}

// negativeLength reports whether l is a plain length or percentage below zero.
func negativeLength(l Length) bool {
	return l.Kind == LengthPx && l.Px < 0 || l.Kind == LengthPercent && l.Pct < 0
}
