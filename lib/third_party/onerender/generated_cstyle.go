package onerender

import (
	"strings"

	"recursiveai.org/go/onefont"
)

// Author-defined counter styles (CSS Counter Styles 3 section 3): the
// @counter-style rules of a document. Predefined styles live in
// generated_counters.go; a rule extending one of them reads it through
// predefinedRepr.

// maxCounterRepr bounds the length of a representation in characters: CSS
// Counter Styles 3 section 2 lets a style give up (and use its fallback) for
// representations longer than 60 characters, which keeps a huge counter value
// from building an enormous string.
const maxCounterRepr = 256

// maxCounterStyles bounds the counter styles one document defines.
const maxCounterStyles = 4096

// counterSystemKind is the algorithm of a counter style.
type counterSystemKind uint8

const (
	cskSymbolic counterSystemKind = iota
	cskCyclic
	cskNumeric
	cskAlphabetic
	cskAdditive
	cskFixed
	cskExtends
	// cskNative is a longhand style with its own algorithm (CSS Counter
	// Styles 3 section 7): the Chinese styles and ethiopic-numeric.
	cskNative
)

// counterBound is one end of a range: a number or infinity.
type counterBound struct {
	v   int
	inf bool
}

// counterRange is one [lo, hi] of a range descriptor.
type counterRange struct{ lo, hi counterBound }

// userCounterStyle is one @counter-style rule. A descriptor the rule did not
// give is left unset and reads from the style it extends (or its initial
// value).
type userCounterStyle struct {
	sys       counterSystemKind
	first     int      // fixed: the first symbol value
	ext       string   // extends: the style name
	symbols   []string // nil when not given
	additive  []additiveTerm
	hasAdd    bool
	negPre    string
	negPost   string
	hasNeg    bool
	prefix    string
	hasPrefix bool
	suffix    string
	hasSuffix bool
	ranges    []counterRange
	hasRange  bool // false means auto
	padN      int
	padS      string
	hasPad    bool
	fallback  string
	hasFall   bool
	native    func(n int) (string, bool) // cskNative: the magnitude's representation
}

// counterStyleSet holds the counter styles of a document by name. The zero
// value (and nil) defines none.
type counterStyleSet struct {
	by map[string]*userCounterStyle
}

// effectiveCounterStyle is a style with every extends resolved.
type effectiveCounterStyle struct {
	u    userCounterStyle // the descriptors after inheritance
	base string           // a predefined style the chain ends in, if any
}

// lookup finds a style by name: the document's own rules first (names are
// case-sensitive), then the predefined styles, which match without regard to
// ASCII case (CSS Counter Styles 3 section 3).
func (cs *counterStyleSet) lookup(name string) *userCounterStyle {
	if cs != nil && cs.by != nil {
		if u := cs.by[canonicalCounterName(name)]; u != nil {
			return u
		}
	}
	if len(name) > 8 && asciiLower(name[:8]) == "symbols(" {
		if u, ok := parseSymbolsFunction(name); ok {
			return u
		}
		return nil
	}
	return builtinCounterStyles().by[asciiLower(name)]
}

// parseSymbolsFunction reads symbols() (CSS Counter Styles 3 section 4): an
// anonymous style with a space as its suffix and decimal as its fallback.
// Images are not supported as symbols and make the function invalid, as do
// too few symbols for the system.
func parseSymbolsFunction(s string) (*userCounterStyle, bool) {
	s = trimSpace(s)
	if len(s) < 9 || asciiLower(s[:8]) != "symbols(" || s[len(s)-1] != ')' {
		return nil, false
	}
	f := fields(s[8 : len(s)-1])
	u := &userCounterStyle{sys: cskSymbolic, suffix: " ", hasSuffix: true}
	if len(f) > 0 {
		switch asciiLower(f[0]) {
		case "cyclic":
			u.sys = cskCyclic
		case "numeric":
			u.sys = cskNumeric
		case "alphabetic":
			u.sys = cskAlphabetic
		case "symbolic":
		case "fixed":
			u.sys, u.first = cskFixed, 1
		default:
			f = append([]string{"symbolic"}, f...)
		}
	}
	for _, t := range f[1:] {
		if t == "" || t[0] != '"' && t[0] != '\'' {
			return nil, false
		}
		v, n, ok := readCSSString(t)
		if !ok || n != len(t) {
			return nil, false
		}
		u.symbols = append(u.symbols, v)
	}
	min := 1
	if u.sys == cskNumeric || u.sys == cskAlphabetic {
		min = 2
	}
	if len(u.symbols) < min {
		return nil, false
	}
	return u, true
}

// resolve follows extends links (CSS Counter Styles 3 section 3.1.7). An
// unknown name or a cycle extends decimal.
func (cs *counterStyleSet) resolve(u *userCounterStyle) effectiveCounterStyle {
	chain := []*userCounterStyle{u}
	base := ""
	for len(chain) < 32 {
		last := chain[len(chain)-1]
		if last.sys != cskExtends {
			break
		}
		nx := cs.lookup(last.ext)
		if nx == nil {
			// The bullets are drawn rather than written; any other unknown
			// name extends decimal.
			base = asciiLower(last.ext)
			if !isSymbolStyle(base) {
				nx = builtinCounterStyles().by["decimal"]
				base = ""
			}
		}
		if nx == nil {
			break
		}
		cycle := -1
		for i, c := range chain {
			if c == nx {
				cycle = i
			}
		}
		if cycle >= 0 {
			// Every style in a cycle extends decimal (section 3.1.7), so
			// the cycle adds none of its descriptors to the styles that
			// lead into it.
			chain = chain[:cycle+1]
			base = "decimal"
			break
		}
		chain = append(chain, nx)
	}
	if last := chain[len(chain)-1]; last.sys == cskExtends && base == "" {
		base = "decimal"
	}
	// Descriptors come from the nearest style in the chain that gives them.
	var e effectiveCounterStyle
	e.base = base
	e.u = *chain[len(chain)-1]
	for i := len(chain) - 2; i >= 0; i-- {
		c := chain[i]
		if c.symbols != nil {
			e.u.symbols = c.symbols
		}
		if c.hasAdd {
			e.u.additive, e.u.hasAdd = c.additive, true
		}
		if c.hasNeg {
			e.u.negPre, e.u.negPost, e.u.hasNeg = c.negPre, c.negPost, true
		}
		if c.hasPrefix {
			e.u.prefix, e.u.hasPrefix = c.prefix, true
		}
		if c.hasSuffix {
			e.u.suffix, e.u.hasSuffix = c.suffix, true
		}
		if c.hasRange {
			e.u.ranges, e.u.hasRange = c.ranges, true
		}
		if c.hasPad {
			e.u.padN, e.u.padS, e.u.hasPad = c.padN, c.padS, true
		}
		if c.hasFall {
			e.u.fallback, e.u.hasFall = c.fallback, true
		}
	}
	return e
}

// text writes n in the named counter style, the way counter() does: the
// style's own algorithm, then its fallback when it cannot represent n. ok is
// false for none.
func (cs *counterStyleSet) text(n int, name string) (string, bool) {
	return cs.textDepth(n, name, 0, orientHoriz)
}

// textFor is text for an element with the given direction and writing mode,
// which the disclosure styles' triangles follow.
func (cs *counterStyleSet) textFor(n int, name string, o orient) (string, bool) {
	return cs.textDepth(n, name, 0, o)
}

func (cs *counterStyleSet) textDepth(n int, name string, depth int, o orient) (string, bool) {
	if u := cs.lookup(name); u != nil {
		if depth > 16 {
			return decimalText(n), true
		}
		e := cs.resolve(u)
		if t, ok := e.represent(n, o); ok {
			return t, true
		}
		fb := "decimal"
		if e.u.hasFall {
			fb = e.u.fallback
		}
		return cs.textDepth(n, fb, depth+1, o)
	}
	return counterValueTextFor(n, name, o)
}

// marker writes the text of a list marker: prefix, the counter and suffix.
func (cs *counterStyleSet) marker(n int, name string, o orient) (string, bool) {
	t, ok := cs.textDepth(n, name, 0, o)
	if !ok {
		return "", false
	}
	pre, suf := cs.affixes(name, 0)
	return pre + t + suf, true
}

// affixes gives a style's prefix and suffix, reading through extends.
func (cs *counterStyleSet) affixes(name string, depth int) (pre, suf string) {
	u := cs.lookup(name)
	if u == nil {
		return "", markerSuffix(asciiLower(name))
	}
	e := cs.resolve(u)
	if e.u.hasPrefix {
		pre = e.u.prefix
	}
	switch {
	case e.u.hasSuffix:
		suf = e.u.suffix
	case e.base != "":
		suf = markerSuffix(e.base)
	default:
		suf = ". "
	}
	return pre, suf
}

// inRange reports whether n is in the style's range (CSS Counter Styles 3
// section 3.4); auto depends on the system.
func (e *effectiveCounterStyle) inRange(n int) bool {
	if e.u.hasRange {
		for _, r := range e.u.ranges {
			if (r.lo.inf || n >= r.lo.v) && (r.hi.inf || n <= r.hi.v) {
				return true
			}
		}
		return false
	}
	switch e.u.sys {
	case cskAlphabetic, cskSymbolic:
		return n >= 1
	case cskAdditive:
		return n >= 0
	case cskFixed:
		return n >= e.u.first && n-e.u.first < len(e.u.symbols)
	}
	return true
}

// represent builds the representation of n with the style's algorithm, its
// padding and negative sign. ok is false when the style cannot represent n,
// which sends it to the fallback style.
func (e *effectiveCounterStyle) represent(n int, o orient) (string, bool) {
	if !e.inRange(n) {
		return "", false
	}
	var body string
	neg := false
	if e.base != "" && e.u.sys == cskExtends {
		t, ok := symbolRepr(n, e.base, o)
		if !ok {
			return "", false
		}
		body = t
	} else {
		a := n
		// Cyclic and fixed styles write negative values as they are; the
		// others write the magnitude with the negative sign (section 3.1).
		if n < 0 && e.u.sys != cskCyclic && e.u.sys != cskFixed && e.u.sys != cskExtends {
			neg = true
			if a == -a { // the most negative int has no positive twin
				return "", false
			}
			a = -a
		}
		sy := e.u.symbols
		switch e.u.sys {
		case cskCyclic:
			if len(sy) == 0 {
				return "", false
			}
			body = sy[((a-1)%len(sy)+len(sy))%len(sy)]
		case cskFixed:
			i := a - e.u.first
			if i < 0 || i >= len(sy) {
				return "", false
			}
			body = sy[i]
		case cskSymbolic:
			if len(sy) == 0 || a < 1 {
				return "", false
			}
			reps := (a + len(sy) - 1) / len(sy)
			s := sy[(a-1)%len(sy)]
			if reps*max(1, len(s)) > maxCounterRepr {
				return "", false
			}
			body = strings.Repeat(s, reps)
		case cskAlphabetic:
			if len(sy) < 2 || a < 1 {
				return "", false
			}
			var parts []string
			for v := a; v > 0; {
				v--
				parts = append(parts, sy[v%len(sy)])
				v /= len(sy)
				if len(parts) > maxCounterRepr {
					return "", false
				}
			}
			var b strings.Builder
			for i := len(parts) - 1; i >= 0; i-- {
				b.WriteString(parts[i])
			}
			body = b.String()
		case cskNumeric:
			if len(sy) < 2 {
				return "", false
			}
			if a == 0 {
				body = sy[0]
				break
			}
			var parts []string
			for v := a; v > 0; v /= len(sy) {
				parts = append(parts, sy[v%len(sy)])
			}
			var b strings.Builder
			for i := len(parts) - 1; i >= 0; i-- {
				b.WriteString(parts[i])
			}
			body = b.String()
		case cskNative:
			if e.u.native == nil {
				return "", false
			}
			t, ok := e.u.native(a)
			if !ok {
				return "", false
			}
			body = t
		case cskAdditive:
			t, ok := additiveText(e.u.additive, a)
			if !ok {
				return "", false
			}
			body = t
		default:
			return "", false
		}
	}
	if len([]rune(body)) > maxCounterRepr {
		return "", false
	}
	// Padding counts the negative sign (section 3.5).
	if neg {
		pre, post := "-", ""
		if e.u.hasNeg {
			pre, post = e.u.negPre, e.u.negPost
		}
		if e.u.hasPad && e.u.padN > 0 {
			have := graphemeCount(pre) + graphemeCount(body) + graphemeCount(post)
			body = padCounter(body, e.u.padS, e.u.padN-have)
		}
		return pre + body + post, true
	}
	if e.u.hasPad && e.u.padN > 0 {
		body = padCounter(body, e.u.padS, e.u.padN-graphemeCount(body))
	}
	return body, true
}

// graphemeCount is the length of s in extended grapheme clusters, the unit
// padding is measured in (CSS Counter Styles 3 section 3.5).
func graphemeCount(s string) int {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 || s[i] == '\r' {
			ascii = false
			break
		}
	}
	if ascii {
		return len(s)
	}
	n := 0
	for range onefont.Graphemes(s) {
		n++
	}
	return n
}

func padCounter(body, sym string, missing int) string {
	if missing <= 0 || sym == "" {
		return body
	}
	k := graphemeCount(sym)
	n := (missing + k - 1) / k
	if n*k > maxCounterRepr {
		n = maxCounterRepr / k
	}
	return strings.Repeat(sym, n) + body
}

// additiveText is the additive algorithm (CSS Counter Styles 3 section
// 3.1.5): the greedy sum of the largest weights; a zero value uses a zero
// weight when the style has one.
func additiveText(terms []additiveTerm, n int) (string, bool) {
	if n == 0 {
		for _, t := range terms {
			if t.w == 0 {
				return t.s, true
			}
		}
		return "", false
	}
	var b strings.Builder
	total := 0
	for _, t := range terms {
		if t.w <= 0 || n <= 0 {
			continue
		}
		if k := n / t.w; k > 0 {
			if total += k * max(1, len(t.s)); total > maxCounterRepr {
				return "", false
			}
			b.WriteString(strings.Repeat(t.s, k))
			n -= k * t.w
		}
	}
	if n != 0 {
		return "", false
	}
	return b.String(), true
}

// parseCounterStyleRule reads one @counter-style rule. Names that cannot be
// defined, and rules whose system lacks the symbols it needs, define nothing
// (CSS Counter Styles 3 sections 3 and 3.8).
func parseCounterStyleRule(name string, decls func(yield func(name, value string) bool)) (*userCounterStyle, bool) {
	if name == "" || strings.ContainsAny(name, " \t\n\"'(),") {
		return nil, false
	}
	switch asciiLower(name) {
	case "none", "decimal", "disc", "square", "circle", "disclosure-open", "disclosure-closed",
		"inherit", "initial", "unset", "revert", "revert-layer", "default":
		return nil, false
	}
	return parseCounterStyleBody(decls, false)
}

// parseCounterStyleBody reads the descriptors of a @counter-style rule.
// builtin allows the system names the predefined styles use for their
// algorithms, which authors cannot write.
func parseCounterStyleBody(decls func(yield func(name, value string) bool), builtin bool) (*userCounterStyle, bool) {
	u := &userCounterStyle{sys: cskSymbolic}
	decls(func(dn, v string) bool {
		v = trimSpace(v)
		switch asciiLower(dn) {
		case "system":
			parseCounterSystem(u, v, builtin)
		case "symbols":
			if s, ok := parseCounterSymbols(v); ok && len(s) > 0 {
				u.symbols = s
			}
		case "additive-symbols":
			if t, ok := parseAdditiveSymbols(v); ok {
				u.additive, u.hasAdd = t, true
			}
		case "negative":
			if s, ok := parseCounterSymbols(v); ok && (len(s) == 1 || len(s) == 2) {
				u.negPre, u.negPost, u.hasNeg = s[0], "", true
				if len(s) == 2 {
					u.negPost = s[1]
				}
			}
		case "prefix":
			if s, ok := parseCounterSymbols(v); ok && len(s) == 1 {
				u.prefix, u.hasPrefix = s[0], true
			}
		case "suffix":
			if s, ok := parseCounterSymbols(v); ok && len(s) == 1 {
				u.suffix, u.hasSuffix = s[0], true
			}
		case "range":
			parseCounterRange(u, v)
		case "pad":
			parseCounterPad(u, v)
		case "fallback":
			if f := fields(v); len(f) == 1 && isCSSIdent(f[0]) {
				u.fallback, u.hasFall = cssUnescape(f[0]), true
			}
		}
		return true
	})
	switch u.sys {
	case cskCyclic, cskFixed, cskSymbolic:
		if len(u.symbols) < 1 {
			return nil, false
		}
	case cskNumeric, cskAlphabetic:
		if len(u.symbols) < 2 {
			return nil, false
		}
	case cskAdditive:
		if !u.hasAdd || len(u.additive) < 1 {
			return nil, false
		}
	case cskNative:
		if u.native == nil {
			return nil, false
		}
	}
	return u, true
}

// fields splits a descriptor value on white space outside strings.
func fields(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && isCSSSpace(s[i]) {
			i++
		}
		if i >= len(s) {
			break
		}
		start := i
		if s[i] == '"' || s[i] == '\'' {
			_, n, ok := readCSSString(s[i:])
			if !ok {
				return out
			}
			i += n
		} else {
			depth := 0
			for i < len(s) && (depth > 0 || !isCSSSpace(s[i])) {
				switch s[i] {
				case '\\':
					if i+1 < len(s) {
						i++
					}
				case '(':
					depth++
				case ')':
					if depth > 0 {
						depth--
					}
				}
				i++
			}
		}
		out = append(out, s[start:min(i, len(s))])
	}
	return out
}

func isCSSIdent(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	return c == '-' || c == '_' || c == '\\' || c >= 0x80 || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func parseCounterSystem(u *userCounterStyle, v string, builtin bool) {
	f := fields(v)
	if len(f) == 0 {
		return
	}
	if builtin && strings.HasPrefix(f[0], "-x-") {
		if fn := nativeCounterAlgos[f[0]]; fn != nil {
			u.sys, u.native = cskNative, fn
		}
		return
	}
	switch asciiLower(f[0]) {
	case "cyclic", "numeric", "alphabetic", "symbolic", "additive":
		if len(f) != 1 {
			return
		}
		u.sys = map[string]counterSystemKind{"cyclic": cskCyclic, "numeric": cskNumeric, "alphabetic": cskAlphabetic, "symbolic": cskSymbolic, "additive": cskAdditive}[asciiLower(f[0])]
	case "fixed":
		first := 1
		if len(f) == 2 {
			n, ok := counterInt(f[1])
			if !ok {
				return
			}
			first = n
		} else if len(f) != 1 {
			return
		}
		u.sys, u.first = cskFixed, first
	case "extends":
		if len(f) == 2 && isCSSIdent(f[1]) {
			u.sys, u.ext = cskExtends, cssUnescape(f[1])
		}
	}
}

// parseCounterSymbols reads <symbol>+: strings and identifiers. An image
// makes the descriptor invalid here (counter symbols are text in this
// engine).
func parseCounterSymbols(v string) ([]string, bool) {
	f := fields(v)
	if len(f) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(f))
	for _, t := range f {
		if t[0] == '"' || t[0] == '\'' {
			s, n, ok := readCSSString(t)
			if !ok || n != len(t) {
				return nil, false
			}
			out = append(out, s)
			continue
		}
		if !isCSSIdent(t) || strings.ContainsAny(t, "()") || isReservedIdent(t) {
			return nil, false
		}
		out = append(out, cssUnescape(t))
	}
	return out, true
}

func parseAdditiveSymbols(v string) ([]additiveTerm, bool) {
	var out []additiveTerm
	prev := -1
	for _, part := range splitTop(v) {
		f := fields(part)
		if len(f) != 2 {
			return nil, false
		}
		ws, ss := f[0], f[1]
		if _, ok := counterInt(ws); !ok {
			ws, ss = f[1], f[0]
		}
		w, ok := counterInt(ws)
		if !ok || w < 0 {
			return nil, false
		}
		sy, ok := parseCounterSymbols(ss)
		if !ok || len(sy) != 1 {
			return nil, false
		}
		if prev >= 0 && w >= prev {
			return nil, false
		}
		prev = w
		out = append(out, additiveTerm{w, sy[0]})
		if len(out) > 4096 {
			return nil, false
		}
	}
	return out, len(out) > 0
}

func parseCounterRange(u *userCounterStyle, v string) {
	if asciiLower(v) == "auto" {
		u.ranges, u.hasRange = nil, false
		return
	}
	var rs []counterRange
	bound := func(s string) (counterBound, bool) {
		if asciiLower(s) == "infinite" {
			return counterBound{inf: true}, true
		}
		n, ok := counterInt(s)
		return counterBound{v: n}, ok
	}
	for _, part := range splitTop(v) {
		f := fields(part)
		if len(f) != 2 {
			return
		}
		lo, ok1 := bound(f[0])
		hi, ok2 := bound(f[1])
		if !ok1 || !ok2 || !lo.inf && !hi.inf && lo.v > hi.v {
			return
		}
		rs = append(rs, counterRange{lo, hi})
	}
	u.ranges, u.hasRange = rs, true
}

func parseCounterPad(u *userCounterStyle, v string) {
	f := fields(v)
	if len(f) != 2 {
		return
	}
	ns, ss := f[0], f[1]
	if _, ok := counterInt(ns); !ok {
		ns, ss = f[1], f[0]
	}
	n, ok := counterInt(ns)
	if !ok || n < 0 {
		return
	}
	sy, ok := parseCounterSymbols(ss)
	if !ok || len(sy) != 1 {
		return
	}
	u.padN, u.padS, u.hasPad = min(n, maxCounterRepr), sy[0], true
}

// isReservedIdent reports the CSS-wide keywords and default, which a
// <custom-ident> cannot be (CSS Values 4 section 2.1).
func isReservedIdent(t string) bool {
	switch asciiLower(t) {
	case "inherit", "initial", "unset", "revert", "revert-layer", "default":
		return true
	}
	return false
}

// canonicalCounterName lowercases a name that matches a predefined style
// without regard to ASCII case (section 3); other names are case-sensitive.
func canonicalCounterName(name string) string {
	l := asciiLower(name)
	if isSymbolStyle(l) || builtinCounterStyles().by[l] != nil {
		return l
	}
	return name
}
