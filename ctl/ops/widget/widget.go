// Package widget is the operations on what a script puts on the desktop
// through the shell: the text of a custom widget, and a toast.
package widget

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("widget-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), update(on), listPresets(on), toast(on)}
		},
	}
}

var idFields = op.Fields[string]{{Label: "ctl-label-id", Value: func(id string) op.Value { return op.Text(id) }}}

func list(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, op.None, []string]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("widget-list"),
		Run:     func(ctx context.Context, w widgets, _ op.None) ([]string, error) { return w.Widgets(ctx) },
		View:    idFields.Table(locale.Key("widget-list-empty"), nil),
	})
}

type updateParams struct{ Widget, Text string }

func update(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, updateParams, op.None]{
		Verb: "update", Effect: op.Write,
		Summary: locale.Key("widget-update"),
		Help:    locale.Key("widget-update-help"),
		Examples: []op.Example{
			{Args: "weather 21°", Does: locale.Key("widget-update-example-1")},
			{Args: `weather '{"text": "21°", "class": "warm"}'`, Does: locale.Key("widget-update-example-2")},
			{Args: "weather -", Does: locale.Key("widget-update-example-3")},
		},
		Params: func(p *updateParams) []op.Param {
			return []op.Param{
				op.Arg("widget", &p.Widget, locale.Key("widget-update-widget")).Completing(named.Completing(on,
					func(ctx context.Context, w widgets) ([]string, error) { return w.Widgets(ctx) },
					func(id string) op.Candidate { return op.Candidate{Value: id} })),
				op.Arg("text", &p.Text, locale.Key("widget-update-text")).OrStdin(),
			}
		},
		Run: func(ctx context.Context, w widgets, p updateParams) (op.None, error) {
			return op.None{}, w.Update(ctx, p.Widget, p.Text)
		},
		View: op.Done,
	})
}

var presetFields = op.Fields[widgetipc.Preset]{
	{Label: "ctl-label-id", Value: func(p widgetipc.Preset) op.Value { return op.Text(p.ID) }},
	{Label: "widget-label-label", Value: func(p widgetipc.Preset) op.Value { return op.Text(p.Label) }},
	{Label: "ctl-label-icon", Value: func(p widgetipc.Preset) op.Value { return op.Text(p.Icon).In(op.Muted) }},
}

func presets(ctx context.Context, w widgets) ([]widgetipc.Preset, error) { return w.Presets(ctx) }

func listPresets(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, op.None, []widgetipc.Preset]{
		Verb: "list-presets", Effect: op.Read,
		Summary: locale.Key("widget-list-presets"),
		Run: func(ctx context.Context, w widgets, _ op.None) ([]widgetipc.Preset, error) {
			return presets(ctx, w)
		},
		View: presetFields.Table(locale.Key("widget-list-presets-empty"), nil),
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
		return t, op.Fail(op.Misused, "widget-error-label-or-preset")
	}
	if p.Label != nil {
		t.Label = *p.Label
	}
	if p.Preset != nil {
		t.Preset = *p.Preset
	}
	if p.Percentage != nil && (*p.Percentage < 0 || *p.Percentage > 100) {
		return t, op.Fail(op.Misused, "widget-error-percentage", locale.Str("percentage", fmt.Sprint(*p.Percentage)))
	}
	if p.Duration != nil {
		if *p.Duration < shortestToast || *p.Duration > longestToast {
			return t, op.Fail(op.Misused, "widget-error-duration", locale.Str("duration", p.Duration.String()), locale.Str("shortest", shortestToast.String()), locale.Str("longest", longestToast.String()))
		}
		t.DurationMS = intconv.Must[uint32](p.Duration.Milliseconds())
	}
	return t, nil
}

func toast(on op.Service[widgets]) op.Operation {
	return op.New(on, op.Spec[widgets, toastParams, op.None]{
		Verb: "toast", Effect: op.Write,
		Summary: locale.Key("widget-toast"),
		Help:    locale.Key("widget-toast-help"),
		Examples: []op.Example{
			{Args: "Saved --icon ld-check-symbolic", Does: locale.Key("widget-toast-example-1")},
			{Args: "Volume --percentage 40", Does: locale.Key("widget-toast-example-2")},
			{Args: "--preset saved --duration 5s", Does: locale.Key("widget-toast-example-3")},
		},
		Params: func(p *toastParams) []op.Param {
			return []op.Param{
				op.OptionalArg("label", &p.Label, locale.Key("widget-toast-label")),
				op.Flag("preset", &p.Preset, locale.Key("widget-toast-preset")).Short('p').Completing(named.Completing(on, presets,
					func(p widgetipc.Preset) op.Candidate {
						return op.Candidate{Value: p.ID, Help: locale.Verbatim(p.Label)}
					})),
				op.Flag("icon", &p.Icon, locale.Key("widget-toast-icon")).Short('i'),
				op.Flag("class", &p.Class, locale.Key("widget-toast-class")).Short('c'),
				op.Flag("percentage", &p.Percentage, locale.Key("widget-toast-percentage")),
				op.Flag("duration", &p.Duration, locale.Key("widget-toast-duration")).Short('d'),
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
