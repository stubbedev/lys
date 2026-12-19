package css

import (
	"iter"

	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// NodeKind is the type of a rule or declaration node.
type NodeKind uint8

const (
	// NodeInvalid is a construct the specification drops: a declaration without
	// a colon, a stray token, a rule that cannot be parsed. It stays in the
	// tree so its bytes still belong to something. The zero Node is invalid.
	NodeInvalid NodeKind = iota
	// NodeAtRule is an at-rule: "@name prelude;" or "@name prelude { ... }".
	NodeAtRule
	// NodeQualifiedRule is a rule with a prelude and a block, such as a style rule.
	NodeQualifiedRule
	// NodeDeclaration is "name: value" with an optional !important.
	NodeDeclaration
)

// String returns "invalid", "at-rule", "qualified-rule" or "declaration".
func (k NodeKind) String() string {
	return [...]string{"invalid", "at-rule", "qualified-rule", "declaration"}[k&3]
}

// Node is a rule or a declaration of a [Tree]. It is a small handle; the zero
// value is a [NodeInvalid] node that answers empty values.
type Node struct {
	t *Tree
	i int32
}

var noNode icss.Node

func (n Node) nd() *icss.Node {
	if n.t == nil || n.t.sh == nil {
		return &noNode
	}
	return &n.t.sh.Nodes[n.i]
}

func (n Node) tokens() *icss.Tokens {
	if n.t == nil {
		return nil
	}
	return n.t.tk
}

// Kind returns the kind of the node.
func (n Node) Kind() NodeKind {
	if n.t == nil || n.t.sh == nil {
		return NodeInvalid
	}
	switch n.nd().Kind {
	case icss.NodeAtRule:
		return NodeAtRule
	case icss.NodeQualifiedRule:
		return NodeQualifiedRule
	case icss.NodeDeclaration:
		return NodeDeclaration
	}
	return NodeInvalid
}

// Span returns the source range of the node, including its terminating
// semicolon or closing brace when there is one.
func (n Node) Span() Span {
	if n.t == nil || n.t.sh == nil {
		return Span{}
	}
	s := n.t.sh.NodeSpan(int(n.i))
	return Span{s.Start, s.End}
}

// Raw returns the node as written in the source.
func (n Node) Raw() string {
	r := n.Span()
	if n.t == nil {
		return ""
	}
	return n.t.tk.Src[r.Start:r.End]
}

// Parent returns the node this one is nested in, or false for a top-level node.
func (n Node) Parent() (Node, bool) {
	if n.t == nil || n.t.sh == nil {
		return Node{}, false
	}
	p := n.nd().Parent
	if p == icss.None || p == icss.Root {
		return Node{}, false
	}
	return Node{n.t, p}, true
}

// Children returns the nodes nested in the node's block, declarations and
// rules interleaved in source order.
func (n Node) Children() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.t == nil || n.t.sh == nil {
			return
		}
		for c := n.nd().FirstChild; c != icss.None; c = n.t.sh.Nodes[c].NextSib {
			if !yield(Node{n.t, c}) {
				return
			}
		}
	}
}

// Name returns the name of an at-rule (without "@") or a declaration, with
// escapes resolved and the case as written. It is empty for other nodes.
func (n Node) Name() string {
	if k := n.Kind(); k != NodeAtRule && k != NodeDeclaration {
		return ""
	}
	return n.t.sh.NodeName(int(n.i))
}

// NameSpan returns the source range of the name token; for an at-rule it
// includes the "@".
func (n Node) NameSpan() Span {
	if k := n.Kind(); k != NodeAtRule && k != NodeDeclaration {
		return Span{}
	}
	return tokRange(n.tokens(), int(n.nd().Name))
}

func tokRange(tk *icss.Tokens, i int) Span {
	if tk == nil || i < 0 || i >= len(tk.Toks) {
		return Span{}
	}
	return Span{int(tk.Toks[i].Start), int(tk.Toks[i].End)}
}

// Prelude returns the component values between the start of a rule and its
// block or semicolon, whitespace included (use [ComponentValues.Trim]). It
// is empty for a declaration.
func (n Node) Prelude() ComponentValues {
	if k := n.Kind(); k != NodeAtRule && k != NodeQualifiedRule {
		return ComponentValues{}
	}
	lo, hi := n.t.sh.Prelude(int(n.i))
	return ComponentValues{n.t.tk, lo, hi}
}

// PreludeSpan returns the source range of the prelude without the whitespace
// around it.
func (n Node) PreludeSpan() Span { return n.Prelude().Trim().Span() }

// PreludeText returns the prelude as written, without the whitespace around it.
func (n Node) PreludeText() string { return n.Prelude().Trim().Raw() }

// HasBlock reports whether a rule has a {} block (an at-rule may end with a
// semicolon instead).
func (n Node) HasBlock() bool {
	k := n.Kind()
	return (k == NodeAtRule || k == NodeQualifiedRule) && n.nd().Block != icss.None
}

// BlockClosed reports whether the rule's block has its closing brace.
func (n Node) BlockClosed() bool { return n.HasBlock() && n.tokens().Closed(int(n.nd().Block)) }

// BlockSpan returns the source range of the block from "{" to "}" inclusive,
// or to the end of the source when it is not closed. It is empty without a block.
func (n Node) BlockSpan() Span {
	if !n.HasBlock() {
		return Span{}
	}
	tk, b := n.tokens(), int(n.nd().Block)
	end := len(tk.Src)
	if tk.Closed(b) {
		end = int(tk.Toks[tk.Toks[b].B-1].End)
	}
	return Span{int(tk.Toks[b].Start), end}
}

// ContentSpan returns the source range inside the braces of the block, comments
// included, or an empty range without a block.
func (n Node) ContentSpan() Span {
	if !n.HasBlock() {
		return Span{}
	}
	tk, b := n.tokens(), int(n.nd().Block)
	end := len(tk.Src)
	if tk.Closed(b) {
		end = int(tk.Toks[tk.Toks[b].B-1].Start)
	}
	return Span{int(tk.Toks[b].End), end}
}

// Block returns the component values inside the braces of the block (the
// rule's contents as a flat list), or an empty list without a block.
func (n Node) Block() ComponentValues {
	if !n.HasBlock() {
		return ComponentValues{}
	}
	lo, hi, _ := n.t.sh.BlockRange(int(n.i))
	return ComponentValues{n.t.tk, lo, hi}
}

// SemicolonSpan returns the range of the semicolon that ends an at-rule that
// has no block, and false when there is none.
func (n Node) SemicolonSpan() (Span, bool) {
	if n.Kind() != NodeAtRule || n.nd().Block != icss.None || n.nd().Semi == icss.None {
		return Span{}, false
	}
	return tokRange(n.tokens(), int(n.nd().Semi)), true
}

// Value returns the component values of a declaration's value: without the
// whitespace after the colon, a trailing !important and the whitespace before
// it. The value of a unicode-range declaration may hold unicode-range tokens
// (CSS Syntax 5.5.11). It is empty for other nodes.
func (n Node) Value() ComponentValues {
	if n.Kind() != NodeDeclaration {
		return ComponentValues{}
	}
	if icss.EqualFold(n.Name(), "unicode-range") {
		u := n.t.sh.UnicodeRangeValue(int(n.i))
		return ComponentValues{u, 0, len(u.Toks)}
	}
	lo, hi := n.t.sh.DeclValue(int(n.i))
	return ComponentValues{n.t.tk, lo, hi}
}

// ValueSpan returns the source range of a declaration's value.
func (n Node) ValueSpan() Span {
	if n.Kind() != NodeDeclaration {
		return Span{}
	}
	lo, hi := n.t.sh.DeclValue(int(n.i))
	s := n.t.tk.SpanOf(lo, hi)
	return Span{s.Start, s.End}
}

// ValueText returns a declaration's value as written. For a custom property
// this is the value verbatim, as Variables 1 requires.
func (n Node) ValueText() string {
	if n.Kind() != NodeDeclaration {
		return ""
	}
	return n.t.sh.ValueText(int(n.i))
}

// ColonSpan returns the range of the colon of a declaration.
func (n Node) ColonSpan() Span {
	if n.Kind() != NodeDeclaration {
		return Span{}
	}
	return tokRange(n.tokens(), int(n.nd().Colon))
}

// Important reports whether a declaration is written with !important.
func (n Node) Important() bool {
	return n.Kind() == NodeDeclaration && n.nd().Flags&icss.NodeImportant != 0
}

// ImportantSpan returns the range from the "!" to the end of "important",
// and false when the declaration has none.
func (n Node) ImportantSpan() (Span, bool) {
	if !n.Important() || n.nd().Bang == icss.None {
		return Span{}, false
	}
	tk := n.tokens()
	b := int(n.nd().Bang)
	end := int(tk.Toks[b].End)
	for j := b + 1; j < len(tk.Toks); j++ {
		if tk.Toks[j].Kind == icss.Ident {
			end = int(tk.Toks[j].End)
			break
		}
	}
	return Span{int(tk.Toks[b].Start), end}, true
}

// Custom reports whether a declaration is a custom property: its name starts
// with "--".
func (n Node) Custom() bool {
	return n.Kind() == NodeDeclaration && n.nd().Flags&icss.NodeCustom != 0
}
