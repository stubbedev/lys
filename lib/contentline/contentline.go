// Package contentline reads and writes the syntax iCalendar files and vCards
// share (RFC 2425's directory profile): content lines folded onto lines that
// begin with a space or a tab, grouped into components from BEGIN to END.
// What it reads it writes again: every line, parameter and group, known or not.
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
	// ErrUnclosed is a component whose END never came.
	ErrUnclosed = errors.New("component without its END")
	// ErrStray is an END that closes nothing, or a line outside any component.
	ErrStray = errors.New("content line outside its component")
)

// MaxDepth bounds how deep a file's components nest, and maxComponents how many
// it holds.
const (
	MaxDepth      = 8
	maxComponents = 1 << 17
)

const (
	beginName     = "BEGIN"
	endName       = "END"
	byteOrderMark = "\uFEFF"
)

// Begins reports the head of a file whose first line begins a
// component named name, after a byte order mark and blank lines.
func Begins(b []byte, name string) bool {
	b = bytes.TrimLeft(bytes.TrimPrefix(b, []byte(byteOrderMark)), " \t\r\n")
	begin := beginName + ":" + name
	return len(b) >= len(begin) && bytes.EqualFold(b[:len(begin)], []byte(begin))
}

// Param is a parameter of a line: its name, in capitals, and its values.
type Param struct {
	Name   string
	Values []string
}

// Line is a content line: the group it is in (vCard's item1.EMAIL), "" for
// none, its name, in capitals, its parameters in the order given, and its
// value, its escapes kept. A line that is no content line has no name, and is
// its value.
type Line struct {
	Group, Name string
	Params      []Param
	Value       string

	kept *kept
}

// kept is how a file had a line, and what the line was then.
type kept struct {
	line Line
	text string
}

// Original is l as its file had it, false for one that is of none or that was
// changed since.
func (l Line) Original() (string, bool) {
	if l.kept == nil || !l.Equal(l.kept.line) {
		return "", false
	}
	return l.kept.text, true
}

// Reads is m, what l says in another way: it is written as the file had l until
// it is changed.
func (l Line) Reads(m Line) Line {
	m.kept = nil
	if text, ok := l.Original(); ok {
		m.kept = &kept{line: m, text: text}
	}
	return m
}

// Param is the values of the line's parameters named name, joined by commas,
// "" for none.
func (l Line) Param(name string) string {
	out, found := "", false
	for _, p := range l.Params {
		if p.Name != name {
			continue
		}
		value := strings.Join(p.Values, ",")
		if found {
			value = out + "," + value
		}
		out, found = value, true
	}
	return out
}

// WithParam is the line with name's values made values, in the place of its
// first parameter of that name; without the parameter for no values.
func (l Line) WithParam(name string, values ...string) Line {
	at := slices.IndexFunc(l.Params, func(p Param) bool { return p.Name == name })
	params := slices.DeleteFunc(slices.Clone(l.Params), func(p Param) bool { return p.Name == name })
	if len(values) > 0 {
		if at < 0 {
			at = len(params)
		}
		params = slices.Insert(params, at, Param{Name: name, Values: values})
	}
	l.Params = params
	return l
}

// Equal reports a line of the same group, name, parameters and value.
func (l Line) Equal(m Line) bool {
	return l.Group == m.Group && l.Name == m.Name && l.Value == m.Value &&
		slices.EqualFunc(l.Params, m.Params, func(a, b Param) bool { return a.Name == b.Name && slices.Equal(a.Values, b.Values) })
}

// Component is a component: its name, in capitals, its lines and the
// components in it. Its lines come before its components where it is written.
type Component struct {
	Name  string
	Lines []Line
	Kids  []*Component

	// begin and end are its first and last line as its file had them, and
	// brk what ended them; at and to are where in the file it was.
	begin, end, brk string
	at, to          int
}

// Span is where in the file ParseKept read the component begins and ends.
func (c *Component) Span() (at, to int) { return c.at, c.to }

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

// Named are the components in it named name, in order.
func (c *Component) Named(name string) []*Component {
	var out []*Component
	for _, k := range c.Kids {
		if k.Name == name {
			out = append(out, k)
		}
	}
	return out
}

// Set makes lines the component's lines named name, in the place of the first
// it had, or at its end; none takes them away.
func (c *Component) Set(name string, lines ...Line) {
	named := func(l Line) bool { return l.Name == name }
	at := slices.IndexFunc(c.Lines, named)
	c.Lines = slices.DeleteFunc(c.Lines, named)
	if at < 0 {
		at = len(c.Lines)
	}
	c.Lines = slices.Insert(c.Lines, at, lines...)
}

// SetText makes text the text value of the component's first line named name,
// as SetValue does.
func (c *Component) SetText(name, text string) {
	if c.Text(name) != text {
		c.SetValue(name, Escape(text))
	}
}

// SetValue makes value that of the component's first line named name, its
// parameters kept, or of a new one; "" takes away every line of that name.
func (c *Component) SetValue(name, value string) {
	if value == "" {
		c.Set(name)
		return
	}
	at := slices.IndexFunc(c.Lines, func(l Line) bool { return l.Name == name })
	if at < 0 {
		c.Lines = append(c.Lines, Line{Name: name, Value: value})
		return
	}
	c.Lines[at].Value = value
}

// Clone is a copy that shares nothing Set or a change of Kids writes to.
func (c *Component) Clone() *Component {
	out := &Component{Name: c.Name, Lines: slices.Clone(c.Lines), begin: c.begin, end: c.end, brk: c.brk, at: c.at, to: c.to}
	if c.Kids != nil {
		out.Kids = make([]*Component, len(c.Kids))
		for i, k := range c.Kids {
			out.Kids[i] = k.Clone()
		}
	}
	return out
}

// Fault is what a file has wrong that did not keep the rest from being read:
// the component it is in, and ErrMalformed, ErrUnclosed or ErrStray.
type Fault struct {
	In  *Component
	Err error
}

// Parse reads a file's components, under a root of no name:
// its lines unfolded, each component closed by its END, by the END of
// one around it, or by the end of the file. What is wrong with it is told of
// in the faults; a line that is no content line is kept, without a name.
func Parse(b []byte) (*Component, []Fault, error) { return parse(string(b), false) }

// ParseKept is Parse that has the components written again as the file had
// them: a line nobody changed is written byte for byte as it was, and a new one
// ends as those of the file do.
func ParseKept(b []byte) (*Component, []Fault, error) { return parse(string(b), true) }

func parse(data string, keep bool) (*Component, []Fault, error) {
	root := &Component{}
	stack := []*Component{root}
	var faults []Fault
	unclosed := func(open []*Component) {
		for _, c := range open {
			faults = append(faults, Fault{c, fmt.Errorf("%w: %s", ErrUnclosed, c.Name)})
		}
	}
	count := 0
	for _, whole := range unfold(data) {
		raw := strings.TrimLeft(whole.text, " \t\r"+byteOrderMark)
		if quotedHead(raw) {
			raw = strings.TrimRight(raw, "=\r")
		}
		if raw == "" {
			continue
		}
		top := stack[len(stack)-1]
		l, err := ParseLine(raw)
		structural := err == nil && (l.Name == beginName || l.Name == endName)
		name := ""
		if structural {
			name = strings.ToUpper(strings.TrimSpace(l.Value))
			if !isToken(name) {
				structural, err = false, fmt.Errorf("%w: no component is named in %q", ErrMalformed, raw)
			}
		}
		switch {
		case err != nil:
			faults = append(faults, Fault{top, err})
			top.Lines = append(top.Lines, whole.keeps(Line{Value: raw}, keep))
		case structural && l.Name == beginName:
			count++
			if count > maxComponents || len(stack) > MaxDepth {
				return nil, nil, fmt.Errorf("%w: a file of more than %d components, or nested deeper than %d", ErrTooLarge, maxComponents, MaxDepth)
			}
			c := &Component{Name: name}
			if keep {
				c.begin, c.brk, c.at, c.to = whole.source, lineBreak(whole.source), whole.at, len(data)
			}
			top.Kids = append(top.Kids, c)
			stack = append(stack, c)
		case structural:
			i := len(stack) - 1
			for i > 0 && stack[i].Name != name {
				i--
			}
			if i == 0 {
				faults = append(faults, Fault{top, fmt.Errorf("%w: %s", ErrStray, raw)})
				continue
			}
			unclosed(stack[i+1:])
			if keep {
				stack[i].end = whole.source
				for _, c := range stack[i:] {
					c.to = whole.at + len(whole.source)
				}
			}
			stack = stack[:i]
		default:
			if top == root {
				faults = append(faults, Fault{top, fmt.Errorf("%w: %s", ErrStray, raw)})
			}
			top.Lines = append(top.Lines, whole.keeps(l, keep))
		}
	}
	unclosed(stack[1:])
	return root, faults, nil
}

// QuotedPrintable is the encoding vCard 2.1 gives a value whose lines it
// breaks softly.
const QuotedPrintable = "QUOTED-PRINTABLE"

// The properties and parameters that calendars and contacts both have:
// ParamEncoding names a value's encoding, ParamType is what a parameter without
// a name is, and ParamValue names the type of a value.
const (
	PropVersion    = "VERSION"
	PropProduct    = "PRODID"
	PropCategories = "CATEGORIES"
	ParamEncoding  = "ENCODING"
	ParamType      = "TYPE"
	ParamValue     = "VALUE"
)

// DateTimeLayout is how both write a day and its time, and StampLayout a moment,
// which is in UTC.
const (
	DateTimeLayout = "20060102T150405"
	StampLayout    = DateTimeLayout + "Z"
)

// QuotedPrintable reports a value encoded as quoted-printable.
func (l Line) QuotedPrintable() bool {
	return strings.EqualFold(l.Param(ParamEncoding), QuotedPrintable)
}

// Base64 reports a value encoded in base64, as vCard 2.1 or 3.0 name it.
func (l Line) Base64() bool {
	encoding := l.Param(ParamEncoding)
	return strings.EqualFold(encoding, "B") || strings.EqualFold(encoding, "BASE64")
}

// quotedHead reports a logical line that says it is quoted-printable before
// its first colon.
func quotedHead(text string) bool {
	head, _, _ := strings.Cut(text, ":")
	return strings.Contains(strings.ToUpper(head), QuotedPrintable)
}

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

// takes adds raw to the line if it continues it, and reports whether it did:
// a quoted-printable line that ended in a soft line break, "=", any line
// continues; any other, one that begins with a space or a tab, or an empty
// one, which adds nothing.
func (l *logicalLine) takes(raw string) bool {
	switch {
	case l.quoted && bytes.HasSuffix(l.text, []byte{'='}):
		l.text = l.text[:len(l.text)-1]
		l.add(raw)
	case raw == "":
	case raw[0] == ' ' || raw[0] == '\t':
		l.add(raw[1:])
	default:
		return false
	}
	return true
}

// unfolded is a logical line: its text, and what the file has for it, from at.
type unfolded struct {
	text, source string
	at           int
}

// keeps is l, read from u, with what the file has for it if keep.
func (u unfolded) keeps(l Line, keep bool) Line {
	if keep {
		l.kept = &kept{line: l, text: u.source}
	}
	return l
}

const crlf = "\r\n"

// lineBreak is what ends the first line of source.
func lineBreak(source string) string {
	line, _, ok := strings.Cut(source, "\n")
	if ok && !strings.HasSuffix(line, "\r") {
		return "\n"
	}
	return crlf
}

// unfold is data's logical lines, its empty ones left out.
func unfold(data string) []unfolded {
	var lines []unfolded
	var cur logicalLine
	pos := len(data) - len(strings.TrimLeft(data, crlf))
	from, open := pos, false
	take := func() {
		lines = append(lines, unfolded{text: string(cur.text), source: data[from:pos], at: from})
	}
	for whole := range strings.Lines(data[pos:]) {
		raw := strings.TrimRight(whole, crlf)
		if open {
			if cur.takes(raw) {
				pos += len(whole)
				continue
			}
			take()
		}
		from = pos
		cur, open = logicalLine{text: cur.text[:0]}, true
		cur.add(raw)
		pos += len(whole)
	}
	if open {
		take()
	}
	return lines
}

// isToken reports what names a property, a parameter or a component: visible
// ASCII but for the marks that part a line.
func isToken(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return r <= ' ' || r >= 0x7f || strings.ContainsRune(`";:=,`, r)
	})
}

// ParseLine reads a logical line, group.name;param=value,value;...:value, a
// parameter's value quoted where it holds a colon, semicolon or comma, its
// escapes (RFC 6868) undone, and a parameter of no name (vCard 2.1's TEL;WORK)
// a TYPE, or the ENCODING it names.
func ParseLine(line string) (Line, error) {
	malformed := func(why string) (Line, error) {
		return Line{}, fmt.Errorf("%w: %s in %q", ErrMalformed, why, line)
	}
	end := strings.IndexAny(line, ";:")
	if end <= 0 {
		return malformed("no property name")
	}
	var l Line
	l.Name = line[:end]
	if dot := strings.LastIndexByte(l.Name, '.'); dot >= 0 {
		l.Group, l.Name = l.Name[:dot], l.Name[dot+1:]
	}
	if !isToken(l.Name) || l.Group != "" && !isToken(l.Group) {
		return malformed("no property name")
	}
	l.Name = strings.ToUpper(l.Name)
	rest := line[end:]
	for strings.HasPrefix(rest, ";") {
		rest = rest[1:]
		p := Param{}
		if eq := strings.IndexAny(rest, "=;:"); eq >= 0 && rest[eq] == '=' {
			p.Name, rest = strings.ToUpper(rest[:eq]), rest[eq+1:]
			if !isToken(p.Name) {
				return malformed("a parameter without a name")
			}
		}
		for {
			var value string
			if quoted, ok := strings.CutPrefix(rest, `"`); ok {
				if value, rest, ok = strings.Cut(quoted, `"`); !ok {
					return malformed("an unterminated quote")
				}
			} else {
				stop := strings.IndexAny(rest, ",;:")
				if stop < 0 {
					return malformed("no value")
				}
				value, rest = rest[:stop], rest[stop:]
			}
			p.Values = append(p.Values, paramText(value))
			more, ok := strings.CutPrefix(rest, ",")
			if !ok {
				break
			}
			rest = more
		}
		if p.Name == "" {
			p.Name = ParamType
			if encodes(p.Values[0]) {
				p.Name = ParamEncoding
			}
		}
		l.Params = append(l.Params, p)
	}
	value, ok := strings.CutPrefix(rest, ":")
	if !ok {
		return malformed("no value")
	}
	l.Value = value
	return l, nil
}

// encodes reports the name of an encoding, which vCard 2.1 gives bare.
func encodes(name string) bool {
	return slices.ContainsFunc([]string{QuotedPrintable, "BASE64", "7BIT", "8BIT"}, func(e string) bool { return strings.EqualFold(e, name) })
}

// paramText is a parameter's value with its escapes (RFC 6868) undone.
func paramText(v string) string {
	if !strings.Contains(v, "^") {
		return v
	}
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		if v[i] == '^' && i+1 < len(v) {
			if at := strings.IndexByte("n'^", v[i+1]); at >= 0 {
				b.WriteByte("\n\"^"[at])
				i++
				continue
			}
		}
		b.WriteByte(v[i])
	}
	return b.String()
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

// Escape is text as a text value, what Text undoes.
func Escape(text string) string {
	if !strings.ContainsAny(text, "\\;,\r\n") {
		return text
	}
	return strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\n`, `\`, `\\`, ";", `\;`, ",", `\,`).Replace(text)
}

// Split is a value's parts at each sep not escaped, each as Text has it: a
// list's at its commas, a structured value's at its semicolons.
func Split(v string, sep byte) []string {
	var parts []string
	from := 0
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '\\':
			i++
		case sep:
			parts = append(parts, Text(v[from:i]))
			from = i + 1
		}
	}
	return append(parts, Text(v[from:]))
}

// Join is parts as a value Split parts again at each sep.
func Join(parts []string, sep byte) string {
	escaped := make([]string, len(parts))
	for i, p := range parts {
		escaped[i] = Escape(p)
	}
	return strings.Join(escaped, string(sep))
}
