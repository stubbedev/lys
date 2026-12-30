package typeschema

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

type color string

func (color) Values() []string { return []string{"red", "green"} }

type word string

func (word) Pattern() string { return "^[a-z]+$" }

type percent int

func (percent) Bounds() (least, greatest int) { return 1, 100 }
func (percent) Default() any                  { return 50 }

type point struct {
	X int `yaml:"x" json:"across"`
}

type everything struct {
	Name   string           `yaml:"name" doc:"What it is called."`
	Word   word             `yaml:"word,omitempty"`
	Color  *color           `yaml:"color,omitempty"`
	Size   percent          `yaml:"size,omitempty"`
	On     bool             `yaml:"on,omitempty"`
	Points []point          `yaml:"points,flow,omitempty"`
	By     map[color]string `yaml:"by,omitempty"`
	Any    map[string]point `yaml:"any,omitempty"`
	Kind   string           `yaml:"kind,omitempty" enum:"a,b"`
	Raw    json.RawMessage  `yaml:"raw,omitempty"`
}

func TestTheSchemaIsWhatTheTypesSay(t *testing.T) {
	schema, required := Object(reflect.TypeFor[everything](), "yaml")
	if !slices.Equal(required, []string{"name"}) {
		t.Errorf("required %q, want the name alone", required)
	}
	got, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	const pointSchema = `{"additionalProperties":false,"properties":{"x":{"type":"integer"}},"required":["x"],"type":"object"}`
	const want = `{"additionalProperties":false,"properties":{` +
		`"any":{"additionalProperties":` + pointSchema + `,"type":"object"},` +
		`"by":{"additionalProperties":{"type":"string"},"propertyNames":{"enum":["red","green"]},"type":"object"},` +
		`"color":{"enum":["red","green"],"type":"string"},` +
		`"kind":{"enum":["a","b"],"type":"string"},` +
		`"name":{"description":"What it is called.","type":"string"},` +
		`"on":{"type":"boolean"},` +
		`"points":{"items":` + pointSchema + `,"type":"array"},` +
		`"raw":{"type":"object"},` +
		`"size":{"default":50,"maximum":100,"minimum":1,"type":"integer"},` +
		`"word":{"pattern":"^[a-z]+$","type":"string"}},` +
		`"required":["name"],"type":"object"}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestATypeWithoutASchemaPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a float got a schema")
		}
	}()
	Object(reflect.TypeFor[struct {
		F float32 `json:"f"`
	}](), "json")
}
