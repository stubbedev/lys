package config

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/desktop/config/internal/schemadoc"
	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/lib/jsontype"
)

// TestSchemaDocsAreCurrent fails when schemadoc_gen.go is stale:
// run `go generate ./config`.
func TestSchemaDocsAreCurrent(t *testing.T) {
	want, err := schemadoc.Generate(".", "config")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(schemadoc.OutputName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("schemadoc_gen.go is stale; run `go generate ./config`")
	}
}

// A struct's properties are in the order they are declared, which the
// docs follow.
func TestPropertiesAreInDeclarationOrder(t *testing.T) {
	var got []string
	for _, p := range newSchemaGen().structSchema(typeOf[placeFields]()).Properties {
		got = append(got, p.Name)
	}
	if want := []string{"name", "latitude", "longitude"}; !slices.Equal(got, want) {
		t.Errorf("the properties are %q, want %q", got, want)
	}
}

// A schema's JSON holds the keywords it has and no other: a default of
// null is one, a bound of 0 too.
func TestASchemasJSONHoldsWhatItHas(t *testing.T) {
	for want, s := range map[string]Schema{
		`{}`:                {},
		`{"type":"string"}`: {Type: jsontype.String},
		`{"default":null,"type":["string","null"]}`:            Schema{Type: jsontype.String, Default: &SchemaDefault{}}.nullable(),
		`{"minimum":0,"type":"integer"}`:                       {Type: jsontype.Integer, Minimum: int64(0)},
		`{"properties":{},"type":"object"}`:                    {Type: jsontype.Object, Properties: []SchemaProperty{}},
		`{"anyOf":[{"$ref":"#/$defs/Place"},{"type":"null"}]}`: refTo("Place").nullable(),
		`{"items":{"const":"a","type":"string"},"minItems":1}`: {Items: &Schema{Type: jsontype.String, Const: "a"}, MinItems: 1},
	} {
		if got := marshalJSON(s.tree()); got != want {
			t.Errorf("%+v is written %s, want %s", s, got, want)
		}
	}
	if got := refTo("Place").RefName(); got != "Place" {
		t.Errorf("a reference to Place names %q", got)
	}
	if got := (Schema{Type: jsontype.String}).RefName(); got != "" {
		t.Errorf("a string refers to %q", got)
	}
}

// TestGenerateSchemaIsIndented pins the form the committed schema file
// is written in without a formatter: two-space indentation, not the
// compact form the writer builds it from.
func TestGenerateSchemaIsIndented(t *testing.T) {
	got := GenerateSchema(settingslocale.English)
	var compact, indented bytes.Buffer
	if err := json.Compact(&compact, []byte(got)); err != nil {
		t.Fatal(err)
	}
	if got == compact.String() {
		t.Fatal("the schema is compact")
	}
	if err := json.Indent(&indented, compact.Bytes(), "", "  "); err != nil {
		t.Fatal(err)
	}
	if got != indented.String()+"\n" {
		t.Error("the schema is not indented by two spaces")
	}
	if !strings.HasPrefix(got, "{\n  \"$defs\": {\n    \"") {
		t.Errorf("the schema does not open with its sorted $defs: %q", got[:min(len(got), 40)])
	}
}
