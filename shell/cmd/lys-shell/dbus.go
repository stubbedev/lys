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
	label  string // the service name in "... service not running"
	conn   *dbus.Conn
	remote dbusx.Remote
}

// daemon is one of the shell's daemons: the name the CLI's errors call it
// by, and where it answers.
type daemon struct {
	label   string
	address dbusx.Address
}

// connectDaemon connects to the session bus and makes the proxy.
func connectDaemon(d daemon) (*daemonProxy, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, cliMessage("Failed to connect to D-Bus session bus: " + err.Error())
	}
	return d.over(conn), nil
}

// over is the proxy of d over conn.
func (d daemon) over(conn *dbus.Conn) *daemonProxy {
	return &daemonProxy{label: d.label, conn: conn, remote: dbusx.NewRemote(conn, d.address)}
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

// service is what the CLI's errors call a part of the shell.
type service string

const (
	shellService service = "Shell"
	focusService service = "Focus"
)

// run runs do, what op names in the error text, on a connection to the
// session bus for at most timeout.
func (s service) run(op string, timeout time.Duration, do func(context.Context, *dbus.Conn) error) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return cliMessage("D-Bus session unavailable: " + err.Error())
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := do(ctx, conn); err != nil {
		return dbuscli.FormatError(string(s), op, err)
	}
	return nil
}

// failed is err as the CLI tells it; op names the operation in the error
// text ("Failed to <op>: ...").
func (p *daemonProxy) failed(op string, err error) error {
	return dbuscli.FormatError(p.label, op, err)
}

// do is call, a client's method, its error told as failed's.
func (p *daemonProxy) do(op string, call func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	if err := call(ctx); err != nil {
		return p.failed(op, err)
	}
	return nil
}

// call invokes a method, storing the reply into out, as do does.
func (p *daemonProxy) call(op, method string, out []any, args ...any) error {
	return p.do(op, func(ctx context.Context) error { return p.remote.Call(ctx, method, out, args...) })
}

// ask is what call, a client's method, returns, as do does it.
func ask[T any](p *daemonProxy, op string, call func(context.Context) (T, error)) (answer T, err error) {
	err = p.do(op, func(ctx context.Context) (err error) {
		answer, err = call(ctx)
		return err
	})
	return answer, err
}

// prop reads a property into out.
func (p *daemonProxy) prop(op, name string, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), callTimeout)
	defer cancel()
	value, err := dbusx.Read(ctx, p.remote, dbusx.Plain[dbus.Variant](name))
	if err == nil {
		err = value.Store(out)
	}
	if err != nil {
		return dbuscli.FormatPropertyError(p.label, op, err)
	}
	return nil
}
