package wm

import "github.com/stubbedev/lys/lib/wmipc"

type (
	MirrorAction struct {
		Output string
		Source string
	}
	UnmirrorAction           struct{ Output string }
	PrimaryOutputAction      struct{ Output string }
	ClearPrimaryOutputAction struct{}
)

func (MirrorAction) isEffect()             {}
func (UnmirrorAction) isEffect()           {}
func (PrimaryOutputAction) isEffect()      {}
func (ClearPrimaryOutputAction) isEffect() {}

func (a MirrorAction) String() string {
	return wmipc.ActionMirror + " " + a.Output + " " + a.Source
}

func (a UnmirrorAction) String() string { return wmipc.ActionUnmirror + " " + a.Output }

func (a PrimaryOutputAction) String() string { return wmipc.ActionPrimaryOutput + " " + a.Output }

func (ClearPrimaryOutputAction) String() string { return wmipc.ActionClearPrimaryOutput }

func (a MirrorAction) apply(s State, _ Settings) (State, []Effect, error) { return emit(s, a) }

func (a UnmirrorAction) apply(s State, _ Settings) (State, []Effect, error) { return emit(s, a) }

func (a PrimaryOutputAction) apply(s State, _ Settings) (State, []Effect, error) { return emit(s, a) }

func (a ClearPrimaryOutputAction) apply(s State, _ Settings) (State, []Effect, error) {
	return emit(s, a)
}

func parseMirror(spec ActionSpec, args []string, _ string) (Action, error) {
	if err := exactly(spec, args, 2); err != nil {
		return nil, err
	}
	if args[0] == args[1] {
		return nil, badArgs(spec, "%q cannot mirror itself", args[0])
	}
	return MirrorAction{Output: args[0], Source: args[1]}, nil
}

func outputNamed(build func(string) Action) func(ActionSpec, []string, string) (Action, error) {
	return func(spec ActionSpec, args []string, _ string) (Action, error) {
		if err := exactly(spec, args, 1); err != nil {
			return nil, err
		}
		return build(args[0]), nil
	}
}
