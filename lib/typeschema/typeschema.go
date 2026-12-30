// Package typeschema makes JSON Schemas of Go types.
package typeschema

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/jsontype"
)

// Dialect is the JSON Schema that the schemas are written in.
const Dialect = "https://json-schema.org/draft/2020-12/schema"

// Enumerated is a string type whose values are few and known.
type Enumerated interface{ Values() []string }

// Bounded is an integer type with a least and a greatest value.
type Bounded interface{ Bounds() (least, greatest int) }

// Defaulted is a type with a value that leaving it out stands for.
type Defaulted interface{ Default() any }

// Patterned is a string type whose values match a regular expression.
type Patterned interface{ Pattern() string }

// Object is the schema of the struct t, whose fields are named by their tag
// called tag, json or yaml, and described by their tag doc. A field is
// required unless it is omitempty, and one of the values of its tag enum when
// it has one. A json.RawMessage is any object. Object panics for a type that
// has no schema.
func Object(t reflect.Type, tag string) (schema map[string]any, required []string) {
	properties := map[string]any{}
	required = []string{}
	for f := range t.Fields() {
		name, options, _ := strings.Cut(f.Tag.Get(tag), ",")
		p := of(f.Type, tag)
		if doc := f.Tag.Get("doc"); doc != "" {
			p["description"] = doc
		}
		if enum := f.Tag.Get("enum"); enum != "" {
			p["enum"] = strings.Split(enum, ",")
		}
		properties[name] = p
		if !slices.Contains(strings.Split(options, ","), "omitempty") {
			required = append(required, name)
		}
	}
	return map[string]any{"type": jsontype.Object, "properties": properties, "required": required, "additionalProperties": false}, required
}

func of(t reflect.Type, tag string) map[string]any {
	if t == reflect.TypeFor[json.RawMessage]() {
		return map[string]any{"type": jsontype.Object}
	}
	switch t.Kind() {
	case reflect.Pointer:
		return of(t.Elem(), tag)
	case reflect.String:
		return limited(t, jsontype.String)
	case reflect.Bool:
		return limited(t, jsontype.Boolean)
	case reflect.Int:
		return limited(t, jsontype.Integer)
	case reflect.Slice:
		return map[string]any{"type": jsontype.Array, "items": of(t.Elem(), tag)}
	case reflect.Map:
		schema := map[string]any{"type": jsontype.Object, "additionalProperties": of(t.Elem(), tag)}
		if keys, ok := zero(t.Key()).(Enumerated); ok {
			schema["propertyNames"] = map[string]any{"enum": keys.Values()}
		}
		return schema
	case reflect.Struct:
		schema, _ := Object(t, tag)
		return schema
	}
	panic(fmt.Sprintf("typeschema: no schema for the type %s", t))
}

func zero(t reflect.Type) any { return reflect.Zero(t).Interface() }

func limited(t reflect.Type, as jsontype.Name) map[string]any {
	schema := map[string]any{"type": as}
	value := zero(t)
	if v, ok := value.(Enumerated); ok {
		schema["enum"] = v.Values()
	}
	if v, ok := value.(Bounded); ok {
		schema["minimum"], schema["maximum"] = v.Bounds()
	}
	if v, ok := value.(Patterned); ok {
		schema["pattern"] = v.Pattern()
	}
	if v, ok := value.(Defaulted); ok {
		schema["default"] = v.Default()
	}
	return schema
}
