package config

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
)

// Leaf decoding: one layer-tree value into one typed value. An integer
// is a valid float, a float is never an integer, and integers are
// range-checked.

// defaulter is implemented by value structs whose missing keys take
// something other than the zero value.
type defaulter interface {
	setDefaults()
}

// decodeLeaf decodes v into a fresh value of type t.
func decodeLeaf(t reflect.Type, v any) (reflect.Value, error) {
	out := reflect.New(t).Elem()
	if err := decodeInto(out, v); err != nil {
		return reflect.Value{}, err
	}
	return out, nil
}

// decodeInto decodes v into the addressable dst.
func decodeInto(dst reflect.Value, v any) error {
	t := dst.Type()
	if u, ok := reflect.TypeAssert[Unmarshaler](dst.Addr()); ok {
		return u.UnmarshalConfig(v)
	}
	if variants := enumVariants(t); variants != nil {
		s, err := decodeEnum(variants, v)
		if err != nil {
			return err
		}
		dst.SetString(s)
		return nil
	}
	switch t.Kind() {
	case reflect.Bool:
		b, ok := v.(bool)
		if !ok {
			return invalidType(v, "a boolean")
		}
		dst.SetBool(b)
	case reflect.String:
		s, ok := v.(string)
		if !ok {
			return invalidType(v, "a string")
		}
		dst.SetString(s)
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		i, ok := v.(int64)
		if !ok {
			return invalidType(v, primitiveName(t))
		}
		if dst.OverflowInt(i) {
			return fmt.Errorf("invalid value: integer `%d`, expected %s", i, primitiveName(t))
		}
		dst.SetInt(i)
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		i, ok := v.(int64)
		if !ok {
			return invalidType(v, primitiveName(t))
		}
		if i < 0 || dst.OverflowUint(uint64(i)) {
			return fmt.Errorf("invalid value: integer `%d`, expected %s", i, primitiveName(t))
		}
		dst.SetUint(uint64(i))
	case reflect.Float32, reflect.Float64:
		f, ok := asFloat(v)
		if !ok {
			return invalidType(v, primitiveName(t))
		}
		dst.SetFloat(f)
	case reflect.Pointer:
		elem := reflect.New(t.Elem())
		if err := decodeInto(elem.Elem(), v); err != nil {
			return err
		}
		dst.Set(elem)
	case reflect.Slice:
		arr, ok := v.([]any)
		if !ok {
			return invalidType(v, "a sequence")
		}
		out := reflect.MakeSlice(t, len(arr), len(arr))
		for i, elem := range arr {
			if err := decodeInto(out.Index(i), elem); err != nil {
				return &indexError{Index: i, Err: err}
			}
		}
		dst.Set(out)
	case reflect.Map:
		keys, get, ok := tableEntries(v)
		if !ok {
			return invalidType(v, "a map")
		}
		out := reflect.MakeMapWithSize(t, len(keys))
		for _, k := range keys {
			elem := reflect.New(t.Elem()).Elem()
			if err := decodeInto(elem, get(k)); err != nil {
				return &fieldError{Key: k, Err: err}
			}
			out.SetMapIndex(reflect.ValueOf(k).Convert(t.Key()), elem)
		}
		dst.Set(out)
	case reflect.Struct:
		return decodeValueStruct(dst, v)
	default:
		return fmt.Errorf("config: no decoder for %s", t)
	}
	return nil
}

// decodeValueStruct decodes a value struct: defaults first, then each
// present key. A key that names no field is an "unknown field" error at
// that key, and a missing required key is a "missing field" error.
func decodeValueStruct(dst reflect.Value, v any) error {
	t := dst.Type()
	keys, _, ok := tableEntries(v)
	if !ok {
		return invalidType(v, "struct "+schemaName(t))
	}
	if err := rejectUnknownKeys(t, keys); err != nil {
		return err
	}
	if d, ok := reflect.TypeAssert[defaulter](dst.Addr()); ok {
		d.setDefaults()
	}
	for _, f := range fieldsOf(t) {
		if f.nolayer {
			continue
		}
		found := false
		for _, key := range f.lookupKeys() {
			val, ok := lookup(v, key)
			if !ok {
				continue
			}
			found = true
			if err := decodeInto(dst.FieldByIndex(f.index), val); err != nil {
				return &fieldError{Key: f.key, Err: err}
			}
			break
		}
		if !found && f.required {
			return fmt.Errorf("missing field `%s`", f.key)
		}
	}
	return nil
}

// rejectUnknownKeys is a fieldError at the first of keys that no field
// of the value struct t reads under any of its keys.
func rejectUnknownKeys(t reflect.Type, keys []string) error {
	fields := fieldsOf(t)
	for _, key := range keys {
		if !readsKey(fields, key) {
			return &fieldError{Key: key, Err: unknownFieldError(fields)}
		}
	}
	return nil
}

// readsKey reports whether one of fields reads key, canonical or alias.
func readsKey(fields []fieldInfo, key string) bool {
	return slices.ContainsFunc(fields, func(f fieldInfo) bool { return slices.Contains(f.lookupKeys(), key) })
}

// unknownFieldError is why a key none of fields reads is refused,
// listing their canonical keys.
func unknownFieldError(fields []fieldInfo) error {
	canonical := make([]string, len(fields))
	for i, f := range fields {
		canonical[i] = f.key
	}
	return errors.New("unknown field, " + expectedOneOf(canonical))
}

// pathStep is a decode error one step below where it is caught: the
// step it adds to the key path, and the error beneath it.
type pathStep interface {
	error
	under(n node) node
	cause() error
}

// fieldError is a value struct's field or a map's entry that failed to
// decode: its key and why, so a diagnostic names the key itself rather
// than only the table holding it.
type fieldError struct {
	Key string
	Err error
}

func (e *fieldError) Error() string { return e.Key + ": " + e.Err.Error() }

func (e *fieldError) Unwrap() error { return e.Err }

func (e *fieldError) under(n node) node { return n.at(e.Key) }

func (e *fieldError) cause() error { return e.Err }

// indexError is a sequence element that failed to decode: its index
// and why, so a diagnostic names the element among its siblings.
type indexError struct {
	Index int
	Err   error
}

func (e *indexError) Error() string { return itemPath("", e.Index) + ": " + e.Err.Error() }

func (e *indexError) Unwrap() error { return e.Err }

func (e *indexError) under(n node) node { return n.item(e.Index) }

func (e *indexError) cause() error { return e.Err }

// failedNode is the node under n where err arose, through the value structs,
// maps and sequences it passed, and the error there.
func failedNode(n node, err error) (node, error) {
	var step pathStep
	for errors.As(err, &step) {
		n, err = step.under(n), step.cause()
	}
	return n, err
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	}
	return 0, false
}

// typeError is a value of the wrong type.
type typeError struct {
	value    any
	expected string
}

func (e *typeError) Error() string { return e.reads(unexpected(e.value)) }

func (e *typeError) reads(got string) string {
	return "invalid type: " + got + ", expected " + e.expected
}

// withoutValue is e with the kind of its value alone.
func (e *typeError) withoutValue() error { return errors.New(e.reads(kindName(e.value))) }

func invalidType(v any, expected string) error { return &typeError{value: v, expected: expected} }

// unexpected describes a tree value for a decode error.
func unexpected(v any) string {
	kind := kindName(v)
	switch t := v.(type) {
	case bool:
		return kind + " `" + strconv.FormatBool(t) + "`"
	case int64:
		return kind + " `" + strconv.FormatInt(t, 10) + "`"
	case float64:
		return kind + " `" + formatFloatDebug(t, 64) + "`"
	case string:
		return kind + " " + quoteDebug(t)
	}
	return kind
}

func kindName(v any) string {
	switch v.(type) {
	case bool:
		return "boolean"
	case int64:
		return "integer"
	case float64:
		return "floating point"
	case string:
		return "string"
	case []any:
		return "sequence"
	}
	return "map"
}

// primitiveName is the short type name (i32, u64, f64, ...) a numeric
// kind is reported as in decode errors.
func primitiveName(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Int8:
		return "i8"
	case reflect.Int16:
		return "i16"
	case reflect.Int32:
		return "i32"
	case reflect.Int64:
		return "i64"
	case reflect.Int:
		return "isize"
	case reflect.Uint8:
		return "u8"
	case reflect.Uint16:
		return "u16"
	case reflect.Uint32:
		return "u32"
	case reflect.Uint64:
		return "u64"
	case reflect.Uint:
		return "usize"
	case reflect.Float32:
		return "f32"
	case reflect.Float64:
		return "f64"
	}
	return t.String()
}

// absent marks a value that serializes to nothing (None).
type absent struct{}

// noneEncoding is what encoding does with a None (a nil pointer):
// dropNone leaves it out, keepNone keeps it as an absent{} entry
// (serde_json's null).
type noneEncoding uint8

const (
	dropNone noneEncoding = iota
	keepNone
)

// encodeValue serializes a typed value into the encoded tree: structs
// as ordered tables in field order, nil pointers omitted, maps by
// sorted key.
func encodeValue(v reflect.Value) any { return encodeValueWith(v, dropNone) }

// encodeValueWith is encodeValue with None encoded as none says.
func encodeValueWith(v reflect.Value, none noneEncoding) any {
	t := v.Type()
	if m, ok := marshalerOf(v); ok {
		return m.MarshalConfig()
	}
	if enumVariants(t) != nil {
		return v.String()
	}
	switch t.Kind() {
	case reflect.Bool:
		return v.Bool()
	case reflect.String:
		return v.String()
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Int:
		return v.Int()
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uint:
		u := v.Uint()
		if u <= math.MaxInt64 {
			return int64(u)
		}
		return u
	case reflect.Float32:
		return float32(v.Float())
	case reflect.Float64:
		return v.Float()
	case reflect.Pointer:
		if v.IsNil() {
			return absent{}
		}
		return encodeValueWith(v.Elem(), none)
	case reflect.Slice:
		out := make([]any, 0, v.Len())
		for i := range v.Len() {
			out = append(out, encodeValueWith(v.Index(i), none))
		}
		return out
	case reflect.Map:
		keys := make([]string, 0, v.Len())
		for _, k := range v.MapKeys() {
			keys = append(keys, k.String())
		}
		sort.Strings(keys)
		out := newTable()
		for _, k := range keys {
			elem := encodeValueWith(v.MapIndex(reflect.ValueOf(k).Convert(t.Key())), none)
			if _, skip := elem.(absent); !skip || none == keepNone {
				out.set(k, elem)
			}
		}
		return out
	case reflect.Struct:
		out := newTable()
		for _, f := range fieldsOf(t) {
			elem := encodeValueWith(v.FieldByIndex(f.index), none)
			if _, skip := elem.(absent); !skip || none == keepNone {
				out.set(f.key, elem)
			}
		}
		return out
	}
	panic(fmt.Sprintf("config: no encoder for %s", t))
}

func marshalerOf(v reflect.Value) (Marshaler, bool) {
	t := v.Type()
	if t.Kind() != reflect.Pointer && t.Implements(marshalerType) {
		return reflect.TypeAssert[Marshaler](v)
	}
	if v.CanAddr() && reflect.PointerTo(t).Implements(marshalerType) {
		return reflect.TypeAssert[Marshaler](v.Addr())
	}
	return nil, false
}

// Encode serializes a config (or any schema value) into its file
// shape.
func encode(v any) any {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		rv = rv.Elem()
	}
	return encodeValue(rv)
}

// decodeInteger decodes v as a whole number that T holds.
func decodeInteger[T uint32 | int64](v any) (T, error) {
	var n T
	err := decodeInto(reflect.ValueOf(&n).Elem(), v)
	return n, err
}
