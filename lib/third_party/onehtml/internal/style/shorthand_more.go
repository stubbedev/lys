package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// More shorthand grammars: columns, the grid placement shorthands, place-*,
// font-variant, font-synthesis and the system fonts of font.

// slashParts splits a value at its top-level "/" delimiters into component
// ranges; every part is one contiguous token range.
func slashParts(v value) [][2]int {
	var parts [][2]int
	lo, hi := -1, -1
	flush := func() {
		parts = append(parts, [2]int{lo, hi})
		lo, hi = -1, -1
	}
	for _, c := range components(v) {
		if v.t.IsDelim(c[0], '/') {
			flush()
			continue
		}
		if lo < 0 {
			lo = c[0]
		}
		hi = c[1]
	}
	flush()
	return parts
}

func isCustomIdent(pv value) bool {
	c := pv.cursor()
	id, ok := c.ident()
	if !ok || !c.done() {
		return false
	}
	switch asciiLower(id) {
	case "auto", "span", "inherit", "initial", "unset", "revert", "revert-layer", "default":
		return false
	}
	return true
}

// expandGridLines: grid-row and grid-column are <grid-line> [ / <grid-line> ]?
// and grid-area is up to four lines (CSS Grid 2, section 8.4). A line that is
// left out copies the line it pairs with when that one is a <custom-ident>,
// and is auto otherwise.
func expandGridLines(p Prop, v value) ([]longval, bool) {
	var names []string
	var copyFrom []int
	switch p.Name() {
	case "grid-row":
		names, copyFrom = []string{"grid-row-start", "grid-row-end"}, []int{-1, 0}
	case "grid-column":
		names, copyFrom = []string{"grid-column-start", "grid-column-end"}, []int{-1, 0}
	default: // grid-area: row-start / column-start / row-end / column-end
		names = []string{"grid-row-start", "grid-column-start", "grid-row-end", "grid-column-end"}
		copyFrom = []int{-1, 0, 0, 1}
	}
	parts := slashParts(v)
	if len(parts) > len(names) {
		return nil, false
	}
	vals := make([]value, len(names))
	for i, r := range parts {
		if r[0] < 0 {
			return nil, false
		}
		pv := pieceValue(v, r[0], r[1])
		if pv.kw != wideNone || !accepts(mustProp(names[i]), pv) {
			return nil, false
		}
		vals[i] = pv
	}
	for i := len(parts); i < len(names); i++ {
		src := vals[copyFrom[i]]
		if isCustomIdent(src) {
			vals[i] = src
		} else {
			vals[i], _ = textValue("auto")
		}
	}
	out := make([]longval, len(names))
	for i, n := range names {
		out[i] = longval{mustProp(n), vals[i]}
	}
	return out, true
}

// expandColumns: <'column-width'> || <'column-count'> (Multicol 1, section 3).
// auto stands for whichever of the two the other component leaves unset.
func expandColumns(p Prop, v value) ([]longval, bool) {
	// Multi-column 2: [ <'column-width'> || <'column-count'> ] [ / <'column-height'> ]?
	all := components(v)
	var height *value
	cs := all
	for i, c := range all {
		if v.t.IsDelim(c[0], '/') {
			if i != len(all)-2 || i == 0 {
				return nil, false
			}
			hv := pieceValue(v, all[i+1][0], all[i+1][1])
			if hv.kw != wideNone || !accepts(mustProp("column-height"), hv) {
				return nil, false
			}
			height, cs = &hv, all[:i]
			break
		}
	}
	if len(cs) < 1 || len(cs) > 2 {
		return nil, false
	}
	pw, pc, ph := mustProp("column-width"), mustProp("column-count"), mustProp("column-height")
	var width, count *value
	autos := 0
	for _, c := range cs {
		pv := pieceValue(v, c[0], c[1])
		switch {
		case pv.kw != wideNone:
			return nil, false
		case identIn(pv, "auto"):
			autos++
		case v.t.Kind(c[0]) == css.Number || v.t.Kind(c[0]) == css.Function && !accepts(pw, pv):
			if count != nil || !accepts(pc, pv) {
				return nil, false
			}
			count = &pv
		default:
			if width != nil || !accepts(pw, pv) {
				return nil, false
			}
			width = &pv
		}
	}
	if autos+btoi(width != nil)+btoi(count != nil) != len(cs) || (width != nil && count != nil && autos > 0) {
		return nil, false
	}
	auto, _ := textValue("auto")
	if width == nil {
		width = &auto
	}
	if count == nil {
		count = &auto
	}
	out := []longval{{pw, *width}, {pc, *count}}
	if height != nil {
		out = append(out, longval{ph, *height})
	}
	for _, l := range p.leaves(nil) {
		if l != pw && l != pc && (l != ph || height == nil) {
			out = append(out, initialLong(l))
		}
	}
	return out, true
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// alignGroups reads the components of a place-* value as alignment values: an
// overflow position keyword and a baseline position keyword belong to the word
// after them.
func alignGroups(v value) ([][2]int, bool) {
	cs := components(v)
	var out [][2]int
	for i := 0; i < len(cs); i++ {
		c := cs[i]
		if identIn(pieceValue(v, c[0], c[1]), "safe unsafe first last") {
			if i+1 >= len(cs) {
				return nil, false
			}
			out = append(out, [2]int{c[0], cs[i+1][1]})
			i++
			continue
		}
		out = append(out, c)
	}
	return out, len(out) >= 1 && len(out) <= 2
}

// expandPlace: place-content, place-items and place-self are
// <'align-*'> <'justify-*'>? (Box Alignment 3, section 6). A missing second
// value copies the first; place-content gives start where justify-content
// cannot take it (baseline).
func expandPlace(p Prop, v value) ([]longval, bool) {
	ls := p.Longhands()
	if len(ls) < 2 {
		return nil, false
	}
	gs, ok := alignGroups(v)
	if !ok {
		return nil, false
	}
	vals := [2]value{}
	for i := range gs {
		pv := pieceValue(v, gs[i][0], gs[i][1])
		if pv.kw != wideNone || !accepts(ls[i], pv) {
			return nil, false
		}
		if p.Name() == "place-content" && identIn(pv, "left right") && i == 0 {
			return nil, false
		}
		vals[i] = pv
	}
	if len(gs) == 1 {
		vals[1] = vals[0]
		if p.Name() == "place-content" && strings.Contains(asciiLower(v.t.Text(gs[0][0], gs[0][1])), "baseline") {
			vals[1], _ = textValue("start")
		}
	}
	return []longval{{ls[0], vals[0]}, {ls[1], vals[1]}}, true
}

// fontVariantSlots maps the keywords of font-variant to a longhand and the
// slot inside it, so that a value's components come out in grammar order.
var fontVariantSlots = map[string]struct {
	long string
	slot int
}{
	"common-ligatures": {"ligatures", 0}, "no-common-ligatures": {"ligatures", 0},
	"discretionary-ligatures": {"ligatures", 1}, "no-discretionary-ligatures": {"ligatures", 1},
	"historical-ligatures": {"ligatures", 2}, "no-historical-ligatures": {"ligatures", 2},
	"contextual": {"ligatures", 3}, "no-contextual": {"ligatures", 3},
	"small-caps": {"caps", 0}, "all-small-caps": {"caps", 0}, "petite-caps": {"caps", 0},
	"all-petite-caps": {"caps", 0}, "unicase": {"caps", 0}, "titling-caps": {"caps", 0},
	"lining-nums": {"numeric", 0}, "oldstyle-nums": {"numeric", 0},
	"proportional-nums": {"numeric", 1}, "tabular-nums": {"numeric", 1},
	"diagonal-fractions": {"numeric", 2}, "stacked-fractions": {"numeric", 2},
	"ordinal": {"numeric", 3}, "slashed-zero": {"numeric", 4},
	"jis78": {"east-asian", 0}, "jis83": {"east-asian", 0}, "jis90": {"east-asian", 0}, "jis04": {"east-asian", 0},
	"simplified": {"east-asian", 0}, "traditional": {"east-asian", 0},
	"full-width": {"east-asian", 1}, "proportional-width": {"east-asian", 1}, "ruby": {"east-asian", 2},
	"historical-forms": {"alternates", 0},
	"sub":              {"position", 0}, "super": {"position", 0},
	"text": {"emoji", 0}, "emoji": {"emoji", 0}, "unicode": {"emoji", 0},
}

var fontVariantFns = map[string]int{
	"stylistic": 1, "swash": 2, "ornaments": 3, "annotation": 4, "styleset": 5, "character-variant": 6,
}

// expandFontVariant: normal | none | [ <common-lig-values> || <discretionary-lig-values> ||
// <historical-lig-values> || <contextual-alt-values> || stylistic() || ... ] (Fonts 4,
// section 6.12). none is ligatures: none; a longhand the value does not mention is normal.
func expandFontVariant(p Prop, v value) ([]longval, bool) {
	cs := components(v)
	if len(cs) == 0 {
		return nil, false
	}
	slots := map[string][]string{}
	set := func(long string, slot int, text string) bool {
		s := slots[long]
		for len(s) <= slot {
			s = append(s, "")
		}
		if s[slot] != "" {
			return false
		}
		s[slot] = text
		slots[long] = s
		return true
	}
	if len(cs) == 1 {
		switch pv := pieceValue(v, cs[0][0], cs[0][1]); {
		case identIn(pv, "normal"):
		case identIn(pv, "none"):
			slots["ligatures"] = []string{"none"}
		default:
			goto words
		}
		return fontVariantOut(p, slots), true
	}
words:
	for _, c := range cs {
		if v.t.Kind(c[0]) == css.Function {
			slot, ok := fontVariantFns[asciiLower(v.t.Value(c[0]))]
			if !ok || !set("alternates", slot, v.t.Text(c[0], c[1])) {
				return nil, false
			}
			continue
		}
		if v.t.Kind(c[0]) != css.Ident || c[1] != c[0]+1 {
			return nil, false
		}
		w := asciiLower(v.t.Value(c[0]))
		e, ok := fontVariantSlots[w]
		if !ok || !set(e.long, e.slot, w) {
			return nil, false
		}
	}
	return fontVariantOut(p, slots), true
}

// fontVariantOut makes the longhand values of font-variant from the words
// found for each; the rest are normal.
func fontVariantOut(p Prop, slots map[string][]string) []longval {
	var out []longval
	for _, l := range p.leaves(nil) {
		name := strings.TrimPrefix(l.Name(), "font-variant-")
		words := slots[name]
		var kept []string
		for _, w := range words {
			if w != "" {
				kept = append(kept, w)
			}
		}
		if len(kept) == 0 {
			kept = []string{"normal"}
		}
		pv, _ := textValue(strings.Join(kept, " "))
		out = append(out, longval{l, pv})
	}
	return out
}

// expandFontSynthesis: none | [ weight || style || small-caps || position ] (Fonts 4,
// section 7). A keyword that is present allows the synthesis (auto); one that
// is left out forbids it (none).
func expandFontSynthesis(p Prop, v value) ([]longval, bool) {
	cs := components(v)
	if len(cs) == 0 {
		return nil, false
	}
	allowed := map[string]bool{}
	for _, c := range cs {
		if v.t.Kind(c[0]) != css.Ident || c[1] != c[0]+1 {
			return nil, false
		}
		w := asciiLower(v.t.Value(c[0]))
		switch w {
		case "none":
			if len(cs) != 1 {
				return nil, false
			}
		case "weight", "style", "small-caps", "position":
			if allowed[w] {
				return nil, false
			}
			allowed[w] = true
		default:
			return nil, false
		}
	}
	var out []longval
	for _, l := range p.leaves(nil) {
		kw := "none"
		if allowed[strings.TrimPrefix(l.Name(), "font-synthesis-")] {
			kw = "auto"
		}
		out = append(out, keywordLong(l.Name(), kw))
	}
	return out, true
}

// systemFontKeywords are the values font takes to mean the platform's own
// font for a kind of text (CSS Fonts 4, section 3.7). The library has no
// platform: they all stand for what Chrome 156 reports on Linux, a 16px
// Arial in the normal style and weight.
var systemFontKeywords = "caption icon menu message-box small-caption status-bar"

func expandSystemFont(p Prop, v value) ([]longval, bool) {
	if !identIn(v, systemFontKeywords) {
		return nil, false
	}
	set := map[string]string{
		"font-style": "normal", "font-weight": "normal", "font-stretch": "normal",
		"font-size": "16px", "line-height": "normal", "font-family": "Arial",
	}
	var out []longval
	for _, l := range p.leaves(nil) {
		if kw, ok := set[l.Name()]; ok {
			out = append(out, keywordLong(l.Name(), kw))
		} else {
			out = append(out, initialLong(l))
		}
	}
	return out, true
}
