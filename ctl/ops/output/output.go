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
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/desktop/i18n"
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
	OutputModes(context.Context) ([]wmipc.OutputModes, error)
	SetOutput(context.Context, wmipc.SetOutputParams) error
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
		Summary: locale.Key("output-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), show(on), focus(on), power(on),
				modes(on), setMode(on), setScale(on), rotate(on), enable(on), disable(on),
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

func modeText(m wmipc.Mode) op.Value { return op.Text(modeName(m)) }

// modeName is m as wmipc.ParseMode reads it.
func modeName(m wmipc.Mode) string {
	return fmt.Sprintf("%dx%d@%s", m.Width, m.Height, strconv.FormatFloat(float64(m.RefreshMHz)/1000, 'f', -1, 64))
}

func scaleText(scale float64) op.Value {
	return op.Text(strconv.FormatFloat(scale, 'f', -1, 64))
}

var listFields = op.Fields[wmipc.Output]{
	{Label: "ctl-label-output", Value: func(o wmipc.Output) op.Value { return op.Text(o.Name) }},
	{Label: "output-label-mode", Value: func(o wmipc.Output) op.Value { return modeText(o.Mode) }},
	{Label: "output-label-scale", Value: func(o wmipc.Output) op.Value { return scaleText(o.Scale) }},
	{Label: "ctl-label-workspace", Value: func(o wmipc.Output) op.Value { return op.If(o.Workspace != 0, op.Count(o.Workspace)) }},
	{Label: "ctl-label-state", Value: state},
	{Label: "ctl-label-description", Value: func(o wmipc.Output) op.Value { return op.Text(o.Description).In(op.Muted) }},
}

func state(o wmipc.Output) op.Value {
	var words joined
	if !o.Powered {
		words = append(words, locale.Key("ctl-off"))
	}
	if o.Primary {
		words = append(words, locale.Key("output-is-primary"))
	}
	if o.MirrorOf != "" {
		words = append(words, locale.Say("output-mirrors", locale.Str("output", o.MirrorOf)))
	}
	return op.Message(words)
}

// joined is words one after the other, as a list.
type joined []locale.Text

func (j joined) In(l *i18n.Loader) string {
	words := make([]string, len(j))
	for i, word := range j {
		words[i] = word.In(l)
	}
	return strings.Join(words, ", ")
}

var detailFields = op.Fields[wmipc.Output]{
	{Label: "output-label-position", Value: func(o wmipc.Output) op.Value { return op.Text(fmt.Sprintf("%d,%d", o.Rect.X, o.Rect.Y)) }},
	{Label: "output-label-rotation", Value: func(o wmipc.Output) op.Value { return op.Text(cmp.Or(o.Transform, wmipc.TransformNormal)) }},
	{Label: "output-label-zoom", Value: func(o wmipc.Output) op.Value { return scaleText(cmp.Or(o.Zoom, 1)) }},
	{Label: "output-label-hdr", Value: func(o wmipc.Output) op.Value { return able(o.HDR, o.Capabilities.HDR) }},
	{Label: "output-label-shader", Value: func(o wmipc.Output) op.Value { return op.Text(o.Shader) }},
	{Label: "output-label-shader-error", Value: func(o wmipc.Output) op.Value { return op.Text(o.ShaderError).In(op.Bad) }},
}

func able(on, possible bool) op.Value {
	switch {
	case on:
		return op.Message(locale.Key("ctl-on")).In(op.Good)
	case possible:
		return op.Message(locale.Key("ctl-off"))
	default:
		return op.Message(locale.Key("output-not-supported")).In(op.Muted)
	}
}

func list(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, op.None, []wmipc.Output]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: locale.Key("output-list"),
		Run:     func(ctx context.Context, s outputs, _ op.None) ([]wmipc.Output, error) { return s.Outputs(ctx) },
		View:    listFields.Table(noOutputs, focused),
	})
}

type optionalParams struct{ Output *string }

func (p *optionalParams) param(on op.Service[outputs], help locale.Text) op.Param {
	return op.OptionalArg("output", &p.Output, help).Completing(action.Outputs(on))
}

func (p optionalParams) text() string {
	if p.Output == nil {
		return ""
	}
	return *p.Output
}

const (
	orFocused locale.Key = "output-param-or-focused"
	noOutputs locale.Key = "output-empty"
)

func show(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, optionalParams, wmipc.Output]{
		Verb: "show", Effect: op.Read, Public: true,
		Summary: locale.Key("output-show"),
		Params:  func(p *optionalParams) []op.Param { return []op.Param{p.param(on, orFocused)} },
		Run: func(ctx context.Context, s outputs, p optionalParams) (wmipc.Output, error) {
			return action.FindOutput(ctx, s, p.Output)
		},
		View: slices.Concat(listFields, detailFields).Record,
	})
}

type nameParams struct{ Output string }

func (p *nameParams) param(on op.Service[outputs]) op.Param {
	return op.Arg("output", &p.Output, nameHelp).Completing(action.Outputs(on))
}

func focus(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[nameParams]{
		Verb: "focus", Public: true,
		Summary: locale.Key("output-focus"),
		Params: func(p *nameParams) []op.Param {
			return []op.Param{action.TowardOutput(on, "output", &p.Output, locale.Key("output-param-toward"))}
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
		Summary: locale.Key("output-power"),
		Help:    locale.Key("output-power-help"),
		Examples: []op.Example{
			{Args: "off", Does: locale.Key("output-power-example-1")},
			{Args: "toggle DP-1", Does: locale.Key("output-power-example-2")},
		},
		Params: func(p *powerParams) []op.Param {
			return []op.Param{
				op.Arg("state", &p.State, locale.Key("output-power-state")),
				p.param(on, orAll),
			}
		},
		Action: func(p powerParams) string { return action.With("dpms", string(p.State), p.text()) },
	})
}

const (
	untilReload locale.Key = "output-until-reload"
	nameHelp    locale.Key = "output-param-name"
	orAll       locale.Key = "output-param-or-all"
)

func primary(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[nameParams]{
		Verb: "primary", Public: true,
		Summary: locale.Key("output-primary"),
		Help:    untilReload,
		Params:  func(p *nameParams) []op.Param { return []op.Param{p.param(on)} },
		Action:  func(p nameParams) string { return action.With(wmipc.ActionPrimaryOutput, p.Output) },
	})
}

func clearPrimary(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "clear-primary", Public: true,
		Summary: locale.Key("output-clear-primary"),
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
		Summary:  locale.Key("output-mirror"),
		Help:     untilReload,
		Examples: []op.Example{{Args: "HDMI-A-1 eDP-1", Does: locale.Key("output-mirror-example-1")}},
		Params: func(p *mirrorParams) []op.Param {
			return []op.Param{
				p.param(on),
				op.Arg("shown", &p.Shown, locale.Key("output-mirror-shown")).Completing(action.Outputs(on)),
			}
		},
		Action: func(p mirrorParams) string { return action.With(wmipc.ActionMirror, p.Output, p.Shown) },
	})
}

func unmirror(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[nameParams]{
		Verb: "unmirror", Public: true,
		Summary: locale.Key("output-unmirror"),
		Help:    untilReload,
		Params:  func(p *nameParams) []op.Param { return []op.Param{p.param(on)} },
		Action:  func(p nameParams) string { return action.With(wmipc.ActionUnmirror, p.Output) },
	})
}

// mode is a size in pixels and a refresh rate, 0 when it was left out.
type mode wmipc.Mode

// UnmarshalText reads a mode such as 1920x1080 or 2560x1440@144.
func (m *mode) UnmarshalText(text []byte) error {
	parsed, err := wmipc.ParseMode(string(text))
	if err != nil {
		return err
	}
	*m = mode(parsed)
	return nil
}

// scale is how much larger than its pixels an output draws.
type scale float64

// UnmarshalText reads a number above 0.
func (s *scale) UnmarshalText(text []byte) error {
	f, err := strconv.ParseFloat(string(text), 64)
	if err != nil || !(f > 0) {
		return locale.Fail("output-error-scale", locale.Str("value", strconv.Quote(string(text))))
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
		Summary: locale.Key("output-create"),
		Examples: []op.Example{
			{Args: "1920x1080", Does: locale.Key("output-create-example-1")},
			{Args: "2560x1600@120 --scale 2 --name tablet", Does: locale.Key("output-create-example-2")},
		},
		Params: func(p *createParams) []op.Param {
			return []op.Param{
				op.Arg("mode", &p.Mode, locale.Key("output-create-mode")),
				op.Flag("name", &p.Name, locale.Key("output-create-name")).Short('n'),
				op.Flag("scale", &p.Scale, locale.Key("output-create-scale")).Short('s'),
			}
		},
		Run: func(ctx context.Context, s outputs, p createParams) (wmipc.CreatedOutput, error) {
			created := wmipc.CreateOutputParams{Name: p.Name, Mode: wmipc.Mode(p.Mode), Scale: float64(p.Scale)}
			created.Mode.RefreshMHz = cmp.Or(created.Mode.RefreshMHz, wmipc.DefaultRefreshMHz)
			name, err := s.CreateOutput(ctx, created)
			return wmipc.CreatedOutput{Name: name}, err
		},
		View: func(o wmipc.CreatedOutput) op.Document { return op.Answer(op.Text(o.Name)) },
	})
}

func remove(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, nameParams, op.None]{
		Verb: "remove", Effect: op.Write, Public: true,
		Summary: locale.Key("output-remove"),
		Help:    locale.Key("output-remove-help"),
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
		return locale.Fail("output-error-zoom", locale.Str("value", strconv.Quote(s)))
	}
	z.action = action.With("zoom set", s)
	return nil
}

type zoomParams struct{ To zoomTo }

func zoom(on op.Service[outputs]) op.Operation {
	return action.New(on, action.Spec[zoomParams]{
		Verb: "zoom", Public: true,
		Summary: locale.Key("output-zoom"),
		Examples: []op.Example{
			{Args: "in", Does: locale.Key("output-zoom-example-1")},
			{Args: "3", Does: locale.Key("output-zoom-example-2")},
			{Args: "reset", Does: locale.Key("output-zoom-example-3")},
		},
		Params: func(p *zoomParams) []op.Param {
			return []op.Param{op.Arg("to", &p.To, locale.Key("output-zoom-to")).Completing(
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
		Summary: locale.Key("output-cast"),
		Help:    locale.Key("output-cast-help"),
		Params:  func(p *optionalParams) []op.Param { return []op.Param{p.param(on, orFocused)} },
		Action:  func(p optionalParams) string { return action.With("casttarget output", p.text()) },
	})
}

var frameFields = op.Fields[wmipc.OutputFlips]{
	{Label: "ctl-label-output", Value: func(f wmipc.OutputFlips) op.Value { return op.Text(f.Output) }},
	{Label: "output-label-frames", Value: func(f wmipc.OutputFlips) op.Value { return op.Count(f.Flips) }},
}

func frames(on op.Service[outputs]) op.Operation {
	return op.New(on, op.Spec[outputs, op.None, []wmipc.OutputFlips]{
		Verb: "frames", Effect: op.Read,
		Summary: locale.Key("output-frames"),
		Run:     func(ctx context.Context, s outputs, _ op.None) ([]wmipc.OutputFlips, error) { return s.Flips(ctx) },
		View:    frameFields.Table(noOutputs, nil),
	})
}
