package main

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
	portalName    = "org.freedesktop.portal.Desktop"
	portalPath    = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	openURIMethod = "org.freedesktop.portal.OpenURI.OpenURI"
	requestIface  = "org.freedesktop.portal.Request"
	requestPrefix = "/org/freedesktop/portal/desktop/request/"
	requestHandle = "lys_xdg_open"

	busTimeout = 30 * time.Second
)

// errNoPortal is a session with no OpenURI portal to ask: no session
// bus, or nothing on it that serves OpenURI.
var errNoPortal = errors.New("no OpenURI portal answers on the session bus")

var portalAbsentErrors = []string{
	"org.freedesktop.DBus.Error.ServiceUnknown",
	"org.freedesktop.DBus.Error.NameHasNoOwner",
	"org.freedesktop.DBus.Error.UnknownInterface",
	"org.freedesktop.DBus.Error.UnknownObject",
	"org.freedesktop.DBus.Error.UnknownMethod",
}

// response is what a portal Request's Response carries.
type response struct {
	Code    uint32                  `dbus:"response"`
	Results map[string]dbus.Variant `dbus:"results"`
}

var responded = dbusx.NewSignal[response](requestIface, "Response")

// responseError is the verdict a Response's code gives.
func responseError(code uint32) error {
	switch code {
	case 0:
		return nil
	case 1:
		return errors.New("the portal's chooser was cancelled")
	default:
		return fmt.Errorf("the portal ended the request (response %d)", code)
	}
}

// portalOpen asks the OpenURI portal on the session bus to open uri and
// waits for its verdict: the user's pick in its chooser, or the end of
// the portal or of the connection.
func portalOpen(ctx context.Context, uri string) error {
	conn, err := dbusx.DialSession(ctx, busTimeout)
	if err != nil {
		return fmt.Errorf("%w: %w", errNoPortal, err)
	}
	defer func() { _ = conn.Close() }()
	return ask(ctx, conn, uri)
}

// requestPath is where the portal puts the Request for the handle token
// on conn, so its Response is watched for before the call that makes it.
func requestPath(conn *dbus.Conn, token string) dbus.ObjectPath {
	return dbus.ObjectPath(requestPrefix + strings.NewReplacer(":", "", ".", "_").Replace(conn.Names()[0]) + "/" + token)
}

// ask calls OpenURI on conn and waits for the Response of its request.
func ask(ctx context.Context, conn *dbus.Conn, uri string) error {
	verdict := make(chan error, 1)
	settle := func(err error) {
		select {
		case verdict <- err:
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
		w, err := dbusx.WatchSignals(ctx, conn, dbusx.FromOwner(portalName),
			func(err error) { settle(fmt.Errorf("read the portal's response: %w", err)) },
			dbusx.On(responded, at, func(r response, _ dbus.Sequence) error {
				settle(responseError(r.Code))
				return dbus.CloseFDs([]any{r.Results})
			}),
			dbusx.OnOwnerChange(portalName, func(_, owner string, _ dbus.Sequence) error {
				if owner == "" {
					settle(errors.New("the portal left the bus before it answered"))
				}
				return nil
			}))
		if err != nil {
			return fmt.Errorf("watch the portal's response at %s: %w", at, err)
		}
		watches = append(watches, w)
		return nil
	}
	predicted := requestPath(conn, requestHandle)
	if err := watch(predicted); err != nil {
		return err
	}
	calling, cancel := context.WithTimeout(ctx, busTimeout)
	defer cancel()
	var handle dbus.ObjectPath
	opts := map[string]dbus.Variant{"handle_token": dbus.MakeVariant(requestHandle)}
	if err := conn.Object(portalName, portalPath).CallWithContext(calling, openURIMethod, 0, "", uri, opts).Store(&handle); err != nil {
		if derr, ok := errors.AsType[dbus.Error](err); ok && slices.Contains(portalAbsentErrors, derr.Name) {
			return fmt.Errorf("%w: %w", errNoPortal, err)
		}
		return fmt.Errorf("ask the portal to open %s: %w", uri, err)
	}
	if handle != predicted {
		if err := watch(handle); err != nil {
			return err
		}
	}
	select {
	case err := <-verdict:
		return err
	case <-watches[0].Done():
		return errors.New("the session bus connection closed before the portal answered")
	case <-ctx.Done():
		return ctx.Err()
	}
}
