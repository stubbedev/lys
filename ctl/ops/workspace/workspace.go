// Package workspace is the operations on workspaces and scratchpads: what
// there are, which one shows, and how its windows are laid out.
package workspace

import (
	"context"
	"encoding/json/v2"
	"errors"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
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
		Summary: locale.Key("workspace-summary"),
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
	{Label: "ctl-label-workspace", Value: func(w wmipc.Workspace) op.Value { return op.Count(w.ID) }},
	{Label: "ctl-label-name", Value: func(w wmipc.Workspace) op.Value { return op.Text(w.Name) }},
	{Label: "ctl-label-output", Value: func(w wmipc.Workspace) op.Value { return op.Text(w.Output) }},
	{Label: "workspace-label-windows", Value: func(w wmipc.Workspace) op.Value { return op.Count(w.Windows) }},
	{Label: "workspace-label-visible", Value: func(w wmipc.Workspace) op.Value { return op.YesNo(w.Visible) }},
}

func list(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, op.None, []wmipc.Workspace]{
		Verb: "list", Effect: op.Read, Public: true,
		Summary: locale.Key("workspace-list"),
		Run: func(ctx context.Context, s workspaces, _ op.None) ([]wmipc.Workspace, error) {
			return s.Workspaces(ctx)
		},
		View: workspaceFields.Table(locale.Key("workspace-list-empty"), func(w wmipc.Workspace) bool { return w.Focused }),
	})
}

type focusParams struct{ Workspace string }

func focus(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[focusParams]{
		Verb: "focus", Public: true,
		Summary: locale.Key("workspace-focus"),
		Help:    locale.Key("workspace-focus-help"),
		Examples: []op.Example{
			{Args: "3", Does: locale.Key("workspace-focus-example-1")},
			{Args: "previous", Does: locale.Key("workspace-focus-example-2")},
		},
		Params: func(p *focusParams) []op.Param {
			return []op.Param{op.Arg("workspace", &p.Workspace, locale.Key("workspace-focus-workspace")).Completing(action.Workspaces(on))}
		},
		Action: func(p focusParams) string { return action.With("workspace", p.Workspace) },
	})
}

type outputParams struct{ Output string }

func moveToOutput(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[outputParams]{
		Verb: "move-to-output", Public: true,
		Summary: locale.Key("workspace-move-to-output"),
		Params: func(p *outputParams) []op.Param {
			return []op.Param{action.TowardOutput(on, "output", &p.Output, locale.Key("workspace-move-to-output-output"))}
		},
		Action: func(p outputParams) string { return action.With("moveworkspacetooutput", p.Output) },
	})
}

type swapParams struct{ First, Second string }

func swap(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[swapParams]{
		Verb: "swap", Public: true,
		Summary: locale.Key("workspace-swap"),
		Params: func(p *swapParams) []op.Param {
			return []op.Param{
				action.TowardOutput(on, "first", &p.First, locale.Key("workspace-swap-first")),
				action.TowardOutput(on, "second", &p.Second, locale.Key("workspace-swap-second")),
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
		Summary: locale.Key("workspace-arrange"),
		Help:    locale.Key("workspace-arrange-help"),
		Params: func(p *arrangeParams) []op.Param {
			return []op.Param{op.Arg("as", &p.As, locale.Key("workspace-arrange-as"))}
		},
		Action: func(p arrangeParams) string { return action.With("setlayout", string(p.As)) },
	})
}

var layoutFields = op.Fields[wmipc.WorkspaceLayout]{
	{Label: "ctl-label-workspace", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Count(l.Workspace) }},
	{Label: "ctl-label-output", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Text(l.Output) }},
	{Label: "ctl-label-layout", Value: func(l wmipc.WorkspaceLayout) op.Value {
		if l.Tiled == nil {
			return op.Value{}
		}
		return op.Text(l.Tiled.Layout)
	}},
	{Label: "workspace-label-tiled", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Count(len(l.Windows()) - len(l.Floating)) }},
	{Label: "workspace-label-floating", Value: func(l wmipc.WorkspaceLayout) op.Value { return op.Count(len(l.Floating)) }},
}

func layouts(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, op.None, []wmipc.WorkspaceLayout]{
		Verb: "layouts", Effect: op.Read,
		Summary: locale.Key("workspace-layouts"),
		Help:    locale.Key("workspace-layouts-help"),
		Run: func(ctx context.Context, s workspaces, _ op.None) ([]wmipc.WorkspaceLayout, error) {
			return s.WorkspaceLayouts(ctx)
		},
		View: layoutFields.Table(locale.Key("workspace-layouts-empty"), nil),
	})
}

// layout is a workspace's layout as the layouts operation prints it.
type layout wmipc.WorkspaceLayout

// UnmarshalText reads the JSON of one layout.
func (l *layout) UnmarshalText(text []byte) error {
	if err := json.Unmarshal(text, (*wmipc.WorkspaceLayout)(l), json.RejectUnknownMembers(true)); err != nil {
		return locale.Wrap(err, "workspace-error-not-layout")
	}
	return nil
}

type setLayoutParams struct{ Layout layout }

func setLayout(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, setLayoutParams, op.None]{
		Verb: "set-layout", Effect: op.Write,
		Summary: locale.Key("workspace-set-layout"),
		Help:    locale.Key("workspace-set-layout-help"),
		Params: func(p *setLayoutParams) []op.Param {
			return []op.Param{op.Arg("layout", &p.Layout, locale.Key("workspace-set-layout-layout")).OrStdin()}
		},
		Run: func(ctx context.Context, s workspaces, p setLayoutParams) (op.None, error) {
			err := s.SetWorkspaceLayout(ctx, wmipc.WorkspaceLayout(p.Layout))
			if errors.Is(err, wmipc.ErrLayoutImpossible) {
				err = op.Kinded(op.Misused, err)
			}
			return op.None{}, err
		},
		View: op.Done,
	})
}

var scratchpadFields = op.Fields[wmipc.Scratchpad]{
	{Label: "workspace-label-scratchpad", Value: func(s wmipc.Scratchpad) op.Value { return op.Text(s.Name) }},
	{Label: "ctl-label-output", Value: func(s wmipc.Scratchpad) op.Value { return op.Text(s.Output) }},
	{Label: "workspace-label-windows", Value: func(s wmipc.Scratchpad) op.Value { return op.Count(s.Windows) }},
}

func scratchpads(on op.Service[workspaces]) op.Operation {
	return op.New(on, op.Spec[workspaces, op.None, []wmipc.Scratchpad]{
		Verb: "scratchpads", Effect: op.Read, Public: true,
		Summary: locale.Key("workspace-scratchpads"),
		Run: func(ctx context.Context, s workspaces, _ op.None) ([]wmipc.Scratchpad, error) {
			return s.Scratchpads(ctx)
		},
		View: scratchpadFields.Table(locale.Key("workspace-scratchpads-empty"), func(s wmipc.Scratchpad) bool { return s.Shown }),
	})
}

type scratchpadParams struct{ Scratchpad string }

func scratchpad(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[scratchpadParams]{
		Verb: "scratchpad", Public: true,
		Summary: locale.Key("workspace-scratchpad"),
		Params: func(p *scratchpadParams) []op.Param {
			return []op.Param{op.Arg("scratchpad", &p.Scratchpad, locale.Key("workspace-scratchpad-scratchpad")).Completing(action.Scratchpads(on))}
		},
		Action: func(p scratchpadParams) string { return action.With("scratchpad toggle", p.Scratchpad) },
	})
}

func hideScratchpad(on op.Service[workspaces]) op.Operation {
	return action.New(on, action.Spec[op.None]{
		Verb: "hide-scratchpad", Public: true,
		Summary: locale.Key("workspace-hide-scratchpad"),
		Action:  func(op.None) string { return "scratchpad hide" },
	})
}
