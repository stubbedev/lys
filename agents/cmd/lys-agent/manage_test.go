package main

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stubbedev/lys/ctl/cli"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/agent"
)

func TestCommandsOnSessionsAndModels(t *testing.T) {
	says := func(noun, verb string) op.Operation {
		return op.New(op.Service[struct{}]{Name: locale.Verbatim("a fake"), Provider: "a test", Dial: func(context.Context) (struct{}, error) { return struct{}{}, nil }},
			op.Spec[struct{}, op.None, string]{
				Verb: verb, Effect: op.Read, Summary: locale.Verbatim(verb),
				Run:  func(context.Context, struct{}, op.None) (string, error) { return noun + " " + verb, nil },
				View: func(s string) op.Document { return op.Answer(op.Text(s)) },
			})
	}
	var nouns []op.Noun
	for _, name := range []string{agent.SessionsNoun, agent.ModelsNoun} {
		nouns = append(nouns, op.Noun{Name: name, Summary: locale.Verbatim(name), Declare: func() []op.Operation {
			return []op.Operation{says(name, "list"), says(name, "show")}
		}})
	}
	for args, want := range map[string]struct {
		status int
		out    string
	}{
		"sessions":        {0, "sessions list\n"},
		"sessions show":   {0, "sessions show\n"},
		"models":          {0, "models list\n"},
		"models --json":   {0, `"models list"` + "\n"},
		"sessions forget": {int(op.Misused), ""},
	} {
		var out strings.Builder
		at := invocation{nouns: nouns, streams: cli.Streams{In: strings.NewReader(""), Out: cli.Screen{Writer: &out}, Err: cli.Screen{Writer: io.Discard}}}
		status, err := at.command(t.Context(), strings.Fields(args))
		if err != nil || status != want.status || out.String() != want.out {
			t.Errorf("%s: %d, %q, %v; want %d, %q", args, status, out.String(), err, want.status, want.out)
		}
	}
}
