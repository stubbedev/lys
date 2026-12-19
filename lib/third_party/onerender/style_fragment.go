package onerender

import (
	"strconv"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// BreakValue is a computed break-before, break-after or break-inside value
// (CSS Fragmentation 3 section 3).
type BreakValue uint8

// The break values. The zero value is auto.
const (
	// BreakAuto allows a break but does not force one.
	BreakAuto BreakValue = iota
	// BreakAvoid avoids a break in any kind of fragmentation context.
	BreakAvoid
	// BreakAvoidPage and BreakAvoidColumn avoid a break only between pages
	// or only between columns.
	BreakAvoidPage
	BreakAvoidColumn
	// BreakAlways forces a break in whatever context the box is in (the
	// legacy page-break value, kept as written by break-before: always).
	BreakAlways
	// BreakPage and BreakColumn force a break to the next page or column.
	BreakPage
	BreakColumn
	// BreakLeft, BreakRight, BreakRecto and BreakVerso force a break to the
	// next page of that side.
	BreakLeft
	BreakRight
	BreakRecto
	BreakVerso
)

// breakFromText reads a break-before or break-after keyword.
func breakFromText(s string) BreakValue {
	switch s {
	case "avoid":
		return BreakAvoid
	case "avoid-page":
		return BreakAvoidPage
	case "avoid-column":
		return BreakAvoidColumn
	case "always":
		return BreakAlways
	case "page":
		return BreakPage
	case "column":
		return BreakColumn
	case "left":
		return BreakLeft
	case "right":
		return BreakRight
	case "recto":
		return BreakRecto
	case "verso":
		return BreakVerso
	}
	return BreakAuto
}

// legacyBreak reads a page-break-before or page-break-after keyword (CSS
// Fragmentation 3 section 3.4: always means page).
func legacyBreak(s string) BreakValue {
	switch s {
	case "always":
		return BreakPage
	case "avoid":
		return BreakAvoid
	case "left":
		return BreakLeft
	case "right":
		return BreakRight
	}
	return BreakAuto
}

// ColumnFill is the computed column-fill.
type ColumnFill uint8

// The column-fill values.
const (
	// ColumnFillBalance spreads the content evenly over the columns.
	ColumnFillBalance ColumnFill = iota
	// ColumnFillAuto fills each column to the container's height in turn.
	ColumnFillAuto
)

// ColumnWrap is the computed column-wrap (CSS Multi-column 2).
type ColumnWrap uint8

// The column-wrap values.
const (
	// ColumnWrapAuto wraps only where the pages say so: columns stay in one
	// row in continuous media.
	ColumnWrapAuto ColumnWrap = iota
	// ColumnWrapNowrap keeps every column in one row, overflowing sideways.
	ColumnWrapNowrap
	// ColumnWrapWrap starts a new row of columns when the row is full.
	ColumnWrapWrap
)

// parseFragmentStyle reads the properties of multi-column layout and
// fragmentation from the cascade's computed values.
func parseFragmentStyle(st *Style, cs *onehtml.ComputedStyle, get func(string) string) {
	fu := unitCtx{fs: st.FontSize, rootFs: 16}

	count, width := get("column-count"), get("column-width")
	if n, err := strconv.Atoi(count); err == nil && n > 0 {
		st.ColumnCount = n
	}
	if width != "" && width != "auto" {
		if l, ok := ParseLength(pxify(width, fu, false)); ok && l.Kind == LengthPx && l.Px >= 0 {
			st.ColumnWidth, st.ColumnWidthSet = l.Px, true
		}
	}
	if g := get("column-gap"); g != "normal" && g != "" {
		if l, ok := ParseLength(pxify(g, fu, false)); ok && l.IsLengthPercentage() {
			st.ColumnGap = l
		}
	}
	if h := get("column-height"); h != "" && h != "auto" {
		if l, ok := ParseLength(pxify(h, fu, false)); ok && l.Kind == LengthPx && l.Px >= 0 {
			st.ColumnHeight, st.ColumnHeightSet = l.Px, true
		}
	}
	switch get("column-wrap") {
	case "nowrap":
		st.ColumnWrap = ColumnWrapNowrap
	case "wrap":
		st.ColumnWrap = ColumnWrapWrap
	}
	if get("column-fill") == "auto" {
		st.ColumnFill = ColumnFillAuto
	}
	st.ColumnSpanAll = get("column-span") == "all"
	st.ColumnRuleWidth = pxOr(pxify(get("column-rule-width"), fu, false), 0)
	st.ColumnRuleStyle = BorderStyle(enumIndex(get("column-rule-style"), "none", "hidden", "solid", "dotted", "dashed", "double", "groove", "ridge", "inset", "outset"))
	st.ColumnRuleColor = parseColor(get("column-rule-color"))

	st.BreakBefore = breakFromText(get("break-before"))
	if st.BreakBefore == BreakAuto {
		st.BreakBefore = legacyBreak(get("page-break-before"))
	}
	st.BreakAfter = breakFromText(get("break-after"))
	if st.BreakAfter == BreakAuto {
		st.BreakAfter = legacyBreak(get("page-break-after"))
	}
	switch get("break-inside") {
	case "avoid":
		st.BreakInside = BreakAvoid
	case "avoid-page":
		st.BreakInside = BreakAvoidPage
	case "avoid-column":
		st.BreakInside = BreakAvoidColumn
	default:
		if get("page-break-inside") == "avoid" {
			st.BreakInside = BreakAvoid
		}
	}
	if n, err := strconv.Atoi(get("orphans")); err == nil && n > 0 {
		st.Orphans = n
	}
	if n, err := strconv.Atoi(get("widows")); err == nil && n > 0 {
		st.Widows = n
	}
	st.BoxDecorationClone = get("box-decoration-break") == "clone"
}

// isMulticol reports whether the style makes a multi-column container (CSS
// Multi-column 1 section 2: column-width or column-count other than auto;
// Multi-column 2 adds column-height).
func (s *Style) isMulticol() bool { return s.ColumnCount > 0 || s.ColumnWidthSet || s.ColumnHeightSet }
