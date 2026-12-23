package network

import (
	"context"
	"errors"
	"fmt"
	"log"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	"github.com/stubbedev/lys/lib/networkmanager"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// follow runs start and gives step every value route delivers, on the
// caller's goroutine, until step is done or ctx ends. The route is watched
// before start runs, so what start sets off is never missed.
func follow[T any](ctx context.Context, conn *dbus.Conn, route func(deliver func(T) error) dbusx.Route, start func(context.Context) error, step func(T) (done bool, err error)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	values := make(chan T, 32)
	watch, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner(networkmanager.BusName), logutil.Logged("network"),
		route(func(value T) error {
			select {
			case values <- value:
			case <-ctx.Done():
			}
			return nil
		}))
	if err != nil {
		return fmt.Errorf("watch NetworkManager: %w", err)
	}
	defer func() {
		cancel()
		if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
			log.Printf("network: %v", err)
		}
	}()
	if err := start(ctx); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case value := <-values:
			if done, err := step(value); done {
				return err
			}
		}
	}
}

// activeTransition is an active connection moving to another state.
type activeTransition struct {
	path   dbus.ObjectPath
	state  ActiveState
	reason ActiveReason
}

// ActivationError is a profile that went down instead of up.
type ActivationError struct{ Reason ActiveReason }

func (e *ActivationError) Error() string {
	if text := reasonText(e.Reason); text != "" {
		return "it did not come up: " + text
	}
	return fmt.Sprintf("it did not come up (reason %d)", e.Reason)
}

// ActivateAndWait brings the saved profile at path up as Activate does, and
// returns once it is up, has failed or ctx ends.
func (s *Settings) ActivateAndWait(ctx context.Context, path dbus.ObjectPath) error {
	var active dbus.ObjectPath
	return follow(ctx, s.nm.conn,
		func(deliver func(activeTransition) error) dbusx.Route {
			return dbusx.OnUnder(activeStateChanged, activeConnectionsPath, func(path dbus.ObjectPath, change activeStateChange, _ dbus.Sequence) error {
				return deliver(activeTransition{path: path, state: ActiveState(change.State), reason: ActiveReason(change.Reason)})
			})
		},
		func(ctx context.Context) error {
			var err error
			if active, err = s.nm.activate(ctx, path, rootPath, rootPath); err != nil {
				return fmt.Errorf("activate the profile %s: %w", path, err)
			}
			return nil
		},
		func(t activeTransition) (bool, error) {
			switch {
			case t.path != active:
				return false, nil
			case t.state == ActiveActivated:
				return true, nil
			case t.state == ActiveDeactivated:
				return true, &ActivationError{Reason: t.reason}
			}
			return false, nil
		})
}
