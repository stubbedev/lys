// Package bar is the operations on the bars of the shell, one an output.
package bar

import (
	"context"
	"iter"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("bar-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on),
				change(on, everyOutput, changeSpec{
					verb: "show", summary: locale.Key("bar-show"),
					do: bars.Show,
				}),
				change(on, everyOutput, changeSpec{
					verb: "hide", summary: locale.Key("bar-hide"),
					do: bars.Hide,
				}),
				change(on, everyOutput, changeSpec{
					verb: "toggle", summary: locale.Key("bar-toggle"),
					help: locale.Key("bar-toggle-help"),
					do:   bars.Toggle,
				}),
				change(on, everyOutput, changeSpec{
					verb: "reveal", summary: locale.Key("bar-reveal"),
					do: bars.Reveal,
				}),
				change(on, focusedOutput, changeSpec{
					verb: "focus", summary: locale.Key("bar-focus"),
					help: locale.Key("bar-focus-help"),
					do:   bars.Focus,
				}),
				change(on, focusedOutput, changeSpec{
					verb: "dashboard", summary: locale.Key("bar-dashboard"),
					do: bars.ToggleDashboard,
				}),
				watch(on),
			}
		},
	}
}

func stateValue(o baripc.Output) op.Value {
	if o.Hidden {
		return op.Message(locale.Key("bar-hidden")).In(op.Muted)
	}
	return op.Message(locale.Key("bar-shown"))
}

var outputFields = op.Fields[baripc.Output]{
	{Label: "ctl-label-output", Value: func(o baripc.Output) op.Value { return op.Text(o.Name) }},
	{Label: "bar-label-bar", Value: stateValue},
}

func list(on op.Service[bars]) op.Operation {
	return op.New(on, op.Spec[bars, op.None, []baripc.Output]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("bar-list"),
		Run: func(ctx context.Context, b bars, _ op.None) ([]baripc.Output, error) {
			return b.Outputs(ctx)
		},
		View: outputFields.Table(locale.Key("bar-list-empty"), nil),
	})
}

type outputParams struct{ Output string }

// What the name of an output says of one that is left out.
const (
	everyOutput   locale.Key = "bar-param-every-output"
	focusedOutput locale.Key = "bar-param-focused-output"
)

// changeSpec is an operation that does something to the bar of an output.
type changeSpec struct {
	verb          string
	summary, help locale.Text
	do            func(b bars, ctx context.Context, output string) error
}

func change(on op.Service[bars], outputHelp locale.Key, spec changeSpec) op.Operation {
	return op.New(on, op.Spec[bars, outputParams, op.None]{
		Verb: spec.verb, Effect: op.Write,
		Summary: spec.summary, Help: spec.help,
		Params: func(p *outputParams) []op.Param {
			return []op.Param{op.OptionalArg("output", &p.Output, outputHelp).Completing(named.Completing(on,
				func(ctx context.Context, b bars) ([]baripc.Output, error) { return b.Outputs(ctx) },
				func(o baripc.Output) op.Candidate {
					return op.Candidate{Value: o.Name, Help: stateValue(o).Said}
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
		state = op.Message(locale.Key("bar-gone")).In(op.Muted)
	}
	return op.Answer(op.Text(c.Name), state)
}

func watch(on op.Service[bars]) op.Operation {
	return op.Watch(on, op.WatchSpec[bars, op.None, Change]{
		Verb:    "watch",
		Summary: locale.Key("bar-watch"),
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
