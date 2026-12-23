package window

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/ctl/ops/internal/switched"
	"github.com/stubbedev/lys/lib/wmipc"
)

// State is whether the focused window is in the state asked for.
type State struct {
	On bool `json:"on"`
}

func (s State) view() op.Document { return op.Answer(switched.Value(s.On)) }

const stateHelp = "Without STATE it is printed."

type stateParams struct{ State *op.Switch }

func (p *stateParams) param() op.Param {
	return switched.Param(&p.State, "Turn it on, off, or to the other of the two")
}

// change turns the state that holds reads on or off with the action that
// makes, or prints it.
func change(ctx context.Context, s windows, to *op.Switch, holds func(wmipc.WindowDetails) bool, action func(on bool) string) (State, error) {
	read := func(ctx context.Context) (bool, error) {
		w, err := s.ActiveWindowDetails(ctx)
		return holds(w), err
	}
	on, err := switched.Change(ctx, to, read, func(ctx context.Context, on bool) error {
		return s.Dispatch(ctx, action(on))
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
	return op.New(on, op.Spec[windows, stateParams, State]{
		Verb: "float", Effect: op.Write, Public: true,
		Summary: "Print or set whether the focused window floats",
		Help:    stateHelp,
		Params:  func(p *stateParams) []op.Param { return []op.Param{p.param()} },
		Run:     func(ctx context.Context, s windows, p stateParams) (State, error) { return floating(ctx, s, p.State) },
		View:    State.view,
	})
}

func floating(ctx context.Context, s windows, to *op.Switch) (State, error) {
	w, err := s.ActiveWindowDetails(ctx)
	if err != nil {
		return State{}, err
	}
	is := State{On: w.Floating}
	if to == nil || *to != op.Toggle && (*to == op.On) == is.On {
		return is, nil
	}
	return State{On: !is.On}, s.Dispatch(ctx, "togglefloating")
}

type fullscreenParams struct {
	stateParams

	Fake bool
}

func fullscreen(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, fullscreenParams, State]{
		Verb: "fullscreen", Effect: op.Write, Public: true,
		Summary: "Print or set whether the focused window covers its output",
		Help:    stateHelp,
		Examples: []op.Example{
			{Args: "toggle", Does: "make the window fullscreen, or end that"},
			{Args: "on --fake", Does: "let a video player fill its tile"},
		},
		Params: func(p *fullscreenParams) []op.Param {
			return []op.Param{p.param(), op.Flag("fake", &p.Fake, "Leave the window where it is and only tell it that it is fullscreen")}
		},
		Run: func(ctx context.Context, s windows, p fullscreenParams) (State, error) {
			holds := func(w wmipc.WindowDetails) bool { return w.Fullscreen }
			if p.Fake {
				holds = func(w wmipc.WindowDetails) bool { return w.ClientFullscreen && !w.Fullscreen }
			}
			return change(ctx, s, p.State, holds, func(on bool) string {
				return action.With("fullscreen", onOff(on), action.If(p.Fake, "fake"))
			})
		},
		View: State.view,
	})
}

func maximize(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, stateParams, State]{
		Verb: "maximize", Effect: op.Write, Public: true,
		Summary: "Print or set whether the focused window fills the usable area",
		Help:    stateHelp + " A maximized window leaves the bars in sight.",
		Params:  func(p *stateParams) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s windows, p stateParams) (State, error) {
			return change(ctx, s, p.State, func(w wmipc.WindowDetails) bool { return w.Maximized },
				func(on bool) string { return action.With("maximize", onOff(on)) })
		},
		View: State.view,
	})
}

func pin(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, stateParams, State]{
		Verb: "pin", Effect: op.Write, Public: true,
		Summary: "Print or set whether the focused window stays on every workspace",
		Help:    stateHelp + " A tiled window floats first.",
		Params:  func(p *stateParams) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s windows, p stateParams) (State, error) {
			return change(ctx, s, p.State, func(w wmipc.WindowDetails) bool { return w.Pinned },
				func(on bool) string { return action.With("pin", onOff(on)) })
		},
		View: State.view,
	})
}

func swallow(on op.Service[windows]) op.Operation {
	return op.New(on, op.Spec[windows, stateParams, State]{
		Verb: "swallow", Effect: op.Write, Public: true,
		Summary: "Print or set whether the focused window hides its terminal",
		Help:    stateHelp + " It is on for a window shown in place of the terminal it was started from.",
		Params:  func(p *stateParams) []op.Param { return []op.Param{p.param()} },
		Run: func(ctx context.Context, s windows, p stateParams) (State, error) {
			return swallowing(ctx, s, p.State)
		},
		View: State.view,
	})
}

func swallowing(ctx context.Context, s windows, to *op.Switch) (State, error) {
	read := func(ctx context.Context) (bool, error) {
		all, err := s.WindowDetails(ctx)
		if err != nil {
			return false, err
		}
		i := slices.IndexFunc(all, focused)
		if i < 0 {
			return false, wmipc.NotFound("no window has the focus")
		}
		return slices.ContainsFunc(all, func(w wmipc.WindowDetails) bool { return w.SwallowedBy == all[i].ID }), nil
	}
	on, err := switched.Change(ctx, to, read, func(ctx context.Context, on bool) error {
		return s.Dispatch(ctx, action.With("swallow", onOff(on)))
	})
	return State{On: on}, err
}
