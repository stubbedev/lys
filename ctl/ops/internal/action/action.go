// Package action declares the commands that run an action of lys-wm, and
// completes the windows, workspaces and outputs that actions take.
package action

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/named"
	"github.com/stubbedev/lys/lib/wmipc"
)

// Runner runs actions as lys-wm's dispatch request takes them.
type Runner interface {
	Dispatch(ctx context.Context, actions ...string) error
}

// Spec declares a command that runs the action its parameters make.
type Spec[P any] struct {
	Verb     string
	Summary  string
	Help     string
	Examples []op.Example
	// Effect is op.Write unless it is given.
	Effect op.Effect
	// Public is that of the operation.
	Public bool
	Params func(*P) []op.Param
	Action func(P) string
}

// New declares the command on a service that runs actions.
func New[S Runner, P any](on op.Service[S], spec Spec[P]) op.Operation {
	return Through(on, spec, func(ctx context.Context, s S, p P, act func(P) string) error { return s.Dispatch(ctx, act(p)) })
}

// Through declares the command on a service that run makes run the action,
// which act makes of the parameters.
func Through[S, P any](on op.Service[S], spec Spec[P], run func(ctx context.Context, s S, p P, act func(P) string) error) op.Operation {
	return op.New(on, SpecOf(spec, run))
}

// SpecOf is the operation that Through declares, for one that adds to it.
func SpecOf[S, P any](spec Spec[P], run func(ctx context.Context, s S, p P, act func(P) string) error) op.Spec[S, P, op.None] {
	return op.Spec[S, P, op.None]{
		Verb: spec.Verb, Effect: cmp.Or(spec.Effect, op.Write), Public: spec.Public,
		Summary: spec.Summary, Help: spec.Help, Examples: spec.Examples, Params: spec.Params,
		Run: func(ctx context.Context, s S, p P) (op.None, error) {
			return op.None{}, run(ctx, s, p, spec.Action)
		},
		View: op.Done,
	}
}

// With is the action name with its arguments, leaving out the empty ones.
func With(name string, arguments ...string) string {
	var text strings.Builder
	text.WriteString(name)
	for _, argument := range arguments {
		if argument != "" {
			text.WriteByte(' ')
			text.WriteString(argument)
		}
	}
	return text.String()
}

// If is the argument when it is wanted, and otherwise none.
func If(wanted bool, argument string) string {
	if !wanted {
		return ""
	}
	return argument
}

// Window is the argument that names a window, none for the focused one.
func Window(id *wmipc.WindowID) string {
	if id == nil {
		return ""
	}
	return strconv.FormatUint(uint64(*id), 10)
}

// Direction is a way to go from the focused window or output.
type Direction string

// The directions.
const (
	Left  Direction = "left"
	Right Direction = "right"
	Up    Direction = "up"
	Down  Direction = "down"
)

// Values is every direction.
func (Direction) Values() []string {
	return []string{string(Left), string(Right), string(Up), string(Down)}
}

// WindowLister lists the windows.
type WindowLister interface {
	Windows(context.Context) ([]wmipc.Window, error)
}

// Windows completes a window by its ID.
func Windows[S WindowLister](on op.Service[S]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on,
		func(ctx context.Context, s S) ([]wmipc.Window, error) { return s.Windows(ctx) },
		WindowCandidate)
}

// WindowCandidate is a window as a completion.
func WindowCandidate(w wmipc.Window) op.Candidate {
	return op.Candidate{Value: Window(&w.ID), Help: strings.TrimSpace(w.AppID + " " + w.Title)}
}

// WorkspaceLister lists the workspaces.
type WorkspaceLister interface {
	Workspaces(context.Context) ([]wmipc.Workspace, error)
}

// WorkspaceHelp says how a workspace is named on the command line.
const WorkspaceHelp = "A workspace is its number, the name a workspace rule gives it, e+1 or e-1 for the next or previous open one of every output, m+1 or m-1 for that of the focused output, empty for the lowest free number, or previous for the one shown before."

// Workspaces completes a workspace by its number.
func Workspaces[S WorkspaceLister](on op.Service[S]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on,
		func(ctx context.Context, s S) ([]wmipc.Workspace, error) { return s.Workspaces(ctx) },
		func(w wmipc.Workspace) op.Candidate {
			return op.Candidate{Value: strconv.Itoa(w.ID), Help: strings.TrimSpace(w.Name + " " + w.Output)}
		})
}

// ScratchpadLister lists the scratchpads.
type ScratchpadLister interface {
	Scratchpads(context.Context) ([]wmipc.Scratchpad, error)
}

// Scratchpads completes a scratchpad by its name.
func Scratchpads[S ScratchpadLister](on op.Service[S]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on,
		func(ctx context.Context, s S) ([]wmipc.Scratchpad, error) { return s.Scratchpads(ctx) },
		func(p wmipc.Scratchpad) op.Candidate { return op.Candidate{Value: p.Name, Help: p.Output} })
}

// OutputLister lists the outputs.
type OutputLister interface {
	Outputs(context.Context) ([]wmipc.Output, error)
}

// Outputs completes an output by its name.
func Outputs[S OutputLister](on op.Service[S]) func(context.Context) ([]op.Candidate, error) {
	return named.Completing(on,
		func(ctx context.Context, s S) ([]wmipc.Output, error) { return s.Outputs(ctx) },
		func(o wmipc.Output) op.Candidate { return op.Candidate{Value: o.Name, Help: o.Description} })
}

// FindOutput is the output called name, the focused one for nil.
func FindOutput(ctx context.Context, s OutputLister, name *string) (wmipc.Output, error) {
	all, err := s.Outputs(ctx)
	if err != nil {
		return wmipc.Output{}, err
	}
	wanted, missing := func(o wmipc.Output) bool { return o.Focused }, wmipc.NotFound("no output has the focus")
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

// TowardOutput is an argument for an output, by its name or by where it is
// from the focused one.
func TowardOutput[S OutputLister](on op.Service[S], name string, into *string, help string) op.Param {
	outputs := Outputs(on)
	return op.Arg(name, into, help+": its name, a direction from the focused one, or next").Completing(
		func(ctx context.Context) ([]op.Candidate, error) {
			candidates, err := outputs(ctx)
			if err != nil {
				return nil, err
			}
			for _, word := range append(Direction("").Values(), wmipc.NextOutput) {
				candidates = append(candidates, op.Candidate{Value: word})
			}
			return candidates, nil
		})
}
