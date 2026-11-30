package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portalrequest"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	openURIMethod = "org.freedesktop.portal.OpenURI.OpenURI"
	requestHandle = "lys_xdg_open"
)

// errNoPortal is a session with no OpenURI portal to ask: no session
// bus, or nothing on it that serves OpenURI.
var errNoPortal = errors.New("no OpenURI portal answers on the session bus")

// portalOpen asks the OpenURI portal on the session bus to open uri and
// waits for its verdict: the user's pick in its chooser, or the end of
// the portal or of the connection.
func portalOpen(ctx context.Context, uri string) error {
	conn, err := dbusx.DialSession(ctx, portalrequest.CallTimeout)
	if err != nil {
		return fmt.Errorf("%w: %w", errNoPortal, err)
	}
	defer func() { _ = conn.Close() }()
	resp, _, err := portalrequest.Call(ctx, conn, openURIMethod, requestHandle, map[string]dbus.Variant{}, "", uri)
	if errors.Is(err, portalrequest.ErrUnavailable) {
		return fmt.Errorf("%w: %w", errNoPortal, err)
	}
	if err != nil {
		return fmt.Errorf("ask the portal to open %s: %w", uri, err)
	}
	return resp.Err()
}
