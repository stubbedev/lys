package wm

import (
	"context"
	"iter"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/action"
	"github.com/stubbedev/lys/lib/wmipc"
)

// limited is lys-wm for whoever is kept off the windows of some apps.
type limited struct {
	compositor compositor
	limits     op.Limits
}

func (l limited) Perform(ctx context.Context, actions []string) error {
	if err := action.RequireAllWithin(ctx, l.compositor, l.limits); err != nil {
		return err
	}
	return l.compositor.Perform(ctx, actions)
}

func (l limited) Dispatch(ctx context.Context, actions ...string) error {
	return l.compositor.Dispatch(ctx, actions...)
}

func (l limited) Windows(ctx context.Context) ([]wmipc.Window, error) {
	return action.WindowsWithin(ctx, l.compositor, l.limits)
}

// CastTarget is nothing while the screencasts show a window that is not
// there for whoever asks.
func (l limited) CastTarget(ctx context.Context) (wmipc.CastTarget, error) {
	target, err := l.compositor.CastTarget(ctx)
	if err != nil || target.Kind != wmipc.CastWindow {
		return target, err
	}
	windows, err := l.Windows(ctx)
	if err != nil {
		return wmipc.CastTarget{}, err
	}
	if !slices.ContainsFunc(windows, func(w wmipc.Window) bool { return w.ID == target.Window }) {
		return wmipc.CastTarget{Kind: wmipc.CastNone}, nil
	}
	return target, nil
}

func (l limited) Version(ctx context.Context) (int, error) { return l.compositor.Version(ctx) }

func (l limited) Binary(ctx context.Context) (string, error) { return l.compositor.Binary(ctx) }

func (l limited) ConfigProblems(ctx context.Context) (wmipc.ConfigProblems, error) {
	return l.compositor.ConfigProblems(ctx)
}

func (l limited) Reload(ctx context.Context) (wmipc.ConfigProblems, error) {
	return l.compositor.Reload(ctx)
}

func (l limited) ReducedMotion(ctx context.Context) (bool, error) {
	return l.compositor.ReducedMotion(ctx)
}

func (l limited) Submap(ctx context.Context) (string, error) { return l.compositor.Submap(ctx) }

func (l limited) Overview(ctx context.Context) (bool, error) { return l.compositor.Overview(ctx) }

func (l limited) BindDetails(ctx context.Context) ([]wmipc.BindDetails, error) {
	return l.compositor.BindDetails(ctx)
}

func (l limited) Layers(ctx context.Context) ([]wmipc.Layer, error) { return l.compositor.Layers(ctx) }

func (l limited) Upgrade(ctx context.Context, p wmipc.UpgradeParams) (wmipc.UpgradeResult, error) {
	return l.compositor.Upgrade(ctx, p)
}

func (l limited) Changes(context.Context, []wmipc.EventKind) iter.Seq2[wmipc.Event, error] {
	return refused
}

func (l limited) State(context.Context, []wmipc.EventKind) iter.Seq2[wmipc.Event, error] {
	return refused
}

func refused(yield func(wmipc.Event, error) bool) {
	yield(nil, op.Errorf(op.Refused, "the events tell of every window, and some are not to be reached"))
}
