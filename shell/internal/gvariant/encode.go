package gvariant

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// Tuple is a tuple's members, for Encode.
type Tuple []any

// Encode serializes v as typ, the mirror of New's reading: arrays and
// tuples with their framing offsets, of u (uint32) and s (string)
// leaves; an array's value is a []any, a tuple's a Tuple.
func Encode(typ string, v any) ([]byte, error) {
	if typ == "" {
		return nil, errors.New("gvariant: encoding no type")
	}
	switch typ[0] {
	case 'u':
		u, ok := v.(uint32)
		if !ok {
			return nil, fmt.Errorf("gvariant: a %T for u", v)
		}
		return binary.LittleEndian.AppendUint32(nil, u), nil
	case 's':
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("gvariant: a %T for s", v)
		}
		return append([]byte(s), 0), nil
	case 'a':
		elem := typ[1:]
		items, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("gvariant: a %T for %s", v, typ)
		}
		var body []byte
		var ends []int
		_, fixed := fixedSize(elem)
		for _, it := range items {
			b, err := Encode(elem, it)
			if err != nil {
				return nil, err
			}
			body = append(pad(body, alignment(elem)), b...)
			ends = append(ends, len(body))
		}
		if fixed {
			return body, nil
		}
		return frame(body, ends), nil
	case '(':
		ms := members(typ)
		fields, ok := v.(Tuple)
		if !ok || len(fields) != len(ms) {
			return nil, fmt.Errorf("gvariant: a %T of %d members for %s", v, len(fields), typ)
		}
		var body []byte
		var ends []int
		for i, m := range ms {
			b, err := Encode(m, fields[i])
			if err != nil {
				return nil, err
			}
			body = append(pad(body, alignment(m)), b...)
			if _, fixed := fixedSize(m); !fixed && i != len(ms)-1 {
				ends = append(ends, len(body))
			}
		}
		for i, j := 0, len(ends)-1; i < j; i, j = i+1, j-1 {
			ends[i], ends[j] = ends[j], ends[i]
		}
		return frame(body, ends), nil
	}
	return nil, fmt.Errorf("gvariant: encoding %s, which it does not", typ)
}

// pad is b padded with zeros to a multiple of a.
func pad(b []byte, a int) []byte {
	for len(b)%a != 0 {
		b = append(b, 0)
	}
	return b
}

// frame appends the framing offsets, picking the smallest width that
// addresses the framed whole.
func frame(body []byte, ends []int) []byte {
	if len(ends) == 0 {
		return body
	}
	for o := 1; ; o *= 2 {
		if offsetSize(len(body)+o*len(ends)) != o {
			continue
		}
		out := append([]byte{}, body...)
		for _, e := range ends {
			buf := binary.LittleEndian.AppendUint64(nil, uint64(e)) //nolint:gosec // an offset within the encoded value
			out = append(out, buf[:o]...)
		}
		return out
	}
}
