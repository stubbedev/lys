package output

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/locale"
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
	var words joined
	if !o.output.Enabled {
		words = append(words, locale.Key("output-disabled"))
	}
	if o.mode.Preferred {
		words = append(words, locale.Key("output-preferred"))
	}
	return op.Message(words)
}

func offeredFields() op.Fields[offered] {
	return op.Fields[offered]{
		{Label: "ctl-label-output", Value: func(o offered) op.Value { return op.Text(o.output.Output) }},
		{Label: "output-label-mode", Value: func(o offered) op.Value { return modeText(o.mode.Mode) }},
		{Label: "ctl-label-state", Value: offered.state},
		{Label: "ctl-label-description", Value: func(o offered) op.Value { return op.Text(o.output.Description).In(op.Muted) }},
	}
}

func modesTable(outputs []wmipc.OutputModes) op.Document {
	var rows []offered
	for _, o := range outputs {
		for _, m := range o.Modes {
			rows = append(rows, offered{o, m})
		}
	}
	return offeredFields().Table(noOutputs, func(o offered) bool { return o.mode.Current })(rows)
}

// connected completes an output by its name, one that is disabled too.
func connected(on op.Service[outputs]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on, func(ctx context.Context, s outputs) ([]wmipc.OutputModes, error) { return s.OutputModes(ctx) }, func(o wmipc.OutputModes) op.Candidate {
		return op.Candidate{Value: o.Output, Help: locale.Verbatim(o.Description)}
	})
}

func modesOf(ctx context.Context, s outputs, name string) (wmipc.OutputModes, error) {
	all, err := s.OutputModes(ctx)
	if err != nil {
		return wmipc.OutputModes{}, err
	}
	i := slices.IndexFunc(all, func(o wmipc.OutputModes) bool { return o.Output == name })
	if i < 0 {
		return wmipc.OutputModes{}, locale.Fail("ctl-error-no-output-called", named.Quoted(name))
	}
	return all[i], nil
}

func modes(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, optionalParams, []wmipc.OutputModes]{
		Verb: "modes", Effect: op.Read, Public: true,
		Summary: locale.Key("output-modes"),
		Help:    locale.Key("output-modes-help"),
		Params: func(p *optionalParams) []op.Param {
			return []op.Param{op.OptionalArg("output", &p.Output, orAll).Completing(connected(on))}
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
	verb          string
	summary, help locale.Text
	examples      []op.Example
	params        func(*P) []op.Param
	of            func(P) wmipc.SetOutputParams
}

func changing[P any](on op.Service[outputs], c change[P]) op.Operation {
	of := c.of
	return op.New(on, op.Spec[outputs, P, op.None]{
		Verb: c.verb, Effect: op.Write, Public: true,
		Summary: c.summary, Help: c.help, Examples: c.examples,
		Params: c.params,
		Run: func(ctx context.Context, s outputs, p P) (op.None, error) {
			return op.None{}, s.SetOutput(ctx, of(p))
		},
		View: op.Done,
	})
}

func (p *nameParams) connected(on op.Service[outputs]) op.Param {
	return op.Arg("output", &p.Output, nameHelp).Completing(connected(on))
}

type modeParams struct {
	nameParams

	Mode mode
}

func setMode(on op.Service[outputs]) op.Operation {
	return changing(on, change[modeParams]{
		verb: "mode", summary: locale.Key("output-mode"),
		help: locale.Key("output-mode-help"),
		examples: []op.Example{
			{Args: "DP-1 2560x1440@144", Does: locale.Key("output-mode-example-1")},
			{Args: "DP-1 1920x1080", Does: locale.Key("output-mode-example-2")},
		},
		params: func(p *modeParams) []op.Param {
			return []op.Param{
				p.connected(on),
				op.Arg("mode", &p.Mode, locale.Key("output-mode-mode")).Completing(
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
		verb: "scale", summary: locale.Key("output-scale"),
		help:     locale.Key("output-scale-help"),
		examples: []op.Example{{Args: "eDP-1 1.5", Does: locale.Key("output-scale-example-1")}},
		params: func(p *scaleParams) []op.Param {
			return []op.Param{p.connected(on), op.Arg("scale", &p.Scale, locale.Key("output-scale-scale"))}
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
		verb: "rotate", summary: locale.Key("output-rotate"),
		help:     locale.Key("output-rotate-help"),
		examples: []op.Example{{Args: "DP-1 90", Does: locale.Key("output-rotate-example-1")}},
		params: func(p *rotateParams) []op.Param {
			return []op.Param{p.connected(on), op.Arg("rotation", &p.Rotation, locale.Key("output-rotate-rotation"))}
		},
		of: func(p rotateParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Transform: p.Rotation}
		},
	})
}

func enable(on op.Service[outputs]) op.Operation {
	return changing(on, change[nameParams]{
		verb: "enable", summary: locale.Key("output-enable"), help: untilReload,
		params: func(p *nameParams) []op.Param { return []op.Param{p.connected(on)} },
		of: func(p nameParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Enabled: new(true)}
		},
	})
}

func disable(on op.Service[outputs]) op.Operation {
	return changing(on, change[nameParams]{
		verb: "disable", summary: locale.Key("output-disable"),
		help:   locale.Key("output-disable-help"),
		params: func(p *nameParams) []op.Param { return []op.Param{p.connected(on)} },
		of: func(p nameParams) wmipc.SetOutputParams {
			return wmipc.SetOutputParams{Name: p.Output, Enabled: new(false)}
		},
	})
}
