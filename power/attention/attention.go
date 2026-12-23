// Package attention is lys-power's session-bus contract for the camera
// check before the idle dim: dev.stubbe.lys.Attention1's Check, which
// answers whether a face is turned to the screen, as an
// idlepolicy.Presence. The service is D-Bus activated by the first Check,
// so the camera is only ever touched once the idle policy asks. On a
// machine without a camera, every Check fails with ErrNoCamera.
package attention

import (
	"context"
	"fmt"
	"time"

	"github.com/stubbedev/lys/desktop/service/idle/idlepolicy"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ServiceName  = "dev.stubbe.lys.Attention1"
	ServicePath  = dbus.ObjectPath("/dev/stubbe/lys/Attention")
	Interface    = "dev.stubbe.lys.Attention1"
	CheckMethod  = "Check"
	CheckTimeout = 10 * time.Second
	NoCameraName = Interface + ".Error.NoCamera"
)

// ErrNoCamera is a check on a machine with no camera to look through,
// which no later check answers differently.
var ErrNoCamera = dbusx.NewNamedError(NoCameraName, "no camera to check for a face")

var address = dbusx.Address{Name: ServiceName, Path: ServicePath, Interface: Interface, Activatable: true}

type Check func(ctx context.Context) (idlepolicy.Presence, error)

func Serve(conn *dbus.Conn, check Check) (func(), error) {
	release, err := dbusx.Serve(conn, dbusx.Service{
		Name:      ServiceName,
		Path:      ServicePath,
		Interface: Interface,
		Methods:   methods{check: check},
	})
	if err != nil {
		return nil, fmt.Errorf("serve %s: %w", ServiceName, err)
	}
	return release, nil
}

type methods struct{ check Check }

func (m methods) Check() (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), CheckTimeout)
	defer cancel()
	seen, err := m.check(ctx)
	if err != nil {
		return "", dbusx.Refuse(err)
	}
	if _, err := idlepolicy.ParsePresence(seen.String()); err != nil {
		return "", dbusx.Failed(fmt.Sprintf("the check answered %v", seen))
	}
	return seen.String(), nil
}

type Client struct{ remote dbusx.Remote }

func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, address)}
}

func (c *Client) Check(ctx context.Context) (idlepolicy.Presence, error) {
	wire, err := dbusx.Ask[string](ctx, c.remote, CheckMethod)
	if err != nil {
		return 0, fmt.Errorf("check for a face with %s: %w", ServiceName, err)
	}
	seen, err := idlepolicy.ParsePresence(wire)
	if err != nil {
		return 0, fmt.Errorf("check for a face with %s: %w", ServiceName, err)
	}
	return seen, nil
}
