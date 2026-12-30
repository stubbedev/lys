package highlight

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/lazy"
)

// Tags highlights HTML and XML as GtkSourceView's html.lang and
// xml.lang do: tags and their names (def:keyword), attribute names
// (def:type) and quoted values (def:string), character references
// (def:special-char), comments, and declarations and processing
// instructions (def:preprocessor). A comment, a tag whose attributes
// run over lines, and a quoted value carry over through the line state.
type Tags struct{}

var _ Highlighter = Tags{}

// The Tags line states.
const (
	tagsText = iota
	tagsComment
	tagsInTag
	tagsDouble
	tagsSingle
)

var tagsEntity = lazy.Regexp{Pattern: `^&(?:#\d+|#[xX][\da-fA-F]+|[A-Za-z][A-Za-z\d]*);`}

// isTagName is a tag or attribute name's rune.
func isTagName(r rune) bool { return isIdent(r) || r == '-' || r == ':' || r == '.' }

// Highlight implements Highlighter.
func (Tags) Highlight(line []rune, state int) ([]Span, int) {
	s := &scanner{rs: line}
	switch state {
	case tagsComment:
		if !s.until("-->", StyleComment) {
			return s.spans, tagsComment
		}
		state = tagsText
	case tagsDouble, tagsSingle:
		quote := `"`
		if state == tagsSingle {
			quote = "'"
		}
		if !s.stringTo(quote, false, StyleString) {
			return s.spans, state
		}
		state = tagsInTag
	}
	for !s.done() {
		if state == tagsInTag {
			state = tagsAttribute(s)
			if state != tagsInTag && state != tagsText {
				return s.spans, state
			}
			continue
		}
		switch r := s.rs[s.i]; {
		case s.at("<!--"):
			if !s.delimited("<!--", "-->", StyleComment) {
				return s.spans, tagsComment
			}
		case s.at("<!") || s.at("<?"):
			s.until(">", StylePreproc)
		case r == '<' && (isTagName(s.peek(1)) || s.peek(1) == '/' && isTagName(s.peek(2))):
			start := s.i
			s.i++
			if s.peek(0) == '/' {
				s.i++
			}
			s.skip(isTagName)
			s.span(start, s.i, StyleKeyword)
			state = tagsInTag
		case r == '&' && s.matchShort(&tagsEntity, 32) > 0:
			s.take(s.matchShort(&tagsEntity, 32), StyleEscape)
		default:
			s.i++
		}
	}
	return s.spans, state
}

// tagsAttribute scans one step inside a tag and returns the state after
// it: still in the tag, back in text past its end, or in a quoted value
// the line leaves open.
func tagsAttribute(s *scanner) int {
	switch r := s.rs[s.i]; {
	case s.at("/>"):
		s.take(2, StyleKeyword)
		return tagsText
	case r == '>':
		s.take(1, StyleKeyword)
		return tagsText
	case r == '"' || r == '\'':
		if !s.quoted(r, true, false, StyleString) {
			if r == '"' {
				return tagsDouble
			}
			return tagsSingle
		}
	case isTagName(r):
		start := s.i
		s.skip(isTagName)
		s.span(start, s.i, StyleType)
	default:
		s.i++
	}
	return tagsInTag
}

// CSS highlights CSS as GtkSourceView's css.lang does: comments,
// at-rules (def:preprocessor), selectors' element names (def:keyword),
// classes and ids (def:type), property names (def:type), numbers with
// their units, colors (def:constant), strings, functions (def:builtin)
// and !important (def:keyword). A comment carries over through the
// line state, as does how deep in braces the line starts.
type CSS struct{}

var _ Highlighter = CSS{}

// The CSS line state: bit 0 an open comment, the rest the brace depth.
const (
	cssComment    = 1
	cssDepthShift = 1
)

var (
	cssNumber = lazy.Regexp{Pattern: `^-?(?:\d+\.?\d*|\.\d+)(?:[eE][+-]?\d+)?(?:%|[a-zA-Z]+)?`}
	cssColor  = lazy.Regexp{Pattern: `^#[\da-fA-F]{3,8}\b`}
)

func isCSSIdent(r rune) bool { return isIdent(r) || r == '-' }

// Highlight implements Highlighter.
func (CSS) Highlight(line []rune, state int) ([]Span, int) {
	s := &scanner{rs: line}
	depth := state >> cssDepthShift
	if state&cssComment != 0 && !s.until("*/", StyleComment) {
		return s.spans, state
	}
	for !s.done() {
		switch r := s.rs[s.i]; {
		case s.at("/*"):
			if !s.delimited("/*", "*/", StyleComment) {
				return s.spans, cssComment | depth<<cssDepthShift
			}
		case r == '"' || r == '\'':
			s.quoted(r, true, true, StyleString)
		case r == '{':
			depth++
			s.i++
		case r == '}':
			depth = max(depth-1, 0)
			s.i++
		case r == '@' && isCSSIdent(s.peek(1)):
			start := s.i
			s.i++
			s.skip(isCSSIdent)
			s.span(start, s.i, StylePreproc)
		case s.at("!important"):
			s.take(len("!important"), StyleKeyword)
		case r == '#' && s.matchShort(&cssColor, 10) > 0 && depth > 0 && cssInValue(s):
			s.take(s.matchShort(&cssColor, 10), StyleConstant)
		case (r == '.' || r == '#') && isCSSIdent(s.peek(1)) && (depth == 0 || !cssInValue(s)):
			start := s.i
			s.i++
			s.skip(isCSSIdent)
			s.span(start, s.i, StyleType)
		case r >= '0' && r <= '9' || (r == '.' || r == '-') && s.peek(1) >= '0' && s.peek(1) <= '9':
			s.take(max(s.matchShort(&cssNumber, 32), 1), StyleDecimal)
		case isCSSIdent(r):
			start := s.i
			s.skip(isCSSIdent)
			switch {
			case s.peek(0) == '(':
				s.span(start, s.i, StyleBuiltin)
			case depth > 0 && s.keyFollows():
				s.span(start, s.i, StyleType)
			case depth == 0:
				s.span(start, s.i, StyleKeyword)
			}
		default:
			s.i++
		}
	}
	return s.spans, depth << cssDepthShift
}

// cssInValue reports whether the cursor is in a declaration's value: a
// ':' before it on the line, after the last '{' or ';'.
func cssInValue(s *scanner) bool {
	for j := s.i - 1; j >= 0; j-- {
		switch s.rs[j] {
		case ':':
			return true
		case '{', ';', '}':
			return false
		}
	}
	return false
}

// INI highlights INI-style files - .ini, .conf, .desktop, systemd units,
// .gitconfig - as GtkSourceView's ini.lang does: comment lines (';' or
// '#'), [section] headers (def:keyword), keys (def:type), and values'
// booleans and numbers. Every line stands alone.
type INI struct{}

var _ Highlighter = INI{}

var iniBooleans = words("true false yes no on off")

// Highlight implements Highlighter.
func (INI) Highlight(line []rune, _ int) ([]Span, int) {
	s := &scanner{rs: line}
	s.skipSpace()
	if s.done() {
		return s.spans, 0
	}
	switch s.rs[s.i] {
	case ';', '#':
		s.rest(StyleComment)
		return s.spans, 0
	case '[':
		s.until("]", StyleKeyword)
		return s.spans, 0
	}
	start := s.i
	for !s.done() && s.rs[s.i] != '=' && s.rs[s.i] != ':' {
		s.i++
	}
	if s.done() {
		return s.spans, 0
	}
	end := s.i
	for end > start && (s.rs[end-1] == ' ' || s.rs[end-1] == '\t') {
		end--
	}
	s.span(start, end, StyleType)
	s.i++
	s.skipSpace()
	value := strings.TrimSpace(string(s.rs[s.i:]))
	switch {
	case value == "":
	case iniBooleans.all()[strings.ToLower(value)]:
		s.rest(StyleBoolean)
	case s.match(cNumbers[2].re) == len(s.rs)-s.i:
		s.rest(StyleDecimal)
	case value[0] == '"':
		s.quoted('"', true, true, StyleString)
	}
	return s.spans, 0
}

// Diff highlights unified and context diffs as GtkSourceView's
// diff.lang does: file headers (def:keyword), hunk locations
// (def:preprocessor), and added and removed lines (def:inserted,
// def:deleted). Every line stands alone.
type Diff struct{}

var _ Highlighter = Diff{}

var diffHeaders = []string{"diff ", "index ", "--- ", "+++ ", "*** ", "new file", "deleted file", "similarity ", "rename ", "old mode", "new mode", "Only in ", "Binary files "}

// Highlight implements Highlighter.
func (Diff) Highlight(line []rune, _ int) ([]Span, int) {
	s := &scanner{rs: line}
	switch {
	case slices.ContainsFunc(diffHeaders, s.at):
		s.rest(StyleKeyword)
	case s.at("@@"):
		s.rest(StylePreproc)
	case s.at("+") || s.at(">"):
		s.rest(StyleInserted)
	case s.at("-") || s.at("<"):
		s.rest(StyleDeleted)
	case s.at("!"):
		s.rest(StyleKeyword)
	}
	return s.spans, 0
}
