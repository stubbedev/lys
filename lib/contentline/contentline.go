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

// ErrTooLarge is a file past the bounds on its components.
var ErrTooLarge = errors.New("too large a file of content lines")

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
	for _, raw := range unfolded(b) {
		l, ok := parseLine(raw)
		if !ok {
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

// unfolded are a file's logical lines: a line beginning with a space
// or a tab continues the one before it, and so does any line after a
// quoted-printable one (vCard 2.1) that ends in a soft line break, "=".
func unfolded(b []byte) []string {
	var lines []string
	soft := false
	for raw := range strings.Lines(string(b)) {
		raw = strings.TrimRight(raw, "\r\n")
		n := len(lines)
		switch {
		case soft:
			lines[n-1] = strings.TrimSuffix(lines[n-1], "=") + raw
		case raw != "" && (raw[0] == ' ' || raw[0] == '\t') && n > 0:
			lines[n-1] += raw[1:]
		default:
			lines = append(lines, raw)
		}
		last := lines[len(lines)-1]
		head, _, _ := strings.Cut(last, ":")
		soft = strings.HasSuffix(last, "=") && strings.Contains(strings.ToUpper(head), "QUOTED-PRINTABLE")
	}
	return lines
}

// parseLine reads a content line, name;param=value;...:value, a
// parameter's value quoted where it holds a colon, semicolon or comma,
// and a parameter of no name (vCard 2.1's TEL;WORK) a TYPE; false for a
// line that is none.
func parseLine(s string) (Line, bool) {
	end := strings.IndexAny(s, ";:")
	if end <= 0 {
		return Line{}, false
	}
	l := Line{Name: strings.ToUpper(s[:end]), Params: map[string]string{}}
	if i := strings.LastIndexByte(l.Name, '.'); i >= 0 {
		l.Name = l.Name[i+1:]
	}
	for s = s[end:]; s != "" && s[0] == ';'; {
		s = s[1:]
		key := "TYPE"
		if eq := strings.IndexAny(s, "=;:"); eq > 0 && s[eq] == '=' {
			key, s = strings.ToUpper(s[:eq]), s[eq+1:]
		}
		var val string
		if s != "" && s[0] == '"' {
			q := strings.IndexByte(s[1:], '"')
			if q < 0 {
				return Line{}, false
			}
			val, s = s[1:q+1], s[q+2:]
		} else {
			stop := strings.IndexAny(s, ";:")
			if stop < 0 {
				return Line{}, false
			}
			val, s = s[:stop], s[stop:]
		}
		if had, ok := l.Params[key]; ok {
			val = had + "," + val
		}
		l.Params[key] = val
	}
	if s == "" || s[0] != ':' {
		return Line{}, false
	}
	l.Value = s[1:]
	return l, true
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
