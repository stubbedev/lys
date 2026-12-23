// Package sessionctl runs the power menu's built-in session actions in
// process: lock, suspend, reboot and power off through logind, and log
// out through lys-wm while it runs, else logind.
package sessionctl

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// ErrNoSystemBus is a built-in that needs logind asked of a shell with
// no system bus.
var ErrNoSystemBus = errors.New("no system bus to reach logind on")

// SystemBus hands the connection logind is reached over, asked only
// when the action needs logind.
type SystemBus func() (*dbus.Conn, error)

// On is the SystemBus of an open connection; nil is ErrNoSystemBus.
func On(conn *dbus.Conn) SystemBus {
	return func() (*dbus.Conn, error) {
		if conn == nil {
			return nil, ErrNoSystemBus
		}
		return conn, nil
	}
}

// Session is the session its actions are asked of: logind over System,
// and WM, its compositor, when that is lys-wm.
type Session struct {
	System SystemBus
	WM     *wmclient.Client
}

// Run runs b: Lock has logind lock the session "auto" resolves to, whose
// Lock signal the lock screen answers; Suspend sleeps the way sleep
// names, as the idle policy's suspend does, and Reboot and PowerOff are
// logind's, each asked of logind interactively, so where polkit needs
// authentication the session's agent prompts and the action waits for
// the answer, as long as ctx allows; Logout is Logout.
func (s Session) Run(ctx context.Context, b config.PowerBuiltin, sleep config.SleepAction) error {
	if b == config.PowerBuiltinLogout {
		return s.Logout(ctx)
	}
	conn, err := s.System()
	if err != nil {
		return fmt.Errorf("%s: %w", b, err)
	}
	m := logind.NewManager(conn)
	switch b {
	case config.PowerBuiltinLock:
		err = m.LockSession(ctx, logind.AutoSession)
	case config.PowerBuiltinSuspend:
		err = m.PowerInteractively(ctx, sleep.PowerAction())
	case config.PowerBuiltinReboot:
		err = m.PowerInteractively(ctx, logind.Reboot)
	case config.PowerBuiltinPowerOff:
		err = m.PowerInteractively(ctx, logind.PowerOff)
	default:
		err = fmt.Errorf("unknown built-in %d", uint8(b))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", b, err)
	}
	return nil
}

// Logout ends the user's session: lys-wm's exit action while lys-wm
// runs, else logind's Terminate of the session "auto" resolves to.
func (s Session) Logout(ctx context.Context) error {
	if err := s.logout(ctx); err != nil {
		return fmt.Errorf("log out: %w", err)
	}
	return nil
}

func (s Session) logout(ctx context.Context) error {
	if s.WM.Found() {
		return s.WM.Dispatch(ctx, "exit")
	}
	conn, err := s.System()
	if err != nil {
		return err
	}
	session, err := logind.NewManager(conn).GetSession(ctx, logind.AutoSession)
	if err != nil {
		return err
	}
	return session.Terminate(ctx)
}
