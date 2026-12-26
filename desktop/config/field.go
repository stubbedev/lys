package config

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/stubbedev/lys/lib/jsontype"
)

// FieldKind is the control a leaf's type calls for: what the settings
// GUI edits it with when a page names only its path.
type FieldKind int

// The kinds.
const (
	// FieldOther needs an editor of its own (lists, maps, structs).
	FieldOther FieldKind = iota
	// FieldBool is a switch.
	FieldBool
	// FieldEnum picks one of Variants.
	FieldEnum
	// FieldInt is a whole number in [Min, Max].
	FieldInt
	// FieldFloat is a number in [Min, Max].
	FieldFloat
	// FieldText is edited as the string it encodes to (String, and the
	// types serializing as one: Size, a monitor target, ...).
	FieldText
)

// spinMax is the largest whole number a float64 spin keeps exact.
const spinMax = 1 << 53

// FieldMeta describes the leaf at a path for an editor.
type FieldMeta struct {
	Kind FieldKind
	// Type is the schema name of the leaf's type (OsdPosition,
	// uint32, ...).
	Type string
	// Variants are an enum's values in schema order, or the special
	// values a text type takes besides its open set.
	Variants []string
	// Min and Max bound a number: the type's own range, narrowed by a
	// validated newtype's (Percentage 0-100, ScaleFactor 0.25-3).
	Min, Max float64
	// Optional is a pointer leaf, which may be unset.
	Optional bool
	// Elem describes a list's items (nil for anything else).
	Elem *FieldMeta
	// Placeholders are the values a format field substitutes.
	Placeholders []Placeholder
	// Markup is a format field whose text renders as Pango markup, its
	// tags styling the text rather than reading as it.
	Markup bool
}

// Field describes the leaf at a dot path, or a field inside a value
// struct leaf (animations.osd.enter); false for a path naming no field
// or a container.
func Field(path string) (FieldMeta, bool) {
	leaf, sub, ok := LeafPath(path)
	if !ok {
		return FieldMeta{}, false
	}
	holder, f, ok := fieldAtPath(typeOf[Config](), leaf)
	if !ok || isContainer(f.typ) {
		return FieldMeta{}, false
	}
	if sub == "" {
		m := describeField(f)
		m.Placeholders, m.Markup = placeholdersOf(holder, f), isMarkup(f)
		return m, true
	}
	t := f.typ
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if f, _, ok = valueFieldAt(t, strings.Split(sub, ".")); !ok {
		return FieldMeta{}, false
	}
	return describeField(f), true
}

// ItemField describes the field under key of T, a list's item struct.
func ItemField[T any](key string) (FieldMeta, bool) {
	t := typeOf[T]()
	f, ok := fieldByKey(t, key)
	if !ok || isContainer(f.typ) {
		return FieldMeta{}, false
	}
	m := describeField(*f)
	m.Placeholders, m.Markup = placeholdersOf(t, *f), isMarkup(*f)
	return m, true
}

// ItemI18nKey is the settings label key of the field under key of T, a
// list's item struct.
func ItemI18nKey[T any](key string) (string, bool) {
	t := typeOf[T]()
	prefix, ok := i18nPrefixes.Get()[schemaName(t)]
	if !ok {
		return "", false
	}
	if _, ok := fieldByKey(t, key); !ok {
		return "", false
	}
	return prefix + "-" + key, true
}

// MetaOf describes type T as Field would a field of it: for the
// fields of a list's items, which have no path of their own.
func MetaOf[T any]() FieldMeta { return describe(typeOf[T]()) }

var describedCache sync.Map // reflect.Type -> FieldMeta

// describe is the FieldMeta of a field type, worked out once a type:
// its kind and range come from the type's schema.
func describe(t reflect.Type) FieldMeta {
	if cached, ok := describedCache.Load(t); ok {
		m, _ := cached.(FieldMeta)
		return m
	}
	m := describeType(t)
	describedCache.Store(t, m)
	return m
}

func describeType(t reflect.Type) FieldMeta {
	m := FieldMeta{}
	if t.Kind() == reflect.Pointer {
		m.Optional, t = true, t.Elem()
	}
	m.Type = schemaName(t)
	if t.Kind() == reflect.Slice && !implements(t, schemaProviderType) {
		elem := describe(t.Elem())
		m.Elem = &elem
	}
	switch {
	case enumVariants(t) != nil:
		m.Kind, m.Variants = FieldEnum, enumVariants(t)
	case t.Kind() == reflect.Bool || encodesAsBool(t):
		m.Kind = FieldBool
	case isInt(t.Kind()) || encodesAsInteger(t):
		m.Kind = FieldInt
		m.Min, m.Max = intRange(t)
	case t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64:
		m.Kind = FieldFloat
		m.Min, m.Max = schemaRange(t, -spinMax, spinMax)
	case encodesAsString(t):
		m.Kind, m.Variants = FieldText, variantsOf(t)
	}
	return m
}

func isInt(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

// intRange is the kind's range, capped where a spin stays exact, then
// narrowed by the type's schema.
func intRange(t reflect.Type) (lo, hi float64) {
	switch t.Kind() {
	case reflect.Uint8:
		lo, hi = 0, math.MaxUint8
	case reflect.Uint16:
		lo, hi = 0, math.MaxUint16
	case reflect.Uint32:
		lo, hi = 0, math.MaxUint32
	case reflect.Uint, reflect.Uint64:
		lo, hi = 0, spinMax
	case reflect.Int8:
		lo, hi = math.MinInt8, math.MaxInt8
	case reflect.Int16:
		lo, hi = math.MinInt16, math.MaxInt16
	case reflect.Int32:
		lo, hi = math.MinInt32, math.MaxInt32
	default:
		lo, hi = -spinMax, spinMax
	}
	return schemaRange(t, lo, hi)
}

// schemaRange narrows [lo, hi] to a validated newtype's minimum and
// maximum.
func schemaRange(t reflect.Type, lo, hi float64) (float64, float64) {
	if !implements(t, schemaProviderType) {
		return lo, hi
	}
	s := newSchemaGen().plainSchema(t)
	if v, ok := asFloat(s.Minimum); ok {
		lo = max(lo, v)
	}
	if v, ok := asFloat(s.Maximum); ok {
		hi = min(hi, v)
	}
	return lo, hi
}

// encodesAsBool reports whether t's schema is a boolean: its value is a
// switch.
func encodesAsBool(t reflect.Type) bool {
	return newSchemaGen().plainSchema(t).isOnly(jsontype.Boolean)
}

// encodesAsInteger reports whether t's schema is an integer: a
// validated struct leaf that serializes as a whole number.
func encodesAsInteger(t reflect.Type) bool {
	return newSchemaGen().plainSchema(t).isOnly(jsontype.Integer)
}

// encodesAsString reports whether t's schema is a plain string: every
// value serializes as one.
func encodesAsString(t reflect.Type) bool {
	return newSchemaGen().plainSchema(t).isOnly(jsontype.String)
}

// EnumLabelKey is the Fluent key labeling one enum value:
// enum-<type>-<variant>, the type kebab-cased and the variant its
// value, except for the variants enumIdents lists. The key may be
// missing from the bundle; the settings GUI then shows the raw value.
func EnumLabelKey(enumType, value string) string {
	variant := value
	if ident, ok := enumIdents[enumType+"."+value]; ok {
		variant = ident
	}
	return "enum-" + pascalToKebab(enumType) + "-" + variant
}

// enumIdents are the variants whose label key differs from their value.
var enumIdents = map[string]string{
	"SessionAction.log-out": "logout",
	"TimeFormat.12h":        "twelve-hour",
	"TimeFormat.24h":        "twenty-four-hour",
}

// pascalToKebab is the derive's pascal_to_kebab: a hyphen before every
// uppercase letter but the first, all lowercased.
func pascalToKebab(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte('-')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// newSchemaGen is a generator for one type's schema outside the whole
// document, which reads no description.
func newSchemaGen() *schemaGen {
	return &schemaGen{
		defs: map[string]Schema{}, ids: map[string]string{}, names: map[string]bool{}, defaults: map[reflect.Type]reflect.Value{},
		describe: func(string) string { return "" },
	}
}

// isValueStruct reports whether t is a struct decoded as one value
// whose fields still carry cfg tags (SurfaceAnimation): a leaf the
// layers set whole, with fields an editor can address.
func isValueStruct(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && (t.Implements(valueStructType) || reflect.PointerTo(t).Implements(valueStructType))
}

// LeafPath splits a dot path at the config leaf it lies in: leaf is
// the field the layers set and reset, sub the path inside that leaf's
// value struct ("" when the path names the leaf), both in canonical keys.
// ok is false for a path naming no field.
func LeafPath(path string) (leaf, sub string, ok bool) {
	t := typeOf[Config]()
	segs := strings.Split(path, ".")
	keys := make([]string, 0, len(segs))
	for i, seg := range segs {
		_, f, found := fieldAtPath(t, seg)
		if !found {
			return "", "", false
		}
		keys = append(keys, f.key)
		t = f.typ
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if isContainer(t) {
			continue
		}
		if i == len(segs)-1 {
			return strings.Join(keys, "."), "", true
		}
		if !isValueStruct(t) {
			return "", "", false
		}
		_, below, ok := valueFieldAt(t, segs[i+1:])
		if !ok {
			return "", "", false
		}
		return strings.Join(keys, "."), strings.Join(below, "."), true
	}
	return "", "", false
}

// valueFieldAt finds the field a path names inside a value struct, and the
// path's canonical keys.
func valueFieldAt(t reflect.Type, segs []string) (f fieldInfo, keys []string, ok bool) {
	keys = make([]string, 0, len(segs))
	for _, seg := range segs {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		if !isValueStruct(t) {
			return fieldInfo{}, nil, false
		}
		found := false
		for _, cand := range fieldsOf(t) {
			if slices.Contains(cand.lookupKeys(), seg) {
				f, found = cand, true
				break
			}
		}
		if !found {
			return fieldInfo{}, nil, false
		}
		keys = append(keys, f.key)
		t = f.typ
	}
	return f, keys, true
}

// LeafPaths is the dot path of every leaf field of the config, in
// schema order: what a settings row can edit.
func LeafPaths() []string {
	var out []string
	var walk func(t reflect.Type, prefix string)
	walk = func(t reflect.Type, prefix string) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		for _, f := range fieldsOf(t) {
			if f.nolayer {
				continue
			}
			path := f.key
			if prefix != "" {
				path = prefix + "." + f.key
			}
			if isContainer(f.typ) {
				walk(f.typ, path)
				continue
			}
			out = append(out, path)
		}
	}
	walk(typeOf[Config](), "")
	return out
}
