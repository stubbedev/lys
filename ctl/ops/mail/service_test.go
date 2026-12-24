package mail

import (
	"errors"
	"fmt"
	"iter"
	"os"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/cli/clitest"
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/mail/mailapi"
)

type served struct{ deleted dbustest.Var[[]int64] }

func (*served) Accounts() ([]mailapi.Account, *dbus.Error) {
	return []mailapi.Account{{ID: "work", Name: "Work", Address: "ann@work.example", State: mailapi.StateOnline}}, nil
}

func (*served) Page(string, string, mailapi.Filter, mailapi.Cursor, uint32) ([]mailapi.Summary, *dbus.Error) {
	return nil, dbusx.InvalidArgs("a limit of 900 is not within 1 to 500")
}

func (*served) Source(int64) (*os.File, *dbus.Error) {
	f, err := handed("Subject: Hi\r\n")
	if err != nil {
		return nil, dbus.MakeFailedError(err)
	}
	return f, nil
}

func (s *served) Delete(ids []int64) *dbus.Error {
	if slices.Contains(ids, 9) {
		return dbusx.Refuse(fmt.Errorf("%w: 9", mailapi.ErrNoSuchMessage))
	}
	s.deleted.Store(ids)
	return nil
}

// busy is a mail service that messages arrive at while it lists its accounts.
type busy struct {
	served

	arrive func() error
}

func (b *busy) Accounts() ([]mailapi.Account, *dbus.Error) {
	if err := b.arrive(); err != nil {
		return nil, dbus.MakeFailedError(err)
	}
	return b.served.Accounts()
}

func TestAWatchHearsEveryMessageUntilTheServiceLeaves(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	const messages = 200
	conn, at := bus.Conn(t), mailapi.ServiceAddress
	release, err := dbusx.Serve(conn, dbusx.Service{
		Name: at.Name, Path: at.Path, Interface: at.Interface, Signals: []dbusx.SignalDecl{mailapi.NewMail},
		Methods: &busy{arrive: func() error {
			for i := range messages {
				event := mailapi.NewMailEvent{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{{ID: int64(i)}}}
				if err := mailapi.NewMail.Emit(conn, at.Path, event); err != nil {
					return err
				}
			}
			return nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var heard []int64
	var ended error
	for event, err := range newMail(t) {
		if err != nil {
			ended = err
			break
		}
		heard = append(heard, event.Messages[0].ID)
		if len(heard) == messages {
			release()
		}
	}
	if len(heard) != messages || !slices.IsSorted(heard) || !errors.Is(ended, dbusx.ErrNotRunning) {
		t.Errorf("heard %d of %d messages, in order: %t, until %v", len(heard), messages, slices.IsSorted(heard), ended)
	}
}

func TestAWatchWithoutTheServiceSaysSo(t *testing.T) {
	dbustest.Start(t).UseAsSessionBus(t)
	for event, err := range newMail(t) {
		if !errors.Is(err, dbusx.ErrNotRunning) {
			t.Fatalf("got %+v and %v, want ErrNotRunning", event, err)
		}
		return
	}
	t.Error("the watch ended without a word")
}

func newMail(t *testing.T) iter.Seq2[mailapi.NewMailEvent, error] {
	t.Helper()
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	m, err := onMail1(connections).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return m.NewMail(t.Context())
}

func TestTheServicesOverTheBus(t *testing.T) {
	bus := dbustest.Start(t)
	bus.UseAsSessionBus(t)
	methods := &served{}
	at := mailapi.ServiceAddress
	release, err := dbusx.Serve(bus.Conn(t), dbusx.Service{Name: at.Name, Path: at.Path, Interface: at.Interface, Methods: methods})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	connections := dial.New()
	t.Cleanup(func() { _ = connections.Close() })
	for _, tc := range []struct {
		args []string
		want clitest.Outcome
	}{
		{[]string{"accounts"}, clitest.Outcome{Out: "Work\tann@work.example\tonline\twork\t\n"}},
		{[]string{"raw", "12"}, clitest.Outcome{Out: "Subject: Hi\r\n"}},
		{[]string{"delete", "12", "--yes"}, clitest.Outcome{Out: "1 message deleted\n"}},
		{[]string{"delete", "9", "--yes"}, clitest.Outcome{Status: 1, Err: "lysctl mail delete: the mail service: delete messages [9]: no such message: 9\n"}},
		{[]string{"open", "12"}, clitest.Outcome{Status: 3, Err: "lysctl mail open: the mail client is not running (lys-mail-client provides it)\n"}},
	} {
		if got := clitest.Run(Noun(connections), append([]string{"mail"}, tc.args...)...); got != tc.want {
			t.Errorf("%q:\n got %+v\nwant %+v", tc.args, got, tc.want)
		}
	}
	if got := clitest.Run(Noun(connections), "mail", "list", "-a", "work", "-n", "900"); got.Status != 2 {
		t.Errorf("a limit the service refuses: %+v", got)
	}
	if deleted := methods.deleted.Load(); !slices.Equal(deleted, []int64{12}) {
		t.Errorf("deleted %v", deleted)
	}
}
