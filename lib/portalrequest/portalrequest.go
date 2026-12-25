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

	// OpenURI is the method that has the user's app open a URI.
	OpenURI = "org.freedesktop.portal.OpenURI.OpenURI"
	// NameNotFound is the error of a portal, or of the permission store
	// behind it, that holds nothing under the key it was asked for.
	NameNotFound = "org.freedesktop.portal.Error.NotFound"

	// Handles is what the path of every Request handle begins with, before
	// the sender's name and the handle's token.
	Handles = "/org/freedesktop/portal/desktop/request/"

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
	dbusx.NameServiceUnknown,
	dbusx.NameHasNoOwner,
	dbusx.NameUnknownInterface,
	dbusx.NameUnknownObject,
	dbusx.NameUnknownMethod,
}

// CallError is err, which a call of method on the portal failed with,
// wrapping ErrUnavailable too when it says nothing serves method.
func CallError(method string, err error) error {
	if derr, ok := errors.AsType[dbus.Error](err); ok && slices.Contains(absent, derr.Name) {
		return fmt.Errorf("portal %s: %w: %w", method, ErrUnavailable, err)
	}
	return fmt.Errorf("portal %s: %w", method, err)
}

// The codes of a Response.
const (
	ResponseSuccess   uint32 = 0
	ResponseCancelled uint32 = 1
	ResponseOther     uint32 = 2
)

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
	case ResponseSuccess:
		return nil
	case ResponseCancelled:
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
	return HandleOf(conn.Names()[0], token)
}

// HandleOf is where the portal puts the Request that sender, a unique
// name, makes with the handle token.
func HandleOf(sender, token string) dbus.ObjectPath {
	return dbus.ObjectPath(Handles + HandleSender(sender) + "/" + token)
}

// HandleSender is sender, a unique name, as a handle spells it: without
// its colon, its dots underscores.
func HandleSender(sender string) string {
	return strings.NewReplacer(":", "", ".", "_").Replace(sender)
}

// Call calls method on the portal over conn with args and then opts,
// the handle_token option set to token, and waits for the Response of
// the Request it makes, which it returns with that Request's handle,
// for calls whose effect lasts until the handle is closed. The call
// itself has CallTimeout; it and the wait end with ctx, and a call given
// up closes its Request, which takes down the dialog it shows. The wait
// ends too with conn (ErrClosed), or
// with the portal leaving the bus (ErrLeft). No method here takes a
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
	giveUp := func(handle dbus.ObjectPath, why error) error {
		if conn.Context().Err() != nil {
			return fmt.Errorf("portal %s: %w", method, ErrClosed)
		}
		if err := conn.Object(Name, handle).Call(Interface+".Close", dbus.FlagNoReplyExpected).Err; err != nil {
			return errors.Join(why, fmt.Errorf("portal %s: close its request at %s: %w", method, handle, err))
		}
		return why
	}
	opts["handle_token"] = dbus.MakeVariant(token)
	calling, stopCall := context.WithTimeout(ctx, CallTimeout)
	defer stopCall()
	var handle dbus.ObjectPath
	if err := conn.Object(Name, Path).CallWithContext(calling, method, 0, append(slices.Clone(args), opts)...).Store(&handle); err != nil {
		if conn.Context().Err() != nil {
			return Response{}, "", fmt.Errorf("portal %s: %w", method, ErrClosed)
		}
		if calling.Err() != nil {
			return Response{}, "", giveUp(predicted, CallError(method, err))
		}
		return Response{}, "", CallError(method, err)
	}
	if handle != predicted {
		if err := watch(handle); err != nil {
			return Response{}, "", giveUp(handle, err)
		}
	}
	select {
	case r := <-verdict:
		return r, handle, nil
	case err := <-failed:
		return Response{}, "", err
	case <-ctx.Done():
		return Response{}, "", giveUp(handle, fmt.Errorf("portal %s: waiting for its response: %w", method, ctx.Err()))
	}
}
