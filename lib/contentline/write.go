package contentline

import (
	"bytes"
	"cmp"
	"strings"
	"unicode/utf8"
)

// Sent is a file as servers take one, each of its lines ended by CRLF.
func Sent(file string) []byte {
	return []byte(strings.ReplaceAll(strings.ReplaceAll(file, crlf, "\n"), "\n", crlf))
}

// foldedOctets is how long a line is written before it is folded, without its
// line break.
const foldedOctets = 75

// Encode is the component as a file has it, its lines folded and ended by
// CRLF; a component of no name is but what it holds.
func (c *Component) Encode() []byte { return c.Append(nil) }

// Append adds the component to b, as Encode has it.
func (c *Component) Append(b []byte) []byte {
	brk := cmp.Or(c.brk, crlf)
	b = c.appendEdge(b, c.begin, beginName, brk)
	for _, l := range c.Lines {
		if text, ok := l.Original(); ok {
			b = appendEnded(b, text, brk)
			continue
		}
		from := len(b)
		if b = l.append(b); brk != crlf {
			b = append(b[:from], bytes.ReplaceAll(b[from:], []byte(crlf), []byte(brk))...)
		}
	}
	for _, k := range c.Kids {
		b = k.Append(b)
	}
	return c.appendEdge(b, c.end, endName, brk)
}

// appendEdge adds the line that begins or ends c, as its file had it where it
// is of one.
func (c *Component) appendEdge(b []byte, kept, name, brk string) []byte {
	switch {
	case c.Name == "":
		return b
	case kept == "":
		kept = name + ":" + c.Name
	}
	return appendEnded(b, kept, brk)
}

// appendEnded adds text, ended by brk where it has no end of its own.
func appendEnded(b []byte, text, brk string) []byte {
	b = append(b, text...)
	if !strings.HasSuffix(text, "\n") {
		b = append(b, brk...)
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
// after. A line is not broken within a character, nor after a carriage return,
// which its reader takes from its end. The value of a quoted-printable one is
// broken softly, by a "=", and not within an octet.
func appendFolded(b, line []byte) []byte {
	if len(line) <= foldedOctets {
		return append(append(b, line...), crlf...)
	}
	line = bytes.Clone(line)
	head, _, _ := bytes.Cut(line, []byte{':'})
	quoted, valued := quotedHead(string(head)), len(head)+1
	breaks := func(i int) bool {
		if quoted && (line[i-1] == '=' || i > 1 && line[i-2] == '=') {
			return false
		}
		return line[i-1] != '\r' && !splitsRune(line, i)
	}
	room := foldedOctets
	for len(line) > room {
		soft := quoted && room > valued
		most := room
		if soft {
			most--
		}
		at := most
		for at > 1 && !breaks(at) {
			at--
		}
		if at == 1 {
			for at = most; at < len(line) && !breaks(at); {
				at++
			}
		}
		if at == len(line) {
			break
		}
		b, line, valued = append(b, line[:at]...), line[at:], valued-at
		if soft {
			b, room = append(b, "="+crlf...), foldedOctets
		} else {
			b, room = append(b, crlf+" "...), foldedOctets-1
		}
	}
	return append(append(b, line...), crlf...)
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
