package dbus

import (
	"encoding/binary"
	"io"
	"math"
	"reflect"
	"unsafe"

	"github.com/stubbedev/memory-go"
)

// A decoder decodes values in the D-Bus wire format from in (lys-lib
// patch: from a message already received, where upstream read each value
// from an io.Reader). in is a buffer that is used again, so whatever a
// decoded value holds of it is a copy.
type decoder struct {
	in    []byte
	order binary.ByteOrder
	pos   int
	fds   []int

	// lys-lib patch (lys_received_fds.go): which of fds the body has
	// referenced, and the duplicates made for the references to one
	// after its first.
	taken []bool
	dups  []UnixFD

	names *nameCache
}

// newDecoder returns a new decoder of in, which is in the given byte order
// and starts aligned.
func newDecoder(in []byte, order binary.ByteOrder, fds []int) *decoder {
	dec := new(decoder)
	dec.Reset(in, order, fds)
	return dec
}

// Reset resets the decoder to the start of in.
func (dec *decoder) Reset(in []byte, order binary.ByteOrder, fds []int) {
	dec.in = in
	dec.order = order
	dec.pos = 0
	dec.setFDs(fds)
}

// next is the next n bytes of the input, valid until the input is used
// again. It panics when there are fewer.
func (dec *decoder) next(n int) []byte {
	if n > len(dec.in)-dec.pos {
		panic(io.ErrUnexpectedEOF)
	}
	b := dec.in[dec.pos : dec.pos+n]
	dec.pos += n
	return b
}

// align aligns the input to the given boundary and panics when it ends
// before.
func (dec *decoder) align(n int) {
	dec.next(padding(dec.pos, n))
}

func (dec *decoder) Decode(sig Signature) (vs []any, err error) {
	defer func() {
		v := recover()
		if v == nil {
			return
		}
		// lys-lib patch (lys_received_fds.go): no panic leaves Decode,
		// and a body that did not decode holds no descriptor.
		dec.closeDups()
		vs, err = nil, decodeFailure(sig, v)
	}()
	return dec.decodeAll(sig.str, 0), nil
}

// decodeAll decodes the consecutive values of sig.
func (dec *decoder) decodeAll(sig string, depth int) []any {
	n := 0
	for s := sig; s != ""; n++ {
		err, rem := validSingle(s, depthCounter{})
		if err != nil {
			panic(err)
		}
		s = rem
	}
	vs := make([]any, n)
	for i := range vs {
		_, rem := validSingle(sig, depthCounter{})
		vs[i] = dec.decode(sig[:len(sig)-len(rem)], depth)
		sig = rem
	}
	return vs
}

// maxArrayLen is the maximum array length in bytes, as defined by the D-Bus spec.
const maxArrayLen = 1 << 26

func (dec *decoder) decodeU() uint32 {
	dec.align(4)
	return dec.order.Uint32(dec.next(4))
}

// stringBytes is the next string or object path, as part of the input.
func (dec *decoder) stringBytes() []byte {
	n := int(dec.decodeU())
	return dec.next(n + 1)[:n]
}

func (dec *decoder) decodeString() string {
	return string(dec.stringBytes())
}

func (dec *decoder) decodeSignature() any {
	n := int(dec.next(1)[0])
	return dec.names.signature(dec.next(n + 1)[:n])
}

// variantSignature is the signature a variant starts with, of a single
// complete type.
func (dec *decoder) variantSignature() Signature {
	sig := dec.decodeSignature().(Signature)
	if len(sig.str) == 0 {
		panic(FormatError("variant signature is empty"))
	}
	err, rem := validSingle(sig.str, depthCounter{})
	if err != nil {
		panic(err)
	}
	if rem != "" {
		panic(FormatError("variant signature has multiple types"))
	}
	return sig
}

func (dec *decoder) decodeVariant(depth int) Variant {
	if depth >= 64 {
		panic(FormatError("input exceeds container depth limit"))
	}
	sig := dec.variantSignature()
	return Variant{sig: sig, value: dec.decode(sig.str, depth+1)}
}

func (dec *decoder) decodeStruct(s string, depth int) []any {
	if depth >= 64 {
		panic(FormatError("input exceeds container depth limit"))
	}
	dec.align(8)
	return dec.decodeAll(s[1:len(s)-1], depth+1)
}

func (dec *decoder) decode(s string, depth int) any {
	dec.align(sigAlignment(s))
	switch s[0] {
	case 'y':
		return dec.next(1)[0]
	case 'b':
		switch dec.decodeU() {
		case 0:
			return false
		case 1:
			return true
		default:
			panic(FormatError("invalid value for boolean"))
		}
	case 'n':
		return int16(dec.order.Uint16(dec.next(2)))
	case 'i':
		return int32(dec.decodeU())
	case 'x':
		return int64(dec.order.Uint64(dec.next(8)))
	case 'q':
		return dec.order.Uint16(dec.next(2))
	case 'u':
		return dec.decodeU()
	case 't':
		return dec.order.Uint64(dec.next(8))
	case 'd':
		return math.Float64frombits(dec.order.Uint64(dec.next(8)))
	case 's':
		return dec.decodeString()
	case 'o':
		return ObjectPath(dec.decodeString())
	case 'g':
		return dec.decodeSignature()
	case 'v':
		return dec.decodeVariant(depth)
	case 'h':
		idx := dec.decodeU()
		// lys-lib patch (lys_received_fds.go): with descriptors at hand
		// every 'h' is one of them, at any depth.
		if len(dec.fds) == 0 {
			return UnixFDIndex(idx)
		}
		return dec.takeFD(idx)
	case 'a':
		if s[1] == '{' {
			return dec.decodeDict(s, depth)
		}
		return dec.decodeArray(s, depth)
	case '(':
		return dec.decodeStruct(s, depth)
	default:
		panic(SignatureError{Sig: s})
	}
}

// arrayEnd is where the array ends whose length comes next and whose
// elements align to elemAlign: past the limits and past the input there is
// none. An empty array is padded to its first element too.
func (dec *decoder) arrayEnd(elemAlign int) int {
	length := dec.decodeU()
	if length > maxArrayLen {
		panic(FormatError("input exceeds array size limitation"))
	}
	dec.align(elemAlign)
	if int(length) > len(dec.in)-dec.pos {
		panic(io.ErrUnexpectedEOF)
	}
	return dec.pos + int(length)
}

// maxElementBytes is how much of an array's length is trusted for the
// capacity it is decoded with: an element can take more memory than wire.
const maxElementBytes = 64 << 10

func (dec *decoder) decodeArray(s string, depth int) any {
	if depth >= 64 {
		panic(FormatError("input exceeds container depth limit"))
	}
	elem := s[1:]
	end := dec.arrayEnd(sigAlignment(elem))
	// capacity can be determined only for fixed-size element types
	var capacity int
	if size := sigByteSize(elem); size != 0 {
		capacity = min(end-dec.pos, maxElementBytes) / size
	}
	switch elem[0] {
	case 'y':
		v := make([]byte, end-dec.pos)
		copy(v, dec.next(len(v)))
		return v
	case 'n':
		return decodeNumbers[int16](dec, end, dec.order.Uint16)
	case 'q':
		return decodeNumbers[uint16](dec, end, dec.order.Uint16)
	case 'i':
		return decodeNumbers[int32](dec, end, dec.order.Uint32)
	case 'u':
		return decodeNumbers[uint32](dec, end, dec.order.Uint32)
	case 'x':
		return decodeNumbers[int64](dec, end, dec.order.Uint64)
	case 't':
		return decodeNumbers[uint64](dec, end, dec.order.Uint64)
	case 'd':
		return decodeNumbers[float64](dec, end, dec.order.Uint64)
	case 's':
		return decodeElements(dec, end, capacity, dec.decodeString)
	case 'v':
		return decodeElements(dec, end, capacity, func() Variant { return dec.decodeVariant(depth + 1) })
	case '(':
		return decodeElements(dec, end, capacity, func() []any { return dec.decodeStruct(elem, depth+1) })
	}
	// lys-lib patch: the element type follows what 'h' decodes to.
	t := dec.typeFor(s)
	v := reflect.New(t).Elem()
	v.Set(reflect.MakeSlice(t, 0, capacity))
	for dec.pos < end {
		n := v.Len()
		v.Grow(1)
		v.SetLen(n + 1)
		dec.decodeInto(v.Index(n), elem, depth+1)
	}
	return v.Interface()
}

func decodeElements[T any](dec *decoder, end, capacity int, element func() T) []T {
	v := make([]T, 0, capacity)
	for dec.pos < end {
		v = append(v, element())
	}
	return v
}

// decodeInto decodes a value of signature s into v, which has its type.
func (dec *decoder) decodeInto(v reflect.Value, s string, depth int) {
	if v.Kind() == reflect.String {
		v.SetString(dec.decodeString())
		return
	}
	v.Set(reflect.ValueOf(dec.decode(s, depth)))
}

func (dec *decoder) decodeDict(s string, depth int) any {
	if depth >= 63 {
		panic(FormatError("input exceeds container depth limit"))
	}
	end := dec.arrayEnd(8)
	if s == "a{sv}" {
		v := make(map[string]Variant)
		for dec.pos < end {
			dec.align(8)
			name := dec.decodeName()
			v[name] = dec.decodeVariant(depth + 2)
		}
		return v
	}
	// lys-lib patch: the types follow what 'h' decodes to, and a key is
	// any basic type (sig.go, dbus.go's isKeyType), where upstream refused
	// booleans and signatures here.
	t := dec.typeFor(s)
	v := reflect.MakeMap(t)
	key, value := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
	for dec.pos < end {
		dec.align(8)
		if s[2] == 's' {
			key.SetString(dec.decodeName())
		} else {
			dec.decodeInto(key, s[2:3], depth+2)
		}
		dec.decodeInto(value, s[3:len(s)-1], depth+2)
		v.SetMapIndex(key, value)
	}
	return v.Interface()
}

// decodeNumbers decodes the array of numbers ending at end in one slice: each E
// is the bits get reads from the bytes of a W, the unsigned type of E's size.
func decodeNumbers[E int16 | uint16 | int32 | uint32 | int64 | uint64 | float64, W uint16 | uint32 | uint64](dec *decoder, end int, get func([]byte) W) []E {
	size := int(unsafe.Sizeof(W(0)))
	length := end - dec.pos
	if length%size != 0 {
		panic(FormatError("array length is not a multiple of its element size"))
	}
	src := dec.next(length)
	out := make([]E, length/size)
	words := memory.BorrowSlice[W](memory.BorrowBytes(out))
	for i := range words {
		words[i] = get(src[i*size:])
	}
	return out
}

// sigByteSize tries to calculates size of the given signature in bytes.
//
// It returns zero when it can't, for example when it contains non-fixed size
// types such as strings, maps and arrays that require reading of the transmitted
// data, for that we would need to implement the unread method for Decoder first.
func sigByteSize(sig string) int {
	var total int
	for offset := 0; offset < len(sig); {
		switch sig[offset] {
		case 'y':
			total += 1
			offset += 1
		case 'n', 'q':
			total += 2
			offset += 1
		case 'b', 'i', 'u', 'h':
			total += 4
			offset += 1
		case 'x', 't', 'd':
			total += 8
			offset += 1
		case '(':
			i := 1
			depth := 1
			for i < len(sig[offset:]) && depth != 0 {
				switch sig[offset+i] {
				case '(':
					depth++
				case ')':
					depth--
				}
				i++
			}
			s := sigByteSize(sig[offset+1 : offset+i-1])
			if s == 0 {
				return 0
			}
			total += s
			offset += i
		default:
			return 0
		}
	}
	return total
}

// A FormatError is an error in the wire format.
type FormatError string

func (e FormatError) Error() string {
	return "dbus: wire format error: " + string(e)
}
