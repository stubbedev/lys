package css

import (
	"iter"
	"math"
	"strings"

	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Span is a half-open range [Start, End) of byte offsets into the source.
type Span struct{ Start, End int }

// Len returns the number of bytes in the range.
func (r Span) Len() int { return r.End - r.Start }

// ParseOption configures a parse function. Limits follow the root package's
// rule: zero means the default and a negative value means no limit.
type ParseOption func(*parseConfig)

type parseConfig struct{ maxInput, maxNesting, maxTokens int }

// WithMaxInput limits the input to n bytes (default 16 MiB). Larger input is
// a *[LimitError]. Zero keeps the default; a negative n lifts the limit as
// far as the parser can go, 2 GiB less one byte.
func WithMaxInput(n int) ParseOption { return func(c *parseConfig) { c.maxInput = n } }

// WithMaxTokens limits the input to n tokens. More tokens is a *[LimitError],
// reported as soon as the limit is passed. Zero (the default) or a negative n
// means only the input limit applies.
func WithMaxTokens(n int) ParseOption { return func(c *parseConfig) { c.maxTokens = n } }

// WithMaxNesting sets the deepest nesting of blocks and functions that is
// paired and parsed (default 256). Deeper input is not an error: the block
// that crosses the limit, and what follows, stay unparsed, and
// [Tree.NestingLimitReached] is set. Zero keeps the default; a negative n
// pairs every block, which costs memory in proportion to the input but never
// recursion.
func WithMaxNesting(n int) ParseOption { return func(c *parseConfig) { c.maxNesting = n } }

func options(opts []ParseOption) *icss.Options {
	var c parseConfig
	for _, f := range opts {
		if f != nil {
			f(&c)
		}
	}
	o := &icss.Options{MaxInput: c.maxInput, MaxDepth: c.maxNesting, MaxTokens: c.maxTokens}
	if c.maxInput < 0 {
		o.MaxInput = math.MaxInt32
	}
	if c.maxNesting < 0 {
		o.MaxDepth = math.MaxInt32
	}
	if c.maxTokens < 0 {
		o.MaxTokens = 0
	}
	return o
}

func wrapErr(err error) error {
	if le, ok := err.(*icss.LimitError); ok {
		name := LimitInputSize
		if le.What == "token count" {
			name = LimitTokens
		}
		return &LimitError{Limit: name, Max: le.Limit}
	}
	return err
}

// Tree is a parsed source: its tokens, its comments and the rules and
// declarations found in it. It is immutable and safe for concurrent reads. A
// nil *Tree answers like an empty one.
type Tree struct {
	tk *icss.Tokens
	sh *icss.Sheet // nil when only component values were parsed
}

func newTree(sh *icss.Sheet) *Tree { return &Tree{tk: sh.Tokens, sh: sh} }

// ParseStylesheet parses src as the contents of a stylesheet (CSS Syntax
// 5.5.1): rules and at-rules, with the tokens CDO and CDC between rules
// ignored. A rule's block is parsed as block contents, so nested rules and
// declarations appear as its children in source order.
func ParseStylesheet(src string, opts ...ParseOption) (*Tree, error) {
	sh, err := icss.ParseStylesheet(src, options(opts))
	if err != nil {
		return nil, wrapErr(err)
	}
	return newTree(sh), nil
}

// ParseBlockContents parses src as the contents of a {} block (CSS Syntax
// 5.5.5): declarations and nested rules interleaved, as in the style
// attribute and CSS nesting.
func ParseBlockContents(src string, opts ...ParseOption) (*Tree, error) {
	sh, err := icss.ParseBlockContents(src, options(opts))
	if err != nil {
		return nil, wrapErr(err)
	}
	return newTree(sh), nil
}

// ParseDeclarations parses src as a list of declarations (CSS Syntax 5.4.5).
// At-rules are kept as nodes; anything else that is not a declaration, a
// qualified rule included, is a [NodeInvalid] node.
func ParseDeclarations(src string, opts ...ParseOption) (*Tree, error) {
	sh, err := icss.ParseDeclarationList(src, options(opts))
	if err != nil {
		return nil, wrapErr(err)
	}
	return newTree(sh), nil
}

// ParseValues tokenizes src and returns the tree whose [Tree.Values] are its
// component values (CSS Syntax 5.4.9). It has no nodes. The tree is returned,
// not the list, because it also holds the tokens and comments of the source
// (see [Tree.Tokens]); [ParseValue] returns the one value it asks for.
func ParseValues(src string, opts ...ParseOption) (*Tree, error) {
	tk, err := icss.Tokenize(src, options(opts))
	if err != nil {
		return nil, wrapErr(err)
	}
	return &Tree{tk: tk}, nil
}

func status(st icss.Status) error {
	switch st {
	case icss.StatusEmpty:
		return ErrEmpty
	case icss.StatusInvalid:
		return ErrInvalid
	case icss.StatusExtraInput:
		return ErrExtraInput
	}
	return nil
}

// ParseRule parses src as exactly one rule (CSS Syntax 5.4.6). The error is
// [ErrEmpty], [ErrInvalid], [ErrExtraInput] or a limit.
func ParseRule(src string, opts ...ParseOption) (Node, error) {
	sh, st, err := icss.ParseRule(src, options(opts))
	if err != nil {
		return Node{}, wrapErr(err)
	}
	if err := status(st); err != nil {
		return Node{}, err
	}
	return Node{newTree(sh), sh.Nodes[icss.Root].FirstChild}, nil
}

// ParseDeclaration parses src as exactly one declaration (CSS Syntax 5.4.7).
// The value ends at the first semicolon; text after it is [ErrExtraInput].
func ParseDeclaration(src string, opts ...ParseOption) (Node, error) {
	sh, st, err := icss.ParseDeclaration(src, options(opts))
	if err != nil {
		return Node{}, wrapErr(err)
	}
	if err := status(st); err != nil {
		return Node{}, err
	}
	return Node{newTree(sh), sh.Nodes[icss.Root].FirstChild}, nil
}

// ParseValue parses src as exactly one component value (CSS Syntax 5.4.8).
func ParseValue(src string, opts ...ParseOption) (ComponentValue, error) {
	tk, err := icss.Tokenize(src, options(opts))
	if err != nil {
		return ComponentValue{}, wrapErr(err)
	}
	i, st := tk.ParseComponentValue(0, len(tk.Toks))
	if err := status(st); err != nil {
		return ComponentValue{}, err
	}
	return ComponentValue{tk, i}, nil
}

// AnPlusB is the value of an <an+b> microsyntax (CSS Syntax 6): the step A
// and the offset B of "An+B".
type AnPlusB struct{ A, B int }

// ParseAnPlusB parses text as <an+b> in any of its spellings: "odd", "even",
// an integer, or An+B. Whitespace around the value is allowed. It reports false
// for anything else, and for text beyond the input limit.
func ParseAnPlusB(text string) (AnPlusB, bool) {
	tk, err := icss.Tokenize(text, nil)
	if err != nil {
		return AnPlusB{}, false
	}
	a, b, ok := tk.ParseANB(0, len(tk.Toks))
	return AnPlusB{a, b}, ok
}

// String returns the canonical form of the value, such as "2n+1", "-n+3" or "5".
func (v AnPlusB) String() string { return icss.SerializeANB(v.A, v.B) }

// Source returns the text the tree was parsed from. Tokens and comments
// together cover it exactly, so a tree never loses a byte.
func (t *Tree) Source() string {
	if t == nil {
		return ""
	}
	return t.tk.Src
}

// NestingLimitReached reports whether blocks nested deeper than the limit were
// left unparsed ([WithMaxNesting]).
func (t *Tree) NestingLimitReached() bool { return t != nil && t.tk.NestingLimit }

// NumTokens returns the number of tokens.
func (t *Tree) NumTokens() int {
	if t == nil {
		return 0
	}
	return len(t.tk.Toks)
}

// Tokens returns the tokens in source order, whitespace included and comments
// excluded.
func (t *Tree) Tokens() iter.Seq[Token] {
	return func(yield func(Token) bool) {
		if t == nil {
			return
		}
		for i := range t.tk.Toks {
			if !yield(makeToken(t.tk, i)) {
				return
			}
		}
	}
}

// Comments returns the ranges of the comments, in source order. An unclosed
// comment runs to the end of the source.
func (t *Tree) Comments() iter.Seq[Span] {
	return func(yield func(Span) bool) {
		if t == nil {
			return
		}
		tk := t.tk
		pos := 0
		scan := func(from, to int) bool {
			for i := from; i+1 < to; {
				if tk.Src[i] == '/' && tk.Src[i+1] == '*' {
					j := i + 2
					if k := strings.Index(tk.Src[j:to], "*/"); k >= 0 {
						j += k + 2
					} else {
						j = to
					}
					if !yield(Span{i, j}) {
						return false
					}
					i = j
					continue
				}
				i++
			}
			return true
		}
		for i := range tk.Toks {
			if !scan(pos, int(tk.Toks[i].Start)) {
				return
			}
			pos = int(tk.Toks[i].End)
		}
		scan(pos, len(tk.Src))
	}
}

// Values returns the top-level component values of the whole source (CSS
// Syntax 5.4.9). For a tree of rules these are the tokens as a flat list.
func (t *Tree) Values() ComponentValues {
	if t == nil {
		return ComponentValues{}
	}
	return ComponentValues{t.tk, 0, len(t.tk.Toks)}
}

// Nodes returns the top-level rules and declarations in source order.
func (t *Tree) Nodes() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if t == nil || t.sh == nil {
			return
		}
		for c := t.sh.Nodes[icss.Root].FirstChild; c != icss.None; c = t.sh.Nodes[c].NextSib {
			if !yield(Node{t, c}) {
				return
			}
		}
	}
}

// SerializeIdent returns s as a CSS identifier, escaped as the CSSOM requires
// ("serialize an identifier").
func SerializeIdent(s string) string { return icss.SerializeIdent(s) }

// SerializeString returns s as a double-quoted CSS string, escaped as the CSSOM
// requires ("serialize a string").
func SerializeString(s string) string { return icss.SerializeString(s) }
