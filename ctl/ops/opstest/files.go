package opstest

import (
	"encoding/json/jsontext"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
)

func called(t *testing.T, noun op.Noun, verb string) op.Operation {
	t.Helper()
	operations := noun.Operations()
	i := slices.IndexFunc(operations, func(o op.Operation) bool { return o.Verb == verb })
	if i < 0 {
		t.Fatalf("%s has no operation %s", noun.Name, verb)
	}
	return operations[i]
}

// Files is the files that a call of an operation tells that it would touch,
// with its arguments as a JSON object.
func Files(t *testing.T, noun op.Noun, verb, args string) (op.Files, error) {
	t.Helper()
	call := called(t, noun, verb).Call()
	if err := call.Decode(jsontext.Value(args)); err != nil {
		t.Fatal(err)
	}
	return call.Files(t.Context())
}
