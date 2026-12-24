package style

import (
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Shorthand expansion (CSS Cascade 5 §6.1, and each property's own syntax). A
// shorthand sets all its longhands; the ones it does not mention are reset to
// their initial value. Grammars exist for the box shorthands (margin, padding,
// inset, border-width ...), the paired ones (overflow, gap, place-*, the logical
// pairs), border, its sides, outline, the gap decoration rules, border-radius,
// text-decoration, font, font-variant, font-synthesis, columns, the grid
// placement shorthands, background and border-image. Any other shorthand keeps its text
// under its own name and sets none of its longhands.

var box4 = map[string]bool{
	"margin": true, "padding": true, "inset": true, "scroll-margin": true, "scroll-padding": true,
	"border-width": true, "border-style": true, "border-color": true,
}

var pair2 = map[string]bool{
	"overflow": true, "overscroll-behavior": true, "gap": true, "grid-gap": true, "place-content": true, "place-items": true,
	"place-self": true, "margin-block": true, "margin-inline": true, "padding-block": true, "padding-inline": true,
	"inset-block": true, "inset-inline": true, "scroll-margin-block": true, "scroll-margin-inline": true,
	"scroll-padding-block": true, "scroll-padding-inline": true, "border-block-width": true, "border-block-style": true,
	"border-block-color": true, "border-inline-width": true, "border-inline-style": true, "border-inline-color": true,
}

var unordered = map[string]bool{
	"border-block": true, "border-inline": true,
	"border": true, "border-top": true, "border-right": true, "border-bottom": true, "border-left": true,
	"border-block-start": true, "border-block-end": true, "border-inline-start": true, "border-inline-end": true,
	"outline": true, "text-decoration": true,
}

// textKept lists the shorthands that have a grammar but whose written value is
// also kept under their own name, which is how they read back.
var textKept = map[string]bool{
	"transition": true, "animation": true, "animation-delay": true, "list-style": true, "flex": true,
	"flex-flow": true, "background-position": true, "columns": true, "grid-area": true, "grid-row": true,
	"grid-column": true, "container": true,
}

// keepsText reports whether a shorthand reads back as written: it has no
// grammar, or is one of textKept.
func keepsText(p Prop) bool { return !hasGrammar(p) || textKept[p.Name()] }

// hasGrammar reports whether expandShorthand knows the shorthand's longhands.
func hasGrammar(p Prop) bool {
	name := p.Name()
	if box4[name] || pair2[name] || unordered[name] || isGapShorthand(name) {
		return true
	}
	switch name {
	case "columns", "grid-lanes", "grid-area", "grid-row", "grid-column", "font-variant", "font-synthesis", "container",
		"border-radius", "border-image", "font", "background", "transition", "animation", "animation-delay", "list-style", "flex",
		"flex-flow", "background-position", "line-clamp", "-webkit-line-clamp":
		return true
	}
	return false
}

// components lists the top-level component values of v as token ranges.
func components(v value) [][2]int {
	var out [][2]int
	for i := v.lo; i < v.hi; {
		if v.t.Kind(i) == css.Whitespace {
			i++
			continue
		}
		n := v.t.Next(i)
		if n <= i {
			n = i + 1
		}
		out = append(out, [2]int{i, n})
		i = n
	}
	return out
}

func pieceValue(v value, lo, hi int) value { return newValue(v.t, lo, hi) }

func initialLong(p Prop) longval { return longval{p, value{kw: wideInitial}} }

func accepts(p Prop, v value) bool {
	_, ok := validationStyle().computeValue(p, v)
	return ok
}

// expandShorthand expands a shorthand's value (no CSS-wide keyword, no var())
// into longhand values. For a shorthand without a grammar it returns nil, true.
func expandShorthand(p Prop, v value) ([]longval, bool) {
	name := p.Name()
	switch {
	case box4[name]:
		return expandBox(p, v)
	case name == "place-content" || name == "place-items" || name == "place-self":
		return expandPlace(p, v)
	case pair2[name]:
		return expandPair(p, v)
	case unordered[name]:
		return expandUnordered(p, v)
	case isGapShorthand(name):
		return expandGap(p, v)
	}
	switch name {
	case "line-clamp", "-webkit-line-clamp":
		return expandLineClamp(p, v)
	case "columns":
		return expandColumns(p, v)
	case "container":
		return expandContainer(p, v)
	case "grid-lanes":
		return expandGridLanes(p, v)
	case "grid-area", "grid-row", "grid-column":
		return expandGridLines(p, v)
	case "font-variant":
		return expandFontVariant(p, v)
	case "font-synthesis":
		return expandFontSynthesis(p, v)
	case "border-radius":
		return expandRadius(p, v)
	case "border-image":
		return expandBorderImage(p, v)
	case "font":
		return expandFont(p, v)
	case "white-space":
		return expandWhiteSpace(v)
	case "text-wrap":
		return expandTextWrap(v)
	case "background":
		return expandBackground(p, v)
	case "transition":
		return expandTransition(p, v)
	case "animation":
		return expandAnimation(p, v)
	case "animation-delay":
		return expandAnimationDelay(p, v)
	case "list-style":
		return expandListStyle(p, v)
	case "flex":
		return expandFlex(p, v)
	case "flex-flow":
		return expandFlexFlow(p, v)
	case "background-position":
		return expandBackgroundPosition(p, v)
	case "all":
		return nil, false
	}
	return nil, validTopLevel(v.t, v.lo, v.hi)
}

func expandBox(p Prop, v value) ([]longval, bool) {
	cs := components(v)
	ls := p.Longhands()
	if len(cs) < 1 || len(cs) > 4 || len(ls) < 4 {
		return nil, false
	}
	pick := [4]int{0, 0, 0, 0}
	switch len(cs) {
	case 2:
		pick = [4]int{0, 1, 0, 1}
	case 3:
		pick = [4]int{0, 1, 2, 1}
	case 4:
		pick = [4]int{0, 1, 2, 3}
	}
	var out []longval
	for i := 0; i < 4; i++ {
		pv := pieceValue(v, cs[pick[i]][0], cs[pick[i]][1])
		if pv.kw != wideNone || !accepts(ls[i], pv) {
			return nil, false
		}
		out = append(out, longval{ls[i], pv})
	}
	return out, true
}

func expandPair(p Prop, v value) ([]longval, bool) {
	cs := components(v)
	ls := p.Longhands()
	if len(cs) < 1 || len(cs) > 2 || len(ls) < 2 {
		return nil, false
	}
	var out []longval
	for i := 0; i < 2; i++ {
		c := cs[0]
		if len(cs) == 2 {
			c = cs[i]
		}
		pv := pieceValue(v, c[0], c[1])
		if pv.kw != wideNone || !accepts(ls[i], pv) {
			return nil, false
		}
		out = append(out, longval{ls[i], pv})
	}
	return out, true
}

// slotAccepts says whether the component range belongs to a longhand slot of an
// unordered shorthand.
func slotAccepts(p Prop, v value) bool {
	switch p.Name() {
	case "text-decoration-line":
		return identIn(v, "none underline overline line-through blink")
	case "text-decoration-style":
		return identIn(v, "solid double dotted dashed wavy")
	case "text-decoration-thickness":
		return identIn(v, "auto from-font") || accepts(mustProp("margin-top"), v)
	}
	return accepts(p, v)
}

func identIn(v value, words string) bool {
	c := v.cursor()
	id, ok := c.ident()
	if !ok || !c.done() {
		return false
	}
	for _, w := range splitSpace(words) {
		if w == id {
			return true
		}
	}
	return false
}

func expandUnordered(p Prop, v value) ([]longval, bool) {
	name := p.Name()
	var slots []Prop // the longhands that take a component, in table order
	leaves := p.leaves(nil)
	// Every border shorthand has the grammar of border-top, in any order
	// (Logical Properties 1 section 4.4 for the logical ones); the slots stand
	// for it and are mapped to the shorthand's own longhands below.
	sideBorder := isSideBorder(name)
	if name == "border" || name == "border-block" || name == "border-inline" || sideBorder {
		slots = []Prop{mustProp("border-top-width"), mustProp("border-top-style"), mustProp("border-top-color")}
	} else {
		slots = append(slots, p.Longhands()...)
		var keep []Prop
		for _, l := range slots {
			if !isReset(p, l) {
				keep = append(keep, l)
			}
		}
		slots = keep
	}
	got := make([][2]int, len(slots))
	set := make([]bool, len(slots))
	cs := components(v)
	if len(cs) == 0 {
		return nil, false
	}
	for i := 0; i < len(cs); i++ {
		matched := false
		for k, sl := range slots {
			if set[k] {
				continue
			}
			if !slotAccepts(sl, pieceValue(v, cs[i][0], cs[i][1])) {
				continue
			}
			lo, hi := cs[i][0], cs[i][1]
			if sl.Name() == "text-decoration-line" {
				for i+1 < len(cs) && slotAccepts(sl, pieceValue(v, cs[i+1][0], cs[i+1][1])) {
					i++
					hi = cs[i][1]
				}
			}
			got[k], set[k], matched = [2]int{lo, hi}, true, true
			break
		}
		if !matched {
			return nil, false
		}
	}
	vals := map[Prop]value{}
	for k, sl := range slots {
		if !set[k] {
			continue
		}
		pv := pieceValue(v, got[k][0], got[k][1])
		if sideBorder {
			vals[mustProp(name+strings.TrimPrefix(sl.Name(), "border-top"))] = pv
			continue
		}
		if name == "border" || name == "border-block" || name == "border-inline" {
			suffix := strings.TrimPrefix(sl.Name(), "border-top")
			sides := []string{"top", "right", "bottom", "left"}
			switch name {
			case "border-block":
				sides = []string{"block-start", "block-end"}
			case "border-inline":
				sides = []string{"inline-start", "inline-end"}
			}
			for _, side := range sides {
				vals[mustProp("border-"+side+suffix)] = pv
			}
			continue
		}
		vals[sl] = pv
	}
	var out []longval
	for _, l := range leaves {
		if pv, ok := vals[l]; ok {
			out = append(out, longval{l, pv})
		} else {
			out = append(out, initialLong(l))
		}
	}
	return out, true
}

// isSideBorder reports the shorthands for one side of the border, physical or
// logical.
func isSideBorder(name string) bool {
	switch name {
	case "border-top", "border-right", "border-bottom", "border-left",
		"border-block-start", "border-block-end", "border-inline-start", "border-inline-end":
		return true
	}
	return false
}

func isReset(p, l Prop) bool {
	for _, r := range splitSpace(p.info().reset) {
		if rp, ok := Lookup(r); ok && rp == l {
			return true
		}
	}
	return false
}

func expandRadius(p Prop, v value) ([]longval, bool) {
	ls := p.Longhands()
	if len(ls) < 4 {
		return nil, false
	}
	var h, w [][2]int
	cur := &h
	for _, c := range components(v) {
		if v.t.IsDelim(c[0], '/') {
			if cur == &w {
				return nil, false
			}
			cur = &w
			continue
		}
		*cur = append(*cur, c)
	}
	if len(h) < 1 || len(h) > 4 || (cur == &w && (len(w) < 1 || len(w) > 4)) {
		return nil, false
	}
	expand4 := func(cs [][2]int) [4][2]int {
		idx := map[int][4]int{1: {0, 0, 0, 0}, 2: {0, 1, 0, 1}, 3: {0, 1, 2, 1}, 4: {0, 1, 2, 3}}[len(cs)]
		var o [4][2]int
		for i := range o {
			o[i] = cs[idx[i]]
		}
		return o
	}
	hs := expand4(h)
	ws := hs
	if len(w) > 0 {
		ws = expand4(w)
	}
	var out []longval
	for i := 0; i < 4; i++ {
		text := v.t.Text(hs[i][0], hs[i][1])
		if len(w) > 0 {
			text += " " + v.t.Text(ws[i][0], ws[i][1])
		}
		pv, ok := textValue(text)
		if !ok {
			return nil, false
		}
		out = append(out, longval{ls[i], pv})
	}
	return out, true
}

var fontStretchWords = "ultra-condensed extra-condensed condensed semi-condensed semi-expanded expanded extra-expanded ultra-expanded"

// expandFont: [ <style> || <variant-css2> || <weight> || <stretch> ]? <size> [ / <line-height> ]? <family>
// (Fonts 4 §3.7), or one of the system font keywords.
func expandFont(p Prop, v value) ([]longval, bool) {
	if out, ok := expandSystemFont(p, v); ok {
		return out, true
	}
	cs := components(v)
	var style, variant, weight, stretch, size, lh *[2]int
	normals := 0
	i := 0
	for ; i < len(cs); i++ {
		pv := pieceValue(v, cs[i][0], cs[i][1])
		c := cs[i]
		switch {
		case identIn(pv, "normal"):
			normals++
		case identIn(pv, "italic") || identIn(pv, "oblique"):
			if style != nil {
				return nil, false
			}
			style = &[2]int{c[0], c[1]}
			if identIn(pv, "oblique") && i+1 < len(cs) {
				if nv := pieceValue(v, cs[i+1][0], cs[i+1][1]); v.t.Kind(cs[i+1][0]) == css.Dimension && accepts(mustProp("font-style"), value{t: v.t, lo: c[0], hi: cs[i+1][1]}) {
					_ = nv
					style[1] = cs[i+1][1]
					i++
				}
			}
		case identIn(pv, "small-caps"):
			if variant != nil {
				return nil, false
			}
			variant = &[2]int{c[0], c[1]}
		case identIn(pv, "bold bolder lighter") || (v.t.Kind(c[0]) == css.Number && accepts(pFontWeight, pv)):
			if weight != nil {
				return nil, false
			}
			weight = &[2]int{c[0], c[1]}
		case identIn(pv, fontStretchWords):
			if stretch != nil {
				return nil, false
			}
			stretch = &[2]int{c[0], c[1]}
		default:
			goto sizeStage
		}
	}
	return nil, false
sizeStage:
	if normals > 4 {
		return nil, false
	}
	if i >= len(cs) {
		return nil, false
	}
	size = &[2]int{cs[i][0], cs[i][1]}
	if !accepts(pFontSize, pieceValue(v, size[0], size[1])) {
		return nil, false
	}
	i++
	if i < len(cs) && v.t.IsDelim(cs[i][0], '/') {
		i++
		if i >= len(cs) {
			return nil, false
		}
		lh = &[2]int{cs[i][0], cs[i][1]}
		if !accepts(mustProp("line-height"), pieceValue(v, lh[0], lh[1])) {
			return nil, false
		}
		i++
	} else if i < len(cs) && v.t.Kind(cs[i][0]) == css.Delim && strings.HasPrefix(v.t.Raw(cs[i][0]), "/") {
		return nil, false
	}
	if i >= len(cs) {
		return nil, false
	}
	fam := pieceValue(v, cs[i][0], cs[len(cs)-1][1])
	if !accepts(mustProp("font-family"), fam) {
		return nil, false
	}
	piece := func(r *[2]int) (value, bool) {
		if r == nil {
			return value{kw: wideInitial}, false
		}
		return pieceValue(v, r[0], r[1]), true
	}
	var out []longval
	add := func(name string, r *[2]int) {
		pv, _ := piece(r)
		out = append(out, longval{mustProp(name), pv})
	}
	add("font-style", style)
	add("font-weight", weight)
	add("font-stretch", stretch)
	add("font-size", size)
	add("line-height", lh)
	out = append(out, longval{mustProp("font-family"), fam})
	fv := mustProp("font-variant")
	if variant != nil {
		vl, _ := expandFontVariant(fv, pieceValue(v, variant[0], variant[1]))
		out = append(out, vl...)
	} else {
		for _, l := range fv.leaves(nil) {
			out = append(out, initialLong(l))
		}
	}
	covered := coveredBy(out)
	for _, l := range p.leaves(nil) {
		if !covered[l] {
			out = append(out, initialLong(l))
		}
	}
	return out, true
}

// expandBackground reads comma-separated layers of
// <image> || <position> [ / <size> ]? || <repeat> || <attachment> || <origin> [<clip>]?, with the
// color only on the last layer (Backgrounds 3 §2.10).
func expandBackground(p Prop, v value) ([]longval, bool) {
	t := v.t
	type layer struct{ image, pos, px, py, size, repeat, attach, origin, clip string }
	var layers []layer
	color := ""
	ok := true
	n := 0
	t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		n++
		var l layer
		cs := components(newValue(t, lo, hi))
		var boxes []string
		posStart, afterSlash := -1, false
		for _, c := range cs {
			text := t.Text(c[0], c[1])
			pv := value{t: t, lo: c[0], hi: c[1]}
			switch {
			case t.IsDelim(c[0], '/'):
				afterSlash = true
			case t.Kind(c[0]) == css.URL || t.Kind(c[0]) == css.Function && (isImageFn(t.Value(c[0])) || isImageLightDark(t, c[0])) || identIn(pv, "none"):
				l.image = text
			case identIn(pv, "repeat-x repeat-y repeat no-repeat space round"):
				l.repeat = strings.TrimSpace(l.repeat + " " + text)
			case identIn(pv, "scroll fixed local"):
				l.attach = text
			case identIn(pv, "border-box padding-box content-box"):
				boxes = append(boxes, text)
			case afterSlash && (identIn(pv, "auto cover contain") || accepts(mustProp("margin-top"), pv)):
				l.size = strings.TrimSpace(l.size + " " + text)
			case identIn(pv, "left right top bottom center") || accepts(mustProp("margin-top"), pv):
				if posStart < 0 {
					posStart = c[0]
				}
				l.pos = strings.TrimSpace(l.pos + " " + text)
			default:
				if color == "" && accepts(mustProp("background-color"), pv) {
					color = text
				} else {
					ok = false
					return false
				}
			}
		}
		if l.pos != "" {
			// Backgrounds 3 section 3.6: a three-value position is valid only
			// when keywords lead it, which positionPair checks.
			pt, _ := textValue(l.pos)
			x, y, good := positionPair(pt)
			if !good {
				ok = false
				return false
			}
			l.px, l.py = x, y
		}
		switch len(boxes) {
		case 1:
			l.origin, l.clip = boxes[0], boxes[0]
		case 2:
			l.origin, l.clip = boxes[0], boxes[1]
		case 0:
		default:
			ok = false
			return false
		}
		layers = append(layers, l)
		return true
	})
	if !ok || n == 0 || t.Kind(v.hi-1) == css.Comma {
		return nil, false
	}
	join := func(get func(layer) string, def string) value {
		parts := make([]string, len(layers))
		for i, l := range layers {
			if s := get(l); s != "" {
				parts[i] = s
			} else {
				parts[i] = def
			}
		}
		pv, _ := textValue(strings.Join(parts, ", "))
		return pv
	}
	if color == "" {
		color = "transparent"
	}
	cv, _ := textValue(color)
	out := []longval{
		{mustProp("background-image"), join(func(l layer) string { return l.image }, "none")},
		{mustProp("background-position-x"), join(func(l layer) string { return l.px }, "0%")},
		{mustProp("background-position-y"), join(func(l layer) string { return l.py }, "0%")},
		{mustProp("background-size"), join(func(l layer) string { return l.size }, "auto")},
		{mustProp("background-repeat"), join(func(l layer) string { return l.repeat }, "repeat")},
		{mustProp("background-attachment"), join(func(l layer) string { return l.attach }, "scroll")},
		{mustProp("background-origin"), join(func(l layer) string { return l.origin }, "padding-box")},
		{mustProp("background-clip"), join(func(l layer) string { return l.clip }, "border-box")},
		{mustProp("background-color"), cv},
	}
	covered := coveredBy(out)
	for _, l := range p.leaves(nil) {
		if !covered[l] {
			out = append(out, initialLong(l))
		}
	}
	return out, true
}

func isImageFn(name string) bool {
	switch asciiLower(name) {
	case "linear-gradient", "radial-gradient", "conic-gradient", "repeating-linear-gradient",
		"repeating-radial-gradient", "repeating-conic-gradient", "url", "image", "image-set", "cross-fade", "-webkit-image-set", "element", "paint":
		return true
	}
	return false
}

// keywordLong makes a longhand value from a keyword.
func keywordLong(name, kw string) longval {
	v, _ := textValue(kw)
	return longval{mustProp(name), v}
}

// expandWhiteSpace: normal | pre | pre-wrap | pre-line |
// <'white-space-collapse'> || <'text-wrap-mode'> || <'white-space-trim'>
// (Text 4 section 3.1). The legacy keywords set both longhands; a component
// that is left out takes its initial value.
func expandWhiteSpace(v value) ([]longval, bool) {
	collapse, wrap := "collapse", "wrap"
	seenC, seenW := false, false
	cs := components(v)
	if len(cs) == 0 {
		return nil, false
	}
	for _, c := range cs {
		if v.t.Kind(c[0]) != css.Ident || c[1] != c[0]+1 {
			return nil, false
		}
		w := asciiLower(v.t.Value(c[0]))
		switch {
		case len(cs) == 1 && w == "normal":
		case len(cs) == 1 && w == "pre":
			collapse, wrap = "preserve", "nowrap"
		case len(cs) == 1 && w == "pre-wrap":
			collapse = "preserve"
		case len(cs) == 1 && w == "pre-line":
			collapse = "preserve-breaks"
		case w == "collapse" || w == "discard" || w == "preserve" || w == "preserve-breaks" || w == "preserve-spaces" || w == "break-spaces":
			if seenC {
				return nil, false
			}
			seenC, collapse = true, w
		case w == "wrap" || w == "nowrap":
			if seenW {
				return nil, false
			}
			seenW, wrap = true, w
		default:
			return nil, false
		}
	}
	return []longval{keywordLong("white-space-collapse", collapse), keywordLong("text-wrap-mode", wrap)}, true
}

// expandTextWrap: <'text-wrap-mode'> || <'text-wrap-style'> (Text 4 section 5.2).
func expandTextWrap(v value) ([]longval, bool) {
	mode, sty := "wrap", "auto"
	seenM, seenS := false, false
	cs := components(v)
	if len(cs) == 0 {
		return nil, false
	}
	for _, c := range cs {
		if v.t.Kind(c[0]) != css.Ident || c[1] != c[0]+1 {
			return nil, false
		}
		w := asciiLower(v.t.Value(c[0]))
		switch w {
		case "wrap", "nowrap":
			if seenM {
				return nil, false
			}
			seenM, mode = true, w
		case "auto", "balance", "stable", "pretty", "avoid-short-last-line":
			if seenS {
				return nil, false
			}
			seenS, sty = true, w
		default:
			return nil, false
		}
	}
	return []longval{keywordLong("text-wrap-mode", mode), keywordLong("text-wrap-style", sty)}, true
}
