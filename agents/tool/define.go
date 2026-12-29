package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/stubbedev/lys/lib/jsontype"
)

// Typed is a tool whose arguments are an Args.
type Typed[Args any] struct {
	spec     Spec
	required []string
	plan     func(ctx context.Context, args Args) (Plan, error)
}

var _ Tool = Typed[struct{}]{}

// Define is the tool of spec with arguments that are the fields of the
// struct Args: each is named by its json tag, described by its tag doc, one
// of the values of its tag enum when it has one, and required unless it is
// omitempty. A json.RawMessage is any object. The schema in spec is made from them.
func Define[Args any](spec Spec, plan func(ctx context.Context, args Args) (Plan, error)) Typed[Args] {
	schema, required := objectOf(reflect.TypeFor[Args]())
	spec.Schema = schema
	return Typed[Args]{spec: spec, required: required, plan: plan}
}

// Spec implements Tool.
func (t Typed[Args]) Spec() Spec { return t.spec }

// Plan implements Tool.
func (t Typed[Args]) Plan(ctx context.Context, data json.RawMessage) (Plan, error) {
	args, err := read[Args](data, t.required)
	if err != nil {
		return Plan{}, fmt.Errorf("the arguments of %s: %w", t.spec.Name, err)
	}
	return t.plan(ctx, args)
}

func schemaOf(t reflect.Type) map[string]any {
	if t == reflect.TypeFor[json.RawMessage]() {
		return map[string]any{"type": jsontype.Object}
	}
	switch t.Kind() {
	case reflect.String:
		return map[string]any{"type": jsontype.String}
	case reflect.Bool:
		return map[string]any{"type": jsontype.Boolean}
	case reflect.Int:
		return map[string]any{"type": jsontype.Integer}
	case reflect.Slice:
		return map[string]any{"type": jsontype.Array, "items": schemaOf(t.Elem())}
	case reflect.Struct:
		schema, _ := objectOf(t)
		return schema
	}
	panic(fmt.Sprintf("no schema for an argument of type %s", t))
}

func objectOf(t reflect.Type) (schema map[string]any, required []string) {
	properties := map[string]any{}
	required = []string{}
	for f := range t.Fields() {
		name, options, _ := strings.Cut(f.Tag.Get("json"), ",")
		p := schemaOf(f.Type)
		if doc := f.Tag.Get("doc"); doc != "" {
			p["description"] = doc
		}
		if enum := f.Tag.Get("enum"); enum != "" {
			p["enum"] = strings.Split(enum, ",")
		}
		properties[name] = p
		if options != "omitempty" {
			required = append(required, name)
		}
	}
	return map[string]any{"type": jsontype.Object, "properties": properties, "required": required, "additionalProperties": false}, required
}

func read[Args any](data json.RawMessage, required []string) (Args, error) {
	var args Args
	var given map[string]json.RawMessage
	if err := json.Unmarshal(data, &given); err != nil {
		return args, fmt.Errorf("not a JSON object: %w", err)
	}
	for _, name := range required {
		if _, ok := given[name]; !ok {
			return args, fmt.Errorf("%q is missing", name)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&args); err != nil {
		if wrong, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
			return args, fmt.Errorf("%q is a %s, not a %s", wrong.Field, wrong.Value, wrong.Type)
		}
		return args, errors.New(strings.TrimPrefix(err.Error(), "json: "))
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return args, errors.New("more than one JSON object")
	}
	return args, nil
}
