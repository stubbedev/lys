// Package contentline reads the syntax iCalendar files and vCards share (RFC
// 2425's directory profile): content lines folded onto lines that begin with a
// space or a tab, grouped into components from BEGIN to END.
package contentline

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	// ErrTooLarge is a file past the bounds on its components.
	ErrTooLarge = errors.New("too large a file of content lines")
	// ErrMalformed is a line that is no content line.
	ErrMalformed = errors.New("malformed content line")
)

// MaxDepth bounds how deep a file's components nest, and maxComponents how many
// it holds.
const (
	MaxDepth      = 8
	maxComponents = 1 << 14
)

// Begins reports the head of a file whose first line begins a
// component named name, after a byte order mark and blank lines.
func Begins(b []byte, name string) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), " \t\r\n")
	begin := "BEGIN:" + name
	return len(b) >= len(begin) && bytes.EqualFold(b[:len(begin)], []byte(begin))
}

// Line is a content line: its name, in capitals, its parameters, by
// their names in capitals, a parameter given more than once its values
// joined by commas, and its value.
type Line struct {
	Name   string
	Params map[string]string
	Value  string
}

// Component is a component: its name, in capitals, its lines and the
// components in it.
type Component struct {
	Name  string
	Lines []Line
	Kids  []*Component
}

// Prop is the component's first line named name, false for none.
func (c *Component) Prop(name string) (Line, bool) {
	for _, l := range c.Lines {
		if l.Name == name {
			return l, true
		}
	}
	return Line{}, false
}

// Text is the text value of the component's first line named name, its
// escapes undone, "" for none.
func (c *Component) Text(name string) string {
	l, _ := c.Prop(name)
	return Text(l.Value)
}

// All are the component's lines named name, in order.
func (c *Component) All(name string) []Line {
	var out []Line
	for _, l := range c.Lines {
		if l.Name == name {
			out = append(out, l)
		}
	}
	return out
}

// Parse reads a file's components, under a root of no name:
// its lines unfolded, each component closed by its END, by the END of
// one around it, or by the end of the file. A line that is no content
// line is skipped.
func Parse(b []byte) (*Component, error) {
	root := &Component{}
	stack := []*Component{root}
	count := 0
	for _, raw := range UnfoldQuoted(string(b)) {
		l, err := ParseLine(raw)
		if err != nil {
			continue
		}
		top := stack[len(stack)-1]
		switch l.Name {
		case "BEGIN":
			count++
			if count > maxComponents || len(stack) > MaxDepth {
				return nil, fmt.Errorf("%w: a file of more than %d components, or nested deeper than %d", ErrTooLarge, maxComponents, MaxDepth)
			}
			c := &Component{Name: strings.ToUpper(l.Value)}
			top.Kids = append(top.Kids, c)
			stack = append(stack, c)
		case "END":
			name := strings.ToUpper(l.Value)
			if i := slices.IndexFunc(stack[1:], func(c *Component) bool { return c.Name == name }); i >= 0 {
				stack = stack[:i+1]
			}
		default:
			top.Lines = append(top.Lines, l)
		}
	}
	return root, nil
}

// QuotedPrintable is the encoding vCard 2.1 gives a value whose lines it
// breaks softly.
const QuotedPrintable = "QUOTED-PRINTABLE"

// logicalLine is a line gathered from its folds: whether the colon that
// ends its head has come, and whether the head says it is
// quoted-printable.
type logicalLine struct {
	text           []byte
	headed, quoted bool
}

func (l *logicalLine) add(fold string) {
	unread := max(0, len(l.text)-2*len(QuotedPrintable))
	l.text = append(l.text, fold...)
	if l.headed {
		return
	}
	var head []byte
	head, _, l.headed = bytes.Cut(l.text[unread:], []byte{':'})
	l.quoted = l.quoted || bytes.Contains(bytes.ToUpper(head), []byte(QuotedPrintable))
}

// addFold adds raw if it begins with a space or a tab, which folds it onto
// the line, and reports whether it did.
func (l *logicalLine) addFold(raw string) bool {
	folded := raw != "" && (raw[0] == ' ' || raw[0] == '\t')
	if folded {
		l.add(raw[1:])
	}
	return folded
}

// addBroken adds raw if a quoted-printable line ended in a soft line break,
// "=", which raw takes the place of, and reports whether it did.
func (l *logicalLine) addBroken(raw string) bool {
	broken := l.quoted && bytes.HasSuffix(l.text, []byte{'='})
	if broken {
		l.text = l.text[:len(l.text)-1]
		l.add(raw)
	}
	return broken
}

// Unfold is data's logical lines: a line beginning with a space or a tab
// continues the one before it; empty lines are dropped.
func Unfold(data string) []string {
	return gather(strings.TrimLeft(data, "\r\n"), func(line *logicalLine, raw string) bool {
		return raw == "" || line.addFold(raw)
	})
}

// UnfoldQuoted is data's logical lines, as Unfold gives them but for the
// empty ones, which it keeps, and for a quoted-printable line (vCard 2.1)
// that ends in a soft line break, "=", which any line after it continues.
func UnfoldQuoted(data string) []string {
	return gather(data, func(line *logicalLine, raw string) bool {
		return line.addBroken(raw) || line.addFold(raw)
	})
}

// gather is data's logical lines, each begun by a line that takes,
// given the logical line before it, does not add to that one.
func gather(data string, takes func(line *logicalLine, raw string) bool) []string {
	var lines []string
	var cur logicalLine
	open := false
	for raw := range strings.Lines(data) {
		raw = strings.TrimRight(raw, "\r\n")
		if open {
			if takes(&cur, raw) {
				continue
			}
			lines = append(lines, string(cur.text))
		}
		cur, open = logicalLine{text: cur.text[:0]}, true
		cur.add(raw)
	}
	if open {
		lines = append(lines, string(cur.text))
	}
	return lines
}

// ParseLine reads a logical line, name;param=value;...:value, a name's
// group (vCard's item1.EMAIL) left out, a parameter's value quoted where
// it holds a colon, semicolon or comma, and a parameter of no name (vCard
// 2.1's TEL;WORK) a TYPE.
func ParseLine(line string) (Line, error) {
	malformed := func(why string) (Line, error) {
		return Line{}, fmt.Errorf("%w: %s in %q", ErrMalformed, why, line)
	}
	end := strings.IndexAny(line, ";:")
	if end <= 0 {
		return malformed("no property name")
	}
	l := Line{Name: strings.ToUpper(line[:end])}
	l.Name = l.Name[strings.LastIndexByte(l.Name, '.')+1:]
	rest := line[end:]
	for strings.HasPrefix(rest, ";") {
		rest = rest[1:]
		key := "TYPE"
		if eq := strings.IndexAny(rest, "=;:"); eq >= 0 && rest[eq] == '=' {
			if eq == 0 {
				return malformed("a parameter without a name")
			}
			key, rest = strings.ToUpper(rest[:eq]), rest[eq+1:]
		}
		var value string
		if quoted, ok := strings.CutPrefix(rest, `"`); ok {
			if value, rest, ok = strings.Cut(quoted, `"`); !ok {
				return malformed("an unterminated quote")
			}
		} else {
			stop := strings.IndexAny(rest, ";:")
			if stop < 0 {
				return malformed("no value")
			}
			value, rest = rest[:stop], rest[stop:]
		}
		if had, ok := l.Params[key]; ok {
			value = had + "," + value
		}
		if l.Params == nil {
			l.Params = map[string]string{}
		}
		l.Params[key] = value
	}
	value, ok := strings.CutPrefix(rest, ":")
	if !ok {
		return malformed("no value")
	}
	l.Value = value
	return l, nil
}

// Text is a text value with its escapes (\n, \N, \, \; \\) undone.
func Text(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] != '\\' || i+1 == len(v) {
			b.WriteByte(v[i])
			continue
		}
		i++
		switch v[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(v[i])
		}
	}
	return b.String()
}
