// Package widget is the operations on what a script puts on the desktop
// through the shell: the text of a custom widget, and a toast.
package widget

import (
	"context"
	"math"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/shell/service/widgetipc"
)

// Noun is `lysctl widget`.
func Noun(c *dial.Connections) op.Noun { return noun(onWidget1(c)) }

func noun(on op.Service[widgets]) op.Noun {
	return op.Noun{
		Name:    "widget",
		Area:    op.Shell,
		Summary: "The custom widgets of the bar, and toasts",
		Declare: func() []op.Operation {
			return []op.Operation{list(on), update(on), listPresets(on), toast(on)}
		},
	}
}

var idFields = op.Fields[string]{{Label: "ID", Value: func(id string) op.Value { return op.Text(id) }}}

func list(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, op.None, []string]{
		Verb: "list", Effect: op.Read,
		Summary: "List the custom widgets by their ID",
		Run:     func(ctx context.Context, w widgets, _ op.None) ([]string, error) { return w.Widgets(ctx) },
		View:    idFields.Table("The settings have no custom widget.", nil),
	})
}

type updateParams struct{ Widget, Text string }

func update(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, updateParams, op.None]{
		Verb: "update", Effect: op.Write,
		Summary: "Give a custom widget a text to show",
		Help:    "It is read as what the widget's own command prints: a plain text, or JSON with text, alt, percentage, class and tooltip.",
		Examples: []op.Example{
			{Args: "weather 21°", Does: "show a text"},
			{Args: `weather '{"text": "21°", "class": "warm"}'`, Does: "give it a class for the style too"},
			{Args: "weather -", Does: "show what another command prints into this one"},
		},
		Params: func(p *updateParams) []op.Param {
			return []op.Param{
				op.Arg("widget", &p.Widget, "The ID of the widget, as list shows it").Completing(named.Completing(on,
					func(ctx context.Context, w widgets) ([]string, error) { return w.Widgets(ctx) },
					func(id string) op.Candidate { return op.Candidate{Value: id} })),
				op.Arg("text", &p.Text, "What to show, or - to read it from standard input").OrStdin(),
			}
		},
		Run: func(ctx context.Context, w widgets, p updateParams) (op.None, error) {
			return op.None{}, w.Update(ctx, p.Widget, p.Text)
		},
		View: op.Done,
	})
}

var presetFields = op.Fields[widgetipc.Preset]{
	{Label: "ID", Value: func(p widgetipc.Preset) op.Value { return op.Text(p.ID) }},
	{Label: "Label", Value: func(p widgetipc.Preset) op.Value { return op.Text(p.Label) }},
	{Label: "Icon", Value: func(p widgetipc.Preset) op.Value { return op.Text(p.Icon).In(op.Muted) }},
}

func presets(ctx context.Context, w widgets) ([]widgetipc.Preset, error) { return w.Presets(ctx) }

func listPresets(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, op.None, []widgetipc.Preset]{
		Verb: "list-presets", Effect: op.Read,
		Summary: "List the toasts of the settings that toast can start from",
		Run: func(ctx context.Context, w widgets, _ op.None) ([]widgetipc.Preset, error) {
			return presets(ctx, w)
		},
		View: presetFields.Table("The settings have no toast preset.", nil),
	})
}

type toastParams struct {
	Label, Preset *string
	Icon, Class   string
	Percentage    *float64
	Duration      *time.Duration
}

// The times a toast can be up, in the milliseconds the shell takes.
const (
	shortestToast = time.Millisecond
	longestToast  = math.MaxUint32 * time.Millisecond
)

func (p toastParams) toast() (widgetipc.Toast, error) {
	t := widgetipc.Toast{Icon: p.Icon, Class: p.Class, Percentage: p.Percentage}
	if p.Label == nil && p.Preset == nil {
		return t, op.Errorf(op.Misused, "give LABEL or --preset")
	}
	if p.Label != nil {
		t.Label = *p.Label
	}
	if p.Preset != nil {
		t.Preset = *p.Preset
	}
	if p.Percentage != nil && (*p.Percentage < 0 || *p.Percentage > 100) {
		return t, op.Errorf(op.Misused, "--percentage: %v is not from 0 to 100", *p.Percentage)
	}
	if p.Duration != nil {
		if *p.Duration < shortestToast || *p.Duration > longestToast {
			return t, op.Errorf(op.Misused, "--duration: %s is not from %s to %s", *p.Duration, shortestToast, longestToast)
		}
		t.DurationMS = intconv.Must[uint32](p.Duration.Milliseconds())
	}
	return t, nil
}

func toast(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, toastParams, op.None]{
		Verb: "toast", Effect: op.Write,
		Summary: "Show a message on the screen for a moment",
		Help:    "A preset of osd.presets gives the label and the icon that are left out. An empty LABEL shows an icon alone.",
		Examples: []op.Example{
			{Args: "Saved --icon ld-check-symbolic", Does: "show a text and an icon"},
			{Args: "Volume --percentage 40", Does: "show a level"},
			{Args: "--preset saved --duration 5s", Does: "show a preset for five seconds"},
		},
		Params: func(p *toastParams) []op.Param {
			return []op.Param{
				op.OptionalArg("label", &p.Label, "What it says; needed without --preset"),
				op.Flag("preset", &p.Preset, "The ID of the preset to start from, as list-presets shows it").Short('p').Completing(named.Completing(on, presets,
					func(p widgetipc.Preset) op.Candidate { return op.Candidate{Value: p.ID, Help: p.Label} })),
				op.Flag("icon", &p.Icon, "The name of an icon").Short('i'),
				op.Flag("class", &p.Class, "A class for a custom style to select it by").Short('c'),
				op.Flag("percentage", &p.Percentage, "The level of a bar, from 0 to 100"),
				op.Flag("duration", &p.Duration, "How long it shows, instead of the time in the settings").Short('d'),
			}
		},
		Run: func(ctx context.Context, w widgets, p toastParams) (op.None, error) {
			t, err := p.toast()
			if err != nil {
				return op.None{}, err
			}
			return op.None{}, w.ShowToast(ctx, t)
		},
		View: op.Done,
	})
}
