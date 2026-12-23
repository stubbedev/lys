package dbusx

import (
	"context"
	"fmt"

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
// caller's. Nothing is sent until the first call.
func NewRemote(conn *dbus.Conn, address Address) Remote {
	return Remote{conn: conn, obj: conn.Object(address.Name, address.Path), address: address}
}

// Call calls method and stores what it returned in out, one pointer for
// each value; a nil out drops them. The error satisfies errors.Is with
// the NamedError the service failed with, with ErrNotRunning when there
// is no service, and with ErrUnavailable when the service does not serve
// the interface. It reads as the service worded it: what was being
// attempted is the caller's to say.
func (r Remote) Call(ctx context.Context, method string, out []any, args ...any) error {
	var flags dbus.Flags
	if !r.address.Activatable {
		flags = dbus.FlagNoAutoStart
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
