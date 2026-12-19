package css

import (
	"fmt"
	"strconv"
	"unicode/utf8"
)

// Default limits. They are checked before the work they guard.
const (
	// DefaultMaxInput is the largest stylesheet, in bytes, that is tokenized.
	DefaultMaxInput = 16 << 20
	// DefaultMaxDepth is the deepest block and function nesting that is paired
	// and parsed; blocks beyond it stay unparsed raw text.
	DefaultMaxDepth = 256
)

// Options bounds the work done on hostile input. The zero value, or a nil
// pointer, selects the defaults.
type Options struct {
	// MaxInput is the largest accepted input in bytes. Larger input is a
	// *LimitError. Values above math.MaxInt32 are lowered to it.
	MaxInput int
	// MaxDepth is the deepest nesting of blocks and functions that is paired
	// and parsed. Deeper input is not an error: the opener that crosses the
	// limit, and everything after it, stay unpaired, which reads as blocks that
	// run to the end of the input, and Tokens.NestingLimit is set.
	MaxDepth int
	// MaxTokens is the most tokens accepted; zero means no limit beyond the
	// input size. More tokens is a *LimitError.
	MaxTokens int
}

func (o *Options) maxInput() int {
	m := DefaultMaxInput
	if o != nil && o.MaxInput > 0 {
		m = o.MaxInput
	}
	if m > 1<<31-1 {
		m = 1<<31 - 1
	}
	return m
}

func (o *Options) maxDepth() int {
	if o != nil && o.MaxDepth > 0 {
		return o.MaxDepth
	}
	return DefaultMaxDepth
}

// LimitError reports input that exceeds a configured limit.
type LimitError struct {
	What  string // which limit: "input size"
	Limit int
}

// Error implements error.
func (e *LimitError) Error() string {
	return fmt.Sprintf("css: %s exceeds the limit of %d", e.What, e.Limit)
}

// Tokens is a tokenized source with its brackets paired. Parsing entry points
// work on index ranges of Toks.
type Tokens struct {
	// Src is the source text the offsets of Toks refer to.
	Src string
	// Toks are the tokens in source order. Whitespace is kept; comments are not tokens.
	Toks []Token
	// NestingLimit is set when nesting crossed Options.MaxDepth.
	NestingLimit bool
}

// character classes for ASCII bytes
const (
	cWS = 1 << iota
	cDigit
	cHex
	cIdentStart // letters and underscore
	cIdent      // identStart, digits and hyphen
)

var cls = func() (t [256]uint8) {
	for _, c := range []byte(" \t\n\r\f") {
		t[c] |= cWS
	}
	for c := '0'; c <= '9'; c++ {
		t[c] |= cDigit | cHex | cIdent
	}
	for c := 'a'; c <= 'f'; c++ {
		t[c] |= cHex
		t[c-32] |= cHex
	}
	for c := 'a'; c <= 'z'; c++ {
		t[c] |= cIdentStart | cIdent
		t[c-32] |= cIdentStart | cIdent
	}
	t['_'] |= cIdentStart | cIdent
	t['-'] |= cIdent
	return
}()

func isNL(c byte) bool { return c == '\n' || c == '\r' || c == '\f' }

// nonASCIIIdent reports the "non-ASCII ident code point" set of CSS Syntax 4.2.
// U+FFFD is in the set, which is what makes NUL, lone surrogates and invalid
// UTF-8 (all read as U+FFFD, section 3.3) ident code points.
func nonASCIIIdent(r rune) bool {
	switch {
	case r == 0xB7, r >= 0xC0 && r <= 0xD6, r >= 0xD8 && r <= 0xF6,
		r >= 0xF8 && r <= 0x37D, r >= 0x37F && r <= 0x1FFF,
		r == 0x200C, r == 0x200D, r == 0x203F, r == 0x2040,
		r >= 0x2070 && r <= 0x218F, r >= 0x2C00 && r <= 0x2FEF,
		r >= 0x3001 && r <= 0xD7FF, r >= 0xF900 && r <= 0xFDCF,
		r >= 0xFDF0 && r <= 0xFFFD, r >= 0x10000:
		return true
	}
	return false
}

// IsNonASCIIIdent reports whether r is a non-ASCII ident code point.
func IsNonASCIIIdent(r rune) bool { return nonASCIIIdent(r) }

type tokenizer struct {
	src       string
	pos       int
	end       int
	urAllowed bool
}

// Tokenize splits src into tokens and pairs the brackets. It fails only when
// src is larger than the input limit; malformed CSS is tokenized as the
// specification says, never rejected.
func Tokenize(src string, o *Options) (*Tokens, error) {
	if max := o.maxInput(); len(src) > max {
		return nil, &LimitError{What: "input size", Limit: max}
	}
	z := tokenizer{src: src, end: len(src)}
	t := &Tokens{Src: src, Toks: make([]Token, 0, len(src)/3+4)}
	for {
		tok := z.next()
		if tok.Kind == EOF {
			break
		}
		if o != nil && o.MaxTokens > 0 && len(t.Toks) >= o.MaxTokens {
			return nil, &LimitError{What: "token count", Limit: o.MaxTokens}
		}
		t.Toks = append(t.Toks, tok)
	}
	t.pair(o.maxDepth())
	return t, nil
}

// tokenizeRange tokenizes src[from:to] with unicode ranges allowed (the value
// of a unicode-range descriptor), keeping offsets relative to the whole source.
func tokenizeRange(src string, from, to int, urAllowed bool) []Token {
	z := tokenizer{src: src[:to], pos: from, end: to, urAllowed: urAllowed}
	var out []Token
	for {
		tok := z.next()
		if tok.Kind == EOF {
			return out
		}
		out = append(out, tok)
	}
}

// pair links every opening token to the end of its block with an explicit
// stack. A closing token closes the innermost open block only when it is that
// block's ending token; otherwise it is an ordinary (error) token.
func (t *Tokens) pair(maxDepth int) {
	n := int32(len(t.Toks))
	var stack []int32
	for i := int32(0); i < n; i++ {
		tok := &t.Toks[i]
		switch tok.Kind {
		case Function, LParen, LBracket, LBrace:
			if len(stack) >= maxDepth {
				// Too deep: stop pairing here. Everything still open, this
				// opener, and every later opener run to the end.
				t.NestingLimit = true
				for _, o := range stack {
					t.Toks[o].B = n
				}
				for j := i; j < n; j++ {
					if t.Toks[j].Kind.Opens() {
						t.Toks[j].B = n
					}
				}
				return
			}
			stack = append(stack, i)
		case RParen, RBracket, RBrace:
			if len(stack) == 0 {
				continue
			}
			o := stack[len(stack)-1]
			ok := t.Toks[o].Kind == LBrace && tok.Kind == RBrace ||
				t.Toks[o].Kind == LBracket && tok.Kind == RBracket ||
				(t.Toks[o].Kind == LParen || t.Toks[o].Kind == Function) && tok.Kind == RParen
			if ok {
				stack = stack[:len(stack)-1]
				t.Toks[o].B = i + 1
				t.Toks[o].Flags |= FlagClosed
			}
		}
	}
	for _, o := range stack {
		t.Toks[o].B = n
	}
}

func (z *tokenizer) skipComments() {
	src, i, n := z.src, z.pos, z.end
	for i+1 < n && src[i] == '/' && src[i+1] == '*' {
		j := i + 2
		for {
			if j+1 >= n {
				j = n
				break
			}
			if src[j] == '*' && src[j+1] == '/' {
				j += 2
				break
			}
			j++
		}
		i = j
	}
	z.pos = i
}

func (z *tokenizer) wsWidth(i int) int {
	if i >= z.end {
		return 0
	}
	c := z.src[i]
	if cls[c]&cWS == 0 {
		return 0
	}
	if c == '\r' && i+1 < z.end && z.src[i+1] == '\n' {
		return 2
	}
	return 1
}

func (z *tokenizer) validEscape(i int) bool {
	return i < z.end && z.src[i] == '\\' && (i+1 >= z.end || !isNL(z.src[i+1]))
}

// identStartAt reports whether the code point at i is an ident-start code point.
func (z *tokenizer) identStartAt(i int) bool {
	if i >= z.end {
		return false
	}
	c := z.src[i]
	if c < utf8.RuneSelf {
		return cls[c]&cIdentStart != 0 || c == 0
	}
	r, _ := utf8.DecodeRuneInString(z.src[i:z.end])
	return nonASCIIIdent(r)
}

// startsIdent is "check if three code points would start an ident sequence".
func (z *tokenizer) startsIdent(i int) bool {
	if i >= z.end {
		return false
	}
	switch c := z.src[i]; {
	case c == '-':
		if i+1 >= z.end {
			return false
		}
		return z.src[i+1] == '-' || z.identStartAt(i+1) || z.validEscape(i+1)
	case c == '\\':
		return z.validEscape(i)
	default:
		return z.identStartAt(i)
	}
}

// startsNumber is "check if three code points would start a number".
func (z *tokenizer) startsNumber(i int) bool {
	if i >= z.end {
		return false
	}
	src, n := z.src, z.end
	switch c := src[i]; {
	case c == '+' || c == '-':
		if i+1 < n && cls[src[i+1]]&cDigit != 0 {
			return true
		}
		return i+2 < n && src[i+1] == '.' && cls[src[i+2]]&cDigit != 0
	case c == '.':
		return i+1 < n && cls[src[i+1]]&cDigit != 0
	default:
		return cls[c]&cDigit != 0
	}
}

// skipEscape returns the index after the escape that starts at the backslash at i.
func (z *tokenizer) skipEscape(i int) int {
	src, n := z.src, z.end
	i++
	if i >= n {
		return i
	}
	if cls[src[i]]&cHex != 0 {
		for k := 0; k < 6 && i < n && cls[src[i]]&cHex != 0; k++ {
			i++
		}
		return i + z.wsWidth(i)
	}
	if src[i] < utf8.RuneSelf {
		return i + 1
	}
	_, sz := utf8.DecodeRuneInString(src[i:n])
	return i + sz
}

// consumeIdent consumes an ident sequence at i and reports whether its value
// differs from its source (escapes, NUL or invalid UTF-8).
func (z *tokenizer) consumeIdent(i int) (end int, esc bool) {
	src, n := z.src, z.end
	for i < n {
		c := src[i]
		switch {
		case c < utf8.RuneSelf:
			if cls[c]&cIdent != 0 {
				i++
				continue
			}
			if c == 0 {
				esc = true
				i++
				continue
			}
			if c == '\\' && z.validEscape(i) {
				esc = true
				i = z.skipEscape(i)
				continue
			}
			return i, esc
		default:
			r, sz := utf8.DecodeRuneInString(src[i:n])
			if !nonASCIIIdent(r) {
				return i, esc
			}
			if r == utf8.RuneError && sz == 1 {
				esc = true
			}
			i += sz
		}
	}
	return i, esc
}

// consumeNumber consumes a number at i (which startsNumber confirmed).
func (z *tokenizer) consumeNumber(i int) (end int, integer bool) {
	src, n := z.src, z.end
	integer = true
	if src[i] == '+' || src[i] == '-' {
		i++
	}
	for i < n && cls[src[i]]&cDigit != 0 {
		i++
	}
	if i+1 < n && src[i] == '.' && cls[src[i+1]]&cDigit != 0 {
		i += 2
		for i < n && cls[src[i]]&cDigit != 0 {
			i++
		}
		integer = false
	}
	if i < n && (src[i] == 'e' || src[i] == 'E') {
		j := i + 1
		if j < n && (src[j] == '+' || src[j] == '-') {
			j++
		}
		if j < n && cls[src[j]]&cDigit != 0 {
			for j < n && cls[src[j]]&cDigit != 0 {
				j++
			}
			i = j
			integer = false
		}
	}
	return i, integer
}

func parseNumber(s string, integer bool) float64 {
	if integer && len(s) <= 15 {
		i, neg := 0, false
		if s[0] == '+' || s[0] == '-' {
			neg = s[0] == '-'
			i = 1
		}
		var v int64
		for ; i < len(s); i++ {
			v = v*10 + int64(s[i]-'0')
		}
		if neg {
			v = -v
		}
		return float64(v)
	}
	f, _ := strconv.ParseFloat(s, 64) // out of range yields ±Inf, kept as is
	return f
}

func hexVal(c byte) uint32 {
	switch {
	case c >= '0' && c <= '9':
		return uint32(c - '0')
	case c >= 'a' && c <= 'f':
		return uint32(c-'a') + 10
	default:
		return uint32(c-'A') + 10
	}
}

func (z *tokenizer) next() Token {
	z.skipComments()
	src, i, n := z.src, z.pos, z.end
	if i >= n {
		z.pos = n
		return Token{Start: int32(n), End: int32(n), Kind: EOF}
	}
	c := src[i]
	tok := Token{Start: int32(i)}
	set := func(k Kind, end int) Token {
		tok.Kind = k
		tok.End = int32(end)
		z.pos = end
		return tok
	}
	switch {
	case cls[c]&cWS != 0:
		j := i + 1
		for j < n && cls[src[j]]&cWS != 0 {
			j++
		}
		return set(Whitespace, j)
	case c == '"' || c == '\'':
		return z.consumeString(tok, i)
	case c == '#':
		if i+1 < n {
			ok := z.validEscape(i + 1)
			if !ok {
				if d := src[i+1]; d < utf8.RuneSelf {
					ok = cls[d]&cIdent != 0 || d == 0
				} else {
					r, _ := utf8.DecodeRuneInString(src[i+1 : n])
					ok = nonASCIIIdent(r)
				}
			}
			if ok {
				if z.startsIdent(i + 1) {
					tok.Flags |= FlagID
				}
				end, esc := z.consumeIdent(i + 1)
				if esc {
					tok.Flags |= FlagEscaped
				}
				tok.A, tok.B = int32(i+1), int32(end)
				return set(Hash, end)
			}
		}
		return set(Delim, i+1)
	case c == '(':
		return set(LParen, i+1)
	case c == ')':
		return set(RParen, i+1)
	case c == ',':
		return set(Comma, i+1)
	case c == ':':
		return set(Colon, i+1)
	case c == ';':
		return set(Semicolon, i+1)
	case c == '[':
		return set(LBracket, i+1)
	case c == ']':
		return set(RBracket, i+1)
	case c == '{':
		return set(LBrace, i+1)
	case c == '}':
		return set(RBrace, i+1)
	case c == '+' || c == '.':
		if z.startsNumber(i) {
			return z.consumeNumeric(tok, i)
		}
		return set(Delim, i+1)
	case c == '-':
		if z.startsNumber(i) {
			return z.consumeNumeric(tok, i)
		}
		if i+2 < n && src[i+1] == '-' && src[i+2] == '>' {
			return set(CDC, i+3)
		}
		if z.startsIdent(i) {
			return z.consumeIdentLike(tok, i)
		}
		return set(Delim, i+1)
	case c == '<':
		if i+3 < n && src[i+1] == '!' && src[i+2] == '-' && src[i+3] == '-' {
			return set(CDO, i+4)
		}
		return set(Delim, i+1)
	case c == '@':
		if z.startsIdent(i + 1) {
			end, esc := z.consumeIdent(i + 1)
			if esc {
				tok.Flags |= FlagEscaped
			}
			tok.A, tok.B = int32(i+1), int32(end)
			return set(AtKeyword, end)
		}
		return set(Delim, i+1)
	case c == '\\':
		if z.validEscape(i) {
			return z.consumeIdentLike(tok, i)
		}
		return set(Delim, i+1)
	case cls[c]&cDigit != 0:
		return z.consumeNumeric(tok, i)
	case c == 'u' || c == 'U':
		if z.urAllowed && i+2 < n && src[i+1] == '+' && (src[i+2] == '?' || cls[src[i+2]]&cHex != 0) {
			return z.consumeUnicodeRange(tok, i)
		}
		return z.consumeIdentLike(tok, i)
	case c < utf8.RuneSelf:
		if cls[c]&cIdentStart != 0 || c == 0 {
			return z.consumeIdentLike(tok, i)
		}
		return set(Delim, i+1)
	default:
		r, sz := utf8.DecodeRuneInString(src[i:n])
		if nonASCIIIdent(r) {
			return z.consumeIdentLike(tok, i)
		}
		return set(Delim, i+sz)
	}
}

func (z *tokenizer) consumeNumeric(tok Token, i int) Token {
	src, n := z.src, z.end
	end, integer := z.consumeNumber(i)
	if integer {
		tok.Flags |= FlagInteger
	}
	switch {
	case z.startsIdent(end):
		uend, esc := z.consumeIdent(end)
		if esc {
			tok.Flags |= FlagEscaped
		}
		tok.Kind, tok.A, tok.B = Dimension, int32(end), int32(uend)
		end = uend
	case end < n && src[end] == '%':
		tok.Kind = Percentage
		end++
	default:
		tok.Kind = Number
	}
	tok.End = int32(end)
	z.pos = end
	return tok
}

func (z *tokenizer) consumeIdentLike(tok Token, i int) Token {
	src, n := z.src, z.end
	end, esc := z.consumeIdent(i)
	if esc {
		tok.Flags |= FlagEscaped
	}
	tok.A, tok.B = int32(i), int32(end)
	if end < n && src[end] == '(' {
		tok.A = int32(end) // a function's name ends here; B is taken by block pairing
		isURL := false
		if end-i == 3 && !esc {
			isURL = (src[i]|0x20) == 'u' && (src[i+1]|0x20) == 'r' && (src[i+2]|0x20) == 'l'
		} else if esc {
			isURL = asciiEqualFold(unescape(src[i:end], false), "url")
		}
		if !isURL {
			tok.Kind = Function
			tok.End = int32(end + 1)
			z.pos = end + 1
			return tok
		}
		// "url(" followed by a quote is an ordinary function; whitespace
		// before the quote is left for a whitespace token (4.3.4).
		k := end + 1
		for {
			w1 := z.wsWidth(k)
			if w1 == 0 || z.wsWidth(k+w1) == 0 {
				break
			}
			k += w1
		}
		q := k
		if w := z.wsWidth(k); w > 0 {
			q = k + w
		}
		if q < n && (src[q] == '"' || src[q] == '\'') {
			tok.Kind = Function
			tok.End = int32(k)
			z.pos = k
			return tok
		}
		return z.consumeURL(tok, k)
	}
	tok.Kind = Ident
	tok.End = int32(end)
	z.pos = end
	return tok
}

func (z *tokenizer) consumeString(tok Token, i int) Token {
	src, n := z.src, z.end
	q := src[i]
	tok.A = int32(i + 1)
	j := i + 1
	for {
		if j >= n {
			tok.Kind, tok.Flags = String, tok.Flags|FlagEOF
			tok.B, tok.End = int32(n), int32(n)
			z.pos = n
			return tok
		}
		c := src[j]
		switch {
		case c == q:
			tok.Kind = String
			tok.B, tok.End = int32(j), int32(j+1)
			z.pos = j + 1
			return tok
		case isNL(c):
			tok.Kind = BadString
			tok.B, tok.End = int32(j), int32(j)
			z.pos = j
			return tok
		case c == '\\':
			tok.Flags |= FlagEscaped
			switch {
			case j+1 >= n:
				j++
			case isNL(src[j+1]):
				if src[j+1] == '\r' && j+2 < n && src[j+2] == '\n' {
					j++
				}
				j += 2
			default:
				j = z.skipEscape(j)
			}
		case c == 0:
			tok.Flags |= FlagEscaped
			j++
		case c >= utf8.RuneSelf:
			r, sz := utf8.DecodeRuneInString(src[j:n])
			if r == utf8.RuneError && sz == 1 {
				tok.Flags |= FlagEscaped
			}
			j += sz
		default:
			j++
		}
	}
}

func nonPrintable(c byte) bool {
	return c >= 1 && c <= 8 || c == 0xB || c >= 0xE && c <= 0x1F || c == 0x7F
}

// consumeURL consumes an unquoted url token; k is just past "url(" and any
// extra whitespace the caller already passed.
func (z *tokenizer) consumeURL(tok Token, k int) Token {
	src, n := z.src, z.end
	for w := z.wsWidth(k); w > 0; w = z.wsWidth(k) {
		k += w
	}
	tok.A = int32(k)
	j := k
	finish := func(contentEnd, end int, eof bool) Token {
		tok.Kind = URL
		if eof {
			tok.Flags |= FlagEOF
		}
		tok.B, tok.End = int32(contentEnd), int32(end)
		z.pos = end
		return tok
	}
	bad := func(j int) Token {
		// "Consume the remnants of a bad url."
		for j < n {
			c := src[j]
			switch {
			case c == ')':
				j++
				tok.Kind, tok.End, tok.Flags = BadURL, int32(j), 0
				z.pos = j
				return tok
			case c == '\\' && z.validEscape(j):
				j = z.skipEscape(j)
			default:
				j++
			}
		}
		tok.Kind, tok.End, tok.Flags = BadURL, int32(n), 0
		z.pos = n
		return tok
	}
	for {
		if j >= n {
			return finish(n, n, true)
		}
		c := src[j]
		switch {
		case c == ')':
			return finish(j, j+1, false)
		case cls[c]&cWS != 0:
			e := j
			for w := z.wsWidth(j); w > 0; w = z.wsWidth(j) {
				j += w
			}
			if j >= n {
				return finish(e, n, true)
			}
			if src[j] == ')' {
				return finish(e, j+1, false)
			}
			return bad(j)
		case c == '"' || c == '\'' || c == '(' || nonPrintable(c):
			return bad(j + 1)
		case c == '\\':
			if !z.validEscape(j) {
				return bad(j + 1)
			}
			tok.Flags |= FlagEscaped
			j = z.skipEscape(j)
		case c == 0:
			tok.Flags |= FlagEscaped
			j++
		case c >= utf8.RuneSelf:
			r, sz := utf8.DecodeRuneInString(src[j:n])
			if r == utf8.RuneError && sz == 1 {
				tok.Flags |= FlagEscaped
			}
			j += sz
		default:
			j++
		}
	}
}

// consumeUnicodeRange consumes a unicode-range token (4.3.14); i is at the "u".
func (z *tokenizer) consumeUnicodeRange(tok Token, i int) Token {
	src, n := z.src, z.end
	j := i + 2
	var start uint32
	digits := 0
	for digits < 6 && j < n && cls[src[j]]&cHex != 0 {
		start = start<<4 | hexVal(src[j])
		j++
		digits++
	}
	end := start
	q := 0
	for digits+q < 6 && j < n && src[j] == '?' {
		q++
		j++
	}
	if q > 0 {
		start <<= 4 * uint(q)
		end = start | (1<<(4*uint(q)) - 1)
	} else if j+1 < n && src[j] == '-' && cls[src[j+1]]&cHex != 0 {
		j++
		end = 0
		for k := 0; k < 6 && j < n && cls[src[j]]&cHex != 0; k++ {
			end = end<<4 | hexVal(src[j])
			j++
		}
	}
	tok.Kind = UnicodeRange
	tok.A, tok.B = int32(start), int32(end)
	tok.End = int32(j)
	z.pos = j
	return tok
}
