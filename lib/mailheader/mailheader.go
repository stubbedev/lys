// Package mailheader reads the header of an Internet message (RFC 5322):
// field names of any printable ASCII but the colon, folded lines
// unfolded, lines ended by CRLF or a bare LF, and a line that is no
// field skipped and kept rather than failing the message.
package mailheader

import (
	"bytes"
	"errors"
	"fmt"
	"net/textproto"
)

// Max is the most bytes a header may take, its ending blank line
// included.
const Max = 256 << 10

// ErrTooLarge is a header past Max.
var ErrTooLarge = errors.New("the header is too large")

// Header is a message's header: its fields by canonical name, and the
// lines it holds that are no field, in the order they appear.
type Header struct {
	Fields  textproto.MIMEHeader
	Skipped []string
}

// IsName reports a field name: one or more bytes of printable ASCII but
// the colon (RFC 5322 ftext).
func IsName(b []byte) bool {
	if len(b) == 0 {
		return false
	}
	for _, c := range b {
		if c < '!' || c > '~' || c == ':' {
			return false
		}
	}
	return true
}

// Split reads the header at the start of raw, up to the first blank
// line or the end of raw, and returns it with the body after it.
func Split(raw []byte) (Header, []byte, error) {
	h := Header{Fields: textproto.MIMEHeader{}}
	var name string
	var value []byte
	flush := func() {
		if name != "" {
			h.Fields[name] = append(h.Fields[name], string(value))
		}
		name, value = "", nil
	}
	rest := raw
	for len(rest) > 0 {
		end := bytes.IndexByte(rest, '\n')
		next := len(rest)
		if end >= 0 {
			next = end + 1
		}
		if len(raw)-len(rest)+next > Max {
			return Header{}, nil, fmt.Errorf("%w: past %d bytes", ErrTooLarge, Max)
		}
		line := bytes.TrimSuffix(rest[:next], []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		rest = rest[next:]
		switch {
		case len(line) == 0:
			flush()
			return h, rest, nil
		case line[0] == ' ' || line[0] == '\t':
			if name == "" {
				h.Skipped = append(h.Skipped, string(line))
				continue
			}
			value = unfolded(value, trimSpace(line))
		default:
			flush()
			field, v, ok := bytes.Cut(line, []byte(":"))
			field = bytes.TrimRight(field, " \t")
			if !ok || !IsName(field) {
				h.Skipped = append(h.Skipped, string(line))
				continue
			}
			name, value = textproto.CanonicalMIMEHeaderKey(string(field)), bytes.Clone(trimSpace(v))
		}
	}
	flush()
	return h, nil, nil
}

func trimSpace(b []byte) []byte { return bytes.Trim(b, " \t") }

func unfolded(value, more []byte) []byte {
	if len(more) == 0 {
		return value
	}
	if len(value) > 0 {
		value = append(value, ' ')
	}
	return append(value, more...)
}
