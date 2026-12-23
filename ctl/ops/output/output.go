// Package output is the operations on the outputs: what there are, which
// one has the focus, what each shows, how bright and in which colours.
package output

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// outputs is what the operations need of lys-wm.
type outputs interface {
	action.Runner
	action.OutputLister
	Flips(context.Context) ([]wmipc.OutputFlips, error)
	CreateOutput(context.Context, wmipc.CreateOutputParams) (string, error)
	RemoveOutput(ctx context.Context, name string) error
}

// Noun is `lysctl output`.
func Noun(c *dial.Connections) op.Noun {
	return noun(services{
		outputs:        dial.Compositor(func(c *wmclient.Client) outputs { return c }),
		backlights:     onBrightness1(c),
		autoBrightness: onAutoBrightness1(c),
		nightLight:     onNightlight1(c),
	})
}

// services is who does what the operations ask. Each is reached by its own
// operations alone, so those on lys-wm need no other.
type services struct {
	outputs        op.Service[outputs]
	backlights     op.Service[backlights]
	autoBrightness op.Service[autoBrightness]
	nightLight     op.Service[nightLight]
}

func noun(s services) op.Noun {
	on := s.outputs
	return op.Noun{
		Name:    "output",
		Area:    op.Compositor,
		Summary: "The outputs: their focus, their power, their light and what they show",
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), show(on), focus(on), power(on),
				primary(on), clearPrimary(on), mirror(on), unmirror(on),
				create(on), remove(on),
				zoom(on), cast(on), frames(on),
				setBrightness(s.backlights, on), resumeAutoBrightness(s.autoBrightness),
				setNightLight(s.nightLight), previewNightLight(s.nightLight),
			}
		},
	}
}

func focused(o wmipc.Output) bool { return o.Focused }

func modeText(m wmipc.Mode) op.Value {
	return op.Text(fmt.Sprintf("%dx%d@%s", m.Width, m.Height, strconv.FormatFloat(float64(m.RefreshMHz)/1000, 'f', -1, 64)))
}

func scaleText(scale float64) op.Value {
	return op.Text(strconv.FormatFloat(scale, 'f', -1, 64))
}

var listFields = op.Fields[wmipc.Output]{
	{Label: "Output", Value: func(o wmipc.Output) op.Value { return op.Text(o.Name) }},
	{Label: "Mode", Value: func(o wmipc.Output) op.Value { return modeText(o.Mode) }},
	{Label: "Scale", Value: func(o wmipc.Output) op.Value { return scaleText(o.Scale) }},
	{Label: "Workspace", Value: func(o wmipc.Output) op.Value { return op.If(o.Workspace != 0, op.Count(o.Workspace)) }},
	{Label: "State", Value: state},
	{Label: "Description", Value: func(o wmipc.Output) op.Value { return op.Text(o.Description).In(op.Muted) }},
}

func state(o wmipc.Output) op.Value {
	var words []string
	if !o.Powered {
		words = append(words, "off")
	}
	if o.Primary {
		words = append(words, "primary")
	}
	if o.MirrorOf != "" {
		words = append(words, "mirrors "+o.MirrorOf)
	}
	return op.Text(strings.Join(words, ", "))
}

var detailFields = op.Fields[wmipc.Output]{
	{Label: "Position", Value: func(o wmipc.Output) op.Value { return op.Text(fmt.Sprintf("%d,%d", o.Rect.X, o.Rect.Y)) }},
	{Label: "Rotation", Value: func(o wmipc.Output) op.Value { return op.Text(cmp.Or(o.Transform, "none")) }},
	{Label: "Zoom", Value: func(o wmipc.Output) op.Value { return scaleText(cmp.Or(o.Zoom, 1)) }},
	{Label: "HDR", Value: func(o wmipc.Output) op.Value { return able(o.HDR, o.Capabilities.HDR) }},
	{Label: "Shader", Value: func(o wmipc.Output) op.Value { return op.Text(o.Shader) }},
	{Label: "Shader error", Value: func(o wmipc.Output) op.Value { return op.Text(o.ShaderError).In(op.Bad) }},
}

func able(on, possible bool) op.Value {
	switch {
	case on:
		return op.Text("on").In(op.Good)
	case possible:
		return op.Text("off")
	default:
		return op.Text("not supported").In(op.Muted)
	}
}

func list(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, op.None, []wmipc.Output]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: "List the outputs and mark the focused one",
		Run:     func(ctx context.Context, s outputs, _ op.None) ([]wmipc.Output, error) { return s.Outputs(ctx) },
		View:    listFields.Table("There are no outputs.", focused),
	})
}

type optionalParams struct{ Output *string }

func (p *optionalParams) param(on op.Service[outputs], help string) op.Param {
	return op.OptionalArg("output", &p.Output, help).Completing(action.Outputs(on))
}

func (p optionalParams) text() string {
	if p.Output == nil {
		return ""
	}
	return *p.Output
}

const orFocused = "The name of the output, the focused one when left out"

func show(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, optionalParams, wmipc.Output]{
		Verb: "show", Effect: op.Read, Public: true,
		Summary: "Show an output",
		Params:  func(p *optionalParams) []op.Param { return []op.Param{p.param(on, orFocused)} },
		Run: func(ctx context.Context, s outputs, p optionalParams) (wmipc.Output, error) {
			return find(ctx, s, p.Output)
		},
		View: slices.Concat(listFields, detailFields).Record,
	})
}

func find(ctx context.Context, s outputs, name *string) (wmipc.Output, error) {
	all, err := s.Outputs(ctx)
	if err != nil {
		return wmipc.Output{}, err
	}
	wanted, missing := focused, wmipc.NotFound("no output has the focus")
	if name != nil {
		wanted = func(o wmipc.Output) bool { return o.Name == *name }
		missing = wmipc.NotFound("no output is called %q", *name)
	}
	i := slices.IndexFunc(all, wanted)
	if i < 0 {
		return wmipc.Output{}, missing
	}
	return all[i], nil
}

type nameParams struct{ Output string }

func (p *nameParams) param(on op.Service[outputs]) op.Param {
	return op.Arg("output", &p.Output, "The name of the output").Completing(action.Outputs(on))
}

func focus(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[nameParams]{
		Verb: "focus", Public: true,
		Summary: "Focus an output and the window focused there",
		Params: func(p *nameParams) []op.Param {
			return []op.Param{action.TowardOutput(on, "output", &p.Output, "The output")}
		},
		Action: func(p nameParams) string { return action.With("focusoutput", p.Output) },
	})
}

type powerParams struct {
	optionalParams

	State op.Switch
}

func power(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[powerParams]{
		Verb: "power", Public: true,
		Summary: "Turn the outputs on or off",
		Help:    "An output that is off keeps its windows, and only this turns it on again.",
		Examples: []op.Example{
			{Args: "off", Does: "turn every output off"},
			{Args: "toggle DP-1", Does: "turn one off, or on again"},
		},
		Params: func(p *powerParams) []op.Param {
			return []op.Param{
				op.Arg("state", &p.State, "Turn them on, off, or to the other of the two"),
				p.param(on, "The name of the output, all of them when left out"),
			}
		},
		Action: func(p powerParams) string { return action.With("dpms", string(p.State), p.text()) },
	})
}

const untilReload = "This lasts until lys-wm reads its config again."

func primary(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[nameParams]{
		Verb: "primary", Public: true,
		Summary: "Make an output the primary one",
		Help:    untilReload,
		Params:  func(p *nameParams) []op.Param { return []op.Param{p.param(on)} },
		Action:  func(p nameParams) string { return action.With(wmipc.ActionPrimaryOutput, p.Output) },
	})
}

func clearPrimary(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "clear-primary", Public: true,
		Summary: "Leave no output the primary one",
		Help:    untilReload,
		Action:  func(op.None) string { return wmipc.ActionClearPrimaryOutput },
	})
}

type mirrorParams struct {
	nameParams

	Shown string
}

func mirror(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[mirrorParams]{
		Verb: "mirror", Public: true,
		Summary:  "Make an output show what another one does",
		Help:     untilReload,
		Examples: []op.Example{{Args: "HDMI-A-1 eDP-1", Does: "show the laptop's screen on the projector"}},
		Params: func(p *mirrorParams) []op.Param {
			return []op.Param{
				p.param(on),
				op.Arg("shown", &p.Shown, "The name of the output it shows").Completing(action.Outputs(on)),
			}
		},
		Action: func(p mirrorParams) string { return action.With(wmipc.ActionMirror, p.Output, p.Shown) },
	})
}

func unmirror(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[nameParams]{
		Verb: "unmirror", Public: true,
		Summary: "Give an output that mirrors another its own workspaces again",
		Help:    untilReload,
		Params:  func(p *nameParams) []op.Param { return []op.Param{p.param(on)} },
		Action:  func(p nameParams) string { return action.With(wmipc.ActionUnmirror, p.Output) },
	})
}

// mode is a size in pixels and a refresh rate, which may be left out.
type mode wmipc.Mode

// UnmarshalText reads a mode such as 1920x1080 or 2560x1440@144.
func (m *mode) UnmarshalText(text []byte) error {
	parsed, err := wmipc.ParseMode(string(text))
	if err != nil {
		return err
	}
	parsed.RefreshMHz = cmp.Or(parsed.RefreshMHz, wmipc.DefaultRefreshMHz)
	*m = mode(parsed)
	return nil
}

// scale is how much larger than its pixels an output draws.
type scale float64

// UnmarshalText reads a number above 0.
func (s *scale) UnmarshalText(text []byte) error {
	f, err := strconv.ParseFloat(string(text), 64)
	if err != nil || !(f > 0) {
		return fmt.Errorf("%q is not a scale above 0", text)
	}
	*s = scale(f)
	return nil
}

type createParams struct {
	Mode  mode
	Name  string
	Scale scale
}

func create(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, createParams, wmipc.CreatedOutput]{
		Verb: "create", Effect: op.Write, Public: true,
		Summary: "Add a virtual output and print its name",
		Examples: []op.Example{
			{Args: "1920x1080", Does: "add an output to share or to stream"},
			{Args: "2560x1600@120 --scale 2 --name tablet", Does: "add one for a tablet"},
		},
		Params: func(p *createParams) []op.Param {
			return []op.Param{
				op.Arg("mode", &p.Mode, "Its size in pixels, and its refresh rate in hertz after an @ when it is not 60"),
				op.Flag("name", &p.Name, "Its name, one lys-wm chooses when left out").Short('n'),
				op.Flag("scale", &p.Scale, "Its scale, that of the config when left out").Short('s'),
			}
		},
		Run: func(ctx context.Context, s outputs, p createParams) (wmipc.CreatedOutput, error) {
			name, err := s.CreateOutput(ctx, wmipc.CreateOutputParams{Name: p.Name, Mode: wmipc.Mode(p.Mode), Scale: float64(p.Scale)})
			return wmipc.CreatedOutput{Name: name}, err
		},
		View: func(o wmipc.CreatedOutput) op.Document { return op.Answer(op.Text(o.Name)) },
	})
}

func remove(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, nameParams, op.None]{
		Verb: "remove", Effect: op.Write, Public: true,
		Summary: "Remove a virtual output",
		Help:    "Its workspaces move to another output, as when a cable is pulled.",
		Params:  func(p *nameParams) []op.Param { return []op.Param{p.param(on)} },
		Run: func(ctx context.Context, s outputs, p nameParams) (op.None, error) {
			return op.None{}, s.RemoveOutput(ctx, p.Output)
		},
		View: op.Done,
	})
}

// zoomTo is in, out, reset, or the factor to go to.
type zoomTo struct{ action string }

func zoomWords() []string { return []string{"in", "out", "reset"} }

// UnmarshalText reads a word or a factor.
func (z *zoomTo) UnmarshalText(text []byte) error {
	s := string(text)
	if slices.Contains(zoomWords(), s) {
		z.action = action.With("zoom", s)
		return nil
	}
	if _, err := strconv.ParseFloat(s, 64); err != nil {
		return fmt.Errorf("%q is neither in, out, reset nor a factor", s)
	}
	z.action = action.With("zoom set", s)
	return nil
}

type zoomParams struct{ To zoomTo }

func zoom(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[zoomParams]{
		Verb: "zoom", Public: true,
		Summary: "Magnify the output under the pointer",
		Examples: []op.Example{
			{Args: "in", Does: "magnify half as much again, around the pointer"},
			{Args: "3", Does: "magnify three times"},
			{Args: "reset", Does: "show everything again"},
		},
		Params: func(p *zoomParams) []op.Param {
			return []op.Param{op.Arg("to", &p.To, "In, out, reset, or a factor from 1 to 16").Completing(
				func(context.Context) ([]op.Candidate, error) {
					var candidates []op.Candidate
					for _, word := range zoomWords() {
						candidates = append(candidates, op.Candidate{Value: word})
					}
					return candidates, nil
				})}
		},
		Action: func(p zoomParams) string { return p.To.action },
	})
}

func cast(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[optionalParams]{
		Verb: "cast", Public: true,
		Summary: "Show an output in the dynamic screencasts",
		Help:    "A dynamic screencast goes on without a stop when it is pointed at something else.",
		Params:  func(p *optionalParams) []op.Param { return []op.Param{p.param(on, orFocused)} },
		Action:  func(p optionalParams) string { return action.With("casttarget output", p.text()) },
	})
}

var frameFields = op.Fields[wmipc.OutputFlips]{
	{Label: "Output", Value: func(f wmipc.OutputFlips) op.Value { return op.Text(f.Output) }},
	{Label: "Frames", Value: func(f wmipc.OutputFlips) op.Value { return op.Count(f.Flips) }},
}

func frames(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, op.None, []wmipc.OutputFlips]{
		Verb: "frames", Effect: op.Read,
		Summary: "Count the frames each output has shown",
		Run:     func(ctx context.Context, s outputs, _ op.None) ([]wmipc.OutputFlips, error) { return s.Flips(ctx) },
		View:    frameFields.Table("There are no outputs.", nil),
	})
}
