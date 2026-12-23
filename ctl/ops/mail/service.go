package mail

import (
	"context"
	"os"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

type mailbox interface {
	Accounts(context.Context) ([]mailapi.Account, error)
	Folders(ctx context.Context, account string) ([]mailapi.Folder, error)
	Identities(context.Context) ([]mailapi.Identity, error)
	Sync(ctx context.Context, account string) error

	Inboxes(ctx context.Context, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error)
	Page(ctx context.Context, account, folder string, only mailapi.Filter, after mailapi.Cursor, limit uint32) ([]mailapi.Summary, error)
	Search(ctx context.Context, terms string, only mailapi.Filter, before int64, limit uint32) ([]mailapi.Summary, error)
	Thread(ctx context.Context, thread int64, limit uint32) ([]mailapi.Summary, error)

	Envelope(ctx context.Context, message int64) (mailapi.Envelope, error)
	Body(ctx context.Context, message int64) (mailapi.Body, error)
	Source(ctx context.Context, message int64) (*os.File, error)
	Attachment(ctx context.Context, message int64, part string) (*os.File, error)

	MarkRead(ctx context.Context, messages []int64, read bool) error
	Flag(ctx context.Context, messages []int64, flagged bool) error
	Move(ctx context.Context, messages []int64, folder string) ([]mailapi.Moved, error)
	MoveTo(ctx context.Context, messages []int64, role mailapi.Role) ([]mailapi.Moved, error)
	Delete(ctx context.Context, messages []int64) error
	Send(context.Context, mailapi.Draft) ([]string, error)
}

type window interface {
	Open(ctx context.Context, message int64, token string) error
	Answer(ctx context.Context, how mailapi.Answer, message int64, token string) error
	Compose(ctx context.Context, m mailapi.NewMessage, token string) error
}

func onMail1(c *dial.Connections) op.Service[mailbox] {
	return dial.Session(c, dial.Identity{Name: "the mail service", Provider: "lys-mail"},
		func(conn *dbus.Conn) mailbox { return mailapi.NewClient(conn) })
}

func onMailClient1(c *dial.Connections) op.Service[window] {
	return dial.Session(c, dial.Identity{Name: "the mail client", Provider: "lys-mail-client"},
		func(conn *dbus.Conn) window { return mailapi.NewApp(conn) })
}
