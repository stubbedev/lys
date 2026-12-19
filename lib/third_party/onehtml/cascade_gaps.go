package onehtml

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/style"
)

// Typed reads of the CSS Gap Decorations properties (the editor's draft, §3.3
// and §4): rule widths, styles and colours are lists with repeat() notations,
// so they do not fit one value. The string form of every one of these
// properties is still available through [ComputedStyle.Get]; the methods here
// give it the structure a painter needs.

// GapAxis names the direction of the gaps a rule property decorates: the
// column gaps (the properties whose names begin with "column-rule") or the row
// gaps ("row-rule").
type GapAxis uint8

const (
	// GapColumn selects column-rule-* properties: the gaps between columns.
	GapColumn GapAxis = iota
	// GapRow selects row-rule-* properties: the gaps between rows.
	GapRow
)

func (a GapAxis) prefix() string {
	if a == GapRow {
		return "row"
	}
	return "column"
}

// GapItem is one comma-separated item of a computed rule list: a single value
// (Repeat false, one entry in Values), an integer repeat(Count, Values...) or
// repeat(auto, Values...).
type GapItem[T any] struct {
	// Repeat is true for a repeat() notation.
	Repeat bool
	// Auto is true for repeat(auto, ...); Count is then 0.
	Auto bool
	// Count is the integer count of repeat(<integer>, ...), at least 1 and at
	// most 1048576 (a larger written count computes to that bound).
	Count int
	// Values holds the entries: one for a single value, one or more inside a
	// repeat().
	Values []T
}

// GapList is a computed rule list (column-rule-width, -style or -color, or the
// row forms): its items in order. A nil list means the property has no value on
// the element or the text could not be read.
type GapList[T any] []GapItem[T]

// Expand assigns the list to n gaps by the rule of the draft's "assigning gap
// decoration values to gaps" (§4.6): integer repeaters expand, a list without
// an auto repeater cycles to fill the gaps, and with one the items before it
// take the first gaps, the items after it the last ones, and the auto
// repeater's entries cycle through the gaps between. It returns n values, or
// nil when n is not positive or the list is empty. Gaps are counted after
// collapsing, in placement order; the caller owns that numbering.
func (l GapList[T]) Expand(n int) []T {
	if n <= 0 || len(l) == 0 {
		return nil
	}
	auto := -1
	for i, it := range l {
		if it.Auto {
			auto = i
			break
		}
	}
	if auto < 0 {
		return cycle(flatten(l, n), n)
	}
	lead, trail := flatten(l[:auto], n), flatten(l[auto+1:], n)
	if len(lead) > n {
		lead = lead[:n]
	}
	rest := n - len(lead)
	if len(trail) > rest {
		trail = trail[len(trail)-rest:]
	}
	out := make([]T, 0, n)
	out = append(out, lead...)
	out = append(out, cycle(l[auto].Values, n-len(lead)-len(trail))...)
	return append(out, trail...)
}

// flatten expands integer repeaters, stopping once limit values exist.
func flatten[T any](items GapList[T], limit int) []T {
	var out []T
	for _, it := range items {
		count := 1
		if it.Repeat {
			count = it.Count
		}
		for k := 0; k < count && len(out) < limit; k++ {
			for _, v := range it.Values {
				if len(out) >= limit {
					break
				}
				out = append(out, v)
			}
		}
	}
	return out
}

// cycle repeats values to length n.
func cycle[T any](values []T, n int) []T {
	if n <= 0 || len(values) == 0 {
		return nil
	}
	out := make([]T, n)
	for i := range out {
		out[i] = values[i%len(values)]
	}
	return out
}

func gapList[T any](text string, conv func(string) T) GapList[T] {
	items, ok := style.ParseGapList(text)
	if !ok {
		return nil
	}
	out := make(GapList[T], len(items))
	for i, it := range items {
		g := GapItem[T]{Repeat: it.Rep, Auto: it.Auto, Count: it.Repeat, Values: make([]T, len(it.Values))}
		for k, v := range it.Values {
			g.Values[k] = conv(v)
		}
		out[i] = g
	}
	return out
}

func pxOf(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSuffix(s, "px"), 64)
	return f
}

// GapRuleWidths returns the computed rule widths of the axis in px, as a
// list. Widths are snapped to whole pixels as border widths are; when every
// entry of the style list is none or hidden the widths are 0 (a rule with no
// style has no width). A list that mixes drawn and undrawn styles keeps every
// width as written: [ComputedStyle.GapRules] pairs them gap by gap.
func (c *ComputedStyle) GapRuleWidths(axis GapAxis) GapList[float64] {
	return gapList(c.Get(axis.prefix()+"-rule-width"), pxOf)
}

// GapRuleStyles returns the computed rule styles of the axis as border-style
// keywords ("none", "hidden", "dotted", "dashed", "solid", "double", "groove",
// "ridge", "inset", "outset").
func (c *ComputedStyle) GapRuleStyles(axis GapAxis) GapList[string] {
	return gapList(c.Get(axis.prefix()+"-rule-style"), func(s string) string { return s })
}

// GapRuleColors returns the computed rule colours of the axis. currentcolor is
// already resolved against the element's color; an entry that does not parse
// is the zero [css.Color].
func (c *ComputedStyle) GapRuleColors(axis GapAxis) GapList[css.Color] {
	return gapList(c.Get(axis.prefix()+"-rule-color"), func(s string) css.Color {
		col, _ := css.ParseColor(s)
		return col
	})
}

// GapRule is the rule painted in one gap.
type GapRule struct {
	// Width in px; 0 when the style is none or hidden.
	Width float64
	// Style is a border-style keyword.
	Style string
	// Color is the resolved colour.
	Color css.Color
}

// GapRules assigns the three lists of the axis to n gaps (see
// [GapList.Expand]) and returns the rule of each gap. A gap whose style is
// none or hidden has width 0. It returns nil when n is not positive. The lists
// are independent: each expands on its own, so lists of different lengths pair
// by the draft's cycling rule.
func (c *ComputedStyle) GapRules(axis GapAxis, n int) []GapRule {
	w := c.GapRuleWidths(axis).Expand(n)
	s := c.GapRuleStyles(axis).Expand(n)
	col := c.GapRuleColors(axis).Expand(n)
	if len(w) != n || len(s) != n || len(col) != n {
		return nil
	}
	out := make([]GapRule, n)
	for i := range out {
		out[i] = GapRule{Width: w[i], Style: s[i], Color: col[i]}
		if s[i] == "none" || s[i] == "hidden" {
			out[i].Width = 0
		}
	}
	return out
}

// GapInset is a computed rule inset: the offset of a gap decoration's end from
// the segment endpoint, or the overlap-join keyword.
type GapInset struct {
	// Join is true for the keyword overlap-join; the other fields are then 0.
	Join bool
	// Px and Percent are the length and percentage parts: "10px" is Px 10,
	// "30%" is Percent 30, "calc(25% + 10px)" is both. A percentage is of the
	// crossing gap width. Insets may be negative.
	Px, Percent float64
	// Text is the computed value as [ComputedStyle.Get] writes it, which is the
	// only form of a value Px and Percent cannot express (other calculations).
	Text string
}

// GapInsets holds the four insets of one axis.
type GapInsets struct {
	CapStart, CapEnd, JunctionStart, JunctionEnd GapInset
}

// GapRuleInsets returns the computed rule-inset longhands of the axis
// (column-rule-inset-cap-start and the rest of the family).
func (c *ComputedStyle) GapRuleInsets(axis GapAxis) GapInsets {
	p := axis.prefix() + "-rule-inset-"
	return GapInsets{
		CapStart:      parseGapInset(c.Get(p + "cap-start")),
		CapEnd:        parseGapInset(c.Get(p + "cap-end")),
		JunctionStart: parseGapInset(c.Get(p + "junction-start")),
		JunctionEnd:   parseGapInset(c.Get(p + "junction-end")),
	}
}

// parseGapInset reads a computed inset: overlap-join, a length, a percentage,
// or a calc() sum of a percentage and a length.
func parseGapInset(text string) GapInset {
	g := GapInset{Text: text}
	switch {
	case text == "overlap-join":
		g.Join = true
	case strings.HasSuffix(text, "px"):
		g.Px = pxOf(text)
	case strings.HasSuffix(text, "%"):
		g.Percent, _ = strconv.ParseFloat(strings.TrimSuffix(text, "%"), 64)
	case strings.HasPrefix(text, "calc(") && strings.HasSuffix(text, ")"):
		inner := text[len("calc(") : len(text)-1]
		for _, sep := range []string{" + ", " - "} {
			if a, b, ok := strings.Cut(inner, sep); ok && strings.HasSuffix(a, "%") && strings.HasSuffix(b, "px") {
				g.Percent, _ = strconv.ParseFloat(strings.TrimSuffix(a, "%"), 64)
				g.Px = pxOf(b)
				if sep == " - " {
					g.Px = -g.Px
				}
			}
		}
	}
	return g
}
