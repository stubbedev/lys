package html

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// iCalendar files and vCards share their syntax (RFC 2425's directory
// profile): content lines folded onto lines that begin with a space or a
// tab, grouped into components from BEGIN to END.

// dirDepth bounds how deep a file's components nest, and dirComponents
// how many it holds.
const (
	dirDepth      = 8
	dirComponents = 1 << 14
)

// beginsWith reports the head of a file whose first line begins a
// component named name, after a byte order mark and blank lines.
func beginsWith(b []byte, name string) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), " \t\r\n")
	begin := "BEGIN:" + name
	return len(b) >= len(begin) && bytes.EqualFold(b[:len(begin)], []byte(begin))
}

// dirLine is a content line: its name, in capitals, its parameters, by
// their names in capitals, a parameter given more than once its values
// joined by commas, and its value.
type dirLine struct {
	name   string
	params map[string]string
	value  string
}

// dirComponent is a component: its name, in capitals, its lines and the
// components in it.
type dirComponent struct {
	name  string
	lines []dirLine
	kids  []*dirComponent
}

// prop is the component's first line named name, false for none.
func (c *dirComponent) prop(name string) (dirLine, bool) {
	for _, l := range c.lines {
		if l.name == name {
			return l, true
		}
	}
	return dirLine{}, false
}

// text is the text value of the component's first line named name, its
// escapes undone, "" for none.
func (c *dirComponent) text(name string) string {
	l, _ := c.prop(name)
	return dirText(l.value)
}

// all are the component's lines named name, in order.
func (c *dirComponent) all(name string) []dirLine {
	var out []dirLine
	for _, l := range c.lines {
		if l.name == name {
			out = append(out, l)
		}
	}
	return out
}

// parseDirectory reads a file's components, under a root of no name:
// its lines unfolded, each component closed by its END, by the END of
// one around it, or by the end of the file. A line that is no content
// line is skipped.
func parseDirectory(b []byte) (*dirComponent, error) {
	root := &dirComponent{}
	stack := []*dirComponent{root}
	count := 0
	for _, raw := range dirUnfolded(b) {
		l, ok := dirParseLine(raw)
		if !ok {
			continue
		}
		top := stack[len(stack)-1]
		switch l.name {
		case "BEGIN":
			count++
			if count > dirComponents || len(stack) > dirDepth {
				return nil, fmt.Errorf("%w: a file of more than %d components, or nested deeper than %d", ErrUnsupported, dirComponents, dirDepth)
			}
			c := &dirComponent{name: strings.ToUpper(l.value)}
			top.kids = append(top.kids, c)
			stack = append(stack, c)
		case "END":
			name := strings.ToUpper(l.value)
			if i := slices.IndexFunc(stack[1:], func(c *dirComponent) bool { return c.name == name }); i >= 0 {
				stack = stack[:i+1]
			}
		default:
			top.lines = append(top.lines, l)
		}
	}
	return root, nil
}

// dirUnfolded are a file's logical lines: a line beginning with a space
// or a tab continues the one before it, and so does any line after a
// quoted-printable one (vCard 2.1) that ends in a soft line break, "=".
func dirUnfolded(b []byte) []string {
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

// dirParseLine reads a content line, name;param=value;...:value, a
// parameter's value quoted where it holds a colon, semicolon or comma,
// and a parameter of no name (vCard 2.1's TEL;WORK) a TYPE; false for a
// line that is none.
func dirParseLine(s string) (dirLine, bool) {
	end := strings.IndexAny(s, ";:")
	if end <= 0 {
		return dirLine{}, false
	}
	l := dirLine{name: strings.ToUpper(s[:end]), params: map[string]string{}}
	if i := strings.LastIndexByte(l.name, '.'); i >= 0 {
		l.name = l.name[i+1:]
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
				return dirLine{}, false
			}
			val, s = s[1:q+1], s[q+2:]
		} else {
			stop := strings.IndexAny(s, ";:")
			if stop < 0 {
				return dirLine{}, false
			}
			val, s = s[:stop], s[stop:]
		}
		if had, ok := l.params[key]; ok {
			val = had + "," + val
		}
		l.params[key] = val
	}
	if s == "" || s[0] != ':' {
		return dirLine{}, false
	}
	l.value = s[1:]
	return l, true
}

// dirText is a text value with its escapes (\n, \N, \, \; \\) undone.
func dirText(v string) string {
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
