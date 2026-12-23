package dbus

import (
	"encoding/binary"
	"math"
	"os"
	"reflect"
	"strings"
	"unicode/utf8"
)

// byteOrder is a byte order that can also append.
type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

// An encoder appends values in the D-Bus wire format to buf, aligned from
// its start, and collects the descriptors among them in fds (lys-lib
// patch: upstream wrote each value to an io.Writer and each container
// through a buffer and an encoder of its own).
type encoder struct {
	buf   []byte
	fds   []int
	order byteOrder
}

func newEncoder(order byteOrder) *encoder {
	return &encoder{order: order}
}

// encoderKeeps is the largest buffer an encoder that is used again holds
// on to between messages.
const encoderKeeps = 16 << 10

// reset empties the encoder for the next message, and gives back the
// buffer of an unusually large one.
func (enc *encoder) reset() {
	enc.buf = enc.buf[:0]
	if cap(enc.buf) > encoderKeeps {
		enc.buf = nil
	}
	enc.fds = enc.fds[:0]
}

// align pads the output to a multiple of n.
func (enc *encoder) align(n int) {
	var zeros [8]byte
	enc.buf = append(enc.buf, zeros[:padding(len(enc.buf), n)]...)
}

// padding is the number of bytes from pos to the next multiple of n, a
// power of two.
func padding(pos, n int) int {
	return -pos & (n - 1)
}

func (enc *encoder) putUint32(v uint32) {
	enc.align(4)
	enc.buf = enc.order.AppendUint32(enc.buf, v)
}

func (enc *encoder) putString(s string) {
	if !utf8.ValidString(s) {
		panic(FormatError("input has a not-utf8 char in string"))
	}
	if strings.IndexByte(s, 0) != -1 {
		panic(FormatError("input has a null char('\\000') in string"))
	}
	enc.putUint32(uint32(len(s)))
	enc.buf = append(enc.buf, s...)
	enc.buf = append(enc.buf, 0)
}

func (enc *encoder) putSignature(sig Signature) {
	enc.buf = append(enc.buf, byte(len(sig.str)))
	enc.buf = append(enc.buf, sig.str...)
	enc.buf = append(enc.buf, 0)
}

func (enc *encoder) putFD(fd int) {
	enc.putUint32(uint32(len(enc.fds)))
	enc.fds = append(enc.fds, fd)
}

func (enc *encoder) putVariant(v Variant, depth int) {
	checkDepth(depth + 1)
	enc.putSignature(v.sig)
	// lys-lib patch: by the signature (lys_encode_as.go).
	enc.encodeAs(reflect.ValueOf(v.value), v.sig.str, depth+1)
}

// wireArray is an array being encoded: where its length goes and where
// its elements start.
type wireArray struct{ length, elements int }

// openArray reserves the length of an array whose elements align to
// elemAlign and pads to the first of them, which an empty array does too.
func (enc *encoder) openArray(elemAlign int) wireArray {
	enc.putUint32(0)
	length := len(enc.buf) - 4
	enc.align(elemAlign)
	return wireArray{length: length, elements: len(enc.buf)}
}

// closeArray fills in the length of an array whose elements are encoded.
func (enc *encoder) closeArray(a wireArray) {
	n := len(enc.buf) - a.elements
	if n > maxArrayLen {
		panic(FormatError("input exceeds array size limitation"))
	}
	enc.order.PutUint32(enc.buf[a.length:], uint32(n))
}

// Encode appends the given values, each aligned as the D-Bus
// specification requires.
func (enc *encoder) Encode(vs ...any) (err error) {
	defer encodeFailure(&err)
	enc.encodeAll(vs)
	return nil
}

func (enc *encoder) encodeAll(vs []any) {
	for _, v := range vs {
		enc.encode(reflect.ValueOf(v), 0)
	}
}

// encodeFailure, deferred, makes the error that ended the encoding err.
func encodeFailure(err *error) {
	v := recover()
	if v == nil {
		return
	}
	e, ok := v.(error)
	if !ok {
		// Not ours; re-panic.
		panic(v)
	}
	*err = e
}

func checkDepth(depth int) {
	if depth > 64 {
		panic(FormatError("input exceeds depth limitation"))
	}
}

// encode appends the given value and panics on error. depth holds the
// depth of the container nesting.
func (enc *encoder) encode(v reflect.Value, depth int) {
	checkDepth(depth)
	t := v.Type()
	enc.align(alignment(t))
	switch v.Kind() {
	case reflect.Uint8:
		enc.buf = append(enc.buf, byte(v.Uint()))
	case reflect.Bool:
		if v.Bool() {
			enc.putUint32(1)
		} else {
			enc.putUint32(0)
		}
	case reflect.Int16:
		enc.buf = enc.order.AppendUint16(enc.buf, uint16(v.Int()))
	case reflect.Uint16:
		enc.buf = enc.order.AppendUint16(enc.buf, uint16(v.Uint()))
	case reflect.Int, reflect.Int32:
		if t == reflect.TypeFor[UnixFD]() {
			enc.putFD(int(v.Int()))
		} else {
			enc.putUint32(uint32(v.Int()))
		}
	case reflect.Uint, reflect.Uint32:
		enc.putUint32(uint32(v.Uint()))
	case reflect.Int64:
		enc.buf = enc.order.AppendUint64(enc.buf, uint64(v.Int()))
	case reflect.Uint64:
		enc.buf = enc.order.AppendUint64(enc.buf, v.Uint())
	case reflect.Float64:
		enc.buf = enc.order.AppendUint64(enc.buf, math.Float64bits(v.Float()))
	case reflect.String:
		s := v.String()
		if t == reflect.TypeFor[ObjectPath]() && !ObjectPath(s).IsValid() {
			panic(FormatError("invalid object path"))
		}
		enc.putString(s)
	case reflect.Pointer:
		if f, ok := reflect.TypeAssert[*os.File](v); ok {
			// lys-lib patch: the file's descriptor, as a UnixFD.
			enc.putFD(int(UnixFD(f.Fd())))
			break
		}
		enc.encode(v.Elem(), depth)
	case reflect.Slice, reflect.Array:
		a := enc.openArray(alignment(t.Elem()))
		if v.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 && v.Len() != 0 {
			checkDepth(depth + 1)
			enc.buf = append(enc.buf, v.Bytes()...)
		} else {
			for i := range v.Len() {
				enc.encode(v.Index(i), depth+1)
			}
		}
		enc.closeArray(a)
	case reflect.Struct:
		if sig, ok := reflect.TypeAssert[Signature](v); ok {
			enc.putSignature(sig)
			break
		}
		if variant, ok := reflect.TypeAssert[Variant](v); ok {
			enc.putVariant(variant, depth)
			break
		}
		for _, i := range wireFields(t) {
			enc.encode(v.Field(i), depth+1)
		}
	case reflect.Map:
		enc.encodeMap(v, depth)
	case reflect.Interface:
		enc.putVariant(MakeVariant(v.Interface()), depth)
	default:
		panic(InvalidTypeError{t})
	}
}

// encodeMap appends a dict. Maps are arrays of structures, so they
// actually increase the depth by 2.
func (enc *encoder) encodeMap(v reflect.Value, depth int) {
	t := v.Type()
	if !isKeyType(t.Key()) {
		panic(InvalidTypeError{t})
	}
	a := enc.openArray(8)
	if properties, ok := reflect.TypeAssert[map[string]Variant](v); ok {
		for name, value := range properties {
			checkDepth(depth + 2)
			enc.align(8)
			enc.putString(name)
			enc.putVariant(value, depth+2)
		}
	} else {
		key, value := reflect.New(t.Key()).Elem(), reflect.New(t.Elem()).Elem()
		for entry := v.MapRange(); entry.Next(); {
			key.SetIterKey(entry)
			value.SetIterValue(entry)
			enc.align(8)
			enc.encode(key, depth+2)
			enc.encode(value, depth+2)
		}
	}
	enc.closeArray(a)
}
