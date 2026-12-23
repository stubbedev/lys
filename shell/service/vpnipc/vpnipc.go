// Package vpnipc is dev.stubbe.lys.Vpn1: how the browser gives a VPN
// sign-in back to the running shell, which waits for it.
package vpnipc

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/shellbus"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// Interface is the VPN sign-ins' interface.
const Interface = "dev.stubbe.lys.Vpn1"

// Address is where the shell serves Interface.
var Address = dbusx.Address{Name: shellbus.Name, Path: shellbus.VPNPath, Interface: Interface}

// Daemon is the dev.stubbe.lys.Vpn1 object.
type Daemon struct {
	complete func(uri string) (waited bool)
}

// NewDaemon hands the address a browser ended a sign-in at to complete,
// which reports whether one waited for it.
func NewDaemon(complete func(uri string) (waited bool)) *Daemon { return &Daemon{complete} }

// Export serves the interface on conn until the returned func runs.
func (d *Daemon) Export(conn *dbus.Conn) (func(), error) {
	return dbusx.Export(conn, Address.Path, dbusx.Interface{Name: Address.Interface, Methods: d})
}

// CompleteSignIn ends the sign-in that waits for the browser.
func (d *Daemon) CompleteSignIn(uri string) *dbus.Error {
	if !d.complete(uri) {
		return dbusx.Refuse(dbusx.ErrNotFound.Errorf("no VPN sign-in waits for the browser"))
	}
	return nil
}

// Client asks the running shell.
type Client struct{ remote dbusx.Remote }

// NewClient is a client on conn, a connection to the session bus.
func NewClient(conn *dbus.Conn) *Client {
	return &Client{remote: dbusx.NewRemote(conn, Address)}
}

// CompleteSignIn hands uri, the address the browser was sent to at the end
// of a sign-in, to the VPN that waits for it; dbusx.ErrNotFound when none
// does.
func (c *Client) CompleteSignIn(ctx context.Context, uri string) error {
	return c.remote.Call(ctx, "CompleteSignIn", nil, uri)
}
