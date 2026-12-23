package app

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/internal/launch"
)

// limited is the apps within the limits.
type limited struct {
	apps   apps
	limits op.Limits
}

func (l limited) past(app App) bool { return !l.limits(op.App, app.ID) }

func (l limited) Installed(ctx context.Context) ([]App, error) {
	all, err := l.apps.Installed(ctx)
	return slices.DeleteFunc(all, l.past), err
}

func (l limited) Show(ctx context.Context, name string) (Details, error) {
	app, err := l.apps.Show(ctx, name)
	if err != nil {
		return Details{}, err
	}
	if l.past(app.App) {
		return Details{}, l.limits.Require(op.App, app.ID)
	}
	return app, nil
}

func (l limited) Start(ctx context.Context, name string, targets []launch.Target) (App, error) {
	if err := launch.Reach(l.limits, targets); err != nil {
		return App{}, err
	}
	app, err := l.Show(ctx, name)
	if err != nil {
		return App{}, err
	}
	return l.apps.Start(ctx, app.ID, targets)
}

func (l limited) StartAction(ctx context.Context, name, action string) (App, error) {
	app, err := l.Show(ctx, name)
	if err != nil {
		return App{}, err
	}
	return l.apps.StartAction(ctx, app.ID, action)
}

func (l limited) Run(ctx context.Context, command []string) error { return l.apps.Run(ctx, command) }

func (l limited) Handlers(ctx context.Context, kind string) (Handlers, error) {
	handlers, err := l.apps.Handlers(ctx, kind)
	handlers.Apps = slices.DeleteFunc(handlers.Apps, l.past)
	return handlers, err
}

func (l limited) SetDefault(ctx context.Context, kind, name string) (Default, error) {
	app, err := l.Show(ctx, name)
	if err != nil {
		return Default{}, err
	}
	return l.apps.SetDefault(ctx, kind, app.ID)
}

func (l limited) ResetDefault(ctx context.Context, kind string) (Default, error) {
	usual, err := l.apps.ResetDefault(ctx, kind)
	if usual.App != nil && l.past(*usual.App) {
		usual.App = nil
	}
	return usual, err
}
