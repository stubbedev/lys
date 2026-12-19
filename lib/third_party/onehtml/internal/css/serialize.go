package css

import "unicode/utf8"

const hexDigits = "0123456789abcdef"

func appendCodePointEscape(dst []byte, r rune) []byte {
	dst = append(dst, '\\')
	var buf [8]byte
	i := len(buf)
	for v := uint32(r); ; v >>= 4 {
		i--
		buf[i] = hexDigits[v&15]
		if v < 16 {
			break
		}
	}
	dst = append(dst, buf[i:]...)
	return append(dst, ' ')
}

func isNameRune(r rune) bool {
	return r >= utf8.RuneSelf && nonASCIIIdent(r) || r == '-' || r == '_' ||
		'0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}

// appendName writes s as the characters of an identifier. With ident set, the
// start rules of CSSOM "serialize an identifier" apply (leading digit, leading
// hyphen).
func appendName(dst []byte, s string, ident bool) []byte {
	first := true
	for i, r := range s {
		switch {
		case r == 0:
			dst = utf8.AppendRune(dst, utf8.RuneError)
		case r <= 0x1F || r >= 0x7F && r <= 0x9F:
			// Controls, C1 included, are never written raw: they are not
			// name code points and read badly as an escaped literal.
			dst = appendCodePointEscape(dst, r)
		case ident && first && '0' <= r && r <= '9':
			dst = appendCodePointEscape(dst, r)
		case ident && !first && i == 1 && s[0] == '-' && '0' <= r && r <= '9':
			dst = appendCodePointEscape(dst, r)
		case ident && first && r == '-' && len(s) == 1:
			dst = append(dst, '\\', '-')
		case isNameRune(r):
			dst = utf8.AppendRune(dst, r)
		default:
			dst = append(dst, '\\')
			dst = utf8.AppendRune(dst, r)
		}
		first = false
	}
	return dst
}

// AppendIdent appends s serialized as a CSS identifier (CSSOM "serialize an
// identifier").
func AppendIdent(dst []byte, s string) []byte { return appendName(dst, s, true) }

// SerializeIdent returns s serialized as a CSS identifier.
func SerializeIdent(s string) string { return string(AppendIdent(nil, s)) }

// AppendString appends s serialized as a double-quoted CSS string (CSSOM
// "serialize a string").
func AppendString(dst []byte, s string) []byte {
	dst = append(dst, '"')
	for _, r := range s {
		switch {
		case r == 0:
			dst = utf8.AppendRune(dst, utf8.RuneError)
		case r <= 0x1F || r == 0x7F:
			dst = appendCodePointEscape(dst, r)
		case r == '"' || r == '\\':
			dst = append(dst, '\\', byte(r))
		default:
			dst = utf8.AppendRune(dst, r)
		}
	}
	return append(dst, '"')
}

// SerializeString returns s serialized as a double-quoted CSS string.
func SerializeString(s string) string { return string(AppendString(nil, s)) }

// Row and column indexes of the serialization table (CSS Syntax 9).
const (
	rowIdent = iota
	rowAtKeyword
	rowHash
	rowDimension
	rowHashDelim
	rowMinus
	rowNumber
	rowAt
	rowDot
	rowPlus
	rowSlash
	rowNone = -1
)

const (
	colIdent = iota
	colFunction
	colURL
	colBadURL
	colMinus
	colNumber
	colPercentage
	colDimension
	colCDC
	colLParen
	colStar
	colPercentDelim
	colNone = -1
)

// needsComment[row] is a bit set of the columns a comment must separate.
var needsComment = func() (t [11]uint16) {
	set := func(row int, cols ...int) {
		for _, c := range cols {
			t[row] |= 1 << c
		}
	}
	for _, r := range []int{rowAtKeyword, rowHash, rowDimension, rowHashDelim, rowMinus} {
		set(r, colIdent, colFunction, colURL, colBadURL, colMinus, colNumber, colPercentage, colDimension, colCDC)
	}
	set(rowIdent, colIdent, colFunction, colURL, colBadURL, colMinus, colNumber, colPercentage, colDimension, colCDC, colLParen)
	set(rowNumber, colIdent, colFunction, colURL, colBadURL, colNumber, colPercentage, colDimension, colCDC, colPercentDelim)
	set(rowAt, colIdent, colFunction, colURL, colBadURL, colMinus, colCDC)
	set(rowDot, colNumber, colPercentage, colDimension)
	set(rowPlus, colNumber, colPercentage, colDimension)
	set(rowSlash, colStar)
	return
}()

func (t *Tokens) serRow(i int) int {
	tok := &t.Toks[i]
	switch tok.Kind {
	case Ident:
		return rowIdent
	case AtKeyword:
		return rowAtKeyword
	case Hash:
		return rowHash
	case Dimension:
		return rowDimension
	case Number:
		return rowNumber
	case Delim:
		switch t.Src[tok.Start] {
		case '#':
			return rowHashDelim
		case '-':
			return rowMinus
		case '@':
			return rowAt
		case '.':
			return rowDot
		case '+':
			return rowPlus
		case '/':
			return rowSlash
		}
	}
	return rowNone
}

func (t *Tokens) serCol(i int) int {
	tok := &t.Toks[i]
	switch tok.Kind {
	case Ident:
		return colIdent
	case Function:
		return colFunction
	case URL:
		return colURL
	case BadURL:
		return colBadURL
	case Number:
		return colNumber
	case Percentage:
		return colPercentage
	case Dimension:
		return colDimension
	case CDC:
		return colCDC
	case LParen:
		return colLParen
	case Delim:
		switch t.Src[tok.Start] {
		case '-':
			return colMinus
		case '*':
			return colStar
		case '%':
			return colPercentDelim
		}
	}
	return colNone
}

// unitNeedsEscape reports whether a dimension unit would read as a number's
// exponent ("e3", "E-3").
func unitNeedsEscape(u string) bool {
	if len(u) < 2 || u[0] != 'e' && u[0] != 'E' {
		return false
	}
	if u[1] >= '0' && u[1] <= '9' {
		return true
	}
	return u[1] == '-' && len(u) > 2 && u[2] >= '0' && u[2] <= '9'
}

// AppendTokens appends the serialization of the tokens [lo,hi) (CSS Syntax 9):
// every token in canonical form, a single space for each run of whitespace
// tokens (a comment between two of them leaves two) and no comments, except an empty comment where two adjacent tokens would
// otherwise read as one. Blocks and functions left open are closed. The result
// tokenizes to the same tokens, and serializing those again gives the same
// bytes.
func (t *Tokens) AppendTokens(dst []byte, lo, hi int) []byte {
	type open struct {
		hi     int
		closer byte
	}
	var stack []open
	prevRow := rowNone
	lastSpace := false // the last token written was whitespace
	closeAt := func(i int) {
		for len(stack) > 0 && stack[len(stack)-1].hi <= i {
			lastSpace = false
			dst = append(dst, stack[len(stack)-1].closer)
			stack = stack[:len(stack)-1]
			prevRow = rowNone
		}
	}
	for i := lo; i < hi; i++ {
		closeAt(i)
		tok := &t.Toks[i]
		if prevRow != rowNone {
			if col := t.serCol(i); col != colNone && needsComment[prevRow]&(1<<col) != 0 {
				dst = append(dst, '/', '*', '*', '/')
			}
		}
		prevRow = t.serRow(i)
		switch tok.Kind {
		case Whitespace:
			// Two whitespace tokens in a row only come from a comment between
			// them, which is not written, so they would read back as one.
			if !lastSpace {
				dst = append(dst, ' ')
			}
			lastSpace = true
			continue
		case Ident:
			dst = AppendIdent(dst, t.Value(i))
		case Function:
			dst = AppendIdent(dst, t.Value(i))
			dst = append(dst, '(')
		case AtKeyword:
			dst = append(dst, '@')
			dst = AppendIdent(dst, t.Value(i))
		case Hash:
			dst = append(dst, '#')
			dst = appendName(dst, t.Value(i), tok.Flags&FlagID != 0)
		case String:
			dst = AppendString(dst, t.Value(i))
		case URL:
			dst = append(dst, "url("...)
			dst = AppendString(dst, t.Value(i))
			dst = append(dst, ')')
		case Number:
			dst = append(dst, t.Repr(i)...)
		case Percentage:
			dst = append(dst, t.Repr(i)...)
			dst = append(dst, '%')
		case Dimension:
			dst = append(dst, t.Repr(i)...)
			u := t.Unit(i)
			if unitNeedsEscape(u) {
				dst = appendCodePointEscape(dst, rune(u[0]))
				dst = appendName(dst, u[1:], false)
			} else {
				dst = AppendIdent(dst, u)
			}
		case Delim:
			if t.Src[tok.Start] == '\\' {
				dst = append(dst, '\\', '\n')
			} else {
				dst = append(dst, t.Raw(i)...)
			}
		case UnicodeRange:
			dst = append(dst, "U+"...)
			dst = append(dst, upperHex(tok.A)...)
			if tok.B != tok.A {
				dst = append(dst, '-')
				dst = append(dst, upperHex(tok.B)...)
			}
		default:
			// Punctuation, CDO and CDC are their own text; bad strings, bad
			// urls and stray closers cannot be written back in another form.
			dst = append(dst, t.Raw(i)...)
		}
		lastSpace = false
		if tok.Kind.Opens() && tok.Flags&FlagClosed == 0 {
			var c byte
			switch tok.Kind {
			case LBrace:
				c = '}'
			case LBracket:
				c = ']'
			default:
				c = ')'
			}
			stack = append(stack, open{hi: int(tok.B), closer: c})
		}
	}
	closeAt(hi + 1)
	return dst
}

func upperHex(v int32) []byte {
	var buf [8]byte
	i := len(buf)
	for u := uint32(v); ; u >>= 4 {
		i--
		buf[i] = "0123456789ABCDEF"[u&15]
		if u < 16 {
			break
		}
	}
	return buf[i:]
}

// SerializeTokens is AppendTokens as a string.
func (t *Tokens) SerializeTokens(lo, hi int) string { return string(t.AppendTokens(nil, lo, hi)) }

// SerializeANB serializes an An+B value (CSS Syntax 9.1).
func SerializeANB(a, b int) string {
	if a == 0 {
		return itoa(b)
	}
	var s string
	switch a {
	case 1:
		s = "n"
	case -1:
		s = "-n"
	default:
		s = itoa(a) + "n"
	}
	switch {
	case b > 0:
		s += "+" + itoa(b)
	case b < 0:
		s += itoa(b)
	}
	return s
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [24]byte
	i := len(buf)
	neg := v < 0
	u := uint64(v)
	if neg {
		u = -u
	}
	for ; u > 0; u /= 10 {
		i--
		buf[i] = byte('0' + u%10)
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
