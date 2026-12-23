package portal

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// RequestIface is the object the frontend passes the handle of into
// every interactive method, so the app can abort it.
const RequestIface = "org.freedesktop.impl.portal.Request"

// request is an org.freedesktop.impl.portal.Request exported at a
// method's handle for the length of the call. Close() from the app
// closes Cancelled, unless outlives says the interaction is to go on.
type request struct {
	once      sync.Once
	cancelled chan struct{}
	unexport  func()
	outlives  func() bool
}

// mountRequest exports a Request at handle; end removes it again.
// outlives, when set, is asked on Close whether the interaction goes on.
func mountRequest(conn *dbus.Conn, handle dbus.ObjectPath, outlives func() bool) (*request, error) {
	r := &request{cancelled: make(chan struct{}), outlives: outlives}
	unexport, err := dbusx.Export(conn, handle, dbusx.Interface{Name: RequestIface, Methods: requestObject{r}})
	if err != nil {
		return nil, err
	}
	r.unexport = unexport
	return r, nil
}

// Cancelled is closed once the app calls Close().
func (r *request) Cancelled() <-chan struct{} { return r.cancelled }

func (r *request) cancel() { r.once.Do(func() { close(r.cancelled) }) }

// end unexports the Request: it never outlives its method call.
func (r *request) end() { r.unexport() }

// requestObject carries the Request's D-Bus methods.
type requestObject struct{ r *request }

// Close aborts the interaction the request belongs to.
func (o requestObject) Close() *dbus.Error {
	if o.r.outlives != nil && o.r.outlives() {
		return nil
	}
	o.r.cancel()
	return nil
}

// requestSender is the unique bus name of the app a frontend request
// handle (/org/freedesktop/portal/desktop/request/SENDER/TOKEN) belongs
// to: SENDER is the name without its colon, its dots underscores.
func requestSender(handle dbus.ObjectPath) (string, bool) {
	rest, ok := strings.CutPrefix(string(handle), "/org/freedesktop/portal/desktop/request/")
	if !ok {
		return "", false
	}
	sender, token, ok := strings.Cut(rest, "/")
	if !ok || sender == "" || token == "" || strings.Contains(token, "/") || strings.Trim(sender, "0123456789_") != "" {
		return "", false
	}
	return ":" + strings.ReplaceAll(sender, "_", "."), true
}

// outlivesItsCaller has a request's Close leave its interaction going
// once the app it belongs to has left the bus: the frontend closes the
// requests of a caller that disconnects, and a caller that asks for a
// file to be opened and quits (xdg-open hands its request to gdbus,
// which exits as soon as the frontend answers with the handle) still
// wants it opened. An app that closes its request while connected
// still closes it.
func outlivesItsCaller(conn *dbus.Conn, handle dbus.ObjectPath) func() bool {
	return func() bool {
		sender, ok := requestSender(handle)
		if !ok {
			return false
		}
		ctx, cancel := context.WithTimeout(context.Background(), shellCallTimeout)
		defer cancel()
		var connected bool
		if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, sender).Store(&connected); err != nil {
			warnf("closing %s: is %s still on the bus: %v", handle, sender, err)
			return false
		}
		return !connected
	}
}

// call is one method call's Request at its handle. ctx ends when the
// app closes the request, and the shell is then asked to take down the
// dialog the call shows once the call reached it; the call's Request
// lives until end.
type call struct {
	conn   *dbus.Conn
	ctx    context.Context
	caller portaldialogs.Caller
	req    *request
	cancel context.CancelFunc
	done   chan struct{}
	// watching ends once the Close watcher returned, its dismissal
	// (if any) sent.
	watching sync.WaitGroup
	// reached is set once a shell the call shows a dialog through runs,
	// so there may be a dialog to dismiss.
	reached atomic.Bool
	// missing is why the shell did not appear: every later shell
	// call fails at once, and the reply is other.
	missing    error
	shellBound time.Duration
}

// requestAt is the app's request a call answers: its Request object's
// handle, the app, and the window its dialog is parented to.
type requestAt struct {
	handle       dbus.ObjectPath
	appID        string
	parentWindow string
}

// requestLife is what ends a call's Request besides the app: ended
// closing (the end of the session the call runs on), and outlives,
// whether the interaction goes on once its app left the bus; either may
// be nil.
type requestLife struct {
	ended    <-chan struct{}
	outlives func() bool
}

// begin mounts the Request for one call to the app's request at. dismiss,
// when set, is the shell service's Dismiss: it takes the call's dialog
// down should the app close the request mid-dialog, or life end it.
func (r requests) begin(at requestAt, life requestLife, dismiss func(ctx context.Context, handle string) error) (*call, error) {
	conn := r.conn
	handle := at.handle
	req, err := mountRequest(conn, handle, life.outlives)
	if err != nil {
		return nil, fmt.Errorf("mount the request at %s: %w", handle, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &call{
		conn: conn, ctx: ctx, caller: portaldialogs.Caller{Handle: string(handle), AppID: at.appID, ParentWindow: at.parentWindow, Modal: true},
		req: req, cancel: cancel, done: make(chan struct{}), shellBound: r.shellBound,
	}
	c.watching.Go(func() {
		select {
		case <-life.ended:
			req.cancel()
		case <-req.Cancelled():
		case <-c.done:
			return
		}
		cancel()
		if dismiss == nil || !c.reached.Load() {
			return
		}
		dctx, dcancel := context.WithTimeout(context.Background(), shellCallTimeout)
		defer dcancel()
		if err := dismiss(dctx, string(handle)); err != nil {
			warnf("dismissing the dialog for %s: %v", handle, err)
		}
	})
	return c, nil
}

// modal takes the app's modal option onto the caller; absent, the
// dialog stays modal.
func (c *call) modal(options Vardict) {
	if modal, ok := optBool(options, "modal"); ok {
		c.caller.Modal = modal
	}
}

// shellAppearBound bounds the wait for the shell a call shows its dialog
// through: the shell's RestartSec after a crash and its
// start fit well within it.
const shellAppearBound = 10 * time.Second

type requests struct {
	conn       *dbus.Conn
	shellBound time.Duration
}

// onShell is the context to call the shell with. A shell that is not on
// the bus (restarting, or not started) is waited for, and activated where
// the bus can, for up to the call's shellBound; one that does not appear,
// or the app closing the request meanwhile, is a cancelled context, which
// fails the call without sending it.
func (c *call) onShell() context.Context {
	if c.missing == nil {
		err := c.awaitShell()
		if err == nil {
			c.reached.Store(true)
			return c.ctx
		}
		if !c.closed() {
			warnf("%v", err)
		}
		c.missing = err
	}
	ctx, cancel := context.WithCancelCause(c.ctx)
	cancel(c.missing)
	return ctx
}

// awaitShell returns once the shell is on the bus, or with why it is not.
func (c *call) awaitShell() error {
	if _, err := dbusx.NameOwner(c.ctx, c.conn, shellbus.Name); err == nil {
		return nil
	}
	appeared := make(chan struct{}, 1)
	stop, err := dbusx.WatchOwner(c.ctx, c.conn, shellbus.Name, func(dbus.Sequence) {
		select {
		case appeared <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return fmt.Errorf("wait for %s: %w", shellbus.Name, err)
	}
	defer func() {
		if err := stop(); err != nil {
			warnf("%v", err)
		}
	}()
	if _, err := dbusx.NameOwner(c.ctx, c.conn, shellbus.Name); err == nil {
		return nil
	}
	activated := c.conn.BusObject().GoWithContext(c.ctx, "org.freedesktop.DBus.StartServiceByName", 0, nil, shellbus.Name, uint32(0)).Done
	bound := time.NewTimer(c.shellBound)
	defer bound.Stop()
	for {
		select {
		case <-appeared:
			return nil
		case call := <-activated:
			activated = nil
			if err := call.Err; err != nil && !isServiceUnknown(err) {
				warnf("activating %s: %v", shellbus.Name, err)
			}
		case <-c.ctx.Done():
			return fmt.Errorf("wait for %s: %w", shellbus.Name, c.ctx.Err())
		case <-bound.C:
			return fmt.Errorf("the shell does not own %s after %v", shellbus.Name, c.shellBound)
		}
	}
}

// isServiceUnknown reports whether err is the bus saying it cannot
// activate a name: nothing installs an activation file for it.
func isServiceUnknown(err error) bool {
	dbusErr, ok := errors.AsType[dbus.Error](err)
	return ok && dbusErr.Name == "org.freedesktop.DBus.Error.ServiceUnknown"
}

// closed reports whether the app closed the request.
func (c *call) closed() bool {
	select {
	case <-c.req.Cancelled():
		return true
	default:
		return false
	}
}

// end unexports the Request: it never outlives its method call. A
// dismissal the app's Close set off has reached the shell by then.
func (c *call) end() {
	close(c.done)
	c.watching.Wait()
	c.cancel()
	c.req.end()
}

// beginOr is begin for a method replying (u, a{sv}): a Request that
// cannot be mounted fails the call with Other.
func (r requests) beginOr(handle dbus.ObjectPath, appID, parentWindow string, dismiss func(context.Context, string) error) (*call, bool) {
	return callOr(r.begin(requestAt{handle, appID, parentWindow}, requestLife{}, dismiss))
}

// beginOutlivingCaller is beginOr for an interaction that goes on once
// its app has left the bus (outlivesItsCaller).
func (r requests) beginOutlivingCaller(handle dbus.ObjectPath, appID, parentWindow string, dismiss func(context.Context, string) error) (*call, bool) {
	return callOr(r.begin(requestAt{handle, appID, parentWindow}, requestLife{outlives: outlivesItsCaller(r.conn, handle)}, dismiss))
}

// beginOnSession is beginOr for a call on session s: the session ending
// mid-call closes the call's Request, and so dismisses its dialog.
func (r requests) beginOnSession(handle dbus.ObjectPath, s *session, parentWindow string, dismiss func(context.Context, string) error) (*call, bool) {
	return callOr(r.begin(requestAt{handle, s.appID, parentWindow}, requestLife{ended: s.ended}, dismiss))
}

func callOr(c *call, err error) (*call, bool) {
	if err != nil {
		warnf("%v", err)
		return nil, false
	}
	return c, true
}

// response maps a dialog's outcome onto a reply code: the app having
// closed the request is a cancel whatever the shell answered; then a
// failed dialog (no shell, or one that left) is other, a no a cancel, a yes success.
func (c *call) response(what string, ok bool, err error) uint32 {
	switch {
	case c.closed():
		return ResponseCancelled
	case c.missing != nil:
		return ResponseOther
	case errors.Is(err, dbusx.ErrCancelled):
		return ResponseCancelled
	case err != nil:
		warnf("%s: dialog failed: %v", what, err)
		return ResponseOther
	case !ok:
		return ResponseCancelled
	}
	return ResponseSuccess
}
