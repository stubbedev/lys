package window

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/lib/wmipc"
)

// State is whether the window is in the state asked for.
type State struct {
	On bool `json:"on"`
}

func (s State) view() op.Document { return op.Answer(switched.Value(s.On)) }

const stateHelp = "Without STATE it is printed."

type stateParams struct {
	windowParams

	State *op.Switch
}

func (p *stateParams) params(on op.Service[windows]) []op.Param {
	return []op.Param{switched.Param(&p.State, "Turn it on, off, or to the other of the two"), windowFlag(on, &p.Window)}
}

// stated declares an operation that prints or sets a state of a window.
func stated[P any, T targeting[P]](on op.Service[windows], spec op.Spec[windows, P, State]) op.Operation {
	spec.Effect, spec.Public, spec.View, spec.Subject = op.Write, true, State.view, subject[P, T]
	return op.New(on, spec)
}

// change turns the state of the window that holds reads on or off with the
// action that makes, or prints it.
func change(ctx context.Context, s windows, p stateParams, holds func(wmipc.WindowDetails) bool, action func(on bool) string) (State, error) {
	read := func(ctx context.Context) (bool, error) {
		w, err := find(ctx, s, p.Window)
		return holds(w), err
	}
	on, err := switched.Change(ctx, p.State, read, func(ctx context.Context, on bool) error {
		return s.DispatchOn(ctx, p.Window, action(on))
	})
	return State{On: on}, err
}

func onOff(on bool) string {
	if on {
		return string(op.On)
	}
	return string(op.Off)
}

func float(on op.Service[windows]) op.Operation {
	return stated(on, op.Spec[windows, stateParams, State]{
		Verb:    "float",
		Summary: "Print or set whether a window floats",
		Help:    stateHelp,
		Params:  func(p *stateParams) []op.Param { return p.params(on) },
		Run:     floating,
	})
}

func floating(ctx context.Context, s windows, p stateParams) (State, error) {
	w, err := find(ctx, s, p.Window)
	if err != nil {
		return State{}, err
	}
	is := State{On: w.Floating}
	if to := p.State; to == nil || *to != op.Toggle && (*to == op.On) == is.On {
		return is, nil
	}
	return State{On: !is.On}, s.DispatchOn(ctx, p.Window, "togglefloating")
}

type fullscreenParams struct {
	stateParams

	Fake bool
}

func fullscreen(on op.Service[windows]) op.Operation {
	return stated(on, op.Spec[windows, fullscreenParams, State]{
		Verb:    "fullscreen",
		Summary: "Print or set whether a window covers its output",
		Help:    stateHelp,
		Examples: []op.Example{
			{Args: "toggle", Does: "make the window fullscreen, or end that"},
			{Args: "on --fake", Does: "let a video player fill its tile"},
		},
		Params: func(p *fullscreenParams) []op.Param {
			return append(p.params(on), op.Flag("fake", &p.Fake, "Leave the window where it is and only tell it that it is fullscreen"))
		},
		Run: func(ctx context.Context, s windows, p fullscreenParams) (State, error) {
			holds := func(w wmipc.WindowDetails) bool { return w.Fullscreen }
			if p.Fake {
				holds = func(w wmipc.WindowDetails) bool { return w.ClientFullscreen && !w.Fullscreen }
			}
			return change(ctx, s, p.stateParams, holds, func(on bool) string {
				return action.With("fullscreen", onOff(on), action.If(p.Fake, "fake"))
			})
		},
	})
}

func maximize(on op.Service[windows]) op.Operation {
	return stated(on, op.Spec[windows, stateParams, State]{
		Verb:    "maximize",
		Summary: "Print or set whether a window fills the usable area",
		Help:    stateHelp + " A maximized window leaves the bars in sight.",
		Params:  func(p *stateParams) []op.Param { return p.params(on) },
		Run: func(ctx context.Context, s windows, p stateParams) (State, error) {
			return change(ctx, s, p, func(w wmipc.WindowDetails) bool { return w.Maximized },
				func(on bool) string { return action.With("maximize", onOff(on)) })
		},
	})
}

func pin(on op.Service[windows]) op.Operation {
	return stated(on, op.Spec[windows, stateParams, State]{
		Verb:    "pin",
		Summary: "Print or set whether a window stays on every workspace",
		Help:    stateHelp + " A tiled window floats first.",
		Params:  func(p *stateParams) []op.Param { return p.params(on) },
		Run: func(ctx context.Context, s windows, p stateParams) (State, error) {
			return change(ctx, s, p, func(w wmipc.WindowDetails) bool { return w.Pinned },
				func(on bool) string { return action.With("pin", onOff(on)) })
		},
	})
}

func swallow(on op.Service[windows]) op.Operation {
	return stated(on, op.Spec[windows, stateParams, State]{
		Verb:    "swallow",
		Summary: "Print or set whether a window hides its terminal",
		Help:    stateHelp + " It is on for a window shown in place of the terminal it was started from.",
		Params:  func(p *stateParams) []op.Param { return p.params(on) },
		Run:     swallowing,
	})
}

func swallowing(ctx context.Context, s windows, p stateParams) (State, error) {
	read := func(ctx context.Context) (bool, error) {
		w, err := find(ctx, s, p.Window)
		if err != nil {
			return false, err
		}
		all, err := s.WindowDetails(ctx)
		return slices.ContainsFunc(all, func(o wmipc.WindowDetails) bool { return o.SwallowedBy == w.ID }), err
	}
	on, err := switched.Change(ctx, p.State, read, func(ctx context.Context, on bool) error {
		return s.DispatchOn(ctx, p.Window, action.With("swallow", onOff(on)))
	})
	return State{On: on}, err
}
