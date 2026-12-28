package tool

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/agents/agentsapi"
)

type item struct {
	Name string `json:"name" doc:"what it is called"`
	Kind string `json:"kind,omitempty" enum:"a,b"`
}

type arguments struct {
	Path  string   `json:"path" doc:"where"`
	Count int      `json:"count,omitempty"`
	All   bool     `json:"all,omitempty"`
	Items []item   `json:"items,omitempty"`
	Tags  []string `json:"tags,omitempty"`
}

func TestATypedToolReadsWhatItsSchemaAsksFor(t *testing.T) {
	var got arguments
	defined := Define(Spec{Name: "thing"}, func(_ context.Context, args arguments) (Plan, error) {
		got = args
		return Plan{Action: args.Path}, nil
	})
	schema, err := json.Marshal(defined.Spec().Schema)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"additionalProperties":false,"properties":{"all":{"type":"boolean"},"count":{"type":"integer"},` +
		`"items":{"items":{"additionalProperties":false,"properties":{"kind":{"enum":["a","b"],"type":"string"},"name":{"description":"what it is called","type":"string"}},"required":["name"],"type":"object"},"type":"array"},` +
		`"path":{"description":"where","type":"string"},"tags":{"items":{"type":"string"},"type":"array"}},"required":["path"],"type":"object"}`
	if string(schema) != want {
		t.Errorf("schema\n%s\nwant\n%s", schema, want)
	}
	if plan, err := defined.Plan(t.Context(), json.RawMessage(`{"path":"/a","count":3,"items":[{"name":"x"}]}`)); err != nil || plan.Action != "/a" || got.Count != 3 || got.Items[0].Name != "x" {
		t.Errorf("planned %+v from %+v, %v", plan, got, err)
	}
	for args, says := range map[string]string{
		`{}`:                      `the arguments of thing: "path" is missing`,
		`[]`:                      "not a JSON object",
		`{"path":"/a"`:            "not a JSON object",
		`{"path":3}`:              `"path" is a number, not a string`,
		`{"path":"/a","cuont":3}`: `unknown field "cuont"`,
	} {
		if _, err := defined.Plan(t.Context(), json.RawMessage(args)); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", args, err, says)
		}
	}
}

type jobs map[agentsapi.JobID]bool

func (j jobs) Stop(id agentsapi.JobID) error {
	if !j[id] {
		return ErrNoJob
	}
	delete(j, id)
	return nil
}

type closer func()

func (c closer) Close() error { c(); return nil }

func TestKitsJoinAndAreClosedTogether(t *testing.T) {
	var closed []string
	kit := func(name string, err error) Kit {
		return func(context.Context, Place) (Set, error) {
			return Set{
				Tools:   []Tool{Define(Spec{Name: name}, func(context.Context, struct{}) (Plan, error) { return Plan{}, nil })},
				Jobs:    []Jobs{jobs{agentsapi.JobID(name): true}},
				Closers: []io.Closer{closer(func() { closed = append(closed, name) })},
			}, err
		}
	}
	set, err := Join(kit("one", nil), kit("two", nil))(t.Context(), Place{})
	if err != nil {
		t.Fatal(err)
	}
	if found, err := set.Find("two"); err != nil || found.Spec().Name != "two" {
		t.Errorf("found %v, %v", found, err)
	}
	if _, err := set.Find("three"); err == nil || err.Error() != `there is no tool "three"; the tools are one, two` {
		t.Errorf("no such tool: %v", err)
	}
	if err := set.StopJob("two"); err != nil {
		t.Error(err)
	}
	if err := set.StopJob("two"); !errors.Is(err, ErrNoJob) {
		t.Errorf("a job that was stopped: %v", err)
	}
	if err := set.Close(); err != nil || !slices.Equal(closed, []string{"two", "one"}) {
		t.Errorf("closed %v, %v", closed, err)
	}
	closed = nil
	broken := errors.New("broken")
	if _, err := Join(kit("one", nil), kit("two", broken))(t.Context(), Place{}); !errors.Is(err, broken) || !slices.Equal(closed, []string{"one"}) {
		t.Errorf("a kit that fails: %v, closed %v", err, closed)
	}
}
