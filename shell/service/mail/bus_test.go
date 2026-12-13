package mail

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

type fakeMail1 struct{ acted chan<- string }

func (fakeMail1) NewestUnread(id, folder string, limit uint32) ([]mailapi.Summary, *dbus.Error) {
	if id != "work" {
		return nil, dbus.NewError(mailapi.ErrNoSuchAccount, []any{"no account " + id})
	}
	return []mailapi.Summary{{ID: 7, Thread: 70, Date: 1700000000, FromName: "Ada", FromAddr: "ada@example.org", Subject: folder, Snippet: strconv.FormatUint(uint64(limit), 10), Flags: []string{}}}, nil
}

func (f fakeMail1) MarkRead(ids []int64, read bool) *dbus.Error {
	if slices.Contains(ids, 404) {
		return dbus.NewError(mailapi.ErrNoSuchMessage, []any{"no message 404"})
	}
	f.acted <- fmt.Sprintf("read %v %t", ids, read)
	return nil
}

func (f fakeMail1) Archive(ids []int64) *dbus.Error {
	if slices.Contains(ids, 404) {
		return dbus.NewError(mailapi.ErrNoSuchMessage, []any{"no message 404"})
	}
	f.acted <- fmt.Sprintf("archive %v", ids)
	return nil
}

func (fakeMail1) Accounts() ([]mailapi.Account, *dbus.Error) {
	return []mailapi.Account{{ID: "work", Name: "Work", Address: "ada@example.org", State: mailapi.StateOnline}}, nil
}

func (fakeMail1) Folders(id string) ([]mailapi.Folder, *dbus.Error) {
	if id != "work" {
		return nil, dbus.NewError(mailapi.ErrNoSuchAccount, []any{"no account " + id})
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
		Name: mailapi.BusName, Path: mailapi.Path, Interface: mailapi.Interface, Methods: methods,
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
	emit(mailapi.CountsChanged.Emit(server, mailapi.Path, mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 4}))
	emit(mailapi.NewMail.Emit(server, mailapi.Path, mailapi.NewMailEvent{Account: "work", Folder: mailapi.Inbox, Messages: []mailapi.Summary{{ID: 7, Thread: 70, Subject: "hi", Flags: []string{}}}}))
	emit(mailapi.AccountChanged.Emit(server, mailapi.Path, mailapi.AccountEvent{Account: "work", State: mailapi.StateFailed, Error: "refused"}))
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
	emit(mailapi.AccountsChanged.Emit(server, mailapi.Path, mailapi.AccountsEvent{Accounts: listed}))
	if got, ok := waittest.For(t, events, "accountsChanged").(AccountsChanged); !ok || !slices.Equal(got.Accounts, listed) {
		t.Errorf("accounts %+v, want the new list", got)
	}

	impostor := bus.Conn(t)
	emit(mailapi.CountsChanged.Emit(impostor, mailapi.Path, mailapi.CountsEvent{Account: "work", Folder: mailapi.Inbox, Unread: 99}))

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
	if _, err := b.Accounts(context.Background()); err == nil || !strings.Contains(err.Error(), mailapi.BusName) {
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
	want := []mailapi.Summary{{ID: 7, Thread: 70, Date: 1700000000, FromName: "Ada", FromAddr: "ada@example.org", Subject: "Lists", Snippet: "5", Flags: []string{}}}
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
