package workspace

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
)

// limited is the workspaces for whoever is kept off the windows of some
// apps. A layout that holds one is not there.
type limited struct {
	workspaces workspaces
	limits     op.Limits
}

func (l limited) Windows(ctx context.Context) ([]wmipc.Window, error) {
	return action.WindowsWithin(ctx, l.workspaces, l.limits)
}

// past is the first window that a layout names and windows lacks, false for
// none.
func past(windows []wmipc.Window, layout wmipc.WorkspaceLayout) (wmipc.WindowID, bool) {
	for _, id := range layout.Windows() {
		if !slices.ContainsFunc(windows, func(w wmipc.Window) bool { return w.ID == id }) {
			return id, true
		}
	}
	return 0, false
}

func (l limited) WorkspaceLayouts(ctx context.Context) ([]wmipc.WorkspaceLayout, error) {
	windows, err := l.Windows(ctx)
	if err != nil {
		return nil, err
	}
	all, err := l.workspaces.WorkspaceLayouts(ctx)
	return slices.DeleteFunc(all, func(layout wmipc.WorkspaceLayout) bool {
		_, found := past(windows, layout)
		return found
	}), err
}

func (l limited) SetWorkspaceLayout(ctx context.Context, layout wmipc.WorkspaceLayout) error {
	windows, err := l.Windows(ctx)
	if err != nil {
		return err
	}
	if id, found := past(windows, layout); found {
		return locale.Fail("workspace-error-no-window", locale.Int("window", id))
	}
	return l.workspaces.SetWorkspaceLayout(ctx, layout)
}

func (l limited) Dispatch(ctx context.Context, actions ...string) error {
	return l.workspaces.Dispatch(ctx, actions...)
}

func (l limited) Workspaces(ctx context.Context) ([]wmipc.Workspace, error) {
	return l.workspaces.Workspaces(ctx)
}

func (l limited) Outputs(ctx context.Context) ([]wmipc.Output, error) {
	return l.workspaces.Outputs(ctx)
}

func (l limited) Scratchpads(ctx context.Context) ([]wmipc.Scratchpad, error) {
	return l.workspaces.Scratchpads(ctx)
}
