package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/debug"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	portalClose = portalrequest.Interface + ".Close"

	portalRequestTimeout = 30 * time.Second
)

var errPortalClosed = errors.New("app: the portal connection closed")

// ErrPortalUnavailable reports that no xdg-desktop-portal answered on
// the session bus, or that the running one has no backend for the
// interface asked for.
var ErrPortalUnavailable = portalrequest.ErrUnavailable

type portalResponseData struct {
	code    uint32
	results map[string]dbus.Variant
}

// portalClient is one session-bus connection to xdg-desktop-portal:
// the Request/Response handshake every interactive portal call uses,
// and one watch, from the connection on, for the signals routes names
// on the portal's own object. Only the owner of the portal's name is
// heard.
type portalClient struct {
	connectMu sync.Mutex
	mu        sync.Mutex
	conn      *dbus.Conn
	watch     *dbusx.Watch
	closed    bool
	nextReq   int
	routes    []dbusx.Route
}

// requiredEntry is dict's entry under key as a T; a dict without one is
// an error.
func requiredEntry[T any](dict map[string]dbus.Variant, key string) (T, error) {
	value, present, err := dbusx.Entry[T](dict, key)
	if err == nil && !present {
		err = fmt.Errorf("%s is missing", key)
	}
	return value, err
}

// sessionHandle is the session a portal's results name. Portals send it
// as a string, though it is an object path; either is taken.
func sessionHandle(results map[string]dbus.Variant) (dbus.ObjectPath, error) {
	const key = "session_handle"
	handle, err := requiredEntry[dbus.ObjectPath](results, key)
	if err != nil {
		text, textErr := requiredEntry[string](results, key)
		if textErr != nil {
			return "", err
		}
		handle = dbus.ObjectPath(text)
	}
	if !handle.IsValid() {
		return "", fmt.Errorf("%s: %q is no object path", key, handle)
	}
	return handle, nil
}

func portalParent(w *Window) string {
	if w == nil {
		return ""
	}
	if h := w.ExportHandle(); h != "" {
		return "wayland:" + h
	}
	return ""
}

func (c *portalClient) connect() error {
	c.connectMu.Lock()
	defer c.connectMu.Unlock()
	c.mu.Lock()
	connected, closed := c.conn != nil, c.closed
	c.mu.Unlock()
	if connected {
		return nil
	}
	if closed {
		return fmt.Errorf("app: portal: %w", errPortalClosed)
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("app: portal: session bus: %w: %w", ErrPortalUnavailable, err)
	}
	c.mu.Lock()
	routes := c.routes
	c.mu.Unlock()
	var watch *dbusx.Watch
	if len(routes) > 0 {
		unread := func(err error) { debug.Log("portal", "a portal signal was not read: %v", err) }
		if watch, err = dbusx.WatchSignals(conn.Context(), conn, dbusx.FromOwner(portalrequest.Name), unread, routes...); err != nil {
			return errors.Join(fmt.Errorf("app: portal: %w", err), conn.Close())
		}
	}
	c.mu.Lock()
	closed = c.closed
	if !closed {
		c.conn, c.watch = conn, watch
	}
	c.mu.Unlock()
	if closed {
		endPortal(conn, watch)
		return fmt.Errorf("app: portal: %w", errPortalClosed)
	}
	return nil
}

// endPortal closes conn and waits for its watch, when it has one, to
// end with it.
func endPortal(conn *dbus.Conn, watch *dbusx.Watch) {
	_ = conn.Close()
	if watch == nil {
		return
	}
	if err := watch.Stop(); err != nil && !errors.Is(err, dbusx.ErrDisconnected) {
		debug.Log("portal", "stop watching the portal: %v", err)
	}
}

type tokenKind byte

const (
	requestToken tokenKind = 'r'
	sessionToken tokenKind = 's'
)

func (c *portalClient) token(kind tokenKind) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextReq++
	return fmt.Sprintf("lysui_%c%d", kind, c.nextReq)
}

// request issues a portal method whose verdict arrives as a Response
// on its request handle and waits for it, portalRequestTimeout at most.
// opts may carry entries; the handle token is added here. It returns the
// handle too, for calls whose effect lasts until the handle is closed
// (Inhibit).
func (c *portalClient) request(method string, opts map[string]dbus.Variant, args ...any) (portalResponseData, dbus.ObjectPath, error) {
	if err := c.connect(); err != nil {
		return portalResponseData{}, "", err
	}
	token := c.token(requestToken)
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return portalResponseData{}, "", fmt.Errorf("app: portal %s: %w", method, errPortalClosed)
	}
	ctx, cancel := context.WithTimeout(conn.Context(), portalRequestTimeout)
	defer cancel()
	resp, handle, err := portalrequest.Call(ctx, conn, method, token, opts, args...)
	if err != nil {
		return portalResponseData{}, "", fmt.Errorf("app: %w", err)
	}
	return portalResponseData{code: resp.Code, results: resp.Results}, handle, nil
}

// callPlain issues a portal method with no Request handshake.
func (c *portalClient) callPlain(method string, args ...any) error {
	if err := c.connect(); err != nil {
		return err
	}
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(conn.Context(), portalRequestTimeout)
	defer cancel()
	if err := conn.Object(portalrequest.Name, portalrequest.Path).CallWithContext(ctx, method, 0, args...).Err; err != nil {
		return fmt.Errorf("app: %w", portalrequest.CallError(method, err))
	}
	return nil
}

// closeRequest closes a request handle, ending what it holds.
func (c *portalClient) closeRequest(handle dbus.ObjectPath) error {
	c.mu.Lock()
	conn := c.conn
	c.mu.Unlock()
	if conn == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(conn.Context(), portalRequestTimeout)
	defer cancel()
	return conn.Object(portalrequest.Name, handle).CallWithContext(ctx, portalClose, 0).Err
}

func (c *portalClient) close() {
	c.mu.Lock()
	conn, watch := c.conn, c.watch
	c.conn, c.watch, c.closed = nil, nil, true
	c.mu.Unlock()
	if conn != nil {
		endPortal(conn, watch)
	}
}
