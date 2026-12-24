package output

import (
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/wmipc"
)

// offered is a mode of an output, as a row shows it.
type offered struct {
	output wmipc.OutputModes
	mode   wmipc.OfferedMode
}

func (o offered) state() op.Value {
	var words []string
	if !o.output.Enabled {
		words = append(words, "disabled")
	}
	if o.mode.Preferred {
		words = append(words, "preferred")
	}
	return op.Text(strings.Join(words, ", "))
}

func offeredFields() op.Fields[offered] {
	return op.Fields[offered]{
		{Label: "Output", Value: func(o offered) op.Value { return op.Text(o.output.Output) }},
		{Label: "Mode", Value: func(o offered) op.Value { return modeText(o.mode.Mode) }},
		{Label: "State", Value: offered.state},
		{Label: "Description", Value: func(o offered) op.Value { return op.Text(o.output.Description).In(op.Muted) }},
	}
}

func modesTable(outputs []wmipc.OutputModes) op.Document {
	var rows []offered
	for _, o := range outputs {
		for _, m := range o.Modes {
			rows = append(rows, offered{o, m})
		}
	}
	return offeredFields().Table("There are no outputs.", func(o offered) bool { return o.mode.Current })(rows)
}

// connected completes an output by its name, one that is disabled too.
func connected(on op.Service[outputs]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, s outputs) ([]wmipc.OutputModes, error) { return s.OutputModes(ctx) }, func(o wmipc.OutputModes) op.Candidate {
		return op.Candidate{Value: o.Output, Help: o.Description}
	})
}

func modesOf(ctx context.Context, s outputs, name string) (wmipc.OutputModes, error) {
	all, err := s.OutputModes(ctx)
	if err != nil {
		return wmipc.OutputModes{}, err
	}
	i := slices.IndexFunc(all, func(o wmipc.OutputModes) bool { return o.Output == name })
	if i < 0 {
		return wmipc.OutputModes{}, wmipc.NotFound("no output is called %q", name)
	}
	return all[i], nil
}

func modes(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, optionalParams, []wmipc.OutputModes]{
		Verb: "modes", Effect: op.Read, Public: true,
		Summary: "List the modes the outputs can show and mark the current ones",
		Help:    "It lists the outputs that are disabled as well.",
		Params: func(p *optionalParams) []op.Param {
			return []op.Param{op.OptionalArg("output", &p.Output, "The name of the output, all of them when left out").Completing(connected(on))}
		},
		Run: func(ctx context.Context, s outputs, p optionalParams) ([]wmipc.OutputModes, error) {
			if p.Output == nil {
				return s.OutputModes(ctx)
			}
			found, err := modesOf(ctx, s, *p.Output)
			return []wmipc.OutputModes{found}, err
		},
		View: modesTable,
	})
}

// change is an operation that changes one output until the next reload.
type change[P any] struct {
	verb, summary, help string
	examples            []op.Example
	params              func(*P) []op.Param
	of                  func(P) wmipc.SetOutputParams
}

func changing[P any](on op.Service[outputs], c change[P]) op.Operation {
	of := c.of
	return op.New(on, op.Spec[outputs, P, op.None]{
		Verb: c.verb, Effect: op.Write, Public: true,
		Summary: c.summary, Help: strings.TrimSpace(c.help + " " + untilReload), Examples: c.examples,
		Params: c.params,
		Run: func(ctx context.Context, s outputs, p P) (op.None, error) {
			return op.None{}, s.SetOutput(ctx, of(p))
		},
		View: op.Done,
	})
}

func (p *nameParams) connected(on op.Service[outputs]) op.Param {
	return op.Arg("output", &p.Output, "The name of the output").Completing(connected(on))
}

const whenEnabled = "An output that is disabled has it once it is enabled."

type modeParams struct {
	nameParams

	Mode mode
}

func setMode(on op.Service[outputs]) op.Operation {
	return changing(on, change[modeParams]{
		verb: "mode", summary: "Set the size and the refresh rate of an output",
		help: "Modes lists what an output can show. " + whenEnabled,
		examples: []op.Example{
			{Args: "DP-1 2560x1440@144", Does: "show that size at 144 hertz"},
			{Args: "DP-1 1920x1080", Does: "show that size as fast as the output can"},
		},
		params: func(p *modeParams) []op.Param {
			return []op.Param{
				p.connected(on),
				op.Arg("mode", &p.Mode, "Its size in pixels, and after an @ its refresh rate in hertz, the fastest when left out").Completing(
					named.Completing(on, func(ctx context.Context, s outputs) ([]wmipc.OfferedMode, error) {
						found, err := modesOf(ctx, s, p.Output)
						return found.Modes, err
					}, func(m wmipc.OfferedMode) op.Candidate { return op.Candidate{Value: modeName(m.Mode)} })),
			}
		},
		of: func(p modeParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Mode: new(wmipc.Mode(p.Mode))}
		},
	})
}

type scaleParams struct {
	nameParams

	Scale scale
}

func setScale(on op.Service[outputs]) op.Operation {
	return changing(on, change[scaleParams]{
		verb: "scale", summary: "Set how large an output draws",
		help:     whenEnabled,
		examples: []op.Example{{Args: "eDP-1 1.5", Does: "draw half as large again"}},
		params: func(p *scaleParams) []op.Param {
			return []op.Param{p.connected(on), op.Arg("scale", &p.Scale, "How many times the size of its pixels, from 0.25 to 10")}
		},
		of: func(p scaleParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Scale: float64(p.Scale)}
		},
	})
}

type rotateParams struct {
	nameParams

	Rotation wmipc.Transform
}

func rotate(on op.Service[outputs]) op.Operation {
	return changing(on, change[rotateParams]{
		verb: "rotate", summary: "Turn or flip what an output shows",
		help:     whenEnabled,
		examples: []op.Example{{Args: "DP-1 90", Does: "show it on a monitor that stands on its side"}},
		params: func(p *rotateParams) []op.Param {
			return []op.Param{p.connected(on), op.Arg("rotation", &p.Rotation, "How far it is turned counter-clockwise, in degrees, a flipped one after it is mirrored left to right")}
		},
		of: func(p rotateParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Transform: p.Rotation}
		},
	})
}

func enable(on op.Service[outputs]) op.Operation {
	return changing(on, change[nameParams]{
		verb: "enable", summary: "Bring a disabled output back into the layout",
		params: func(p *nameParams) []op.Param { return []op.Param{p.connected(on)} },
		of: func(p nameParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Enabled: new(true)}
		},
	})
}

func disable(on op.Service[outputs]) op.Operation {
	return changing(on, change[nameParams]{
		verb: "disable", summary: "Take an output out of the layout",
		help:   "Its workspaces move to another output, which power off does not do. The last output that shows the desktop stays.",
		params: func(p *nameParams) []op.Param { return []op.Param{p.connected(on)} },
		of: func(p nameParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Enabled: new(false)}
		},
	})
}
