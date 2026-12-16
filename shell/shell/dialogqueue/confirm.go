package dialogqueue

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

// ConfirmServiceName is the bus name the shell's dialog queue answers as.
const (
	ConfirmServiceName = "dev.stubbe.lys.DialogQueue1"
	ConfirmServicePath = dbus.ObjectPath("/dev/stubbe/lys/DialogQueue")
	ConfirmInterface   = "dev.stubbe.lys.DialogQueue1"
)

// ConfirmRequest is the title, body and button labels of one confirmation.
type ConfirmRequest struct {
	Title      string
	Body       string
	GrantLabel string
	DenyLabel  string
}

// ConfirmHost asks the shell user to grant or deny a confirmation.
type ConfirmHost interface {
	Confirm(ConfirmRequest) bool
}

// ConfirmDaemon serves ConfirmHost on the bus.
type ConfirmDaemon struct {
	Host ConfirmHost
}

// Confirm asks the host and answers its decision.
func (d *ConfirmDaemon) Confirm(req ConfirmRequest) (bool, *dbus.Error) {
	return d.Host.Confirm(req), nil
}

// ServeConfirm serves ConfirmHost as dev.stubbe.lys.DialogQueue1 until the returned func runs.
func ServeConfirm(conn *dbus.Conn, host ConfirmHost) (func(), error) {
	return dbusx.Serve(conn, dbusx.Service{
		Name:      ConfirmServiceName,
		Path:      ConfirmServicePath,
		Interface: ConfirmInterface,
		Methods:   &ConfirmDaemon{Host: host},
	})
}

// ConfirmClient asks the shell's dialog queue over the bus.
type ConfirmClient struct {
	obj dbus.BusObject
}

// NewConfirmClient returns a client for conn's dialog queue.
func NewConfirmClient(conn *dbus.Conn) *ConfirmClient {
	return &ConfirmClient{obj: conn.Object(ConfirmServiceName, ConfirmServicePath)}
}

// Confirm asks the user and returns whether they granted req.
func (c *ConfirmClient) Confirm(ctx context.Context, req ConfirmRequest) (bool, error) {
	var ok bool
	err := c.obj.CallWithContext(ctx, ConfirmInterface+".Confirm", 0, req).Store(&ok)
	return ok, err
}
