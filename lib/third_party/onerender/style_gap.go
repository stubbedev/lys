package onerender

import (
	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// CSS Gap Decorations 1: the column-rule-* and row-rule-* properties, their
// shorthands and the rule-break, rule-inset, rule-visibility-items and
// rule-overlap properties. The cascade computes them; this file reads its
// typed lists into the form the painter uses.

// Gap decoration axes: columns first, as the grid axes.
const (
	gapCol = 0
	gapRow = 1
)

// Break behaviours (rule-break) and item visibility (rule-visibility-items).
const (
	gapBreakNormal uint8 = iota
	gapBreakNone
	gapBreakIntersection
)

const (
	gapVisNormal uint8 = iota
	gapVisAll
	gapVisAround
	gapVisBetween
)

// maxGapList bounds how many values a repeat() may expand to; a longer
// expansion is cut there.
const maxGapList = 4096

// gapList is a list of values assigned to a container's gaps (CSS Gap
// Decorations 1 section 4.6): values before an auto repeater, the repeated
// values, and values after it. A list without an auto repeater keeps all its
// values in lead and cycles through them.
type gapList[T any] struct {
	lead, rep, trail []T
	auto             bool
}

// at returns the value for gap i of n gaps, or def when the list is empty.
func (l *gapList[T]) at(i, n int, def T) T {
	if !l.auto {
		if len(l.lead) == 0 {
			return def
		}
		return l.lead[i%len(l.lead)]
	}
	if i < len(l.lead) {
		return l.lead[i]
	}
	t := n - len(l.trail)
	if t < len(l.lead) {
		t = len(l.lead)
	}
	if i >= t {
		if k := i - t; k < len(l.trail) {
			return l.trail[k]
		}
		return def
	}
	if len(l.rep) == 0 {
		return def
	}
	return l.rep[(i-len(l.lead))%len(l.rep)]
}

// gapInset is one rule-inset value: a length or percentage of the crossing
// gap width, or overlap-join.
type gapInset struct {
	l    Length
	join bool
}

// Indexes into gapAxis.inset.
const (
	insetCapStart = iota
	insetCapEnd
	insetJunctionStart
	insetJunctionEnd
)

// gapAxis is the decoration of the gaps of one axis.
type gapAxis struct {
	width     gapList[float64]
	style     gapList[BorderStyle]
	color     gapList[Color]
	brk       uint8
	vis       uint8
	inset     [4]gapInset
	curColor  Color
	hasInsets bool
}

// gapStyle is the computed gap decoration of a grid, flex or multi-column
// container. A nil pointer on a Style means the container sets none of the
// properties.
type gapStyle struct {
	axis          [2]gapAxis
	columnOverRow bool
}

// widthAt, styleAt and colorAt give the width, style and colour of gap i of n.
func (a *gapAxis) widthAt(i, n int) float64 { return a.width.at(i, n, 3) }
func (a *gapAxis) styleAt(i, n int) BorderStyle {
	return a.style.at(i, n, BorderNone)
}
func (a *gapAxis) colorAt(i, n int) Color { return a.color.at(i, n, a.curColor) }

// visible reports whether any gap of the axis can paint: some style is not
// none or hidden and some width is positive.
func (a *gapAxis) visible() bool {
	any := func(l *gapList[BorderStyle]) bool {
		for _, s := range l.lead {
			if s != BorderNone && s != BorderHidden {
				return true
			}
		}
		for _, s := range l.rep {
			if s != BorderNone && s != BorderHidden {
				return true
			}
		}
		for _, s := range l.trail {
			if s != BorderNone && s != BorderHidden {
				return true
			}
		}
		return false
	}
	return any(&a.style)
}

func gapListEqual[T comparable](a, b *gapList[T]) bool {
	eq := func(x, y []T) bool {
		if len(x) != len(y) {
			return false
		}
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	}
	return a.auto == b.auto && eq(a.lead, b.lead) && eq(a.rep, b.rep) && eq(a.trail, b.trail)
}

// gapStyleEqual compares two gap decorations by value.
func gapStyleEqual(a, b *gapStyle) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.columnOverRow != b.columnOverRow {
		return false
	}
	for i := range a.axis {
		x, y := &a.axis[i], &b.axis[i]
		if x.brk != y.brk || x.vis != y.vis || x.inset != y.inset || x.curColor != y.curColor ||
			!gapListEqual(&x.width, &y.width) || !gapListEqual(&x.style, &y.style) || !gapListEqual(&x.color, &y.color) {
			return false
		}
	}
	return true
}

// gapListOf turns a computed rule list into the lead, repeater and trail
// parts the painter indexes; conv converts one value. Integer repeaters are
// expanded in place, bounded by maxGapList.
func gapListOf[S, T any](l onehtml.GapList[S], conv func(S) T) gapList[T] {
	var out gapList[T]
	cur := &out.lead
	for _, it := range l {
		if it.Auto {
			if out.auto {
				break
			}
			out.auto = true
			for _, v := range it.Values {
				out.rep = append(out.rep, conv(v))
			}
			cur = &out.trail
			continue
		}
		count := 1
		if it.Repeat {
			count = it.Count
		}
		for k := 0; k < count && len(*cur) < maxGapList; k++ {
			for _, v := range it.Values {
				*cur = append(*cur, conv(v))
			}
		}
	}
	return out
}

// gapInsetOf converts a computed rule inset.
func gapInsetOf(g onehtml.GapInset) gapInset {
	if g.Join {
		return gapInset{join: true}
	}
	if g.Percent != 0 {
		return gapInset{l: Length{Kind: LengthCalc, Px: g.Px, Pct: g.Percent}}
	}
	return gapInset{l: PxLength(g.Px)}
}

// fixGapDecorations reads the gap decoration properties of the element into
// its style (CSS Gap Decorations 1). The style keeps no decoration when no
// rule of either axis can paint.
func fixGapDecorations(st *Style, cs *onehtml.ComputedStyle, dpr float64) {
	st.gap = nil
	if cs == nil {
		return
	}
	g := &gapStyle{}
	any := false
	for a, ax := range [2]onehtml.GapAxis{onehtml.GapColumn, onehtml.GapRow} {
		ga := &g.axis[a]
		ga.style = gapListOf(cs.GapRuleStyles(ax), func(s string) BorderStyle {
			st, _ := gapLineStyle(s)
			return st
		})
		if !ga.visible() {
			// no rule of this axis can paint, so nothing else of it matters
			ga.style = gapList[BorderStyle]{}
			continue
		}
		any = true
		ga.width = gapListOf(cs.GapRuleWidths(ax), func(w float64) float64 { return snapBorder(w, dpr) })
		ga.curColor = st.Color
		ga.color = gapListOf(cs.GapRuleColors(ax), func(c css.Color) Color {
			col, _ := cssColor(c.String(), st.Color)
			return col
		})
		pre := [2]string{"column-rule-", "row-rule-"}[a]
		switch cs.Get(pre + "break") {
		case "none":
			ga.brk = gapBreakNone
		case "intersection":
			ga.brk = gapBreakIntersection
		}
		switch cs.Get(pre + "visibility-items") {
		case "all":
			ga.vis = gapVisAll
		case "around":
			ga.vis = gapVisAround
		case "between":
			ga.vis = gapVisBetween
		}
		in := cs.GapRuleInsets(ax)
		ga.inset = [4]gapInset{gapInsetOf(in.CapStart), gapInsetOf(in.CapEnd), gapInsetOf(in.JunctionStart), gapInsetOf(in.JunctionEnd)}
		for _, i := range ga.inset {
			if i.join || i.l.Kind != LengthPx || i.l.Px != 0 {
				ga.hasInsets = true
			}
		}
	}
	if !any {
		return
	}
	g.columnOverRow = cs.Get("rule-overlap") == "column-over-row"
	st.gap = g
}

// gapLineStyle reads a line style keyword.
func gapLineStyle(s string) (BorderStyle, bool) {
	switch asciiLower(s) {
	case "none":
		return BorderNone, true
	case "hidden":
		return BorderHidden, true
	case "solid":
		return BorderSolid, true
	case "dotted":
		return BorderDotted, true
	case "dashed":
		return BorderDashed, true
	case "double":
		return BorderDouble, true
	case "groove":
		return BorderGroove, true
	case "ridge":
		return BorderRidge, true
	case "inset":
		return BorderInset, true
	case "outset":
		return BorderOutset, true
	}
	return BorderNone, false
}
