// Package wallpaper is the operations on the wallpapers of the outputs.
package wallpaper

import (
	"cmp"
	"context"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/shell/service/wallpaperipc"
)

// Noun is `lysctl wallpaper`.
func Noun(c *dial.Connections) op.Noun { return noun(onWallpaper1(c)) }

func noun(on op.Service[wallpapers]) op.Noun {
	return op.Noun{
		Name:    "wallpaper",
		Area:    op.Shell,
		Summary: "The wallpapers, and what changes them",
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), set(on), fit(on), cycle(on),
				step(on, "stop", "Stop changing the wallpapers, and keep those that show", wallpapers.StopCycling),
				step(on, "next", "Show the next wallpaper of the cycle", wallpapers.Next),
				step(on, "previous", "Show the previous wallpaper of the cycle", wallpapers.Previous),
				theming(on),
				step(on, "extract-colors", "Take the colors of the theme from the wallpaper again", wallpapers.ExtractColors),
				watch(on),
			}
		},
	}
}

// Cycling is what changes the wallpapers.
type Cycling struct {
	wallpaperipc.Cycling

	IntervalSeconds float64 `json:"interval_seconds"`
}

// State is the wallpapers that are set. Cycling is nil while nothing
// changes them, and ThemingOutput empty for the first output by name.
type State struct {
	Outputs       []wallpaperipc.OutputState `json:"outputs"`
	Cycling       *Cycling                   `json:"cycling"`
	ThemingOutput string                     `json:"theming_output"`
}

func stateOf(s wallpaperipc.State) State {
	state := State{Outputs: s.Outputs, ThemingOutput: s.ThemingOutput}
	if s.Cycling != nil {
		state.Cycling = &Cycling{Cycling: *s.Cycling, IntervalSeconds: s.Cycling.Interval.Seconds()}
	}
	return state
}

// byDefault stands on the command line for the theming output "".
const byDefault = "default"

var outputFields = op.Fields[wallpaperipc.OutputState]{
	{Label: "Output", Value: func(o wallpaperipc.OutputState) op.Value { return op.Text(o.Name) }},
	{Label: "Fit", Value: func(o wallpaperipc.OutputState) op.Value { return op.Text(o.Fit) }},
	{Label: "Wallpaper", Value: func(o wallpaperipc.OutputState) op.Value {
		if o.Path == "" {
			return op.Text("none set").In(op.Muted)
		}
		return op.Text(o.Path)
	}},
}

var stateFields = op.Fields[State]{
	{Label: "Cycling", Value: func(s State) op.Value { return op.YesNo(s.Cycling != nil) }},
	{Label: "Directory", Value: func(s State) op.Value { return s.ofCycle(func(c Cycling) op.Value { return op.Text(c.Directory) }) }},
	{Label: "Every", Value: func(s State) op.Value { return s.ofCycle(func(c Cycling) op.Value { return op.Duration(c.Interval) }) }},
	{Label: "Order", Value: func(s State) op.Value { return s.ofCycle(func(c Cycling) op.Value { return op.Text(c.Order) }) }},
	{Label: "Colors from", Value: func(s State) op.Value { return op.Text(cmp.Or(s.ThemingOutput, byDefault)) }},
}

// ofCycle is nothing while nothing cycles.
func (s State) ofCycle(value func(Cycling) op.Value) op.Value {
	if s.Cycling == nil {
		return op.Value{}
	}
	return value(*s.Cycling)
}

func (s State) view() op.Document {
	return slices.Concat(outputFields.Table("No output is connected.", nil)(s.Outputs), stateFields.Record(s))
}

func status(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, op.None, State]{
		Verb: "status", Effect: op.Read,
		Summary: "Show the wallpaper of every output, what changes them and where the colors come from",
		Run: func(ctx context.Context, w wallpapers, _ op.None) (State, error) {
			state, err := w.State(ctx)
			return stateOf(state), err
		},
		View: State.view,
	})
}

func outputParam(on op.Service[wallpapers], into *string, help string) op.Param {
	return op.Flag("output", into, help).Short('o').Completing(completing(on))
}

func completing(on op.Service[wallpapers]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, w wallpapers) ([]wallpaperipc.OutputState, error) {
		state, err := w.State(ctx)
		return state.Outputs, err
	}, func(o wallpaperipc.OutputState) op.Candidate { return op.Candidate{Value: o.Name, Help: o.Path} })
}

type setParams struct {
	Path   op.File
	Fit    *wallpapermode.FitMode
	Output string
}

func set(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, setParams, op.None]{
		Verb: "set", Effect: op.Write,
		Summary: "Show an image as the wallpaper",
		Help:    "It lasts until the shell ends or the configuration changes; lysctl config set wallpaper.wallpaper keeps it.",
		Examples: []op.Example{
			{Args: "beach.jpg", Does: "show beach.jpg on every output"},
			{Args: "beach.jpg --output DP-1 --fit center", Does: "show it on DP-1, at its own size"},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("file", &p.Path, "The image"),
				outputParam(on, &p.Output, "The name of an output, instead of every one"),
				op.Flag("fit", &p.Fit, "How to scale the image, instead of as before").Short('f'),
			}
		},
		Run: func(ctx context.Context, w wallpapers, p setParams) (op.None, error) {
			if err := w.Set(ctx, p.Output, string(p.Path)); err != nil || p.Fit == nil {
				return op.None{}, err
			}
			return op.None{}, w.SetFit(ctx, p.Output, *p.Fit)
		},
		View: op.Done,
	})
}

type fitParams struct {
	Mode   wallpapermode.FitMode
	Output string
}

func fit(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, fitParams, op.None]{
		Verb: "fit", Effect: op.Write,
		Summary:  "Set how the wallpaper is scaled",
		Help:     "fill covers the output and crops what is over, fit shows the whole image, center shows it at its own size, and stretch gives it the shape of the output.",
		Examples: []op.Example{{Args: "fit --output DP-1", Does: "show the whole image on DP-1"}},
		Params: func(p *fitParams) []op.Param {
			return []op.Param{
				op.Arg("mode", &p.Mode, "How to scale it"),
				outputParam(on, &p.Output, "The name of an output, instead of every one"),
			}
		},
		Run: func(ctx context.Context, w wallpapers, p fitParams) (op.None, error) {
			return op.None{}, w.SetFit(ctx, p.Output, p.Mode)
		},
		View: op.Done,
	})
}

type cycleParams struct {
	Directory op.File
	Every     time.Duration
	Order     wallpapermode.CyclingMode
}

func cycle(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, cycleParams, op.None]{
		Verb: "cycle", Effect: op.Write,
		Summary:  "Change the wallpapers to the images of a directory, one after the other",
		Examples: []op.Example{{Args: "~/Pictures --every 30m --order shuffle", Does: "show another picture every half an hour"}},
		Params: func(p *cycleParams) []op.Param {
			p.Every, p.Order = 5*time.Minute, wallpapermode.CyclingSequential
			return []op.Param{
				op.Arg("directory", &p.Directory, "The directory with the images"),
				op.Flag("every", &p.Every, "How long each image shows, in whole seconds").Short('e'),
				op.Flag("order", &p.Order, "By name, or in a random order"),
			}
		},
		Run: func(ctx context.Context, w wallpapers, p cycleParams) (op.None, error) {
			return op.None{}, w.StartCycling(ctx, string(p.Directory), p.Every, p.Order)
		},
		View: op.Done,
	})
}

func step(on op.Service[wallpapers], verb, summary string, do func(wallpapers, context.Context) error) op.Operation {
	return op.New(on, op.Spec[wallpapers, op.None, op.None]{
		Verb: verb, Effect: op.Write,
		Summary: summary,
		Run:     func(ctx context.Context, w wallpapers, _ op.None) (op.None, error) { return op.None{}, do(w, ctx) },
		View:    op.Done,
	})
}

// Theming is the output whose wallpaper the colors come from, "" for the
// first by name.
type Theming struct {
	Output string `json:"theming_output"`
}

func (t Theming) view() op.Document { return op.Answer(op.Text(cmp.Or(t.Output, byDefault))) }

type themingParams struct{ Output *string }

func theming(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, themingParams, Theming]{
		Verb: "theming", Effect: op.Write,
		Summary:  "Print or set the output whose wallpaper the colors of the theme come from",
		Help:     "Without OUTPUT it is printed. " + byDefault + " is the first output by name.",
		Examples: []op.Example{{Args: "DP-1", Does: "take the colors from the wallpaper of DP-1"}},
		Params: func(p *themingParams) []op.Param {
			outputs := completing(on)
			return []op.Param{
				op.OptionalArg("output", &p.Output, "The name of an output, or "+byDefault).Completing(func(ctx context.Context) ([]op.Candidate, error) {
					candidates, err := outputs(ctx)
					if err != nil {
						return nil, err
					}
					return append(candidates, op.Candidate{Value: byDefault, Help: "The first output by name"}), nil
				}),
			}
		},
		Run: func(ctx context.Context, w wallpapers, p themingParams) (Theming, error) {
			if p.Output == nil {
				state, err := w.State(ctx)
				return Theming{Output: state.ThemingOutput}, err
			}
			output := *p.Output
			if output == byDefault {
				output = ""
			}
			return Theming{Output: output}, w.SetThemingOutput(ctx, output)
		},
		View: Theming.view,
	})
}

func watch(on op.Service[wallpapers]) op.Operation {
	return op.Watch(on, op.WatchSpec[wallpapers, op.None, State]{
		Verb:    "watch",
		Summary: "Print what status shows now, and whenever that changes",
		Run: func(ctx context.Context, w wallpapers, _ op.None) iter.Seq2[State, error] {
			return func(yield func(State, error) bool) {
				for state, err := range w.Follow(ctx) {
					if !yield(stateOf(state), err) {
						return
					}
				}
			}
		},
		View: State.view,
	})
}
