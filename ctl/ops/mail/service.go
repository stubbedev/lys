package mail

import (
	"context"
	"iter"
	"os"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/dbusx"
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
	Display(ctx context.Context, message int64) (mailapi.Shown, error)
	DisplayWithRemote(ctx context.Context, message int64) (mailapi.Shown, error)
	Attachment(ctx context.Context, message int64, part string) (*os.File, error)
	Draft(ctx context.Context, message int64) (mailapi.Resumed, error)

	MarkRead(ctx context.Context, messages []int64, read bool) error
	Flag(ctx context.Context, messages []int64, flagged bool) error
	Move(ctx context.Context, messages []int64, folder string) ([]mailapi.Moved, error)
	MoveTo(ctx context.Context, messages []int64, role mailapi.Role) ([]mailapi.Moved, error)
	Delete(ctx context.Context, messages []int64) error
	Send(context.Context, mailapi.Draft) ([]string, error)
	SaveDraft(context.Context, mailapi.Draft) (mailapi.Saved, error)

	SignIn(ctx context.Context, account string) (address string, err error)

	NewMail(context.Context) iter.Seq2[mailapi.NewMailEvent, error]
	Counts(context.Context) iter.Seq2[mailapi.CountsEvent, error]
}

type window interface {
	Open(ctx context.Context, message int64, token string) error
	Answer(ctx context.Context, how mailapi.Answer, message int64, token string) error
	Compose(ctx context.Context, m mailapi.NewMessage, token string) error
}

func onMail1(c *dial.Connections) op.Service[mailbox] {
	return dial.Session(c, dial.Identity{Name: locale.Key("mail-service"), Provider: mailapi.Program},
		func(conn *dbus.Conn) mailbox { return service{Client: mailapi.NewClient(conn), conn: conn} })
}

type service struct {
	mailapi.Client

	conn *dbus.Conn
}

func (s service) NewMail(ctx context.Context) iter.Seq2[mailapi.NewMailEvent, error] {
	return every(ctx, s, mailapi.NewMail)
}

func (s service) Counts(ctx context.Context) iter.Seq2[mailapi.CountsEvent, error] {
	return every(ctx, s, mailapi.CountsChanged)
}

// every is each signal the mail service sends until ctx ends or the service
// leaves. None is left out: the next one is taken once a slow reader is done
// with this one.
func every[T any](ctx context.Context, s service, signal dbusx.Signal[T]) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		type heard struct {
			event T
			err   error
		}
		var none T
		following, stop := context.WithCancel(ctx)
		events := make(chan heard)
		tell := func(h heard) {
			select {
			case events <- h:
			case <-following.Done():
			}
		}
		at := mailapi.ServiceAddress
		watch, err := dbusx.WatchSignals(following, s.conn, dbusx.FromOwner(at.Name),
			func(err error) { tell(heard{err: err}) },
			dbusx.On(signal, at.Path, func(event T, _ dbus.Sequence) error { tell(heard{event: event}); return nil }),
			dbusx.OnOwnerChange(at.Name, func(old, _ string, _ dbus.Sequence) error {
				if old == "" {
					return nil
				}
				return locale.Wrap(dbusx.ErrNotRunning, "mail-error-follow", locale.Str("name", at.Name))
			}),
		)
		if err != nil {
			stop()
			yield(none, err)
			return
		}
		defer func() {
			stop()
			_ = watch.Stop()
		}()
		if _, err := s.Accounts(ctx); err != nil {
			yield(none, err)
			return
		}
		for {
			select {
			case h := <-events:
				if !yield(h.event, h.err) || h.err != nil {
					return
				}
			case <-watch.Done():
				if ctx.Err() == nil {
					yield(none, watch.Stop())
				}
				return
			}
		}
	}
}

func onMailClient1(c *dial.Connections) op.Service[window] {
	return dial.Session(c, dial.Identity{Name: locale.Key("mail-client-service"), Provider: mailapi.ClientProgram},
		func(conn *dbus.Conn) window { return mailapi.NewApp(conn) })
}
