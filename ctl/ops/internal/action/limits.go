package action

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/wmipc"
)

// WindowsWithin is the windows of the apps within the limits.
func WindowsWithin(ctx context.Context, s WindowLister, limits op.Limits) ([]wmipc.Window, error) {
	all, err := s.Windows(ctx)
	return slices.DeleteFunc(all, func(w wmipc.Window) bool { return !limits(op.App, w.AppID) }), err
}

// RequireAllWithin refuses an action that can land on any window while one
// of an app past the limits is open.
func RequireAllWithin(ctx context.Context, s WindowLister, limits op.Limits) error {
	all, err := s.Windows(ctx)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(all, func(w wmipc.Window) bool { return !limits(op.App, w.AppID) }) {
		return op.Errorf(op.Refused, "this can land on any window, and one that is not to be reached is open")
	}
	return nil
}
