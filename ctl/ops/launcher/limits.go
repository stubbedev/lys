package launcher

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/shell/service/launcher/rowid"
	"github.com/stubbedev/lys/shell/service/launcherbus"
)

// limited is the rows within the limits. A row without an ID is within none.
type limited struct {
	launcher

	limits op.Limits
}

func (l limited) Search(ctx context.Context, query string, limit uint32) ([]launcherbus.Row, error) {
	rows, err := l.launcher.Search(ctx, query, launcherbus.All)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(r launcherbus.Row) bool { return !l.limits(op.LauncherRow, r.ID) })
	return rows[:min(len(rows), int(limit))], nil
}

func (l limited) RunRow(ctx context.Context, id rowid.ID) error {
	if err := l.limits.Require(op.LauncherRow, string(id)); err != nil {
		return err
	}
	return l.launcher.RunRow(ctx, id)
}

func (l limited) History(ctx context.Context, mode string) ([]string, error) {
	launches, err := l.launcher.History(ctx, mode)
	return slices.DeleteFunc(launches, func(entry string) bool { return !l.limits(op.App, desktopentry.AppIDOf(entry)) }), err
}
