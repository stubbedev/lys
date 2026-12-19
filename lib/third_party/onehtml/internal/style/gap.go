package style

import (
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// CSS Gap Decorations 1: the rule width, style and colour lists (§4.1-4.3) with
// the repeat() notation (§4.5), the rule shorthands (§4.4), and the inset
// properties (§3.3). A list computes to its items in order, each a plain value
// or repeat(<integer>, values) or repeat(auto, values); integer expressions
// fold, values compute as the single-valued property does.

type gapKind uint8

const (
	gapWidth gapKind = iota
	gapStyle
	gapColor
)

const gapStyleWords = "none hidden dotted dashed solid double groove ridge inset outset"

// maxGapRepeat bounds a repeat() count so that a hostile integer cannot make a
// consumer expand a list without end; larger counts compute to the bound.
const maxGapRepeat = 1 << 20

var (
	pGapBorderColor Prop
	gapHandlers     = map[string]gapKind{}
)

func init() {
	pGapBorderColor = mustProp("border-top-color")
	for _, axis := range []string{"column", "row"} {
		set := func(suffix string, h handler, k gapKind) {
			p := mustProp(axis + "-rule-" + suffix)
			handlers[p] = h
			gapHandlers[p.Name()] = k
		}
		set("width", handler{kind: hGapList}, gapWidth)
		set("style", handler{kind: hGapList}, gapStyle)
		set("color", handler{kind: hGapList}, gapColor)
		for _, kind := range []string{"cap", "junction"} {
			for _, end := range []string{"start", "end"} {
				handlers[mustProp(axis+"-rule-inset-"+kind+"-"+end)] = handler{kind: hLength, kws: "overlap-join"}
			}
		}
	}
}

// gapSeg is one comma-separated item of a rule list: a single entry, or a
// repeat() with its count and entries. Ranges are token ranges, trimmed.
type gapSeg struct {
	rep     bool
	auto    bool
	count   string
	entries [][2]int
}

// gapSegments splits a rule list into items. It checks the shape (no empty
// item, repeat() has a count and at least one entry, at most one auto repeat,
// a count is an integer of at least 1) but not the entries themselves.
func (s *Style) gapSegments(t *css.Tokens, lo, hi int) ([]gapSeg, bool) {
	parts, ok := gapCommaParts(t, lo, hi)
	if !ok {
		return nil, false
	}
	var segs []gapSeg
	autos := 0
	for _, p := range parts {
		a, b := p[0], p[1]
		if t.Kind(a) == css.Function && asciiEq(t.Value(a), "repeat") && t.Next(a) == b {
			if !t.Closed(a) {
				return nil, false
			}
			ilo, ihi := t.Inner(a)
			args, ok := gapCommaParts(t, ilo, ihi)
			if !ok || len(args) < 2 {
				return nil, false
			}
			seg := gapSeg{rep: true, entries: args[1:]}
			cv := newValue(t, args[0][0], args[0][1])
			if id, isID := peekIdent(cv.cursor()); isID {
				if id != "auto" || !cv.cursorDone(1) {
					return nil, false
				}
				seg.auto = true
				autos++
			} else {
				str, ok := s.integerValue(cv, false)
				if !ok {
					return nil, false
				}
				n, err := strconv.ParseFloat(str, 64)
				if err != nil || n < 1 {
					return nil, false
				}
				if n > maxGapRepeat {
					n = maxGapRepeat
				}
				seg.count = strconv.Itoa(int(n))
			}
			segs = append(segs, seg)
			continue
		}
		segs = append(segs, gapSeg{entries: [][2]int{{a, b}}})
	}
	return segs, autos <= 1
}

// cursorDone reports whether the value is exactly n component values.
func (v value) cursorDone(n int) bool { return len(components(v)) == n }

// gapCommaParts splits [lo, hi) at top-level commas into trimmed, non-empty
// parts. Unlike a list of component values, a trailing comma is an error.
func gapCommaParts(t *css.Tokens, lo, hi int) ([][2]int, bool) {
	var out [][2]int
	start := lo
	for i := lo; ; {
		if i >= hi || t.Kind(i) == css.Comma {
			a, b := t.TrimWS(start, i)
			if a >= b {
				return nil, false
			}
			out = append(out, [2]int{a, b})
			if i >= hi {
				return out, true
			}
			start = i + 1
			i = start
			continue
		}
		i = t.Next(i)
	}
}

// gapEntry computes one entry of a list of kind k.
func (s *Style) gapEntry(k gapKind, t *css.Tokens, lo, hi int, zero, keepCC bool) (string, bool) {
	v := newValue(t, lo, hi)
	switch k {
	case gapWidth:
		px, ok := s.borderWidthPx(pOutlineWidth, v)
		if zero {
			px = 0
		}
		return pxString(px), ok
	case gapStyle:
		return keywordValue(v, gapStyleWords)
	}
	if keepCC && hi == lo+1 && t.Kind(lo) == css.Ident && asciiEq(t.Value(lo), "currentcolor") {
		return "currentcolor", true
	}
	return s.computeValue(pGapBorderColor, v)
}

// gapListValue computes a rule list property (§4.1-4.3, §4.5).
func (s *Style) gapListValue(p Prop, v value) (string, bool) {
	return s.gapListString(p, v, false)
}

// gapListString is gapListValue; with keepCC a colour entry that is the
// keyword currentcolor stays the keyword, the form that inherits (Color 4
// section 4.4).
func (s *Style) gapListString(p Prop, v value, keepCC bool) (string, bool) {
	k := gapHandlers[p.Name()]
	segs, ok := s.gapSegments(v.t, v.lo, v.hi)
	if !ok {
		return "", false
	}
	zero := false
	if k == gapWidth {
		// A rule with no style has no width; the width list is zeroed only when
		// every style in the list is none or hidden, since which gap gets
		// which entry is known only to layout.
		name := p.Name()
		if sp, ok := Lookup(name[:len(name)-5] + "style"); ok {
			zero = gapAllInvisible(s.GetProp(sp))
		}
	}
	var items []string
	for _, seg := range segs {
		var es []string
		for _, e := range seg.entries {
			str, ok := s.gapEntry(k, v.t, e[0], e[1], zero, keepCC)
			if !ok {
				return "", false
			}
			es = append(es, str)
		}
		items = append(items, gapItemString(seg, es))
	}
	return strings.Join(items, ", "), true
}

func gapItemString(seg gapSeg, es []string) string {
	if !seg.rep {
		return es[0]
	}
	n := seg.count
	if seg.auto {
		n = "auto"
	}
	return "repeat(" + n + ", " + strings.Join(es, ", ") + ")"
}

// gapAllInvisible reports whether a computed style list holds only none and
// hidden entries.
func gapAllInvisible(list string) bool {
	seen := false
	for _, w := range strings.FieldsFunc(list, func(r rune) bool { return !(r >= 'a' && r <= 'z') }) {
		switch w {
		case "none", "hidden":
			seen = true
		case "repeat", "auto":
		default:
			return false
		}
	}
	return seen
}

// GapItem is one comma-separated item of a computed rule list: a single value,
// or a repeat() notation.
type GapItem struct {
	Repeat int  // the integer repeat count; 0 for a single value and for an auto repeat
	Auto   bool // repeat(auto, ...)
	Rep    bool // a repeat() notation (Values may hold several entries)
	Values []string
}

// ParseGapList splits a computed width, style or colour list, as
// [Style.Get] returns it, into its items. It reports false for text that is
// not such a list.
func ParseGapList(text string) ([]GapItem, bool) {
	parts, ok := splitTopCommas(text)
	if !ok {
		return nil, false
	}
	var out []GapItem
	for _, p := range parts {
		if strings.HasPrefix(p, "repeat(") && strings.HasSuffix(p, ")") {
			args, ok := splitTopCommas(p[len("repeat(") : len(p)-1])
			if !ok || len(args) < 2 {
				return nil, false
			}
			it := GapItem{Rep: true, Values: args[1:]}
			if args[0] == "auto" {
				it.Auto = true
			} else {
				n, err := strconv.Atoi(args[0])
				if err != nil || n < 1 {
					return nil, false
				}
				it.Repeat = n
			}
			out = append(out, it)
			continue
		}
		out = append(out, GapItem{Values: []string{p}})
	}
	return out, len(out) > 0
}

// splitTopCommas splits at commas outside parentheses and quotes, trimming
// spaces; an empty part is an error.
func splitTopCommas(s string) ([]string, bool) {
	var out []string
	depth, start := 0, 0
	var quote byte
	for i := 0; i <= len(s); i++ {
		if i < len(s) {
			c := s[i]
			switch {
			case quote != 0:
				if c == '\\' {
					i++
				} else if c == quote {
					quote = 0
				}
				continue
			case c == '"' || c == '\'':
				quote = c
				continue
			case c == '(':
				depth++
				continue
			case c == ')':
				depth--
				continue
			case c != ',' || depth != 0:
				continue
			}
		}
		part := strings.TrimSpace(s[start:i])
		if part == "" {
			return nil, false
		}
		out = append(out, part)
		start = i + 1
	}
	return out, depth == 0
}

// gapRuleParts classifies the components of one <gap-rule> (width, style and
// colour in any order, each at most once) and returns the text of each, with
// the initial value for an omitted one.
func (s *Style) gapRuleParts(t *css.Tokens, lo, hi int) (w, st, c string, ok bool) {
	cs := components(newValue(t, lo, hi))
	if len(cs) == 0 || len(cs) > 3 {
		return "", "", "", false
	}
	w, st, c = "medium", "none", "currentcolor"
	var gotW, gotS, gotC bool
	for _, r := range cs {
		text := serializeTokens(t, r[0], r[1])
		switch {
		case !gotW && func() bool { _, ok := s.gapEntry(gapWidth, t, r[0], r[1], false, false); return ok }():
			w, gotW = text, true
		case !gotS && func() bool { _, ok := s.gapEntry(gapStyle, t, r[0], r[1], false, false); return ok }():
			st, gotS = text, true
		case !gotC && func() bool { _, ok := s.gapEntry(gapColor, t, r[0], r[1], false, false); return ok }():
			c, gotC = text, true
		default:
			return "", "", "", false
		}
	}
	return w, st, c, true
}

// expandGapRule expands column-rule, row-rule and rule (§4.4): a list of
// <gap-rule> items or repeat() of them becomes the width, style and colour
// lists, item for item.
func expandGapRule(p Prop, v value) ([]longval, bool) {
	s := validationStyle()
	segs, ok := s.gapSegments(v.t, v.lo, v.hi)
	if !ok {
		return nil, false
	}
	var ws, ss, cs []string
	for _, seg := range segs {
		var ew, es, ec []string
		for _, e := range seg.entries {
			w, st, c, ok := s.gapRuleParts(v.t, e[0], e[1])
			if !ok {
				return nil, false
			}
			ew, es, ec = append(ew, w), append(es, st), append(ec, c)
		}
		ws, ss, cs = append(ws, gapItemString(seg, ew)), append(ss, gapItemString(seg, es)), append(cs, gapItemString(seg, ec))
	}
	axes := []string{"column", "row"}
	if n := p.Name(); n != "rule" {
		axes = []string{strings.TrimSuffix(n, "-rule")}
	}
	var out []longval
	for _, axis := range axes {
		for _, f := range []struct {
			suffix string
			items  []string
		}{{"width", ws}, {"style", ss}, {"color", cs}} {
			lv, ok := textValue(strings.Join(f.items, ", "))
			if !ok {
				return nil, false
			}
			out = append(out, longval{mustProp(axis + "-rule-" + f.suffix), lv})
		}
	}
	return out, true
}

// expandGapSame expands the shorthands that give both axes one value:
// rule-width, rule-style, rule-color, rule-break and rule-visibility-items.
func expandGapSame(p Prop, v value) ([]longval, bool) {
	ls := p.Longhands()
	if len(ls) != 2 || !accepts(ls[0], v) {
		return nil, false
	}
	return []longval{{ls[0], v}, {ls[1], v}}, true
}

// gapInsetNames lists the rule-inset shorthands by the part of their name
// after the axis.
var gapInsetNames = map[string]bool{
	"rule-inset": true, "rule-inset-cap": true, "rule-inset-junction": true,
	"rule-inset-start": true, "rule-inset-end": true,
}

// gapAxisBase splits an optional axis prefix from a rule shorthand name.
func gapAxisBase(name string) (axis, base string) {
	for _, a := range []string{"column", "row"} {
		if strings.HasPrefix(name, a+"-") {
			return a, name[len(a)+1:]
		}
	}
	return "", name
}

// isGapShorthand reports whether name is one of the gap decoration
// shorthands expanded here.
func isGapShorthand(name string) bool {
	_, base := gapAxisBase(name)
	switch base {
	case "rule", "rule-width", "rule-style", "rule-color", "rule-break", "rule-visibility-items":
		return true
	}
	return gapInsetNames[base]
}

// expandGapInset expands the rule-inset family (§3.3.1-3.3.3). rule-inset is
// "cap-start cap-end? [/ junction-start junction-end?]": an omitted end copies
// the start, and an omitted junction part copies the cap part.
func expandGapInset(p Prop, v value) ([]longval, bool) {
	axis, base := gapAxisBase(p.Name())
	axes := []string{"column", "row"}
	if axis != "" {
		axes = []string{axis}
	}
	probe := mustProp("column-rule-inset-cap-start")
	piece := func(lo, hi int) (string, bool) {
		pv := pieceValue(v, lo, hi)
		if !accepts(probe, pv) {
			return "", false
		}
		return serializeTokens(v.t, lo, hi), true
	}
	// pair reads one or two inset values from a slash part.
	pair := func(lo, hi int) (a, b string, ok bool) {
		if lo < 0 {
			return "", "", false
		}
		cs := components(pieceValue(v, lo, hi))
		if len(cs) < 1 || len(cs) > 2 {
			return "", "", false
		}
		if a, ok = piece(cs[0][0], cs[0][1]); !ok {
			return "", "", false
		}
		b = a
		if len(cs) == 2 {
			if b, ok = piece(cs[1][0], cs[1][1]); !ok {
				return "", "", false
			}
		}
		return a, b, true
	}
	var capS, capE, juncS, juncE string
	switch base {
	case "rule-inset":
		parts := slashParts(v)
		if len(parts) < 1 || len(parts) > 2 {
			return nil, false
		}
		var ok bool
		if capS, capE, ok = pair(parts[0][0], parts[0][1]); !ok {
			return nil, false
		}
		juncS, juncE = capS, capE
		if len(parts) == 2 {
			if juncS, juncE, ok = pair(parts[1][0], parts[1][1]); !ok {
				return nil, false
			}
		}
	case "rule-inset-cap", "rule-inset-junction":
		a, b, ok := pair(v.lo, v.hi)
		if !ok {
			return nil, false
		}
		if base == "rule-inset-cap" {
			capS, capE = a, b
		} else {
			juncS, juncE = a, b
		}
	default: // rule-inset-start, rule-inset-end: one value for the cap and the junction
		cs := components(v)
		if len(cs) != 1 {
			return nil, false
		}
		a, ok := piece(cs[0][0], cs[0][1])
		if !ok {
			return nil, false
		}
		capS, juncS = a, a
		if base == "rule-inset-end" {
			capE, juncE, capS, juncS = a, a, "", ""
		}
	}
	var out []longval
	for _, ax := range axes {
		for _, f := range []struct{ name, val string }{
			{"cap-start", capS}, {"cap-end", capE}, {"junction-start", juncS}, {"junction-end", juncE},
		} {
			if f.val == "" {
				continue
			}
			lv, ok := textValue(f.val)
			if !ok {
				return nil, false
			}
			out = append(out, longval{mustProp(ax + "-rule-inset-" + f.name), lv})
		}
	}
	return out, true
}

// expandGap dispatches the gap decoration shorthands.
func expandGap(p Prop, v value) ([]longval, bool) {
	_, base := gapAxisBase(p.Name())
	switch base {
	case "rule":
		return expandGapRule(p, v)
	case "rule-width", "rule-style", "rule-color", "rule-break", "rule-visibility-items":
		if p.Name() == base {
			return expandGapSame(p, v)
		}
		return nil, false
	}
	return expandGapInset(p, v)
}

// gapShorthandString serializes a gap decoration shorthand from the computed
// values of its longhands, or "" when they cannot be written as one value.
func (s *Style) gapShorthandString(p Prop) string {
	name := p.Name()
	axis, base := gapAxisBase(name)
	ls := p.Longhands()
	both := func() string {
		a, b := s.GetProp(ls[0]), s.GetProp(ls[1])
		if a == b {
			return a
		}
		return ""
	}
	switch base {
	case "rule":
		if axis == "" {
			return both()
		}
		return s.gapRuleString(axis)
	case "rule-width", "rule-style", "rule-color", "rule-break", "rule-visibility-items":
		return both()
	}
	if axis == "" {
		return both()
	}
	g := func(part string) string { return s.Get(axis + "-rule-inset-" + part) }
	switch base {
	case "rule-inset":
		a, b, c, d := g("cap-start"), g("cap-end"), g("junction-start"), g("junction-end")
		if a == b && b == c && c == d {
			return a
		}
		return a + " " + b + " / " + c + " " + d
	case "rule-inset-cap", "rule-inset-junction":
		kind := strings.TrimPrefix(base, "rule-inset-")
		a, b := g(kind+"-start"), g(kind+"-end")
		if a == b {
			return a
		}
		return a + " " + b
	}
	end := strings.TrimPrefix(base, "rule-inset-")
	a, b := g("cap-"+end), g("junction-"+end)
	if a == b {
		return a
	}
	return ""
}

// gapRuleString writes column-rule or row-rule from the three computed lists:
// possible when they have the same shape (the same items, repeat counts and
// entry counts), with every entry written as width, style, colour.
func (s *Style) gapRuleString(axis string) string {
	w, ok1 := ParseGapList(s.Get(axis + "-rule-width"))
	st, ok2 := ParseGapList(s.Get(axis + "-rule-style"))
	c, ok3 := ParseGapList(s.Get(axis + "-rule-color"))
	if !ok1 || !ok2 || !ok3 || len(w) != len(st) || len(w) != len(c) {
		return ""
	}
	items := make([]string, len(w))
	for i := range w {
		a, b, d := w[i], st[i], c[i]
		if a.Rep != b.Rep || a.Rep != d.Rep || a.Auto != b.Auto || a.Auto != d.Auto || a.Repeat != b.Repeat || a.Repeat != d.Repeat ||
			len(a.Values) != len(b.Values) || len(a.Values) != len(d.Values) {
			return ""
		}
		es := make([]string, len(a.Values))
		for k := range es {
			es[k] = a.Values[k] + " " + b.Values[k] + " " + d.Values[k]
		}
		seg := gapSeg{rep: a.Rep, auto: a.Auto, count: strconv.Itoa(a.Repeat)}
		items[i] = gapItemString(seg, es)
	}
	return strings.Join(items, ", ")
}
