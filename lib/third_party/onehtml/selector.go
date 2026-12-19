package onehtml

import (
	"errors"
	"fmt"
	"iter"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/selector"
)

// ErrSelectorSyntax is matched by [errors.Is] for every selector that is not
// valid Selectors Level 4 text (see [SelectorSyntaxError]).
var ErrSelectorSyntax = errors.New("onehtml: selector syntax error")

// ErrSelectorLimit is matched by [errors.Is] for a selector that exceeds one
// of the [SelectorLimits] (see [SelectorLimitError]).
var ErrSelectorLimit = errors.New("onehtml: selector limit exceeded")

// SelectorSyntaxError reports selector text that does not parse. It matches
// [ErrSelectorSyntax].
type SelectorSyntaxError struct {
	// Pos is the byte offset in the selector text of the problem.
	Pos int
	// Msg says what is wrong.
	Msg string
}

// Error describes the problem and where it is.
func (e *SelectorSyntaxError) Error() string {
	return fmt.Sprintf("onehtml: selector: %s at offset %d", e.Msg, e.Pos)
}

// Is reports a match with [ErrSelectorSyntax].
func (e *SelectorSyntaxError) Is(target error) bool { return target == ErrSelectorSyntax }

// SelectorLimitError reports a selector that is larger or deeper than a
// limit allows. It matches [ErrSelectorLimit] and [ErrLimit].
type SelectorLimitError struct {
	// Limit names the limit, one of the LimitSelector… constants or
	// [LimitInputSize].
	Limit string
	// Max is the value that was exceeded.
	Max int
}

// Error describes the limit that was exceeded.
func (e *SelectorLimitError) Error() string {
	return fmt.Sprintf("onehtml: selector: %s exceeds the limit of %d", e.Limit, e.Max)
}

// Is reports a match with [ErrSelectorLimit] and [ErrLimit].
func (e *SelectorLimitError) Is(target error) bool {
	return target == ErrSelectorLimit || target == ErrLimit
}

// publicSelectorError converts an error of the selector parser to the
// package's own error types.
func publicSelectorError(err error) error {
	switch e := err.(type) {
	case *selector.SyntaxError:
		return &SelectorSyntaxError{Pos: e.Pos, Msg: e.Msg}
	case *selector.LimitError:
		return &SelectorLimitError{Limit: e.What, Max: e.Limit}
	}
	return err
}

// Specificity is the (A, B, C) triple of Selectors Level 4, section 17.
type Specificity struct{ A, B, C uint32 }

// Compare returns -1, 0 or 1 as s is less than, equal to or greater than o.
func (s Specificity) Compare(o Specificity) int {
	return selector.Specificity(s).Compare(selector.Specificity(o))
}

// SelectorLimits bound the size of a selector. A zero field selects its
// default; each limit is checked before the work it guards.
type SelectorLimits struct {
	// MaxInput is the longest selector text in bytes. Default 65536.
	MaxInput int
	// MaxNesting is how deep :is(), :where(), :not(), :has() and the
	// "of S" of :nth-child() may nest. Default 16.
	MaxNesting int
	// MaxCompounds is the most compound selectors in one complex selector.
	// Default 128.
	MaxCompounds int
	// MaxSelectors is the most complex selectors in one list. Default 4096.
	MaxSelectors int
	// MaxSimples is the most simple selectors in one selector. Default 16384.
	MaxSimples int
}

// SelectorOption configures [CompileSelector].
type SelectorOption func(*selectorConfig)

type selectorConfig = selector.Options

// WithNamespaces declares the namespace prefixes a selector may use. The
// empty prefix names the default namespace for type selectors that have no
// prefix. Without this option a prefix is a syntax error and type selectors
// match in any namespace. Namespaces are compared by URI; the URIs of HTML,
// SVG and MathML are those in [Namespace.URI].
func WithNamespaces(prefixes map[string]string) SelectorOption {
	return func(o *selectorConfig) { o.Namespaces = prefixes }
}

// WithSelectorLimits replaces the default selector limits.
func WithSelectorLimits(l SelectorLimits) SelectorOption {
	return func(o *selectorConfig) {
		o.MaxInput, o.MaxNesting, o.MaxCompounds = l.MaxInput, l.MaxNesting, l.MaxCompounds
		o.MaxSelectors, o.MaxSimples = l.MaxSelectors, l.MaxSimples
	}
}

// Selector is a compiled Selectors Level 4 selector list. Compile once and
// reuse it: a Selector is immutable and safe for concurrent use. Make one
// with [CompileSelector]; the zero Selector and a nil *Selector are empty
// lists that match nothing.
type Selector struct {
	text  string
	items []*cComplex
	list  *selector.List
}

// CompileSelector parses src as a selector list. Case sensitivity follows
// HTML: type selectors and attribute names match ASCII case-insensitively on
// HTML elements. A selector that does not parse, or that exceeds a limit,
// gives an error matching [ErrSelectorSyntax] or [ErrSelectorLimit]; it never
// matches silently wrong. Pseudo-elements parse and never match an element in
// [Selector.All], [Selector.Matches] and friends; the cascade reads them with
// [Selector.PseudoElement].
func CompileSelector(src string, opts ...SelectorOption) (*Selector, error) {
	var o selector.Options
	for _, f := range opts {
		if f != nil {
			f(&o)
		}
	}
	l, err := selector.Parse(src, &o)
	if err != nil {
		return nil, publicSelectorError(err)
	}
	s := &Selector{text: src, list: l}
	c := compiler{}
	s.items = c.list(l).items
	return s, nil
}

// CompileComplexSelector parses src as exactly one complex selector, the
// form CSS Conditional 4 allows inside @supports selector(): no comma list
// and no leading combinator. Unlike [CompileSelector] it reports a list of
// several selectors as a syntax error. Pseudo-elements are valid; an unknown
// pseudo-class is not.
func CompileComplexSelector(src string, opts ...SelectorOption) (*Selector, error) {
	s, err := CompileSelector(src, opts...)
	if err != nil {
		return nil, err
	}
	if n := len(s.list.Items); n != 1 || s.list.Items[0].Invalid {
		return nil, &SelectorSyntaxError{Msg: "expected one complex selector"}
	}
	return s, nil
}

// MustCompileSelector is like [CompileSelector] and panics on error. It is
// meant for selectors written in source code.
func MustCompileSelector(src string, opts ...SelectorOption) *Selector {
	s, err := CompileSelector(src, opts...)
	if err != nil {
		panic(err)
	}
	return s
}

// String returns the selector list as CSSOM serializes selectorText: spacing
// and escapes are normalised, so "a>b" becomes "a > b".
func (s *Selector) String() string {
	if s == nil || s.list == nil {
		return ""
	}
	return s.list.String()
}

// Len returns the number of complex selectors in the list.
func (s *Selector) Len() int {
	if s == nil {
		return 0
	}
	return len(s.items)
}

// Specificity returns the specificity of the i-th complex selector.
func (s *Selector) Specificity(i int) Specificity {
	if i < 0 || i >= s.Len() {
		return Specificity{}
	}
	return Specificity(s.items[i].spec)
}

// PseudoElement returns the lower-case name of the pseudo-element the i-th
// complex selector ends in (for example "before"), or "" when it has none.
func (s *Selector) PseudoElement(i int) string {
	if i < 0 || i >= s.Len() {
		return ""
	}
	if k := s.items[i].pkey; k != "" {
		return k
	}
	if p := s.items[i].pseudo; p != nil {
		return p.Name
	}
	return ""
}

// InteractionState names the user-interaction pseudo-classes whose truth the
// document cannot know. A [WithState] function answers for them.
type InteractionState uint8

// The interaction states.
const (
	StateHover InteractionState = iota
	StateActive
	StateFocus
	StateFocusVisible
	StateFocusWithin
)

// QueryOption configures a query or a [Matcher].
type QueryOption func(*queryConfig)

type queryConfig struct {
	scope       Node
	hasScope    bool
	fragment    string
	hasFragment bool
	state       func(Node, InteractionState) bool
	forms       FormStates
}

// WithScope sets the element that :scope (and the nesting selector) stands
// for. The queries of a node default to that node.
func WithScope(n Node) QueryOption {
	return func(c *queryConfig) { c.scope, c.hasScope = n, true }
}

// WithTargetFragment gives the fragment of the document's URL, without the
// "#". The element it names (the first element in tree order whose id equals
// it, else the first a element whose name does, trying the fragment
// percent-decoded when it is not found as written) is the one :target
// matches. Without it nothing is the target.
func WithTargetFragment(fragment string) QueryOption {
	return func(c *queryConfig) { c.fragment, c.hasFragment = fragment, true }
}

// WithState supplies the interaction state of elements: whether n is hovered,
// active, focused, focus-visible or contains focus. Without it, :hover,
// :active, :focus, :focus-visible and :focus-within never match. :visited is
// static and never matches.
func WithState(f func(n Node, s InteractionState) bool) QueryOption {
	return func(c *queryConfig) { c.state = f }
}

// WithFormStates overrides what the markup says about checkedness,
// disabledness and indeterminacy of controls, as a form the user has changed
// would. Without it the markup decides.
func WithFormStates(fs FormStates) QueryOption {
	return func(c *queryConfig) { c.forms = fs }
}

func newQuery(opts []QueryOption) *queryConfig {
	var c queryConfig
	for _, f := range opts {
		if f != nil {
			f(&c)
		}
	}
	return &c
}

// Matcher matches elements against compiled selectors. It caches work between
// calls, so reuse one Matcher for many elements of one document; a Matcher is
// not safe for concurrent use. The cascade drives it one complex selector at
// a time.
type Matcher struct {
	cfg queryConfig
	m   matcher
}

// NewMatcher returns a Matcher with the given options.
func NewMatcher(opts ...QueryOption) *Matcher {
	return &Matcher{cfg: *newQuery(opts)}
}

// Matches reports whether n is an element that any complex selector of s
// matches. Complex selectors ending in a pseudo-element never match.
func (mt *Matcher) Matches(s *Selector, n Node) bool {
	if mt == nil || s == nil || !mt.prepare(n) {
		return false
	}
	for _, c := range s.items {
		if c.pseudo == nil && mt.m.top(c, n.id) {
			return true
		}
	}
	return false
}

// MatchesItem reports whether n matches the i-th complex selector of s,
// ignoring a trailing pseudo-element: it asks whether n is the element the
// pseudo-element would be attached to.
func (mt *Matcher) MatchesItem(s *Selector, i int, n Node) bool {
	return mt != nil && i >= 0 && i < s.Len() && mt.prepare(n) && mt.m.top(s.items[i], n.id)
}

// prepare binds the matcher to n's document and reports whether n is an element.
func (mt *Matcher) prepare(n Node) bool {
	if n.Kind() != ElementNode {
		return false
	}
	mt.m.bind(n.doc, &mt.cfg)
	return true
}

// All returns the elements under root (not root itself) that match s, in
// document order, each once: querySelectorAll. :scope is root when it is an
// element, and the document element when root is a document.
func (s *Selector) All(root Node, opts ...QueryOption) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if s == nil || root.doc == nil {
			return
		}
		cfg := newQuery(opts)
		if !cfg.hasScope {
			cfg.scope, cfg.hasScope = root, true
		}
		var m matcher
		m.bind(root.doc, cfg)
		// The walk is written out rather than ranged over Descendants: a
		// selector query visits every node, and the nested iterator costs a
		// call per node.
		nodes := root.doc.nodes
		c := nodes[root.id].first
		for c >= 0 {
			if nodes[c].kind == ElementNode && s.matchTop(&m, c) {
				if !yield(Node{root.doc, c}) {
					return
				}
			}
			if f := nodes[c].first; f >= 0 {
				c = f
				continue
			}
			for c >= 0 && c != root.id && nodes[c].next < 0 {
				c = nodes[c].parent
			}
			if c < 0 || c == root.id {
				return
			}
			c = nodes[c].next
		}
	}
}

func (s *Selector) matchTop(m *matcher, id int32) bool {
	for _, c := range s.items {
		if c.pseudo == nil && m.top(c, id) {
			return true
		}
	}
	return false
}

// First returns the first element under root that matches s, or the zero
// Node: querySelector.
func (s *Selector) First(root Node, opts ...QueryOption) Node {
	for n := range s.All(root, opts...) {
		return n
	}
	return Node{}
}

// Matches reports whether n matches s: Element.matches. :scope is n unless
// [WithScope] says otherwise.
func (s *Selector) Matches(n Node, opts ...QueryOption) bool {
	if s == nil || n.Kind() != ElementNode {
		return false
	}
	cfg := newQuery(opts)
	if !cfg.hasScope {
		cfg.scope, cfg.hasScope = n, true
	}
	var m matcher
	m.bind(n.doc, cfg)
	return s.matchTop(&m, n.id)
}

// Closest returns n or its nearest ancestor that matches s, or the zero Node:
// Element.closest. :scope is n unless [WithScope] says otherwise.
func (s *Selector) Closest(n Node, opts ...QueryOption) Node {
	if s == nil || n.Kind() != ElementNode {
		return Node{}
	}
	cfg := newQuery(opts)
	if !cfg.hasScope {
		cfg.scope, cfg.hasScope = n, true
	}
	var m matcher
	m.bind(n.doc, cfg)
	for id := n.id; id >= 0 && n.doc.nodes[id].kind == ElementNode; id = n.doc.nodes[id].parent {
		if s.matchTop(&m, id) {
			return n.doc.h(id)
		}
	}
	return Node{}
}

// Select returns the descendants of n that match the selector text, in
// document order (querySelectorAll). It is the happy path over
// [CompileSelector] and [Selector.All]; the error matches [ErrSelectorSyntax]
// or [ErrSelectorLimit]. To run one selector often, compile it once.
func (n Node) Select(sel string, opts ...QueryOption) ([]Node, error) {
	s, err := CompileSelector(sel)
	if err != nil {
		return nil, err
	}
	return collect(s.All(n, opts...)), nil
}

func collect(seq iter.Seq[Node]) []Node {
	var out []Node
	for n := range seq {
		out = append(out, n)
	}
	return out
}

// SelectFirst returns the first descendant of n that matches the selector
// text, or the zero Node when none does (querySelector).
func (n Node) SelectFirst(sel string, opts ...QueryOption) (Node, error) {
	s, err := CompileSelector(sel)
	if err != nil {
		return Node{}, err
	}
	return s.First(n, opts...), nil
}

// Matches reports whether n is an element the selector text matches
// (Element.matches).
func (n Node) Matches(sel string, opts ...QueryOption) (bool, error) {
	s, err := CompileSelector(sel)
	if err != nil {
		return false, err
	}
	return s.Matches(n, opts...), nil
}

// Closest returns n or its nearest ancestor element that the selector text
// matches, or the zero Node (Element.closest).
func (n Node) Closest(sel string, opts ...QueryOption) (Node, error) {
	s, err := CompileSelector(sel)
	if err != nil {
		return Node{}, err
	}
	return s.Closest(n, opts...), nil
}

// Select returns the elements of the document that match the selector text,
// in document order. :scope is the document element.
func (d *Document) Select(sel string, opts ...QueryOption) ([]Node, error) {
	return d.Root().Select(sel, opts...)
}

// SelectFirst returns the first element of the document that matches the
// selector text, or the zero Node.
func (d *Document) SelectFirst(sel string, opts ...QueryOption) (Node, error) {
	return d.Root().SelectFirst(sel, opts...)
}

// matchItemScoped is MatchesItem with :scope standing for the element with
// the given id instead of the matcher's scope.
func (mt *Matcher) matchItemScoped(s *Selector, i int, n Node, scope int32) bool {
	if i < 0 || i >= s.Len() || !mt.prepare(n) {
		return false
	}
	old := mt.m.scope
	mt.m.scope = scope
	ok := mt.m.top(s.items[i], n.id)
	mt.m.scope = old
	return ok
}
