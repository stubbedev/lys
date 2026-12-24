// Package dial reaches the services lysctl's operations run on: over a bus,
// which is connected to when the first operation needs it and by nothing
// else, and lys-wm over its own socket.
package dial

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const busTimeout = 5 * time.Second

// Connections is the buses a process has reached so far.
type Connections struct {
	session bus
	system  bus
}

// New is no connection yet.
func New() *Connections {
	return &Connections{session: bus{dial: dbusx.DialSession}, system: bus{dial: dbusx.DialSystem}}
}

// On is the buses that a process is connected to already, nil for one that it
// is not connected to. No operation connects to another one, and Close leaves
// them open.
func On(session, system *dbus.Conn) *Connections {
	return &Connections{session: bus{conn: session, given: true}, system: bus{conn: system, given: true}}
}

// Close closes what was connected.
func (c *Connections) Close() error { return errors.Join(c.session.close(), c.system.close()) }

// SessionBus is the session bus, for a client that is no operation.
func (c *Connections) SessionBus(ctx context.Context) (*dbus.Conn, error) {
	return running(&c.session, ctx)
}

// SystemBus is the system bus, for a client that needs it only at times.
func (c *Connections) SystemBus(ctx context.Context) (*dbus.Conn, error) {
	return running(&c.system, ctx)
}

func running(b *bus, ctx context.Context) (*dbus.Conn, error) {
	conn, err := b.connect(ctx)
	if err != nil {
		return nil, &op.Error{Kind: op.NotRunning, Err: err}
	}
	return conn, nil
}

// Identity is how errors call a service: its name, and the program that
// runs it.
type Identity struct {
	Name     locale.Text
	Provider string
}

// Session is a service on the session bus, spoken to through what client
// makes of the connection.
func Session[S any](c *Connections, who Identity, client func(*dbus.Conn) S) op.Service[S] {
	return service(&c.session, who, client)
}

// System is a service on the system bus.
func System[S any](c *Connections, who Identity, client func(*dbus.Conn) S) op.Service[S] {
	return service(&c.system, who, client)
}

func service[S any](b *bus, who Identity, client func(*dbus.Conn) S) op.Service[S] {
	return op.Service[S]{
		Name: who.Name, Provider: who.Provider, Kind: kindOf,
		Dial: func(ctx context.Context) (S, error) {
			conn, err := b.connect(ctx)
			if err != nil {
				var none S
				return none, err
			}
			return client(conn), nil
		},
	}
}

type bus struct {
	dial func(context.Context, time.Duration) (*dbus.Conn, error)

	mu   sync.Mutex
	conn *dbus.Conn
	// given says that conn is not the bus's own.
	given bool
}

var errNotConnected = locale.Fail("ctl-error-not-connected")

func (b *bus) connect(ctx context.Context) (*dbus.Conn, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn != nil && b.conn.Connected() {
		return b.conn, nil
	}
	if b.given {
		return nil, errNotConnected
	}
	conn, err := b.dial(ctx, busTimeout)
	if err != nil {
		return nil, err
	}
	b.conn = conn
	return conn, nil
}

func (b *bus) close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn == nil || b.given {
		return nil
	}
	return b.conn.Close()
}

// meaning is what the errors that is recognises mean.
type meaning struct {
	is   func(error) bool
	kind op.Kind
}

// busErrors is what the errors of a call over a bus mean; any other means
// that the operation failed.
var busErrors = [...]meaning{
	{dbusx.Gone, op.NotRunning},
	{refused, op.Refused},
	{malformed, op.Misused},
}

// KindOf is what an error of a service means that uses a bus and lys-wm.
func KindOf(err error) op.Kind {
	if kind := compositorKindOf(err); kind != op.Failed {
		return kind
	}
	return kindOf(err)
}

func kindOf(err error) op.Kind { return kindAmong(busErrors[:], err) }

func kindAmong(meanings []meaning, err error) op.Kind {
	for _, m := range meanings {
		if m.is(err) {
			return m.kind
		}
	}
	return op.Failed
}

// refused is what a lys service says no with, and what the bus and polkit
// say it with, whose names no lys package owns.
func refused(err error) bool {
	if errors.Is(err, dbusx.ErrRefused) || errors.Is(err, dbusx.ErrCancelled) {
		return true
	}
	reply, ok := errors.AsType[dbus.Error](err)
	return ok && (strings.HasSuffix(reply.Name, ".AccessDenied") || strings.HasSuffix(reply.Name, ".NotAuthorized") || strings.HasSuffix(reply.Name, ".Cancelled"))
}

func malformed(err error) bool { return errors.Is(err, dbusx.ErrInvalidArgs) }
