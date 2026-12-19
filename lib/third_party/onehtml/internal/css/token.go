// Package css implements CSS Syntax: input decoding for stylesheets that
// arrive as bytes, the tokenizer, bracket pairing, and the parser entry points
// (stylesheet, rule, declaration, block contents, component values).
//
// Every token and every parse node carries the exact byte span it came from, so
// later layers can edit CSS without disturbing the bytes around the edit.
// Comments are not tokens; they are the only text that can sit between two
// tokens, so source text = tokens + the gaps between them.
//
// Nothing here recurses on input depth: bracket pairing and block parsing use
// explicit stacks, and nesting beyond Options.MaxDepth degrades (the deeper
// blocks stay unparsed) instead of failing.
package css

// Kind is the type of a token.
type Kind uint8

// Token kinds, one per CSS Syntax token type. The EOF kind is returned past the
// end of a token list and never stored in one.
const (
	EOF Kind = iota
	Ident
	Function // name and "("
	AtKeyword
	Hash
	String
	BadString
	URL
	BadURL
	Delim
	Number
	Percentage
	Dimension
	UnicodeRange
	Whitespace
	CDO
	CDC
	Colon
	Semicolon
	Comma
	LBracket
	RBracket
	LParen
	RParen
	LBrace
	RBrace
)

var kindNames = [...]string{
	EOF: "eof", Ident: "ident", Function: "function", AtKeyword: "at-keyword",
	Hash: "hash", String: "string", BadString: "bad-string", URL: "url",
	BadURL: "bad-url", Delim: "delim", Number: "number", Percentage: "percentage",
	Dimension: "dimension", UnicodeRange: "unicode-range", Whitespace: "whitespace",
	CDO: "cdo", CDC: "cdc", Colon: "colon", Semicolon: "semicolon", Comma: "comma",
	LBracket: "[", RBracket: "]", LParen: "(", RParen: ")", LBrace: "{", RBrace: "}",
}

// String returns the name of the token kind.
func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "invalid"
}

// Opens reports whether k starts a block: a function or one of ( [ {.
func (k Kind) Opens() bool {
	return k == Function || k == LParen || k == LBracket || k == LBrace
}

// Flags carry per-token facts the kind alone does not.
type Flags uint8

const (
	// FlagID marks a hash token whose value is a valid identifier (the "id" type flag).
	FlagID Flags = 1 << iota
	// FlagInteger marks a number or dimension token with the "integer" type flag.
	FlagInteger
	// FlagEscaped marks a token whose value differs from its source slice
	// (escapes, NUL, or bytes that are not valid UTF-8), so it must be decoded.
	FlagEscaped
	// FlagEOF marks a string or url token that ran into the end of the input.
	FlagEOF
	// FlagClosed marks an opening token whose block was closed by its matching token.
	FlagClosed
)

// Token is one CSS token. Start and End are byte offsets into the source.
//
// Payload by kind: for Ident, AtKeyword, Hash, String and URL, [A,B) is the
// source span of the value before decoding; for Function, the name is
// [Start,A) and B is as for the other opening kinds; for Dimension, A is the
// offset of the unit; for UnicodeRange, A and B are the first and last code
// point; for the opening kinds, B is the index just past the block (the index
// of the closing token plus one, or the token count when the block is not
// closed).
type Token struct {
	Start, End int32
	A, B       int32
	Kind       Kind
	Flags      Flags
}

// Has reports whether every flag in f is set.
func (t *Token) Has(f Flags) bool { return t.Flags&f == f }

// Span is a half-open byte range of the source.
type Span struct{ Start, End int }

// Len returns the length of the span.
func (s Span) Len() int { return s.End - s.Start }
