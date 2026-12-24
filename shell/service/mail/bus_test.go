package mail

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
)

const activatedClientEnv = "LYS_MAIL_TEST_ACTIVATED_CLIENT"

func TestMain(m *testing.M) {
	os.Exit(testhome.Main(func() int {
		if os.Getenv(activatedClientEnv) != "" {
			return serveActivatedClient()
		}
		return m.Run()
	}))
}

const openedInterface = "dev.stubbe.lys.test.Opened"

type activatedClient struct {
	mu     sync.Mutex
	opened []string
}

func (c *activatedClient) Open(id int64, token string) *dbus.Error {
	if id != 7 {
		return dbusx.Refuse(fmt.Errorf("message %d: %w", id, mailapi.ErrNoSuchMessage))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opened = append(c.opened, fmt.Sprintf("%d %s", id, token))
	return nil
}

func (c *activatedClient) Opened() ([]string, *dbus.Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.opened), nil
}

func serveActivatedClient() int {
	conn, err := dbustest.StarterConn()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = conn.Close() }()
	c := &activatedClient{}
	if err := conn.Export(c, mailapi.AppAddress.Path, mailapi.AppInterface); err != nil {
		fmt.Fprintln(os.Stderr, "export the client:", err)
		return 1
	}
	if err := conn.Export(c, mailapi.AppAddress.Path, openedInterface); err != nil {
		fmt.Fprintln(os.Stderr, "export the client's record:", err)
		return 1
	}
	if reply, err := conn.RequestName(mailapi.AppAddress.Name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		fmt.Fprintf(os.Stderr, "own %s: %v %v\n", mailapi.AppAddress.Name, reply, err)
		return 1
	}
	<-conn.Context().Done()
	return 0
}

func TestTheBusOpensAMessageInTheClientItActivates(t *testing.T) {
	t.Setenv(activatedClientEnv, "1")
	bus := dbustest.Start(t, dbustest.Service{Name: mailapi.AppAddress.Name, Exec: []string{os.Args[0], "-test.run=^$"}})
	b := NewBus(bus.Conn(t))
	ctx := context.Background()
	if err := b.Open(ctx, 7, "tok-1"); err != nil {
		t.Fatalf("open message 7 in the activated client: %v", err)
	}
	if err := b.Open(ctx, 8, ""); !errors.Is(err, ErrMessageGone) || errors.Is(err, ErrNoClient) || !strings.Contains(err.Error(), "message 8") {
		t.Errorf("open a message that is gone = %v, want ErrMessageGone naming it", err)
	}
	var opened []string
	if err := bus.Conn(t).Object(mailapi.AppAddress.Name, mailapi.AppAddress.Path).CallWithContext(ctx, openedInterface+".Opened", 0).Store(&opened); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(opened, []string{"7 tok-1"}) {
		t.Errorf("the client showed %v, want message 7 alone, raised with its token", opened)
	}
}

func TestTheBusSaysWhenTheClientCannotStart(t *testing.T) {
	ctx := context.Background()
	missing := NewBus(dbustest.Start(t).Conn(t))
	if err := missing.Open(ctx, 7, ""); !errors.Is(err, ErrNoClient) || !strings.Contains(err.Error(), mailapi.AppAddress.Name) {
		t.Errorf("open without a client = %v, want ErrNoClient naming the client", err)
	}
	broken := NewBus(dbustest.Start(t, dbustest.Service{Name: mailapi.AppAddress.Name, Exec: []string{filepath.Join(t.TempDir(), mailapi.ClientProgram)}}).Conn(t))
	err := broken.Open(ctx, 7, "")
	if err == nil || errors.Is(err, ErrNoClient) || errors.Is(err, ErrMessageGone) {
		t.Errorf("open in a client that fails to start = %v, want the bus's failure, neither missing nor gone", err)
	}
}

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type fakeMail1 struct{ acted chan<- string }

func (fakeMail1) NewestUnread(id, folder string, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	if id != "work" {
		return nil, dbusx.Refuse(fmt.Errorf("%w: %q", mailapi.ErrNoSuchAccount, id))
	}
	return []mailapi.Summary{{ID: 7, Thread: 70, Date: 1700000000, FromName: "Ada", FromAddr: "ada@example.org", Subject: folder, Snippet: strconv.FormatUint(uint64(limit), 10), Flags: []mailapi.Flag{}}}, nil
}

func (f fakeMail1) MarkRead(ids []int64, read bool) *dbus.Error {
	if slices.Contains(ids, 404) {
		return dbusx.Refuse(fmt.Errorf("message 404: %w", mailapi.ErrNoSuchMessage))
	}
	f.acted <- fmt.Sprintf("read %v %t", ids, read)
	return nil
}

func (f fakeMail1) Archive(ids []int64) *dbus.Error {
	if slices.Contains(ids, 404) {
		return dbusx.Refuse(fmt.Errorf("message 404: %w", mailapi.ErrNoSuchMessage))
	}
	f.acted <- fmt.Sprintf("archive %v", ids)
	return nil
}

func (fakeMail1) Accounts() ([]mailapi.Account, *dbus.Error) {
	return []mailapi.Account{{ID: "work", Name: "Work", Address: "ada@example.org", State: mailapi.StateOnline}}, nil
}

func (fakeMail1) Folders(id string) ([]mailapi.Folder, *dbus.Error) {
	if id != "work" {
		return nil, dbusx.Refuse(fmt.Errorf("%w: %q", mailapi.ErrNoSuchAccount, id))
	}
	return []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox", Unread: 3}}, nil
}

func serveMail1(t *testing.T, conn *dbus.Conn) func() {
	t.Helper()
	return serveMail1With(t, conn, fakeMail1{})
}

func serveMail1With(t *testing.T, conn *dbus.Conn, methods fakeMail1) func() {
	t.Helper()
	release, err := dbusx.Serve(conn, dbusx.Service{
		Name: mailapi.ServiceAddress.Name, Path: mailapi.ServiceAddress.Path, Interface: mailapi.Interface, Methods: methods,
		Signals: []dbusx.SignalDecl{mailapi.CountsChanged, mailapi.NewMail, mailapi.AccountChanged, mailapi.AccountsChanged},
	})
	if err != nil {
		t.Fatal(err)
	}
	return release
}

func TestTheBusReadsLysMailAndFollowsItsSignalsAndName(t *testing.T) {
	bus := dbustest.Start(t)
	server := bus.Conn(t)
	release := serveMail1(t, server)
	b := NewBus(bus.Conn(t))
	ctx := context.Background()

	accounts, err := b.Accounts(ctx)
	if err != nil || len(accounts) != 1 || accounts[0].ID != "work" {
		t.Fatalf("accounts %+v, %v", accounts, err)
	}
	folders, err := b.Folders(ctx, "work")
	if err != nil || !reflect.DeepEqual(folders, []mailapi.Folder{{Name: mailapi.Inbox, Role: "inbox", Unread: 3}}) {
		t.Fatalf("folders %+v, %v", folders, err)
	}
	if _, err := b.Folders(ctx, "home"); err == nil || !strings.Contains(err.Error(), "account home") {
		t.Fatalf("folders of an unknown account: %v", err)
	}

	events := make(chan Event, 8)
	stop, err := b.Watch(ctx, events)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stop() })

	emit := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	emit(mailapi.CountsChanged.Emit(server, mailapi.ServiceAddress.Path, mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 4}))
	emit(mailapi.NewMail.Emit(server, mailapi.ServiceAddress.Path, mailapi.NewMailEvent{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{{ID: 7, Thread: 70, Subject: "hi", Flags: []mailapi.Flag{}}}}))
	emit(mailapi.AccountChanged.Emit(server, mailapi.ServiceAddress.Path, mailapi.AccountEvent{Account: "work", State: mailapi.StateFailed, Error: "refused"}))
	if got := waittest.For(t, events, "countsChanged"); got != (CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 4}) {
		t.Errorf("counts %+v", got)
	}
	if got, ok := waittest.For(t, events, "mailArrived").(Arrived); !ok || got.Messages[0].ID != 7 || got.Messages[0].Thread != 70 {
		t.Errorf("new mail %+v", got)
	}
	if got := waittest.For(t, events, "accountChanged"); got != (AccountChanged{Account: "work", State: mailapi.StateFailed, Error: "refused"}) {
		t.Errorf("account %+v", got)
	}
	listed := []mailapi.Account{{ID: "work", Name: "Work", Address: "ada@example.org", State: mailapi.StateSignIn}}
	emit(mailapi.AccountsChanged.Emit(server, mailapi.ServiceAddress.Path, mailapi.AccountsEvent{Accounts: listed}))
	if got, ok := waittest.For(t, events, "accountsChanged").(AccountsChanged); !ok || !slices.Equal(got.Accounts, listed) {
		t.Errorf("accounts %+v, want the new list", got)
	}

	impostor := bus.Conn(t)
	emit(mailapi.CountsChanged.Emit(impostor, mailapi.ServiceAddress.Path, mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 99}))

	release()
	if got := waittest.For(t, events, "stopped"); got != (Stopped{}) {
		t.Fatalf("after the name was released: %+v, want stopped and no impostor's count", got)
	}
	serveMail1(t, bus.Conn(t))
	if got := waittest.For(t, events, "started"); got != (Started{}) {
		t.Fatalf("after the name was taken again: %+v, want started", got)
	}
}

func TestTheBusFailsWithoutLysMail(t *testing.T) {
	b := NewBus(dbustest.Start(t).Conn(t))
	if _, err := b.Accounts(context.Background()); err == nil || !strings.Contains(err.Error(), mailapi.ServiceAddress.Name) {
		t.Fatalf("accounts without lys-mail: %v, want an error naming it", err)
	}
}

func TestTheBusPeeksMarksReadAndArchivesThroughLysMail(t *testing.T) {
	bus := dbustest.Start(t)
	acted := make(chan string, 2)
	serveMail1With(t, bus.Conn(t), fakeMail1{acted: acted})
	b := NewBus(bus.Conn(t))
	ctx := context.Background()

	got, err := b.NewestUnread(ctx, "work", "Lists", 5)
	want := []mailapi.Summary{{ID: 7, Thread: 70, Date: 1700000000, FromName: "Ada", FromAddr: "ada@example.org", Subject: "Lists", Snippet: "5", Flags: []mailapi.Flag{}}}
	if err != nil || len(got) != 1 || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("newest unread %+v, %v; want %+v", got, err, want)
	}
	if _, err := b.NewestUnread(ctx, "home", mailapi.Inbox, 5); err == nil || !strings.Contains(err.Error(), "account home") {
		t.Errorf("newest unread of an unknown account: %v, want an error naming it", err)
	}
	if err := b.MarkRead(ctx, []int64{7}); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, acted, "mark read"); got != "read [7] true" {
		t.Errorf("lys-mail was asked %q, want message 7 marked read", got)
	}
	if err := b.Archive(ctx, []int64{7}); err != nil {
		t.Fatal(err)
	}
	if got := waittest.For(t, acted, "archive"); got != "archive [7]" {
		t.Errorf("lys-mail was asked %q, want message 7 archived", got)
	}
	if err := b.MarkRead(ctx, []int64{404}); err == nil || !strings.Contains(err.Error(), "[404]") {
		t.Errorf("marking a missing message read: %v, want an error naming it", err)
	}
	if err := b.Archive(ctx, []int64{404}); err == nil || !strings.Contains(err.Error(), "[404]") {
		t.Errorf("archiving a missing message: %v, want an error naming it", err)
	}
}
