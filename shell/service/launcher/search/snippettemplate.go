package search

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/strftime"
	"github.com/stubbedev/lys/lib/text/grapheme"
)

// snippetTemplate is a snippet's text read for its placeholders: the
// parts it is filled from, in order, and the arguments it asks for, each
// once, in the order they first appear.
type snippetTemplate struct {
	parts []snippetPart
	args  []string
}

// snippetFill is what a snippet's placeholders are filled with: the
// moment it is used, the clipboard's newest text, where a UUID's bits
// are drawn from, and the arguments' values by name.
type snippetFill struct {
	now       time.Time
	clipboard ClipboardText
	random    io.Reader
	args      map[string]string
}

// snippetPart is one part of a snippet's text: written into out, or
// marking where the caret is left.
type snippetPart interface {
	fill(f *snippetFill, out *filledSnippet) error
}

// filledSnippet is a snippet's text as it is filled, and the byte at
// which its caret is left, -1 for its end.
type filledSnippet struct {
	text   strings.Builder
	cursor int
}

// typed is the filled text with its caret, counted in the characters a
// Left key steps over.
func (s *filledSnippet) typed() Type {
	filled := s.text.String()
	if s.cursor < 0 {
		return Type{Text: filled}
	}
	return Type{Text: filled, CaretBack: grapheme.Count(filled[s.cursor:])}
}

// errNoClipboardText is a snippet's {clipboard} filled while the
// clipboard holds no text.
var errNoClipboardText = errors.New("the clipboard holds no text")

type (
	literalPart   string
	clipboardPart struct{}
	cursorPart    struct{}
	uuidPart      struct{}
	argumentPart  string
	// timePart is {date} or {time}: the moment, moved by offset and
	// written by format.
	timePart struct {
		format func(time.Time) string
		offset timeOffset
	}
)

func (p literalPart) fill(_ *snippetFill, out *filledSnippet) error {
	out.text.WriteString(string(p))
	return nil
}

func (clipboardPart) fill(f *snippetFill, out *filledSnippet) error {
	if f.clipboard == nil {
		return errNoClipboardText
	}
	text, ok := f.clipboard()
	if !ok {
		return errNoClipboardText
	}
	out.text.WriteString(text)
	return nil
}

func (cursorPart) fill(_ *snippetFill, out *filledSnippet) error {
	out.cursor = out.text.Len()
	return nil
}

func (uuidPart) fill(f *snippetFill, out *filledSnippet) error {
	if f.random == nil {
		return errors.New("no source of random bits for {uuid}")
	}
	id, err := uuidV4(f.random)
	if err != nil {
		return fmt.Errorf("{uuid}: %w", err)
	}
	out.text.WriteString(id)
	return nil
}

func (p argumentPart) fill(f *snippetFill, out *filledSnippet) error {
	v, ok := f.args[string(p)]
	if !ok {
		return fmt.Errorf("no value for {argument:%s}", string(p))
	}
	out.text.WriteString(v)
	return nil
}

func (p timePart) fill(f *snippetFill, out *filledSnippet) error {
	out.text.WriteString(p.format(p.offset.from(f.now)))
	return nil
}

// timeOffset moves a moment by a count of a unit: `+3d`, `-1w`, `+2h`.
type timeOffset struct {
	n    int
	unit byte
}

// offsetUnits are the units an offset counts, each moving a moment by n
// of it.
var offsetUnits = map[byte]func(t time.Time, n int) time.Time{
	'm': func(t time.Time, n int) time.Time { return t.Add(time.Duration(n) * time.Minute) },
	'h': func(t time.Time, n int) time.Time { return t.Add(time.Duration(n) * time.Hour) },
	'd': func(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) },
	'w': func(t time.Time, n int) time.Time { return t.AddDate(0, 0, 7*n) },
	'M': func(t time.Time, n int) time.Time { return t.AddDate(0, n, 0) },
	'y': func(t time.Time, n int) time.Time { return t.AddDate(n, 0, 0) },
}

// maxOffset bounds an offset's count, far past any date a snippet means.
const maxOffset = 100000

// from is t moved by the offset; the zero offset leaves it.
func (o timeOffset) from(t time.Time) time.Time {
	if o.n == 0 {
		return t
	}
	return offsetUnits[o.unit](t, o.n)
}

// parseOffset reads `+3d`; false for text that is no offset.
func parseOffset(text string) (timeOffset, bool) {
	if len(text) < 3 || (text[0] != '+' && text[0] != '-') {
		return timeOffset{}, false
	}
	unit := text[len(text)-1]
	if _, ok := offsetUnits[unit]; !ok {
		return timeOffset{}, false
	}
	n, err := strconv.Atoi(text[1 : len(text)-1])
	if err != nil || n < 0 || n > maxOffset || text[1] == '+' || text[1] == '-' {
		return timeOffset{}, false
	}
	if text[0] == '-' {
		n = -n
	}
	return timeOffset{n: n, unit: unit}, true
}

// placeholder is one placeholder a snippet's text may hold: its name,
// and how the text after the name (`:format +3d`) makes its part.
type placeholder struct {
	name  string
	parse func(rest string) (snippetPart, error)
}

// bare is a placeholder that takes nothing after its name.
func bare(name string, part snippetPart) placeholder {
	return placeholder{name: name, parse: func(rest string) (snippetPart, error) {
		if rest != "" {
			return nil, fmt.Errorf("{%s} takes nothing after its name: {%s%s}", name, name, rest)
		}
		return part, nil
	}}
}

// moment is {date} or {time}: written by its own format unless one
// follows a colon, and moved by an offset at its end.
func moment(name string, shown func(time.Time) string) placeholder {
	return placeholder{name: name, parse: func(rest string) (snippetPart, error) {
		p := timePart{format: shown}
		if at := strings.LastIndexByte(rest, ' '); at >= 0 && strings.ContainsAny(rest[at+1:at+2], "+-") {
			off, ok := parseOffset(rest[at+1:])
			if !ok {
				return nil, fmt.Errorf("{%s%s}: %q is no offset such as +3d, -1w or +2h", name, rest, rest[at+1:])
			}
			p.offset, rest = off, strings.TrimRight(rest[:at], " ")
		}
		if rest == "" {
			return p, nil
		}
		format, ok := strings.CutPrefix(rest, ":")
		if !ok || format == "" {
			return nil, fmt.Errorf("{%s%s}: a format follows a colon, as in {%s:%%Y-%%m-%%d}", name, rest, name)
		}
		layout, err := strftime.Compile(format)
		if err != nil {
			return nil, fmt.Errorf("{%s%s}: %w", name, rest, err)
		}
		p.format = layout.Format
		return p, nil
	}}
}

// placeholders are the placeholders a snippet's text may hold.
var placeholders = []placeholder{
	bare("clipboard", clipboardPart{}),
	bare("cursor", cursorPart{}),
	bare("uuid", uuidPart{}),
	moment("date", func(t time.Time) string { return shelllocale.Desktop().Date(t) }),
	moment("time", func(t time.Time) string { return shelllocale.Desktop().Time(t) }),
	{name: "argument", parse: func(rest string) (snippetPart, error) {
		name, ok := strings.CutPrefix(rest, ":")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("{argument%s}: an argument is named after a colon, as in {argument:name}", rest)
		}
		return argumentPart(strings.TrimSpace(name)), nil
	}},
}

// placeholderNamed is the placeholder name names.
func placeholderNamed(name string) (placeholder, bool) {
	for _, p := range placeholders {
		if p.name == name {
			return p, true
		}
	}
	return placeholder{}, false
}

// parseSnippet reads text's placeholders. A brace that opens no
// placeholder's name is text, so code keeps its braces; a placeholder
// written wrongly, or a second {cursor}, is an error naming it.
func parseSnippet(text string) (snippetTemplate, error) {
	var t snippetTemplate
	var literal strings.Builder
	cursors := 0
	for text != "" {
		open := strings.IndexByte(text, '{')
		if open < 0 {
			literal.WriteString(text)
			break
		}
		literal.WriteString(text[:open])
		text = text[open:]
		inner, after, closed := strings.Cut(text[1:], "}")
		p, named := placeholderNamed(placeholderName(inner))
		if !closed || !named || strings.ContainsRune(inner, '{') {
			literal.WriteByte('{')
			text = text[1:]
			continue
		}
		part, err := p.parse(inner[len(p.name):])
		if err != nil {
			return snippetTemplate{}, err
		}
		if _, ok := part.(cursorPart); ok {
			if cursors++; cursors > 1 {
				return snippetTemplate{}, errors.New("{cursor} is written more than once: the caret is left in one place")
			}
		}
		if a, ok := part.(argumentPart); ok && !slices.Contains(t.args, string(a)) {
			t.args = append(t.args, string(a))
		}
		if literal.Len() > 0 {
			t.parts = append(t.parts, literalPart(literal.String()))
			literal.Reset()
		}
		t.parts = append(t.parts, part)
		text = after
	}
	if literal.Len() > 0 {
		t.parts = append(t.parts, literalPart(literal.String()))
	}
	return t, nil
}

// placeholderName is the name leading a placeholder's text: up to a
// colon or a space.
func placeholderName(inner string) string {
	if at := strings.IndexAny(inner, ": "); at >= 0 {
		return inner[:at]
	}
	return inner
}

// fill is the snippet's text with its placeholders filled by f.
func (t snippetTemplate) fill(f *snippetFill) (Type, error) {
	out := filledSnippet{cursor: -1}
	for _, p := range t.parts {
		if err := p.fill(f, &out); err != nil {
			return Type{}, err
		}
	}
	return out.typed(), nil
}
