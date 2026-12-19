package selector

import "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"

// parsePseudo parses a pseudo-class or pseudo-element that starts at the colon
// at i. pe is the pseudo-element already in the compound, if any.
func (p *parser) parsePseudo(i, hi int, c ctx, pe PseudoElement) (Simple, int, error) {
	t := p.t
	j := i + 1
	double := j < hi && t.Kind(j) == css.Colon
	if double {
		j++
	}
	if j >= hi || (t.Kind(j) != css.Ident && t.Kind(j) != css.Function) {
		return Simple{}, 0, p.errAt(i, "a pseudo-class or pseudo-element needs a name")
	}
	name := css.ASCIILower(t.Value(j))
	function := t.Kind(j) == css.Function
	next := t.Next(j)
	alo, ahi := t.Inner(j)

	if !double {
		if cls, ok := classByName[name]; ok && (p.internal || classInfo[cls].flags&flagInternal == 0) {
			return p.parsePseudoClass(j, cls, function, alo, ahi, c, pe, next)
		}
		// The four level 2 pseudo-elements may be written with one colon.
		el, ok := elementByName[name]
		if !ok || elementInfo[el].flags&flagLegacy == 0 || function {
			return Simple{}, 0, p.errAt(j, "unknown pseudo-class")
		}
	}
	if c.noPseudoElement {
		return Simple{}, 0, p.errAt(i, "a pseudo-element is not allowed here")
	}
	el, ok := elementByName[name]
	if !ok {
		return Simple{}, 0, p.errAt(j, "unknown pseudo-element")
	}
	s := Simple{Kind: KindPseudoElement, Element: el, Name: name}
	info := &elementInfo[el]
	if !function {
		if info.arg != argNone && info.flags&flagOptional == 0 {
			return Simple{}, 0, p.errAt(j, "this pseudo-element needs arguments")
		}
		return s, next, nil
	}
	if err := p.parseElementArgs(&s, info.arg, j, alo, ahi, c); err != nil {
		return Simple{}, 0, err
	}
	return s, next, nil
}

func (p *parser) sub(c ctx) (ctx, error) {
	if c.depth >= p.maxNesting {
		return c, &LimitError{What: "selector nesting", Limit: p.maxNesting}
	}
	c.depth++
	return c, nil
}

func (p *parser) parsePseudoClass(j int, cls PseudoClass, function bool, lo, hi int, c ctx, pe PseudoElement, next int) (Simple, int, error) {
	info := &classInfo[cls]
	s := Simple{Kind: KindPseudoClass, Class: cls, Name: info.name}
	if c.pseudoClassOnly && info.flags&flagNotAfterPart != 0 {
		return Simple{}, 0, p.errAt(j, "not allowed after ::part()")
	}
	if !function {
		if info.arg != argNone && info.flags&flagOptional == 0 {
			return Simple{}, 0, p.errAt(j, "this pseudo-class needs arguments")
		}
		return s, next, nil
	}
	if info.arg == argNone {
		return Simple{}, 0, p.errAt(j, "this pseudo-class takes no arguments")
	}
	if pe == ElementPart {
		// What follows ::part() may only be a pseudo-class that is not structural.
		if info.flags&flagNotAfterPart != 0 {
			return Simple{}, 0, p.errAt(j, "not allowed after ::part()")
		}
		if info.arg == argForgiving || info.arg == argList {
			c.pseudoClassOnly = true
			c.compoundOnly = true
		}
	}
	t := p.t
	switch info.arg {
	case argForgiving, argList:
		if info.arg == argForgiving && !p.anyValue(lo, hi) {
			return Simple{}, 0, p.errAt(j, "invalid argument")
		}
		cc, err := p.sub(c)
		if err != nil {
			return Simple{}, 0, err
		}
		cc.noPseudoElement = true
		if cls == PseudoHasSlotted {
			// :has-slotted() looks at the slot's assigned nodes, so its argument
			// is its own selector, whatever encloses it.
			cc.compoundOnly = cc.compoundOnly && cc.pseudoClassOnly
		}
		l, err := p.parseList(lo, hi, cc, info.arg == argForgiving, false)
		if err != nil {
			return Simple{}, 0, err
		}
		s.Sub = l
	case argRelative:
		if c.noHas {
			return Simple{}, 0, p.errAt(j, ":has() cannot be nested")
		}
		cc, err := p.sub(c)
		if err != nil {
			return Simple{}, 0, err
		}
		cc.noPseudoElement, cc.noHas = true, true
		// The argument is its own selector, so the compound-only limit of an
		// enclosing :host() does not reach into it (Selectors 4, :has()).
		cc.compoundOnly = cc.compoundOnly && cc.pseudoClassOnly
		l, err := p.parseList(lo, hi, cc, false, true)
		if err != nil {
			return Simple{}, 0, err
		}
		s.Sub = l
	case argNth, argNthPlain:
		anbHi := hi
		if info.arg == argNth {
			// An+B followed by an optional "of" selector list.
			for k := lo; k < hi; k = t.Next(k) {
				if t.Kind(k) == css.Ident && t.ValueEquals(k, "of") {
					anbHi = k
					break
				}
			}
		}
		a, b, ok := t.ParseANB(lo, anbHi)
		if !ok {
			return Simple{}, 0, p.errAt(j, "invalid An+B")
		}
		s.A, s.B = a, b
		if anbHi < hi {
			cc, err := p.sub(c)
			if err != nil {
				return Simple{}, 0, err
			}
			cc.noPseudoElement = true
			l, err := p.parseList(anbHi+1, hi, cc, false, false)
			if err != nil {
				return Simple{}, 0, err
			}
			s.Sub = l
		}
	case argLang:
		if err := p.parseLang(&s, j, lo, hi); err != nil {
			return Simple{}, 0, err
		}
	case argDir:
		a, b := t.TrimWS(lo, hi)
		if b != a+1 || t.Kind(a) != css.Ident || !(t.ValueEquals(a, "ltr") || t.ValueEquals(a, "rtl")) {
			return Simple{}, 0, p.errAt(j, ":dir() takes ltr or rtl")
		}
		s.Args = []Arg{{Value: css.ASCIILower(t.Value(a))}}
	case argIdent:
		a, b := t.TrimWS(lo, hi)
		if b != a+1 || t.Kind(a) != css.Ident {
			return Simple{}, 0, p.errAt(j, "expected one identifier")
		}
		s.Args = []Arg{{Value: t.Value(a)}}
	case argInts:
		if err := p.parseInts(&s, j, lo, hi); err != nil {
			return Simple{}, 0, err
		}
	case argCompound, argCompoundList:
		cc, err := p.sub(c)
		if err != nil {
			return Simple{}, 0, err
		}
		cc.compoundOnly, cc.noPseudoElement = true, true
		l, err := p.parseList(lo, hi, cc, false, false)
		if err != nil {
			return Simple{}, 0, err
		}
		if info.arg == argCompound && len(l.Items) != 1 {
			return Simple{}, 0, p.errAt(j, "expected one compound selector")
		}
		s.Sub = l
	}
	return s, next, nil
}

func (p *parser) parseElementArgs(s *Simple, kind argKind, j, lo, hi int, c ctx) error {
	t := p.t
	switch kind {
	case argNone:
		return p.errAt(j, "this pseudo-element takes no arguments")
	case argIdents:
		// ::part() takes one or more identifiers separated by whitespace.
		a, b := t.TrimWS(lo, hi)
		if a >= b {
			return p.errAt(j, "::part() needs a name")
		}
		for k := a; k < b; {
			if t.Kind(k) != css.Ident {
				return p.errAt(k, "::part() takes identifiers")
			}
			s.Args = append(s.Args, Arg{Value: t.Value(k)})
			k++
			e := t.SkipWS(k, b)
			if e < b && e == k {
				return p.errAt(k, "::part() takes identifiers")
			}
			k = e
		}
	case argIdent:
		a, b := t.TrimWS(lo, hi)
		if b != a+1 || t.Kind(a) != css.Ident {
			return p.errAt(j, "expected one identifier")
		}
		s.Args = []Arg{{Value: t.Value(a)}}
	case argIdentOrStar, argOptIdent:
		a, b := t.TrimWS(lo, hi)
		switch {
		case b == a && kind == argOptIdent:
		case b == a+1 && t.Kind(a) == css.Ident:
			s.Args = []Arg{{Value: t.Value(a)}}
		case b == a+1 && kind == argIdentOrStar && t.IsDelim(a, '*'):
			s.Args = []Arg{{Value: "*"}}
		default:
			return p.errAt(j, "invalid argument")
		}
	case argScrollButton:
		// CSS Overflow 5, "Scroll Buttons": ::scroll-button( '*' | <scroll-button-direction> ).
		a, b := t.TrimWS(lo, hi)
		switch {
		case b == a+1 && t.IsDelim(a, '*'):
			s.Args = []Arg{{Value: "*"}}
		case b == a+1 && t.Kind(a) == css.Ident && IsScrollButtonDirection(t.Value(a)):
			s.Args = []Arg{{Value: t.Value(a)}}
		default:
			return p.errAt(j, "::scroll-button() takes * or a direction")
		}
	case argCompound, argOptSelector:
		cc, err := p.sub(c)
		if err != nil {
			return err
		}
		cc.compoundOnly, cc.noPseudoElement = true, true
		if a, b := t.TrimWS(lo, hi); a >= b && kind == argOptSelector {
			return nil
		}
		l, err := p.parseList(lo, hi, cc, false, false)
		if err != nil {
			return err
		}
		if kind == argCompound && len(l.Items) != 1 {
			return p.errAt(j, "expected one compound selector")
		}
		s.Sub = l
	default:
		return p.errAt(j, "invalid pseudo-element arguments")
	}
	return nil
}

// parseLang parses the comma-separated language ranges of :lang(): strings, or
// runs of adjacent identifier, "*" and number tokens.
func (p *parser) parseLang(s *Simple, j, lo, hi int) error {
	t := p.t
	if a, b := t.TrimWS(lo, hi); a >= b {
		return p.errAt(j, ":lang() needs a language range")
	}
	for st := lo; ; {
		e := st
		for e < hi && t.Kind(e) != css.Comma {
			e = t.Next(e)
		}
		a, b := t.TrimWS(st, e)
		if a >= b {
			return p.errAt(j, "empty language range")
		}
		if b == a+1 && t.Kind(a) == css.String {
			s.Args = append(s.Args, Arg{Value: t.Value(a), Quoted: true})
		} else {
			var v []byte
			for k := a; k < b; k++ {
				switch t.Kind(k) {
				case css.Ident:
					v = append(v, t.Value(k)...)
				case css.Number:
					if !t.IsInteger(k) {
						return p.errAt(k, "invalid language range")
					}
					v = append(v, t.Raw(k)...)
				case css.Delim:
					if !t.IsDelim(k, '*') {
						return p.errAt(k, "invalid language range")
					}
					v = append(v, '*')
				default:
					return p.errAt(k, "invalid language range")
				}
			}
			s.Args = append(s.Args, Arg{Value: string(v)})
		}
		if e >= hi {
			return nil
		}
		st = e + 1
	}
}

// parseInts parses the comma-separated integers of :heading().
func (p *parser) parseInts(s *Simple, j, lo, hi int) error {
	t := p.t
	if a, b := t.TrimWS(lo, hi); a >= b {
		return p.errAt(j, "expected integers")
	}
	for st := lo; ; {
		e := st
		for e < hi && t.Kind(e) != css.Comma {
			e = t.Next(e)
		}
		a, b := t.TrimWS(st, e)
		if b != a+1 || t.Kind(a) != css.Number || !t.IsInteger(a) {
			return p.errAt(j, "expected an integer")
		}
		v := t.Number(a)
		if v > 1<<31-1 {
			v = 1<<31 - 1
		} else if v < -(1<<31 - 1) {
			v = -(1<<31 - 1)
		}
		s.Args = append(s.Args, Arg{Int: int(v)})
		if e >= hi {
			return nil
		}
		st = e + 1
	}
}

// anyValue reports whether [lo,hi) is a valid <any-value>: it has no bad
// strings, bad urls or unmatched closing brackets, nested blocks included.
func (p *parser) anyValue(lo, hi int) bool {
	t := p.t
	var closers []int // token index of the closer each open block expects, or -1
	for i := lo; i < hi; i++ {
		k := t.Toks[i].Kind
		switch k {
		case css.BadString, css.BadURL:
			return false
		case css.Function, css.LParen, css.LBracket, css.LBrace:
			if t.Closed(i) {
				closers = append(closers, int(t.Toks[i].B)-1)
			} else {
				closers = append(closers, -1)
			}
		case css.RParen, css.RBracket, css.RBrace:
			if n := len(closers); n > 0 && closers[n-1] == i {
				closers = closers[:n-1]
			} else {
				return false
			}
		}
	}
	return true
}

// specificityOf computes the specificity of a complex selector (Selectors 4,
// section 17). The nesting selector counts as zero here: its value depends on
// the rule it is nested in.
func specificityOf(cx *Complex) Specificity {
	var sp Specificity
	for i := range cx.Compounds {
		for j := range cx.Compounds[i].Simples {
			sp = sp.Add(simpleSpecificity(&cx.Compounds[i].Simples[j]))
		}
	}
	return sp
}

func simpleSpecificity(s *Simple) Specificity {
	switch s.Kind {
	case KindType:
		return Specificity{C: 1}
	case KindID:
		return Specificity{A: 1}
	case KindClass, KindAttribute:
		return Specificity{B: 1}
	case KindPseudoElement:
		sp := Specificity{C: 1}
		if s.Sub != nil {
			sp = sp.Add(s.Sub.Specificity())
		}
		return sp
	case KindPseudoClass:
		switch s.Class {
		case PseudoWhere:
			return Specificity{}
		case PseudoIs, PseudoNot, PseudoHas, PseudoCurrent:
			if s.Sub != nil {
				return s.Sub.Specificity()
			}
			return Specificity{B: 1}
		}
		sp := Specificity{B: 1}
		if s.Sub != nil {
			sp = sp.Add(s.Sub.Specificity())
		}
		return sp
	}
	return Specificity{}
}

// IsScrollButtonDirection reports whether name is a <scroll-button-direction>
// (CSS Overflow 5, "Scroll Buttons"), ignoring ASCII case.
func IsScrollButtonDirection(name string) bool {
	switch css.ASCIILower(name) {
	case "up", "down", "left", "right", "block-start", "block-end", "inline-start", "inline-end", "prev", "next":
		return true
	}
	return false
}
