package contentline

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// foldedOctets is how long a line is written before it is folded, without its
// line break.
const foldedOctets = 75

// Encode is the component as a file has it, its lines folded and ended by
// CRLF; a component of no name is but what it holds.
func (c *Component) Encode() []byte { return c.Append(nil) }

// Append adds the component to b, as Encode has it.
func (c *Component) Append(b []byte) []byte {
	if c.Name != "" {
		b = append(b, beginName+":"+c.Name+"\r\n"...)
	}
	for _, l := range c.Lines {
		b = l.append(b)
	}
	for _, k := range c.Kids {
		b = k.Append(b)
	}
	if c.Name != "" {
		b = append(b, endName+":"+c.Name+"\r\n"...)
	}
	return b
}

func (l Line) append(b []byte) []byte {
	from := len(b)
	if l.Group != "" {
		b = append(append(b, l.Group...), '.')
	}
	b = append(b, l.Name...)
	for _, p := range l.Params {
		b = append(append(append(b, ';'), p.Name...), '=')
		for i, v := range p.Values {
			if i > 0 {
				b = append(b, ',')
			}
			b = appendParam(b, v)
		}
	}
	if l.Name != "" {
		b = append(b, ':')
	}
	b = append(b, unbroken(l.Value)...)
	return appendFolded(b[:from], b[from:])
}

// unbroken is a value with a line break written as text has it, which would
// otherwise begin another line.
func unbroken(v string) string {
	if !strings.Contains(v, "\n") {
		return v
	}
	return strings.ReplaceAll(strings.ReplaceAll(v, "\r\n", "\n"), "\n", `\n`)
}

// appendParam adds a parameter's value, escaped as RFC 6868 has it and quoted
// where it holds what would end it.
func appendParam(b []byte, v string) []byte {
	quoted := strings.ContainsAny(v, ",;:")
	if quoted {
		b = append(b, '"')
	}
	for i := range len(v) {
		switch v[i] {
		case '\n':
			b = append(b, "^n"...)
		case '"':
			b = append(b, "^'"...)
		case '^':
			b = append(b, '^')
			if i+1 < len(v) && strings.IndexByte("n'^\"\n", v[i+1]) >= 0 {
				b = append(b, '^')
			}
		default:
			b = append(b, v[i])
		}
	}
	if quoted {
		b = append(b, '"')
	}
	return b
}

// appendFolded adds line, folded and ended, to b, whose memory line may lie
// after. A line is not broken within a character, nor after what its reader
// takes from its end: a carriage return, and a quoted-printable line's "=".
func appendFolded(b, line []byte) []byte {
	if len(line) <= foldedOctets {
		return append(append(b, line...), "\r\n"...)
	}
	line = bytes.Clone(line)
	head, _, _ := bytes.Cut(line, []byte{':'})
	quoted := quotedHead(string(head))
	breaks := func(i int) bool {
		return line[i-1] != '\r' && (!quoted || line[i-1] != '=') && !splitsRune(line, i)
	}
	room := foldedOctets
	for len(line) > room {
		at := room
		for at > 1 && !breaks(at) {
			at--
		}
		if at == 1 {
			for at = room; at < len(line) && !breaks(at); {
				at++
			}
		}
		b = append(append(b, line[:at]...), "\r\n"...)
		if line = line[at:]; len(line) == 0 {
			return b
		}
		b = append(b, ' ')
		room = foldedOctets - 1
	}
	return append(append(b, line...), "\r\n"...)
}

// splitsRune reports a character of line that begins before i and ends after.
func splitsRune(line []byte, i int) bool {
	for from := i - 1; from >= max(0, i-utf8.UTFMax+1); from-- {
		if utf8.RuneStart(line[from]) {
			_, size := utf8.DecodeRune(line[from:])
			return from+size > i
		}
	}
	return false
}
