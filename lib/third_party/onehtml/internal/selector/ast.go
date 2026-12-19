// Package selector parses Selectors Level 4 into an AST, computes specificity
// and serializes selectors as CSSOM defines for selectorText.
//
// The AST is built for a matcher that works right to left: a Complex lists its
// compounds left to right, and each compound records the combinator that joins
// it to the compound before it. Nothing here matches elements.
//
// Parsing runs on the tokens of internal/css, never recurses deeper than
// Options.MaxNesting, and checks every limit before it allocates for the item
// the limit guards.
package selector

// Combinator joins a compound selector to the one before it.
type Combinator uint8

// Combinators. CombNone is only the first compound of a complex selector that
// is not relative; in a relative selector the first compound carries the
// leading combinator (CombDescendant when none was written).
const (
	CombNone Combinator = iota
	CombDescendant
	CombChild
	CombNextSibling
	CombSubsequentSibling
	// CombColumn is "||". It parses and never matches an element.
	CombColumn
)

// SimpleKind is the kind of a simple selector.
type SimpleKind uint8

// Simple selector kinds.
const (
	KindType SimpleKind = iota
	KindUniversal
	KindID
	KindClass
	KindAttribute
	KindPseudoClass
	KindPseudoElement
	// KindNesting is "&", the nesting selector of CSS Nesting.
	KindNesting
)

// NSKind says how a type, universal or attribute selector names a namespace.
type NSKind uint8

const (
	// NSDefault: no namespace prefix was written. For type and universal
	// selectors NS holds the default namespace if one was declared (an empty NS
	// matches any namespace); for attributes it means no namespace.
	NSDefault NSKind = iota
	// NSAny: "*|", any namespace.
	NSAny
	// NSNone: "|", no namespace.
	NSNone
	// NSNamed: "prefix|"; Prefix is as written and NS is its namespace URI.
	NSNamed
)

// AttrOp is the matcher of an attribute selector.
type AttrOp uint8

// Attribute matchers.
const (
	AttrExists    AttrOp = iota // [a]
	AttrEquals                  // [a=v]
	AttrIncludes                // [a~=v]
	AttrDashMatch               // [a|=v]
	AttrPrefix                  // [a^=v]
	AttrSuffix                  // [a$=v]
	AttrSubstring               // [a*=v]
)

// AttrCase is the case flag of an attribute selector.
type AttrCase uint8

// Attribute case flags.
const (
	CaseDefault     AttrCase = iota // the document language decides
	CaseInsensitive                 // [a=v i]
	CaseSensitive                   // [a=v s]
)

// Arg is one argument of :lang(), :heading() or ::part().
type Arg struct {
	// Value is the identifier, string or wildcard text (":lang"), or the
	// identifier of "::part" and "::highlight".
	Value string
	// Int is the value of a ":heading" argument.
	Int int
	// Quoted records that a :lang() argument was written as a string.
	Quoted bool
}

// Simple is one simple selector. Which fields apply depends on Kind:
//
//   - KindType, KindUniversal: NSKind, Prefix, NS, Name (empty for universal).
//   - KindID, KindClass: Name.
//   - KindAttribute: NSKind, Prefix, NS, Name, AttrOp, Value, Case.
//   - KindPseudoClass: Class, Name (lower case), A and B (nth-*), Args, Sub.
//   - KindPseudoElement: Element, Name (lower case), Args, Sub.
type Simple struct {
	Kind    SimpleKind
	NSKind  NSKind
	AttrOp  AttrOp
	Case    AttrCase
	Class   PseudoClass
	Element PseudoElement
	Prefix  string
	NS      string
	Name    string
	Value   string
	A, B    int
	Args    []Arg
	// Sub is the selector list argument of :is, :where, :not, :has, :host(),
	// :host-context(), :current(), the "of S" of :nth-child() and
	// :nth-last-child(), and ::slotted(). It is nil when there is none.
	Sub *List
}

// Compound is a sequence of simple selectors with no combinator between them.
// A pseudo-element, when there is one, comes last.
type Compound struct {
	Comb    Combinator
	Simples []Simple
}

// Specificity is the (A, B, C) triple of Selectors 4, section 17.
type Specificity struct{ A, B, C uint32 }

// Compare returns -1, 0 or 1 as s is less than, equal to or greater than o.
func (s Specificity) Compare(o Specificity) int {
	switch {
	case s.A != o.A:
		return cmp(s.A, o.A)
	case s.B != o.B:
		return cmp(s.B, o.B)
	}
	return cmp(s.C, o.C)
}

func cmp(a, b uint32) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// Add returns the component-wise sum.
func (s Specificity) Add(o Specificity) Specificity {
	return Specificity{satAdd(s.A, o.A), satAdd(s.B, o.B), satAdd(s.C, o.C)}
}

func satAdd(a, b uint32) uint32 {
	if c := a + b; c >= a {
		return c
	}
	return ^uint32(0)
}

// Complex is a complex selector: compounds joined by combinators.
type Complex struct {
	Compounds   []Compound
	Specificity Specificity
	// Relative is set for selectors parsed as relative (the argument of :has()
	// or a nested rule's prelude): the first compound carries the leading combinator.
	Relative bool
	// Invalid is set on an item of a forgiving list (:is(), :where()) that did
	// not parse. It never matches, has zero specificity, and Raw holds its text,
	// which serialization keeps.
	Invalid bool
	Raw     string
}

// PseudoElement returns the pseudo-element the selector ends in, or nil.
func (c *Complex) PseudoElement() *Simple {
	if len(c.Compounds) == 0 {
		return nil
	}
	s := c.Compounds[len(c.Compounds)-1].Simples
	for i := range s {
		if s[i].Kind == KindPseudoElement {
			return &s[i]
		}
	}
	return nil
}

// List is a selector list.
type List struct {
	Items []Complex
}

// Specificity returns the highest specificity among the valid items; it is
// what a pseudo-class that takes the list as its argument contributes.
func (l *List) Specificity() Specificity {
	var m Specificity
	for i := range l.Items {
		if !l.Items[i].Invalid && l.Items[i].Specificity.Compare(m) > 0 {
			m = l.Items[i].Specificity
		}
	}
	return m
}

// Options configures a parse. The zero value, or nil, selects the defaults: no
// namespaces and the default limits.
type Options struct {
	// Namespaces maps prefixes to namespace URIs. The empty prefix is the
	// default namespace for type selectors without a prefix. A prefix that is
	// not in the map is a syntax error, as is any named prefix when the map is nil.
	Namespaces map[string]string

	// Internal admits the pseudo-classes only the library's own style sheets
	// use.
	Internal bool

	// Limits. Zero selects the default; each is checked before the work it guards.
	MaxInput     int // source bytes; default 65536
	MaxNesting   int // nesting of :is, :where, :not, :has, :nth-… of, ::slotted; default 16
	MaxCompounds int // compounds in one complex selector; default 128
	MaxSelectors int // complex selectors in one list; default 4096
	MaxSimples   int // simple selectors in one parse; default 16384
}

func (o *Options) limit(get func(*Options) int, def int) int {
	if o != nil {
		if v := get(o); v > 0 {
			return v
		}
	}
	return def
}

// SpecificityOf computes the specificity of a complex selector (Selectors 4,
// section 17) from its compounds, for a selector built or rewritten after
// parsing, such as one with its nesting selectors resolved.
func SpecificityOf(c *Complex) Specificity { return specificityOf(c) }
