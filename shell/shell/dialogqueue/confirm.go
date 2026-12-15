package dialogqueue

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	ConfirmServiceName = "dev.stubbe.lys.DialogQueue1"
	ConfirmServicePath = dbus.ObjectPath("/dev/stubbe/lys/DialogQueue")
	ConfirmInterface   = "dev.stubbe.lys.DialogQueue1"
)

type ConfirmRequest struct {
	Title      string
	Body       string
	GrantLabel string
	DenyLabel  string
}

type ConfirmHost interface {
	Confirm(ConfirmRequest) bool
}

type ConfirmDaemon struct {
	Host ConfirmHost
}

func (d *ConfirmDaemon) Confirm(req ConfirmRequest) (bool, *dbus.Error) {
	return d.Host.Confirm(req), nil
}

func ServeConfirm(conn *dbus.Conn, host ConfirmHost) (func(), error) {
	return dbusx.Serve(conn, dbusx.Service{
		Name:      ConfirmServiceName,
		Path:      ConfirmServicePath,
		Interface: ConfirmInterface,
		Methods:   &ConfirmDaemon{Host: host},
	})
}

type ConfirmClient struct {
	obj dbus.BusObject
}

func NewConfirmClient(conn *dbus.Conn) *ConfirmClient {
	return &ConfirmClient{obj: conn.Object(ConfirmServiceName, ConfirmServicePath)}
}

func (c *ConfirmClient) Confirm(ctx context.Context, req ConfirmRequest) (bool, error) {
	var ok bool
	err := c.obj.CallWithContext(ctx, ConfirmInterface+".Confirm", 0, req).Store(&ok)
	return ok, err
}
