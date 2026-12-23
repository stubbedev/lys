// Package sessionctl ends, suspends and signals the user's session: suspend,
// reboot, power off and the lock signal through logind, and log out through
// lys-wm while it runs, else logind.
package sessionctl

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/logind"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
)

// ErrNoSystemBus is an action that needs logind asked of a process with
// no system bus.
var ErrNoSystemBus = errors.New("no system bus to reach logind on")

// SystemBus hands the connection logind is reached over, asked only
// when the action needs logind.
type SystemBus func(context.Context) (*dbus.Conn, error)

// On is the SystemBus of an open connection; nil is ErrNoSystemBus.
func On(conn *dbus.Conn) SystemBus {
	return func(context.Context) (*dbus.Conn, error) {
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

// SignalLock has logind send the session "auto" resolves to its Lock
// signal, which the shell's lock screen or another locker answers. It says
// nothing of whether one does: shellipc.Client.Lock locks and says so.
func (s Session) SignalLock(ctx context.Context) error {
	return s.logind(ctx, "lock", func(m logind.Manager) error { return m.LockSession(ctx, logind.AutoSession) })
}

// Suspend puts the system to sleep the way how, one of
// logind.SleepActions, names. As with Reboot and PowerOff the session's
// polkit agent prompts where polkit needs authentication, and the action
// waits for the answer as long as ctx allows.
func (s Session) Suspend(ctx context.Context, how logind.PowerAction) error {
	return s.power(ctx, logind.Suspend.String(), how)
}

// Reboot restarts the machine.
func (s Session) Reboot(ctx context.Context) error {
	return s.power(ctx, logind.Reboot.String(), logind.Reboot)
}

// PowerOff turns the machine off.
func (s Session) PowerOff(ctx context.Context) error {
	return s.power(ctx, logind.PowerOff.String(), logind.PowerOff)
}

func (s Session) power(ctx context.Context, what string, action logind.PowerAction) error {
	return s.logind(ctx, what, func(m logind.Manager) error { return m.PowerInteractively(ctx, action) })
}

func (s Session) logind(ctx context.Context, what string, ask func(logind.Manager) error) error {
	conn, err := s.System(ctx)
	if err == nil {
		err = ask(logind.NewManager(conn))
	}
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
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
	conn, err := s.System(ctx)
	if err != nil {
		return err
	}
	session, err := logind.NewManager(conn).GetSession(ctx, logind.AutoSession)
	if err != nil {
		return err
	}
	return session.Terminate(ctx)
}
