package op_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/jsontype"
)

type mood string

func (mood) Values() []string { return []string{"good", "bad"} }

type word struct{ text string }

func (w word) MarshalText() ([]byte, error) { return []byte(w.text), nil }

type wire struct{ Hidden int }

func (wire) MarshalJSON() ([]byte, error) { return []byte(`[1]`), nil }

type base struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type extra struct {
	Note string `json:"note"`
}

type tree struct {
	base
	*extra
	Name     word                     `json:"name"`
	Mood     mood                     `json:"mood,omitempty"`
	Ratio    *float64                 `json:"ratio"`
	At       time.Time                `json:"at"`
	Bytes    []byte                   `json:"bytes"`
	Raw      jsontext.Value           `json:"raw"`
	Wire     wire                     `json:"wire"`
	Named    map[string]map[mood]bool `json:"named"`
	Children []tree                   `json:"children"`
	Parent   *tree                    `json:"parent,omitzero"`
	Skipped  int                      `json:"-"`
	Untagged int
	hidden   int
}

func member(t *testing.T, s *op.Shape, name string) op.Member {
	t.Helper()
	i := slices.IndexFunc(s.Members, func(m op.Member) bool { return m.Name == name })
	if i < 0 {
		t.Fatalf("no member %s in %+v", name, s.Members)
	}
	return s.Members[i]
}

func TestAShapeIsWhatJSONWrites(t *testing.T) {
	shape := op.ShapeOf(reflect.TypeFor[tree]())
	text := op.Shape{Type: jsontype.String}
	for name, want := range map[string]op.Member{
		"id":       {Shape: &op.Shape{Type: jsontype.Integer}},
		"note":     {Shape: &text, Optional: true},
		"name":     {Shape: &text},
		"mood":     {Shape: &op.Shape{Type: jsontype.String, Values: []string{"good", "bad"}}, Optional: true},
		"ratio":    {Shape: &op.Shape{Type: jsontype.Number, Nullable: true}},
		"at":       {Shape: &text},
		"bytes":    {Shape: &text},
		"raw":      {Shape: &op.Shape{Type: op.Any}},
		"wire":     {Shape: &op.Shape{Type: op.Any}},
		"named":    {Shape: &op.Shape{Type: jsontype.Object, Items: &op.Shape{Type: jsontype.Object, Items: &op.Shape{Type: jsontype.Boolean}}}},
		"Untagged": {Shape: &op.Shape{Type: jsontype.Integer}},
	} {
		want.Name = name
		if got := member(t, shape, name); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v of %+v, want %+v of %+v", name, got, got.Shape, want, want.Shape)
		}
	}
	if children := member(t, shape, "children").Shape; children.Type != jsontype.Array || children.Items != shape {
		t.Errorf("the children are %+v, want an array of the shape itself", children)
	}
	parent := member(t, shape, "parent")
	if !parent.Optional || !parent.Shape.Nullable || member(t, parent.Shape, "parent").Shape != parent.Shape {
		t.Errorf("the parent is %+v of %+v, want one that is left out and holds itself", parent, parent.Shape)
	}

	full := tree{extra: &extra{}, Mood: "good", Raw: jsontext.Value("1"), Parent: &tree{Raw: jsontext.Value("1")}, hidden: 1}
	written, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(written, &object); err != nil {
		t.Fatal(err)
	}
	named := make([]string, len(shape.Members))
	for i, m := range shape.Members {
		named[i] = m.Name
	}
	slices.Sort(named)
	if want := slices.Sorted(maps.Keys(object)); !slices.Equal(named, want) {
		t.Errorf("the shape names %q, JSON has %q", named, want)
	}
}

func TestAnOperationKnowsItsResult(t *testing.T) {
	if got := echo().Returns; got != reflect.TypeFor[params]() {
		t.Errorf("the result is a %s", got)
	}
	if got := op.ShapeOf(reflect.TypeFor[op.None]()); got.Type != jsontype.Object || got.Members == nil || len(got.Members) != 0 {
		t.Errorf("None is %+v, want an object with nothing in it", got)
	}
}

func TestATypeWithoutJSONHasNoShape(t *testing.T) {
	for name, t0 := range map[string]reflect.Type{
		"has no JSON form": reflect.TypeFor[struct{ Wait time.Duration }](),
		"chan int":         reflect.TypeFor[[]chan int](),
		`the JSON option "string"`: reflect.TypeFor[struct {
			N int `json:"n,string"`
		}](),
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got, _ := recover().(string); !strings.Contains(got, name) {
					t.Errorf("got %q, want a panic that says %q", got, name)
				}
			}()
			op.ShapeOf(t0)
		})
	}
}
