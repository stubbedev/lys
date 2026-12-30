package op

import (
	"encoding"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/jsontype"
	"github.com/stubbedev/lys/lib/typeschema"
)

// Any is the type of a value whose JSON its Go type does not tell.
const Any jsontype.Name = "any"

// Shape is the JSON form of a result.
type Shape struct {
	Type jsontype.Name
	// Nullable marks a value that may be null.
	Nullable bool
	// Values is every value of a string, nil when it may be any.
	Values []string
	// Members is what an object has, nil for one whose keys are data.
	Members []Member
	// Items is the shape of what an array holds, or an object whose keys are
	// data. A type that holds itself comes back to the same Shape.
	Items *Shape
}

// Member is a name of an object and what it holds.
type Member struct {
	Name string
	// Optional marks one that is left out when it is empty.
	Optional bool
	Shape    *Shape
}

// ShapeOf is the shape encoding/json/v2 gives a value of type t. It panics
// for a type that has none.
func ShapeOf(t reflect.Type) *Shape { return shapes{}.of(t) }

// shapes is the shape of each struct met so far, and of the pointer to it.
type shapes map[reflect.Type]*Shape

func (s shapes) of(t reflect.Type) *Shape {
	nullable := t.Kind() == reflect.Pointer
	if nullable {
		t = t.Elem()
	}
	marshaler := reflect.New(t).Interface()
	_, marshalsText := marshaler.(encoding.TextMarshaler)
	_, marshalsJSON := marshaler.(json.Marshaler)
	_, marshalsJSONTo := marshaler.(json.MarshalerTo)
	switch {
	case t == reflect.TypeFor[time.Time]():
		return &Shape{Type: jsontype.String, Nullable: nullable}
	case t == reflect.TypeFor[jsontext.Value](), t.Kind() == reflect.Interface, marshalsJSON, marshalsJSONTo:
		return &Shape{Type: Any, Nullable: nullable}
	case marshalsText:
		return &Shape{Type: jsontype.String, Nullable: nullable, Values: valuesOf(t)}
	}
	switch t.Kind() {
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return &Shape{Type: jsontype.String, Nullable: nullable}
		}
		return &Shape{Type: jsontype.Array, Nullable: nullable, Items: s.of(t.Elem())}
	case reflect.Map:
		return &Shape{Type: jsontype.Object, Nullable: nullable, Items: s.of(t.Elem())}
	case reflect.Struct:
		return s.object(t, nullable)
	}
	basic, ok := basicType(t)
	if !ok || t == reflect.TypeFor[time.Duration]() {
		panic(fmt.Sprintf("op: a result holds a %s, which has no JSON form", t))
	}
	return &Shape{Type: basic, Nullable: nullable, Values: valuesOf(t)}
}

func valuesOf(t reflect.Type) []string {
	if enumerated, ok := reflect.TypeAssert[typeschema.Enumerated](reflect.New(t)); ok {
		return enumerated.Values()
	}
	return nil
}

func (s shapes) object(t reflect.Type, nullable bool) *Shape {
	key := t
	if nullable {
		key = reflect.PointerTo(t)
	}
	if known, ok := s[key]; ok {
		return known
	}
	object := &Shape{Type: jsontype.Object, Nullable: nullable, Members: []Member{}}
	s[key] = object
	for i := range t.NumField() {
		f := t.Field(i)
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch {
		case name == "-", !f.IsExported() && !f.Anonymous:
			continue
		case f.Anonymous && name == "":
			embedded := f.Type
			if embedded.Kind() == reflect.Pointer {
				embedded = embedded.Elem()
			}
			for _, inner := range s.object(embedded, false).Members {
				inner.Optional = inner.Optional || embedded != f.Type
				if !hasName(t, i, inner.Name) {
					object.Members = append(object.Members, inner)
				}
			}
			continue
		case name == "":
			name = f.Name
		}
		member := Member{Name: name, Shape: s.of(f.Type)}
		for option := range strings.SplitSeq(options, ",") {
			switch option {
			case "":
			case "omitempty", "omitzero":
				member.Optional = true
			default:
				panic(fmt.Sprintf("op: %s.%s: no shape for the JSON option %q", t, f.Name, option))
			}
		}
		object.Members = append(object.Members, member)
	}
	return object
}

// hasName reports whether the struct t itself has the member name, which
// then stands for that of the struct embedded at index.
func hasName(t reflect.Type, index int, name string) bool {
	return slices.ContainsFunc(reflect.VisibleFields(t), func(f reflect.StructField) bool {
		tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		return len(f.Index) == 1 && f.Index[0] != index && tag == name
	})
}
