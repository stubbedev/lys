package window

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

// limited tells only of the windows of the apps within the limits. What is
// done to the focused window is done to it whichever it is.
type limited struct {
	windows windows
	limits  op.Limits
}

func (l limited) Windows(ctx context.Context) ([]wmipc.Window, error) {
	all, err := l.windows.Windows(ctx)
	return slices.DeleteFunc(all, func(w wmipc.Window) bool { return !l.limits(op.App, w.AppID) }), err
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

func (l limited) Dispatch(ctx context.Context, actions ...string) error {
	return l.windows.Dispatch(ctx, actions...)
}

func (l limited) Workspaces(ctx context.Context) ([]wmipc.Workspace, error) {
	return l.windows.Workspaces(ctx)
}

func (l limited) Outputs(ctx context.Context) ([]wmipc.Output, error) { return l.windows.Outputs(ctx) }

func (l limited) Scratchpads(ctx context.Context) ([]wmipc.Scratchpad, error) {
	return l.windows.Scratchpads(ctx)
}
