package css

import (
	"iter"

	icss "github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// TokenKind is the type of a token (CSS Syntax 4).
type TokenKind uint8

// Token kinds, one per token type of CSS Syntax.
const (
	TokenIdent        = TokenKind(icss.Ident)
	TokenFunction     = TokenKind(icss.Function) // a name and "("
	TokenAtKeyword    = TokenKind(icss.AtKeyword)
	TokenHash         = TokenKind(icss.Hash)
	TokenString       = TokenKind(icss.String)
	TokenBadString    = TokenKind(icss.BadString)
	TokenURL          = TokenKind(icss.URL)
	TokenBadURL       = TokenKind(icss.BadURL)
	TokenDelim        = TokenKind(icss.Delim)
	TokenNumber       = TokenKind(icss.Number)
	TokenPercentage   = TokenKind(icss.Percentage)
	TokenDimension    = TokenKind(icss.Dimension)
	TokenUnicodeRange = TokenKind(icss.UnicodeRange)
	TokenWhitespace   = TokenKind(icss.Whitespace)
	TokenCDO          = TokenKind(icss.CDO)
	TokenCDC          = TokenKind(icss.CDC)
	TokenColon        = TokenKind(icss.Colon)
	TokenSemicolon    = TokenKind(icss.Semicolon)
	TokenComma        = TokenKind(icss.Comma)
	TokenLBracket     = TokenKind(icss.LBracket)
	TokenRBracket     = TokenKind(icss.RBracket)
	TokenLParen       = TokenKind(icss.LParen)
	TokenRParen       = TokenKind(icss.RParen)
	TokenLBrace       = TokenKind(icss.LBrace)
	TokenRBrace       = TokenKind(icss.RBrace)
)

// String returns the name of the kind as the specification spells it, for
// example "ident" or "at-keyword".
func (k TokenKind) String() string { return icss.Kind(k).String() }

// Token is one CSS token with the facts its kind carries. Fields that do not
// apply to the kind are zero.
type Token struct {
	Kind TokenKind
	Span Span
	// Raw is the token as written in the source.
	Raw string
	// Value is the decoded text of an ident, function name, at-keyword, hash,
	// string or url token (escapes resolved), and the character of a delim.
	Value string
	// Number is the numeric value of a number, percentage or dimension; the
	// percentage's value is not divided by 100. Repr is the numeric part as
	// written, Integer reports the "integer" type flag, and Unit is a
	// dimension's decoded unit.
	Number  float64
	Repr    string
	Integer bool
	Unit    string
	// ID is the "id" type flag of a hash token: its value is an identifier.
	ID bool
	// Terminated is false for a string or url token that ran into the end of
	// the input; it is true for every other token.
	Terminated bool
	// First and Last are the code points of a unicode-range token.
	First, Last rune
}

func makeToken(tk *icss.Tokens, i int) Token {
	t := &tk.Toks[i]
	o := Token{Kind: TokenKind(t.Kind), Span: Span{int(t.Start), int(t.End)}, Raw: tk.Raw(i), Terminated: true}
	switch t.Kind {
	case icss.Ident, icss.AtKeyword, icss.Function:
		o.Value = tk.Value(i)
	case icss.Hash:
		o.Value = tk.Value(i)
		o.ID = t.Flags&icss.FlagID != 0
	case icss.String, icss.URL:
		o.Value = tk.Value(i)
		o.Terminated = t.Flags&icss.FlagEOF == 0
	case icss.Delim:
		o.Value = string(tk.DelimRune(i))
	case icss.Number, icss.Percentage, icss.Dimension:
		o.Number, o.Repr, o.Integer = tk.Number(i), tk.Repr(i), tk.IsInteger(i)
		if t.Kind == icss.Dimension {
			o.Unit = tk.Unit(i)
		}
	case icss.UnicodeRange:
		o.First, o.Last = rune(t.A), rune(t.B)
	}
	return o
}

// ValueKind says what a [ComponentValue] is (CSS Syntax 5.4.9).
type ValueKind uint8

const (
	// ValueToken is a single preserved token.
	ValueToken ValueKind = iota
	// ValueFunction is a function: a name, "(", component values and ")".
	ValueFunction
	// ValueBlock is a simple block: (), [] or {}.
	ValueBlock
)

// ComponentValue is a preserved token, a function or a simple block. It is a
// small handle on a [Tree]; the zero value is empty.
type ComponentValue struct {
	tk *icss.Tokens
	i  int
}

// Kind returns what the value is. The zero value is a [ValueToken].
func (v ComponentValue) Kind() ValueKind {
	if v.tk == nil || !v.tk.Toks[v.i].Kind.Opens() {
		return ValueToken
	}
	if v.tk.Toks[v.i].Kind == icss.Function {
		return ValueFunction
	}
	return ValueBlock
}

// Token returns the token: the token itself, or the opening token of a
// function or block.
func (v ComponentValue) Token() Token {
	if v.tk == nil {
		return Token{}
	}
	return makeToken(v.tk, v.i)
}

// Children returns the values inside a function or block, which is empty for
// a token.
func (v ComponentValue) Children() ComponentValues {
	if v.tk == nil {
		return ComponentValues{}
	}
	lo, hi := v.tk.Inner(v.i)
	return ComponentValues{v.tk, lo, hi}
}

// Closed reports whether a function or block has its closing token; one cut off
// by the end of the input does not. It is true for a token.
func (v ComponentValue) Closed() bool {
	return v.tk == nil || !v.tk.Toks[v.i].Kind.Opens() || v.tk.Closed(v.i)
}

// Span returns the source range of the value, a whole block included.
func (v ComponentValue) Span() Span {
	if v.tk == nil {
		return Span{}
	}
	s := v.tk.Span(v.i)
	return Span{s.Start, s.End}
}

// Raw returns the value as written in the source.
func (v ComponentValue) Raw() string {
	if v.tk == nil {
		return ""
	}
	s := v.tk.Span(v.i)
	return v.tk.Src[s.Start:s.End]
}

// String returns the canonical serialization of the value (CSS Syntax 9):
// comments dropped, runs of whitespace as one space, anything left open
// closed.
func (v ComponentValue) String() string {
	if v.tk == nil {
		return ""
	}
	return v.tk.SerializeTokens(v.i, v.tk.Next(v.i))
}

// ComponentValues is a list of component values: the prelude or value of a
// rule, the inside of a block, or a whole source. It is a view on a [Tree];
// the zero value is empty.
type ComponentValues struct {
	tk     *icss.Tokens
	lo, hi int
}

// IsEmpty reports whether the list has no values.
func (l ComponentValues) IsEmpty() bool { return l.tk == nil || l.lo >= l.hi }

// Len returns the number of top-level values (a function or block counts
// once, whatever it holds).
func (l ComponentValues) Len() int {
	n := 0
	for range l.All() {
		n++
	}
	return n
}

// All returns the values in order. Whitespace is a value.
func (l ComponentValues) All() iter.Seq[ComponentValue] {
	return func(yield func(ComponentValue) bool) {
		if l.tk == nil {
			return
		}
		for i := l.lo; i < l.hi; i = l.tk.Next(i) {
			if !yield(ComponentValue{l.tk, i}) {
				return
			}
		}
	}
}

// Trim returns the list without whitespace at both ends.
func (l ComponentValues) Trim() ComponentValues {
	if l.tk == nil {
		return l
	}
	l.lo, l.hi = l.tk.TrimWS(l.lo, l.hi)
	return l
}

// Span returns the source range from the first value to the end of the last;
// for an empty list, an empty range where the list would start.
func (l ComponentValues) Span() Span {
	if l.tk == nil {
		return Span{}
	}
	s := l.tk.SpanOf(l.lo, l.hi)
	return Span{s.Start, s.End}
}

// Raw returns the list as written in the source, comments included.
func (l ComponentValues) Raw() string {
	if l.tk == nil {
		return ""
	}
	return l.tk.Text(l.lo, l.hi)
}

// String returns the canonical serialization of the list (CSS Syntax 9): every
// token in canonical form, one space for a run of whitespace, no comments, open
// blocks closed. Parsing the result gives the same tokens, and serializing
// those again gives the same text.
func (l ComponentValues) String() string {
	if l.tk == nil {
		return ""
	}
	return l.tk.SerializeTokens(l.lo, l.hi)
}

// Split cuts the list at its top-level commas (CSS Syntax 5.4.10). An empty
// list has no parts, and a final comma adds none.
func (l ComponentValues) Split() []ComponentValues {
	if l.tk == nil {
		return nil
	}
	var out []ComponentValues
	l.tk.SplitComma(l.lo, l.hi, func(lo, hi int) bool {
		out = append(out, ComponentValues{l.tk, lo, hi})
		return true
	})
	return out
}
