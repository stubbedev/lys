package window

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
)

// limited is the windows of the apps within the limits. Nothing is done to
// the focused window while it is not one of them.
type limited struct {
	windows windows
	limits  op.Limits
}

func (l limited) Windows(ctx context.Context) ([]wmipc.Window, error) {
	return action.WindowsWithin(ctx, l.windows, l.limits)
}

func (l limited) WindowDetails(ctx context.Context) ([]wmipc.WindowDetails, error) {
	all, err := l.windows.WindowDetails(ctx)
	return slices.DeleteFunc(all, func(w wmipc.WindowDetails) bool { return !l.limits(op.App, w.AppID) }), err
}

func (l limited) ActiveWindowDetails(ctx context.Context) (wmipc.WindowDetails, error) {
	w, err := l.windows.ActiveWindowDetails(ctx)
	if err != nil {
		return wmipc.WindowDetails{}, err
	}
	if err := l.limits.Require(op.App, w.AppID); err != nil {
		return wmipc.WindowDetails{}, err
	}
	return w, nil
}

func (l limited) PickWindow(ctx context.Context) (wmipc.WindowID, error) {
	id, err := l.windows.PickWindow(ctx)
	if err != nil {
		return 0, err
	}
	_, err = find(ctx, l, &id)
	return id, err
}

func (l limited) Icon(ctx context.Context, window wmipc.WindowID, size int) (wmipc.IconImage, error) {
	if _, err := find(ctx, l, &window); err != nil {
		return wmipc.IconImage{}, err
	}
	return l.windows.Icon(ctx, window, size)
}

// DispatchOn names the focused window too, so that the actions are not done
// to another one that gets the focus meanwhile.
func (l limited) DispatchOn(ctx context.Context, window *wmipc.WindowID, actions ...string) error {
	w, err := find(ctx, l, window)
	if err != nil {
		return err
	}
	return l.windows.DispatchOn(ctx, &w.ID, actions...)
}

// DispatchTo is DispatchOn for an action that names its window.
func (l limited) DispatchTo(ctx context.Context, window *wmipc.WindowID, act func(*wmipc.WindowID) string) error {
	w, err := find(ctx, l, window)
	if err != nil {
		return err
	}
	return l.windows.DispatchTo(ctx, &w.ID, act)
}

func (l limited) DispatchAnywhere(ctx context.Context, do string) error {
	if err := action.RequireAllWithin(ctx, l.windows, l.limits); err != nil {
		return err
	}
	return l.windows.DispatchAnywhere(ctx, do)
}

func (l limited) Workspaces(ctx context.Context) ([]wmipc.Workspace, error) {
	return l.windows.Workspaces(ctx)
}

func (l limited) Outputs(ctx context.Context) ([]wmipc.Output, error) { return l.windows.Outputs(ctx) }

func (l limited) Scratchpads(ctx context.Context) ([]wmipc.Scratchpad, error) {
	return l.windows.Scratchpads(ctx)
}
