package portal

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/portal/permissions"
)

// limited is what the apps within the limits were granted.
type limited struct {
	grants store
	limits op.Limits
}

func (l limited) List(ctx context.Context) ([]permissions.App, error) {
	all, err := l.grants.List(ctx)
	return slices.DeleteFunc(all, func(a permissions.App) bool { return !l.limits(op.App, a.ID) }), err
}

func (l limited) Revoke(ctx context.Context, app string, table permissions.Table, entry string) (int, error) {
	if err := l.limits.Require(op.App, app); err != nil {
		return 0, err
	}
	return l.grants.Revoke(ctx, app, table, entry)
}
