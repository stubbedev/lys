package plist

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// IsXML reports the head of an XML property list: its first element,
// after the declaration, the doctype and comments, is a plist element.
func IsXML(head []byte) bool {
	d := xml.NewDecoder(bytes.NewReader(head))
	d.Strict = false
	for {
		tok, err := d.Token()
		if err != nil {
			return false
		}
		if se, ok := tok.(xml.StartElement); ok {
			return se.Name.Local == "plist"
		}
	}
}

// ParseXML reads an XML property list's top object, as Parse reads a
// binary one's: nil for an empty plist element, a bool, an int64, a
// float64, a time.Time, []byte, a string, []any or a Dict. It
// holds what it reads to the same depth and count as Parse.
func ParseXML(b []byte) (any, error) {
	p := &xmlParser{d: xml.NewDecoder(bytes.NewReader(b))}
	for {
		tok, err := p.d.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: no plist element: %w", ErrInvalid, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		if se.Name.Local != "plist" {
			return nil, fmt.Errorf("%w: a %s element where the plist element belongs", ErrInvalid, se.Name.Local)
		}
		v, end, err := p.next(0)
		if err != nil || end {
			return nil, err
		}
		return v, nil
	}
}

// xmlParser reads an XML property list's values.
type xmlParser struct {
	d      *xml.Decoder
	visits int
}

// next reads the next value, depth containers deep, or reports the end
// of the element it lies in.
func (p *xmlParser) next(depth int) (any, bool, error) {
	for {
		tok, err := p.d.Token()
		if err != nil {
			return nil, false, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return nil, true, nil
		case xml.StartElement:
			v, err := p.value(t.Name.Local, depth)
			return v, false, err
		}
	}
}

// value reads the value of the element named name just begun.
func (p *xmlParser) value(name string, depth int) (any, error) {
	p.visits++
	if p.visits > maxVisits || depth > maxDepth {
		return nil, fmt.Errorf("%w: more than %d objects, or nested deeper than %d", ErrInvalid, maxVisits, maxDepth)
	}
	switch name {
	case "dict":
		return p.dict(depth)
	case "array":
		out := []any{}
		for {
			v, end, err := p.next(depth + 1)
			if err != nil {
				return nil, err
			}
			if end {
				return out, nil
			}
			out = append(out, v)
		}
	case "true", "false":
		if err := p.d.Skip(); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		return name == "true", nil
	}
	text, err := p.text()
	if err != nil {
		return nil, err
	}
	switch name {
	case "string":
		return text, nil
	case "integer":
		text = strings.TrimSpace(text)
		if n, err := strconv.ParseInt(text, 0, 64); err == nil {
			return n, nil
		}
		n, err := strconv.ParseUint(text, 0, 64)
		if err != nil {
			return nil, fmt.Errorf("%w: the integer %q", ErrInvalid, text)
		}
		return int64(n), nil //nolint:gosec // an unsigned 64-bit integer as its bits, as Parse has it
	case "real":
		f, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		if err != nil {
			return nil, fmt.Errorf("%w: the real %q", ErrInvalid, text)
		}
		return f, nil
	case "date":
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(text))
		if err != nil {
			return nil, fmt.Errorf("%w: the date %q", ErrInvalid, text)
		}
		return t.UTC(), nil
	case "data":
		b, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, strings.NewReader(strings.Join(strings.Fields(text), ""))))
		if err != nil {
			return nil, fmt.Errorf("%w: data that is no base64: %w", ErrInvalid, err)
		}
		return b, nil
	}
	return nil, fmt.Errorf("%w: a %s element", ErrInvalid, name)
}

// dict reads a dictionary's keys and values, in order.
func (p *xmlParser) dict(depth int) (Dict, error) {
	out := Dict{}
	for {
		tok, err := p.d.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.EndElement:
			return out, nil
		case xml.StartElement:
			if t.Name.Local != "key" {
				return nil, fmt.Errorf("%w: a %s element where a dictionary's key belongs", ErrInvalid, t.Name.Local)
			}
			key, err := p.text()
			if err != nil {
				return nil, err
			}
			v, end, err := p.next(depth + 1)
			if err != nil {
				return nil, err
			}
			if end {
				return nil, fmt.Errorf("%w: the key %q of no value", ErrInvalid, key)
			}
			out = append(out, Entry{Key: key, Value: v})
		}
	}
}

// text is the character data of the element just begun, to its end.
func (p *xmlParser) text() (string, error) {
	var b strings.Builder
	for {
		tok, err := p.d.Token()
		if err != nil {
			return "", fmt.Errorf("%w: %w", ErrInvalid, err)
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			return b.String(), nil
		case xml.StartElement:
			return "", fmt.Errorf("%w: a %s element inside a value", ErrInvalid, t.Name.Local)
		}
	}
}
