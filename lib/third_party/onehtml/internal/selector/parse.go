package selector

import (
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Default limits.
const (
	DefaultMaxInput     = 65536
	DefaultMaxNesting   = 16
	DefaultMaxCompounds = 128
	DefaultMaxSelectors = 4096
	DefaultMaxSimples   = 16384
)

// ErrSyntax matches (errors.Is) every *SyntaxError; ErrLimit every *LimitError.
var (
	ErrSyntax = errors.New("selector: syntax error")
	ErrLimit  = errors.New("selector: limit exceeded")
)

// SyntaxError reports text that is not a valid selector.
type SyntaxError struct {
	// Pos is the byte offset in the source where the problem was found.
	Pos int
	Msg string
}

// Error implements error.
func (e *SyntaxError) Error() string { return fmt.Sprintf("selector: %s at offset %d", e.Msg, e.Pos) }

// Is reports whether target is ErrSyntax.
func (e *SyntaxError) Is(target error) bool { return target == ErrSyntax }

// LimitError reports a selector that exceeds one of the parse limits.
type LimitError struct {
	What  string
	Limit int
}

// Error implements error.
func (e *LimitError) Error() string {
	return fmt.Sprintf("selector: %s exceeds the limit of %d", e.What, e.Limit)
}

// Is reports whether target is ErrLimit.
func (e *LimitError) Is(target error) bool { return target == ErrLimit }

// Parse parses src as a selector list (Selectors 4, "parse a selector"). Every
// item must be valid; an empty list or an empty item is an error. The errors
// are *SyntaxError and *LimitError.
func Parse(src string, o *Options) (*List, error) { return parse(src, o, false) }

// ParseRelative parses src as a relative selector list: each item may start
// with a combinator, and one that does not has an implied descendant combinator.
func ParseRelative(src string, o *Options) (*List, error) { return parse(src, o, true) }

func parse(src string, o *Options, relative bool) (*List, error) {
	max := o.limit(func(o *Options) int { return o.MaxInput }, DefaultMaxInput)
	if len(src) > max {
		return nil, &LimitError{What: "input size", Limit: max}
	}
	var co *css.Options
	if max > css.DefaultMaxInput {
		co = &css.Options{MaxInput: max}
	}
	t, err := css.Tokenize(src, co)
	if err != nil {
		return nil, &LimitError{What: "input size", Limit: max}
	}
	return ParseTokens(t, 0, len(t.Toks), o, relative)
}

// ParseTokens parses the tokens [lo,hi) of t as a selector list, for callers
// that already tokenized a stylesheet. The source length of the range is held
// to the input limit.
func ParseTokens(t *css.Tokens, lo, hi int, o *Options, relative bool) (*List, error) {
	max := o.limit(func(o *Options) int { return o.MaxInput }, DefaultMaxInput)
	if sp := t.SpanOf(lo, hi); sp.Len() > max {
		return nil, &LimitError{What: "input size", Limit: max}
	}
	p := &parser{
		t:            t,
		maxNesting:   o.limit(func(o *Options) int { return o.MaxNesting }, DefaultMaxNesting),
		maxCompounds: o.limit(func(o *Options) int { return o.MaxCompounds }, DefaultMaxCompounds),
		maxSelectors: o.limit(func(o *Options) int { return o.MaxSelectors }, DefaultMaxSelectors),
		maxSimples:   o.limit(func(o *Options) int { return o.MaxSimples }, DefaultMaxSimples),
	}
	if o != nil {
		p.ns = o.Namespaces
		p.internal = o.Internal
	}
	return p.parseList(lo, hi, ctx{}, false, relative)
}

type parser struct {
	t            *css.Tokens
	ns           map[string]string
	maxNesting   int
	maxCompounds int
	maxSelectors int
	maxSimples   int
	internal     bool // Options.Internal
	simples      int
	buf          []Simple // scratch stack of simple selectors being collected
}

// ctx is what the enclosing selector forbids.
type ctx struct {
	depth           int  // nesting depth of selector arguments
	noPseudoElement bool // inside :is(), :not(), :has() and the like
	noHas           bool // inside :has()
	compoundOnly    bool // no combinators: :host(), ::slotted(), after ::part()
	pseudoClassOnly bool // only pseudo-classes: the argument of :is() after ::part()
}

func (p *parser) errAt(tok int, msg string) error {
	pos := len(p.t.Src)
	if tok >= 0 && tok < len(p.t.Toks) {
		pos = int(p.t.Toks[tok].Start)
	}
	return &SyntaxError{Pos: pos, Msg: msg}
}

func isLimit(err error) bool {
	_, ok := err.(*LimitError)
	return ok
}

// parseList parses [lo,hi) as a comma-separated list. A forgiving list keeps
// an item that does not parse as an invalid item instead of failing.
func (p *parser) parseList(lo, hi int, c ctx, forgiving, relative bool) (*List, error) {
	t := p.t
	l := &List{}
	if forgiving {
		if a, b := t.TrimWS(lo, hi); a >= b {
			return l, nil
		}
	}
	for s := lo; ; {
		e := s
		for e < hi && t.Kind(e) != css.Comma {
			e = t.Next(e)
		}
		if len(l.Items) >= p.maxSelectors {
			return nil, &LimitError{What: "selectors in a list", Limit: p.maxSelectors}
		}
		cx, err := p.parseComplex(s, e, c, relative)
		switch {
		case err == nil:
			l.Items = append(l.Items, cx)
		case isLimit(err):
			return nil, err
		case forgiving:
			a, b := t.TrimWS(s, e)
			l.Items = append(l.Items, Complex{Invalid: true, Raw: p.rawText(a, b), Relative: relative})
		default:
			return nil, err
		}
		if e >= hi {
			return l, nil
		}
		s = e + 1
	}
}

func combinatorOf(t *css.Tokens, i int) Combinator {
	switch {
	case t.IsDelim(i, '>'):
		return CombChild
	case t.IsDelim(i, '+'):
		return CombNextSibling
	case t.IsDelim(i, '~'):
		return CombSubsequentSibling
	}
	return CombNone
}

func (p *parser) parseComplex(lo, hi int, c ctx, relative bool) (cx Complex, err error) {
	t := p.t
	cx.Relative = relative
	i := t.SkipWS(lo, hi)
	if i >= hi {
		return cx, p.errAt(i, "empty selector")
	}
	// The simple selectors of all compounds are collected on the scratch
	// stack and copied once into a single slice at the end.
	base := len(p.buf)
	defer func() { p.buf = p.buf[:base] }()
	var counts [4]int
	cnt := counts[:0]
	cx.Compounds = make([]Compound, 0, 2)
	comb := CombNone
	if relative {
		comb = CombDescendant
		if t.Kind(i) == css.Delim {
			if cb := combinatorOf(t, i); cb != CombNone {
				comb = cb
				i = t.SkipWS(i+1, hi)
			}
		}
	}
	for {
		if len(cx.Compounds) >= p.maxCompounds {
			return cx, &LimitError{What: "compounds in a selector", Limit: p.maxCompounds}
		}
		n, next, err := p.parseCompound(i, hi, c)
		if err != nil {
			return cx, err
		}
		cx.Compounds = append(cx.Compounds, Compound{Comb: comb})
		cnt = append(cnt, n)
		i = next
		j := t.SkipWS(i, hi)
		if j >= hi {
			break
		}
		if c.compoundOnly {
			return cx, p.errAt(j, "a combinator is not allowed here")
		}
		if last := &p.buf[len(p.buf)-1]; last.Kind == KindPseudoElement {
			return cx, p.errAt(j, "nothing may follow a pseudo-element")
		}
		switch {
		case t.Kind(j) == css.Delim && combinatorOf(t, j) != CombNone:
			comb = combinatorOf(t, j)
			j++
		case t.IsDelim(j, '|') && j+1 < hi && t.IsDelim(j+1, '|'):
			comb = CombColumn
			j += 2
		case j > i:
			comb = CombDescendant
		default:
			return cx, p.errAt(j, "unexpected token in selector")
		}
		if comb != CombDescendant {
			j = t.SkipWS(j, hi)
			if j >= hi {
				return cx, p.errAt(j, "a combinator needs a selector after it")
			}
		}
		i = j
	}
	slab := make([]Simple, len(p.buf)-base)
	copy(slab, p.buf[base:])
	off := 0
	for k, n := range cnt {
		cx.Compounds[k].Simples = slab[off : off+n : off+n]
		off += n
	}
	cx.Specificity = specificityOf(&cx)
	return cx, nil
}

// afterPseudoElement tells what may follow the pseudo-element a compound has.
func allowedAfter(pe PseudoElement, simple *Simple) bool {
	switch simple.Kind {
	case KindPseudoClass:
		info := &classInfo[simple.Class]
		switch pe {
		case ElementSlotted:
			return false
		case ElementPart:
			return info.flags&flagNotAfterPart == 0
		}
		return info.flags&flagUserAction != 0
	case KindPseudoElement:
		// ::before::marker and ::after::marker chain (Pseudo-Elements 4,
		// section 4.1); ::part() and ::slotted() take the tree-abiding ones.
		if (pe == ElementBefore || pe == ElementAfter) && simple.Element == ElementMarker {
			return true
		}
		return (pe == ElementPart || pe == ElementSlotted) && elementInfo[simple.Element].flags&flagTree != 0
	}
	return false
}

// parseCompound parses one compound selector and leaves its simple selectors
// on the scratch stack; it returns how many there are and the index after it.
func (p *parser) parseCompound(lo, hi int, c ctx) (int, int, error) {
	t := p.t
	start := len(p.buf)
	i := lo
	var pe PseudoElement // the pseudo-element seen so far in this compound
loop:
	for i < hi {
		var s Simple
		var next int
		var err error
		switch t.Kind(i) {
		case css.Whitespace, css.Comma:
			break loop
		case css.Delim:
			switch {
			case combinatorOf(t, i) != CombNone:
				break loop
			case t.IsDelim(i, '|') && i+1 < hi && t.IsDelim(i+1, '|'):
				if i == lo {
					return 0, 0, p.errAt(i, "a combinator needs a selector before it")
				}
				break loop
			case t.IsDelim(i, '.'):
				if i+1 >= hi || t.Kind(i+1) != css.Ident {
					return 0, 0, p.errAt(i, "a class selector needs a name")
				}
				s = Simple{Kind: KindClass, Name: t.Value(i + 1)}
				next = i + 2
			case t.IsDelim(i, '&'):
				s = Simple{Kind: KindNesting}
				next = i + 1
			case t.IsDelim(i, '*') || t.IsDelim(i, '|'):
				s, next, err = p.parseTypeSelector(i, hi, i == lo)
			default:
				return 0, 0, p.errAt(i, "unexpected character in selector")
			}
		case css.Ident:
			s, next, err = p.parseTypeSelector(i, hi, i == lo)
		case css.Hash:
			if t.Toks[i].Flags&css.FlagID == 0 {
				return 0, 0, p.errAt(i, "an id selector needs an identifier")
			}
			s = Simple{Kind: KindID, Name: t.Value(i)}
			next = i + 1
		case css.LBracket:
			s, err = p.parseAttribute(i)
			next = t.Next(i)
		case css.Colon:
			s, next, err = p.parsePseudo(i, hi, c, pe)
		default:
			return 0, 0, p.errAt(i, "unexpected token in selector")
		}
		if err != nil {
			return 0, 0, err
		}
		if c.pseudoClassOnly && s.Kind != KindPseudoClass {
			return 0, 0, p.errAt(i, "only pseudo-classes are allowed here")
		}
		if (s.Kind == KindType || s.Kind == KindUniversal) && len(p.buf) > start {
			return 0, 0, p.errAt(i, "a type selector must come first")
		}
		if pe != ElementNone && s.Kind != KindPseudoElement && s.Kind != KindPseudoClass {
			return 0, 0, p.errAt(i, "only pseudo-classes may follow a pseudo-element")
		}
		if pe != ElementNone && !allowedAfter(pe, &s) {
			return 0, 0, p.errAt(i, "not allowed after a pseudo-element")
		}
		if s.Kind == KindPseudoElement {
			pe = s.Element
		}
		if p.simples++; p.simples > p.maxSimples {
			return 0, 0, &LimitError{What: "simple selectors", Limit: p.maxSimples}
		}
		p.buf = append(p.buf, s)
		i = next
	}
	if len(p.buf) == start {
		return 0, 0, p.errAt(lo, "expected a selector")
	}
	return len(p.buf) - start, i, nil
}

// resolvePrefix turns a written prefix into an NSKind and namespace URI.
func (p *parser) resolvePrefix(tok int, prefix string) (NSKind, string, error) {
	if prefix == "*" {
		return NSAny, "", nil
	}
	uri, ok := p.ns[prefix]
	if !ok {
		return 0, "", p.errAt(tok, "undeclared namespace prefix")
	}
	return NSNamed, uri, nil
}

// parseTypeSelector parses [ns-prefix] ( ident | "*" ) at i.
func (p *parser) parseTypeSelector(i, hi int, first bool) (Simple, int, error) {
	t := p.t
	if !first {
		return Simple{}, 0, p.errAt(i, "a type selector must come first")
	}
	s := Simple{Kind: KindType}
	name := func(j int) (string, bool) {
		if j < hi && t.Kind(j) == css.Ident {
			return t.Value(j), true
		}
		if j < hi && t.IsDelim(j, '*') {
			return "*", true
		}
		return "", false
	}
	setName := func(n string) {
		if n == "*" {
			s.Kind = KindUniversal
		} else {
			s.Name = n
		}
	}
	switch {
	case t.IsDelim(i, '|'):
		n, ok := name(i + 1)
		if !ok {
			return Simple{}, 0, p.errAt(i, "expected a name after \"|\"")
		}
		s.NSKind = NSNone
		setName(n)
		return s, i + 2, nil
	case i+2 < hi && t.IsDelim(i+1, '|'):
		prefix, ok := name(i)
		n, ok2 := name(i + 2)
		if !ok || !ok2 {
			// Not a namespace prefix: "a||b" is a column combinator, "a|=b"
			// is not a type selector at all.
			break
		}
		kind, uri, err := p.resolvePrefix(i, prefix)
		if err != nil {
			return Simple{}, 0, err
		}
		s.NSKind, s.NS = kind, uri
		if kind == NSNamed {
			s.Prefix = prefix
		}
		setName(n)
		// CSSOM serialization: with no default namespace declared, "*|*" is the
		// same selector as "*" and serializes as "*".
		if s.Kind == KindUniversal && kind == NSAny {
			if _, ok := p.ns[""]; !ok {
				s.NSKind = NSDefault
			}
		}
		return s, i + 3, nil
	}
	n, _ := name(i)
	setName(n)
	s.NS = p.ns[""]
	return s, i + 1, nil
}

// parseAttribute parses the attribute selector block at i.
func (p *parser) parseAttribute(i int) (Simple, error) {
	t := p.t
	lo, hi := t.Inner(i)
	lo, hi = t.TrimWS(lo, hi)
	s := Simple{Kind: KindAttribute}
	j := lo
	ident := func(k int) bool { return k < hi && t.Kind(k) == css.Ident }
	switch {
	case j < hi && t.IsDelim(j, '|') && ident(j+1):
		s.NSKind = NSNone
		s.Name = t.Value(j + 1)
		j += 2
	case j+2 < hi && (ident(j) || t.IsDelim(j, '*')) && t.IsDelim(j+1, '|') && ident(j+2):
		prefix := "*"
		if ident(j) {
			prefix = t.Value(j)
		}
		kind, uri, err := p.resolvePrefix(j, prefix)
		if err != nil {
			return Simple{}, err
		}
		s.NSKind, s.NS = kind, uri
		if kind == NSNamed {
			s.Prefix = prefix
		}
		s.Name = t.Value(j + 2)
		j += 3
	case ident(j):
		s.Name = t.Value(j)
		j++
	default:
		return Simple{}, p.errAt(j, "an attribute selector needs a name")
	}
	j = t.SkipWS(j, hi)
	if j >= hi {
		return s, nil
	}
	switch {
	case t.IsDelim(j, '='):
		s.AttrOp = AttrEquals
		j++
	case j+1 < hi && t.IsDelim(j+1, '='):
		switch {
		case t.IsDelim(j, '~'):
			s.AttrOp = AttrIncludes
		case t.IsDelim(j, '|'):
			s.AttrOp = AttrDashMatch
		case t.IsDelim(j, '^'):
			s.AttrOp = AttrPrefix
		case t.IsDelim(j, '$'):
			s.AttrOp = AttrSuffix
		case t.IsDelim(j, '*'):
			s.AttrOp = AttrSubstring
		default:
			return Simple{}, p.errAt(j, "unknown attribute matcher")
		}
		j += 2
	default:
		return Simple{}, p.errAt(j, "unknown attribute matcher")
	}
	j = t.SkipWS(j, hi)
	if j >= hi || (t.Kind(j) != css.Ident && t.Kind(j) != css.String) {
		return Simple{}, p.errAt(j, "an attribute value must be an identifier or a string")
	}
	s.Value = t.Value(j)
	j = t.SkipWS(j+1, hi)
	if j < hi {
		switch {
		case t.Kind(j) == css.Ident && t.ValueEquals(j, "i"):
			s.Case = CaseInsensitive
		case t.Kind(j) == css.Ident && t.ValueEquals(j, "s"):
			s.Case = CaseSensitive
		default:
			return Simple{}, p.errAt(j, "unexpected token in attribute selector")
		}
		if t.SkipWS(j+1, hi) < hi {
			return Simple{}, p.errAt(j+1, "unexpected token in attribute selector")
		}
	}
	return s, nil
}

// rawText is the source text of the tokens [lo,hi) that a forgiving list keeps
// for an item it dropped. It is the text as written unless that would not
// survive being written back inside parentheses (an unterminated string or
// url, an open bracket, or a trailing backslash would swallow the closing
// parenthesis); then it is the canonical token serialization, which closes
// what was left open.
func (p *parser) rawText(lo, hi int) string {
	t := p.t
	safe := true
	for i := lo; i < hi && safe; i++ {
		tok := &t.Toks[i]
		safe = tok.Flags&css.FlagEOF == 0 && (!tok.Kind.Opens() || tok.Flags&css.FlagClosed != 0)
	}
	raw := t.Text(lo, hi)
	if safe && len(raw) > 0 && raw[len(raw)-1] == '\\' {
		safe = false
	}
	if safe {
		return raw
	}
	return string(t.AppendTokens(nil, lo, hi))
}
