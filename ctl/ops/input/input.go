// Package input is the operations on the input devices, the keyboard's
// layouts and its lock keys.
package input

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/ctl/dial"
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
		Summary: "The input devices, the keyboard layout and the lock keys",
		Declare: func() []op.Operation {
			return []op.Operation{list(on), layouts(on), layout(on), locks(on), stickyKeys(on), slowKeys(on)}
		},
	}
}

var deviceFields = op.Fields[wmipc.DeviceDetails]{
	{Label: "Device", Value: func(d wmipc.DeviceDetails) op.Value { return op.Text(d.Name) }},
	{Label: "Kind", Value: func(d wmipc.DeviceDetails) op.Value {
		if d.Class != wmipc.ClassNone {
			return op.Text(d.Class)
		}
		kinds := make([]string, len(d.Capabilities))
		for i, c := range d.Capabilities {
			kinds[i] = strings.ReplaceAll(string(c), "_", " ")
		}
		return op.Text(strings.Join(kinds, ", "))
	}},
	{Label: "Layout", Value: func(d wmipc.DeviceDetails) op.Value {
		if d.Layout == nil {
			return op.Value{}
		}
		return op.Text(d.Layout.Name)
	}},
}

func list(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, op.None, []wmipc.DeviceDetails]{
		Verb: "list", Effect: op.Read,
		Summary: "List the input devices",
		Run: func(ctx context.Context, s inputs, _ op.None) ([]wmipc.DeviceDetails, error) {
			return s.DeviceDetails(ctx)
		},
		View: deviceFields.Table("There are no input devices.", nil),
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
	{Label: "Number", Value: func(l Layout) op.Value { return op.Count(l.Index) }},
	{Label: "Layout", Value: func(l Layout) op.Value { return op.Text(l.Name) }},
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
		Summary: "List the layouts of the keyboard and mark the active one",
		Run:     func(ctx context.Context, s inputs, _ op.None) ([]Layout, error) { return all(ctx, s) },
		View:    layoutFields.Table("The keyboard has no layout.", func(l Layout) bool { return l.Active }),
	})
}

const nextLayout = "next"

type layoutParams struct{ Layout *string }

func layout(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, layoutParams, Layout]{
		Verb: "layout", Effect: op.Write,
		Summary: "Print or choose the layout of the keyboard",
		Examples: []op.Example{
			{Args: "next", Does: "go to the next layout, and from the last to the first"},
			{Args: `"Danish"`, Does: "type with the Danish layout"},
		},
		Params: func(p *layoutParams) []op.Param {
			return []op.Param{op.OptionalArg("layout", &p.Layout, "The number or the name of a layout, as layouts lists them, or next").Completing(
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
			return Layout{}, wmipc.NotFound("the keyboard has no active layout")
		}
		return known[i], nil
	}
	chosen, err := named.One(named.Kind{Word: "layout", Key: "number"}, known, *name, Layout.called)
	if err != nil {
		return Layout{}, err
	}
	chosen.Active = true
	return chosen, s.Dispatch(ctx, action.With("switchlayout", strconv.FormatUint(uint64(chosen.Index), 10)))
}

var lockFields = op.Fields[wmipc.Locks]{
	{Label: "Caps Lock", Value: func(l wmipc.Locks) op.Value { return switched.Value(l.Caps) }},
	{Label: "Num Lock", Value: func(l wmipc.Locks) op.Value { return switched.Value(l.Num) }},
	{Label: "Scroll Lock", Value: func(l wmipc.Locks) op.Value { return switched.Value(l.Scroll) }},
}

func locks(on op.Service[inputs]) op.Operation {
	return op.New(on, op.Spec[inputs, op.None, wmipc.Locks]{
		Verb: "locks", Effect: op.Read,
		Summary: "Show which lock keys are on",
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
		Summary: "Let a modifier pressed alone hold for the next key",
		Help:    "Pressed twice, the modifier stays on until it is pressed again.",
		Params: func(p *stickyParams) []op.Param {
			return []op.Param{op.Arg("state", &p.State, "Turn it on or off")}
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
		return fmt.Errorf("%q is neither off nor a time from 0ms to %dms", text, math.MaxUint16)
	}
	*d = delay(ms)
	return nil
}

type slowParams struct{ Delay delay }

func slowKeys(on op.Service[inputs]) op.Operation {
	return action.New(on, action.Spec[slowParams]{
		Verb: "slow-keys", Public: true,
		Summary:  "Take a key only once it was held for a time",
		Examples: []op.Example{{Args: "300ms", Does: "ignore keys that are only brushed"}, {Args: "off", Does: "take every key at once"}},
		Params: func(p *slowParams) []op.Param {
			return []op.Param{op.Arg("delay", &p.Delay, "How long to hold a key, or off")}
		},
		Action: func(p slowParams) string { return action.With("slowkeys", strconv.Itoa(int(p.Delay))) },
	})
}
