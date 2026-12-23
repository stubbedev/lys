// Package workspace is the operations on workspaces and scratchpads: what
// there are, which one shows, and how its windows are laid out.
package workspace

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// workspaces is what the operations need of lys-wm.
type workspaces interface {
	action.Runner
	action.WindowLister
	action.WorkspaceLister
	action.OutputLister
	action.ScratchpadLister
	WorkspaceLayouts(context.Context) ([]wmipc.WorkspaceLayout, error)
	SetWorkspaceLayout(context.Context, wmipc.WorkspaceLayout) error
}

// Noun is `lysctl workspace`.
func Noun() op.Noun {
	return noun(dial.Compositor(func(c *wmclient.Client) workspaces { return c }))
}

func noun(on op.Service[workspaces]) op.Noun {
	on = op.Within(on, func(w workspaces, limits op.Limits) workspaces { return limited{workspaces: w, limits: limits} })
	return op.Noun{
		Name:    "workspace",
		Area:    op.Compositor,
		Summary: "The workspaces and scratchpads, and how their windows are laid out",
		Declare: func() []op.Operation {
			return []op.Operation{
				list(on), focus(on), moveToOutput(on), swap(on), arrange(on),
				layouts(on), setLayout(on),
				scratchpads(on), scratchpad(on), hideScratchpad(on),
			}
		},
	}
}

var workspaceFields = op.Fields[wmipc.Workspace]{
	{Label: "Workspace", Value: func(w wmipc.Workspace) op.Value { return op.Count(w.ID) }},
	{Label: "Name", Value: func(w wmipc.Workspace) op.Value { return op.Text(w.Name) }},
	{Label: "Output", Value: func(w wmipc.Workspace) op.Value { return op.Text(w.Output) }},
	{Label: "Windows", Value: func(w wmipc.Workspace) op.Value { return op.Count(w.Windows) }},
	{Label: "Visible", Value: func(w wmipc.Workspace) op.Value { return op.YesNo(w.Visible) }},
}

func list(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, op.None, []wmipc.Workspace]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: "List the open workspaces and mark the focused one",
		Run: func(ctx context.Context, s workspaces, _ op.None) ([]wmipc.Workspace, error) {
			return s.Workspaces(ctx)
		},
		View: workspaceFields.Table("There are no workspaces.", func(w wmipc.Workspace) bool { return w.Focused }),
	})
}

type focusParams struct{ Workspace string }

func focus(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[focusParams]{
		Verb: "focus", Public: true,
		Summary: "Show a workspace and focus it",
		Help:    action.WorkspaceHelp,
		Examples: []op.Example{
			{Args: "3", Does: "go to workspace 3"},
			{Args: "previous", Does: "go back to the one before"},
		},
		Params: func(p *focusParams) []op.Param {
			return []op.Param{op.Arg("workspace", &p.Workspace, "The workspace").Completing(action.Workspaces(on))}
		},
		Action: func(p focusParams) string { return action.With("workspace", p.Workspace) },
	})
}

type outputParams struct{ Output string }

func moveToOutput(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[outputParams]{
		Verb: "move-to-output", Public: true,
		Summary: "Move the focused workspace with its windows to an output",
		Params: func(p *outputParams) []op.Param {
			return []op.Param{action.TowardOutput(on, "output", &p.Output, "The output")}
		},
		Action: func(p outputParams) string { return action.With("moveworkspacetooutput", p.Output) },
	})
}

type swapParams struct{ First, Second string }

func swap(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[swapParams]{
		Verb: "swap", Public: true,
		Summary: "Swap the workspaces two outputs show",
		Params: func(p *swapParams) []op.Param {
			return []op.Param{
				action.TowardOutput(on, "first", &p.First, "One output"),
				action.TowardOutput(on, "second", &p.Second, "The other output"),
			}
		},
		Action: func(p swapParams) string { return action.With("swapworkspaces", p.First, p.Second) },
	})
}

// arrangement is how a workspace arranges its tiled windows.
type arrangement string

func (arrangement) Values() []string { return []string{"tree", "scroll"} }

type arrangeParams struct{ As arrangement }

func arrange(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[arrangeParams]{
		Verb: "arrange", Public: true,
		Summary: "Lay out the focused workspace as a tree or a strip of columns",
		Help:    "A tree is of splits and tab groups. A strip scrolls sideways, and each window that is not nested becomes a column of it.",
		Params: func(p *arrangeParams) []op.Param {
			return []op.Param{op.Arg("as", &p.As, "How to lay out the windows")}
		},
		Action: func(p arrangeParams) string { return action.With("setlayout", string(p.As)) },
	})
}

var layoutFields = op.Fields[wmipc.WorkspaceLayout]{
	{Label: "Workspace", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Count(l.Workspace) }},
	{Label: "Output", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Text(l.Output) }},
	{Label: "Layout", Value: func(l wmipc.WorkspaceLayout) op.Value {
		if l.Tiled == nil {
			return op.Value{}
		}
		return op.Text(l.Tiled.Layout)
	}},
	{Label: "Tiled", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Count(len(l.Windows()) - len(l.Floating)) }},
	{Label: "Floating", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Count(len(l.Floating)) }},
}

func layouts(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, op.None, []wmipc.WorkspaceLayout]{
		Verb: "layouts", Effect: op.Read,
		Summary: "List how the windows of each workspace are laid out",
		Help:    "As JSON each layout is one that set-layout takes.",
		Run: func(ctx context.Context, s workspaces, _ op.None) ([]wmipc.WorkspaceLayout, error) {
			return s.WorkspaceLayouts(ctx)
		},
		View: layoutFields.Table("No workspace holds a window.", nil),
	})
}

// layout is a workspace's layout as the layouts operation prints it.
type layout wmipc.WorkspaceLayout

// UnmarshalText reads the JSON of one layout.
func (l *layout) UnmarshalText(text []byte) error {
	if err := json.Unmarshal(text, (*wmipc.WorkspaceLayout)(l), json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("it is not the JSON of a layout: %w", err)
	}
	return nil
}

type setLayoutParams struct{ Layout layout }

func setLayout(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, setLayoutParams, op.None]{
		Verb: "set-layout", Effect: op.Write,
		Summary: "Build the layout of a workspace",
		Help:    "The windows the layout names move to its workspace, its tree is built anew and its floating windows take their places.",
		Params: func(p *setLayoutParams) []op.Param {
			return []op.Param{op.Arg("layout", &p.Layout, "The JSON of one layout, as in that of layouts").OrStdin()}
		},
		Run: func(ctx context.Context, s workspaces, p setLayoutParams) (op.None, error) {
			err := s.SetWorkspaceLayout(ctx, wmipc.WorkspaceLayout(p.Layout))
			if errors.Is(err, wmipc.ErrLayoutImpossible) {
				err = op.Errorf(op.Misused, "%w", err)
			}
			return op.None{}, err
		},
		View: op.Done,
	})
}

var scratchpadFields = op.Fields[wmipc.Scratchpad]{
	{Label: "Scratchpad", Value: func(s wmipc.Scratchpad) op.Value { return op.Text(s.Name) }},
	{Label: "Output", Value: func(s wmipc.Scratchpad) op.Value { return op.Text(s.Output) }},
	{Label: "Windows", Value: func(s wmipc.Scratchpad) op.Value { return op.Count(s.Windows) }},
}

func scratchpads(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, op.None, []wmipc.Scratchpad]{
		Verb: "scratchpads", Effect: op.Read, Public: true,
		Summary: "List the scratchpads and mark those that show",
		Run: func(ctx context.Context, s workspaces, _ op.None) ([]wmipc.Scratchpad, error) {
			return s.Scratchpads(ctx)
		},
		View: scratchpadFields.Table("There are no scratchpads.", func(s wmipc.Scratchpad) bool { return s.Shown }),
	})
}

type scratchpadParams struct{ Scratchpad string }

func scratchpad(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[scratchpadParams]{
		Verb: "scratchpad", Public: true,
		Summary: "Show a scratchpad over the focused output, or hide it there",
		Params: func(p *scratchpadParams) []op.Param {
			return []op.Param{op.Arg("scratchpad", &p.Scratchpad, "The name of the scratchpad").Completing(action.Scratchpads(on))}
		},
		Action: func(p scratchpadParams) string { return action.With("scratchpad toggle", p.Scratchpad) },
	})
}

func hideScratchpad(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "hide-scratchpad", Public: true,
		Summary: "Hide the scratchpad over the focused output",
		Action:  func(op.None) string { return "scratchpad hide" },
	})
}
