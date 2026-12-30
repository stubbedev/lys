package agents

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/store"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/systemd1"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
)

const daemonUnit = agentsapi.DaemonProgram + ".service"

var activeState = dbusx.Plain[string]("ActiveState")

// UnitRuns is Deps.Runs by the service manager of the user, on its session bus
// conn.
func UnitRuns(conn *dbus.Conn, failed func(error)) func(context.Context, func(bool)) error {
	return func(ctx context.Context, runs func(bool)) error {
		manager := systemd1.Manager(conn)
		if err := manager.CallWithContext(ctx, systemd1.ManagerInterface+".Subscribe", 0).Err; err != nil {
			return fmt.Errorf("follow the units of the user: %w", err)
		}
		var unit dbus.ObjectPath
		if err := manager.CallWithContext(ctx, systemd1.ManagerInterface+".LoadUnit", 0, daemonUnit).Store(&unit); err != nil {
			return fmt.Errorf("find %s: %w", daemonUnit, err)
		}
		remote := dbusx.NewRemote(conn, dbusx.Address{Name: systemd1.BusName, Path: unit, Interface: systemd1.UnitInterface})
		_, err := dbusx.Follow(ctx, remote, activeState, func(state string) { runs(systemd1.IsActive(state)) }, func(err error) {
			if errors.Is(err, dbusx.ErrNotRunning) {
				runs(false)
				return
			}
			failed(err)
		})
		if err != nil {
			return fmt.Errorf("follow %s: %w", daemonUnit, err)
		}
		<-ctx.Done()
		return nil
	}
}

// EverUsed is Deps.Used by what the service keeps in the home of env, which it
// makes as it first starts.
func EverUsed(env xdg.Env, failed func(error)) func() bool {
	return func() bool {
		dir, err := store.Dir(env)
		if err != nil {
			failed(err)
			return false
		}
		_, err = os.Stat(store.Path(dir))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed(fmt.Errorf("look for the sessions of the agents: %w", err))
		}
		return err == nil
	}
}
