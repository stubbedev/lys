package mailapi

import (
	"context"
	"fmt"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
)

const (
	AppID        = "dev.stubbe.lys.mail"
	AppBusName   = "dev.stubbe.lys.MailClient1"
	AppPath      = dbus.ObjectPath("/dev/stubbe/lys/MailClient1")
	AppInterface = "dev.stubbe.lys.MailClient1"
)

type App struct{ obj dbus.BusObject }

func NewApp(conn *dbus.Conn) App {
	return App{obj: conn.Object(AppBusName, AppPath)}
}

func (a App) Compose(ctx context.Context, to []string, token string) error {
	if err := a.obj.CallWithContext(ctx, AppInterface+".Compose", 0, to, token).Err; err != nil {
		return fmt.Errorf("%s: compose to %q: %w", AppBusName, to, err)
	}
	return nil
}

func (a App) Open(ctx context.Context, id int64, token string) error {
	if err := a.obj.CallWithContext(ctx, AppInterface+".Open", 0, id, token).Err; err != nil {
		return fmt.Errorf("%s: open message %d: %w", AppBusName, id, err)
	}
	return nil
}
