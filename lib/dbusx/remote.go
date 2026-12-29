package dbusx

import (
	"context"
	"fmt"
	"time"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Address is where one interface of a service is served.
type Address struct {
	Name      string
	Path      dbus.ObjectPath
	Interface string
	// Activatable is a service a call may start: the bus has an
	// activation file for Name. A call to any other finds it running or
	// is ErrNotRunning.
	Activatable bool
}

// Remote is one interface of a service as a client calls it.
type Remote struct {
	conn    *dbus.Conn
	obj     dbus.BusObject
	address Address
}

// NewRemote addresses the interface over conn, which stays the
// caller's. Nothing is sent until the first call. Without a bus, a nil
// conn, everything asked of it is ErrNotRunning.
func NewRemote(conn *dbus.Conn, address Address) Remote {
	obj := conn.Object(address.Name, address.Path)
	if conn == nil {
		obj = busless{obj}
	}
	return Remote{conn: conn, obj: obj, address: address}
}

// busless is an object of a process that reaches no bus.
type busless struct{ dbus.BusObject }

func errNoBus() error { return ErrNotRunning.Errorf("there is no bus to reach it on") }

func (busless) CallWithContext(context.Context, string, dbus.Flags, ...any) *dbus.Call {
	return &dbus.Call{Err: errNoBus()}
}

// AnswerTimeout is how long a method of an interface may take to do what
// it was called for: the D-Bus default for a caller to wait.
const AnswerTimeout = 25 * time.Second

// Answering is what a method of an interface works under: it ends once
// AnswerTimeout has passed.
func Answering() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), AnswerTimeout)
}

// Answer is what a method of an interface returns that answers with what do
// gives: it works under Answering, and what fails is refused.
func Answer[T any](do func(context.Context) (T, error)) (T, *dbus.Error) {
	ctx, cancel := Answering()
	defer cancel()
	out, err := do(ctx)
	return out, Refuse(err)
}

// Obey is Answer for a method that answers with nothing.
func Obey(do func(context.Context) error) *dbus.Error {
	ctx, cancel := Answering()
	defer cancel()
	return Refuse(do(ctx))
}

// Call calls method and stores what it returned in out, one pointer for
// each value; a nil out drops them. The error satisfies errors.Is with
// the NamedError the service failed with, with ErrNotRunning when there
// is no service, and with ErrUnavailable when the service does not serve
// the interface. It reads as the service worded it: what was being
// attempted is the caller's to say.
func (r Remote) Call(ctx context.Context, method string, out []any, args ...any) error {
	return r.call(ctx, 0, method, out, args)
}

// CallInteractively is Call where the service may have polkit ask the user
// for a password: the call waits for the answer as long as ctx allows. Any
// other call says that the user is not to be asked, and is refused where
// that would be needed.
func (r Remote) CallInteractively(ctx context.Context, method string, out []any, args ...any) error {
	return r.call(ctx, dbus.FlagAllowInteractiveAuthorization, method, out, args)
}

// Tell calls method without waiting for it to be done: the error is only
// that the call was not sent.
func (r Remote) Tell(ctx context.Context, method string, args ...any) error {
	return r.call(ctx, dbus.FlagNoReplyExpected, method, nil, args)
}

func (r Remote) call(ctx context.Context, flags dbus.Flags, method string, out, args []any) error {
	if !r.address.Activatable {
		flags |= dbus.FlagNoAutoStart
	}
	call := r.obj.CallWithContext(ctx, r.address.Interface+"."+method, flags, args...)
	if call.Err != nil {
		return received(call.Err)
	}
	if out == nil {
		if err := dbus.CloseFDs(call.Body); err != nil {
			return r.unstored(method, err)
		}
		return nil
	}
	if err := call.Store(out...); err != nil {
		return r.unstored(method, err)
	}
	return nil
}

// Ask calls method, which returns one value.
func Ask[T any](ctx context.Context, r Remote, method string, args ...any) (T, error) {
	var out, none T
	if err := r.Call(ctx, method, []any{&out}, args...); err != nil {
		return none, err
	}
	return out, nil
}

func (r Remote) unstored(method string, err error) error {
	return fmt.Errorf("the reply of %s.%s: %w", r.address.Interface, method, err)
}
