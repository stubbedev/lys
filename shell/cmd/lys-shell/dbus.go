package main

import (
	"context"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"

	"github.com/stubbedev/lys/shell/internal/cli"
	"github.com/stubbedev/lys/shell/internal/dbuscli"
)

// cliMessage is a user-facing CLI error, printed as "Error: <text>".
type cliMessage = dbuscli.Message

// callTimeout bounds one D-Bus round trip: dbus-daemon's own reply
// timeout.
const callTimeout = 25 * time.Second

// daemonProxy is one of the shell's session-bus daemons as the CLI
// sees it: a proxy plus the CLI's error mapping.
type daemonProxy struct {
	label string // the service name in "... service not running"
	iface string
	conn  *dbus.Conn
	obj   dbus.BusObject
}

// daemon is where one of the shell's daemons answers: the name the CLI's
// errors call it by, its bus name, object path and interface.
type daemon struct {
	label string
	name  string
	path  dbus.ObjectPath
	iface string
}

// connectDaemon connects to the session bus and makes the proxy.
func connectDaemon(d daemon) (*daemonProxy, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, cliMessage("Failed to connect to D-Bus session bus: " + err.Error())
	}
	return &daemonProxy{label: d.label, iface: d.iface, conn: conn, obj: conn.Object(d.name, d.path)}, nil
}

func (p *daemonProxy) Close() { _ = p.conn.Close() }

// withDaemon connects to one daemon around a handler.
func withDaemon(d daemon, run func(*cli.Matches, *daemonProxy) error) func(*cli.Matches) error {
	return func(m *cli.Matches) error {
		p, err := connectDaemon(d)
		if err != nil {
			return err
		}
		defer p.Close()
		return run(m, p)
	}
}

// call invokes a method, storing the reply into out; op names the
// operation in the error text ("Failed to <op>: ...").
func (p *daemonProxy) call(op, method string, out []any, args ...any) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	c := p.obj.CallWithContext(ctx, p.iface+"."+method, 0, args...)
	err := c.Err
	if err == nil && len(out) > 0 {
		err = c.Store(out...)
	}
	if err != nil {
		return dbuscli.FormatError(p.label, op, err)
	}
	return nil
}

// prop reads a property into out.
func (p *daemonProxy) prop(op, name string, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	err := p.obj.CallWithContext(ctx, dbusx.PropertiesInterface+".Get", 0, p.iface, name).Store(out)
	if err != nil {
		return dbuscli.FormatPropertyError(p.label, op, err)
	}
	return nil
}
