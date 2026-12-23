// Package shellipc is dev.stubbe.lys.Shell1, the shell itself for another
// process: whether it has started, its lock screen, its inspector and its
// end. It also holds the application id that a session has one shell by.
package shellipc

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// AppID is the shell's application id: its windows and shortcuts carry it,
// and the shell that owns it on the bus is the only one of the session.
const AppID = "dev.stubbe.lys.shell"

// ShortcutLauncher is the id of the global shortcut the shell opens the
// launcher on, bound in lys-wm as `global AppID:ShortcutLauncher`.
const ShortcutLauncher = "launcher"

// Interface is the shell's own interface, and Started its property:
// whether the shell has finished starting.
const (
	Interface = "dev.stubbe.lys.Shell1"
	Started   = dbusx.Plain[bool]("Started")
)

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.ShellPath, Interface: Interface}

// Claim takes the application id on conn, or keeps it when conn holds it
// already. False means another shell holds it.
func Claim(conn *dbus.Conn) (bool, error) {
	reply, err := conn.RequestName(AppID, dbus.NameFlagDoNotQueue)
	if err != nil {
		return false, fmt.Errorf("request %s: %w", AppID, err)
	}
	return reply == dbus.RequestNameReplyPrimaryOwner || reply == dbus.RequestNameReplyAlreadyOwner, nil
}

// Shell is what Shell1 asks of the shell.
type Shell interface {
	// Lock returns once the session is locked, or with why it is not: a
	// dbusx.ErrRefused when locking is disabled or the compositor refused.
	Lock(ctx context.Context) error
	// Quit ends the shell.
	Quit()
	// Inspect opens the widget inspector.
	Inspect()
}

// Daemon is the dev.stubbe.lys.Shell1 object.
type Daemon struct {
	shell   Shell
	started *dbusx.Published[bool, bool]
}

// NewDaemon serves shell, which has not finished starting.
func NewDaemon(shell Shell) *Daemon {
	return &Daemon{shell: shell, started: dbusx.NewPublished(Started, false)}
}

// SetStarted records that the shell has finished starting.
func (d *Daemon) SetStarted() { d.started.Set(true) }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, d.served())
}

func (d *Daemon) served() dbusx.Interface {
	return dbusx.Interface{Name: Address.Interface, Methods: d, Published: []dbusx.PublishedProperty{d.started}}
}

// Lock locks the session and answers once it is locked.
func (d *Daemon) Lock() *dbus.Error {
	ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
	defer cancel()
	return dbusx.Refuse(d.shell.Lock(ctx))
}

// Quit ends the shell.
func (d *Daemon) Quit() *dbus.Error {
	d.shell.Quit()
	return nil
}

// Inspect opens the widget inspector.
func (d *Daemon) Inspect() *dbus.Error {
	d.shell.Inspect()
	return nil
}
