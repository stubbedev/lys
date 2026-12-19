package css

import "iter"

// NodeKind is the type of a parse tree node.
type NodeKind uint8

// Node kinds. A node the specification drops (an invalid declaration or rule,
// a qualified rule that never got its block) is kept as NodeInvalid so every
// construct in the source has a span.
const (
	NodeRoot NodeKind = iota
	NodeAtRule
	NodeQualifiedRule
	NodeDeclaration
	NodeInvalid
)

// NodeFlags carry per-node facts.
type NodeFlags uint8

const (
	// NodeImportant marks a declaration written with !important.
	NodeImportant NodeFlags = 1 << iota
	// NodeCustom marks a declaration whose name starts with "--".
	NodeCustom
	// NodeTerminated marks a node ended by a semicolon.
	NodeTerminated
	// NodeBlockClosed marks a rule whose {} block has its closing brace.
	NodeBlockClosed
)

// None is the "no index" value of Node link and token fields.
const None = -1

// Node is one parsed construct. All indexes into the token list are token
// indexes; None means absent.
//
// For an at-rule or qualified rule, [Lo,Hi) is the prelude (every token between
// the rule's start and its block or semicolon, whitespace included) and Block
// is the index of the "{" token. For a declaration, [Lo,Hi) is the value:
// leading whitespace after the colon, a trailing !important and trailing
// whitespace are excluded. Start and End are byte offsets; End is past the
// terminating semicolon or closing brace when there is one.
type Node struct {
	Kind  NodeKind
	Flags NodeFlags

	Start, End int32

	Parent, FirstChild, LastChild, NextSib int32

	Name  int32 // at-keyword token of an at-rule, name token of a declaration
	Lo    int32
	Hi    int32
	Block int32 // "{" token of a rule with a block
	Colon int32 // declaration colon
	Bang  int32 // "!" token of !important
	Semi  int32 // terminating ";" token
}

// Sheet is a parsed source: the tokens, and the nodes found in them. Node 0 is
// the root; its children are the top-level constructs in source order.
type Sheet struct {
	*Tokens
	Nodes []Node
}

// Root is the index of the root node.
const Root = 0

// Children yields the indexes of the children of node n in source order.
func (s *Sheet) Children(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for c := s.Nodes[n].FirstChild; c != None; c = s.Nodes[c].NextSib {
			if !yield(int(c)) {
				return
			}
		}
	}
}

// NodeSpan returns the source span of node n.
func (s *Sheet) NodeSpan(n int) Span {
	return Span{int(s.Nodes[n].Start), int(s.Nodes[n].End)}
}

// NodeName returns the decoded name of an at-rule (without "@") or declaration.
func (s *Sheet) NodeName(n int) string {
	if s.Nodes[n].Name == None {
		return ""
	}
	return s.Value(int(s.Nodes[n].Name))
}

// Prelude returns the token range of a rule's prelude.
func (s *Sheet) Prelude(n int) (lo, hi int) { return int(s.Nodes[n].Lo), int(s.Nodes[n].Hi) }

// DeclValue returns the token range of a declaration's value.
func (s *Sheet) DeclValue(n int) (lo, hi int) { return int(s.Nodes[n].Lo), int(s.Nodes[n].Hi) }

// BlockRange returns the token range inside a rule's {} block, and whether the
// rule has a block. A block that is never closed runs to the end of the tokens
// it sits in.
func (s *Sheet) BlockRange(n int) (lo, hi int, ok bool) {
	b := int(s.Nodes[n].Block)
	if b == None {
		return 0, 0, false
	}
	lo, hi = s.Inner(b)
	return lo, hi, true
}

// ValueText returns the source text of a declaration's value, as written. For a
// custom property this is the value verbatim.
func (s *Sheet) ValueText(n int) string {
	lo, hi := s.DeclValue(n)
	return s.Text(lo, hi)
}

// UnicodeRangeValue re-tokenizes the value of a unicode-range declaration with
// unicode-range tokens allowed (5.5.11). The offsets in the returned tokens are
// offsets into the sheet's source.
func (s *Sheet) UnicodeRangeValue(n int) *Tokens {
	lo, hi := s.DeclValue(n)
	sp := s.SpanOf(lo, hi)
	t := &Tokens{Src: s.Src, Toks: tokenizeRange(s.Src, sp.Start, sp.End, true)}
	t.pair(DefaultMaxDepth)
	return t
}

type parseMode uint8

const (
	modeSheet parseMode = iota // consume a stylesheet's contents
	modeRule                   // parse a rule: like a stylesheet, but CDO and CDC are ordinary tokens
	modeBlock                  // consume a block's contents (nested)
	modeDecls                  // parse a list of declarations, keeping at-rules and invalid entries
)

type frame struct {
	parent int32
	pos    int
	hi     int
	mode   parseMode
}

type parser struct {
	*Tokens
	nodes    []Node
	maxDepth int
}

func newParser(t *Tokens, o *Options) *parser {
	p := &parser{Tokens: t, maxDepth: o.maxDepth()}
	p.nodes = make([]Node, 1, len(t.Toks)/8+4)
	p.nodes[0] = Node{Kind: NodeRoot, Start: 0, End: int32(len(t.Src)), Parent: None, FirstChild: None,
		LastChild: None, NextSib: None, Name: None, Block: None, Colon: None, Bang: None, Semi: None, Lo: 0, Hi: int32(len(t.Toks))}
	return p
}

func (p *parser) sheet() *Sheet { return &Sheet{Tokens: p.Tokens, Nodes: p.nodes} }

func (p *parser) add(parent int32, n Node) int32 {
	idx := int32(len(p.nodes))
	n.Parent = parent
	n.FirstChild, n.LastChild, n.NextSib = None, None, None
	p.nodes = append(p.nodes, n)
	par := &p.nodes[parent]
	if par.LastChild == None {
		par.FirstChild = idx
	} else {
		p.nodes[par.LastChild].NextSib = idx
	}
	par.LastChild = idx
	return idx
}

// run parses the token range [lo,hi) as the contents of the root in mode m.
// With one set, only the first construct of the root frame is parsed and the
// index after it is returned.
func (p *parser) run(m parseMode, lo, hi int, one bool) (rest int) {
	stack := []frame{{parent: Root, pos: lo, hi: hi, mode: m}}
	rest = hi
	for len(stack) > 0 {
		top := len(stack) - 1
		f := &stack[top]
		toks := p.Toks
		if f.pos >= f.hi {
			stack = stack[:top]
			continue
		}
		switch toks[f.pos].Kind {
		case Whitespace:
			f.pos++
			continue
		case Semicolon:
			if f.mode >= modeBlock {
				f.pos++
				continue
			}
		case CDO, CDC:
			if f.mode == modeSheet {
				f.pos++
				continue
			}
		case RBrace:
			if f.mode == modeBlock {
				// A closing brace that closes nothing here ends the block contents.
				f.pos = f.hi
				continue
			}
		}
		var child frame
		var push bool
		if toks[f.pos].Kind == AtKeyword {
			child, push = p.atRule(f)
		} else if f.mode < modeBlock {
			child, push = p.qualifiedRule(f)
		} else if f.mode == modeBlock {
			var ok bool
			if child, push, ok = p.declaration(f); !ok {
				child, push = p.qualifiedRule(f)
			}
		} else {
			var ok bool
			if child, push, ok = p.declaration(f); !ok {
				p.badDeclaration(f)
			}
		}
		if one && top == 0 {
			rest = f.pos
			f.pos = f.hi
		}
		if push && len(stack) < p.maxDepth {
			stack = append(stack, child)
		}
	}
	return rest
}

// atRule consumes an at-rule (5.5.2) at f.pos. When the rule has a block that
// should be parsed, it returns the frame for the block's contents.
func (p *parser) atRule(f *frame) (child frame, push bool) {
	t := p.Tokens
	toks := t.Toks
	start := f.pos
	n := Node{Kind: NodeAtRule, Name: int32(start), Block: None, Colon: None, Bang: None, Semi: None,
		Start: toks[start].Start}
	j := start + 1
	end := f.hi
scan:
	for j < f.hi {
		switch toks[j].Kind {
		case Semicolon:
			n.Semi = int32(j)
			n.Flags |= NodeTerminated
			end = j + 1
			break scan
		case RBrace:
			if f.mode == modeBlock {
				end = j
				break scan
			}
		case LBrace:
			n.Block = int32(j)
			end = int(toks[j].B)
			break scan
		}
		j = t.Next(j)
	}
	n.Lo, n.Hi = int32(start+1), int32(min(j, f.hi))
	p.finishRule(&n, start+1, end, j)
	f.pos = min(end, f.hi)
	idx := p.add(f.parent, n)
	return p.blockFrame(idx, &n)
}

// finishRule sets the end offset of a rule whose first token is first and that
// ends at token index end; j is the index where the prelude scan stopped.
func (p *parser) finishRule(n *Node, first, end, j int) {
	t := p.Tokens
	switch {
	case n.Semi != None:
		n.End = t.Toks[n.Semi].End
	case n.Block != None:
		if t.Toks[n.Block].Flags&FlagClosed != 0 {
			n.End = t.Toks[end-1].End
			n.Flags |= NodeBlockClosed
		} else {
			n.End = int32(len(t.Src))
		}
	default:
		// Ended by the end of the range: up to the last non-whitespace token.
		e := min(j, len(t.Toks))
		for e > first+1 && t.Toks[e-1].Kind == Whitespace {
			e--
		}
		if e > 0 {
			n.End = t.Toks[e-1].End
		}
	}
}

func (p *parser) blockFrame(idx int32, n *Node) (frame, bool) {
	if n.Block == None {
		return frame{}, false
	}
	lo, hi := p.Inner(int(n.Block))
	return frame{parent: idx, pos: lo, hi: hi, mode: modeBlock}, true
}

// qualifiedRule consumes a qualified rule (5.5.3) at f.pos. In block contents
// a semicolon stops it and a rule that does not get a block becomes an invalid node.
func (p *parser) qualifiedRule(f *frame) (child frame, push bool) {
	t := p.Tokens
	toks := t.Toks
	start := f.pos
	n := Node{Kind: NodeQualifiedRule, Name: None, Block: None, Colon: None, Bang: None, Semi: None,
		Start: toks[start].Start, Lo: int32(start)}
	j := start
	end := f.hi
	invalid := false
scan:
	for j < f.hi {
		switch toks[j].Kind {
		case Semicolon:
			if f.mode == modeBlock {
				n.Semi = int32(j)
				n.Flags |= NodeTerminated
				end = j + 1
				invalid = true
				break scan
			}
		case RBrace:
			if f.mode == modeBlock {
				end = j
				invalid = true
				break scan
			}
		case LBrace:
			if p.looksLikeCustomProperty(start, j) {
				// A custom property that did not parse as a declaration is
				// not a rule: drop it (5.5.3). Nested, it runs to the next
				// semicolon; at the top level it is just the block.
				invalid = true
				if f.mode == modeBlock {
					k := j
					for k < f.hi && toks[k].Kind != Semicolon && toks[k].Kind != RBrace {
						k = t.Next(k)
					}
					if k < f.hi && toks[k].Kind == Semicolon {
						n.Semi = int32(k)
						n.Flags |= NodeTerminated
						k++
					}
					end = k
				} else {
					end = int(toks[j].B)
				}
				j = end
				break scan
			}
			n.Block = int32(j)
			end = int(toks[j].B)
			break scan
		}
		j = t.Next(j)
	}
	if j >= f.hi && n.Block == None && !invalid {
		// The range ended before a block: the rule is dropped.
		invalid = true
		end = f.hi
	}
	n.Hi = int32(min(j, f.hi))
	if invalid {
		n.Kind = NodeInvalid
		n.Block = None
		n.Hi = int32(end)
		if n.Semi != None {
			n.End = toks[n.Semi].End
		} else {
			e := min(end, len(toks))
			for e > start+1 && toks[e-1].Kind == Whitespace {
				e--
			}
			n.End = toks[e-1].End
		}
		if end > len(toks) {
			end = len(toks)
		}
		f.pos = end
		p.add(f.parent, n)
		return frame{}, false
	}
	p.finishRule(&n, start, end, j)
	f.pos = min(end, f.hi)
	idx := p.add(f.parent, n)
	return p.blockFrame(idx, &n)
}

// looksLikeCustomProperty reports whether the first two non-whitespace
// component values of toks[lo:hi) are an ident starting with "--" and a colon.
func (p *parser) looksLikeCustomProperty(lo, hi int) bool {
	t := p.Tokens
	i := t.SkipWS(lo, hi)
	if i >= hi || t.Toks[i].Kind != Ident || !t.hasDashDashPrefix(i) {
		return false
	}
	i = t.SkipWS(i+1, hi)
	return i < hi && t.Toks[i].Kind == Colon
}

func (t *Tokens) hasDashDashPrefix(i int) bool {
	tok := &t.Toks[i]
	if tok.Flags&FlagEscaped == 0 {
		return tok.B-tok.A >= 2 && t.Src[tok.A] == '-' && t.Src[tok.A+1] == '-'
	}
	v := t.Value(i)
	return len(v) >= 2 && v[0] == '-' && v[1] == '-'
}

// declaration tries to consume a declaration (5.5.6) at f.pos. It reports
// false, leaving f untouched, when the tokens are not one. In block contents a
// closing brace that closes nothing ends the value. The terminating semicolon
// is recorded but not consumed.
func (p *parser) declaration(f *frame) (child frame, push bool, ok bool) {
	t := p.Tokens
	toks := t.Toks
	start := f.pos
	if toks[start].Kind != Ident {
		return frame{}, false, false
	}
	colon := t.SkipWS(start+1, f.hi)
	if colon >= f.hi || toks[colon].Kind != Colon {
		return frame{}, false, false
	}
	custom := t.hasDashDashPrefix(start)
	v0 := t.SkipWS(colon+1, f.hi)

	// Find the end of the value and the !important marker in one pass over
	// the top-level component values. A {} block is only allowed as the whole
	// value of a non-custom property, so a second value next to one ends the
	// attempt at once; that keeps long runs of rules linear.
	vend := f.hi
	semi := None
	a, b := None, None // the last two non-whitespace top-level values
	sawBrace, other := false, 0
scan:
	for j := v0; j < f.hi; {
		k := toks[j].Kind
		switch {
		case k == Semicolon:
			vend, semi = j, j
			break scan
		case k == RBrace && f.mode == modeBlock:
			vend = j
			break scan
		case k == Whitespace:
			j++
			continue
		}
		if !custom {
			if sawBrace {
				imp := p.importantAt(j, f.hi)
				if imp == None {
					return frame{}, false, false
				}
				a, b = j, imp
				j = imp + 1
				continue
			}
			if k == LBrace {
				if other > 0 {
					return frame{}, false, false
				}
				sawBrace = true
			}
		}
		other++
		a, b = b, j
		j = t.Next(j)
	}

	vhi := vend
	n := Node{Kind: NodeDeclaration, Name: int32(start), Colon: int32(colon), Block: None, Bang: None, Semi: None,
		Start: toks[start].Start, Lo: int32(v0)}
	if a != None && b != None && toks[a].Kind == Delim && t.IsDelim(a, '!') &&
		toks[b].Kind == Ident && t.ValueEquals(b, "important") {
		vhi = a
		n.Bang = int32(a)
		n.Flags |= NodeImportant
	}
	for vhi > v0 && toks[vhi-1].Kind == Whitespace {
		vhi--
	}
	n.Hi = int32(vhi)
	if custom {
		n.Flags |= NodeCustom
	}
	if semi != None {
		n.Semi = int32(semi)
		n.Flags |= NodeTerminated
		n.End = toks[semi].End
	} else {
		e := vend
		for e > colon+1 && toks[e-1].Kind == Whitespace {
			e--
		}
		n.End = toks[e-1].End
	}
	if semi != None {
		f.pos = semi
	} else {
		f.pos = vend
	}
	p.add(f.parent, n)
	return frame{}, false, true
}

// importantAt returns the index of the "important" ident when toks[j:hi) up to
// the next top-level semicolon is "!" "important" and nothing else, ignoring
// whitespace, and None otherwise.
func (p *parser) importantAt(j, hi int) int {
	t := p.Tokens
	if t.Toks[j].Kind != Delim || !t.IsDelim(j, '!') {
		return None
	}
	i := t.SkipWS(j+1, hi)
	if i >= hi || t.Toks[i].Kind != Ident || !t.ValueEquals(i, "important") {
		return None
	}
	e := t.SkipWS(i+1, hi)
	if e < hi && t.Toks[e].Kind != Semicolon && t.Toks[e].Kind != RBrace {
		return None
	}
	return i
}

// badDeclaration consumes the remnants of a bad declaration (5.5.6) as an
// invalid node, up to and including the next top-level semicolon.
func (p *parser) badDeclaration(f *frame) {
	t := p.Tokens
	toks := t.Toks
	start := f.pos
	j := start
	n := Node{Kind: NodeInvalid, Name: None, Block: None, Colon: None, Bang: None, Semi: None,
		Start: toks[start].Start, Lo: int32(start)}
	for j < f.hi && toks[j].Kind != Semicolon {
		j = t.Next(j)
	}
	end := min(j, f.hi)
	if j < f.hi {
		n.Semi = int32(j)
		n.Flags |= NodeTerminated
		end = j + 1
		n.End = toks[j].End
	} else {
		e := end
		for e > start+1 && toks[e-1].Kind == Whitespace {
			e--
		}
		n.End = toks[e-1].End
	}
	n.Hi = int32(end)
	f.pos = end
	p.add(f.parent, n)
}

// ParseStylesheet parses src as the contents of a stylesheet (5.5.1): at-rules
// and qualified rules, with CDO and CDC tokens between rules discarded. Blocks
// are parsed as block contents, so a rule's children are its declarations and
// nested rules in source order. A construct that is dropped appears as an
// invalid node. The only error is a limit.
func ParseStylesheet(src string, o *Options) (*Sheet, error) {
	return parseAll(src, o, modeSheet)
}

// ParseBlockContents parses src as the contents of a {} block (5.5.5): rules and
// declarations interleaved, as in CSS nesting and the style attribute.
func ParseBlockContents(src string, o *Options) (*Sheet, error) {
	return parseAll(src, o, modeBlock)
}

// ParseDeclarationList parses src with "parse a list of declarations" (5.4.5),
// keeping at-rules as nodes and anything that is not a declaration as an
// invalid node (the specification discards both). Qualified rules are not
// recognized: they are invalid declarations.
func ParseDeclarationList(src string, o *Options) (*Sheet, error) {
	return parseAll(src, o, modeDecls)
}

func parseAll(src string, o *Options, m parseMode) (*Sheet, error) {
	t, err := Tokenize(src, o)
	if err != nil {
		return nil, err
	}
	p := newParser(t, o)
	p.run(m, 0, len(t.Toks), false)
	return p.sheet(), nil
}

// Status is the outcome of a single-item entry point.
type Status uint8

// Statuses of the single-item parse entry points.
const (
	StatusOK         Status = iota
	StatusEmpty             // nothing but whitespace and comments
	StatusInvalid           // the input is not the item
	StatusExtraInput        // the item is followed by more input
)

// String returns the status as the css-parsing-tests suite names it.
func (s Status) String() string {
	return [...]string{"ok", "empty", "invalid", "extra-input"}[s]
}

// ParseRule parses src as exactly one rule (5.4.6). On StatusOK, the rule is
// the first child of the root.
func ParseRule(src string, o *Options) (*Sheet, Status, error) {
	t, err := Tokenize(src, o)
	if err != nil {
		return nil, 0, err
	}
	p := newParser(t, o)
	n := len(t.Toks)
	lo := t.SkipWS(0, n)
	if lo >= n {
		return p.sheet(), StatusEmpty, nil
	}
	// A rule is parsed like a stylesheet's rule: a stray ; or } is part of a prelude.
	rest := p.run(modeRule, lo, n, true)
	s := p.sheet()
	if s.Nodes[Root].FirstChild == None || s.Nodes[s.Nodes[Root].FirstChild].Kind == NodeInvalid {
		return s, StatusInvalid, nil
	}
	if t.SkipWS(rest, n) < n {
		return s, StatusExtraInput, nil
	}
	return s, StatusOK, nil
}

// ParseDeclaration parses src as exactly one declaration (5.4.7). On StatusOK
// it is the first child of the root. The value ends at the first semicolon,
// which counts as extra input.
func ParseDeclaration(src string, o *Options) (*Sheet, Status, error) {
	t, err := Tokenize(src, o)
	if err != nil {
		return nil, 0, err
	}
	p := newParser(t, o)
	n := len(t.Toks)
	lo := t.SkipWS(0, n)
	if lo >= n {
		return p.sheet(), StatusEmpty, nil
	}
	f := frame{parent: Root, pos: lo, hi: n, mode: modeDecls}
	if _, _, ok := p.declaration(&f); !ok {
		return p.sheet(), StatusInvalid, nil
	}
	if t.SkipWS(f.pos, n) < n {
		return p.sheet(), StatusExtraInput, nil
	}
	return p.sheet(), StatusOK, nil
}

// ParseComponentValue parses the token range [lo,hi) as exactly one component
// value (5.4.8) and returns the index of its first token.
func (t *Tokens) ParseComponentValue(lo, hi int) (int, Status) {
	i := t.SkipWS(lo, hi)
	if i >= hi {
		return 0, StatusEmpty
	}
	if t.SkipWS(t.Next(i), hi) < hi {
		return i, StatusExtraInput
	}
	return i, StatusOK
}

// Values yields the index of each top-level component value in [lo,hi).
func (t *Tokens) Values(lo, hi int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := lo; i < hi; i = t.Next(i) {
			if !yield(i) {
				return
			}
		}
	}
}
