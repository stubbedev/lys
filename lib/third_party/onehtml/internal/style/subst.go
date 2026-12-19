package style

import (
	"math"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Substitution (CSS Variables 1 §3.1, CSS Values 5 §8 and §9). var(),
// ident() and random-item() are replaced by text at computed-value time and
// the result is parsed again against the property's grammar.

// substEnv is what one substitution reads and spends.
type substEnv struct {
	vars   map[string]string // computed custom properties
	budget *int              // text the caller still allows itself in total
	st     *Style            // the element, for the math functions inside ident() and random-item()
	font   bool              // the property is a font-* one: font-relative units are the parent's
	depth  int               // nesting of ident() and random-item() arguments
	url    bool              // attr() may produce a <url>: it is the first argument of target-counter() and kin
}

// maxSubstDepth bounds the arguments of ident() and random-item() that contain
// further substitutions. The recursion follows this counter, never input depth.
const maxSubstDepth = 8

type substFrame struct {
	t         *css.Tokens
	i, hi     int
	prevEnd   int32
	fallbackF bool
}

func nameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' || c == '%' || c == '#' || c >= 0x80
}

// isSubstFn reports whether a function name starts a substitution that needs
// the element: var(), ident() or random-item().
func isSubstFn(name string) bool {
	return asciiEq(name, "var") || asciiEq(name, "ident") || asciiEq(name, "random-item") || asciiEq(name, "attr")
}

// hasSubstFn reports whether any token in the range is a substitution function.
func hasSubstFn(t *css.Tokens, lo, hi int) bool {
	for i := lo; i < hi; i++ {
		if t.Kind(i) == css.Function && isSubstFn(t.Value(i)) {
			return true
		}
	}
	return false
}

// mayYieldKeyword reports whether substituting the range can produce a lone
// CSS-wide keyword: only a fallback or a random-item() brings text that was
// not a declared value of its own.
func mayYieldKeyword(t *css.Tokens, lo, hi int) bool {
	for i := lo; i < hi; i++ {
		if t.Kind(i) != css.Function {
			continue
		}
		switch name := t.Value(i); {
		case asciiEq(name, "random-item"), asciiEq(name, "attr"):
			return true
		case asciiEq(name, "var"):
			ilo, ihi := t.Inner(i)
			for c := ilo; c < ihi; c = t.Next(c) {
				if t.Kind(c) == css.Comma {
					return true
				}
			}
		}
	}
	return false
}

// varName reads the name a var() looks up: a dashed ident, or an ident()
// that makes one (Values 5 §9.1). ok is false when the first argument is
// neither (the var() is then treated as having no value).
func (env *substEnv) varName(t *css.Tokens, ilo, ihi int) (name string, end int) {
	ilo = t.SkipWS(ilo, ihi)
	if ilo >= ihi {
		return "", ilo
	}
	end = t.Next(ilo)
	// A name argument of several tokens, or of one that is not an identifier,
	// parses (Variables 2) but names no custom property.
	if j := t.SkipWS(end, ihi); j < ihi && t.Kind(j) != css.Comma {
		return "", end
	}
	switch {
	case t.Kind(ilo) == css.Ident:
		return t.Value(ilo), end
	case t.Kind(ilo) == css.Function && asciiEq(t.Value(ilo), "ident"):
		n, ok := env.identText(t, ilo)
		if !ok {
			n = ""
		}
		return n, end
	}
	return "", end
}

// substitute replaces every substitution function in [lo, hi) with its text:
// a var() with the custom property's value or, when it has none, its fallback
// (Variables 1 §3.1); fallbacks may hold substitutions themselves and run on
// the same explicit stack. It reports false when a var() has neither a value
// nor a fallback, an ident() or random-item() is invalid, or a limit is
// exceeded.
func substitute(t *css.Tokens, lo, hi int, env *substEnv) (string, bool) {
	var sb strings.Builder
	visits := 0
	frames := []substFrame{{t: t, i: lo, hi: hi, prevEnd: -1}}
	write := func(s string) bool {
		if s == "" {
			return true
		}
		if sb.Len() > 0 && nameByte(s[0]) {
			cur := sb.String()
			if nameByte(cur[len(cur)-1]) {
				sb.WriteString("/**/")
			}
		}
		sb.WriteString(s)
		if sb.Len() > Limits.MaxSubstituted {
			return false
		}
		*env.budget -= len(s)
		return *env.budget >= 0
	}
	for len(frames) > 0 {
		f := &frames[len(frames)-1]
		if f.i >= f.hi {
			frames = frames[:len(frames)-1]
			continue
		}
		visits++
		if visits > Limits.MaxTokenVisits {
			return "", false
		}
		tk := f.t
		i := f.i
		tok := &tk.Toks[i]
		if tok.Kind == css.Function {
			fn := tk.Value(i)
			switch {
			case asciiEq(fn, "var"):
				ilo, ihi := tk.Inner(i)
				name, end := env.varName(tk, ilo, ihi)
				f.i = tk.Next(i)
				f.prevEnd = tk.Toks[f.i-1].End
				if v, ok := env.vars[name]; ok {
					if !write(v) {
						return "", false
					}
					continue
				}
				c := end
				for c < ihi && tk.Kind(c) != css.Comma {
					c = tk.Next(c)
				}
				if c >= ihi {
					return "", false
				}
				flo := tk.SkipWS(c+1, ihi)
				frames = append(frames, substFrame{t: tk, i: flo, hi: ihi, prevEnd: -1, fallbackF: true})
				continue
			case asciiEq(fn, "attr"):
				f.i = tk.Next(i)
				f.prevEnd = tk.Toks[f.i-1].End
				text, ok, omitted := env.attrSubstitute(tk, i)
				if ok {
					if !write(text) {
						return "", false
					}
					continue
				}
				// FAILURE: the fallback, else an empty string when the type
				// was omitted, else the guaranteed-invalid value.
				ilo, ihi := tk.Inner(i)
				c := ilo
				for c < ihi && tk.Kind(c) != css.Comma {
					c = tk.Next(c)
				}
				switch {
				case c < ihi:
					flo := tk.SkipWS(c+1, ihi)
					frames = append(frames, substFrame{t: tk, i: flo, hi: ihi, prevEnd: -1, fallbackF: true})
				case omitted:
					if !write(`""`) {
						return "", false
					}
				default:
					return "", false
				}
				continue
			case asciiEq(fn, "target-counter"), asciiEq(fn, "target-counters"), asciiEq(fn, "target-text"):
				// GCPM 3: the first argument is a <url>, which attr(<name> url)
				// supplies. Anywhere else attr() never makes a URL.
				ilo, ihi := tk.Inner(i)
				a := tk.SkipWS(ilo, ihi)
				if a < ihi && tk.Kind(a) == css.Function && asciiEq(tk.Value(a), "attr") {
					e := *env
					e.url = true
					if text, ok, _ := e.attrSubstitute(tk, a); ok {
						if !write(tk.Raw(i)) || !write(text) {
							return "", false
						}
						f.i = tk.Next(a)
						f.prevEnd = tk.Toks[f.i-1].End
						continue
					}
				}
			case asciiEq(fn, "ident"), asciiEq(fn, "random-item"):
				var text string
				var ok bool
				if asciiEq(fn, "ident") {
					text, ok = env.identText(tk, i)
					if ok {
						text = css.SerializeIdent(text)
					}
				} else {
					text, ok = env.randomItem(tk, i)
				}
				if !ok {
					return "", false
				}
				f.i = tk.Next(i)
				f.prevEnd = tk.Toks[f.i-1].End
				if !write(text) {
					return "", false
				}
				continue
			}
		}
		f.i++
		if tok.Kind == css.Whitespace {
			if !write(tk.Raw(i)) {
				return "", false
			}
			f.prevEnd = tok.End
			continue
		}
		if f.prevEnd >= 0 && tok.Start > f.prevEnd {
			// A comment sat here: keep the tokens apart.
			if sb.Len() > 0 && sb.String()[sb.Len()-1] != ' ' {
				sb.WriteString("/**/")
			}
		}
		f.prevEnd = tok.End
		if !write(tk.Raw(i)) {
			return "", false
		}
	}
	return sb.String(), true
}

// inner substitutes the arguments of the function at i and tokenizes the result.
func (env *substEnv) inner(t *css.Tokens, i int) (*css.Tokens, bool) {
	if env.depth >= maxSubstDepth {
		return nil, false
	}
	lo, hi := t.Inner(i)
	e := *env
	e.depth++
	text, ok := substitute(t, lo, hi, &e)
	if !ok {
		return nil, false
	}
	tt, err := css.Tokenize(text, nil)
	if err != nil {
		return nil, false
	}
	return tt, true
}

// mathNumber evaluates the math function at i as a plain number.
func (env *substEnv) mathNumber(t *css.Tokens, i int) (v float64, next int, ok bool) {
	if !isMathFn(t.Value(i)) {
		return 0, i, false
	}
	lc := env.st.lenCtx()
	if env.font {
		lc = env.st.fontView().lenCtx()
	}
	m := mathCtx{len: lc}
	r, next, ok := m.parse(t, i)
	if !ok || r.kind != dkNum || !r.plain() {
		return 0, i, false
	}
	return r.v, next, true
}

// identText concatenates the arguments of the ident() function at i: strings,
// identifiers and integers (a math function may stand for the integer), as
// Values 5 §9.1 defines. The result is the raw name, not yet serialized.
func (env *substEnv) identText(t *css.Tokens, i int) (string, bool) {
	tt, ok := env.inner(t, i)
	if !ok {
		return "", false
	}
	var sb strings.Builder
	n := 0
	for j := 0; j < len(tt.Toks); {
		switch tt.Kind(j) {
		case css.Whitespace:
			j++
			continue
		case css.String, css.Ident:
			sb.WriteString(tt.Value(j))
			j++
		case css.Number:
			if !tt.IsInteger(j) {
				return "", false
			}
			sb.WriteString(strconv.FormatInt(int64(tt.Number(j)), 10))
			j++
		case css.Function:
			v, next, ok := env.mathNumber(tt, j)
			if !ok || math.IsNaN(v) || math.IsInf(v, 0) {
				return "", false
			}
			sb.WriteString(strconv.FormatInt(int64(math.Floor(v+0.5)), 10))
			j = next
		default:
			return "", false
		}
		n++
	}
	out := sb.String()
	if n == 0 || out == "" || wideFromIdent(out) != wideNone || asciiEq(out, "default") {
		return "", false
	}
	return out, true
}

// randomItem picks one item of the random-item() function at i (Values 5
// §8.3). A fixed key selects floor(n * count), clamped; any other key selects
// by a hash of the key and the items, so the same input gives the same item
// every time. An item may be wrapped in braces to keep its commas.
func (env *substEnv) randomItem(t *css.Tokens, i int) (string, bool) {
	tt, ok := env.inner(t, i)
	if !ok {
		return "", false
	}
	var segs [][2]int
	tt.SplitComma(0, len(tt.Toks), func(lo, hi int) bool {
		segs = append(segs, [2]int{lo, hi})
		return true
	})
	if len(segs) < 2 {
		return "", false
	}
	// The key: auto, or a dashed ident and element-scoped / fixed <number>.
	key := ""
	fixed := -1.0
	klo, khi := segs[0][0], segs[0][1]
	for j := klo; j < khi; {
		switch tt.Kind(j) {
		case css.Whitespace:
			j++
		case css.Ident:
			id := tt.Value(j)
			j++
			switch {
			case asciiEq(id, "auto"), asciiEq(id, "element-scoped"):
			case len(id) > 2 && id[0] == '-' && id[1] == '-':
				key = id
			case asciiEq(id, "fixed"):
				j = tt.SkipWS(j, khi)
				if j >= khi {
					return "", false
				}
				switch tt.Kind(j) {
				case css.Number:
					fixed = tt.Number(j)
					j++
				case css.Function:
					v, next, ok := env.mathNumber(tt, j)
					if !ok {
						return "", false
					}
					fixed, j = v, next
				default:
					return "", false
				}
				if math.IsNaN(fixed) || fixed < 0 || fixed > 1 {
					return "", false
				}
			default:
				return "", false
			}
		default:
			return "", false
		}
	}
	items := segs[1:]
	var idx int
	if fixed >= 0 {
		idx = int(math.Floor(fixed * float64(len(items))))
	} else {
		h := uint32(2166136261)
		mix := func(s string) {
			for k := 0; k < len(s); k++ {
				h = (h ^ uint32(s[k])) * 16777619
			}
			h = (h ^ 0xff) * 16777619
		}
		mix(key)
		for _, it := range items {
			mix(tt.Text(it[0], it[1]))
		}
		idx = int(h % uint32(len(items)))
	}
	if idx >= len(items) {
		idx = len(items) - 1
	}
	lo, hi := tt.TrimWS(items[idx][0], items[idx][1])
	if lo < hi && tt.Kind(lo) == css.LBrace && tt.Next(lo) == hi {
		lo, hi = tt.Inner(lo)
		lo, hi = tt.TrimWS(lo, hi)
	}
	if lo >= hi {
		return "", false
	}
	return tt.Text(lo, hi), true
}

// substText substitutes a cascaded entry's value against the element's custom
// properties.
func (s *Style) substText(e *hentry) (string, bool) {
	var vars map[string]string
	if s.customs != nil {
		vars = s.customs.vals
	}
	budget := Limits.MaxStyleSubstituted
	p := e.d.Prop
	env := substEnv{vars: vars, budget: &budget, st: s, font: p != 0 && (isFontProp(p) || p.Name() == "font")} // Values 4 §6.1.1
	return substitute(e.v.t, e.v.lo, e.v.hi, &env)
}

// needsSubst reports whether an entry's value has to be substituted before use.
func (e *hentry) needsSubst() bool { return e.pending || e.d.hasVar }

// mayBeKeyword reports whether substituting the entry can give a CSS-wide keyword.
func (e *hentry) mayBeKeyword() bool { return e.d.mayKW }

// substValue is the entry's value after substitution. The value may be a
// CSS-wide keyword (a var() fallback can supply one, Cascade 5 §7.3).
func (s *Style) substValue(e *hentry) (value, bool) {
	text, ok := s.substText(e)
	if !ok {
		return value{}, false
	}
	v, ok := textValue(strings.TrimSpace(text))
	if !ok || v.empty() {
		return value{}, false
	}
	return v, true
}

// effective returns the value a cascaded entry has once var() is substituted
// (and a pending shorthand is expanded). It reports false when the declaration
// is invalid at computed-value time.
func (s *Style) effective(p Prop, e *hentry) (value, bool) {
	if !e.needsSubst() {
		return e.v, true
	}
	v, ok := s.substValue(e)
	if !ok || v.kw != wideNone {
		return value{}, false
	}
	if !e.pending {
		return v, true
	}
	exp, ok := expandShorthand(e.d.Prop, v)
	if !ok {
		return value{}, false
	}
	wm, rtl := s.mode()
	for _, l := range exp {
		// The entry is filed under the physical property of a logical longhand.
		if physical(l.p, wm, rtl) == p {
			if l.v.kw != wideNone {
				return value{}, false
			}
			return l.v, true
		}
	}
	return value{}, false
}

// finalString computes the serialized computed value of p from a cascaded entry.
func (s *Style) finalString(p Prop, e *hentry) (string, bool) {
	v, ok := s.effective(p, e)
	if !ok {
		return "", false
	}
	return s.computeValue(p, v)
}
