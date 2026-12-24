// Package input is the operations on the input devices, the keyboard's
// layouts and its lock keys.
package input

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// inputs is what the operations need of lys-wm.
type inputs interface {
	action.Runner
	DeviceDetails(context.Context) ([]wmipc.DeviceDetails, error)
	KeyboardLayouts(context.Context) (wmipc.KeyboardLayouts, error)
	Locks(context.Context) (wmipc.Locks, error)
}

// Noun is `lysctl input`.
func Noun() op.Noun {
	return noun(dial.Compositor(func(c *wmclient.Client) inputs { return c }))
}

func noun(on op.Service[inputs]) op.Noun {
	return op.Noun{
		Name:    "input",
		Area:    op.Compositor,
		Summary: locale.Key("input-summary"),
		Declare: func() []op.Operation {
			return []op.Operation{list(on), layouts(on), layout(on), locks(on), stickyKeys(on), slowKeys(on)}
		},
	}
}

var deviceFields = op.Fields[wmipc.DeviceDetails]{
	{Label: "ctl-label-device", Value: func(d wmipc.DeviceDetails) op.Value { return op.Text(d.Name) }},
	{Label: "ctl-label-kind", Value: func(d wmipc.DeviceDetails) op.Value {
		if d.Class != wmipc.ClassNone {
			return op.Text(d.Class)
		}
		kinds := make([]string, len(d.Capabilities))
		for i, c := range d.Capabilities {
			kinds[i] = strings.ReplaceAll(string(c), "_", " ")
		}
		return op.Text(strings.Join(kinds, ", "))
	}},
	{Label: "ctl-label-layout", Value: func(d wmipc.DeviceDetails) op.Value {
		if d.Layout == nil {
			return op.Value{}
		}
		return op.Text(d.Layout.Name)
	}},
}

func list(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, op.None, []wmipc.DeviceDetails]{
		Verb: "list", Effect: op.Read,
		Summary: locale.Key("input-list"),
		Run: func(ctx context.Context, s inputs, _ op.None) ([]wmipc.DeviceDetails, error) {
			return s.DeviceDetails(ctx)
		},
		View: deviceFields.Table(locale.Key("input-list-empty"), nil),
	})
}

// Layout is a layout of the keyboard.
type Layout struct {
	wmipc.Layout

	Active bool `json:"active"`
}

func (l Layout) called(name string) bool {
	return strings.EqualFold(l.Name, name) || strconv.FormatUint(uint64(l.Index), 10) == name
}

var layoutFields = op.Fields[Layout]{
	{Label: "input-label-number", Value: func(l Layout) op.Value { return op.Count(l.Index) }},
	{Label: "ctl-label-layout", Value: func(l Layout) op.Value { return op.Text(l.Name) }},
}

func all(ctx context.Context, s inputs) ([]Layout, error) {
	keyboard, err := s.KeyboardLayouts(ctx)
	if err != nil {
		return nil, err
	}
	found := make([]Layout, len(keyboard.Names))
	for i, name := range keyboard.Names {
		index := uint32(i)
		found[i] = Layout{Index: index, Name: name, Active: index == keyboard.Active}
	}
	return found, nil
}

func layouts(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, op.None, []Layout]{
		Verb: "layouts", Effect: op.Read,
		Summary: locale.Key("input-layouts"),
		Run:     func(ctx context.Context, s inputs, _ op.None) ([]Layout, error) { return all(ctx, s) },
		View:    layoutFields.Table(locale.Key("input-layouts-empty"), func(l Layout) bool { return l.Active }),
	})
}

const nextLayout = "next"

type layoutParams struct{ Layout *string }

func layout(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, layoutParams, Layout]{
		Verb: "layout", Effect: op.Write,
		Summary: locale.Key("input-layout"),
		Examples: []op.Example{
			{Args: nextLayout, Does: locale.Key("input-layout-example-1")},
			{Args: `"Danish"`, Does: locale.Key("input-layout-example-2")},
		},
		Params: func(p *layoutParams) []op.Param {
			return []op.Param{op.OptionalArg("layout", &p.Layout, locale.Say("input-layout-layout", locale.Str("next", nextLayout))).Completing(
				named.Completing(on, func(ctx context.Context, s inputs) ([]Layout, error) { return all(ctx, s) },
					func(l Layout) op.Candidate { return op.Candidate{Value: l.Name} }))}
		},
		Run:  func(ctx context.Context, s inputs, p layoutParams) (Layout, error) { return choose(ctx, s, p.Layout) },
		View: func(l Layout) op.Document { return op.Answer(op.Text(l.Name)) },
	})
}

func choose(ctx context.Context, s inputs, name *string) (Layout, error) {
	if name != nil && *name == nextLayout {
		if err := s.Dispatch(ctx, "nextlayout"); err != nil {
			return Layout{}, err
		}
		name = nil
	}
	known, err := all(ctx, s)
	if err != nil {
		return Layout{}, err
	}
	if name == nil {
		i := slices.IndexFunc(known, func(l Layout) bool { return l.Active })
		if i < 0 {
			return Layout{}, locale.Fail("input-error-no-active-layout")
		}
		return known[i], nil
	}
	chosen, err := named.One(named.Kind{NoneCalled: "input-error-no-layout", SeveralCalled: "input-error-several-layouts"}, known, *name, Layout.called)
	if err != nil {
		return Layout{}, err
	}
	chosen.Active = true
	return chosen, s.Dispatch(ctx, action.With("switchlayout", strconv.FormatUint(uint64(chosen.Index), 10)))
}

var lockFields = op.Fields[wmipc.Locks]{
	{Label: "input-label-caps-lock", Value: func(l wmipc.Locks) op.Value { return switched.Value(l.Caps) }},
	{Label: "input-label-num-lock", Value: func(l wmipc.Locks) op.Value { return switched.Value(l.Num) }},
	{Label: "input-label-scroll-lock", Value: func(l wmipc.Locks) op.Value { return switched.Value(l.Scroll) }},
}

func locks(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, op.None, wmipc.Locks]{
		Verb: "locks", Effect: op.Read,
		Summary: locale.Key("input-locks"),
		Run:     func(ctx context.Context, s inputs, _ op.None) (wmipc.Locks, error) { return s.Locks(ctx) },
		View:    lockFields.Record,
	})
}

// onOff is a state that lys-wm does not switch between by itself.
type onOff string

func (onOff) Values() []string { return []string{string(op.On), string(op.Off)} }

type stickyParams struct{ State onOff }

func stickyKeys(on op.Service[inputs]) op.Operation {
	return action.New(on, action.Spec[stickyParams]{
		Verb: "sticky-keys", Public: true,
		Summary: locale.Key("input-sticky-keys"),
		Help:    locale.Key("input-sticky-keys-help"),
		Params: func(p *stickyParams) []op.Param {
			return []op.Param{op.Arg("state", &p.State, locale.Key("input-sticky-keys-state"))}
		},
		Action: func(p stickyParams) string { return action.With("stickykeys", string(p.State)) },
	})
}

// delay is how long a key is held, in the whole milliseconds that lys-wm
// takes.
type delay uint16

// UnmarshalText reads a duration, or off for none.
func (d *delay) UnmarshalText(text []byte) error {
	if string(text) == string(op.Off) {
		*d = 0
		return nil
	}
	held, err := time.ParseDuration(string(text))
	ms := held.Milliseconds()
	if err != nil || ms < 0 || ms > math.MaxUint16 || time.Duration(ms)*time.Millisecond != held {
		return locale.Fail("input-error-delay", locale.Str("value", strconv.Quote(string(text))), locale.Str("off", string(op.Off)), locale.Int("longest", math.MaxUint16))
	}
	*d = delay(ms)
	return nil
}

type slowParams struct{ Delay delay }

func slowKeys(on op.Service[inputs]) op.Operation {
	return action.New(on, action.Spec[slowParams]{
		Verb: "slow-keys", Public: true,
		Summary: locale.Key("input-slow-keys"),
		Examples: []op.Example{
			{Args: "300ms", Does: locale.Key("input-slow-keys-example-1")},
			{Args: string(op.Off), Does: locale.Key("input-slow-keys-example-2")},
		},
		Params: func(p *slowParams) []op.Param {
			return []op.Param{op.Arg("delay", &p.Delay, locale.Say("input-slow-keys-delay", locale.Str("off", string(op.Off))))}
		},
		Action: func(p slowParams) string { return action.With("slowkeys", strconv.Itoa(int(p.Delay))) },
	})
}
