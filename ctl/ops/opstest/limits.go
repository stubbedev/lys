package opstest

import (
	"context"
	"encoding/json/jsontext"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/op"
)

// Denied is limits that keep off these names, and all that is below a path.
type Denied map[op.Scope][]string

func below(path, folder string) bool { return strings.HasPrefix(path+"/", folder+"/") }

func (d Denied) allows(scope op.Scope, name string) bool {
	switch scope {
	case op.Path:
		return !slices.ContainsFunc(d[op.Path], func(denied string) bool { return below(name, denied) })
	case op.Tree:
		return d.allows(op.Path, name) && !slices.ContainsFunc(d[op.Path], func(denied string) bool { return below(denied, name) })
	default:
		return !slices.Contains(d[scope], name)
	}
}

// Case is a call of an operation within limits: its verb, its arguments as a
// JSON object, and what it answers as JSON, or the error it ends with.
type Case struct {
	Denied Denied
	Verb   string
	Args   string
	Want   string
	Fails  string
}

// Run runs the case on noun.
func (c Case) Run(t *testing.T, noun op.Noun) {
	t.Helper()
	got, err := c.answer(t.Context(), t, noun)
	var failure string
	if err != nil {
		got, failure = "", strings.TrimPrefix(err.Error(), noun.Name+" "+c.Verb+": ")
	}
	if got != c.Want || failure != c.Fails {
		t.Errorf("%s %s without %v:\n%s %s\nwant\n%s %s", c.Verb, c.Args, c.Denied, got, failure, c.Want, c.Fails)
	}
}

func (c Case) answer(ctx context.Context, t *testing.T, noun op.Noun) (string, error) {
	t.Helper()
	operations := noun.Operations()
	i := slices.IndexFunc(operations, func(o op.Operation) bool { return o.Verb == c.Verb })
	if i < 0 {
		t.Fatalf("%s has no operation %s", noun.Name, c.Verb)
	}
	if !operations[i].Limited {
		t.Errorf("%s %s declares no limits", noun.Name, c.Verb)
	}
	call := operations[i].Call()
	if err := call.Decode(jsontext.Value(c.Args)); err != nil {
		return "", err
	}
	result, err := call.Run(op.WithLimits(ctx, c.Denied.allows))
	if err != nil {
		return "", err
	}
	text, err := op.JSON(result.Data)
	return string(text), err
}
