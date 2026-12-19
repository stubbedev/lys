package onehtml

// TokenizerState is an initial state of the [Tokenizer].
type TokenizerState uint8

// The states a tokenizer can start in. They are the states the HTML tree
// builder switches the tokenizer to for text-only elements.
const (
	// DataState is the default state.
	DataState TokenizerState = iota
	// RCDATAState is the state for title and textarea content: character
	// references are decoded but there is no markup but the end tag.
	RCDATAState
	// RAWTEXTState is the state for style, xmp, iframe, noembed and noframes
	// content.
	RAWTEXTState
	// ScriptDataState is the state for script content.
	ScriptDataState
	// PLAINTEXTState is the state after a plaintext start tag: everything is text.
	PLAINTEXTState
	// CDATASectionState is the state inside a CDATA section, which ends at "]]>".
	CDATASectionState
)

// TokenKind is the kind of a [Token].
type TokenKind uint8

// The kinds of token.
const (
	// EOFToken ends the stream.
	EOFToken TokenKind = iota
	// CharacterToken is a run of character data.
	CharacterToken
	// StartTagToken is a start tag.
	StartTagToken
	// EndTagToken is an end tag.
	EndTagToken
	// CommentToken is a comment.
	CommentToken
	// DoctypeToken is a document type declaration.
	DoctypeToken
	// ProcessingInstructionToken is a processing instruction, "<?target data?>".
	ProcessingInstructionToken
)

var tokenKindNames = [...]string{"eof", "character", "start-tag", "end-tag", "comment", "doctype", "processing-instruction"}

// String returns the lower-case name of the kind, such as "start-tag".
func (k TokenKind) String() string {
	if int(k) < len(tokenKindNames) {
		return tokenKindNames[k]
	}
	return "invalid"
}

// AttrQuote is how an attribute's value was written.
type AttrQuote uint8

// The ways a value is written.
const (
	// QuoteNone means the attribute had no "=" and no value.
	QuoteNone AttrQuote = iota
	// QuoteUnquoted means the value follows "=" without quotes; it may be
	// empty, as in "a=".
	QuoteUnquoted
	// QuoteSingle means the value is in single quotes.
	QuoteSingle
	// QuoteDouble means the value is in double quotes.
	QuoteDouble
)

var quoteNames = [...]string{"none", "unquoted", "single", "double"}

// String returns "none", "unquoted", "single" or "double".
func (q AttrQuote) String() string {
	if int(q) < len(quoteNames) {
		return quoteNames[q]
	}
	return "invalid"
}

// TokenAttr is an attribute of a tag token.
type TokenAttr struct {
	// Name is the attribute name, lower-cased.
	Name string
	// Value is the value with character references decoded.
	Value string
	// Quote is how the value was written.
	Quote AttrQuote
	// Start and End bound the whole attribute in the input, from the first
	// character of the name to the end of the value (after a closing quote).
	// NameStart and NameEnd bound the name as written; ValueStart and
	// ValueEnd bound the value as written, inside any quotes and with its
	// character references undecoded (both equal End with no value). All are
	// byte offsets in the input.
	Start, End, NameStart, NameEnd, ValueStart, ValueEnd int
}

// Token is one token of the HTML tokenizer.
type Token struct {
	Kind TokenKind
	// Data is the characters of a character token, the data of a comment or
	// of a processing instruction. Newlines are normalised and character
	// references decoded.
	Data string
	// Name is the lower-cased name of a tag or doctype, or the target of a
	// processing instruction.
	Name string
	// Attrs lists a tag's attributes in source order. A repeated attribute
	// name is dropped: the first wins.
	Attrs []TokenAttr
	// Duplicates lists the attributes dropped from Attrs as repeats, in
	// source order, with their ranges.
	Duplicates  []TokenAttr
	SelfClosing bool
	// Doctype fields: the identifiers and the force-quirks flag. The Has
	// fields tell a missing name or identifier from an empty one.
	PublicID, SystemID            string
	HasName, HasPublic, HasSystem bool
	ForceQuirks                   bool
	// Start and End are the token's byte range in the input. For a character
	// token they cover the source characters of the run, a character
	// reference's whole text included; for a comment, from "<" to after ">"
	// (or the end of input when unclosed).
	Start, End int
	// NameStart and NameEnd are the byte range of a tag's or doctype's name,
	// or a processing instruction's target, as written in the input (before
	// lower-casing).
	NameStart, NameEnd int
}

// Tokenizer runs the HTML tokenizer of the standard alone, without a tree
// builder. It reads UTF-8 text; a lone surrogate written in the three-byte
// form UTF-8 would use for it is passed through and reported as a parse
// error. Use [Parse] for ordinary work: the tokenizer exists for tools and
// for testing. A Tokenizer is for one goroutine at a time; the zero Tokenizer
// and a nil *Tokenizer yield no tokens.
type Tokenizer struct {
	t    *tokenizer
	errs errSink
	src  []byte
	done bool
	err  error
}

// NewTokenizer returns a tokenizer over src, starting in [DataState]. It
// never copies src; the caller must not modify it while tokenizing. Of the
// options only [WithLimits] applies, to the input size ([Limits.MaxInputBytes])
// and the attributes of one tag ([Limits.MaxAttributes]); exceeding one ends
// the stream and is reported by [Tokenizer.Err].
func NewTokenizer(src []byte, opts ...ParseOption) *Tokenizer {
	z := &Tokenizer{src: src}
	z.errs.max = -1
	z.t = newTokenizer(src, &z.errs)
	cfg := newConfig(opts)
	z.t.maxAttrs = cfg.maxAttrs
	if cfg.maxInput >= 0 && len(src) > cfg.maxInput {
		z.err = &LimitError{LimitInputSize, cfg.maxInput}
		z.done = true
	}
	return z
}

// SetForeignContent says whether the adjusted current node is outside the
// HTML namespace, which makes "<![CDATA[" start a section of character data
// instead of a bogus comment. A tree builder sets it before each token; the
// default is false.
func (z *Tokenizer) SetForeignContent(foreign bool) {
	if z != nil && z.t != nil {
		z.t.allowCDATA = foreign
	}
}

// Err returns the [*LimitError] that ended the stream early, or nil.
func (z *Tokenizer) Err() error {
	if z == nil {
		return nil
	}
	return z.err
}

// SetState sets the state the tokenizer reads in next.
func (z *Tokenizer) SetState(s TokenizerState) {
	if z != nil && z.t != nil && s <= CDATASectionState {
		z.t.state = tkState(s)
	}
}

// SetLastStartTag sets the name of the last start tag emitted, which decides
// which end tag ends the text states (the "appropriate end tag").
func (z *Tokenizer) SetLastStartTag(name string) {
	if z == nil || z.t == nil {
		return
	}
	z.t.lastStart = append(z.t.lastStart[:0], name...)
}

// Next returns the next token. After the end-of-file token it returns false.
func (z *Tokenizer) Next() (Token, bool) {
	if z == nil || z.t == nil || z.done {
		return Token{}, false
	}
	z.t.next()
	if z.t.limit != nil {
		z.err, z.done = z.t.limit, true
		return Token{}, false
	}
	tk := &z.t.tok
	out := Token{Start: tk.start, End: tk.end, NameStart: tk.nstart, NameEnd: tk.nend}
	switch tk.kind {
	case tokEOF:
		z.done = true
		out.Kind = EOFToken
	case tokChars:
		out.Kind = CharacterToken
		out.Data = string(tk.data)
	case tokComment:
		out.Kind = CommentToken
		out.Data = string(tk.data)
	case tokPI:
		out.Kind = ProcessingInstructionToken
		out.Name = string(tk.name)
		out.Data = string(tk.data)
	case tokStart, tokEnd:
		out.Kind = StartTagToken
		if tk.kind == tokEnd {
			out.Kind = EndTagToken
		}
		out.Name = string(tk.name)
		out.SelfClosing = tk.selfClosing
		for i := range tk.attrs {
			a := &tk.attrs[i]
			ta := TokenAttr{Name: string(a.name), Value: string(a.value),
				Start: a.start, End: a.end, NameStart: a.start, NameEnd: a.nend, ValueStart: a.end, ValueEnd: a.end}
			switch {
			case a.quote == '"':
				ta.Quote = QuoteDouble
			case a.quote == '\'':
				ta.Quote = QuoteSingle
			case a.hasVal:
				ta.Quote = QuoteUnquoted
			}
			if a.hasVal {
				ta.ValueStart, ta.ValueEnd = a.vstart, a.vend
			}
			if a.dup {
				out.Duplicates = append(out.Duplicates, ta)
			} else {
				out.Attrs = append(out.Attrs, ta)
			}
		}
	case tokDoctype:
		out.Kind = DoctypeToken
		out.Name = string(tk.name)
		out.PublicID, out.SystemID = string(tk.public), string(tk.system)
		out.HasName, out.HasPublic, out.HasSystem = tk.hasName, tk.hasPublic, tk.hasSystem
		out.ForceQuirks = tk.forceQuirks
	}
	return out, true
}

// Errors returns the parse errors found so far, in input order, together
// with the input stream errors (control characters, noncharacters,
// surrogates) of the whole input. Offset and TextOffset are both offsets in
// the input. Read the tokenizer to the end first for a complete list.
func (z *Tokenizer) Errors() []ParseError {
	if z == nil || z.t == nil {
		return nil
	}
	errs := mergeErrors(z.errs.list, inputStreamErrors(z.src, -1))
	out := make([]ParseError, len(errs))
	for i, e := range errs {
		e.Offset = e.TextOffset
		out[i] = e
	}
	return out
}
