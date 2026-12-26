package config

import "strings"

// SchemaType is what a JSON Schema's "type" names.
type SchemaType string

// The types a schema of the config is of.
const (
	SchemaBoolean SchemaType = "boolean"
	SchemaInteger SchemaType = "integer"
	SchemaNumber  SchemaType = "number"
	SchemaString  SchemaType = "string"
	SchemaArray   SchemaType = "array"
	SchemaObject  SchemaType = "object"
	SchemaNull    SchemaType = "null"
)

// Schema is one JSON Schema object. A keyword it does not hold is the
// zero of its field.
type Schema struct {
	Dialect, ID        string
	Ref                string
	Title, Description string
	Type               SchemaType
	// Nullable is a Type that takes null too.
	Nullable        bool
	Format, Pattern string
	Const           string
	Enum            []string
	AnyOf, OneOf    []Schema
	// Properties are in the order they are declared.
	Properties           []SchemaProperty
	Required             []string
	Items                *Schema
	MinItems             int64
	AdditionalProperties *Schema
	// Minimum and Maximum are an int64 or a float64, nil for no bound.
	Minimum, Maximum any
	Default          *SchemaDefault
	// Variants are the texts an editor offers for a free string.
	Variants     []string
	Placeholders []SchemaPlaceholder
	Defs         map[string]Schema
}

// SchemaProperty is a property of an object by its key.
type SchemaProperty struct {
	Name string
	Schema
}

// SchemaDefault is a default as a JSON tree; a nil Value is null.
type SchemaDefault struct{ Value any }

// SchemaPlaceholder is a placeholder a format takes.
type SchemaPlaceholder struct{ Name, Token, Sample, Description string }

const refPrefix = "#/$defs/"

// refTo is the schema named name among the defs.
func refTo(name string) Schema { return Schema{Ref: refPrefix + name} }

// RefName is the name of the def s refers to, "" for none.
func (s Schema) RefName() string { return strings.TrimPrefix(s.Ref, refPrefix) }

// isOnly reports whether values of s are of type t and never null.
func (s Schema) isOnly(t SchemaType) bool { return s.Type == t && !s.Nullable }

// nullable makes s accept null: an inline type gains "null", and what
// has none becomes anyOf [s, null].
func (s Schema) nullable() Schema {
	if s.Ref != "" || s.Type == "" {
		return Schema{AnyOf: []Schema{s, {Type: SchemaNull}}}
	}
	s.Nullable = true
	return s
}

func (s Schema) described(as string) Schema {
	s.Description = as
	return s
}

// tree is s as a JSON tree.
func (s Schema) tree() map[string]any {
	out := map[string]any{}
	for key, text := range map[string]string{
		"$schema": s.Dialect, "$id": s.ID, "$ref": s.Ref, "title": s.Title, "description": s.Description,
		"type": string(s.Type), "format": s.Format, "pattern": s.Pattern, "const": s.Const,
	} {
		if text != "" {
			out[key] = text
		}
	}
	if s.Nullable {
		out["type"] = []any{string(s.Type), string(SchemaNull)}
	}
	for key, list := range map[string][]any{
		"enum": anySlice(s.Enum), "required": anySlice(s.Required), "x-variants": anySlice(s.Variants),
		"anyOf": schemaTrees(s.AnyOf), "oneOf": schemaTrees(s.OneOf),
	} {
		if len(list) > 0 {
			out[key] = list
		}
	}
	for key, one := range map[string]*Schema{"items": s.Items, "additionalProperties": s.AdditionalProperties} {
		if one != nil {
			out[key] = one.tree()
		}
	}
	for key, bound := range map[string]any{"minimum": s.Minimum, "maximum": s.Maximum} {
		if bound != nil {
			out[key] = bound
		}
	}
	if s.MinItems > 0 {
		out["minItems"] = s.MinItems
	}
	if s.Default != nil {
		out["default"] = s.Default.Value
	}
	if s.Properties != nil {
		props := make(map[string]any, len(s.Properties))
		for _, p := range s.Properties {
			props[p.Name] = p.tree()
		}
		out["properties"] = props
	}
	if len(s.Placeholders) > 0 {
		placeholders := make([]any, len(s.Placeholders))
		for i, p := range s.Placeholders {
			placeholders[i] = map[string]any{"name": p.Name, "token": p.Token, "sample": p.Sample, "description": p.Description}
		}
		out["x-placeholders"] = placeholders
	}
	if len(s.Defs) > 0 {
		defs := make(map[string]any, len(s.Defs))
		for name, def := range s.Defs {
			defs[name] = def.tree()
		}
		out["$defs"] = defs
	}
	return out
}

func schemaTrees(schemas []Schema) []any {
	out := make([]any, len(schemas))
	for i, s := range schemas {
		out[i] = s.tree()
	}
	return out
}
