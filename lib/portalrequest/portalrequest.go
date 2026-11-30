// Package portalrequest is the client side of xdg-desktop-portal's
// Request/Response handshake: a method on the portal's object that
// answers with a Request handle at once and with its verdict, the
// Response signal on that handle, once the user or the portal decided.
package portalrequest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	// Name is the bus name xdg-desktop-portal serves its interfaces on.
	Name = "org.freedesktop.portal.Desktop"
	// Path is the object xdg-desktop-portal serves its interfaces at.
	Path = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	// Interface is the interface of a Request handle.
	Interface = "org.freedesktop.portal.Request"

	handlePrefix = "/org/freedesktop/portal/desktop/request/"

	// CallTimeout bounds the method call that makes a request, apart
	// from the wait for its Response.
	CallTimeout = 30 * time.Second
)

var (
	// ErrUnavailable is a session bus with no xdg-desktop-portal on it,
	// or one with no backend for the interface asked for.
	ErrUnavailable = errors.New("no xdg-desktop-portal provides this interface")
	// ErrClosed is the connection closing before the portal answered.
	ErrClosed = errors.New("the session bus connection closed before the portal answered")
	// ErrLeft is the portal leaving the bus before it answered.
	ErrLeft = errors.New("the portal left the bus before it answered")
	// ErrCancelled is a Response saying the user cancelled the request.
	ErrCancelled = errors.New("the user cancelled the portal's request")
)

// absent are the bus errors a call gets when nothing on the bus serves
// the method asked for.
var absent = []string{
	"org.freedesktop.DBus.Error.ServiceUnknown",
	"org.freedesktop.DBus.Error.NameHasNoOwner",
	"org.freedesktop.DBus.Error.UnknownInterface",
	"org.freedesktop.DBus.Error.UnknownObject",
	"org.freedesktop.DBus.Error.UnknownMethod",
}

// CallError is err, which a call of method on the portal failed with,
// wrapping ErrUnavailable too when it says nothing serves method.
func CallError(method string, err error) error {
	if derr, ok := errors.AsType[dbus.Error](err); ok && slices.Contains(absent, derr.Name) {
		return fmt.Errorf("portal %s: %w: %w", method, ErrUnavailable, err)
	}
	return fmt.Errorf("portal %s: %w", method, err)
}

// Response is what a Request's Response signal carries: the verdict's
// code and the method's results.
type Response struct {
	Code    uint32                  `dbus:"response"`
	Results map[string]dbus.Variant `dbus:"results"`
}

// Err is the verdict r's code gives: nil for success, ErrCancelled for
// the user cancelling, and an error naming the code for the portal
// ending the request otherwise.
func (r Response) Err() error {
	switch r.Code {
	case 0:
		return nil
	case 1:
		return ErrCancelled
	default:
		return fmt.Errorf("the portal ended the request (response %d)", r.Code)
	}
}

var responded = dbusx.NewSignal[Response](Interface, "Response")

// HandlePath is where the portal puts the Request for the handle token
// on conn, the spec's path, so its Response is watched for before the
// call that makes it.
func HandlePath(conn *dbus.Conn, token string) dbus.ObjectPath {
	return dbus.ObjectPath(handlePrefix + strings.NewReplacer(":", "", ".", "_").Replace(conn.Names()[0]) + "/" + token)
}

// Call calls method on the portal over conn with args and then opts,
// the handle_token option set to token, and waits for the Response of
// the Request it makes, which it returns with that Request's handle,
// for calls whose effect lasts until the handle is closed. The call
// itself has CallTimeout; the wait ends with ctx, with conn (ErrClosed),
// or with the portal leaving the bus (ErrLeft). No method here takes a
// descriptor, so those the results carry are closed.
func Call(ctx context.Context, conn *dbus.Conn, method, token string, opts map[string]dbus.Variant, args ...any) (Response, dbus.ObjectPath, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(conn.Context(), cancel)
	defer stop()
	verdict := make(chan Response, 1)
	failed := make(chan error, 1)
	fail := func(err error) {
		select {
		case failed <- err:
		default:
		}
	}
	var watches []*dbusx.Watch
	defer func() {
		for _, w := range watches {
			_ = w.Stop()
		}
	}()
	watch := func(at dbus.ObjectPath) error {
		w, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner(Name),
			func(err error) { fail(fmt.Errorf("portal %s: read its response: %w", method, err)) },
			dbusx.On(responded, at, func(r Response, _ dbus.Sequence) error {
				select {
				case verdict <- r:
				default:
				}
				return dbus.CloseFDs([]any{r.Results})
			}),
			dbusx.OnOwnerChange(Name, func(_, owner string, _ dbus.Sequence) error {
				if owner == "" {
					fail(fmt.Errorf("portal %s: %w", method, ErrLeft))
				}
				return nil
			}))
		if err != nil {
			if conn.Context().Err() != nil {
				return fmt.Errorf("portal %s: %w", method, ErrClosed)
			}
			return fmt.Errorf("portal %s: watch its response at %s: %w", method, at, err)
		}
		watches = append(watches, w)
		return nil
	}
	predicted := HandlePath(conn, token)
	if err := watch(predicted); err != nil {
		return Response{}, "", err
	}
	opts["handle_token"] = dbus.MakeVariant(token)
	calling, stopCall := context.WithTimeout(ctx, CallTimeout)
	defer stopCall()
	var handle dbus.ObjectPath
	if err := conn.Object(Name, Path).CallWithContext(calling, method, 0, append(slices.Clone(args), opts)...).Store(&handle); err != nil {
		if conn.Context().Err() != nil {
			return Response{}, "", fmt.Errorf("portal %s: %w", method, ErrClosed)
		}
		return Response{}, "", CallError(method, err)
	}
	if handle != predicted {
		if err := watch(handle); err != nil {
			return Response{}, "", err
		}
	}
	select {
	case r := <-verdict:
		return r, handle, nil
	case err := <-failed:
		return Response{}, "", err
	case <-ctx.Done():
		if conn.Context().Err() != nil {
			return Response{}, "", fmt.Errorf("portal %s: %w", method, ErrClosed)
		}
		return Response{}, "", fmt.Errorf("portal %s: waiting for its response: %w", method, ctx.Err())
	}
}
