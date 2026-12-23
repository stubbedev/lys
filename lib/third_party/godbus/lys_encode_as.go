package dbus

import (
	"reflect"
	"strings"
)

// encodeAs encodes v as the type sig names (lys-lib patch). decode
// returns a struct as []any, so a decoded struct inside a Variant
// encoded by its Go type became an array of variants under a struct
// signature, a malformed message the bus answers by disconnecting the
// sender. Following the Variant's signature re-encodes what decode
// produced to the same wire form; values with no struct in their
// signature take the ordinary path.
func (enc *encoder) encodeAs(v reflect.Value, sig string, depth int) {
	checkDepth(depth)
	// An element of a decoded struct is an interface; the signature, not
	// the Go type, says what it is (a bare interface would encode as a
	// variant).
	for v.Kind() == reflect.Interface && !v.IsNil() {
		v = v.Elem()
	}
	if !strings.ContainsRune(sig, '(') {
		enc.encode(v, depth)
		return
	}
	switch {
	case sig[0] == '(' && v.Kind() == reflect.Slice && v.Type().Elem().Kind() == reflect.Interface:
		enc.align(8)
		fields, i := sig[1:len(sig)-1], 0
		for fields != "" {
			err, rem := validSingle(fields, depthCounter{})
			if err != nil {
				panic(err)
			}
			if i >= v.Len() {
				panic(FormatError("struct value has fewer fields than its signature " + sig))
			}
			enc.encodeAs(v.Index(i), fields[:len(fields)-len(rem)], depth+1)
			fields, i = rem, i+1
		}
		if i != v.Len() {
			panic(FormatError("struct value has more fields than its signature " + sig))
		}
	case sig[0] == 'a' && sig[1] == '{' && v.Kind() == reflect.Map:
		vsig := sig[3 : len(sig)-1]
		a := enc.openArray(8)
		for entry := v.MapRange(); entry.Next(); {
			enc.align(8)
			enc.encode(entry.Key(), depth+2)
			enc.encodeAs(entry.Value(), vsig, depth+2)
		}
		enc.closeArray(a)
	case sig[0] == 'a' && (v.Kind() == reflect.Slice || v.Kind() == reflect.Array):
		elem := sig[1:]
		a := enc.openArray(sigAlignment(elem))
		for i := range v.Len() {
			enc.encodeAs(v.Index(i), elem, depth+1)
		}
		enc.closeArray(a)
	default:
		enc.encode(v, depth)
	}
}

// sigAlignment is the wire alignment of a single complete type.
func sigAlignment(sig string) int {
	switch sig[0] {
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 's', 'o', 'a', 'h':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	}
	return 1
}
