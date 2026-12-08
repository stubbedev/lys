// Package plisttest writes binary property lists for tests.
package plisttest

import (
	"encoding/binary"
	"maps"
	"math"
	"slices"
	"time"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/plist"
)

// UID is a keyed archiver's reference.
type UID uint64

// Binary is v as a binary property list: nil, bool, int64, float64,
// time.Time, []byte, string (ASCII, else UTF-16), UID, []any or
// a plist.Dict (its entries in order) or map[string]any (its keys
// sorted), each object written once per
// place it appears, references a byte wide.
func Binary(v any) []byte {
	var objects [][]byte
	var add func(v any) int
	count := func(marker byte, n int) []byte {
		if n < 15 {
			return []byte{marker | intconv.Must[byte](n)}
		}
		return binary.BigEndian.AppendUint32([]byte{marker | 0xF, 0x12}, intconv.Must[uint32](n))
	}
	add = func(v any) int {
		if m, ok := v.(map[string]any); ok {
			v = sorted(m)
		}
		at := len(objects)
		objects = append(objects, nil)
		var o []byte
		switch v := v.(type) {
		case nil:
			o = []byte{0x00}
		case bool:
			o = []byte{0x08}
			if v {
				o = []byte{0x09}
			}
		case int64:
			o = binary.BigEndian.AppendUint64([]byte{0x13}, intconv.Uint64Bits(v))
		case float64:
			o = binary.BigEndian.AppendUint64([]byte{0x23}, math.Float64bits(v))
		case time.Time:
			o = binary.BigEndian.AppendUint64([]byte{0x33}, math.Float64bits(v.Sub(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)).Seconds()))
		case []byte:
			o = append(count(0x40, len(v)), v...)
		case UID:
			o = binary.BigEndian.AppendUint64([]byte{0x87}, uint64(v))
		case string:
			units := utf16.Encode([]rune(v))
			if slices.ContainsFunc(units, func(u uint16) bool { return u > 0x7F }) {
				o = count(0x60, len(units))
				for _, u := range units {
					o = binary.BigEndian.AppendUint16(o, u)
				}
			} else {
				o = append(count(0x50, len(v)), v...)
			}
		case []any:
			o = count(0xA0, len(v))
			for _, k := range v {
				o = append(o, intconv.Must[byte](add(k)))
			}
		case plist.Dict:
			o = count(0xD0, len(v))
			for _, e := range v {
				o = append(o, intconv.Must[byte](add(e.Key)))
			}
			for _, e := range v {
				o = append(o, intconv.Must[byte](add(e.Value)))
			}
		default:
			panic("plisttest: no property list value")
		}
		objects[at] = o
		return at
	}
	add(v)
	out := []byte("bplist00")
	var offsets []byte
	for _, o := range objects {
		offsets = binary.BigEndian.AppendUint32(offsets, intconv.Must[uint32](len(out)))
		out = append(out, o...)
	}
	table := len(out)
	out = append(out, offsets...)
	trailer := []byte{0, 0, 0, 0, 0, 0, 4, 1}
	trailer = binary.BigEndian.AppendUint64(trailer, intconv.Must[uint64](len(objects)))
	trailer = binary.BigEndian.AppendUint64(trailer, 0)
	trailer = binary.BigEndian.AppendUint64(trailer, intconv.Must[uint64](table))
	return append(out, trailer...)
}

// sorted is m as a dictionary of its keys in order.
func sorted(m map[string]any) plist.Dict {
	keys := slices.Sorted(maps.Keys(m))
	d := make(plist.Dict, len(keys))
	for i, k := range keys {
		d[i] = plist.Entry{Key: k, Value: m[k]}
	}
	return d
}
