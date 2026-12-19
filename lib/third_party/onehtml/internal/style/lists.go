package style

import (
	"math"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Grammars for the animation, transition, list-style, flex and white-space
// families, and for the list-valued longhands whose items are keywords,
// names or easing functions. Values are validated, not computed: the computed
// value of these properties is their serialized tokens.

// itemKind says how one item of a comma-separated list is checked.
type itemKind uint8

const (
	itemKeyword  itemKind = iota // one keyword of the handler's kws
	itemName                     // animation-name: none, an identifier or a string
	itemProp                     // transition-property: all, or an identifier; none only alone
	itemEasing                   // an easing function
	itemCount                    // animation-iteration-count: infinite or a non-negative number
	itemTimeline                 // animation-timeline: auto, none, an identifier or scroll() / view()
)

var cssWideWords = "initial inherit unset revert revert-layer default"

func isCSSWide(id string) bool { return identWord(cssWideWords, id) }

func identWord(words, id string) bool {
	for _, w := range splitSpace(words) {
		if w == id {
			return true
		}
	}
	return false
}

// listValue validates a comma-separated list of items of kind k.
func (s *Style) listValue(v value, k itemKind, kws string) (string, bool) {
	n := 0
	ok := true
	hasNone := false
	var canon []string
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		n++
		c := &cur{t: v.t, i: lo, hi: hi}
		var good bool
		switch k {
		case itemKeyword:
			id, isID := c.ident()
			good = isID && c.done() && identWord(kws, id)
		case itemName:
			good = nameItem(c, true)
			if p := strings.TrimSpace(v.t.Text(lo, hi)); asciiEq(p, "none") {
				hasNone = true
			}
		case itemProp:
			good = nameItem(c, false)
			if p := strings.TrimSpace(v.t.Text(lo, hi)); asciiEq(p, "none") {
				hasNone = true
			}
		case itemEasing:
			good = s.easing(c) && c.done()
			if good {
				canon = append(canon, s.canonEasing(v.t, lo, hi))
			}
		case itemCount:
			good = s.countItem(c) && c.done()
		case itemTimeline:
			good = timelineItem(c)
		}
		if !good {
			ok = false
			return false
		}
		return true
	})
	if !ok || n == 0 || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	if k == itemProp && hasNone && n > 1 {
		return "", false
	}
	if k == itemEasing {
		return strings.Join(canon, ", "), true
	}
	return serializeTokens(v.t, v.lo, v.hi), true
}

// nameItem reads a <custom-ident> (not a CSS-wide keyword or "default"), or
// for animation names also a string.
func nameItem(c *cur, allowString bool) bool {
	c.ws()
	if c.i >= c.hi {
		return false
	}
	switch c.kind() {
	case css.String:
		if !allowString {
			return false
		}
		c.i++
	case css.Ident:
		if isCSSWide(asciiLower(c.t.Value(c.i))) {
			return false
		}
		c.i++
	default:
		return false
	}
	return c.done()
}

func timelineItem(c *cur) bool {
	c.ws()
	switch c.kind() {
	case css.Ident:
		id := asciiLower(c.t.Value(c.i))
		if isCSSWide(id) {
			return false
		}
		c.i++
		return c.done()
	case css.Function:
		name := asciiLower(c.t.Value(c.i))
		if name != "scroll" && name != "view" && name != "timeline-scope" {
			return false
		}
		c.i = c.t.Next(c.i)
		return c.done()
	}
	return false
}

func (s *Style) countItem(c *cur) bool {
	if id, ok := peekIdent(c); ok {
		c.ident()
		return id == "infinite"
	}
	r, ok, _ := s.numeric(c)
	if !ok || r.kind != dkNum || r.hasPct || !r.plain() {
		return false
	}
	return r.v >= 0 || math.IsNaN(r.v)
}

// easing reads an <easing-function> at the cursor (Easing Functions 1 §2).
func (s *Style) easing(c *cur) bool {
	c.ws()
	switch c.kind() {
	case css.Ident:
		id := asciiLower(c.t.Value(c.i))
		if !identWord("ease linear ease-in ease-out ease-in-out step-start step-end", id) {
			return false
		}
		c.i++
		return true
	case css.Function:
		name := asciiLower(c.t.Value(c.i))
		lo, hi := c.t.Inner(c.i)
		if !c.t.Closed(c.i) {
			// A function the input ends inside of is still valid in a declaration.
			hi = int(c.t.Toks[c.i].B)
		}
		next := c.t.Next(c.i)
		in := &cur{t: c.t, i: lo, hi: hi}
		var ok bool
		switch name {
		case "cubic-bezier":
			ok = s.cubicBezier(in)
		case "steps":
			ok = s.steps(in)
		case "linear":
			ok = s.linearStops(in)
		}
		if !ok {
			return false
		}
		c.i = next
		return true
	}
	return false
}

func (s *Style) number(c *cur) (float64, bool) {
	r, ok, _ := s.numeric(c)
	if !ok || r.kind != dkNum || r.hasPct || !r.plain() {
		return 0, false
	}
	return r.v, true
}

func (s *Style) cubicBezier(c *cur) bool {
	var v [4]float64
	for i := range v {
		if i > 0 && !c.comma() {
			return false
		}
		x, ok := s.number(c)
		if !ok {
			return false
		}
		v[i] = x
	}
	if !c.done() {
		return false
	}
	return v[0] >= 0 && v[0] <= 1 && v[2] >= 0 && v[2] <= 1
}

func (s *Style) steps(c *cur) bool {
	c.ws()
	if c.kind() != css.Number || !c.t.IsInteger(c.i) {
		return false
	}
	n := c.t.Number(c.i)
	c.i++
	pos := ""
	if c.comma() {
		id, ok := c.ident()
		if !ok || !identWord("jump-start jump-end jump-none jump-both start end", id) {
			return false
		}
		pos = id
	}
	if !c.done() {
		return false
	}
	if pos == "jump-none" {
		return n >= 2
	}
	return n >= 1
}

func (s *Style) linearStops(c *cur) bool {
	stops := 0
	for {
		c.ws()
		if _, ok := s.number(c); !ok {
			return false
		}
		for k := 0; k < 2; k++ {
			c.ws()
			if c.kind() != css.Percentage {
				break
			}
			c.i++
		}
		stops++
		if c.done() {
			return stops >= 2
		}
		if !c.comma() {
			return false
		}
	}
}

// timeOK reads a <time> at the cursor; nonNeg refuses a negative one.
func (s *Style) timeOK(c *cur, nonNeg bool) bool {
	r, ok, _ := s.numeric(c)
	if !ok || r.kind != dkTime || r.hasPct || !r.plain() {
		return false
	}
	return !nonNeg || !(r.v < 0)
}

// layerSlots assigns the components of one layer of a shorthand to slots.
type layerSlots struct {
	vals map[string][2]int
	list []string
}

func (l *layerSlots) set(name string, lo, hi int) bool {
	if _, dup := l.vals[name]; dup {
		return false
	}
	l.vals[name] = [2]int{lo, hi}
	l.list = append(l.list, name)
	return true
}

// layered assembles the longhands of a layered shorthand: every slot becomes a
// comma-separated list with def for the layers that did not set it.
func layered(p Prop, layers []layerSlots, names []string, defs []string, mk func(string) Prop, t *css.Tokens) []longval {
	var out []longval
	for i, name := range names {
		parts := make([]string, len(layers))
		for k, l := range layers {
			if r, ok := l.vals[name]; ok {
				parts[k] = t.Text(r[0], r[1])
			} else {
				parts[k] = defs[i]
			}
		}
		pv, _ := textValue(strings.Join(parts, ", "))
		out = append(out, longval{mk(name), pv})
	}
	covered := coveredBy(out)
	for _, l := range p.leaves(nil) {
		if !covered[l] {
			out = append(out, initialLong(l))
		}
	}
	return out
}

// expandTransition: <single-transition> = [ none | <property> ] || <time> ||
// <easing-function> || <time> || <transition-behavior>, comma separated.
func expandTransition(p Prop, v value) ([]longval, bool) {
	t := v.t
	s := validationStyle()
	var layers []layerSlots
	ok := true
	t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		l := layerSlots{vals: map[string][2]int{}}
		c := &cur{t: t, i: lo, hi: hi}
		times := 0
		n := 0
		for c.ws(); c.i < c.hi; c.ws() {
			n++
			start := c.i
			switch {
			case c.kind() == css.Ident:
				id := asciiLower(t.Value(c.i))
				switch {
				case isCSSWide(id):
					ok = false
				case id == "normal" || id == "allow-discrete":
					c.i++
					ok = l.set("behavior", start, c.i)
				case identWord("ease linear ease-in ease-out ease-in-out step-start step-end", id):
					c.i++
					ok = l.set("timing", start, c.i)
				default:
					c.i++
					ok = l.set("property", start, c.i)
				}
			case c.kind() == css.Function && !isMathFn(t.Value(c.i)):
				ok = s.easing(c) && l.set("timing", start, c.i)
			default:
				if !s.timeOK(c, times == 0) {
					ok = false
					break
				}
				times++
				switch times {
				case 1:
					ok = l.set("duration", start, c.i)
				case 2:
					ok = l.set("delay", start, c.i)
				default:
					ok = false
				}
			}
			if !ok {
				return false
			}
		}
		if n == 0 {
			ok = false
			return false
		}
		layers = append(layers, l)
		return true
	})
	if !ok || len(layers) == 0 || t.Kind(v.hi-1) == css.Comma {
		return nil, false
	}
	if len(layers) > 1 {
		for _, l := range layers {
			if r, has := l.vals["property"]; has && asciiEq(strings.TrimSpace(t.Text(r[0], r[1])), "none") {
				return nil, false
			}
		}
	}
	return layered(p, layers, []string{"property", "duration", "timing", "delay", "behavior"},
		[]string{"all", "0s", "ease", "0s", "normal"}, func(n string) Prop {
			return mustProp(map[string]string{"property": "transition-property", "duration": "transition-duration",
				"timing": "transition-timing-function", "delay": "transition-delay", "behavior": "transition-behavior"}[n])
		}, t), true
}

// expandAnimation: <single-animation> = <time> || <easing-function> || <time> ||
// <iteration-count> || <direction> || <fill-mode> || <play-state> ||
// [ none | <keyframes-name> ], comma separated.
func expandAnimation(p Prop, v value) ([]longval, bool) {
	t := v.t
	s := validationStyle()
	var layers []layerSlots
	ok := true
	t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		l := layerSlots{vals: map[string][2]int{}}
		c := &cur{t: t, i: lo, hi: hi}
		times := 0
		n := 0
		for c.ws(); c.i < c.hi; c.ws() {
			n++
			start := c.i
			switch {
			case c.kind() == css.Ident:
				id := asciiLower(t.Value(c.i))
				c.i++
				switch {
				case isCSSWide(id):
					ok = false
				case id == "auto" && times == 0:
					times++
					ok = l.set("duration", start, c.i)
				case identWord("ease linear ease-in ease-out ease-in-out step-start step-end", id) && !has(l, "timing"):
					ok = l.set("timing", start, c.i)
				case id == "infinite" && !has(l, "count"):
					ok = l.set("count", start, c.i)
				case identWord("normal reverse alternate alternate-reverse", id) && !has(l, "direction"):
					ok = l.set("direction", start, c.i)
				case id == "none":
					if !has(l, "name") {
						ok = l.set("name", start, c.i)
					} else {
						ok = l.set("fill", start, c.i)
					}
				case identWord("forwards backwards both", id) && !has(l, "fill"):
					ok = l.set("fill", start, c.i)
				case identWord("running paused", id) && !has(l, "state"):
					ok = l.set("state", start, c.i)
				default:
					ok = l.set("name", start, c.i)
				}
			case c.kind() == css.String:
				c.i++
				ok = l.set("name", start, c.i)
			case c.kind() == css.Function && !isMathFn(t.Value(c.i)):
				ok = s.easing(c) && l.set("timing", start, c.i)
			case c.kind() == css.Number:
				if !s.countItem(c) {
					ok = false
					break
				}
				ok = l.set("count", start, c.i)
			default:
				if !s.timeOK(c, times == 0) {
					ok = false
					break
				}
				times++
				switch times {
				case 1:
					ok = l.set("duration", start, c.i)
				case 2:
					ok = l.set("delay", start, c.i)
				default:
					ok = false
				}
			}
			if !ok {
				return false
			}
		}
		if n == 0 {
			ok = false
			return false
		}
		layers = append(layers, l)
		return true
	})
	if !ok || len(layers) == 0 || t.Kind(v.hi-1) == css.Comma {
		return nil, false
	}
	return layered(p, layers, []string{"name", "duration", "timing", "delay", "count", "direction", "fill", "state"},
		[]string{"none", "auto", "ease", "0s", "1", "normal", "none", "running"}, func(n string) Prop {
			return mustProp(map[string]string{"name": "animation-name", "duration": "animation-duration",
				"timing": "animation-timing-function", "delay": "animation-delay-start", "count": "animation-iteration-count",
				"direction": "animation-direction", "fill": "animation-fill-mode", "state": "animation-play-state"}[n])
		}, t), true
}

func has(l layerSlots, name string) bool { _, ok := l.vals[name]; return ok }

// expandAnimationDelay: [ <time> <time>? ]#, setting the start and the end.
func expandAnimationDelay(p Prop, v value) ([]longval, bool) {
	t := v.t
	s := validationStyle()
	var starts, ends []string
	ok := true
	t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		c := &cur{t: t, i: lo, hi: hi}
		var texts []string
		for c.ws(); c.i < c.hi; c.ws() {
			start := c.i
			if !s.timeOK(c, false) || len(texts) == 2 {
				ok = false
				return false
			}
			texts = append(texts, t.Text(start, c.i))
		}
		if len(texts) == 0 {
			ok = false
			return false
		}
		starts = append(starts, texts[0])
		if len(texts) == 2 {
			ends = append(ends, texts[1])
		} else {
			ends = append(ends, "0s")
		}
		return true
	})
	if !ok || len(starts) == 0 || t.Kind(v.hi-1) == css.Comma {
		return nil, false
	}
	a, _ := textValue(strings.Join(starts, ", "))
	b, _ := textValue(strings.Join(ends, ", "))
	return []longval{{mustProp("animation-delay-start"), a}, {mustProp("animation-delay-end"), b}}, true
}

// expandListStyle: <'list-style-position'> || <'list-style-image'> || <'list-style-type'>.
func expandListStyle(p Prop, v value) ([]longval, bool) {
	t := v.t
	var typ, pos, img *[2]int
	nones := 0
	for _, c := range components(v) {
		r := c
		switch {
		case t.Kind(c[0]) == css.URL || t.Kind(c[0]) == css.Function && (isImageFn(t.Value(c[0])) && !identWord("symbols", asciiLower(t.Value(c[0]))) || isImageLightDark(t, c[0])):
			if img != nil {
				return nil, false
			}
			img = &r
		case t.Kind(c[0]) == css.Ident:
			id := asciiLower(t.Value(c[0]))
			switch {
			case isCSSWide(id):
				return nil, false
			case id == "inside" || id == "outside":
				if pos != nil {
					return nil, false
				}
				pos = &r
			case id == "none":
				nones++
			default:
				if typ != nil {
					return nil, false
				}
				typ = &r
			}
		case t.Kind(c[0]) == css.String || t.Kind(c[0]) == css.Function && asciiEq(t.Value(c[0]), "symbols"):
			if typ != nil {
				return nil, false
			}
			typ = &r
		default:
			return nil, false
		}
	}
	// Each "none" stands for whichever of type and image is not otherwise set.
	free := 0
	if typ == nil {
		free++
	}
	if img == nil {
		free++
	}
	if nones > free {
		return nil, false
	}
	if len(components(v)) == 0 {
		return nil, false
	}
	if typ != nil && !accepts(mustProp("list-style-type"), pieceValue(v, typ[0], typ[1])) {
		return nil, false
	}
	pv := func(r *[2]int, name string) longval {
		if r == nil {
			if nones > 0 && (name == "list-style-type" || name == "list-style-image") {
				nv, _ := textValue("none")
				return longval{mustProp(name), nv}
			}
			return initialLong(mustProp(name))
		}
		return longval{mustProp(name), pieceValue(v, r[0], r[1])}
	}
	return []longval{pv(typ, "list-style-type"), pv(pos, "list-style-position"), pv(img, "list-style-image")}, true
}

// expandFlex: none | [ <'flex-grow'> <'flex-shrink'>? || <'flex-basis'> ] (Flexbox 1 §7.1.1).
func expandFlex(p Prop, v value) ([]longval, bool) {
	t := v.t
	cs := components(v)
	mk := func(grow, shrink, basis string) ([]longval, bool) {
		g, _ := textValue(grow)
		s, _ := textValue(shrink)
		b, _ := textValue(basis)
		return []longval{{mustProp("flex-grow"), g}, {mustProp("flex-shrink"), s}, {mustProp("flex-basis"), b}}, true
	}
	if len(cs) == 0 || len(cs) > 3 {
		return nil, false
	}
	if len(cs) == 1 {
		pv := pieceValue(v, cs[0][0], cs[0][1])
		switch {
		case identIn(pv, "none"):
			return mk("0", "0", "auto")
		case identIn(pv, "auto"):
			return mk("1", "1", "auto")
		}
	}
	isNum := func(c [2]int) bool {
		if t.Kind(c[0]) == css.Number {
			return c[1] == t.Next(c[0]) && t.Number(c[0]) >= 0
		}
		// A calc() that resolves to a number is a flex factor too (Values 4,
		// 10.1); one that resolves to a length is left for the basis.
		return t.Kind(c[0]) == css.Function && accepts(mustProp("flex-grow"), pieceValue(v, c[0], c[1]))
	}
	basisOK := func(c [2]int) bool { return accepts(mustProp("flex-basis"), pieceValue(v, c[0], c[1])) }
	text := func(c [2]int) string { return t.Text(c[0], c[1]) }
	// A leading basis is a length or keyword, never a bare number: a unitless
	// zero not preceded by two flex factors is a factor (Flexbox 1, 7.1.1), so
	// "0 0 4" is factor, factor, invalid basis and the whole declaration drops.
	lead := func(c [2]int) bool { return t.Kind(c[0]) != css.Number && basisOK(c) }
	switch len(cs) {
	case 1:
		if isNum(cs[0]) {
			return mk(text(cs[0]), "1", "0%")
		}
		if basisOK(cs[0]) {
			return mk("1", "1", text(cs[0]))
		}
	case 2:
		if isNum(cs[0]) && isNum(cs[1]) {
			return mk(text(cs[0]), text(cs[1]), "0%")
		}
		if isNum(cs[0]) && basisOK(cs[1]) {
			return mk(text(cs[0]), "1", text(cs[1]))
		}
		if lead(cs[0]) && isNum(cs[1]) {
			return mk(text(cs[1]), "1", text(cs[0]))
		}
	case 3:
		if isNum(cs[0]) && isNum(cs[1]) && basisOK(cs[2]) {
			return mk(text(cs[0]), text(cs[1]), text(cs[2]))
		}
		if lead(cs[0]) && isNum(cs[1]) && isNum(cs[2]) {
			return mk(text(cs[1]), text(cs[2]), text(cs[0]))
		}
	}
	return nil, false
}

// keywordSlots expands a shorthand whose longhands each take one keyword of a
// fixed set, in any order, each at most once; slots not written reset.
func keywordSlots(p Prop, v value, slots [][2]string) ([]longval, bool) {
	cs := components(v)
	if len(cs) == 0 || len(cs) > len(slots) {
		return nil, false
	}
	got := make([]*[2]int, len(slots))
	for _, c := range cs {
		pv := pieceValue(v, c[0], c[1])
		matched := false
		for k, sl := range slots {
			if got[k] == nil && identIn(pv, sl[1]) {
				r := c
				got[k] = &r
				matched = true
				break
			}
		}
		if !matched {
			return nil, false
		}
	}
	var out []longval
	for k, sl := range slots {
		lp := mustProp(sl[0])
		if got[k] == nil {
			out = append(out, initialLong(lp))
		} else {
			out = append(out, longval{lp, pieceValue(v, got[k][0], got[k][1])})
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

func expandFlexFlow(p Prop, v value) ([]longval, bool) {
	return keywordSlots(p, v, [][2]string{
		{"flex-direction", "row row-reverse column column-reverse"},
		{"flex-wrap", "nowrap wrap wrap-reverse"}})
}

// --- single-property validators ---

// backgroundImageValue: [ none | <image> ]#.
func (s *Style) imageList(v value) (string, bool) {
	ok := true
	n := 0
	v.t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		n++
		c := &cur{t: v.t, i: lo, hi: hi}
		c.ws()
		switch {
		case c.kind() == css.URL:
		case c.kind() == css.Ident && asciiEq(v.t.Value(c.i), "none"):
		case c.kind() == css.Function && (isImageFn(v.t.Value(c.i)) || asciiEq(v.t.Value(c.i), "url") || isImageLightDark(v.t, c.i)):
		default:
			ok = false
			return false
		}
		c.i = c.t.Next(c.i)
		ok = c.done()
		return ok
	})
	if !ok || n == 0 || v.t.Kind(v.hi-1) == css.Comma {
		return "", false
	}
	return s.resolveContainerUnits(s.resolveLightDark(serializeTokens(v.t, v.lo, v.hi))), true
}

// resolveContainerUnits replaces the container query units in an image value
// (the stops and positions of a gradient) with pixels, as Containment 3,
// "Container Relative Lengths", asks of lengths. A gradient keeps its source
// text otherwise, so the units would reach the consumer unmeasured. Without
// containers whose sizes are known the text stays as written.
func (s *Style) resolveContainerUnits(text string) string {
	if s.el == nil || s.el.Containers == nil || !strings.Contains(asciiLower(text), "cq") {
		return text
	}
	t, err := css.Tokenize(text, nil)
	if err != nil {
		return text
	}
	lc := s.lenCtx()
	for i := len(t.Toks) - 1; i >= 0; i-- {
		if t.Kind(i) != css.Dimension {
			continue
		}
		u := asciiLower(t.Unit(i))
		if len(u) < 3 || u[0] != 'c' || u[1] != 'q' {
			continue
		}
		if _, f, ok := lc.unit(u); ok {
			tok := &t.Toks[i]
			text = text[:tok.Start] + pxString(t.Number(i)*f) + text[tok.End:]
		}
	}
	return text
}

var geometryBoxes = "border-box padding-box content-box margin-box fill-box stroke-box view-box"

// clipPathValue: none | <url> | <basic-shape> || <geometry-box> | <geometry-box>.
func (s *Style) clipPathValue(v value) (string, bool) {
	t := v.t
	cs := components(v)
	if len(cs) == 0 || len(cs) > 2 {
		return "", false
	}
	shape, box := 0, 0
	for _, c := range cs {
		switch {
		case t.Kind(c[0]) == css.URL:
			shape++
		case t.Kind(c[0]) == css.Function:
			if !identWord("inset circle ellipse polygon path rect xywh shape url", asciiLower(t.Value(c[0]))) {
				return "", false
			}
			shape++
		case t.Kind(c[0]) == css.Ident:
			id := asciiLower(t.Value(c[0]))
			switch {
			case id == "none" && len(cs) == 1:
				return "none", true
			case identWord(geometryBoxes, id):
				box++
			default:
				return "", false
			}
		default:
			return "", false
		}
	}
	if shape > 1 || box > 1 || len(cs) == 2 && (shape == 0 || box == 0) {
		return "", false
	}
	return serializeTokens(v.t, v.lo, v.hi), true
}

// speakValue: the CSS Speech 'speak' keywords, with the legacy ones.
func speakAsValue(v value) (string, bool) {
	cs := components(v)
	if len(cs) == 0 || len(cs) > 3 {
		return "", false
	}
	var mode, digits, punct int
	for _, c := range cs {
		pv := pieceValue(v, c[0], c[1])
		switch {
		case identIn(pv, "normal"):
			if len(cs) != 1 {
				return "", false
			}
			mode++
		case identIn(pv, "spell-out"):
			mode++
		case identIn(pv, "digits"):
			digits++
		case identIn(pv, "literal-punctuation no-punctuation"):
			punct++
		default:
			return "", false
		}
	}
	if mode > 1 || digits > 1 || punct > 1 {
		return "", false
	}
	return serializeTokens(v.t, v.lo, v.hi), true
}

// contentValue: normal | none | [ <content-item> ]+ [ / [ <string> | <counter> | attr() ]+ ]?
// (CSS Generated Content 3 §2).
func (s *Style) contentValue(v value) (string, bool) {
	t := v.t
	cs := components(v)
	if len(cs) == 0 {
		return "", false
	}
	if len(cs) == 1 && t.Kind(cs[0][0]) == css.Ident && identWord("normal none", asciiLower(t.Value(cs[0][0]))) {
		return asciiLower(t.Value(cs[0][0])), true
	}
	alt := false
	items := 0
	for _, c := range cs {
		switch {
		case t.IsDelim(c[0], '/'):
			if alt || items == 0 {
				return "", false
			}
			alt, items = true, 0
			continue
		case t.Kind(c[0]) == css.String:
		case t.Kind(c[0]) == css.URL:
			if alt {
				return "", false
			}
		case t.Kind(c[0]) == css.Ident:
			if alt || !identWord("open-quote close-quote no-open-quote no-close-quote", asciiLower(t.Value(c[0]))) {
				return "", false
			}
		case t.Kind(c[0]) == css.Function:
			name := asciiLower(t.Value(c[0]))
			lo, hi := t.Inner(c[0])
			args := 0
			t.SplitComma(lo, hi, func(a, b int) bool {
				if x, y := t.TrimWS(a, b); y > x {
					args++
				}
				return true
			})
			switch name {
			case "counter":
				if args < 1 || args > 2 {
					return "", false
				}
			case "counters":
				if args < 2 || args > 3 {
					return "", false
				}
			case "attr", "string", "content", "leader", "target-counter", "target-counters", "target-text", "element", "image-set", "cross-fade":
				if args < 1 && name != "content" {
					return "", false
				}
				if alt && !identWord("attr", name) {
					return "", false
				}
			default:
				if alt || !isImageFn(name) {
					return "", false
				}
			}
		default:
			return "", false
		}
		items++
	}
	if items == 0 {
		return "", false
	}
	return serializeTokens(v.t, v.lo, v.hi), true
}

// runningPosition: running(<custom-ident>), a position value of CSS Generated
// Content for Paged Media.
func runningPosition(v value) bool {
	t := v.t
	cs := components(v)
	if len(cs) != 1 || t.Kind(cs[0][0]) != css.Function || !asciiEq(t.Value(cs[0][0]), "running") {
		return false
	}
	lo, hi := t.Inner(cs[0][0])
	lo, hi = t.TrimWS(lo, hi)
	return hi == lo+1 && t.Kind(lo) == css.Ident && !isCSSWide(asciiLower(t.Value(lo)))
}

// expandBackgroundPosition: [ <position> ]# split into the x and y longhands
// (Backgrounds 3 §3.6, with the offset forms of Values 4 §9.4).
func expandBackgroundPosition(p Prop, v value) ([]longval, bool) {
	t := v.t
	var xs, ys []string
	ok := true
	t.SplitComma(v.lo, v.hi, func(lo, hi int) bool {
		x, y, good := positionPair(newValue(t, lo, hi))
		if !good {
			ok = false
			return false
		}
		xs, ys = append(xs, x), append(ys, y)
		return true
	})
	if !ok || len(xs) == 0 || t.Kind(v.hi-1) == css.Comma {
		return nil, false
	}
	xv, _ := textValue(strings.Join(xs, ", "))
	yv, _ := textValue(strings.Join(ys, ", "))
	return []longval{{mustProp("background-position-x"), xv}, {mustProp("background-position-y"), yv}}, true
}

func positionPair(v value) (x, y string, ok bool) {
	t := v.t
	cs := components(v)
	isKW := func(c [2]int, words string) bool {
		return t.Kind(c[0]) == css.Ident && identWord(words, asciiLower(t.Value(c[0])))
	}
	isLP := func(c [2]int) bool {
		return accepts(mustProp("margin-top"), pieceValue(v, c[0], c[1])) && !isKW(c, "auto")
	}
	text := func(c [2]int) string { return t.Text(c[0], c[1]) }
	switch len(cs) {
	case 1:
		switch {
		case isKW(cs[0], "left right"):
			return text(cs[0]), "center", true
		case isKW(cs[0], "top bottom"):
			return "center", text(cs[0]), true
		case isKW(cs[0], "center"):
			return "center", "center", true
		case isLP(cs[0]):
			return text(cs[0]), "center", true
		}
	case 2:
		a, b := cs[0], cs[1]
		switch {
		case (isKW(a, "left right center") || isLP(a)) && (isKW(b, "top bottom center") || isLP(b)):
			return text(a), text(b), true
		case isKW(a, "top bottom center") && isKW(b, "left right center"):
			return text(b), text(a), true
		}
	case 3, 4:
		type group struct {
			kw  string
			txt string
		}
		var gs []group
		for i := 0; i < len(cs); i++ {
			if !isKW(cs[i], "left right top bottom center") {
				return "", "", false
			}
			g := group{kw: asciiLower(t.Value(cs[i][0])), txt: text(cs[i])}
			if i+1 < len(cs) && isLP(cs[i+1]) {
				if g.kw == "center" {
					return "", "", false
				}
				g.txt += " " + text(cs[i+1])
				i++
			}
			gs = append(gs, g)
		}
		if len(gs) != 2 {
			return "", "", false
		}
		a, b := gs[0], gs[1]
		horiz := func(k string) bool { return k == "left" || k == "right" || k == "center" }
		vert := func(k string) bool { return k == "top" || k == "bottom" || k == "center" }
		switch {
		case horiz(a.kw) && vert(b.kw):
			return a.txt, b.txt, true
		case vert(a.kw) && horiz(b.kw):
			return b.txt, a.txt, true
		}
	}
	return "", "", false
}

// coveredBy is the set of properties a list of longhand values sets, a
// shorthand in the list counting for all its own longhands.
func coveredBy(out []longval) map[Prop]bool {
	covered := map[Prop]bool{}
	for _, l := range out {
		for _, x := range l.p.leaves(nil) {
			covered[x] = true
		}
	}
	return covered
}

// canonEasing serializes an easing function already found valid in tokens
// [lo, hi) the way browsers do (Easing Functions 1 and 2, serialization):
// step-start and step-end are steps(1, start) and steps(1), a steps() with
// the default jump leaves it out and "end" and "start" are the jump terms'
// short forms (jump-start, jump-none and jump-both are kept as written, jump-end
// is the default), and linear() lists every stop with its input.
func (s *Style) canonEasing(t *css.Tokens, lo, hi int) string {
	c := &cur{t: t, i: lo, hi: hi}
	c.ws()
	if c.kind() == css.Ident {
		id := asciiLower(t.Value(c.i))
		switch id {
		case "step-start":
			return "steps(1, start)"
		case "step-end":
			return "steps(1)"
		}
		return id
	}
	name := asciiLower(t.Value(c.i))
	ilo, ihi := t.Inner(c.i)
	if !t.Closed(c.i) {
		ihi = int(t.Toks[c.i].B)
	}
	in := &cur{t: t, i: ilo, hi: ihi}
	switch name {
	case "cubic-bezier":
		var parts [4]string
		for i := range parts {
			if i > 0 {
				in.comma()
			}
			x, _ := s.number(in)
			parts[i] = fmtNum(x)
		}
		return "cubic-bezier(" + strings.Join(parts[:], ", ") + ")"
	case "steps":
		in.ws()
		n := fmtNum(t.Number(in.i))
		in.i++
		if in.comma() {
			id, _ := in.ident()
			switch asciiLower(id) {
			case "start", "jump-start", "jump-none", "jump-both":
				return "steps(" + n + ", " + asciiLower(id) + ")"
			}
		}
		return "steps(" + n + ")"
	case "linear":
		return s.canonLinear(in)
	}
	return serializeTokens(t, lo, hi)
}

// canonLinear writes the stops of a linear() function with their inputs
// filled in (Easing Functions 2, linear() parsing): the first input is 0% and
// the last 100% unless given, an input never goes below an earlier one, a stop
// with two inputs becomes two stops, and the stops between given inputs are
// spaced evenly.
func (s *Style) canonLinear(c *cur) string {
	type stop struct {
		out, in float64
		has     bool
	}
	var stops []stop
	for {
		c.ws()
		out, _ := s.number(c)
		n := 0
		for k := 0; k < 2; k++ {
			c.ws()
			if c.kind() != css.Percentage {
				break
			}
			stops = append(stops, stop{out, c.t.Number(c.i), true})
			c.i++
			n++
		}
		if n == 0 {
			stops = append(stops, stop{out: out})
		}
		if c.done() || !c.comma() {
			break
		}
	}
	if len(stops) > 0 {
		if !stops[0].has {
			stops[0].in, stops[0].has = 0, true
		}
		if last := &stops[len(stops)-1]; !last.has {
			last.in, last.has = 100, true
		}
	}
	high := math.Inf(-1)
	for i := range stops {
		if stops[i].has {
			stops[i].in = math.Max(stops[i].in, high)
			high = stops[i].in
		}
	}
	for i := 0; i < len(stops); i++ {
		if stops[i].has {
			continue
		}
		j := i
		for !stops[j].has {
			j++
		}
		from, to := stops[i-1].in, stops[j].in
		for k := i; k < j; k++ {
			stops[k].in = from + (to-from)*float64(k-i+1)/float64(j-i+1)
			stops[k].has = true
		}
		i = j
	}
	parts := make([]string, len(stops))
	for i, st := range stops {
		parts[i] = fmtNum(st.out) + " " + fmtNum(st.in) + "%"
	}
	return "linear(" + strings.Join(parts, ", ") + ")"
}
