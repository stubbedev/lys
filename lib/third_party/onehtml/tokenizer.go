package onehtml

import (
	"bytes"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/entities"
)

// tokKind is the kind of a token the tokenizer emits.
type tokKind uint8

const (
	tokEOF tokKind = iota
	tokChars
	tokStart
	tokEnd
	tokComment
	tokDoctype
	tokPI
)

// tokAttr is an attribute of a tag token. name and value are views of the
// input or of the tokenizer's scratch buffer and are valid until the next
// token is read.
type tokAttr struct {
	name, value              []byte
	start, end, vstart, vend int
	nend                     int // end of the name; start is its start
	quote                    byte
	hasVal                   bool
	raw                      bool // value is src[vstart:vend]
	dup                      bool // a repeat of an earlier attribute's name; the parser ignores it
}

// token is the tokenizer's reusable output record.
type token struct {
	kind tokKind
	// data holds character data, comment data, or a processing instruction's
	// data. For tokChars with raw set it equals src[start:end].
	data []byte
	raw  bool
	// name holds a tag or doctype name, or a processing instruction's target.
	name        []byte
	attrs       []tokAttr
	selfClosing bool
	// doctype
	hasName, hasPublic, hasSystem bool
	public, system                []byte
	forceQuirks                   bool
	// start and end bound the token in the input; nstart and nend bound the
	// name of a tag or doctype, or the target of a processing instruction,
	// as written.
	start, end   int
	nstart, nend int
}

// tkState is a tokenizer state. The exported initial states of the standard
// are the first six; the rest are internal sub-states of script data.
type tkState uint8

const (
	stData tkState = iota
	stRCDATA
	stRAWTEXT
	stScriptData
	stPLAINTEXT
	stCDATA
	stScriptEscaped
	stScriptEscapedDash
	stScriptEscapedDashDash
	stScriptDouble
	stScriptDoubleDash
	stScriptDoubleDashDash
	stEOF
)

// errSink receives parse errors; the tokenizer and the tree builder share one.
type errSink struct {
	list  []ParseError
	count int
	max   int
}

func (s *errSink) add(code string, off int) { s.addErr(code, off, false) }

func (s *errSink) addErr(code string, off int, tree bool) {
	s.count++
	if s.max < 0 || len(s.list) < s.max {
		s.list = append(s.list, ParseError{Code: code, TextOffset: off, TreeConstruction: tree})
	}
}

type tokenizer struct {
	src        []byte
	pos        int
	state      tkState
	lastStart  []byte
	allowCDATA bool
	errs       *errSink

	tok token
	buf []byte // scratch for tokens whose text differs from the input
	// scratch for doctype strings
	dtName, dtPub, dtSys []byte
	dtNS, dtNE           int
	seen                 map[string]struct{} // duplicate detection for tags with many attributes
	maxAttrs             int
	keepAttrCase         bool // attribute names keep their case (XML documents)
	limit                *LimitError
}

func newTokenizer(src []byte, errs *errSink) *tokenizer {
	t := &tokenizer{src: src, errs: errs}
	return t
}

func (t *tokenizer) err(code string, off int) { t.errs.add(code, off) }

func isWS(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r' }

func isAlpha(c byte) bool { return (c|0x20) >= 'a' && (c|0x20) <= 'z' }

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isAlnum(c byte) bool { return isAlpha(c) || isDigit(c) }

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 32
	}
	return c
}

// --- emission helpers ---

func (t *tokenizer) emitEOF() bool {
	t.tok = token{kind: tokEOF, start: len(t.src), end: len(t.src), attrs: t.tok.attrs[:0]}
	t.state = stEOF
	return true
}

func (t *tokenizer) resetTok(kind tokKind, start int) {
	a := t.tok.attrs[:0]
	t.tok = token{kind: kind, start: start, attrs: a}
}

// emitRaw emits src[s:e] as character data without change.
func (t *tokenizer) emitRaw(s, e int) bool {
	t.resetTok(tokChars, s)
	t.tok.data = t.src[s:e]
	t.tok.raw = true
	t.tok.end = e
	return true
}

// emitBuf emits already-built character data for the input range [s, e).
func (t *tokenizer) emitBuf(b []byte, s, e int) bool {
	t.resetTok(tokChars, s)
	t.tok.data = b
	t.tok.end = e
	return true
}

// emitText emits src[s:e] as character data after the stream preprocessing
// the standard asks for: CR LF and CR become LF; and, when nulls is
// replace, NUL becomes U+FFFD. Otherwise a NUL is passed on with an error.
func (t *tokenizer) emitText(s, e int, replaceNUL bool) bool {
	seg := t.src[s:e]
	if bytes.IndexByte(seg, '\r') < 0 && bytes.IndexByte(seg, 0) < 0 {
		return t.emitRaw(s, e)
	}
	base := len(t.buf)
	for i := s; i < e; i++ {
		c := t.src[i]
		switch c {
		case '\r':
			t.buf = append(t.buf, '\n')
			if i+1 < e && t.src[i+1] == '\n' {
				i++
			}
		case 0:
			t.err("unexpected-null-character", i)
			if replaceNUL {
				t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
			} else {
				t.buf = append(t.buf, 0)
			}
		default:
			t.buf = append(t.buf, c)
		}
	}
	return t.emitBuf(t.buf[base:], s, e)
}

// --- main loop ---

// next reads the next token into t.tok and reports true; at the end of input
// it keeps returning an EOF token.
func (t *tokenizer) next() bool {
	t.buf = t.buf[:0]
	for {
		n := len(t.src)
		switch t.state {
		case stEOF:
			return t.emitEOF()
		case stData:
			if t.pos >= n {
				return t.emitEOF()
			}
			s := t.pos
			i := s
			for i < n {
				c := t.src[i]
				if c == '<' || c == '&' {
					break
				}
				i++
			}
			if i > s {
				// A CR at the end of the run followed by LF cannot split: both are in the run.
				t.pos = i
				return t.emitText(s, i, false)
			}
			if t.src[i] == '&' {
				return t.charRefInText()
			}
			t.pos = i + 1
			if t.tagOpen(i) {
				return true
			}
		case stRCDATA, stRAWTEXT, stScriptData:
			if t.pos >= n {
				return t.emitEOF()
			}
			if t.rawText() {
				return true
			}
		case stPLAINTEXT:
			if t.pos >= n {
				return t.emitEOF()
			}
			s := t.pos
			t.pos = n
			return t.emitText(s, n, true)
		case stCDATA:
			if t.pos >= n {
				t.err("eof-in-cdata", n)
				return t.emitEOF()
			}
			s := t.pos
			if k := bytes.Index(t.src[s:], []byte("]]>")); k >= 0 {
				t.pos = s + k + 3
				t.state = stData
				if k == 0 {
					continue
				}
				return t.emitText(s, s+k, false)
			}
			t.pos = n
			return t.emitText(s, n, false)
		default:
			if t.pos >= n {
				t.err("eof-in-script-html-comment-like-text", n)
				return t.emitEOF()
			}
			if t.scriptEscaped() {
				return true
			}
		}
	}
}

// tagOpen handles the input after "<" at lt. It reports whether it emitted a
// token; if not, the state and position were advanced and the loop goes on.
func (t *tokenizer) tagOpen(lt int) bool {
	n := len(t.src)
	if t.pos >= n {
		t.err("eof-before-tag-name", n)
		t.state = stEOF
		return t.emitRaw(lt, n)
	}
	c := t.src[t.pos]
	switch {
	case c == '!':
		t.pos++
		return t.markupDecl(lt)
	case c == '/':
		t.pos++
		return t.endTagOpen(lt)
	case isAlpha(c):
		return t.tag(lt, false)
	case c == '?':
		t.pos++
		return t.piOpen(lt)
	}
	t.err("invalid-first-character-of-tag-name", t.pos)
	return t.emitRaw(lt, lt+1)
}

func (t *tokenizer) endTagOpen(lt int) bool {
	n := len(t.src)
	if t.pos >= n {
		t.err("eof-before-tag-name", n)
		t.state = stEOF
		return t.emitRaw(lt, n)
	}
	c := t.src[t.pos]
	switch {
	case isAlpha(c):
		return t.tag(lt, true)
	case c == '>':
		t.err("missing-end-tag-name", t.pos)
		t.pos++
		return false
	}
	t.err("invalid-first-character-of-tag-name", t.pos)
	return t.bogusComment(lt, t.pos, nil)
}

// rawText scans RCDATA, RAWTEXT and script data text up to the next
// possible end tag (or reference, for RCDATA).
func (t *tokenizer) rawText() bool {
	n := len(t.src)
	src := t.src
	s := t.pos
	i := s
	rc := t.state == stRCDATA
	script := t.state == stScriptData
	for i < n {
		c := src[i]
		if c == '&' && rc {
			if i > s {
				break
			}
			return t.charRefInText()
		}
		if c == '<' {
			if i+1 < n && src[i+1] == '/' {
				// "</" followed by the last start tag's name and a delimiter ends the text.
				j := i + 2
				for j < n && isAlpha(src[j]) {
					j++
				}
				if j > i+2 && j < n && (isWS(src[j]) || src[j] == '/' || src[j] == '>') && t.nameIsLast(src[i+2:j]) {
					break
				}
			} else if script && i+3 < n && src[i+1] == '!' && src[i+2] == '-' && src[i+3] == '-' {
				// "<!--" starts the escaped states; the marker is part of the text.
				if i > s {
					break
				}
				t.pos = i + 4
				t.state = stScriptEscapedDashDash
				return t.emitRaw(i, i+4)
			}
		}
		i++
	}
	if i > s {
		t.pos = i
		return t.emitText(s, i, true)
	}
	// src[i] starts an appropriate end tag.
	t.pos = i + 2
	t.state = stData
	return t.tag(i, true)
}

// nameIsLast compares a tag name's letters, folded to lower case, with the
// last start tag's name.
func (t *tokenizer) nameIsLast(name []byte) bool {
	if len(name) != len(t.lastStart) {
		return false
	}
	for i, c := range name {
		if lowerASCII(c) != t.lastStart[i] {
			return false
		}
	}
	return len(name) > 0
}

func isDelim(c byte) bool { return isWS(c) || c == '/' || c == '>' }

// scriptEscaped runs the script data escaped and double escaped states
// (13.2.5.20 to 13.2.5.31). Every character other than "-", "<" and ">"
// returns a dash state to the plain escaped state; runs of text are emitted
// whole.
func (t *tokenizer) scriptEscaped() bool {
	n := len(t.src)
	src := t.src
	s := t.pos
	i := s
	base := func() tkState {
		if t.state >= stScriptDouble {
			return stScriptDouble
		}
		return stScriptEscaped
	}
	for i < n {
		switch c := src[i]; c {
		case '-':
			switch t.state {
			case stScriptEscaped, stScriptDouble:
				t.state++
			case stScriptEscapedDash, stScriptDoubleDash:
				t.state++
			}
			i++
		case '>':
			if t.state == stScriptEscapedDashDash || t.state == stScriptDoubleDashDash {
				t.state = stScriptData
				t.pos = i + 1
				return t.emitText(s, i+1, true)
			}
			t.state = base()
			i++
		case '<':
			double := t.state >= stScriptDouble
			switch {
			case !double && i+1 < n && src[i+1] == '/':
				j := i + 2
				for j < n && isAlpha(src[j]) {
					j++
				}
				if j > i+2 && j < n && isDelim(src[j]) && t.nameIsLast(src[i+2:j]) {
					if i > s {
						t.pos = i
						t.state = stScriptEscaped
						return t.emitText(s, i, true)
					}
					t.pos = i + 2
					t.state = stData
					return t.tag(i, true)
				}
				t.state = stScriptEscaped
				i = j
			case !double && i+1 < n && isAlpha(src[i+1]):
				j := i + 1
				for j < n && isAlpha(src[j]) {
					j++
				}
				t.state = stScriptEscaped
				if j < n && isDelim(src[j]) {
					if t.isScriptName(src[i+1 : j]) {
						t.state = stScriptDouble
					}
					j++
				}
				i = j
			case double && i+1 < n && src[i+1] == '/':
				j := i + 2
				for j < n && isAlpha(src[j]) {
					j++
				}
				t.state = stScriptDouble
				if j < n && isDelim(src[j]) {
					if t.isScriptName(src[i+2 : j]) {
						t.state = stScriptEscaped
					}
					j++
				}
				i = j
			default:
				t.state = base()
				i++
			}
		default:
			t.state = base()
			i++
		}
	}
	t.pos = n
	if n > s {
		return t.emitText(s, n, true)
	}
	return false
}

func (t *tokenizer) isScriptName(b []byte) bool {
	return len(b) == 6 && lowerASCII(b[0]) == 's' && lowerASCII(b[1]) == 'c' && lowerASCII(b[2]) == 'r' &&
		lowerASCII(b[3]) == 'i' && lowerASCII(b[4]) == 'p' && lowerASCII(b[5]) == 't'
}

// --- tags ---

// tag scans a start or end tag whose name begins at t.pos (an ASCII letter)
// and which began at lt. It reports false at the end of input inside the tag,
// after setting the state so that the next call emits EOF.
func (t *tokenizer) tag(lt int, end bool) bool {
	n := len(t.src)
	src := t.src
	i := t.pos
	ns := i
	upper, nul := false, false
	for i < n {
		c := src[i]
		if isWS(c) || c == '/' || c == '>' {
			break
		}
		if c >= 'A' && c <= 'Z' {
			upper = true
		} else if c == 0 {
			nul = true
		}
		i++
	}
	var name []byte
	if upper || nul {
		base := len(t.buf)
		for k := ns; k < i; k++ {
			c := src[k]
			if c == 0 {
				t.err("unexpected-null-character", k)
				t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
			} else {
				t.buf = append(t.buf, lowerASCII(c))
			}
		}
		name = t.buf[base:]
	} else {
		name = src[ns:i]
	}
	kind := tokStart
	if end {
		kind = tokEnd
	}
	t.resetTok(kind, lt)
	t.tok.name = name
	t.tok.nstart, t.tok.nend = ns, i
	if i >= n {
		t.err("eof-in-tag", n)
		t.pos = n
		return t.emitEOF()
	}
	for {
		for i < n && isWS(src[i]) {
			i++
		}
		if i >= n {
			t.err("eof-in-tag", n)
			t.pos = n
			return t.emitEOF()
		}
		c := src[i]
		if c == '>' {
			i++
			break
		}
		if c == '/' {
			if i+1 >= n {
				t.err("eof-in-tag", n)
				t.pos = n
				return t.emitEOF()
			}
			if src[i+1] == '>' {
				t.tok.selfClosing = true
				i += 2
				break
			}
			t.err("unexpected-solidus-in-tag", i+1)
			i++
			continue
		}
		// attribute name
		as := i
		if c == '=' {
			t.err("unexpected-equals-sign-before-attribute-name", i)
			i++
		}
		up, nl := false, false
		for i < n {
			c := src[i]
			if isWS(c) || c == '/' || c == '>' || c == '=' {
				break
			}
			switch {
			case c >= 'A' && c <= 'Z':
				up = true
			case c == 0:
				nl = true
				t.err("unexpected-null-character", i)
			case c == '"' || c == '\'' || c == '<':
				t.err("unexpected-character-in-attribute-name", i)
			}
			i++
		}
		ne := i
		var an []byte
		if up || nl {
			base := len(t.buf)
			for k := as; k < ne; k++ {
				ch := src[k]
				switch {
				case ch == 0:
					t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
				case t.keepAttrCase:
					t.buf = append(t.buf, ch)
				default:
					t.buf = append(t.buf, lowerASCII(ch))
				}
			}
			an = t.buf[base:]
		} else {
			an = src[as:ne]
		}
		dup := t.isDup(an)
		if dup {
			t.err("duplicate-attribute", i)
		}
		if t.maxAttrs > 0 && len(t.tok.attrs) >= t.maxAttrs {
			t.limit = &LimitError{LimitAttributes, t.maxAttrs}
			t.pos = n
			return t.emitEOF()
		}
		t.tok.attrs = append(t.tok.attrs, tokAttr{name: an, start: as, end: ne, nend: ne, vstart: -1, vend: -1, dup: dup})
		ai := len(t.tok.attrs) - 1
		for i < n && isWS(src[i]) {
			i++
		}
		if i >= n || src[i] != '=' {
			continue
		}
		i++
		for i < n && isWS(src[i]) {
			i++
		}
		if i >= n {
			t.err("eof-in-tag", n)
			t.pos = n
			return t.emitEOF()
		}
		t.tok.attrs[ai].hasVal = true
		c = src[i]
		switch {
		case c == '>':
			t.err("missing-attribute-value", i)
			t.tok.attrs[ai].value = nil
			t.tok.attrs[ai].vstart, t.tok.attrs[ai].vend = i, i
			t.tok.attrs[ai].raw = true
			t.tok.attrs[ai].end = i
			i++
			goto done
		case c == '"' || c == '\'':
			i = t.quotedValue(ai, i, c)
		default:
			i = t.unquotedValue(ai, i)
		}
		if i < 0 {
			t.err("eof-in-tag", n)
			t.pos = n
			return t.emitEOF()
		}
		if i < n && !isWS(src[i]) && src[i] != '/' && src[i] != '>' && t.tok.attrs[ai].quote != 0 {
			t.err("missing-whitespace-between-attributes", i)
		}
	}
done:
	t.pos = i
	t.tok.end = i
	if end {
		if len(t.tok.attrs) > 0 {
			t.err("end-tag-with-attributes", i-1)
		}
		if t.tok.selfClosing {
			t.err("end-tag-with-trailing-solidus", i-1)
		}
	} else {
		t.lastStart = append(t.lastStart[:0], t.tok.name...)
	}
	t.state = stData
	return true
}

// isDup reports whether an attribute named name is already on the token.
func (t *tokenizer) isDup(name []byte) bool {
	as := t.tok.attrs
	if len(as) < 16 {
		for k := range as {
			if !as[k].dup && string(as[k].name) == string(name) {
				return true
			}
		}
		return false
	}
	if len(as) == 16 || t.seen == nil {
		if t.seen == nil {
			t.seen = make(map[string]struct{}, 32)
		}
		clear(t.seen)
		for k := range as {
			t.seen[string(as[k].name)] = struct{}{}
		}
	}
	if _, ok := t.seen[string(name)]; ok {
		return true
	}
	t.seen[string(name)] = struct{}{}
	return false
}

// quotedValue scans a quoted attribute value starting at the quote at i. It
// returns the offset after the closing quote, or -1 at the end of input.
func (t *tokenizer) quotedValue(ai, i int, q byte) int {
	n := len(t.src)
	src := t.src
	a := &t.tok.attrs[ai]
	a.quote = q
	i++
	vs := i
	base := len(t.buf)
	built := false
	runStart := i
	for i < n {
		c := src[i]
		if c == q {
			break
		}
		if c == '&' || c == 0 || c == '\r' {
			if !built {
				built = true
				t.buf = append(t.buf, src[vs:i]...)
			} else {
				t.buf = append(t.buf, src[runStart:i]...)
			}
			switch c {
			case '&':
				i = t.charRefInto(i, true, q)
			case 0:
				t.err("unexpected-null-character", i)
				t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
				i++
			default:
				t.buf = append(t.buf, '\n')
				i++
				if i < n && src[i] == '\n' {
					i++
				}
			}
			runStart = i
			continue
		}
		i++
	}
	if i >= n {
		return -1
	}
	if built {
		t.buf = append(t.buf, src[runStart:i]...)
		a.value = t.buf[base:]
	} else {
		a.value = src[vs:i]
		a.raw = true
	}
	a.vstart, a.vend = vs, i
	a.end = i + 1
	return i + 1
}

// unquotedValue scans an unquoted attribute value starting at i and returns
// the offset of the delimiter, or -1 at the end of input.
func (t *tokenizer) unquotedValue(ai, i int) int {
	n := len(t.src)
	src := t.src
	a := &t.tok.attrs[ai]
	vs := i
	base := len(t.buf)
	built := false
	runStart := i
	for i < n {
		c := src[i]
		if isWS(c) || c == '>' {
			break
		}
		switch c {
		case '&', 0:
			if !built {
				built = true
				t.buf = append(t.buf, src[vs:i]...)
			} else {
				t.buf = append(t.buf, src[runStart:i]...)
			}
			if c == '&' {
				i = t.charRefInto(i, true, 0)
			} else {
				t.err("unexpected-null-character", i)
				t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
				i++
			}
			runStart = i
			continue
		case '"', '\'', '<', '=', '`':
			t.err("unexpected-character-in-unquoted-attribute-value", i)
		}
		i++
	}
	if i >= n {
		return -1
	}
	if built {
		t.buf = append(t.buf, src[runStart:i]...)
		a.value = t.buf[base:]
	} else {
		a.value = src[vs:i]
		a.raw = true
	}
	a.vstart, a.vend = vs, i
	a.end = i
	return i
}

// --- character references ---

// charRefInText decodes the reference at t.pos (an ampersand) in text and
// emits its characters.
func (t *tokenizer) charRefInText() bool {
	s := t.pos
	base := len(t.buf)
	end := t.charRefInto(s, false, 0)
	t.pos = end
	if end == s+1 {
		return t.emitRaw(s, end)
	}
	return t.emitBuf(t.buf[base:], s, end)
}

var windows1252Remap = [32]rune{
	0x20AC, 0x81, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, 0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x8D, 0x017D, 0x8F,
	0x90, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, 0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x9D, 0x017E, 0x0178,
}

// charRefInto decodes the character reference whose ampersand is at i and
// appends the result to t.buf; it returns the offset after the reference. A
// lone ampersand is appended as is. In an attribute value, the legacy rule
// about a following "=" or alphanumeric applies.
func (t *tokenizer) charRefInto(i int, inAttr bool, quote byte) int {
	n := len(t.src)
	src := t.src
	j := i + 1
	if j < n && src[j] == '#' {
		j++
		hex := false
		if j < n && (src[j] == 'x' || src[j] == 'X') {
			hex = true
			j++
		}
		ds := j
		var code uint32
		for j < n {
			c := src[j]
			var d uint32
			switch {
			case isDigit(c):
				d = uint32(c - '0')
			case hex && c >= 'a' && c <= 'f':
				d = uint32(c-'a') + 10
			case hex && c >= 'A' && c <= 'F':
				d = uint32(c-'A') + 10
			default:
				goto digitsDone
			}
			if hex {
				code = code*16 + d
			} else {
				code = code*10 + d
			}
			if code > 0x10FFFF {
				code = 0x110000 // saturate: only "out of range" matters
			}
			j++
		}
	digitsDone:
		if j == ds {
			t.err("absence-of-digits-in-numeric-character-reference", j)
			t.buf = append(t.buf, src[i:j]...)
			return j
		}
		if j < n && src[j] == ';' {
			j++
		} else {
			t.err("missing-semicolon-after-character-reference", j)
		}
		r := rune(code)
		switch {
		case code == 0:
			t.err("null-character-reference", j)
			r = 0xFFFD
		case code > 0x10FFFF:
			t.err("character-reference-outside-unicode-range", j)
			r = 0xFFFD
		case code >= 0xD800 && code <= 0xDFFF:
			t.err("surrogate-character-reference", j)
			r = 0xFFFD
		default:
			if (code >= 0xFDD0 && code <= 0xFDEF) || code&0xFFFE == 0xFFFE {
				t.err("noncharacter-character-reference", j)
			}
			if code == 0x0D || (code < 0x20 && code != 9 && code != 0xA && code != 0xC) || (code >= 0x7F && code <= 0x9F) {
				t.err("control-character-reference", j)
				if code >= 0x80 && code <= 0x9F {
					r = windows1252Remap[code-0x80]
				}
			}
		}
		t.buf = appendRune(t.buf, r)
		return j
	}
	m, repl, semi := entities.Match(src[j:])
	if m > 0 {
		if inAttr && !semi {
			if k := j + m; k < n && (src[k] == '=' || isAlnum(src[k])) {
				t.buf = append(t.buf, src[i:j+m]...)
				return j + m
			}
		}
		if !semi {
			t.err("missing-semicolon-after-character-reference", j+m)
		}
		t.buf = append(t.buf, repl...)
		return j + m
	}
	// No match: the ampersand and the alphanumerics after it pass through; a
	// semicolon after them is an error.
	k := j
	for k < n && isAlnum(src[k]) {
		k++
	}
	if k > j && k < n && src[k] == ';' {
		t.err("unknown-named-character-reference", k)
	}
	t.buf = append(t.buf, src[i:k]...)
	return k
}

func appendRune(b []byte, r rune) []byte {
	switch {
	case r < 0x80:
		return append(b, byte(r))
	case r < 0x800:
		return append(b, 0xC0|byte(r>>6), 0x80|byte(r)&0x3F)
	case r < 0x10000:
		return append(b, 0xE0|byte(r>>12), 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
	}
	return append(b, 0xF0|byte(r>>18), 0x80|byte(r>>12)&0x3F, 0x80|byte(r>>6)&0x3F, 0x80|byte(r)&0x3F)
}

// --- comments, bogus comments, markup declarations ---

// markupDecl handles "<!" with the position after it.
func (t *tokenizer) markupDecl(lt int) bool {
	src := t.src
	i := t.pos
	n := len(src)
	switch {
	case i+1 < n && src[i] == '-' && src[i+1] == '-':
		t.pos = i + 2
		return t.comment(lt)
	case hasPrefixFold(src[i:], "doctype"):
		t.pos = i + 7
		return t.doctype(lt)
	case bytes.HasPrefix(src[i:], []byte("[CDATA[")):
		t.pos = i + 7
		if t.allowCDATA {
			t.state = stCDATA
			return false
		}
		t.err("cdata-in-html-content", t.pos-1)
		return t.bogusComment(lt, t.pos, []byte("[CDATA["))
	}
	t.err("incorrectly-opened-comment", i)
	return t.bogusComment(lt, i, nil)
}

func hasPrefixFold(b []byte, p string) bool {
	if len(b) < len(p) {
		return false
	}
	for i := 0; i < len(p); i++ {
		if lowerASCII(b[i]) != p[i] {
			return false
		}
	}
	return true
}

// bogusComment emits a comment whose data is prefix followed by the input
// from i up to the next ">" (the ">" is consumed).
func (t *tokenizer) bogusComment(lt, i int, prefix []byte) bool {
	n := len(t.src)
	src := t.src
	base := len(t.buf)
	t.buf = append(t.buf, prefix...)
	for i < n && src[i] != '>' {
		c := src[i]
		switch c {
		case 0:
			t.err("unexpected-null-character", i)
			t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
		case '\r':
			t.buf = append(t.buf, '\n')
			if i+1 < n && src[i+1] == '\n' {
				i++
			}
		default:
			t.buf = append(t.buf, c)
		}
		i++
	}
	t.resetTok(tokComment, lt)
	t.tok.data = t.buf[base:]
	if i < n {
		i++
	}
	t.pos = i
	t.tok.end = i
	return true
}

// comment scans a comment whose "<!--" ended at t.pos, following the comment
// states of the standard.
func (t *tokenizer) comment(lt int) bool {
	n := len(t.src)
	src := t.src
	i := t.pos
	base := len(t.buf)
	const (
		start = iota
		startDash
		body
		lessThan
		lessBang
		lessBangDash
		lessBangDashDash
		endDash
		endSt
		endBang
	)
	st := start
	emit := func(at int) bool {
		t.resetTok(tokComment, lt)
		t.tok.data = t.buf[base:]
		t.pos = at
		t.tok.end = at
		return true
	}
	for {
		if i >= n {
			t.err("eof-in-comment", n)
			emit(n)
			// The EOF token follows on the next call.
			t.state = stEOF
			return true
		}
		c := src[i]
		switch st {
		case start:
			switch c {
			case '-':
				st = startDash
				i++
			case '>':
				t.err("abrupt-closing-of-empty-comment", i)
				return emit(i + 1)
			default:
				st = body
			}
		case startDash:
			switch c {
			case '-':
				st = endSt
				i++
			case '>':
				t.err("abrupt-closing-of-empty-comment", i)
				return emit(i + 1)
			default:
				t.buf = append(t.buf, '-')
				st = body
			}
		case body:
			switch c {
			case '<':
				t.buf = append(t.buf, '<')
				st = lessThan
				i++
			case '-':
				st = endDash
				i++
			case 0:
				t.err("unexpected-null-character", i)
				t.buf = append(t.buf, 0xEF, 0xBF, 0xBD)
				i++
			case '\r':
				t.buf = append(t.buf, '\n')
				i++
				if i < n && src[i] == '\n' {
					i++
				}
			default:
				j := i + 1
				for j < n {
					d := src[j]
					if d == '<' || d == '-' || d == 0 || d == '\r' {
						break
					}
					j++
				}
				t.buf = append(t.buf, src[i:j]...)
				i = j
			}
		case lessThan:
			switch c {
			case '!':
				t.buf = append(t.buf, '!')
				st = lessBang
				i++
			case '<':
				t.buf = append(t.buf, '<')
				i++
			default:
				st = body
			}
		case lessBang:
			if c == '-' {
				st = lessBangDash
				i++
			} else {
				st = body
			}
		case lessBangDash:
			if c == '-' {
				st = lessBangDashDash
				i++
			} else {
				st = endDash
			}
		case lessBangDashDash:
			if c != '>' {
				t.err("nested-comment", i)
			}
			st = endSt
		case endDash:
			if c == '-' {
				st = endSt
				i++
			} else {
				t.buf = append(t.buf, '-')
				st = body
			}
		case endSt:
			switch c {
			case '>':
				return emit(i + 1)
			case '!':
				st = endBang
				i++
			case '-':
				t.buf = append(t.buf, '-')
				i++
			default:
				t.buf = append(t.buf, '-', '-')
				st = body
			}
		case endBang:
			switch c {
			case '-':
				t.buf = append(t.buf, '-', '-', '!')
				st = endDash
				i++
			case '>':
				t.err("incorrectly-closed-comment", i)
				return emit(i + 1)
			default:
				t.buf = append(t.buf, '-', '-', '!')
				st = body
			}
		}
	}
}

// --- processing instructions ---

// piOpen handles "<?" with the position after it.
func (t *tokenizer) piOpen(lt int) bool {
	n := len(t.src)
	src := t.src
	i := t.pos
	if i >= n {
		t.err("eof-in-processing-instruction", n)
		t.state = stEOF
		return false
	}
	c := src[i]
	if !isAlpha(c) && c != '_' {
		t.err("invalid-first-character-of-processing-instruction-target", i)
		return t.bogusComment(lt, i, []byte("?"))
	}
	ts := i
	for i < n && (isAlnum(src[i]) || src[i] == '-' || src[i] == '_') {
		i++
	}
	if i >= n {
		t.err("eof-in-processing-instruction", n)
		t.state = stEOF
		return false
	}
	c = src[i]
	if !(isWS(c) || c == '?' || c == '>') {
		t.err("invalid-processing-instruction-target", i)
		prefix := append([]byte{'?'}, src[ts:i]...)
		return t.bogusComment(lt, i, prefix)
	}
	target := src[ts:i]
	if equalFoldBytes(target, "xml") || equalFoldBytes(target, "xml-stylesheet") {
		t.err("disallowed-processing-instruction-target", i)
		prefix := append([]byte{'?'}, target...)
		return t.bogusComment(lt, i, prefix)
	}
	for i < n && isWS(src[i]) {
		i++
	}
	base := len(t.buf)
	for {
		if i >= n {
			t.err("eof-in-processing-instruction", n)
			t.state = stEOF
			return false
		}
		c := src[i]
		if c == '?' {
			if i+1 >= n {
				t.err("eof-in-processing-instruction", n)
				t.state = stEOF
				return false
			}
			if src[i+1] == '>' {
				t.resetTok(tokPI, lt)
				t.tok.name = target
				t.tok.nstart, t.tok.nend = ts, ts+len(target)
				t.tok.data = t.buf[base:]
				t.pos = i + 2
				t.tok.end = i + 2
				return true
			}
			t.buf = append(t.buf, '?')
			i++
			continue
		}
		if c == '>' {
			t.resetTok(tokPI, lt)
			t.tok.name = target
			t.tok.nstart, t.tok.nend = ts, ts+len(target)
			t.tok.data = t.buf[base:]
			t.pos = i + 1
			t.tok.end = i + 1
			return true
		}
		if c == '\r' {
			t.buf = append(t.buf, '\n')
			i++
			if i < n && src[i] == '\n' {
				i++
			}
			continue
		}
		t.buf = append(t.buf, c)
		i++
	}
}

func equalFoldBytes(b []byte, s string) bool {
	if len(b) != len(s) {
		return false
	}
	for i := range b {
		if lowerASCII(b[i]) != s[i] {
			return false
		}
	}
	return true
}

// --- doctype ---

func (t *tokenizer) doctype(lt int) bool {
	n := len(t.src)
	src := t.src
	i := t.pos
	t.dtName, t.dtPub, t.dtSys = t.dtName[:0], t.dtPub[:0], t.dtSys[:0]
	t.dtNS, t.dtNE = i, i
	var hasName, hasPub, hasSys, fq bool
	const (
		before = iota
		name
		after
		afterPubKw
		beforePub
		pubDQ
		pubSQ
		afterPub
		between
		afterSysKw
		beforeSys
		sysDQ
		sysSQ
		afterSys
		bogus
	)
	st := before
	// The first state is "DOCTYPE": whitespace, then the name.
	if i >= n {
		t.err("eof-in-doctype", n)
		return t.finishDoctype(lt, n, hasName, hasPub, hasSys, true, true)
	}
	if !isWS(src[i]) && src[i] != '>' {
		t.err("missing-whitespace-before-doctype-name", i)
	}
	nl := func(i *int) byte {
		c := src[*i]
		if c == '\r' {
			if *i+1 < n && src[*i+1] == '\n' {
				*i++
			}
			return '\n'
		}
		return c
	}
	for {
		if i >= n {
			if st == bogus {
				return t.finishDoctype(lt, n, hasName, hasPub, hasSys, fq, true)
			}
			t.err("eof-in-doctype", n)
			return t.finishDoctype(lt, n, hasName, hasPub, hasSys, true, true)
		}
		c := src[i]
		switch st {
		case before:
			switch {
			case isWS(c):
				i++
			case c == '>':
				t.err("missing-doctype-name", i)
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, true, false)
			case c == 0:
				t.err("unexpected-null-character", i)
				hasName = true
				t.dtName = append(t.dtName, 0xEF, 0xBF, 0xBD)
				t.dtNS, t.dtNE = i, i+1
				st = name
				i++
			default:
				hasName = true
				t.dtName = append(t.dtName, lowerASCII(c))
				t.dtNS, t.dtNE = i, i+1
				st = name
				i++
			}
		case name:
			switch {
			case isWS(c):
				st = after
				i++
			case c == '>':
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, fq, false)
			case c == 0:
				t.err("unexpected-null-character", i)
				t.dtName = append(t.dtName, 0xEF, 0xBF, 0xBD)
				i++
				t.dtNE = i
			default:
				t.dtName = append(t.dtName, lowerASCII(c))
				i++
				t.dtNE = i
			}
		case after:
			switch {
			case isWS(c):
				i++
			case c == '>':
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, fq, false)
			case hasPrefixFold(src[i:], "public"):
				i += 6
				st = afterPubKw
			case hasPrefixFold(src[i:], "system"):
				i += 6
				st = afterSysKw
			default:
				t.err("invalid-character-sequence-after-doctype-name", i)
				fq = true
				st = bogus
			}
		case afterPubKw, beforePub:
			switch {
			case isWS(c):
				st = beforePub
				i++
			case c == '"' || c == '\'':
				if st == afterPubKw {
					t.err("missing-whitespace-after-doctype-public-keyword", i)
				}
				hasPub = true
				st = pubDQ
				if c == '\'' {
					st = pubSQ
				}
				i++
			case c == '>':
				t.err("missing-doctype-public-identifier", i)
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, true, false)
			default:
				t.err("missing-quote-before-doctype-public-identifier", i)
				fq = true
				st = bogus
			}
		case pubDQ, pubSQ:
			q := byte('"')
			if st == pubSQ {
				q = '\''
			}
			switch {
			case c == q:
				st = afterPub
				i++
			case c == 0:
				t.err("unexpected-null-character", i)
				t.dtPub = append(t.dtPub, 0xEF, 0xBF, 0xBD)
				i++
			case c == '>':
				t.err("abrupt-doctype-public-identifier", i)
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, true, false)
			default:
				t.dtPub = append(t.dtPub, nl(&i))
				i++
			}
		case afterPub, between:
			switch {
			case isWS(c):
				st = between
				i++
			case c == '>':
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, fq, false)
			case c == '"' || c == '\'':
				if st == afterPub {
					t.err("missing-whitespace-between-doctype-public-and-system-identifiers", i)
				}
				hasSys = true
				st = sysDQ
				if c == '\'' {
					st = sysSQ
				}
				i++
			default:
				t.err("missing-quote-before-doctype-system-identifier", i)
				fq = true
				st = bogus
			}
		case afterSysKw, beforeSys:
			switch {
			case isWS(c):
				st = beforeSys
				i++
			case c == '"' || c == '\'':
				if st == afterSysKw {
					t.err("missing-whitespace-after-doctype-system-keyword", i)
				}
				hasSys = true
				st = sysDQ
				if c == '\'' {
					st = sysSQ
				}
				i++
			case c == '>':
				t.err("missing-doctype-system-identifier", i)
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, true, false)
			default:
				t.err("missing-quote-before-doctype-system-identifier", i)
				fq = true
				st = bogus
			}
		case sysDQ, sysSQ:
			q := byte('"')
			if st == sysSQ {
				q = '\''
			}
			switch {
			case c == q:
				st = afterSys
				i++
			case c == 0:
				t.err("unexpected-null-character", i)
				t.dtSys = append(t.dtSys, 0xEF, 0xBF, 0xBD)
				i++
			case c == '>':
				t.err("abrupt-doctype-system-identifier", i)
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, true, false)
			default:
				t.dtSys = append(t.dtSys, nl(&i))
				i++
			}
		case afterSys:
			switch {
			case isWS(c):
				i++
			case c == '>':
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, fq, false)
			default:
				t.err("unexpected-character-after-doctype-system-identifier", i)
				st = bogus
			}
		case bogus:
			switch c {
			case '>':
				return t.finishDoctype(lt, i+1, hasName, hasPub, hasSys, fq, false)
			case 0:
				t.err("unexpected-null-character", i)
			}
			i++
		}
	}
}

// finishDoctype emits the doctype token; at the end of input the EOF token
// follows.
func (t *tokenizer) finishDoctype(lt, end int, hasName, hasPub, hasSys, fq, eof bool) bool {
	t.resetTok(tokDoctype, lt)
	t.tok.hasName, t.tok.hasPublic, t.tok.hasSystem = hasName, hasPub, hasSys
	t.tok.name, t.tok.public, t.tok.system = t.dtName, t.dtPub, t.dtSys
	t.tok.nstart, t.tok.nend = t.dtNS, t.dtNE
	t.tok.forceQuirks = fq
	t.tok.end = end
	t.pos = end
	if eof {
		t.state = stEOF
	}
	return true
}
