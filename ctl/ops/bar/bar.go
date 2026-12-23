// Package bar is the operations on the bars of the shell, one an output.
package bar

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/changed"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/shell/service/baripc"
)

// Noun is `lysctl bar`.
func Noun(c *dial.Connections) op.Noun { return noun(onBar1(c)) }

func noun(on op.Service[bars]) op.Noun {
	return op.Noun{
		Name:    "bar",
		Area:    op.Shell,
		Summary: "The bars of the outputs: showing, hiding and using them",
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on),
				change(on, everyOutput, changeSpec{
					verb: "show", summary: "Show a hidden bar",
					do: bars.Show,
				}),
				change(on, everyOutput, changeSpec{
					verb: "hide", summary: "Hide a bar until it is shown again",
					do: bars.Hide,
				}),
				change(on, everyOutput, changeSpec{
					verb: "toggle", summary: "Hide a bar, or show a hidden one",
					help: "Without OUTPUT every bar is shown when one is hidden, and all are hidden when none is.",
					do:   bars.Toggle,
				}),
				change(on, everyOutput, changeSpec{
					verb: "reveal", summary: "Show for a few seconds a bar that hides by itself",
					do: bars.Reveal,
				}),
				change(on, focusedOutput, changeSpec{
					verb: "focus", summary: "Give a bar the keyboard",
					help: "The arrows walk its modules, Enter or Space opens one, and Escape leaves.",
					do:   bars.Focus,
				}),
				change(on, focusedOutput, changeSpec{
					verb: "dashboard", summary: "Open the dashboard of a bar, or close it",
					do: bars.ToggleDashboard,
				}),
				watch(on),
			}
		},
	}
}

func stateValue(o baripc.Output) op.Value {
	if o.Hidden {
		return op.Text("hidden").In(op.Muted)
	}
	return op.Text("shown")
}

var outputFields = op.Fields[baripc.Output]{
	{Label: "Output", Value: func(o baripc.Output) op.Value { return op.Text(o.Name) }},
	{Label: "Bar", Value: stateValue},
}

func list(on op.Service[bars]) op.Operation {
	return op.New(on, op.Spec[bars, op.None, []baripc.Output]{
		Verb: "list", Effect: op.Read,
		Summary: "List the outputs that have a bar, and whether it is hidden",
		Run: func(ctx context.Context, b bars, _ op.None) ([]baripc.Output, error) {
			return b.Outputs(ctx)
		},
		View: outputFields.Table("No output has a bar.", nil),
	})
}

type outputParams struct{ Output string }

// What the name of an output says of one that is left out.
const (
	everyOutput   = "The name of an output, every one when left out"
	focusedOutput = "The name of an output, the focused one when left out"
)

// changeSpec is an operation that does something to the bar of an output.
type changeSpec struct {
	verb, summary, help string
	do                  func(b bars, ctx context.Context, output string) error
}

func change(on op.Service[bars], outputHelp string, spec changeSpec) op.Operation {
	return op.New(on, op.Spec[bars, outputParams, op.None]{
		Verb: spec.verb, Effect: op.Write,
		Summary: spec.summary, Help: spec.help,
		Params: func(p *outputParams) []op.Param {
			return []op.Param{op.OptionalArg("output", &p.Output, outputHelp).Completing(named.Completing(on,
				func(ctx context.Context, b bars) ([]baripc.Output, error) { return b.Outputs(ctx) },
				func(o baripc.Output) op.Candidate {
					return op.Candidate{Value: o.Name, Help: stateValue(o).Text}
				}))}
		},
		Run: func(ctx context.Context, b bars, p outputParams) (op.None, error) {
			return op.None{}, spec.do(b, ctx, p.Output)
		},
		View: op.Done,
	})
}

// Change is the bar of an output as it is now, or was when it went.
type Change struct {
	baripc.Output
	Gone bool `json:"gone"`
}

func (c Change) view() op.Document {
	state := stateValue(c.Output)
	if c.Gone {
		state = op.Text("gone").In(op.Muted)
	}
	return op.Answer(op.Text(c.Name), state)
}

func watch(on op.Service[bars]) op.Operation {
	return op.Watch(on, op.WatchSpec[bars, op.None, Change]{
		Verb:    "watch",
		Summary: "Print each bar now and when it comes, is hidden or shown, or goes",
		Run: func(ctx context.Context, b bars, _ op.None) iter.Seq2[Change, error] {
			return changes(b.Follow(ctx))
		},
		View: Change.view,
	})
}

func changes(lists iter.Seq2[[]baripc.Output, error]) iter.Seq2[Change, error] {
	return func(yield func(Change, error) bool) {
		same := func(a, b baripc.Output) bool { return a.Name == b.Name }
		equal := func(a, b baripc.Output) bool { return a == b }
		for change, err := range changed.Of(lists, same, equal) {
			if !yield(Change{Output: change.Item, Gone: change.Gone}, err) {
				return
			}
		}
	}
}
