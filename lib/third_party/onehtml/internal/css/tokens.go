package css

import "unicode/utf8"

// asciiEqualFold reports whether a and b are equal when only the ASCII letters
// are case-folded, which is what every comparison in CSS Syntax means by "ASCII
// case-insensitive".
func asciiEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x != y {
			if 'A' <= x && x <= 'Z' {
				x += 'a' - 'A'
			}
			if 'A' <= y && y <= 'Z' {
				y += 'a' - 'A'
			}
			if x != y {
				return false
			}
		}
	}
	return true
}

// EqualFold reports whether a and b are equal under ASCII case folding.
func EqualFold(a, b string) bool { return asciiEqualFold(a, b) }

// ASCIILower returns s with ASCII letters lower-cased; s itself when it has none.
func ASCIILower(s string) string {
	for i := 0; i < len(s); i++ {
		if 'A' <= s[i] && s[i] <= 'Z' {
			b := []byte(s)
			for ; i < len(b); i++ {
				if 'A' <= b[i] && b[i] <= 'Z' {
					b[i] += 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return s
}

// unescape decodes a token value: escapes, NUL and invalid UTF-8 (both U+FFFD,
// CSS Syntax 3.3). In a string, a backslash at the end of the input is dropped
// and a backslash-newline is a line continuation; elsewhere a backslash at the
// end of the input is U+FFFD.
func unescape(s string, inString bool) string {
	var b []byte
	start := 0 // start of the not yet copied run
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == '\\':
			b = append(b, s[start:i]...)
			i++
			if i >= len(s) {
				if !inString {
					b = utf8.AppendRune(b, utf8.RuneError)
				}
				start = i
				break
			}
			c2 := s[i]
			switch {
			case cls[c2]&cHex != 0:
				var v uint32
				k := 0
				for ; k < 6 && i < len(s) && cls[s[i]]&cHex != 0; k++ {
					v = v<<4 | hexVal(s[i])
					i++
				}
				if i < len(s) && cls[s[i]]&cWS != 0 {
					if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
						i++
					}
					i++
				}
				if v == 0 || v > 0x10FFFF || v >= 0xD800 && v <= 0xDFFF {
					v = utf8.RuneError
				}
				b = utf8.AppendRune(b, rune(v))
			case isNL(c2):
				if c2 == '\r' && i+1 < len(s) && s[i+1] == '\n' {
					i++
				}
				i++
			default:
				r, sz := utf8.DecodeRuneInString(s[i:])
				b = utf8.AppendRune(b, r)
				i += sz
			}
			start = i
		case c == 0:
			b = append(b, s[start:i]...)
			b = utf8.AppendRune(b, utf8.RuneError)
			i++
			start = i
		case c >= utf8.RuneSelf:
			r, sz := utf8.DecodeRuneInString(s[i:])
			if r == utf8.RuneError && sz == 1 {
				b = append(b, s[start:i]...)
				b = utf8.AppendRune(b, utf8.RuneError)
				start = i + 1
			}
			i += sz
		default:
			i++
		}
	}
	if b == nil && start == 0 {
		return s
	}
	b = append(b, s[start:]...)
	return string(b)
}

// Raw returns the source text of token i.
func (t *Tokens) Raw(i int) string {
	tok := &t.Toks[i]
	return t.Src[tok.Start:tok.End]
}

// Value returns the decoded value of an Ident, Function (its name),
// AtKeyword (without "@"), Hash (without "#"), String or URL token. For other
// kinds it returns "".
func (t *Tokens) Value(i int) string {
	tok := &t.Toks[i]
	switch tok.Kind {
	case Ident, AtKeyword, Hash, String, URL, Function:
		s := t.valueSrc(tok)
		if tok.Flags&FlagEscaped != 0 {
			return unescape(s, tok.Kind == String)
		}
		return s
	}
	return ""
}

// valueSrc is the undecoded source of a token's value.
func (t *Tokens) valueSrc(tok *Token) string {
	if tok.Kind == Function {
		return t.Src[tok.Start:tok.A]
	}
	return t.Src[tok.A:tok.B]
}

// ValueEquals reports whether the decoded value of token i equals s under ASCII
// case folding, without allocating when the token has no escapes.
func (t *Tokens) ValueEquals(i int, s string) bool {
	tok := &t.Toks[i]
	switch tok.Kind {
	case Ident, Function, AtKeyword, Hash, String, URL:
		if tok.Flags&FlagEscaped == 0 {
			return asciiEqualFold(t.valueSrc(tok), s)
		}
		return asciiEqualFold(t.Value(i), s)
	}
	return false
}

// Unit returns the decoded unit of a Dimension token, and "%" for a Percentage.
func (t *Tokens) Unit(i int) string {
	tok := &t.Toks[i]
	switch tok.Kind {
	case Dimension:
		s := t.Src[tok.A:tok.End]
		if tok.Flags&FlagEscaped != 0 {
			return unescape(s, false)
		}
		return s
	case Percentage:
		return "%"
	}
	return ""
}

// Repr returns the source text of the numeric part of a Number, Percentage or
// Dimension token (sign, digits, fraction and exponent as written).
func (t *Tokens) Repr(i int) string {
	tok := &t.Toks[i]
	switch tok.Kind {
	case Number:
		return t.Src[tok.Start:tok.End]
	case Percentage:
		return t.Src[tok.Start : tok.End-1]
	case Dimension:
		return t.Src[tok.Start:tok.A]
	}
	return ""
}

// Number returns the numeric value of a Number, Percentage or Dimension token
// (the percentage's value is not divided by 100). Values beyond the float64
// range are infinite.
func (t *Tokens) Number(i int) float64 {
	r := t.Repr(i)
	if r == "" {
		return 0
	}
	return parseNumber(r, t.Toks[i].Flags&FlagInteger != 0)
}

// DelimRune returns the code point of a Delim token, or -1 for other kinds.
func (t *Tokens) DelimRune(i int) rune {
	tok := &t.Toks[i]
	if tok.Kind != Delim {
		return -1
	}
	r, _ := utf8.DecodeRuneInString(t.Src[tok.Start:tok.End])
	return r
}

// IsDelim reports whether token i is the single-character delimiter c.
func (t *Tokens) IsDelim(i int, c byte) bool {
	tok := &t.Toks[i]
	return tok.Kind == Delim && t.Src[tok.Start] == c
}

// IsInteger reports whether token i is a Number, Percentage or Dimension whose
// numeric part is written as an integer. (The standard gives percentages no
// type flag; the written form is kept for callers that want it.)
func (t *Tokens) IsInteger(i int) bool {
	tok := &t.Toks[i]
	return (tok.Kind == Number || tok.Kind == Percentage || tok.Kind == Dimension) && tok.Flags&FlagInteger != 0
}

// Len returns the number of tokens.
func (t *Tokens) Len() int { return len(t.Toks) }

// Kind returns the kind of token i, or EOF when i is out of range.
func (t *Tokens) Kind(i int) Kind {
	if i < 0 || i >= len(t.Toks) {
		return EOF
	}
	return t.Toks[i].Kind
}

// Next returns the index just past the component value that starts at i: i+1
// for a preserved token, the index past the closing token for a block or
// function, and the token count for one that is not closed.
func (t *Tokens) Next(i int) int {
	tok := &t.Toks[i]
	if tok.Kind.Opens() {
		return int(tok.B)
	}
	return i + 1
}

// Inner returns the index range [lo, hi) of the component values inside the
// block or function at i. It is empty for other kinds.
func (t *Tokens) Inner(i int) (lo, hi int) {
	tok := &t.Toks[i]
	if !tok.Kind.Opens() {
		return i + 1, i + 1
	}
	hi = int(tok.B)
	if tok.Flags&FlagClosed != 0 {
		hi--
	}
	return i + 1, hi
}

// Closed reports whether the block or function at i has its closing token.
func (t *Tokens) Closed(i int) bool { return t.Toks[i].Flags&FlagClosed != 0 }

// Span returns the source span of the component value that starts at i, whole
// blocks included.
func (t *Tokens) Span(i int) Span {
	end := t.Next(i)
	if end <= i {
		end = i + 1
	}
	if end > len(t.Toks) {
		end = len(t.Toks)
	}
	return Span{int(t.Toks[i].Start), int(t.Toks[end-1].End)}
}

// SpanOf returns the source span from token lo to token hi-1, or an empty span
// at the start of token lo (or the end of the source) when the range is empty.
func (t *Tokens) SpanOf(lo, hi int) Span {
	if hi <= lo {
		if lo < len(t.Toks) {
			return Span{int(t.Toks[lo].Start), int(t.Toks[lo].Start)}
		}
		return Span{len(t.Src), len(t.Src)}
	}
	return Span{int(t.Toks[lo].Start), int(t.Toks[hi-1].End)}
}

// Text returns the source text of tokens [lo, hi).
func (t *Tokens) Text(lo, hi int) string {
	s := t.SpanOf(lo, hi)
	return t.Src[s.Start:s.End]
}

// SkipWS returns the first index in [i, hi) that is not a whitespace token, or hi.
func (t *Tokens) SkipWS(i, hi int) int {
	for i < hi && t.Toks[i].Kind == Whitespace {
		i++
	}
	return i
}

// TrimWS narrows [lo, hi) past whitespace tokens at both ends.
func (t *Tokens) TrimWS(lo, hi int) (int, int) {
	for lo < hi && t.Toks[lo].Kind == Whitespace {
		lo++
	}
	for hi > lo && t.Toks[hi-1].Kind == Whitespace {
		hi--
	}
	return lo, hi
}

// SplitComma splits [lo, hi) at top-level comma tokens and calls yield with the
// index range of each part (commas excluded), as "parse a comma-separated list
// of component values" does: no parts for empty input, and no empty part after
// a final comma.
func (t *Tokens) SplitComma(lo, hi int, yield func(lo, hi int) bool) {
	for start := lo; start < hi; {
		i := start
		for i < hi && t.Toks[i].Kind != Comma {
			i = t.Next(i)
		}
		if !yield(start, i) {
			return
		}
		start = i + 1
	}
}
