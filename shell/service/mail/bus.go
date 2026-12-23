package mail

import (
	"context"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/logutil"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

// Bus is the Backend on the session bus: lys-mail's methods through its
// client, its signals and name followed by one watch, and messages
// opened in lys-mail-client.
type Bus struct {
	conn   *dbus.Conn
	client mailapi.Client
	app    mailapi.App
}

// NewBus reads lys-mail on conn.
func NewBus(conn *dbus.Conn) Bus {
	return Bus{conn: conn, client: mailapi.NewClient(conn), app: mailapi.NewApp(conn)}
}

// Open asks lys-mail-client, activated by the bus when it is not
// running, to show message id: ErrMessageGone when lys-mail no longer
// holds it, ErrNoClient when no client owns or activates the name.
func (b Bus) Open(ctx context.Context, id int64, token string) error {
	return clientError(b.app.Open(ctx, id, token))
}

// Accounts lists lys-mail's accounts.
func (b Bus) Accounts(ctx context.Context) ([]mailapi.Account, error) {
	return b.client.Accounts(ctx)
}

// Folders lists an account's folders with their unread counts.
func (b Bus) Folders(ctx context.Context, account string) ([]mailapi.Folder, error) {
	return b.client.Folders(ctx, account)
}

// NewestUnread lists at most limit of a folder's unread messages, newest
// first.
func (b Bus) NewestUnread(ctx context.Context, account, folder string, limit uint32) ([]mailapi.Summary, error) {
	return b.client.NewestUnread(ctx, account, folder, limit)
}

// MarkRead marks the messages read.
func (b Bus) MarkRead(ctx context.Context, ids []int64) error {
	return b.client.MarkRead(ctx, ids, true)
}

// Archive moves the messages to their accounts' archive folders.
func (b Bus) Archive(ctx context.Context, ids []int64) error {
	return b.client.Archive(ctx, ids)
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
	w, err := dbusx.WatchSignals(ctx, b.conn, dbusx.FromOwner(mailapi.ServiceAddress.Name), logutil.Logged("mail: a lys-mail signal"),
		dbusx.On(mailapi.CountsChanged, mailapi.ServiceAddress.Path, func(v mailapi.CountsEvent, _ dbus.Sequence) error { return send(CountsChanged(v)) }),
		dbusx.On(mailapi.NewMail, mailapi.ServiceAddress.Path, func(v mailapi.NewMailEvent, _ dbus.Sequence) error { return send(Arrived(v)) }),
		dbusx.On(mailapi.AccountChanged, mailapi.ServiceAddress.Path, func(v mailapi.AccountEvent, _ dbus.Sequence) error { return send(AccountChanged(v)) }),
		dbusx.On(mailapi.AccountsChanged, mailapi.ServiceAddress.Path, func(v mailapi.AccountsEvent, _ dbus.Sequence) error { return send(AccountsChanged(v)) }),
		dbusx.OnOwnerChange(mailapi.ServiceAddress.Name, func(_, owner string, _ dbus.Sequence) error {
			if owner == "" {
				return send(Stopped{})
			}
			return send(Started{})
		}),
	)
	if err != nil {
		return nil, err
	}
	return w.Stop, nil
}
