// Package wallpaper is the operations on the wallpapers of the outputs.
package wallpaper

import (
	"cmp"
	"context"
	"iter"
	"slices"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("wallpaper-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				status(on), set(on), fit(on), cycle(on),
				step(on, "stop", locale.Key("wallpaper-stop"), wallpapers.StopCycling),
				step(on, "next", locale.Key("wallpaper-next"), wallpapers.Next),
				step(on, "previous", locale.Key("wallpaper-previous"), wallpapers.Previous),
				theming(on),
				step(on, "extract-colors", locale.Key("wallpaper-extract-colors"), wallpapers.ExtractColors),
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

const outputHelp locale.Key = "wallpaper-param-output"

var outputFields = op.Fields[wallpaperipc.OutputState]{
	{Label: "ctl-label-output", Value: func(o wallpaperipc.OutputState) op.Value { return op.Text(o.Name) }},
	{Label: "wallpaper-label-fit", Value: func(o wallpaperipc.OutputState) op.Value { return op.Text(o.Fit) }},
	{Label: "wallpaper-label-wallpaper", Value: func(o wallpaperipc.OutputState) op.Value {
		if o.Path == "" {
			return op.Message(locale.Key("wallpaper-none-set")).In(op.Muted)
		}
		return op.Text(o.Path)
	}},
}

var stateFields = op.Fields[State]{
	{Label: "wallpaper-label-cycling", Value: func(s State) op.Value { return op.YesNo(s.Cycling != nil) }},
	{Label: "wallpaper-label-directory", Value: func(s State) op.Value { return s.ofCycle(func(c Cycling) op.Value { return op.Text(c.Directory) }) }},
	{Label: "wallpaper-label-every", Value: func(s State) op.Value { return s.ofCycle(func(c Cycling) op.Value { return op.Duration(c.Interval) }) }},
	{Label: "wallpaper-label-order", Value: func(s State) op.Value { return s.ofCycle(func(c Cycling) op.Value { return op.Text(c.Order) }) }},
	{Label: "wallpaper-label-colors-from", Value: func(s State) op.Value { return op.Text(cmp.Or(s.ThemingOutput, byDefault)) }},
}

// ofCycle is nothing while nothing cycles.
func (s State) ofCycle(value func(Cycling) op.Value) op.Value {
	if s.Cycling == nil {
		return op.Value{}
	}
	return value(*s.Cycling)
}

func (s State) view() op.Document {
	return slices.Concat(outputFields.Table(locale.Key("wallpaper-status-empty"), nil)(s.Outputs), stateFields.Record(s))
}

func status(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, op.None, State]{
		Verb: "status", Effect: op.Read,
		Summary: locale.Key("wallpaper-status"),
		Run: func(ctx context.Context, w wallpapers, _ op.None) (State, error) {
			state, err := w.State(ctx)
			return stateOf(state), err
		},
		View: State.view,
	})
}

func outputParam(on op.Service[wallpapers], into *string, help locale.Text) op.Param {
	return op.Flag("output", into, help).Short('o').Completing(completing(on))
}

func completing(on op.Service[wallpapers]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, w wallpapers) ([]wallpaperipc.OutputState, error) {
		state, err := w.State(ctx)
		return state.Outputs, err
	}, func(o wallpaperipc.OutputState) op.Candidate {
		return op.Candidate{Value: o.Name, Help: locale.Verbatim(o.Path)}
	})
}

type setParams struct {
	Path   op.File
	Fit    *wallpapermode.FitMode
	Output string
}

func set(on op.Service[wallpapers]) op.Operation {
	return op.New(on, op.Spec[wallpapers, setParams, op.None]{
		Verb: "set", Effect: op.Write,
		Summary: locale.Key("wallpaper-set"),
		Help:    locale.Key("wallpaper-set-help"),
		Examples: []op.Example{
			{Args: "beach.jpg", Does: locale.Key("wallpaper-set-example-1")},
			{Args: "beach.jpg --output DP-1 --fit center", Does: locale.Key("wallpaper-set-example-2")},
		},
		Params: func(p *setParams) []op.Param {
			return []op.Param{
				op.Arg("file", &p.Path, locale.Key("wallpaper-set-file")),
				outputParam(on, &p.Output, outputHelp),
				op.Flag("fit", &p.Fit, locale.Key("wallpaper-set-fit")).Short('f'),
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
		Summary: locale.Key("wallpaper-fit"),
		Help: locale.Say("wallpaper-fit-help",
			locale.Str("fill", string(wallpapermode.FitFill)), locale.Str("fit", string(wallpapermode.FitFit)),
			locale.Str("center", string(wallpapermode.FitCenter)), locale.Str("stretch", string(wallpapermode.FitStretch))),
		Examples: []op.Example{{Args: "fit --output DP-1", Does: locale.Key("wallpaper-fit-example-1")}},
		Params: func(p *fitParams) []op.Param {
			return []op.Param{
				op.Arg("mode", &p.Mode, locale.Key("wallpaper-fit-mode")),
				outputParam(on, &p.Output, outputHelp),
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
		Summary:  locale.Key("wallpaper-cycle"),
		Examples: []op.Example{{Args: "~/Pictures --every 30m --order shuffle", Does: locale.Key("wallpaper-cycle-example-1")}},
		Params: func(p *cycleParams) []op.Param {
			p.Every, p.Order = 5*time.Minute, wallpapermode.CyclingSequential
			return []op.Param{
				op.Arg("directory", &p.Directory, locale.Key("wallpaper-cycle-directory")),
				op.Flag("every", &p.Every, locale.Key("wallpaper-cycle-every")).Short('e'),
				op.Flag("order", &p.Order, locale.Key("wallpaper-cycle-order")),
			}
		},
		Run: func(ctx context.Context, w wallpapers, p cycleParams) (op.None, error) {
			return op.None{}, w.StartCycling(ctx, string(p.Directory), p.Every, p.Order)
		},
		View: op.Done,
	})
}

func step(on op.Service[wallpapers], verb string, summary locale.Text, do func(wallpapers, context.Context) error) op.Operation {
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
		Summary:  locale.Key("wallpaper-theming"),
		Help:     locale.Say("wallpaper-theming-help", locale.Str("default", byDefault)),
		Examples: []op.Example{{Args: "DP-1", Does: locale.Key("wallpaper-theming-example-1")}},
		Params: func(p *themingParams) []op.Param {
			outputs := completing(on)
			return []op.Param{
				op.OptionalArg("output", &p.Output, locale.Say("wallpaper-theming-output", locale.Str("default", byDefault))).Completing(func(ctx context.Context) ([]op.Candidate, error) {
					candidates, err := outputs(ctx)
					if err != nil {
						return nil, err
					}
					return append(candidates, op.Candidate{Value: byDefault, Help: locale.Key("wallpaper-first-output")}), nil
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
		Summary: locale.Key("wallpaper-watch"),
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
