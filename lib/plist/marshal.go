package plist

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"
)

// ErrTooLarge is a value whose XML runs past the bound it is written to.
var ErrTooLarge = errors.New("plist: the property list's XML is too large")

// xmlHeader is the head Apple's tools write an XML property list with.
const xmlHeader = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
`

// MarshalXML writes v, a value Parse or ParseXML reads, as an XML
// property list as Apple's tools write one: tab indented, a
// dictionary's keys in order (Go's maps keep none), data as base64 and a
// UID as the dictionary of its CF$UID. Its XML is held to limit bytes
// (ErrTooLarge), as a binary list's objects referred to from many places
// are written at each. A nil, which XML has no form for, and a string of
// a character XML cannot hold, are invalid.
func MarshalXML(v any, limit int) ([]byte, error) {
	w := &xmlWriter{limit: limit}
	w.buf.WriteString(xmlHeader)
	if err := w.value(v, 0); err != nil {
		return nil, err
	}
	w.buf.WriteString("</plist>\n")
	if w.buf.Len() > limit {
		return nil, fmt.Errorf("%w: past %d bytes", ErrTooLarge, limit)
	}
	return w.buf.Bytes(), nil
}

// xmlWriter writes a property list's XML, to at most limit bytes.
type xmlWriter struct {
	buf   bytes.Buffer
	limit int
}

// line writes s on a line of its own, depth tabs in.
func (w *xmlWriter) line(depth int, s string) error {
	for range depth {
		w.buf.WriteByte('\t')
	}
	w.buf.WriteString(s)
	w.buf.WriteByte('\n')
	if w.buf.Len() > w.limit {
		return fmt.Errorf("%w: past %d bytes", ErrTooLarge, w.limit)
	}
	return nil
}

// escaped is s as XML character data; a string of a character XML 1.0
// cannot hold, or that is no UTF-8, is invalid.
func escaped(s string) (string, error) {
	if !utf8.ValidString(s) {
		return "", fmt.Errorf("%w: a string %q that is no UTF-8", ErrInvalid, s)
	}
	var b bytes.Buffer
	for _, r := range s {
		if !xmlChar(r) {
			return "", fmt.Errorf("%w: a string holding %U, which XML cannot", ErrInvalid, r)
		}
		switch r {
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '&':
			b.WriteString("&amp;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String(), nil
}

// xmlChar reports a character XML 1.0 holds (its Char production).
func xmlChar(r rune) bool {
	return r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF
}

// value writes v depth tabs in.
func (w *xmlWriter) value(v any, depth int) error {
	switch v := v.(type) {
	case map[string]any:
		if len(v) == 0 {
			return w.line(depth, "<dict/>")
		}
		if err := w.line(depth, "<dict>"); err != nil {
			return err
		}
		for _, k := range slices.Sorted(maps.Keys(v)) {
			key, err := escaped(k)
			if err != nil {
				return err
			}
			if err := w.line(depth+1, "<key>"+key+"</key>"); err != nil {
				return err
			}
			if err := w.value(v[k], depth+1); err != nil {
				return err
			}
		}
		return w.line(depth, "</dict>")
	case []any:
		if len(v) == 0 {
			return w.line(depth, "<array/>")
		}
		if err := w.line(depth, "<array>"); err != nil {
			return err
		}
		for _, e := range v {
			if err := w.value(e, depth+1); err != nil {
				return err
			}
		}
		return w.line(depth, "</array>")
	case string:
		s, err := escaped(v)
		if err != nil {
			return err
		}
		return w.line(depth, "<string>"+s+"</string>")
	case int64:
		return w.line(depth, "<integer>"+strconv.FormatInt(v, 10)+"</integer>")
	case float64:
		return w.line(depth, "<real>"+realText(v)+"</real>")
	case bool:
		if v {
			return w.line(depth, "<true/>")
		}
		return w.line(depth, "<false/>")
	case time.Time:
		return w.line(depth, "<date>"+v.UTC().Format("2006-01-02T15:04:05Z")+"</date>")
	case []byte:
		return w.data(v, depth)
	case UID:
		return w.value(map[string]any{"CF$UID": int64(v)}, depth) //nolint:gosec // a UID's bits, as Apple writes them
	case nil:
		return fmt.Errorf("%w: a null, which XML has no form for", ErrInvalid)
	}
	return fmt.Errorf("%w: a value of type %T", ErrInvalid, v)
}

// realText is a real as Apple writes one: its shortest exact decimal, and
// nan, +infinity and -infinity by name.
func realText(f float64) string {
	switch {
	case math.IsNaN(f):
		return "nan"
	case math.IsInf(f, 1):
		return "+infinity"
	case math.IsInf(f, -1):
		return "-infinity"
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// dataLine is how many base64 characters a line of data holds.
const dataLine = 68

// data writes bytes as base64 in lines of dataLine characters.
func (w *xmlWriter) data(b []byte, depth int) error {
	if err := w.line(depth, "<data>"); err != nil {
		return err
	}
	s := base64.StdEncoding.EncodeToString(b)
	for len(s) > 0 {
		n := min(len(s), dataLine)
		if err := w.line(depth, s[:n]); err != nil {
			return err
		}
		s = s[n:]
	}
	return w.line(depth, "</data>")
}
