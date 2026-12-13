package mail

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

// Bus is the Backend on the session bus: lys-mail's methods through its
// client, and its signals and name followed by one watch.
type Bus struct {
	conn   *dbus.Conn
	client mailapi.Client
}

// NewBus reads lys-mail on conn.
func NewBus(conn *dbus.Conn) Bus {
	return Bus{conn: conn, client: mailapi.NewClient(conn)}
}

// Accounts lists lys-mail's accounts.
func (b Bus) Accounts(ctx context.Context) ([]mailapi.Account, error) {
	return b.client.Accounts(ctx)
}

// Folders lists an account's folders with their unread counts.
func (b Bus) Folders(ctx context.Context, account string) ([]mailapi.Folder, error) {
	return b.client.Folders(ctx, account)
}

// Watch sends lys-mail's signals, and its leaving and returning to the
// bus, to events until ctx ends or stop is called.
func (b Bus) Watch(ctx context.Context, events chan<- Event) (func() error, error) {
	send := func(ev Event) error {
		select {
		case events <- ev:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	w, err := dbusx.WatchSignals(ctx, b.conn, dbusx.FromOwner(mailapi.BusName), logutil.Logged("mail: a lys-mail signal"),
		dbusx.On(mailapi.CountsChanged, mailapi.Path, func(v mailapi.CountsEvent, _ dbus.Sequence) error { return send(countsChanged(v)) }),
		dbusx.On(mailapi.NewMail, mailapi.Path, func(v mailapi.NewMailEvent, _ dbus.Sequence) error { return send(mailArrived(v)) }),
		dbusx.On(mailapi.AccountChanged, mailapi.Path, func(v mailapi.AccountEvent, _ dbus.Sequence) error { return send(accountChanged(v)) }),
		dbusx.OnOwnerChange(mailapi.BusName, func(_, owner string, _ dbus.Sequence) error {
			if owner == "" {
				return send(stopped{})
			}
			return send(started{})
		}),
	)
	if err != nil {
		return nil, err
	}
	return w.Stop, nil
}
