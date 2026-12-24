package style

import (
	"sync/atomic"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Declaration is one property declaration ready for the cascade: the property
// (or custom property name), its value as a token range, !important, and the
// rank the cascade gave it. It is built once per source declaration and shared
// by every element the declaration applies to.
//
// Group and Layer carry the cascade's ordering of origins, importance and
// layers so revert and revert-layer can find the value a lower level would
// have given: Group ranks (origin, importance) levels in ascending precedence,
// Layer ranks cascade layers within a group in ascending precedence. The
// cascade sets them; the zero values suit a single-origin document.
type Declaration struct {
	// Prop is the property, zero for a custom property.
	Prop Prop
	// Custom is the custom property name including "--", empty for a known property.
	Custom string
	// Important is set for !important.
	Important bool
	// Group and Layer: see the type comment.
	Group, Layer int32
	// Inline marks a declaration of a style attribute and Hint one that a
	// presentational attribute stands for. The cascade sets them.
	Inline, Hint bool
	// Owner is the cascade's record of where the declaration came from (the
	// rule it is in); the style package does not look at it.
	Owner any

	val    value
	mayKW  bool      // substitution can leave a CSS-wide keyword: a var() has a fallback, or random-item() picks
	hasVar bool      // the value holds var(), ident() or random-item(): it is substituted per element
	exp    []longval // expansion of a shorthand without var()

	usesAttr  bool     // the value holds attr(): it depends on the element's attributes
	attrNames []string // the attributes attr() reads, lower-cased, when their names are plain identifiers
	attrDyn   bool     // some attr() names its attribute through a substitution
	usesCQ    bool     // the value has a container query unit, or a substitution that may bring one
	id        uint64
}

type longval struct {
	p Prop
	v value
}

var declIDs atomic.Uint64

// Limits bound the work any one value or style may cost.
var Limits = struct {
	// MaxSubstituted is the longest text one var() substitution may produce, in bytes.
	MaxSubstituted int
	// MaxTokenVisits bounds the tokens visited by the substitutions of one value.
	MaxTokenVisits int
	// MaxStyleSubstituted bounds the text substituted for one element's custom properties.
	MaxStyleSubstituted int
}{1 << 20, 2 << 20, 16 << 20}

// NewDeclaration builds a declaration of name with the value in tokens [lo, hi)
// of t. It reports false, and the cascade must drop the declaration, when the
// property is unknown or the value does not match the property's grammar (CSS
// Syntax §9: an invalid declaration is ignored, so it never takes part in the
// cascade). Values containing var() are checked only for var() syntax: the rest
// waits for computed-value time (Variables 1 §3.1).
func NewDeclaration(name string, t *css.Tokens, lo, hi int, important bool) (*Declaration, bool) {
	d := &Declaration{Important: important, id: declIDs.Add(1)}
	d.val = newValue(t, lo, hi)
	if len(name) >= 2 && name[0] == '-' && name[1] == '-' {
		if len(name) == 2 {
			return nil, false // "--" alone is reserved (Variables 1 section 2)
		}
		d.Custom = name
		d.scanAttr(t, d.val.lo, d.val.hi)
		d.scanContainerUnits(t, d.val.lo, d.val.hi)
		return d, validCustomValue(t, d.val.lo, d.val.hi)
	}
	p, ok := Lookup(name)
	if !ok {
		return nil, false
	}
	d.Prop = p
	if d.val.empty() {
		return nil, false
	}
	if d.val.kw != wideNone {
		return d, true
	}
	if p == pAll {
		return nil, false // all takes only a CSS-wide keyword
	}
	d.scanAttr(t, d.val.lo, d.val.hi)
	d.scanContainerUnits(t, d.val.lo, d.val.hi)
	d.hasVar = hasSubstFn(t, d.val.lo, d.val.hi)
	d.mayKW = d.hasVar && mayYieldKeyword(t, d.val.lo, d.val.hi)
	d.usesCQ = d.usesCQ || d.hasVar
	if d.hasVar {
		// The rest waits for computed-value time, but the value must still be
		// a <declaration-value> and every var() well formed.
		if !validDeclarationValue(t, d.val.lo, d.val.hi) {
			return nil, false
		}
		return d, validVarSyntax(t, d.val.lo, d.val.hi)
	}
	if !validTopLevel(t, d.val.lo, d.val.hi) {
		return nil, false
	}
	if p.IsShorthand() {
		exp, ok := expandShorthand(p, d.val)
		if !ok {
			return nil, false
		}
		d.exp = exp
		return d, true
	}
	if _, ok := validationStyle().computeValue(p, d.val); !ok {
		return nil, false
	}
	return d, true
}

// FromNode builds a declaration from a declaration node of a parsed sheet.
func FromNode(s *css.Sheet, n int, dialect Dialect) (*Declaration, bool) {
	nd := &s.Nodes[n]
	if nd.Kind != css.NodeDeclaration {
		return nil, false
	}
	name, important := s.NodeName(n), nd.Flags&css.NodeImportant != 0
	t := s.Tokens
	lo, hi := s.DeclValue(n)
	if dialect == QuirkyDialect {
		if text, ok := standardValue(css.ASCIILower(name), t, lo, hi); ok {
			q, err := css.Tokenize(text, nil)
			if err != nil {
				return nil, false
			}
			t, lo, hi = q, 0, q.Len()
		}
	}
	return NewDeclaration(name, t, lo, hi, important)
}

// ParseInline parses the text of a style attribute and returns its valid
// declarations in source order.
func ParseInline(src string, dialect Dialect) []*Declaration {
	s, err := css.ParseDeclarationList(src, nil)
	if err != nil {
		return nil
	}
	return Declarations(s, css.Root, dialect)
}

// Declarations returns the valid declarations that are direct children of node
// n (the root of a declaration list, or a style rule), in source order.
func Declarations(s *css.Sheet, n int, dialect Dialect) []*Declaration {
	var out []*Declaration
	for c := range s.Children(n) {
		if d, ok := FromNode(s, c, dialect); ok {
			out = append(out, d)
		}
	}
	return out
}

// Text returns the declaration's value as written, trimmed.
func (d *Declaration) Text() string { return d.val.text() }

// Name returns the property name: the custom property name, or the table name.
func (d *Declaration) Name() string {
	if d.Custom != "" {
		return d.Custom
	}
	return d.Prop.Name()
}

// validTopLevel rejects tokens a declaration value cannot hold: bad strings and
// URLs, semicolons and unmatched closers.
func validTopLevel(t *css.Tokens, lo, hi int) bool {
	depth := 0
	for i := lo; i < hi; i++ {
		k := t.Kind(i)
		switch {
		case k == css.BadString, k == css.BadURL, k == css.Semicolon:
			return false
		case k.Opens():
			depth++
		case k == css.RParen || k == css.RBracket || k == css.RBrace:
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return true
}

func validCustomValue(t *css.Tokens, lo, hi int) bool {
	if !validDeclarationValue(t, lo, hi) {
		return false
	}
	return validVarSyntax(t, lo, hi)
}

// validDeclarationValue reports whether tokens [lo, hi) fit CSS Syntax 3's
// <declaration-value>: no bad string or bad URL at any depth, no unmatched
// closing bracket, and no semicolon or "!" outside brackets. A semicolon or "!"
// inside brackets is fine, so `[;]` and `(!)` pass.
func validDeclarationValue(t *css.Tokens, lo, hi int) bool {
	depth := 0
	for i := lo; i < hi; i++ {
		k := t.Kind(i)
		switch {
		case k == css.BadString, k == css.BadURL:
			return false
		case k == css.Semicolon && depth == 0, k == css.Delim && depth == 0 && t.IsDelim(i, '!'):
			return false
		case k.Opens():
			depth++
		case k == css.RParen || k == css.RBracket || k == css.RBrace:
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return true
}

func validVarSyntax(t *css.Tokens, lo, hi int) bool {
	for i := lo; i < hi; i++ {
		if t.Kind(i) == css.Function && asciiEq(t.Value(i), "attr") {
			// attr( <declaration-value> , <declaration-value>? ): the first
			// argument is not empty.
			ilo, ihi := t.Inner(i)
			if t.SkipWS(ilo, ihi) >= ihi || t.Kind(t.SkipWS(ilo, ihi)) == css.Comma {
				return false
			}
			continue
		}
		if t.Kind(i) != css.Function || !asciiEq(t.Value(i), "var") {
			continue
		}
		// Variables 2: the name argument is itself a <declaration-value>, so
		// var(1px) parses and only fails when the name is looked up. The
		// fallback after the first top-level comma may be empty but must be a
		// <declaration-value> too (Variables 1 section 3).
		ilo, ihi := t.Inner(i)
		c := ilo
		for c < ihi && t.Kind(c) != css.Comma {
			c = t.Next(c)
		}
		nlo, nhi := t.TrimWS(ilo, c)
		if nlo >= nhi || !validDeclarationValue(t, nlo, nhi) {
			return false
		}
		if c < ihi && !validDeclarationValue(t, c+1, ihi) {
			return false
		}
	}
	return true
}
